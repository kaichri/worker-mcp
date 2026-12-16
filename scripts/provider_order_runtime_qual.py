#!/usr/bin/env python3
"""Laufzeit-Qualifikation der freien Provider-Reihenfolge fuer Worker MCP.

Der Harness startet den ECHTEN Worker-Prozess (aus dem Arbeitsbaum, aus einem
Git-Commit oder ein vorgegebenes Binary) und steuert ihn ausschliesslich ueber
die bestehende MCP-Verwaltungs-API:

    worker_provider_update, worker_config_update, worker_status,
    worker_providers_list, worker_config_get, worker_execute,
    worker_precheck, worker_usage_get, worker_history.

Alle Provider-Endpunkte sind Loopback-Stubs, die ein eingebetteter Go-Helfer
baut (nur Standardbibliothek, im Temp-Verzeichnis gebaut, nicht in Git):
  * lokaler OpenAI-kompatibler Stub (GET /v1/models, POST /v1/chat/completions),
  * OpenRouter-kompatibler Stub (GET /api/v1/key, POST /api/v1/chat/completions),
  * Fake-Qoder-Adapter auf einem Unix-Domain-Socket (GET /v1/hello,
    POST /v1/infer),
  * Loopback-Kontrollendpunkt fuer Dispatch-Zaehler und injizierbare Fehler.

Es gibt keine echten Cloud-, Qoder- oder NAS-Verbindungen und keine bezahlten
Aufrufe. Tokens und Secrets werden pro Lauf zufaellig erzeugt, nur als Hash
gespeichert und nie geloggt. Die Qoder-Route ist ueber die Admin-API
konfigurierbar, priorisierbar, deaktivierbar und reaktivierbar; im echten
Prozess meldet der Qoder-Client jedoch kein Headless-Quota-Interface, sodass
der Pool die Route nach der Probe als `unavailable` ueberspringt (vorbestehender
Befund W-P2-8). Die Qoder-Auswahl selbst ist daher nicht Teil des echten
Dispatcher-Nachweises; der Harness belegt die Qoder-Reihenfolge ueber Status,
Prioritaet und Persistenz und dokumentiert die Grenze.

Aufruf (RED gegen den Stand vor der Pool-Aenderung):
    python scripts/provider_order_runtime_qual.py --build-from-ref 136a9c9 \
        --label red \
        --evidence-dir D:\\worker-ck-deployment\\v0.0.6\\evidence\\qualification\\provider-order-runtime

Aufruf (GREEN gegen den aktuellen Arbeitsbaum bzw. einen Commit):
    python scripts/provider_order_runtime_qual.py --label green \
        --evidence-dir D:\\worker-ck-deployment\\v0.0.6\\evidence\\qualification\\provider-order-runtime
    python scripts/provider_order_runtime_qual.py --build-from-ref 919caec \
        --label green-ref --evidence-dir ...

Exit-Code 0 nur, wenn alle Pruefungen bestanden sind. Stdout enthaelt genau
ein maschinenlesbares JSON-Dokument; der menschenlesbare Verlauf geht nach
stderr und in die Evidenzdateien.
"""

from __future__ import annotations

import argparse
import datetime as _dt
import hashlib
import json
import os
import platform
import secrets
import shutil
import signal
import socket
import subprocess
import sys
import tarfile
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[1]
GO_BIN = shutil.which("go") or "go"

# Route identity shared between the harness, the worker environment and the
# loopback stubs. Nothing here is a secret.
LOCAL_MODEL = "local-qual-model"
OR_MODEL = "deepseek/deepseek-v4-flash"
OR_SUBPROVIDER = "azure"  # the stub answers "Azure"; the comparison ignores case
QODER_MODEL = "Qwen3.8-Flash"
QODER_MODEL_ID = "qfmodel"
QODER_EFFORT = "medium"
QODER_MAX_OUTPUT = 4096
QODER_CREDIT_BOUND_NANO = 20_000_000  # 0.02 credits
QODER_CLI_SHA = hashlib.sha256(b"qualification-qoder-cli-placeholder").hexdigest()
QODER_SETTINGS_SHA = hashlib.sha256(b"qualification-qoder-settings-placeholder").hexdigest()
CLIENT_NAME = "runtime-qual"
ADMIN_SCOPES = ",".join([
    "worker:execute", "worker:read", "worker:admin:read", "worker:admin:write",
])
ORDER_MAX_OUTPUT = 512
ORDER_TIMEOUT_MS = 5000
TASK = "Qualification task: reply with the word ok."
ROUTE_NAMES = ["local", "openrouter", "qoder"]
CLOUD_ROUTES = ["openrouter", "qoder"]

# GO_STUB_SOURCE is the complete loopback stub helper. Only the Go standard
# library is used. It is written into the temporary run directory and built
# there; no file of the repository is touched.
GO_STUB_SOURCE = r'''// Command qualstub serves the loopback qualification endpoints of the
// worker-mcp provider-order runtime qualification. It never talks to a real
// provider and binds loopback (and one Unix domain socket) only.
package main

import (
	"crypto/subtle"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type routeStats struct {
	Mode     string   `json:"mode"`
	Models   int64    `json:"models,omitempty"`
	Chat     int64    `json:"chat,omitempty"`
	Key      int64    `json:"key,omitempty"`
	Hello    int64    `json:"hello,omitempty"`
	Infer    int64    `json:"infer,omitempty"`
	OrderIDs []string `json:"order_ids,omitempty"`
}

type stubState struct {
	mu         sync.Mutex
	delayMS    int
	local      routeStats
	openrouter routeStats
	qoder      routeStats
}

func newStub() *stubState {
	return &stubState{
		local:      routeStats{Mode: "ok"},
		openrouter: routeStats{Mode: "ok"},
		qoder:      routeStats{Mode: "ok"},
	}
}

func (s *stubState) setBehavior(local, or, qoder string, delayMS int) error {
	for _, m := range []string{local, or, qoder} {
		switch m {
		case "ok", "error500", "delay":
		default:
			return fmt.Errorf("unknown mode %q", m)
		}
	}
	if delayMS < 0 || delayMS > 60000 {
		return fmt.Errorf("delay_ms out of range")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.local.Mode, s.openrouter.Mode, s.qoder.Mode = local, or, qoder
	s.delayMS = delayMS
	return nil
}

func (s *stubState) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.delayMS = 0
	s.local = routeStats{Mode: "ok"}
	s.openrouter = routeStats{Mode: "ok"}
	s.qoder = routeStats{Mode: "ok"}
}

// begin counts one received request and returns the route's current mode.
func (s *stubState) begin(route, counter string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var r *routeStats
	switch route {
	case "local":
		r = &s.local
	case "openrouter":
		r = &s.openrouter
	case "qoder":
		r = &s.qoder
	default:
		return "ok"
	}
	switch counter {
	case "models":
		r.Models++
	case "chat":
		r.Chat++
	case "key":
		r.Key++
	case "hello":
		r.Hello++
	case "infer":
		r.Infer++
	}
	return r.Mode
}

func (s *stubState) delay() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Duration(s.delayMS) * time.Millisecond
}

func (s *stubState) recordOrder(route, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var r *routeStats
	switch route {
	case "local":
		r = &s.local
	case "openrouter":
		r = &s.openrouter
	case "qoder":
		r = &s.qoder
	default:
		return
	}
	if len(r.OrderIDs) < 200 {
		r.OrderIDs = append(r.OrderIDs, id)
	}
}

func (s *stubState) snapshotJSON() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.Marshal(map[string]any{
		"delay_ms": s.delayMS, "local": s.local,
		"openrouter": s.openrouter, "qoder": s.qoder,
	})
	if err != nil {
		return []byte(`{}`)
	}
	return raw
}

type controlHandler struct{ st *stubState }

func (h *controlHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/stats" && r.Method == http.MethodGet:
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(h.st.snapshotJSON())
	case r.URL.Path == "/behavior" && r.Method == http.MethodPost:
		var in struct {
			Local      string `json:"local"`
			OpenRouter string `json:"openrouter"`
			Qoder      string `json:"qoder"`
			DelayMS    int    `json:"delay_ms"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, "bad behavior", http.StatusBadRequest)
			return
		}
		if in.Local == "" {
			in.Local = "ok"
		}
		if in.OpenRouter == "" {
			in.OpenRouter = "ok"
		}
		if in.Qoder == "" {
			in.Qoder = "ok"
		}
		if err := h.st.setBehavior(in.Local, in.OpenRouter, in.Qoder, in.DelayMS); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(h.st.snapshotJSON())
	case r.URL.Path == "/reset" && r.Method == http.MethodPost:
		h.st.reset()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(h.st.snapshotJSON())
	default:
		http.NotFound(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "encode failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}

func afterDelay(r *http.Request, d time.Duration) bool {
	if d <= 0 {
		return false
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return false
	case <-r.Context().Done():
		return true
	}
}

type localHandler struct {
	st    *stubState
	model string
}

func (h *localHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/v1/models" && r.Method == http.MethodGet:
		h.st.begin("local", "models")
		writeJSON(w, http.StatusOK, map[string]any{
			"object": "list",
			"data": []any{map[string]any{
				"id": h.model, "object": "model", "owned_by": "qual-stub",
				"meta": map[string]any{"n_ctx": 32768},
			}},
		})
	case r.URL.Path == "/v1/chat/completions" && r.Method == http.MethodPost:
		mode := h.st.begin("local", "chat")
		h.st.recordOrder("local", "http-local")
		if mode == "error500" {
			http.Error(w, "stub local failure", http.StatusInternalServerError)
			return
		}
		if mode == "delay" && afterDelay(r, h.st.delay()) {
			return
		}
		var req struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		model := req.Model
		if model == "" {
			model = h.model
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"model": model,
			"choices": []any{map[string]any{
				"finish_reason": "stop",
				"message":       map[string]any{"content": "stub-local-ok"},
			}},
			"usage": map[string]any{"prompt_tokens": 12, "completion_tokens": 8},
		})
	default:
		http.NotFound(w, r)
	}
}

type orHandler struct {
	st          *stubState
	model       string
	subprovider string
}

func (h *orHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/api/v1/key" && r.Method == http.MethodGet:
		h.st.begin("openrouter", "key")
		writeJSON(w, http.StatusOK, map[string]any{
			"data": map[string]any{
				"is_management_key": false,
				"limit":             10,
				"limit_remaining":   9.5,
				"limit_used":        0.5,
			},
		})
	case r.URL.Path == "/api/v1/chat/completions" && r.Method == http.MethodPost:
		mode := h.st.begin("openrouter", "chat")
		h.st.recordOrder("openrouter", "http-openrouter")
		if mode == "error500" {
			http.Error(w, "stub openrouter failure", http.StatusInternalServerError)
			return
		}
		if mode == "delay" && afterDelay(r, h.st.delay()) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"model":    h.model,
			"provider": h.subprovider,
			"choices": []any{map[string]any{
				"finish_reason": "stop",
				"message":       map[string]any{"content": "stub-openrouter-ok"},
			}},
			"usage": map[string]any{
				"prompt_tokens": 15, "completion_tokens": 7, "cost": 0.000123,
			},
		})
	default:
		http.NotFound(w, r)
	}
}

type qoderHandler struct {
	st     *stubState
	secret []byte
	hello  []byte
	model  string
}

func (h *qoderHandler) authorized(r *http.Request) bool {
	const prefix = "Bearer "
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, prefix) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(header[len(prefix):]), h.secret) == 1
}

func (h *qoderHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !h.authorized(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	switch {
	case r.URL.Path == "/v1/hello" && r.Method == http.MethodGet:
		h.st.begin("qoder", "hello")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(h.hello)
	case r.URL.Path == "/v1/infer" && r.Method == http.MethodPost:
		mode := h.st.begin("qoder", "infer")
		if mode == "error500" {
			http.Error(w, "stub qoder failure", http.StatusInternalServerError)
			return
		}
		if mode == "delay" && afterDelay(r, h.st.delay()) {
			return
		}
		var order struct {
			ProtocolVersion int    `json:"protocol_version"`
			RequestID       string `json:"request_id"`
			Model           string `json:"model"`
			ModelID         string `json:"model_id"`
			MaxOutputTokens int    `json:"max_output_tokens"`
			Format          string `json:"format"`
		}
		if err := json.NewDecoder(r.Body).Decode(&order); err != nil {
			http.Error(w, "bad order", http.StatusBadRequest)
			return
		}
		h.st.recordOrder("qoder", order.RequestID)
		writeJSON(w, http.StatusOK, map[string]any{
			"protocol_version": 1,
			"request_id":       order.RequestID,
			"status":           "ok",
			"content":          "stub-qoder-ok",
			"actual_model":     h.model,
			"subprovider":      "qoder-stub",
			"finish_reason":    "stop",
			"usage": map[string]any{
				"input_tokens": 10, "output_tokens": 5,
				"cost_nano_usd": 0, "cost_source": "stub-credit",
				"credits": map[string]any{
					"amount_nano": 1000000, "source": "reported", "rounds": 1,
				},
			},
		})
	default:
		http.NotFound(w, r)
	}
}

func serve(ln net.Listener, h http.Handler) {
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("serve: %v", err)
		}
	}()
}

func main() {
	statePath := flag.String("state", "", "ready-state JSON path")
	socketPath := flag.String("socket", "", "qoder unix socket path")
	secretFile := flag.String("secret-file", "", "qoder shared secret file")
	localModel := flag.String("local-model", "local-qual-model", "")
	orModel := flag.String("or-model", "deepseek/deepseek-v4-flash", "")
	orSubprovider := flag.String("or-subprovider", "Azure", "")
	qModel := flag.String("qoder-model", "Qwen3.8-Flash", "")
	qModelID := flag.String("qoder-model-id", "qfmodel", "")
	qEffort := flag.String("qoder-effort", "medium", "")
	qMaxOutput := flag.Int("qoder-max-output", 4096, "")
	qCreditBound := flag.Int64("qoder-credit-bound", 20000000, "")
	qCLISHA := flag.String("qoder-cli-sha256", "", "")
	qSettingsSHA := flag.String("qoder-settings-sha256", "", "")
	flag.Parse()
	if *statePath == "" || *socketPath == "" || *secretFile == "" {
		log.Fatal("state, socket and secret-file are required")
	}
	rawSecret, err := os.ReadFile(*secretFile)
	if err != nil {
		log.Fatalf("secret: %v", err)
	}
	secret := strings.TrimSpace(string(rawSecret))
	if len(secret) < 16 {
		log.Fatal("secret too short")
	}

	st := newStub()
	hello := map[string]any{
		"protocol_version": 1,
		"build":            "qual-stub",
		"provider":         "qoder",
		"model":            *qModel,
		"model_id":         *qModelID,
		"effort":           *qEffort,
		"efforts":          []string{"low", "medium", "high"},
		"max_output_tokens": *qMaxOutput,
		"credit_bound_nano": *qCreditBound,
		"max_request_bytes": 69632,
		"max_result_bytes":  262144,
		"cli_sha256":       *qCLISHA,
		"settings_sha256":  *qSettingsSHA,
	}
	helloRaw, err := json.Marshal(hello)
	if err != nil {
		log.Fatalf("hello: %v", err)
	}

	controlLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("control listener: %v", err)
	}
	localLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("local listener: %v", err)
	}
	orLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("openrouter listener: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(*socketPath), 0o700); err != nil {
		log.Fatalf("socket dir: %v", err)
	}
	_ = os.Remove(*socketPath)
	qoderLn, err := net.Listen("unix", *socketPath)
	if err != nil {
		log.Fatalf("qoder listener: %v", err)
	}

	serve(controlLn, &controlHandler{st: st})
	serve(localLn, &localHandler{st: st, model: *localModel})
	serve(orLn, &orHandler{st: st, model: *orModel, subprovider: *orSubprovider})
	serve(qoderLn, &qoderHandler{st: st, secret: []byte(secret), hello: helloRaw, model: *qModel})

	state := map[string]string{
		"control":         controlLn.Addr().String(),
		"local_base":      "http://" + localLn.Addr().String() + "/v1",
		"openrouter_base": "http://" + orLn.Addr().String() + "/api/v1",
		"qoder_socket":    *socketPath,
	}
	rawState, err := json.Marshal(state)
	if err != nil {
		log.Fatalf("state: %v", err)
	}
	tmp := *statePath + ".tmp"
	if err := os.WriteFile(tmp, rawState, 0o600); err != nil {
		log.Fatalf("state write: %v", err)
	}
	if err := os.Rename(tmp, *statePath); err != nil {
		log.Fatalf("state rename: %v", err)
	}
	log.Printf("qualstub ready control=%s", controlLn.Addr().String())
	select {}
}
'''


# ---------------------------------------------------------------------------
# Small helpers
# ---------------------------------------------------------------------------

def utc_now_iso() -> str:
    return _dt.datetime.now(_dt.timezone.utc).isoformat(timespec="seconds")


def sha256_bytes(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def sha256_text(text: str) -> str:
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


def sha256_file(path: Path) -> str:
    digest = hashlib.sha256()
    with open(path, "rb") as handle:
        for chunk in iter(lambda: handle.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def free_port() -> int:
    sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    sock.bind(("127.0.0.1", 0))
    port = sock.getsockname()[1]
    sock.close()
    return port


def write_json(path: Path, payload: object) -> None:
    with open(path, "w", encoding="utf-8", newline="\n") as handle:
        json.dump(payload, handle, indent=2, ensure_ascii=False)
        handle.write("\n")


def append_jsonl(path: Path, payload: object) -> None:
    with open(path, "a", encoding="utf-8", newline="\n") as handle:
        handle.write(json.dumps(payload, ensure_ascii=False) + "\n")


def run_cmd(cmd, cwd=None, timeout=300, env=None, text=True):
    return subprocess.run(
        [str(part) for part in cmd], cwd=str(cwd) if cwd else None,
        capture_output=True, text=text, timeout=timeout, env=env,
    )


def git_snapshot() -> dict:
    head = run_cmd(["git", "rev-parse", "HEAD"], cwd=REPO_ROOT).stdout.strip()
    status = run_cmd(["git", "status", "--porcelain"], cwd=REPO_ROOT).stdout
    diff = subprocess.run(
        ["git", "diff", "--binary", "HEAD"], cwd=str(REPO_ROOT), capture_output=True
    )
    untracked = []
    for line in status.splitlines():
        if line.startswith("?? "):
            rel = line[3:].strip()
            candidate = REPO_ROOT / rel
            if candidate.is_file():
                untracked.append({"path": rel, "sha256": sha256_file(candidate)})
    return {
        "head": head,
        "status_porcelain": status.splitlines(),
        "diff_sha256": sha256_bytes(diff.stdout),
        "diff_bytes": len(diff.stdout),
        "untracked_source_files": untracked,
    }


def read_log_json_lines(path: Path) -> list:
    events = []
    try:
        with open(path, "r", encoding="utf-8", errors="replace") as handle:
            for line in handle:
                line = line.strip()
                if not line:
                    continue
                try:
                    events.append(json.loads(line))
                except ValueError:
                    events.append({"_raw": line})
    except FileNotFoundError:
        pass
    return events


def dispatch_counts(stats: dict) -> dict:
    return {
        "local": int(stats.get("local", {}).get("chat", 0)),
        "openrouter": int(stats.get("openrouter", {}).get("chat", 0)),
        "qoder": int(stats.get("qoder", {}).get("infer", 0)),
    }


def delta_counts(before: dict, after: dict) -> dict:
    return {name: after[name] - before[name] for name in ("local", "openrouter", "qoder")}


def expect_eq(problems: list, label: str, actual, expected) -> None:
    if actual != expected:
        problems.append(f"{label}: ist {actual!r}, erwartet {expected!r}")


def expect_true(problems: list, label: str, condition, detail: str = "") -> None:
    if not condition:
        problems.append(label + (f" ({detail})" if detail else ""))


# ---------------------------------------------------------------------------
# Loopback stub process
# ---------------------------------------------------------------------------

class StubProcess:
    def __init__(self, binary: Path, run_dir: Path, secret_file: Path,
                 socket_file: Path, state_file: Path, log_path: Path, qual) -> None:
        self.binary = binary
        self.run_dir = run_dir
        self.secret_file = secret_file
        self.socket_file = socket_file
        self.state_file = state_file
        self.log_path = log_path
        self.qual = qual
        self.proc = None
        self.log_handle = None
        self.state = None
        self.control = None

    def start(self, timeout: float = 20.0) -> dict:
        args = [
            str(self.binary),
            "-state", str(self.state_file),
            "-socket", str(self.socket_file),
            "-secret-file", str(self.secret_file),
            "-local-model", LOCAL_MODEL,
            "-or-model", OR_MODEL,
            "-or-subprovider", "Azure",
            "-qoder-model", QODER_MODEL,
            "-qoder-model-id", QODER_MODEL_ID,
            "-qoder-effort", QODER_EFFORT,
            "-qoder-max-output", str(QODER_MAX_OUTPUT),
            "-qoder-credit-bound", str(QODER_CREDIT_BOUND_NANO),
            "-qoder-cli-sha256", QODER_CLI_SHA,
            "-qoder-settings-sha256", QODER_SETTINGS_SHA,
        ]
        self.log_handle = open(self.log_path, "ab", buffering=0)
        self.proc = subprocess.Popen(
            args, stdin=subprocess.DEVNULL, stdout=self.log_handle,
            stderr=subprocess.STDOUT, cwd=str(self.run_dir),
        )
        self.qual.log(f"stub gestartet pid={self.proc.pid}")
        deadline = time.time() + timeout
        while time.time() < deadline:
            if self.proc.poll() is not None:
                raise RuntimeError(f"stub beendet code={self.proc.returncode}: {self.tail()}")
            if self.state_file.exists():
                try:
                    state = json.loads(self.state_file.read_text(encoding="utf-8"))
                except ValueError:
                    time.sleep(0.05)
                    continue
                if state.get("control"):
                    self.state = state
                    self.control = "http://" + state["control"]
                    self.stats()
                    self.qual.log(
                        "stub bereit local=%s openrouter=%s qoder_socket=%s"
                        % (state["local_base"], state["openrouter_base"], state["qoder_socket"])
                    )
                    return state
            time.sleep(0.05)
        raise RuntimeError(f"stub nicht rechtzeitig bereit: {self.tail()}")

    def tail(self, lines: int = 20) -> str:
        try:
            content = self.log_path.read_text(encoding="utf-8", errors="replace")
        except FileNotFoundError:
            return ""
        return "\n".join(content.splitlines()[-lines:])

    def _control(self, method: str, path: str, payload=None) -> dict:
        data = json.dumps(payload).encode("utf-8") if payload is not None else None
        headers = {"Content-Type": "application/json"} if data is not None else {}
        request = urllib.request.Request(self.control + path, data=data, method=method, headers=headers)
        with urllib.request.urlopen(request, timeout=10) as response:
            return json.loads(response.read().decode("utf-8"))

    def stats(self) -> dict:
        return self._control("GET", "/stats")

    def set_behavior(self, local: str = "ok", openrouter: str = "ok", qoder: str = "ok",
                     delay_ms: int = 0) -> dict:
        return self._control("POST", "/behavior", {
            "local": local, "openrouter": openrouter, "qoder": qoder, "delay_ms": delay_ms,
        })

    def stop(self) -> None:
        if self.proc is not None and self.proc.poll() is None:
            self.proc.terminate()
            try:
                self.proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                self.proc.kill()
                self.proc.wait(timeout=5)
        if self.log_handle is not None:
            self.log_handle.close()
            self.log_handle = None


# ---------------------------------------------------------------------------
# Worker process and MCP client
# ---------------------------------------------------------------------------

class WorkerProcess:
    def __init__(self, binary: Path, env: dict, log_path: Path,
                 listen_port: int, health_port: int, qual, name: str) -> None:
        self.binary = binary
        self.env = env
        self.log_path = log_path
        self.listen_port = listen_port
        self.health_port = health_port
        self.qual = qual
        self.name = name
        self.proc = None
        self.log_handle = None

    @property
    def pid(self):
        return self.proc.pid if self.proc is not None else None

    @property
    def mcp_url(self) -> str:
        return f"http://127.0.0.1:{self.listen_port}/mcp"

    def start(self, timeout: float = 25.0) -> None:
        self.log_handle = open(self.log_path, "ab", buffering=0)
        creationflags = 0
        if os.name == "nt":
            creationflags = subprocess.CREATE_NEW_PROCESS_GROUP
        self.proc = subprocess.Popen(
            [str(self.binary), "serve"], cwd=str(self.binary.parent), env=self.env,
            stdin=subprocess.DEVNULL, stdout=self.log_handle, stderr=subprocess.STDOUT,
            creationflags=creationflags,
        )
        self.qual.log(f"worker {self.name} gestartet pid={self.proc.pid} mcp={self.mcp_url}")
        self._wait_ready(timeout)

    def _wait_ready(self, timeout: float) -> None:
        deadline = time.time() + timeout
        url = f"http://127.0.0.1:{self.health_port}/ready"
        while time.time() < deadline:
            if self.proc.poll() is not None:
                raise RuntimeError(
                    f"worker {self.name} vorzeitig beendet code={self.proc.returncode}: {self.tail()}")
            try:
                with urllib.request.urlopen(url, timeout=2) as response:
                    if response.status == 200:
                        self.qual.log(f"worker {self.name} bereit (health /ready 200)")
                        return
            except Exception:
                pass
            time.sleep(0.1)
        raise RuntimeError(f"worker {self.name} nicht rechtzeitig bereit: {self.tail()}")

    def tail(self, lines: int = 30) -> str:
        events = read_log_json_lines(self.log_path)
        raw = []
        for event in events[-lines:]:
            if "_raw" in event:
                raw.append(event["_raw"])
            else:
                raw.append(json.dumps(event, ensure_ascii=False))
        return "\n".join(raw)

    def stop(self, grace: float = 6.0) -> str:
        if self.proc is None:
            return "not_started"
        if self.proc.poll() is not None:
            if self.log_handle is not None:
                self.log_handle.close()
                self.log_handle = None
            return f"already_exited({self.proc.returncode})"
        method = "terminate"
        if os.name == "nt":
            try:
                self.proc.send_signal(signal.CTRL_BREAK_EVENT)
                method = "ctrl_break"
            except Exception:
                method = "terminate"
        else:
            self.proc.terminate()
            method = "sigterm"
        try:
            self.proc.wait(timeout=grace)
        except subprocess.TimeoutExpired:
            method += "+terminate"
            self.proc.terminate()
            try:
                self.proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                method += "+kill"
                self.proc.kill()
                self.proc.wait(timeout=5)
        if self.log_handle is not None:
            self.log_handle.close()
            self.log_handle = None
        self.qual.log(
            f"worker {self.name} gestoppt pid={self.proc.pid} methode={method} exit={self.proc.returncode}")
        return method


class McpApi:
    def __init__(self, url: str, token: str, qual, client_name: str = CLIENT_NAME) -> None:
        self.url = url
        self.token = token
        self.qual = qual
        self.client_name = client_name
        self.session = None
        self.next_id = 1

    def _post(self, payload: dict, timeout: float = 120.0):
        data = json.dumps(payload).encode("utf-8")
        headers = {
            "Content-Type": "application/json",
            "Accept": "application/json, text/event-stream",
            "Authorization": "Bearer " + self.token,
        }
        if self.session:
            headers["Mcp-Session-Id"] = self.session
        request = urllib.request.Request(self.url, data=data, method="POST", headers=headers)
        try:
            with urllib.request.urlopen(request, timeout=timeout) as response:
                raw = response.read().decode("utf-8")
                sid = response.headers.get("Mcp-Session-Id") or response.headers.get("mcp-session-id")
                if sid:
                    self.session = sid
                body = json.loads(raw) if raw.strip() else None
                return response.status, body
        except urllib.error.HTTPError as err:
            raw = err.read().decode("utf-8", errors="replace")
            raise RuntimeError(f"MCP HTTP {err.code}: {raw[:500]}") from None

    def connect(self, timeout: float = 20.0):
        deadline = time.time() + timeout
        last = None
        while time.time() < deadline:
            try:
                self.session = None
                status, body = self._post({
                    "jsonrpc": "2.0", "id": self.next_id, "method": "initialize",
                    "params": {
                        "protocolVersion": "2025-06-18", "capabilities": {},
                        "clientInfo": {"name": self.client_name, "version": "1"},
                    },
                }, timeout=10)
                self.next_id += 1
                if status == 200 and body and "result" in body:
                    try:
                        self._post({"jsonrpc": "2.0", "method": "notifications/initialized"}, timeout=10)
                    except Exception:
                        pass
                    return body["result"]
                last = f"status={status} body={body!r}"
            except Exception as exc:  # connection not up yet
                last = str(exc)
            time.sleep(0.2)
        raise RuntimeError(f"MCP initialize fehlgeschlagen: {last}")

    def tool(self, name: str, arguments: dict | None = None) -> dict:
        arguments = arguments or {}
        message = {
            "jsonrpc": "2.0", "id": self.next_id, "method": "tools/call",
            "params": {"name": name, "arguments": arguments},
        }
        self.next_id += 1
        status, body = self._post(message, timeout=120)
        if status != 200 or not isinstance(body, dict) or "result" not in body:
            raise RuntimeError(f"tools/call {name} fehlgeschlagen: status={status} body={str(body)[:400]}")
        result = body["result"]
        text = ""
        try:
            text = result["content"][0]["text"]
        except (KeyError, IndexError, TypeError):
            pass
        try:
            answer = json.loads(text)
        except (TypeError, ValueError):
            answer = None
        out = {"is_error": bool(result.get("isError", False)), "answer": answer, "text": text}
        self.qual.record_call(name, arguments, out)
        return out


# ---------------------------------------------------------------------------
# Qualification runner
# ---------------------------------------------------------------------------

class Qualification:
    def __init__(self, args) -> None:
        self.args = args
        self.label = args.label or "run"
        self.run_dir = Path(tempfile.mkdtemp(prefix="woq-"))
        self.evidence_dir = Path(args.evidence_dir).resolve() if args.evidence_dir else None
        self.art_dir = self.evidence_dir if self.evidence_dir else self.run_dir
        self.art_dir.mkdir(parents=True, exist_ok=True)
        prefix = self.label + "-"
        self.harness_log_path = self.art_dir / (prefix + "harness.log")
        self.transcript_path = self.art_dir / (prefix + "transcript.jsonl")
        self.worker_log_path = self.art_dir / (prefix + "worker.log")
        self.stub_log_path = self.art_dir / (prefix + "stub.log")
        self.build_log_path = self.art_dir / (prefix + "worker-build.log")
        self.stub_build_log_path = self.art_dir / (prefix + "stub-build.log")
        self.result_path = self.art_dir / (prefix + "result.json")
        self.meta_path = self.art_dir / (prefix + "meta.json")
        for stale in (self.harness_log_path, self.transcript_path, self.worker_log_path,
                      self.stub_log_path, self.build_log_path, self.stub_build_log_path,
                      self.result_path, self.meta_path):
            try:
                stale.unlink()
            except FileNotFoundError:
                pass
        self.checks: list = []
        self.log_lines: list = []
        self.calls: list = []
        self.started_at = utc_now_iso()
        self.started_epoch = time.time()
        self.notes: list = []
        self.source_info: dict = {}
        self.go_version = run_cmd([GO_BIN, "version"]).stdout.strip()
        self.stub = None
        self.worker = None
        self.api = None
        self.stub_state = None
        self.worker_binary = None
        self.tokens_file = self.run_dir / "worker.tokens"
        self.qoder_secret_file = self.run_dir / "qoder.secret"
        self.config_file = self.run_dir / "overrides.json"
        self.db_path = self.run_dir / "worker.sqlite3"
        self.token = secrets.token_urlsafe(32)
        self.token_sha256 = sha256_text(self.token)
        self.revision = 0
        self.main_log = self.worker_log_path
        self.main_pid_initial = None
        self.restart_methods: list = []
        self.restarts = 0
        self.dispatch_records: list = []
        self.harness_error = None
        self.exit_code = 2

    # -- logging and checks -------------------------------------------------
    def log(self, message: str) -> None:
        line = f"[{utc_now_iso()}] {message}"
        self.log_lines.append(line)
        with open(self.harness_log_path, "a", encoding="utf-8", newline="\n") as handle:
            handle.write(line + "\n")
        print(line, file=sys.stderr, flush=True)

    def record_call(self, name: str, arguments: dict, out: dict) -> None:
        entry = {
            "ts": utc_now_iso(), "tool": name, "arguments": arguments,
            "is_error": out["is_error"], "answer": out["answer"],
        }
        self.calls.append(entry)
        append_jsonl(self.transcript_path, entry)

    def add_check(self, cid: str, requirement: str, description: str,
                  problems: list, details: dict | None = None) -> bool:
        passed = not problems
        record = {
            "id": cid, "requirement": requirement, "description": description,
            "passed": passed, "problems": list(problems), "details": details or {},
        }
        self.checks.append(record)
        state = "PASS" if passed else "FAIL"
        self.log(f"{state} {cid} [{requirement}] {description}")
        for problem in problems:
            self.log(f"     - {problem}")
        return passed

    # -- MCP helpers --------------------------------------------------------
    def _ans(self, out: dict) -> dict:
        answer = out.get("answer")
        return answer if isinstance(answer, dict) else {}

    def _err_text(self, out: dict) -> str:
        answer = out.get("answer")
        if isinstance(answer, dict) and answer.get("code"):
            return f"{answer.get('code')}: {answer.get('detail', '')}"
        return (out.get("text") or "")[:300]

    def call(self, name: str, arguments: dict | None = None) -> dict:
        if self.api is None:
            raise RuntimeError("keine MCP-Verbindung")
        return self.api.tool(name, arguments or {})

    def usage(self) -> dict:
        # The ledger UsageStats struct has no JSON tags, so the wire form uses
        # Go field names (Orders, Completed, Rejections, ...). Normalize them to
        # the snake_case names used throughout this harness.
        answer = self._ans(self.call("worker_usage_get", {}))
        if not answer:
            return {}
        mapping = {
            "From": "from", "To": "to", "Orders": "orders", "Completed": "completed",
            "Failed": "failed", "Unresolved": "unresolved", "InProgress": "in_progress",
            "CloudOrders": "cloud_orders", "ByProfile": "by_profile",
            "ByDataClass": "by_data_class", "Providers": "providers", "Clients": "clients",
            "Duplicates": "duplicates", "Rejections": "rejections",
        }
        normalized = dict(answer)
        for old, new in mapping.items():
            if old in answer:
                normalized[new] = answer[old]
        return normalized

    def history(self, **kwargs) -> list:
        arguments = {"limit": 100}
        arguments.update(kwargs)
        answer = self._ans(self.call("worker_history", arguments))
        return answer.get("orders") or []

    def fetch_snapshot(self) -> dict:
        return {
            "status": self._ans(self.call("worker_status")),
            "providers": self._ans(self.call("worker_providers_list")),
            "config": self._ans(self.call("worker_config_get")),
        }

    @staticmethod
    def route_maps(snap: dict):
        status_routes = {r["name"]: r for r in (snap["status"].get("routes") or [])}
        provider_routes = {p["route"]: p for p in (snap["providers"].get("providers") or [])}
        config_routes = {r["name"]: r for r in (snap["config"].get("routes") or [])}
        return status_routes, provider_routes, config_routes

    def wait_pool_settled(self, expect_routes: list | None = None, timeout: float = 20.0) -> dict:
        deadline = time.time() + timeout
        last = {}
        while time.time() < deadline:
            out = self.call("worker_status")
            answer = self._ans(out)
            if answer:
                last = answer
                routes = answer.get("routes") or []
                names = {r.get("name") for r in routes}
                known = all(r.get("known") for r in routes)
                if known and (expect_routes is None or names == set(expect_routes)):
                    return answer
            time.sleep(0.1)
        return last

    # -- configuration / apply helpers -------------------------------------
    def do_apply(self, tool: str, patch: dict, release: str | None = None,
                 persisted: bool = True):
        arguments = {"patch": patch}
        if release is not None:
            arguments["operator_release"] = release
        out = self.call(tool, arguments)
        answer = self._ans(out)
        problems: list = []
        if out["is_error"] or answer.get("status") != "ok":
            problems.append(f"{tool} fehlgeschlagen: {self._err_text(out)}")
            return False, answer, problems, out
        revision = answer.get("config_revision")
        if revision != self.revision + 1:
            problems.append(f"config_revision {revision} != erwartet {self.revision + 1}")
        if answer.get("persisted") is not persisted:
            problems.append(f"persisted={answer.get('persisted')} != erwartet {persisted}")
        applied = answer.get("applied") or []
        missing = [key for key in patch if key not in applied]
        if missing:
            problems.append(f"applied unvollstaendig: {missing}")
        if isinstance(revision, int):
            self.revision = revision
        return True, answer, problems, out

    def apply_provider(self, patch: dict, release: str | None = None,
                       persisted: bool = True):
        return self.do_apply("worker_provider_update", patch, release=release, persisted=persisted)

    def apply_config_update(self, patch: dict, release: str | None = None,
                            persisted: bool = True):
        return self.do_apply("worker_config_update", patch, release=release, persisted=persisted)

    def apply_expect_release_gate(self, tool: str, patch: dict):
        out = self.call(tool, {"patch": patch})
        answer = self._ans(out)
        problems: list = []
        if not out["is_error"]:
            problems.append(f"erwarteter Fehler OPERATOR_RELEASE_REQUIRED fehlt: {out.get('text', '')[:200]}")
        expect_eq(problems, "error code", answer.get("code"), "OPERATOR_RELEASE_REQUIRED")
        gated = answer.get("gated") or []
        expect_true(problems, "gated-Liste ist leer", bool(gated))
        return answer, gated, problems

    def set_priorities(self, prios: dict, release: str | None = None):
        patch = {f"WORKER_ROUTE_{name.upper()}_PRIORITY": str(value) for name, value in prios.items()}
        ok, answer, problems, out = self.apply_provider(patch, release=release)
        if ok:
            self.wait_pool_settled(expect_routes=ROUTE_NAMES)
            snap = self.fetch_snapshot()
            status_routes, provider_routes, config_routes = self.route_maps(snap)
            details = {"requested": prios}
            for name, value in prios.items():
                if name in status_routes:
                    expect_eq(problems, f"status priority {name}", status_routes[name].get("priority"), value)
                else:
                    problems.append(f"Route {name} fehlt im Status")
                if name in provider_routes:
                    expect_eq(problems, f"providers priority {name}", provider_routes[name].get("priority"), value)
                if name in config_routes:
                    expect_eq(problems, f"config priority {name}", config_routes[name].get("priority"), value)
            details["status_priorities"] = {n: status_routes[n].get("priority") for n in status_routes}
            details["revision"] = answer.get("config_revision")
            return ok, problems, details
        return ok, problems, {}

    # -- order helpers ------------------------------------------------------
    def cloud_order(self, request_id: str, timeout_ms: int = ORDER_TIMEOUT_MS,
                    data_class: str | None = "synthetic", cloud_allowed: bool = True,
                    max_output_tokens: int = ORDER_MAX_OUTPUT) -> dict:
        order = {
            "request_id": request_id,
            "task": TASK,
            "cloud_allowed": cloud_allowed,
            "max_output_tokens": max_output_tokens,
            "timeout_ms": timeout_ms,
        }
        if data_class is not None:
            order["data_class"] = data_class
        return order

    def local_order(self, request_id: str, timeout_ms: int = ORDER_TIMEOUT_MS) -> dict:
        return {
            "request_id": request_id,
            "task": TASK,
            "max_output_tokens": ORDER_MAX_OUTPUT,
            "timeout_ms": timeout_ms,
        }

    @staticmethod
    def status_order_from_args(order: dict) -> dict:
        result = {
            "cloud_allowed": bool(order.get("cloud_allowed", False)),
            "max_output_tokens": order.get("max_output_tokens", ORDER_MAX_OUTPUT),
            "task_length_bytes": len(order.get("task", "")),
            "context_length_bytes": len(order.get("context", "")),
        }
        if "min_quality" in order:
            result["min_quality"] = order["min_quality"]
        if "data_class" in order:
            result["data_class"] = order["data_class"]
        return result

    def evaluate_selection(self, order: dict, expected_route: str | None):
        order_args = self.status_order_from_args(order)
        status_out = self.call("worker_status", {"order": order_args})
        precheck_out = self.call("worker_precheck", {"order": order_args})
        details: dict = {
            "status_order_input": order_args,
            "expected_selected": expected_route,
        }
        problems: list = []
        if status_out["is_error"] or not isinstance(status_out["answer"], dict):
            problems.append(f"worker_status mit order fehlgeschlagen: {self._err_text(status_out)}")
            return details, problems
        if precheck_out["is_error"] or not isinstance(precheck_out["answer"], dict):
            problems.append(f"worker_precheck mit order fehlgeschlagen: {self._err_text(precheck_out)}")
            return details, problems
        status_answer = status_out["answer"]
        precheck_answer = precheck_out["answer"]
        status_routes = (status_answer.get("order") or {}).get("routes") or []
        precheck_routes = (precheck_answer.get("order") or {}).get("routes") or []
        status_selected = [r["route"] for r in status_routes if r.get("selected")]
        precheck_selected = [r["route"] for r in precheck_routes if r.get("selected")]
        details["status_selected"] = status_selected
        details["precheck_selected"] = precheck_selected
        details["status_routes"] = {
            r["route"]: {
                "eligible": r.get("eligible"), "selected": r.get("selected"),
                "reasons": r.get("reasons", []), "available": r.get("available"),
                "pool": r.get("pool"),
            }
            for r in status_routes
        }
        details["precheck_routes"] = {
            r["route"]: {
                "eligible": r.get("eligible"), "selected": r.get("selected"),
                "reasons": r.get("reasons", []),
            }
            for r in precheck_routes
        }
        if status_selected != precheck_selected:
            problems.append(f"Status und Precheck uneinig: {status_selected} vs. {precheck_selected}")
        if expected_route is None:
            expect_eq(problems, "worker_status order selected", status_selected, [])
            expect_eq(problems, "worker_precheck order selected", precheck_selected, [])
        else:
            expect_eq(problems, "worker_status order selected", status_selected, [expected_route])
            expect_eq(problems, "worker_precheck order selected", precheck_selected, [expected_route])
        for route in status_routes:
            if route.get("selected") and not route.get("eligible"):
                problems.append(f"Route {route.get('route')} ist selected, aber nicht eligible")
        return details, problems

    def select_and_execute(self, order: dict, expected_route: str | None):
        """Evaluate status/precheck for an order, execute it and measure stubs."""
        selection_details, selection_problems = self.evaluate_selection(order, expected_route)
        before_stats = self.stub.stats()
        before_dispatch = dispatch_counts(before_stats)
        before_usage = self.usage()
        out = self.call("worker_execute", order)
        answer = self._ans(out)
        after_stats = self.stub.stats()
        after_dispatch = dispatch_counts(after_stats)
        after_usage = self.usage()
        record = {
            "request_id": order.get("request_id"),
            "expected_provider": expected_route,
            "observed_provider": answer.get("provider"),
            "status": answer.get("status"),
            "error_code": (answer.get("error") or {}).get("code"),
            "provider_dispatch": answer.get("provider_dispatch"),
            "attempts": answer.get("attempts"),
            "duplicate": answer.get("duplicate", False),
        }
        if answer.get("provider_dispatch") in ("sent", "possibly_sent") and not answer.get("duplicate", False):
            self.dispatch_records.append(record)
        return {
            "out": out, "answer": answer,
            "selection_problems": selection_problems,
            "selection_details": selection_details,
            "dispatch_delta": delta_counts(before_dispatch, after_dispatch),
            "before_dispatch": before_dispatch, "after_dispatch": after_dispatch,
            "before_usage": before_usage, "after_usage": after_usage,
            "record": record,
        }

    def execute_only(self, order: dict):
        before_dispatch = dispatch_counts(self.stub.stats())
        before_usage = self.usage()
        out = self.call("worker_execute", order)
        answer = self._ans(out)
        after_dispatch = dispatch_counts(self.stub.stats())
        after_usage = self.usage()
        record = {
            "request_id": order.get("request_id"),
            "observed_provider": answer.get("provider"),
            "status": answer.get("status"),
            "error_code": (answer.get("error") or {}).get("code"),
            "provider_dispatch": answer.get("provider_dispatch"),
            "attempts": answer.get("attempts"),
            "duplicate": answer.get("duplicate", False),
        }
        if answer.get("provider_dispatch") in ("sent", "possibly_sent") and not answer.get("duplicate", False):
            self.dispatch_records.append(record)
        return {
            "out": out, "answer": answer,
            "dispatch_delta": delta_counts(before_dispatch, after_dispatch),
            "before_dispatch": before_dispatch, "after_dispatch": after_dispatch,
            "before_usage": before_usage, "after_usage": after_usage,
            "record": record,
        }

    # -- setup / teardown ---------------------------------------------------
    def prepare_worker_binary(self) -> None:
        if self.args.worker_binary:
            binary = Path(self.args.worker_binary).resolve()
            if not binary.is_file():
                raise RuntimeError(f"worker binary nicht gefunden: {binary}")
            self.worker_binary = binary
            self.source_info = {
                "mode": "prebuilt-binary", "binary": str(binary),
                "binary_sha256": sha256_file(binary),
                "worktree": git_snapshot(),
            }
            return
        if self.args.build_from_ref:
            ref = self.args.build_from_ref
            resolved = run_cmd(["git", "rev-parse", ref + "^{commit}"], cwd=REPO_ROOT)
            if resolved.returncode != 0 or not resolved.stdout.strip():
                raise RuntimeError(f"git rev-parse {ref} fehlgeschlagen: {resolved.stderr.strip()}")
            commit = resolved.stdout.strip()
            tar_path = self.run_dir / "source.tar"
            archived = run_cmd(
                ["git", "archive", "--format=tar", "--output", str(tar_path), commit], cwd=REPO_ROOT)
            if archived.returncode != 0:
                raise RuntimeError(f"git archive fehlgeschlagen: {archived.stderr.strip()}")
            src_dir = self.run_dir / "src"
            src_dir.mkdir()
            with tarfile.open(tar_path) as archive:
                try:
                    archive.extractall(src_dir, filter="data")
                except TypeError:
                    archive.extractall(src_dir)
            source_dir = src_dir
            self.source_info = {
                "mode": "git-archive-ref", "ref": ref, "commit": commit,
                "source_dir": str(src_dir), "worktree": git_snapshot(),
            }
        else:
            source_dir = REPO_ROOT
            self.source_info = {"mode": "working-tree", "commit": None, "worktree": git_snapshot()}
            self.source_info["commit"] = self.source_info["worktree"]["head"]
        binary = self.run_dir / "worker-mcp.exe"
        version = "qual-" + self.label
        command = [
            GO_BIN, "build", "-buildvcs=false", "-trimpath",
            "-ldflags", f"-X main.version={version}",
            "-o", str(binary), "./cmd/worker-mcp",
        ]
        started = time.time()
        proc = run_cmd(command, cwd=source_dir, timeout=900)
        elapsed = round(time.time() - started, 2)
        log_text = (
            f"cwd={source_dir}\ncommand={' '.join(command)}\n"
            f"started={utc_now_iso()}\nduration_s={elapsed}\nexit_code={proc.returncode}\n\n"
            f"--- stdout ---\n{proc.stdout}\n--- stderr ---\n{proc.stderr}\n"
        )
        self.build_log_path.write_text(log_text, encoding="utf-8", newline="\n")
        if proc.returncode != 0:
            raise RuntimeError(f"worker build fehlgeschlagen: {proc.stderr.strip()[:1000]}")
        self.worker_binary = binary
        self.source_info.update({
            "binary": str(binary), "binary_sha256": sha256_file(binary),
            "version": version, "build_command": command, "build_seconds": elapsed,
            "build_log": str(self.build_log_path),
        })

    def build_stub_binary(self) -> Path:
        stub_dir = self.run_dir / "stub"
        stub_dir.mkdir()
        (stub_dir / "main.go").write_text(GO_STUB_SOURCE, encoding="utf-8", newline="\n")
        (stub_dir / "go.mod").write_text("module qualstub\n\ngo 1.24\n", encoding="utf-8", newline="\n")
        binary = self.run_dir / "qualstub.exe"
        command = [GO_BIN, "build", "-o", str(binary), "."]
        proc = run_cmd(command, cwd=stub_dir, timeout=300)
        self.stub_build_log_path.write_text(
            f"command={' '.join(command)}\nexit_code={proc.returncode}\n--- stderr ---\n{proc.stderr}\n",
            encoding="utf-8", newline="\n",
        )
        if proc.returncode != 0:
            raise RuntimeError(f"stub build fehlgeschlagen: {proc.stderr.strip()[:1000]}")
        return binary

    def make_env(self, db_path: Path, config_file: Path | None,
                 listen_port: int, health_port: int) -> dict:
        state = self.stub_state
        env = {
            key: value for key, value in os.environ.items()
            if not key.upper().startswith("WORKER_")
            and key.upper() not in ("HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY")
        }
        env.update({
            "WORKER_ROUTES": "local,openrouter,qoder",
            "WORKER_LISTEN_ADDR": f"127.0.0.1:{listen_port}",
            "WORKER_HEALTH_ADDR": f"127.0.0.1:{health_port}",
            "WORKER_DB_PATH": str(db_path),
            "WORKER_TOKEN_FILE": str(self.tokens_file),
            "WORKER_LOG_LEVEL": "info",
            "WORKER_MAX_OUTPUT_TOKENS": "16384",
            "WORKER_DEFAULT_OUTPUT_TOKENS": "8192",
            "WORKER_MAX_TIMEOUT_MS": "210000",
            "WORKER_DEFAULT_TIMEOUT_MS": "60000",
            "WORKER_REQUEST_LIMIT_USD": "0.05",
            "WORKER_MONTH_LIMIT_USD": "5",
            "WORKER_REQUEST_LIMIT_CREDITS": "0.05",
            "WORKER_MONTH_LIMIT_CREDITS": "1",
            "WORKER_RATE_LIMIT": "2000",
            "WORKER_ORDER_RATE_LIMIT": "100",
            "WORKER_RATE_WINDOW_MS": "60000",
            # Route local (default priority 10 comes from the configuration).
            "WORKER_ROUTE_LOCAL_KIND": "local",
            "WORKER_ROUTE_LOCAL_ENABLED": "true",
            "WORKER_ROUTE_LOCAL_POOL": "true",
            "WORKER_ROUTE_LOCAL_QUALITY": "standard",
            "WORKER_ROUTE_LOCAL_BASE_URL": state["local_base"],
            "WORKER_ROUTE_LOCAL_MODEL": LOCAL_MODEL,
            "WORKER_ROUTE_LOCAL_CONTEXT_TOKENS": "16384",
            "WORKER_ROUTE_LOCAL_MAX_OUTPUT_TOKENS": "4096",
            "WORKER_ROUTE_LOCAL_CALL_TIMEOUT_MS": "10000",
            "WORKER_ROUTE_LOCAL_DIAL_TIMEOUT_MS": "2000",
            "WORKER_ROUTE_LOCAL_STOP_SEMANTICS": "distinct",
            # Route openrouter (default priority 20); loopback with explicit
            # insecure allowance, the only allowed way to keep it off the
            # public internet.
            "WORKER_ROUTE_OPENROUTER_KIND": "openrouter",
            "WORKER_ROUTE_OPENROUTER_ENABLED": "true",
            "WORKER_ROUTE_OPENROUTER_POOL": "true",
            "WORKER_ROUTE_OPENROUTER_QUALITY": "standard",
            "WORKER_ROUTE_OPENROUTER_OR_BASE_URL": state["openrouter_base"],
            "WORKER_ROUTE_OPENROUTER_OR_ALLOW_INSECURE": "true",
            "WORKER_ROUTE_OPENROUTER_OR_API_KEY": "loopback-qualification-key-not-a-secret",
            "WORKER_ROUTE_OPENROUTER_OR_MODEL": OR_MODEL,
            "WORKER_ROUTE_OPENROUTER_OR_SUBPROVIDER": OR_SUBPROVIDER,
            "WORKER_ROUTE_OPENROUTER_OR_PRICE_INPUT_NANO_PER_MTOK": "210000000",
            "WORKER_ROUTE_OPENROUTER_OR_PRICE_OUTPUT_NANO_PER_MTOK": "560000000",
            "WORKER_ROUTE_OPENROUTER_OR_PRICE_REQUEST_NANO": "0",
            "WORKER_ROUTE_OPENROUTER_OR_INPUT_OVERHEAD_TOKENS": "64",
            "WORKER_ROUTE_OPENROUTER_OR_MAX_OUTPUT_TOKENS": "2000",
            "WORKER_ROUTE_OPENROUTER_OR_CONTEXT_TOKENS": "16384",
            "WORKER_ROUTE_OPENROUTER_OR_CALL_TIMEOUT_MS": "10000",
            # Route qoder (default priority 30); a fake adapter on a Unix socket.
            "WORKER_ROUTE_QODER_KIND": "qoder",
            "WORKER_ROUTE_QODER_ENABLED": "true",
            "WORKER_ROUTE_QODER_POOL": "true",
            "WORKER_ROUTE_QODER_QUALITY": "standard",
            "WORKER_ROUTE_QODER_QODER_SOCKET": state["qoder_socket"],
            "WORKER_ROUTE_QODER_QODER_SECRET_FILE": str(self.qoder_secret_file),
            "WORKER_ROUTE_QODER_QODER_MODEL": QODER_MODEL,
            "WORKER_ROUTE_QODER_QODER_MODEL_ID": QODER_MODEL_ID,
            "WORKER_ROUTE_QODER_QODER_EFFORT": QODER_EFFORT,
            "WORKER_ROUTE_QODER_QODER_CLI_SHA256": QODER_CLI_SHA,
            "WORKER_ROUTE_QODER_QODER_SETTINGS_SHA256": QODER_SETTINGS_SHA,
            "WORKER_ROUTE_QODER_QODER_MAX_OUTPUT_TOKENS": str(QODER_MAX_OUTPUT),
            "WORKER_ROUTE_QODER_QODER_CREDIT_BOUND": "0.02",
            "WORKER_ROUTE_QODER_QODER_DIAL_TIMEOUT_MS": "2000",
            "WORKER_ROUTE_QODER_QODER_REQUEST_TIMEOUT_MS": "10000",
        })
        if config_file is not None:
            env["WORKER_CONFIG_FILE"] = str(config_file)
        return env

    def start_main_worker(self) -> None:
        listen_port = free_port()
        health_port = free_port()
        env = self.make_env(self.db_path, self.config_file, listen_port, health_port)
        worker = WorkerProcess(
            self.worker_binary, env, self.main_log, listen_port, health_port,
            self, name="main",
        )
        worker.start()
        api = McpApi(worker.mcp_url, self.token, self)
        api.connect()
        self.worker = worker
        self.api = api
        self.listen_port = listen_port
        self.health_port = health_port
        self.main_env = env

    def restart_main_worker(self, expect_routes: list) -> dict:
        old_pid = self.worker.pid
        method = self.worker.stop()
        self.restart_methods.append(method)
        self.restarts += 1
        self.worker = None
        self.api = None
        self.start_main_worker()
        self.wait_pool_settled(expect_routes=expect_routes)
        self.log(f"Neustart {self.restarts}: alter_pid={old_pid} neuer_pid={self.worker.pid} methode={method}")
        return {"old_pid": old_pid, "new_pid": self.worker.pid, "stop_method": method}

    def worker_started_count(self, log_path: Path | None = None) -> int:
        events = read_log_json_lines(log_path or self.main_log)
        return sum(1 for event in events if event.get("msg") == "worker-mcp started")

    def health_ready(self) -> bool:
        try:
            with urllib.request.urlopen(f"http://127.0.0.1:{self.health_port}/ready", timeout=2) as response:
                return response.status == 200
        except Exception:
            return False

    def setup(self) -> None:
        self.log(f"Start {self.label}: run_dir={self.run_dir} evidence={self.art_dir}")
        self.log(f"Go: {self.go_version}")
        self.qoder_secret_file.write_text(secrets.token_hex(24), encoding="utf-8", newline="\n")
        expiry = (_dt.datetime.now(_dt.timezone.utc) + _dt.timedelta(hours=24)).strftime("%Y-%m-%dT%H:%M:%SZ")
        entry = f"{CLIENT_NAME}|{self.token_sha256}|{ADMIN_SCOPES}|{expiry}\n"
        self.tokens_file.write_text(entry, encoding="utf-8", newline="\n")
        self.prepare_worker_binary()
        self.log(f"Worker-Binary: {self.worker_binary} sha256={sha256_file(self.worker_binary)}")
        stub_binary = self.build_stub_binary()
        self.stub = StubProcess(
            stub_binary, self.run_dir, self.qoder_secret_file,
            self.run_dir / "qoder.sock", self.run_dir / "stub-state.json",
            self.stub_log_path, self,
        )
        self.stub_state = self.stub.start()
        self.start_main_worker()
        self.wait_pool_settled(expect_routes=ROUTE_NAMES)
        self.main_pid_initial = self.worker.pid

    def cleanup(self) -> None:
        for obj, label in ((self.worker, "worker"), (self.stub, "stub")):
            if obj is None:
                continue
            try:
                if label == "worker":
                    method = obj.stop()
                    if method not in ("not_started",) and "already_exited" not in method:
                        pass
                else:
                    obj.stop()
            except Exception as exc:
                self.log(f"cleanup {label}: {exc}")
        self.worker = None
        if self.args.keep_temp:
            self.log(f"Temp-Verzeichnis behalten: {self.run_dir}")
        else:
            try:
                shutil.rmtree(self.run_dir, ignore_errors=True)
            except Exception:
                pass

    # -- phases -------------------------------------------------------------
    def phase_baseline(self) -> None:
        snap = self.fetch_snapshot()
        status_routes, provider_routes, config_routes = self.route_maps(snap)
        problems: list = []
        expected = {"local": 10, "openrouter": 20, "qoder": 30}
        details: dict = {
            "expected_default_priorities": expected,
            "status_priorities": {n: status_routes[n].get("priority") for n in status_routes},
            "status_enabled_routes": sorted(status_routes),
            "config_revision": snap["config"].get("config_revision"),
            "config_file": snap["config"].get("config_file"),
        }
        expect_eq(problems, "Status-Routen", sorted(status_routes), sorted(ROUTE_NAMES))
        expect_eq(problems, "Provider-Routen", sorted(provider_routes), sorted(ROUTE_NAMES))
        for name, priority in expected.items():
            if name in status_routes:
                expect_eq(problems, f"Default-Prioritaet status {name}", status_routes[name].get("priority"), priority)
            if name in provider_routes:
                expect_eq(problems, f"Default-Prioritaet providers {name}", provider_routes[name].get("priority"), priority)
            if name in config_routes:
                expect_eq(problems, f"Default-Prioritaet config {name}", config_routes[name].get("priority"), priority)
                expect_eq(problems, f"ENABLED config {name}", config_routes[name].get("enabled"), True)
                expect_eq(problems, f"POOL config {name}", config_routes[name].get("pool"), True)
        expect_eq(problems, "config_revision initial", snap["config"].get("config_revision"), 0)
        expect_eq(problems, "config_file gesetzt", snap["config"].get("config_file"), str(self.config_file))
        expect_eq(problems, "overrides initial", snap["config"].get("overrides") or {}, {})
        if "local" in status_routes:
            expect_eq(problems, "local available", status_routes["local"].get("available"), True)
        if "openrouter" in status_routes:
            expect_eq(problems, "openrouter available", status_routes["openrouter"].get("available"), True)
        if "openrouter" in provider_routes:
            expect_eq(problems, "openrouter cloud", provider_routes["openrouter"].get("cloud"), True)
        if "qoder" in provider_routes:
            expect_eq(problems, "qoder cloud", provider_routes["qoder"].get("cloud"), True)
        details["started_log_count"] = self.worker_started_count()
        expect_eq(problems, "worker-mcp started Eintraege", details["started_log_count"], 1)
        self.add_check(
            "A1_standard_default_priorities", "4",
            "Standardprioritaeten ohne explizite PRIORITY: lokal 10, OpenRouter 20, Qoder 30 (Status/Providers/Config)",
            problems, details,
        )

        qproblems: list = []
        qdetails: dict = {"qoder_in_status": "qoder" in status_routes}
        if "qoder" in status_routes:
            qroute = status_routes["qoder"]
            qdetails.update({
                "qoder_priority": qroute.get("priority"),
                "qoder_available": qroute.get("available"),
                "qoder_known": qroute.get("known"),
                "qoder_detail": qroute.get("detail"),
                "qoder_model": qroute.get("model"),
                "qoder_cloud": qroute.get("cloud"),
            })
            expect_eq(qproblems, "qoder known", qroute.get("known"), True)
            expect_eq(qproblems, "qoder cloud", qroute.get("cloud"), True)
            available = qroute.get("available")
            detail = qroute.get("detail") or ""
            if available is False:
                if "headless" not in detail.lower() and "quota" not in detail.lower():
                    qproblems.append(f"qoder unavailable, aber Detail nennt kein Quota-Interface: {detail!r}")
                qdetails["finding"] = (
                    "W-P2-8: der echte Qoder-Client meldet kein Headless-Quota-Interface; "
                    "der Pool-Probe markiert die Route als unavailable und ueberspringt sie."
                )
            else:
                qdetails["finding"] = "Qoder-Route meldet sich im Prozess als verfuegbar (kein W-P2-8)."
        else:
            qproblems.append("qoder fehlt im Status")
        self.add_check(
            "A2_qoder_route_and_probe_state", "4",
            "Qoder-Route vorhanden; Probe-Zustand dokumentiert (W-P2-8: kein Headless-Quota-Interface)",
            qproblems, qdetails,
        )

    def phase_b1_local(self) -> None:
        problems: list = []
        details: dict = {}
        before_dispatch = dispatch_counts(self.stub.stats())
        ok, answer, apply_problems, _ = self.apply_provider({"WORKER_ROUTE_LOCAL_ENABLED": "false"})
        problems.extend(apply_problems)
        details["disable_apply"] = {"persisted": answer.get("persisted"), "revision": answer.get("config_revision")}
        if ok:
            settled = self.wait_pool_settled(expect_routes=["openrouter", "qoder"])
            snap = self.fetch_snapshot()
            status_routes, provider_routes, config_routes = self.route_maps(snap)
            expect_eq(problems, "Status-Routen nach local aus", sorted(status_routes), ["openrouter", "qoder"])
            expect_eq(problems, "Provider-Routen nach local aus", sorted(provider_routes), ["openrouter", "qoder"])
            expect_eq(problems, "config local enabled", config_routes.get("local", {}).get("enabled"), False)
            expect_eq(problems, "config local pool", config_routes.get("local", {}).get("pool"), True)
            expect_eq(problems, "overrides local", (snap["config"].get("overrides") or {}).get("WORKER_ROUTE_LOCAL_ENABLED"), "false")
            order = self.cloud_order("req-b1-local-off")
            result = self.select_and_execute(order, "openrouter")
            problems.extend(result["selection_problems"])
            ans = result["answer"]
            expect_eq(problems, "execute provider (local aus)", ans.get("provider"), "openrouter")
            expect_eq(problems, "execute status (local aus)", ans.get("status"), "ok")
            expect_eq(problems, "execute dispatch", ans.get("provider_dispatch"), "sent")
            expect_eq(problems, "execute attempts", ans.get("attempts"), 1)
            expect_eq(problems, "dispatch delta (local aus)", result["dispatch_delta"],
                      {"local": 0, "openrouter": 1, "qoder": 0})
            details["local_off"] = result["record"]
            details["local_off_delta"] = result["dispatch_delta"]

            ok2, answer2, apply_problems2, _ = self.apply_provider({"WORKER_ROUTE_LOCAL_ENABLED": "true"})
            problems.extend(apply_problems2)
            details["enable_apply"] = {"persisted": answer2.get("persisted"), "revision": answer2.get("config_revision")}
            if ok2:
                self.wait_pool_settled(expect_routes=ROUTE_NAMES)
                snap2 = self.fetch_snapshot()
                status_routes2, _, config_routes2 = self.route_maps(snap2)
                expect_eq(problems, "Status-Routen nach local an", sorted(status_routes2), sorted(ROUTE_NAMES))
                expect_eq(problems, "config local enabled (wieder an)", config_routes2.get("local", {}).get("enabled"), True)
                expect_eq(problems, "config local pool (wieder an)", config_routes2.get("local", {}).get("pool"), True)
                order2 = self.cloud_order("req-b1-local-on")
                result2 = self.select_and_execute(order2, "local")
                problems.extend(result2["selection_problems"])
                ans2 = result2["answer"]
                expect_eq(problems, "execute provider (local an)", ans2.get("provider"), "local")
                expect_eq(problems, "execute status (local an)", ans2.get("status"), "ok")
                expect_eq(problems, "execute dispatch (local an)", ans2.get("provider_dispatch"), "sent")
                expect_eq(problems, "dispatch delta (local an)", result2["dispatch_delta"],
                          {"local": 1, "openrouter": 0, "qoder": 0})
                details["local_on"] = result2["record"]
                details["local_on_delta"] = result2["dispatch_delta"]
        self.add_check(
            "B1_single_route_disable_reactivate_local", "1",
            "Route local ueber worker_provider_update deaktivieren und reaktivieren (ohne Neustart), Auswahl wechselt mit",
            problems, details,
        )

    def phase_b2_openrouter(self) -> None:
        problems: list = []
        details: dict = {}
        ok, answer, apply_problems, _ = self.apply_provider({"WORKER_ROUTE_OPENROUTER_ENABLED": "false"})
        problems.extend(apply_problems)
        details["disable_apply"] = {"persisted": answer.get("persisted"), "revision": answer.get("config_revision")}
        if ok:
            self.wait_pool_settled(expect_routes=["local", "qoder"])
            snap = self.fetch_snapshot()
            status_routes, provider_routes, config_routes = self.route_maps(snap)
            expect_eq(problems, "Status-Routen nach openrouter aus", sorted(status_routes), ["local", "qoder"])
            expect_eq(problems, "Provider-Routen nach openrouter aus", sorted(provider_routes), ["local", "qoder"])
            expect_eq(problems, "config openrouter enabled", config_routes.get("openrouter", {}).get("enabled"), False)
            result = self.select_and_execute(self.cloud_order("req-b2-or-off"), "local")
            problems.extend(result["selection_problems"])
            expect_eq(problems, "execute provider (openrouter aus)", result["answer"].get("provider"), "local")
            expect_eq(problems, "dispatch delta (openrouter aus)", result["dispatch_delta"],
                      {"local": 1, "openrouter": 0, "qoder": 0})
            details["openrouter_off"] = result["record"]

            revision_before = self.revision
            gate_answer, gated, gate_problems = self.apply_expect_release_gate(
                "worker_provider_update", {"WORKER_ROUTE_OPENROUTER_ENABLED": "true"})
            problems.extend(gate_problems)
            details["release_gate"] = {"code": gate_answer.get("code"), "gated": gated}
            snap_gate = self.fetch_snapshot()
            status_gate, _, config_gate = self.route_maps(snap_gate)
            expect_eq(problems, "Status-Routen nach verweigerter Freigabe", sorted(status_gate), ["local", "qoder"])
            expect_eq(problems, "Revision nach verweigerter Freigabe", self.revision, revision_before)
            expect_eq(problems, "config openrouter enabled nach verweigerter Freigabe",
                      config_gate.get("openrouter", {}).get("enabled"), False)

            ok3, answer3, apply_problems3, _ = self.apply_provider(
                {"WORKER_ROUTE_OPENROUTER_ENABLED": "true"},
                release="qualification: OpenRouter-Route nach Deaktivierung wieder freigeben",
            )
            problems.extend(apply_problems3)
            details["enable_apply"] = {"persisted": answer3.get("persisted"), "revision": answer3.get("config_revision")}
            if ok3:
                self.wait_pool_settled(expect_routes=ROUTE_NAMES)
                snap3 = self.fetch_snapshot()
                status_routes3, provider_routes3, config_routes3 = self.route_maps(snap3)
                expect_eq(problems, "Status-Routen nach openrouter an", sorted(status_routes3), sorted(ROUTE_NAMES))
                expect_eq(problems, "config openrouter enabled (wieder an)", config_routes3.get("openrouter", {}).get("enabled"), True)
                expect_eq(problems, "openrouter available (wieder an)", status_routes3.get("openrouter", {}).get("available"), True)
                order = self.cloud_order("req-b2-or-on")
                result2 = self.select_and_execute(order, "local")
                problems.extend(result2["selection_problems"])
                expect_eq(problems, "execute provider (openrouter an, local Priority niedriger)",
                          result2["answer"].get("provider"), "local")
                expect_eq(problems, "dispatch delta (openrouter an)", result2["dispatch_delta"],
                          {"local": 1, "openrouter": 0, "qoder": 0})
                or_entry = (result2["selection_details"].get("status_routes") or {}).get("openrouter", {})
                expect_eq(problems, "openrouter eligible (wieder im Pool)", or_entry.get("eligible"), True)
                expect_eq(problems, "openrouter selected (local gewinnt)", or_entry.get("selected"), False)
                details["openrouter_on"] = result2["record"]
                details["openrouter_on_status"] = or_entry
        self.add_check(
            "B2_cloud_route_disable_and_release_gate_openrouter", "1",
            "OpenRouter-Route deaktivieren; Reaktivierung ohne operator_release wird abgelehnt (OPERATOR_RELEASE_REQUIRED), mit Freigabe uebernommen",
            problems, details,
        )

    def phase_b3_qoder(self) -> None:
        problems: list = []
        details: dict = {}
        ok, answer, apply_problems, _ = self.apply_provider({"WORKER_ROUTE_QODER_ENABLED": "false"})
        problems.extend(apply_problems)
        details["disable_apply"] = {"persisted": answer.get("persisted"), "revision": answer.get("config_revision")}
        if ok:
            self.wait_pool_settled(expect_routes=["local", "openrouter"])
            snap = self.fetch_snapshot()
            status_routes, provider_routes, config_routes = self.route_maps(snap)
            expect_eq(problems, "Status-Routen nach qoder aus", sorted(status_routes), ["local", "openrouter"])
            expect_eq(problems, "Provider-Routen nach qoder aus", sorted(provider_routes), ["local", "openrouter"])
            expect_eq(problems, "config qoder enabled", config_routes.get("qoder", {}).get("enabled"), False)
            result = self.select_and_execute(self.cloud_order("req-b3-qoder-off"), "local")
            problems.extend(result["selection_problems"])
            expect_eq(problems, "execute provider (qoder aus)", result["answer"].get("provider"), "local")
            expect_eq(problems, "dispatch delta (qoder aus)", result["dispatch_delta"],
                      {"local": 1, "openrouter": 0, "qoder": 0})
            details["qoder_off"] = result["record"]

            revision_before = self.revision
            gate_answer, gated, gate_problems = self.apply_expect_release_gate(
                "worker_provider_update", {"WORKER_ROUTE_QODER_ENABLED": "true"})
            problems.extend(gate_problems)
            details["release_gate"] = {"code": gate_answer.get("code"), "gated": gated}
            snap_gate = self.fetch_snapshot()
            status_gate, _, config_gate = self.route_maps(snap_gate)
            expect_eq(problems, "Status-Routen nach verweigerter Qoder-Freigabe", sorted(status_gate), ["local", "openrouter"])
            expect_eq(problems, "Revision nach verweigerter Qoder-Freigabe", self.revision, revision_before)
            expect_eq(problems, "config qoder enabled nach verweigerter Freigabe",
                      config_gate.get("qoder", {}).get("enabled"), False)

            ok3, answer3, apply_problems3, _ = self.apply_provider(
                {"WORKER_ROUTE_QODER_ENABLED": "true"},
                release="qualification: Qoder-Route gegen Fake-Adapter wieder freigeben",
            )
            problems.extend(apply_problems3)
            details["enable_apply"] = {"persisted": answer3.get("persisted"), "revision": answer3.get("config_revision")}
            if ok3:
                self.wait_pool_settled(expect_routes=ROUTE_NAMES)
                snap3 = self.fetch_snapshot()
                status_routes3, provider_routes3, config_routes3 = self.route_maps(snap3)
                expect_eq(problems, "Status-Routen nach qoder an", sorted(status_routes3), sorted(ROUTE_NAMES))
                expect_eq(problems, "Provider-Routen nach qoder an", sorted(provider_routes3), sorted(ROUTE_NAMES))
                expect_eq(problems, "config qoder enabled (wieder an)", config_routes3.get("qoder", {}).get("enabled"), True)
                qroute = status_routes3.get("qoder", {})
                details["qoder_after_reactivate"] = {
                    "available": qroute.get("available"),
                    "detail": qroute.get("detail"),
                    "priority": qroute.get("priority"),
                }
                expect_eq(problems, "qoder im Status vorhanden", "qoder" in status_routes3, True)
                expect_eq(problems, "qoder known", qroute.get("known"), True)
                result2 = self.select_and_execute(self.cloud_order("req-b3-qoder-on"), "local")
                problems.extend(result2["selection_problems"])
                expect_eq(problems, "execute provider (qoder an, local gewinnt)", result2["answer"].get("provider"), "local")
                expect_eq(problems, "dispatch delta (qoder an)", result2["dispatch_delta"],
                          {"local": 1, "openrouter": 0, "qoder": 0})
                details["qoder_on"] = result2["record"]
        self.add_check(
            "B3_qoder_route_disable_reactivate_mock_adapter", "1",
            "Qoder-Route (Fake-Adapter am Unix-Socket) deaktivieren und mit operator_release reaktivieren; kein Qoder-Dispatch (W-P2-8)",
            problems, details,
        )

    def phase_c1_all_disabled(self) -> None:
        problems: list = []
        details: dict = {}
        patch = {
            "WORKER_ROUTE_LOCAL_ENABLED": "false",
            "WORKER_ROUTE_OPENROUTER_ENABLED": "false",
            "WORKER_ROUTE_QODER_ENABLED": "false",
        }
        ok, answer, apply_problems, _ = self.apply_provider(patch)
        problems.extend(apply_problems)
        details["disable_all_apply"] = {"persisted": answer.get("persisted"), "revision": answer.get("config_revision")}
        if not ok:
            self.add_check(
                "C1_all_routes_disabled_no_eligible_no_dispatch", "2",
                "Alle Routen deaktiviert: MCP/Status/Admin funktionieren weiter; worker_execute -> NO_ELIGIBLE_MODEL ohne Dispatch/Reservierung/Doppelbuchung",
                problems, details,
            )
            return
        self.wait_pool_settled(expect_routes=[])
        snap = self.fetch_snapshot()
        status_routes, provider_routes, config_routes = self.route_maps(snap)
        expect_eq(problems, "Status-Routen alle aus", sorted(status_routes), [])
        expect_eq(problems, "Provider-Routen alle aus", sorted(provider_routes), [])
        expect_eq(problems, "Status-Routenliste leer", snap["status"].get("routes") or [], [])
        expect_eq(problems, "Provider-Liste leer", snap["providers"].get("providers") or [], [])
        expect_eq(problems, "config routes Anzahl", len(config_routes), 3)
        for name in ROUTE_NAMES:
            expect_eq(problems, f"config {name} enabled", config_routes.get(name, {}).get("enabled"), False)
        expect_eq(problems, "config_version bleibt lesbar", snap["config"].get("config_revision"), self.revision)
        details["read_tools_all_disabled"] = {
            "status_ok": bool(snap["status"]),
            "providers": snap["providers"].get("providers"),
            "config_routes": {n: {"enabled": config_routes[n].get("enabled"), "pool": config_routes[n].get("pool")} for n in config_routes},
        }
        # Admin write path while every route is disabled: global config update
        # set and clear, both runtime-applyable and not gated.
        ok_w, ans_w, probs_w, _ = self.apply_config_update({"WORKER_DEFAULT_OUTPUT_TOKENS": "4096"})
        problems.extend(probs_w)
        cfg_w = self._ans(self.call("worker_config_get"))
        if ok_w:
            expect_eq(problems, "default_output_tokens nach config_update",
                      (cfg_w.get("profile") or {}).get("default_output_tokens"), 4096)
        ok_w2, ans_w2, probs_w2, _ = self.apply_config_update({"WORKER_DEFAULT_OUTPUT_TOKENS": ""})
        problems.extend(probs_w2)
        cfg_w2 = self._ans(self.call("worker_config_get"))
        if ok_w2:
            expect_eq(problems, "default_output_tokens nach Entfernen des Overrides",
                      (cfg_w2.get("profile") or {}).get("default_output_tokens"), 8192)
        details["admin_write_all_disabled"] = {
            "config_update_set": {"ok": ok_w, "persisted": ans_w.get("persisted"), "revision": ans_w.get("config_revision")},
            "config_update_clear": {"ok": ok_w2, "persisted": ans_w2.get("persisted"), "revision": ans_w2.get("config_revision")},
        }

        # Hypothetical order while nothing is enabled: status and precheck
        # agree that no route is selected.
        sel_details, sel_problems = self.evaluate_selection(self.cloud_order("req-c1-sel"), None)
        problems.extend(sel_problems)
        details["selection_all_disabled"] = {
            "status_selected": sel_details.get("status_selected"),
            "precheck_selected": sel_details.get("precheck_selected"),
        }

        orders_before = len(self.history())
        usage_before = self.usage()
        stats_before = dispatch_counts(self.stub.stats())

        # 1) cloud order, 2) non-cloud order, 3) replay of the first id.
        first = self.execute_only(self.cloud_order("req-c1-no-route-1"))
        second = self.execute_only(self.local_order("req-c1-no-route-2"))
        third = self.execute_only(self.cloud_order("req-c1-no-route-1"))
        for label, result in (("cloud", first), ("local", second), ("replay", third)):
            ans = result["answer"]
            expect_eq(problems, f"{label}: status", ans.get("status"), "error")
            expect_eq(problems, f"{label}: error code", (ans.get("error") or {}).get("code"), "NO_ELIGIBLE_MODEL")
            expect_eq(problems, f"{label}: provider_dispatch", ans.get("provider_dispatch"), "not_sent")
            expect_eq(problems, f"{label}: attempts", ans.get("attempts"), 0)
            expect_eq(problems, f"{label}: duplicate", bool(ans.get("duplicate", False)), False)
            expect_eq(problems, f"{label}: dispatch delta", result["dispatch_delta"],
                      {"local": 0, "openrouter": 0, "qoder": 0})
            expect_eq(problems, f"{label}: usage orders unveraendert",
                      result["after_usage"].get("orders"), result["before_usage"].get("orders"))
        after_usage = self.usage()
        orders_after = len(self.history())
        expect_eq(problems, "keine neue Order in usage", after_usage.get("orders"), usage_before.get("orders"))
        expect_eq(problems, "keine neue Order in history", orders_after, orders_before)
        rejections_before = (usage_before.get("rejections") or {})
        rejections_after = (after_usage.get("rejections") or {})
        details["rejections"] = {
            "before": rejections_before.get("NO_ELIGIBLE_MODEL", 0),
            "after": rejections_after.get("NO_ELIGIBLE_MODEL", 0),
        }
        expect_eq(problems, "NO_ELIGIBLE_MODEL-Rejections +3",
                  rejections_after.get("NO_ELIGIBLE_MODEL", 0) - rejections_before.get("NO_ELIGIBLE_MODEL", 0), 3)
        expect_eq(problems, "duplicates unveraendert", after_usage.get("duplicates"), usage_before.get("duplicates"))
        wire_after = dispatch_counts(self.stub.stats())
        expect_eq(problems, "Stub-Dispatch unveraendert", wire_after, stats_before)
        for rid in ("req-c1-no-route-1", "req-c1-no-route-2"):
            found = self.history(request_id=rid)
            expect_eq(problems, f"history {rid} leer", found, [])
        details["all_disabled_executes"] = [first["record"], second["record"], third["record"]]
        details["usage_orders"] = {"before": usage_before.get("orders"), "after": after_usage.get("orders")}
        details["stub_dispatch"] = {"before": stats_before, "after": wire_after}
        self.add_check(
            "C1_all_routes_disabled_no_eligible_no_dispatch", "2",
            "Alle Routen deaktiviert: Lesetools und Admin-Write funktionieren; worker_execute -> NO_ELIGIBLE_MODEL, not_sent, attempts=0, kein Dispatch, keine Order/Reservierung, Replay ohne Doppelbuchung",
            problems, details,
        )

    def phase_d1_reactivate(self) -> None:
        problems: list = []
        details: dict = {}
        # From fully disabled: local first.
        ok, ans, probs, _ = self.apply_provider({"WORKER_ROUTE_LOCAL_ENABLED": "true"})
        problems.extend(probs)
        details["enable_local"] = {"ok": ok, "persisted": ans.get("persisted"), "revision": ans.get("config_revision")}
        if ok:
            self.wait_pool_settled(expect_routes=["local"])
            snap = self.fetch_snapshot()
            status_routes, _, config_routes = self.route_maps(snap)
            expect_eq(problems, "Routen nach local an", sorted(status_routes), ["local"])
            expect_eq(problems, "config local enabled", config_routes.get("local", {}).get("enabled"), True)
            r1 = self.select_and_execute(self.cloud_order("req-d1-local-only"), "local")
            problems.extend(r1["selection_problems"])
            expect_eq(problems, "provider local-only", r1["answer"].get("provider"), "local")
            expect_eq(problems, "delta local-only", r1["dispatch_delta"], {"local": 1, "openrouter": 0, "qoder": 0})
            details["local_only"] = r1["record"]

            ok2, ans2, probs2, _ = self.apply_provider(
                {"WORKER_ROUTE_OPENROUTER_ENABLED": "true"},
                release="qualification: OpenRouter aus vollstaendig deaktiviertem Zustand reaktivieren",
            )
            problems.extend(probs2)
            details["enable_openrouter"] = {"ok": ok2, "persisted": ans2.get("persisted"), "revision": ans2.get("config_revision")}
            if ok2:
                self.wait_pool_settled(expect_routes=["local", "openrouter"])
                snap2 = self.fetch_snapshot()
                status_routes2, _, config_routes2 = self.route_maps(snap2)
                expect_eq(problems, "Routen nach openrouter an", sorted(status_routes2), ["local", "openrouter"])
                expect_eq(problems, "config openrouter enabled", config_routes2.get("openrouter", {}).get("enabled"), True)
                expect_eq(problems, "openrouter available (D1)", status_routes2.get("openrouter", {}).get("available"), True)
                r2 = self.select_and_execute(self.cloud_order("req-d1-two-routes"), "local")
                problems.extend(r2["selection_problems"])
                expect_eq(problems, "provider two routes", r2["answer"].get("provider"), "local")
                expect_eq(problems, "delta two routes", r2["dispatch_delta"], {"local": 1, "openrouter": 0, "qoder": 0})
                details["two_routes"] = r2["record"]

                ok3, ans3, probs3, _ = self.apply_provider(
                    {"WORKER_ROUTE_QODER_ENABLED": "true"},
                    release="qualification: Qoder aus vollstaendig deaktiviertem Zustand reaktivieren",
                )
                problems.extend(probs3)
                details["enable_qoder"] = {"ok": ok3, "persisted": ans3.get("persisted"), "revision": ans3.get("config_revision")}
                if ok3:
                    self.wait_pool_settled(expect_routes=ROUTE_NAMES)
                    snap3 = self.fetch_snapshot()
                    status_routes3, _, config_routes3 = self.route_maps(snap3)
                    expect_eq(problems, "Routen nach qoder an", sorted(status_routes3), sorted(ROUTE_NAMES))
                    for name in ROUTE_NAMES:
                        expect_eq(problems, f"config {name} enabled (D1 Ende)", config_routes3.get(name, {}).get("enabled"), True)
                    qroute = status_routes3.get("qoder", {})
                    details["qoder_state"] = {"available": qroute.get("available"), "detail": qroute.get("detail")}
                    r3 = self.select_and_execute(self.cloud_order("req-d1-all-routes"), "local")
                    problems.extend(r3["selection_problems"])
                    expect_eq(problems, "provider all routes", r3["answer"].get("provider"), "local")
                    expect_eq(problems, "delta all routes", r3["dispatch_delta"], {"local": 1, "openrouter": 0, "qoder": 0})
                    details["all_routes"] = r3["record"]
        self.add_check(
            "D1_reactivate_from_all_disabled", "3",
            "Aus vollstaendig deaktiviertem Zustand einzelne Routen nacheinander reaktivieren (local, openrouter mit release, qoder mit release)",
            problems, details,
        )

    def order_scenario(self, cid: str, description: str, prios: dict,
                       expected_cloud: str, note_cloud_first: bool = False,
                       qoder_expected_rule: bool = False) -> None:
        problems: list = []
        details: dict = {"priorities": prios}
        ok, prio_problems, prio_details = self.set_priorities(prios)
        problems.extend(prio_problems)
        details["priority_details"] = prio_details
        if not ok:
            self.add_check(cid, "4,7", description, problems, details)
            return
        cloud_expected = expected_cloud
        if qoder_expected_rule:
            snap = self.fetch_snapshot()
            status_routes, _, _ = self.route_maps(snap)
            q_available = bool(status_routes.get("qoder", {}).get("available"))
            cloud_expected = "qoder" if q_available else "openrouter"
            details["qoder_available"] = q_available
            details["qoder_detail"] = status_routes.get("qoder", {}).get("detail")
            details["qoder_expected_rule"] = (
                "qoder available -> qoder; sonst openrouter (W-P2-8: Qoder-Probe unavailable)")
        details["expected_cloud"] = cloud_expected

        # Cloud order: status/precheck order selection must agree with execute.
        cloud = self.cloud_order("req-" + cid.lower() + "-cloud")
        result = self.select_and_execute(cloud, cloud_expected)
        problems.extend(result["selection_problems"])
        ans = result["answer"]
        expect_eq(problems, "execute provider (cloud)", ans.get("provider"), cloud_expected)
        expect_eq(problems, "execute dispatch (cloud)", ans.get("provider_dispatch"), "sent")
        expect_eq(problems, "execute attempts (cloud)", ans.get("attempts"), 1)
        if cloud_expected == "qoder":
            # A real Qoder answer is not confirmable as complete with the
            # stubbed stop semantics; the selection and dispatch still count.
            details["qoder_answer_status"] = ans.get("status")
            expect_true(problems, "qoder execute status", ans.get("status") in ("ok", "error"),
                        str(ans.get("status")))
            if ans.get("status") == "error":
                expect_eq(problems, "qoder finish semantics error", (ans.get("error") or {}).get("code"),
                          "OUTPUT_UNCONFIRMED")
        else:
            expect_eq(problems, "execute status (cloud)", ans.get("status"), "ok")
            expect_eq(problems, "execute result_status (cloud)", ans.get("result_status"), "complete")
        expected_delta = {"local": 0, "openrouter": 0, "qoder": 0}
        if cloud_expected in expected_delta:
            expected_delta[cloud_expected] = 1
        expect_eq(problems, "dispatch delta (cloud)", result["dispatch_delta"], expected_delta)
        details["cloud"] = result["record"]
        details["cloud_selection"] = {
            "status_selected": result["selection_details"].get("status_selected"),
            "precheck_selected": result["selection_details"].get("precheck_selected"),
            "status_routes": result["selection_details"].get("status_routes"),
        }
        if note_cloud_first:
            local_state = (result["selection_details"].get("status_routes") or {}).get("local", {})
            expect_eq(problems, "local available im cloud-first", local_state.get("available"), True)
            expect_eq(problems, "local eligible im cloud-first", local_state.get("eligible"), True)
            expect_eq(problems, "local selected im cloud-first", local_state.get("selected"), False)
        if qoder_expected_rule:
            q_state = (result["selection_details"].get("status_routes") or {}).get("qoder", {})
            details["qoder_status_route"] = q_state
            if details.get("qoder_available") is False:
                expect_true(problems, "qoder reasons enthalten unavailable",
                            "unavailable" in (q_state.get("reasons") or []), str(q_state.get("reasons")))

        # Non-cloud order in the same order: cloud routes must stay ineligible
        # and the local route serves the order.
        local_order = self.local_order("req-" + cid.lower() + "-local")
        result_local = self.select_and_execute(local_order, "local")
        problems.extend(result_local["selection_problems"])
        ans_local = result_local["answer"]
        expect_eq(problems, "execute provider (non-cloud)", ans_local.get("provider"), "local")
        expect_eq(problems, "execute status (non-cloud)", ans_local.get("status"), "ok")
        expect_eq(problems, "execute dispatch (non-cloud)", ans_local.get("provider_dispatch"), "sent")
        expect_eq(problems, "dispatch delta (non-cloud)", result_local["dispatch_delta"],
                  {"local": 1, "openrouter": 0, "qoder": 0})
        local_states = result_local["selection_details"].get("status_routes") or {}
        for cloud_name in CLOUD_ROUTES:
            if cloud_name in local_states:
                expect_true(problems, f"{cloud_name} cloud_not_allowed (non-cloud)",
                            "cloud_not_allowed" in (local_states[cloud_name].get("reasons") or []),
                            str(local_states[cloud_name].get("reasons")))
        details["non_cloud"] = result_local["record"]
        details["non_cloud_selection"] = {
            "status_selected": result_local["selection_details"].get("status_selected"),
            "precheck_selected": result_local["selection_details"].get("precheck_selected"),
        }
        self.add_check(cid, "4,7", description, problems, details)

    def phase_e_orders(self) -> None:
        self.order_scenario(
            "E1_order_local_openrouter_qoder",
            "Standardreihenfolge lokal -> OpenRouter -> Qoder (10/20/30): Status/Precheck-order und Execute waehlen lokal; Non-Cloud bleibt lokal",
            {"local": 10, "openrouter": 20, "qoder": 30}, "local",
        )
        self.order_scenario(
            "E2_order_openrouter_local_qoder",
            "Freie Reihenfolge OpenRouter -> lokal -> Qoder (OpenRouter 10, lokal 20, Qoder 30): Cloud-Auftrag waehlt OpenRouter, lokale Route bleibt verfuegbar; Status/Precheck/Execute konsistent",
            {"openrouter": 10, "local": 20, "qoder": 30}, "openrouter",
        )
        self.order_scenario(
            "E3_order_qoder_openrouter_local",
            "Reihenfolge Qoder -> OpenRouter -> lokal (Qoder 10, OpenRouter 20, lokal 30): Qoder konfigurierbar/priorisiert, im echten Prozess W-P2-8-unavailable -> OpenRouter gewinnt; Status/Precheck/Execute konsistent",
            {"qoder": 10, "openrouter": 20, "local": 30}, "openrouter",
            qoder_expected_rule=True,
        )
        self.order_scenario(
            "E4_cloud_first_openrouter_10_local_30",
            "Cloud-first: OpenRouter 10, lokal 30, Qoder 20: Cloud-Auftrag waehlt OpenRouter trotz verfuegbarer lokaler Route (Prioritaet 30); Status/Precheck/Execute konsistent, Non-Cloud bleibt lokal",
            {"openrouter": 10, "local": 30, "qoder": 20}, "openrouter",
            note_cloud_first=True,
        )

    def phase_e5_cloud_gates(self) -> None:
        problems: list = []
        details: dict = {"priorities": {"openrouter": 10, "local": 30, "qoder": 20}}
        ok, prio_problems, prio_details = self.set_priorities({"openrouter": 10, "local": 30, "qoder": 20})
        problems.extend(prio_problems)
        details["priority_details"] = prio_details
        if ok:
            # (a) cloud_allowed=false with explicit data class -> local.
            order_a = self.cloud_order("req-e5-no-cloud", cloud_allowed=False, data_class="synthetic")
            res_a = self.select_and_execute(order_a, "local")
            problems.extend(res_a["selection_problems"])
            expect_eq(problems, "a execute provider", res_a["answer"].get("provider"), "local")
            expect_eq(problems, "a execute status", res_a["answer"].get("status"), "ok")
            expect_eq(problems, "a dispatch delta", res_a["dispatch_delta"], {"local": 1, "openrouter": 0, "qoder": 0})
            a_states = res_a["selection_details"].get("status_routes") or {}
            for cloud_name in CLOUD_ROUTES:
                if cloud_name in a_states:
                    expect_true(problems, f"a {cloud_name} cloud_not_allowed",
                                "cloud_not_allowed" in (a_states[cloud_name].get("reasons") or []),
                                str(a_states[cloud_name].get("reasons")))
            details["a_no_cloud_allowed"] = res_a["record"]

            # (b) cloud_allowed=true without explicit data class -> local.
            order_b = self.cloud_order("req-e5-no-class", data_class=None)
            res_b = self.select_and_execute(order_b, "local")
            problems.extend(res_b["selection_problems"])
            expect_eq(problems, "b execute provider", res_b["answer"].get("provider"), "local")
            expect_eq(problems, "b execute status", res_b["answer"].get("status"), "ok")
            expect_eq(problems, "b dispatch delta", res_b["dispatch_delta"], {"local": 1, "openrouter": 0, "qoder": 0})
            b_states = res_b["selection_details"].get("status_routes") or {}
            for cloud_name in CLOUD_ROUTES:
                if cloud_name in b_states:
                    expect_true(problems, f"b {cloud_name} data_class_not_explicit",
                                "data_class_not_explicit" in (b_states[cloud_name].get("reasons") or []),
                                str(b_states[cloud_name].get("reasons")))
            details["b_no_data_class"] = res_b["record"]

            # (c) forbidden data class -> refused before any selection/reservation.
            order_d = self.cloud_order("req-e5-forbidden-class", data_class="business")
            sel_details, sel_problems = self.evaluate_selection(order_d, None)
            problems.extend(sel_problems)
            usage_before = self.usage()
            stats_before = dispatch_counts(self.stub.stats())
            res_d = self.execute_only(order_d)
            usage_after = self.usage()
            stats_after = dispatch_counts(self.stub.stats())
            ans_d = res_d["answer"]
            expect_eq(problems, "d status", ans_d.get("status"), "error")
            expect_eq(problems, "d error code", (ans_d.get("error") or {}).get("code"), "DATA_CLASS_BLOCKED")
            expect_eq(problems, "d provider_dispatch", ans_d.get("provider_dispatch"), "not_sent")
            expect_eq(problems, "d attempts", ans_d.get("attempts"), 0)
            expect_eq(problems, "d dispatch delta", res_d["dispatch_delta"], {"local": 0, "openrouter": 0, "qoder": 0})
            expect_eq(problems, "d usage orders unveraendert", usage_after.get("orders"), usage_before.get("orders"))
            expect_eq(problems, "d Stub-Dispatch unveraendert", stats_before, stats_after)
            rejections_before = usage_before.get("rejections") or {}
            rejections_after = usage_after.get("rejections") or {}
            expect_eq(problems, "d DATA_CLASS_BLOCKED-Rejections +1",
                      rejections_after.get("DATA_CLASS_BLOCKED", 0) - rejections_before.get("DATA_CLASS_BLOCKED", 0), 1)
            details["d_forbidden_class"] = {
                "record": res_d["record"],
                "status_selected": sel_details.get("status_selected"),
                "precheck_selected": sel_details.get("precheck_selected"),
                "status_routes": sel_details.get("status_routes"),
            }
        self.add_check(
            "E5_cloud_gates_unchanged", "4,8",
            "Cloud-Grenzen bleiben unveraendert (auch in Cloud-first-Reihenfolge): cloud_allowed=false, fehlende Datenklasse und verbotene Datenklasse blockieren Cloud-Auswahl/Dispatch; Status/Precheck/Execute konsistent",
            problems, details,
        )

    def phase_f1_no_restart(self) -> None:
        problems: list = []
        events = read_log_json_lines(self.main_log)
        started = sum(1 for event in events if event.get("msg") == "worker-mcp started")
        details = {
            "pid_initial": self.main_pid_initial,
            "pid_current": self.worker.pid,
            "worker_started_log_entries": started,
            "config_revision": self.revision,
            "health_ready": self.health_ready(),
            "restarts_so_far": self.restarts,
            "applied_revisions": self.revision,
        }
        expect_eq(problems, "PID unveraendert", self.worker.pid, self.main_pid_initial)
        expect_eq(problems, "worker-mcp started Eintraege", started, 1)
        expect_eq(problems, "restarts_so_far", self.restarts, 0)
        expect_true(problems, "config_revision > 0", self.revision > 0, str(self.revision))
        expect_eq(problems, "health /ready", self.health_ready(), True)
        expect_eq(problems, "worker process laeuft", self.worker.proc.poll(), None)
        self.add_check(
            "F1_no_restart_during_runtime_changes", "5",
            "Alle Laufzeit-Updates wirken ohne Prozessneustart: gleiche PID, genau ein worker-mcp-started-Log, Revision fortgeschritten, Health ok",
            problems, details,
        )

    def phase_g1_persist_order(self) -> None:
        persist: list = []
        effective: list = []
        details: dict = {}
        prios = {"openrouter": 10, "local": 30, "qoder": 20}
        ok, prio_problems, prio_details = self.set_priorities(prios)
        persist.extend(prio_problems)
        details["persist_apply"] = prio_details
        if not ok:
            self.add_check(
                "G1a_persist_overrides_across_restart", "6",
                "Cloud-first-Prioritaeten werden mit persisted:true in WORKER_CONFIG_FILE gespeichert",
                persist, details,
            )
            self.add_check(
                "G1b_cloud_first_effective_after_restart", "6",
                "Cloud-first-Reihenfolge ist nach Neustart wirksam und wird ausgefuehrt",
                effective, details,
            )
            return
        revision_before_restart = self.revision
        cfg_before = self._ans(self.call("worker_config_get"))
        overrides_before = cfg_before.get("overrides") or {}
        expect_eq(persist, "overrides openrouter priority", overrides_before.get("WORKER_ROUTE_OPENROUTER_PRIORITY"), "10")
        expect_eq(persist, "overrides local priority", overrides_before.get("WORKER_ROUTE_LOCAL_PRIORITY"), "30")
        expect_eq(persist, "overrides qoder priority", overrides_before.get("WORKER_ROUTE_QODER_PRIORITY"), "20")
        details["before_restart"] = {
            "revision": revision_before_restart,
            "overrides": overrides_before,
            "updated_by": cfg_before.get("config_updated_by"),
            "updated_at": cfg_before.get("config_updated_at"),
        }

        restart_info = self.restart_main_worker(ROUTE_NAMES)
        details["restart"] = restart_info
        expect_true(persist, "neue PID nach Neustart", restart_info["new_pid"] != restart_info["old_pid"],
                    f"{restart_info['old_pid']} -> {restart_info['new_pid']}")
        expect_eq(persist, "worker-mcp started Eintraege nach Neustart 1", self.worker_started_count(), 2)

        snap = self.fetch_snapshot()
        status_routes, provider_routes, config_routes = self.route_maps(snap)
        expect_eq(persist, "Revision nach Neustart", snap["config"].get("config_revision"), revision_before_restart)
        expect_eq(persist, "config_file nach Neustart", snap["config"].get("config_file"), str(self.config_file))
        overrides_after = snap["config"].get("overrides") or {}
        expect_eq(persist, "overrides nach Neustart", overrides_after, overrides_before)
        expect_eq(persist, "updated_by nach Neustart", snap["config"].get("config_updated_by"), CLIENT_NAME)
        expect_eq(persist, "Status-Routen nach Neustart", sorted(status_routes), sorted(ROUTE_NAMES))
        for name, value in prios.items():
            expect_eq(persist, f"status priority {name} nach Neustart", status_routes.get(name, {}).get("priority"), value)
            expect_eq(persist, f"providers priority {name} nach Neustart", provider_routes.get(name, {}).get("priority"), value)
            expect_eq(persist, f"config priority {name} nach Neustart", config_routes.get(name, {}).get("priority"), value)
        expect_eq(persist, "local available nach Neustart", status_routes.get("local", {}).get("available"), True)
        expect_eq(persist, "openrouter available nach Neustart", status_routes.get("openrouter", {}).get("available"), True)
        details["qoder_after_restart"] = {
            "available": status_routes.get("qoder", {}).get("available"),
            "detail": status_routes.get("qoder", {}).get("detail"),
        }
        details["after_restart"] = {
            "revision": snap["config"].get("config_revision"),
            "status_priorities": {n: status_routes[n].get("priority") for n in status_routes},
            "overrides": overrides_after,
        }

        cloud = self.cloud_order("req-g1-post-restart-cloud")
        res_cloud = self.select_and_execute(cloud, "openrouter")
        effective.extend(res_cloud["selection_problems"])
        expect_eq(effective, "post-restart cloud provider", res_cloud["answer"].get("provider"), "openrouter")
        expect_eq(effective, "post-restart cloud status", res_cloud["answer"].get("status"), "ok")
        expect_eq(effective, "post-restart cloud delta", res_cloud["dispatch_delta"],
                  {"local": 0, "openrouter": 1, "qoder": 0})
        details["post_restart_cloud"] = res_cloud["record"]

        local = self.local_order("req-g1-post-restart-local")
        res_local = self.select_and_execute(local, "local")
        effective.extend(res_local["selection_problems"])
        expect_eq(effective, "post-restart local provider", res_local["answer"].get("provider"), "local")
        expect_eq(effective, "post-restart local delta", res_local["dispatch_delta"],
                  {"local": 1, "openrouter": 0, "qoder": 0})
        details["post_restart_local"] = res_local["record"]
        self.add_check(
            "G1a_persist_overrides_across_restart", "6",
            "Cloud-first-Prioritaeten bestehen mit persisted:true in WORKER_CONFIG_FILE: Revision, Overrides, updated_by, Prioritaeten und Routen nach Neustart identisch",
            persist, details,
        )
        self.add_check(
            "G1b_cloud_first_effective_after_restart", "6",
            "Cloud-first-Reihenfolge ist nach Neustart wirksam: Execute waehlt bei Cloud-Auftrag OpenRouter und bei Non-Cloud-Auftrag lokal (Status/Precheck/Execute konsistent)",
            effective, details,
        )

    def phase_g2_persist_enabled(self) -> None:
        persist: list = []
        order_problems: list = []
        details: dict = {}
        ok, ans, probs, _ = self.apply_provider({
            "WORKER_ROUTE_LOCAL_ENABLED": "false",
            "WORKER_ROUTE_QODER_ENABLED": "false",
        })
        persist.extend(probs)
        details["disable_apply"] = {"ok": ok, "persisted": ans.get("persisted"), "revision": ans.get("config_revision")}
        if not ok:
            self.add_check(
                "G2a_persist_enabled_state_across_restart", "6",
                "ENABLED-Zustaende (local/qoder aus, nur OpenRouter aktiv) ueberleben Neustart",
                persist, details,
            )
            self.add_check(
                "G2b_order_after_restart_reactivation", "6",
                "Reihenfolge bleibt nach Neustart und Reaktivierung einzelner Routen erhalten",
                order_problems, details,
            )
            return
        self.wait_pool_settled(expect_routes=["openrouter"])
        revision_before = self.revision
        snap_before = self.fetch_snapshot()
        status_before, _, config_before = self.route_maps(snap_before)
        expect_eq(persist, "Routen vor Neustart 2", sorted(status_before), ["openrouter"])
        expect_eq(persist, "config local enabled vor Neustart 2", config_before.get("local", {}).get("enabled"), False)
        expect_eq(persist, "config qoder enabled vor Neustart 2", config_before.get("qoder", {}).get("enabled"), False)
        details["before_restart"] = {
            "revision": revision_before,
            "overrides": snap_before["config"].get("overrides"),
            "routes": sorted(status_before),
        }
        # Pre-restart sanity: cloud works on openrouter, non-cloud has no route.
        pre_cloud = self.select_and_execute(self.cloud_order("req-g2-pre-cloud"), "openrouter")
        persist.extend(pre_cloud["selection_problems"])
        expect_eq(persist, "pre-restart cloud provider", pre_cloud["answer"].get("provider"), "openrouter")
        expect_eq(persist, "pre-restart cloud delta", pre_cloud["dispatch_delta"],
                  {"local": 0, "openrouter": 1, "qoder": 0})
        pre_local = self.select_and_execute(self.local_order("req-g2-pre-local"), None)
        persist.extend(pre_local["selection_problems"])
        expect_eq(persist, "pre-restart non-cloud error", (pre_local["answer"].get("error") or {}).get("code"),
                  "NO_ELIGIBLE_MODEL")
        expect_eq(persist, "pre-restart non-cloud delta", pre_local["dispatch_delta"],
                  {"local": 0, "openrouter": 0, "qoder": 0})
        details["pre_restart"] = {"cloud": pre_cloud["record"], "local": pre_local["record"]}

        restart_info = self.restart_main_worker(["openrouter"])
        details["restart"] = restart_info
        expect_true(persist, "neue PID nach Neustart 2", restart_info["new_pid"] != restart_info["old_pid"],
                    f"{restart_info['old_pid']} -> {restart_info['new_pid']}")
        expect_eq(persist, "worker-mcp started Eintraege nach Neustart 2", self.worker_started_count(), 3)

        snap = self.fetch_snapshot()
        status_routes, provider_routes, config_routes = self.route_maps(snap)
        expect_eq(persist, "Revision nach Neustart 2", snap["config"].get("config_revision"), revision_before)
        expect_eq(persist, "Routen nach Neustart 2", sorted(status_routes), ["openrouter"])
        expect_eq(persist, "Provider nach Neustart 2", sorted(provider_routes), ["openrouter"])
        expect_eq(persist, "config local enabled nach Neustart 2", config_routes.get("local", {}).get("enabled"), False)
        expect_eq(persist, "config qoder enabled nach Neustart 2", config_routes.get("qoder", {}).get("enabled"), False)
        expect_eq(persist, "config openrouter enabled nach Neustart 2", config_routes.get("openrouter", {}).get("enabled"), True)
        overrides = snap["config"].get("overrides") or {}
        expect_eq(persist, "override local enabled", overrides.get("WORKER_ROUTE_LOCAL_ENABLED"), "false")
        expect_eq(persist, "override qoder enabled", overrides.get("WORKER_ROUTE_QODER_ENABLED"), "false")
        expect_eq(persist, "override openrouter priority", overrides.get("WORKER_ROUTE_OPENROUTER_PRIORITY"), "10")
        expect_eq(persist, "override local priority", overrides.get("WORKER_ROUTE_LOCAL_PRIORITY"), "30")
        expect_eq(persist, "override qoder priority", overrides.get("WORKER_ROUTE_QODER_PRIORITY"), "20")
        details["after_restart"] = {
            "revision": snap["config"].get("config_revision"),
            "routes": sorted(status_routes),
            "config_routes": {n: {"enabled": config_routes[n].get("enabled"), "priority": config_routes[n].get("priority")} for n in config_routes},
            "overrides": overrides,
        }

        post_cloud = self.select_and_execute(self.cloud_order("req-g2-post-cloud"), "openrouter")
        persist.extend(post_cloud["selection_problems"])
        expect_eq(persist, "post-restart cloud provider", post_cloud["answer"].get("provider"), "openrouter")
        expect_eq(persist, "post-restart cloud delta", post_cloud["dispatch_delta"],
                  {"local": 0, "openrouter": 1, "qoder": 0})
        post_local = self.select_and_execute(self.local_order("req-g2-post-local"), None)
        persist.extend(post_local["selection_problems"])
        expect_eq(persist, "post-restart non-cloud error", (post_local["answer"].get("error") or {}).get("code"),
                  "NO_ELIGIBLE_MODEL")
        expect_eq(persist, "post-restart non-cloud delta", post_local["dispatch_delta"],
                  {"local": 0, "openrouter": 0, "qoder": 0})
        details["post_restart"] = {"cloud": post_cloud["record"], "local": post_local["record"]}

        # Reactivation after restart: local first (no release), then qoder (release).
        ok_l, ans_l, probs_l, _ = self.apply_provider({"WORKER_ROUTE_LOCAL_ENABLED": "true"})
        persist.extend(probs_l)
        details["reactivate_local"] = {"ok": ok_l, "persisted": ans_l.get("persisted"), "revision": ans_l.get("config_revision")}
        if ok_l:
            self.wait_pool_settled(expect_routes=["local", "openrouter"])
            snap2 = self.fetch_snapshot()
            status2, _, config2 = self.route_maps(snap2)
            expect_eq(persist, "Routen nach local-Reaktivierung", sorted(status2), ["local", "openrouter"])
            expect_eq(persist, "config local enabled nach Reaktivierung", config2.get("local", {}).get("enabled"), True)
            order = self.cloud_order("req-g2-after-reactivate-local")
            res = self.select_and_execute(order, "openrouter")
            order_problems.extend(res["selection_problems"])
            expect_eq(order_problems, "provider nach local-Reaktivierung (openrouter 10 < local 30)",
                      res["answer"].get("provider"), "openrouter")
            expect_eq(order_problems, "delta nach local-Reaktivierung", res["dispatch_delta"],
                      {"local": 0, "openrouter": 1, "qoder": 0})
            details["after_reactivate_local"] = res["record"]

            ok_q, ans_q, probs_q, _ = self.apply_provider(
                {"WORKER_ROUTE_QODER_ENABLED": "true"},
                release="qualification: Qoder nach Neustart aus deaktiviertem Zustand reaktivieren",
            )
            persist.extend(probs_q)
            details["reactivate_qoder"] = {"ok": ok_q, "persisted": ans_q.get("persisted"), "revision": ans_q.get("config_revision")}
            if ok_q:
                self.wait_pool_settled(expect_routes=ROUTE_NAMES)
                snap3 = self.fetch_snapshot()
                status3, _, config3 = self.route_maps(snap3)
                expect_eq(persist, "Routen nach qoder-Reaktivierung", sorted(status3), sorted(ROUTE_NAMES))
                expect_eq(persist, "config qoder enabled nach Reaktivierung", config3.get("qoder", {}).get("enabled"), True)
                for name, value in (("openrouter", 10), ("local", 30), ("qoder", 20)):
                    expect_eq(persist, f"status priority {name} nach Reaktivierung", status3.get(name, {}).get("priority"), value)
                details["qoder_after_reactivate"] = {
                    "available": status3.get("qoder", {}).get("available"),
                    "detail": status3.get("qoder", {}).get("detail"),
                }
        self.add_check(
            "G2a_persist_enabled_state_across_restart", "6",
            "ENABLED-Zustaende ueberleben Neustart: local+qoder aus, nur OpenRouter aktiv; Revision/Overrides/Route-Set nach Neustart identisch; Cloud-Auftrag auf OpenRouter, Non-Cloud ohne Route (NO_ELIGIBLE_MODEL)",
            persist, details,
        )
        self.add_check(
            "G2b_order_after_restart_reactivation", "6",
            "Reihenfolge bleibt nach Neustart und Reaktivierung erhalten: nach local-Reaktivierung gewinnt OpenRouter (10) vor lokal (30); Qoder-Reaktivierung aendert die Prioritaeten nicht",
            order_problems, details,
        )

    def phase_h1_cloud_failure(self) -> None:
        problems: list = []
        details: dict = {}
        ok, _, prio_problems, _ = self.apply_provider({
            "WORKER_ROUTE_OPENROUTER_PRIORITY": "10",
            "WORKER_ROUTE_LOCAL_PRIORITY": "30",
            "WORKER_ROUTE_QODER_PRIORITY": "20",
        })
        problems.extend(prio_problems)
        if ok:
            self.wait_pool_settled(expect_routes=ROUTE_NAMES)
        self.stub.set_behavior(openrouter="error500", local="ok", qoder="ok")
        order = self.cloud_order("req-h1-cloud-fail")
        result = self.select_and_execute(order, "openrouter")
        problems.extend(result["selection_problems"])
        ans = result["answer"]
        details["first_attempt"] = result["record"]
        expect_eq(problems, "status", ans.get("status"), "error")
        expect_eq(problems, "error code", (ans.get("error") or {}).get("code"), "PROVIDER_UNAVAILABLE")
        expect_eq(problems, "provider", ans.get("provider"), "openrouter")
        expect_eq(problems, "model", ans.get("model"), OR_MODEL)
        expect_eq(problems, "provider_dispatch", ans.get("provider_dispatch"), "sent")
        expect_eq(problems, "attempts", ans.get("attempts"), 1)
        expect_eq(problems, "dispatch delta (kein Fallback auf lokal)", result["dispatch_delta"],
                  {"local": 0, "openrouter": 1, "qoder": 0})
        expect_eq(problems, "usage orders +1", result["after_usage"].get("orders"),
                  (result["before_usage"].get("orders") or 0) + 1)
        details["first_delta"] = result["dispatch_delta"]

        # Replay the same request id: the held attempt must never be resent and
        # must not fall back to another route.
        replay = self.execute_only(order)
        rans = replay["answer"]
        details["replay"] = replay["record"]
        expect_eq(problems, "replay status", rans.get("status"), "error")
        expect_eq(problems, "replay error code", (rans.get("error") or {}).get("code"), "UNRESOLVED_BILLING")
        expect_eq(problems, "replay duplicate", bool(rans.get("duplicate", False)), True)
        expect_eq(problems, "replay provider_dispatch", rans.get("provider_dispatch"), "unknown")
        expect_eq(problems, "replay dispatch delta", replay["dispatch_delta"],
                  {"local": 0, "openrouter": 0, "qoder": 0})
        expect_eq(problems, "replay usage orders unveraendert", replay["after_usage"].get("orders"),
                  replay["before_usage"].get("orders"))
        expect_eq(problems, "replay duplicates +1", (replay["after_usage"].get("duplicates") or 0),
                  (replay["before_usage"].get("duplicates") or 0) + 1)

        hist = self.history(request_id="req-h1-cloud-fail")
        details["history"] = hist
        expect_eq(problems, "history Eintraege", len(hist), 1)
        if len(hist) == 1:
            entry = hist[0]
            expect_eq(problems, "history status", entry.get("status"), "unresolved")
            attempts = entry.get("attempts") or []
            expect_eq(problems, "history attempts", len(attempts), 1)
            if attempts:
                expect_eq(problems, "history attempt provider", attempts[0].get("provider"), "openrouter")
                expect_eq(problems, "history attempt state", attempts[0].get("state"), "held")
                expect_eq(problems, "history attempt error", attempts[0].get("error_code"), "PROVIDER_UNAVAILABLE")
        self.stub.set_behavior(openrouter="ok", local="ok", qoder="ok")
        self.add_check(
            "H1_no_fallback_after_cloud_dispatch_failure", "8",
            "Cloud-first OpenRouter-Fehler nach Dispatch (HTTP 500): kein Fallback auf lokale Route, ein Attempt; Replay liefert UNRESOLVED_BILLING/duplicate ohne erneuten Versand oder Doppelbuchung",
            problems, details,
        )

    def phase_h2_local_failure(self) -> None:
        problems: list = []
        details: dict = {}
        ok, prio_problems, _ = self.set_priorities({"local": 10, "openrouter": 20, "qoder": 30})
        problems.extend(prio_problems)
        self.stub.set_behavior(local="error500", openrouter="ok", qoder="ok")
        order = self.cloud_order("req-h2-local-fail")
        result = self.select_and_execute(order, "local")
        problems.extend(result["selection_problems"])
        ans = result["answer"]
        details["first_attempt"] = result["record"]
        expect_eq(problems, "status", ans.get("status"), "error")
        expect_eq(problems, "error code", (ans.get("error") or {}).get("code"), "PROVIDER_UNAVAILABLE")
        expect_eq(problems, "provider", ans.get("provider"), "local")
        expect_eq(problems, "provider_dispatch", ans.get("provider_dispatch"), "sent")
        expect_eq(problems, "attempts", ans.get("attempts"), 1)
        expect_eq(problems, "dispatch delta (kein Fallback auf OpenRouter)", result["dispatch_delta"],
                  {"local": 1, "openrouter": 0, "qoder": 0})
        details["first_delta"] = result["dispatch_delta"]

        replay = self.execute_only(order)
        rans = replay["answer"]
        details["replay"] = replay["record"]
        expect_eq(problems, "replay duplicate", bool(rans.get("duplicate", False)), True)
        expect_eq(problems, "replay status", rans.get("status"), "error")
        expect_eq(problems, "replay error code", (rans.get("error") or {}).get("code"), "PROVIDER_UNAVAILABLE")
        expect_eq(problems, "replay provider", rans.get("provider"), "local")
        expect_eq(problems, "replay dispatch delta", replay["dispatch_delta"],
                  {"local": 0, "openrouter": 0, "qoder": 0})
        expect_eq(problems, "replay usage orders unveraendert", replay["after_usage"].get("orders"),
                  replay["before_usage"].get("orders"))
        expect_eq(problems, "replay duplicates +1", (replay["after_usage"].get("duplicates") or 0),
                  (replay["before_usage"].get("duplicates") or 0) + 1)

        hist = self.history(request_id="req-h2-local-fail")
        details["history"] = hist
        expect_eq(problems, "history Eintraege", len(hist), 1)
        if len(hist) == 1:
            entry = hist[0]
            expect_eq(problems, "history status", entry.get("status"), "failed")
            attempts = entry.get("attempts") or []
            expect_eq(problems, "history attempts", len(attempts), 1)
            if attempts:
                expect_eq(problems, "history attempt provider", attempts[0].get("provider"), "local")
                expect_eq(problems, "history attempt state", attempts[0].get("state"), "booked")
                expect_eq(problems, "history attempt error", attempts[0].get("error_code"), "PROVIDER_UNAVAILABLE")
        self.stub.set_behavior(openrouter="ok", local="ok", qoder="ok")
        self.add_check(
            "H2_no_fallback_after_local_dispatch_failure", "8",
            "Lokal-first: lokaler Fehler nach Dispatch (HTTP 500) bei cloud_allowed-Auftrag: kein Ersatz durch OpenRouter, ein Attempt; Replay aus Buchung, kein erneuter Versand",
            problems, details,
        )

    def phase_h3_timeout(self) -> None:
        problems: list = []
        details: dict = {}
        ok, prio_problems, _ = self.set_priorities({"local": 10, "openrouter": 20, "qoder": 30})
        problems.extend(prio_problems)
        self.stub.set_behavior(local="delay", openrouter="ok", qoder="ok", delay_ms=1500)
        order = self.cloud_order("req-h3-timeout", timeout_ms=500)
        result = self.select_and_execute(order, "local")
        problems.extend(result["selection_problems"])
        ans = result["answer"]
        details["first_attempt"] = result["record"]
        expect_eq(problems, "status", ans.get("status"), "error")
        expect_eq(problems, "error code", (ans.get("error") or {}).get("code"), "PROVIDER_TIMEOUT")
        expect_eq(problems, "provider", ans.get("provider"), "local")
        expect_eq(problems, "provider_dispatch (unklar)", ans.get("provider_dispatch"), "possibly_sent")
        expect_eq(problems, "attempts", ans.get("attempts"), 1)
        expect_eq(problems, "dispatch delta (kein Fallback auf OpenRouter)", result["dispatch_delta"],
                  {"local": 1, "openrouter": 0, "qoder": 0})
        details["first_delta"] = result["dispatch_delta"]

        replay = self.execute_only(order)
        rans = replay["answer"]
        details["replay"] = replay["record"]
        expect_eq(problems, "replay status", rans.get("status"), "error")
        # The local adapter reports a verified zero cost even on a timeout, so
        # the failed attempt is booked with 0 USD and the stored failure is
        # replayed; no second dispatch happens.
        expect_eq(problems, "replay error code", (rans.get("error") or {}).get("code"), "PROVIDER_TIMEOUT")
        expect_eq(problems, "replay duplicate", bool(rans.get("duplicate", False)), True)
        expect_eq(problems, "replay provider", rans.get("provider"), "local")
        expect_eq(problems, "replay provider_dispatch", rans.get("provider_dispatch"), "possibly_sent")
        expect_eq(problems, "replay dispatch delta", replay["dispatch_delta"],
                  {"local": 0, "openrouter": 0, "qoder": 0})
        expect_eq(problems, "replay usage orders unveraendert", replay["after_usage"].get("orders"),
                  replay["before_usage"].get("orders"))
        expect_eq(problems, "replay duplicates +1", (replay["after_usage"].get("duplicates") or 0),
                  (replay["before_usage"].get("duplicates") or 0) + 1)

        hist = self.history(request_id="req-h3-timeout")
        details["history"] = hist
        expect_eq(problems, "history Eintraege", len(hist), 1)
        if len(hist) == 1:
            entry = hist[0]
            expect_eq(problems, "history status", entry.get("status"), "failed")
            attempts = entry.get("attempts") or []
            expect_eq(problems, "history attempts", len(attempts), 1)
            if attempts:
                expect_eq(problems, "history attempt provider", attempts[0].get("provider"), "local")
                expect_eq(problems, "history attempt state", attempts[0].get("state"), "booked")
                expect_eq(problems, "history attempt error", attempts[0].get("error_code"), "PROVIDER_TIMEOUT")
                expect_eq(problems, "history attempt reported cost (verifiziert 0)",
                          attempts[0].get("reported_nano"), 0)
        self.stub.set_behavior(local="ok", openrouter="ok", qoder="ok")
        self.add_check(
            "H3_no_fallback_after_unclear_dispatch_timeout", "8",
            "Lokal-first mit cloud_allowed und verfuegbarer Cloud-Route: Timeout nach begonnenem Dispatch (possibly_sent): kein Fallback auf OpenRouter, ein Attempt; Replay liefert das gespeicherte Fehlerergebnis (duplicate) ohne Resend; Buchung verifiziert 0 USD",
            problems, details,
        )

    def phase_h4_success_replay(self) -> None:
        problems: list = []
        details: dict = {}
        ok, prio_problems, _ = self.set_priorities({"openrouter": 10, "local": 30, "qoder": 20})
        problems.extend(prio_problems)
        self.stub.set_behavior(openrouter="ok", local="ok", qoder="ok")
        order = self.cloud_order("req-h4-success")
        result = self.select_and_execute(order, "openrouter")
        problems.extend(result["selection_problems"])
        ans = result["answer"]
        details["first_attempt"] = result["record"]
        expect_eq(problems, "status", ans.get("status"), "ok")
        expect_eq(problems, "provider", ans.get("provider"), "openrouter")
        expect_eq(problems, "provider_dispatch", ans.get("provider_dispatch"), "sent")
        expect_eq(problems, "attempts", ans.get("attempts"), 1)
        expect_eq(problems, "dispatch delta", result["dispatch_delta"], {"local": 0, "openrouter": 1, "qoder": 0})

        usage_before = self.usage()
        stats_before = dispatch_counts(self.stub.stats())
        replay = self.execute_only(order)
        usage_after = self.usage()
        stats_after = dispatch_counts(self.stub.stats())
        rans = replay["answer"]
        details["replay"] = replay["record"]
        expect_eq(problems, "replay status ok", rans.get("status"), "ok")
        expect_eq(problems, "replay duplicate", bool(rans.get("duplicate", False)), True)
        expect_eq(problems, "replay provider", rans.get("provider"), "openrouter")
        expect_eq(problems, "replay provider_dispatch", rans.get("provider_dispatch"), "sent")
        expect_eq(problems, "replay dispatch delta", delta_counts(stats_before, stats_after),
                  {"local": 0, "openrouter": 0, "qoder": 0})
        expect_eq(problems, "replay usage orders unveraendert", usage_after.get("orders"), usage_before.get("orders"))
        expect_eq(problems, "replay duplicates +1", (usage_after.get("duplicates") or 0),
                  (usage_before.get("duplicates") or 0) + 1)
        expect_eq(problems, "replay completed unveraendert", usage_after.get("completed"), usage_before.get("completed"))

        hist = self.history(request_id="req-h4-success")
        details["history"] = hist
        expect_eq(problems, "history Eintraege", len(hist), 1)
        if len(hist) == 1:
            entry = hist[0]
            expect_eq(problems, "history status", entry.get("status"), "completed")
            attempts = entry.get("attempts") or []
            expect_eq(problems, "history attempts", len(attempts), 1)
            if attempts:
                expect_eq(problems, "history attempt provider", attempts[0].get("provider"), "openrouter")
                expect_eq(problems, "history attempt state", attempts[0].get("state"), "booked")
        self.add_check(
            "H4_no_double_booking_on_success_replay", "8",
            "Erfolgreicher Cloud-first-Auftrag: Replay mit gleicher request_id liefert duplicate, keinen zweiten Dispatch und keine zweite Buchung (usage/history unveraendert)",
            problems, details,
        )

    def phase_i1_ledger(self) -> None:
        problems: list = []
        details: dict = {}
        orders = self.history()
        usage = self.usage()
        details["history_orders"] = len(orders)
        details["dispatched_observed"] = len(self.dispatch_records)
        expect_eq(problems, "history-Orders == beobachtete Dispatches", len(orders), len(self.dispatch_records))
        expect_eq(problems, "usage-Orders == history-Orders", usage.get("orders"), len(orders))
        attempts_total = 0
        held_attempts = 0
        for entry in orders:
            attempts = entry.get("attempts") or []
            attempts_total += len(attempts)
            expect_eq(problems, f"genau ein Attempt fuer {entry.get('request_id')}", len(attempts), 1)
            for attempt in attempts:
                if attempt.get("state") == "held":
                    held_attempts += 1
        expect_eq(problems, "Summe Attempts == Orders", attempts_total, len(orders))
        details["attempts_total"] = attempts_total
        details["held_attempts_history"] = held_attempts
        details["usage"] = {
            "orders": usage.get("orders"), "completed": usage.get("completed"),
            "failed": usage.get("failed"), "unresolved": usage.get("unresolved"),
            "in_progress": usage.get("in_progress"), "duplicates": usage.get("duplicates"),
            "rejections": usage.get("rejections"),
        }
        expect_eq(problems, "usage-Summe == orders",
                  (usage.get("completed") or 0) + (usage.get("failed") or 0) +
                  (usage.get("unresolved") or 0) + (usage.get("in_progress") or 0), len(orders))
        details["request_ids"] = [entry.get("request_id") for entry in orders]

        # Stop the worker and verify the ledger with the built-in verify command.
        self.worker.stop()
        self.worker = None
        self.api = None
        verify = run_cmd([self.worker_binary, "verify", str(self.db_path)], timeout=60)
        details["verify_command"] = [str(self.worker_binary), "verify", str(self.db_path)]
        details["verify_exit"] = verify.returncode
        details["verify_stdout"] = verify.stdout.strip().splitlines()
        expect_eq(problems, "verify exit", verify.returncode, 0)
        parsed: dict = {}
        attempts_map: dict = {}
        reservations_map: dict = {}
        for line in verify.stdout.splitlines():
            if "=" not in line:
                continue
            key, value = line.split("=", 1)
            if key.startswith("attempts_"):
                attempts_map[key[len("attempts_"):]] = int(value)
            elif key.startswith("reservations_"):
                reservations_map[key[len("reservations_"):]] = int(value)
            elif key in ("requests", "schema_version"):
                parsed[key] = int(value)
            else:
                parsed[key] = value
        details["verify"] = {
            "requests": parsed.get("requests"), "schema_version": parsed.get("schema_version"),
            "journal_mode": parsed.get("journal_mode"), "integrity": parsed.get("integrity"),
            "attempts": attempts_map, "reservations": reservations_map,
        }
        expect_eq(problems, "verify integrity", parsed.get("integrity"), "ok")
        expect_eq(problems, "verify schema_version", parsed.get("schema_version"), 3)
        expect_eq(problems, "verify journal_mode", parsed.get("journal_mode"), "wal")
        expect_eq(problems, "verify requests == history-Orders", parsed.get("requests"), len(orders))
        expect_eq(problems, "verify Summe attempts == requests", sum(attempts_map.values()), len(orders))
        expect_eq(problems, "verify attempts held == history held", attempts_map.get("held", 0), held_attempts)
        # Every attempt with a USD bound (OpenRouter) creates two reservation
        # rows (month window and request window); local attempts are verified
        # zero and create none.
        openrouter_attempts = sum(
            1 for entry in orders for attempt in (entry.get("attempts") or [])
            if attempt.get("provider") == "openrouter"
        )
        openrouter_held = sum(
            1 for entry in orders for attempt in (entry.get("attempts") or [])
            if attempt.get("provider") == "openrouter" and attempt.get("state") == "held"
        )
        expect_eq(problems, "verify reservations Summe == 2 * OpenRouter-Attempts (Monat+Request)",
                  sum(reservations_map.values()), 2 * openrouter_attempts)
        expect_eq(problems, "verify reservations held == 2 * OpenRouter-held",
                  reservations_map.get("held", 0), 2 * openrouter_held)
        expect_eq(problems, "verify reservations booked == 2 * OpenRouter-booked",
                  reservations_map.get("booked", 0), 2 * (openrouter_attempts - openrouter_held))
        details["openrouter_attempts"] = openrouter_attempts
        details["openrouter_held"] = openrouter_held
        block_lines = [line for line in verify.stdout.splitlines() if line.startswith("block=")]
        expect_eq(problems, "keine Route-Blocks", block_lines, [])
        details["verify"]["block_lines"] = block_lines
        self.add_check(
            "I1_final_ledger_integrity_no_double_booking", "2,8",
            "Ledger-Abschlusspruefung (worker-mcp verify + history/usage): jede Order genau ein Attempt, Bilanz konsistent, Held/Booked-Zustaende wie beobachtet, keine Doppelbuchung, Integritaet ok",
            problems, details,
        )

    def phase_g3_no_config(self) -> None:
        problems: list = []
        details: dict = {}
        # A second, short-lived worker without WORKER_CONFIG_FILE is the
        # negative control of the persistence mechanism.
        noconfig_dir = self.run_dir / "noconfig"
        noconfig_dir.mkdir()
        noconfig_db = noconfig_dir / "worker.sqlite3"
        noconfig_log = noconfig_dir / "worker.log"
        main_api, main_revision = self.api, self.revision
        main_worker = self.worker
        self.worker = None
        self.api = None
        self.revision = 0
        try:
            listen_port = free_port()
            health_port = free_port()
            env = self.make_env(noconfig_db, None, listen_port, health_port)
            worker = WorkerProcess(self.worker_binary, env, noconfig_log, listen_port, health_port,
                                   self, name="noconfig")
            worker.start()
            api = McpApi(worker.mcp_url, self.token, self)
            api.connect()
            self.worker = worker
            self.api = api
            self.wait_pool_settled(expect_routes=ROUTE_NAMES)
            cfg0 = self._ans(self.call("worker_config_get"))
            details["initial"] = {
                "revision": cfg0.get("config_revision"),
                "config_file": cfg0.get("config_file"),
                "overrides": cfg0.get("overrides") or {},
            }
            expect_true(problems, "config_file leer ohne WORKER_CONFIG_FILE",
                        not cfg0.get("config_file"), str(cfg0.get("config_file")))
            expect_eq(problems, "overrides initial leer", cfg0.get("overrides") or {}, {})

            # Default order without explicit priority: local wins.
            r0 = self.select_and_execute(self.cloud_order("req-g3-default"), "local")
            problems.extend(r0["selection_problems"])
            expect_eq(problems, "default provider", r0["answer"].get("provider"), "local")
            expect_eq(problems, "default delta", r0["dispatch_delta"], {"local": 1, "openrouter": 0, "qoder": 0})
            details["default"] = r0["record"]

            # Runtime-only change: order OpenRouter before local, persisted:false.
            ok_a, ans_a, probs_a, _ = self.apply_provider(
                {"WORKER_ROUTE_OPENROUTER_PRIORITY": "10", "WORKER_ROUTE_LOCAL_PRIORITY": "30"},
                persisted=False,
            )
            problems.extend(probs_a)
            details["runtime_only_apply"] = {
                "ok": ok_a, "persisted": ans_a.get("persisted"), "revision": ans_a.get("config_revision"),
            }
            if ok_a:
                self.wait_pool_settled(expect_routes=ROUTE_NAMES)
                r1 = self.select_and_execute(self.cloud_order("req-g3-ordered"), "openrouter")
                problems.extend(r1["selection_problems"])
                expect_eq(problems, "runtime-only provider", r1["answer"].get("provider"), "openrouter")
                expect_eq(problems, "runtime-only delta", r1["dispatch_delta"], {"local": 0, "openrouter": 1, "qoder": 0})
                details["runtime_only"] = r1["record"]

            # Restart without WORKER_CONFIG_FILE: the change is gone.
            worker.stop()
            self.worker = None
            self.api = None
            listen_port = free_port()
            health_port = free_port()
            env = self.make_env(noconfig_db, None, listen_port, health_port)
            worker = WorkerProcess(self.worker_binary, env, noconfig_log, listen_port, health_port,
                                   self, name="noconfig")
            worker.start()
            api = McpApi(worker.mcp_url, self.token, self)
            api.connect()
            self.worker = worker
            self.api = api
            self.wait_pool_settled(expect_routes=ROUTE_NAMES)
            cfg_restart = self._ans(self.call("worker_config_get"))
            details["after_restart"] = {
                "revision": cfg_restart.get("config_revision"),
                "overrides": cfg_restart.get("overrides") or {},
            }
            expect_eq(problems, "revision nach Neustart 0", cfg_restart.get("config_revision"), 0)
            expect_eq(problems, "overrides nach Neustart leer", cfg_restart.get("overrides") or {}, {})
            r2 = self.select_and_execute(self.cloud_order("req-g3-lost"), "local")
            problems.extend(r2["selection_problems"])
            expect_eq(problems, "provider nach Neustart (Aenderung verloren)", r2["answer"].get("provider"), "local")
            expect_eq(problems, "delta nach Neustart", r2["dispatch_delta"], {"local": 1, "openrouter": 0, "qoder": 0})
            details["lost_after_restart"] = r2["record"]
        finally:
            if self.worker is not None:
                self.worker.stop()
            self.worker = main_worker
            self.api = main_api
            self.revision = main_revision
        self.add_check(
            "G3_persistence_requires_config_file", "6",
            "Negativkontrolle: ohne WORKER_CONFIG_FILE ist ein Update persisted:false und nach Neustart verloren (Default-Reihenfolge wieder aktiv)",
            problems, details,
        )

    # -- orchestration ------------------------------------------------------
    def run(self) -> int:
        try:
            self.setup()
            self.phase_baseline()
            self.phase_b1_local()
            self.phase_b2_openrouter()
            self.phase_b3_qoder()
            self.phase_c1_all_disabled()
            self.phase_d1_reactivate()
            self.phase_e_orders()
            self.phase_e5_cloud_gates()
            self.phase_f1_no_restart()
            self.phase_g1_persist_order()
            self.phase_g2_persist_enabled()
            self.phase_h1_cloud_failure()
            self.phase_h2_local_failure()
            self.phase_h3_timeout()
            self.phase_h4_success_replay()
            self.phase_i1_ledger()
            self.phase_g3_no_config()
        except Exception as exc:  # keep evidence and report the harness failure
            import traceback
            self.harness_error = f"{type(exc).__name__}: {exc}\n{traceback.format_exc()}"
            self.log("HARNESS-FEHLER: " + self.harness_error)
        finally:
            self.cleanup()
        return self.finish()

    def finish(self) -> int:
        passed = bool(self.checks) and all(check["passed"] for check in self.checks) and self.harness_error is None
        failed = [check["id"] for check in self.checks if not check["passed"]]
        duration = round(time.time() - self.started_epoch, 2)
        summary = {
            "qualification": "worker-mcp-provider-order-runtime",
            "label": self.label,
            "overall_pass": passed,
            "started_at": self.started_at,
            "finished_at": utc_now_iso(),
            "duration_s": duration,
            "checks_total": len(self.checks),
            "checks_passed": len(self.checks) - len(failed),
            "checks_failed": len(failed),
            "failed_checks": failed,
            "source": self.source_info,
            "go_version": self.go_version,
            "worker": {
                "binary": str(self.worker_binary) if self.worker_binary else None,
                "binary_sha256": (
                    self.source_info.get("binary_sha256")
                    or (sha256_file(self.worker_binary)
                        if self.worker_binary and self.worker_binary.is_file() else None)
                ),
                "initial_pid": self.main_pid_initial,
                "restarts": self.restarts,
                "restart_stop_methods": self.restart_methods,
                "config_file": str(self.config_file),
                "db_path": str(self.db_path),
                "worker_started_log_entries": self.worker_started_count(),
            },
            "dispatch_records": self.dispatch_records,
            "checks": self.checks,
            "notes": self.notes,
            "harness_error": self.harness_error,
            "limits": [
                "Keine echten Cloud-/Qoder-/NAS-Verbindungen; alle Provider sind Loopback-Stubs.",
                "Qoder: Route konfigurier-/priorisier-/deaktivier-/reaktivierbar; im echten Prozess ueberspringt der Pool Qoder nach Probe als unavailable (W-P2-8, kein Headless-Quota-Interface); Qoder-Auswahl nur durch Go-Pool-/Execute-Tests mit Mock-Probe belegt.",
                "Der Admin-Schreibpfad wurde direkt am Worker-MCP mit Worker-Scopes (worker:admin:read/worker:admin:write) genutzt; CK-seitige Freischaltung (WORKER_MCP_ALLOW_ADMIN_WRITE, Owner-Allowlist, OAuth-Grants) ist nicht Teil des Workers und wird von AP D/admin-activation belegt.",
            ],
        }
        if self.evidence_dir is not None or True:
            write_json(self.result_path, summary)
            meta = {
                "qualification": "worker-mcp-provider-order-runtime",
                "label": self.label,
                "command": [sys.executable] + sys.argv,
                "started_at": self.started_at,
                "finished_at": summary["finished_at"],
                "duration_s": duration,
                "host": platform.node(),
                "platform": platform.platform(),
                "python": sys.version.split()[0],
                "go_version": self.go_version,
                "source": self.source_info,
                "worker_binary_sha256": summary["worker"]["binary_sha256"],
                "worker_binary": summary["worker"]["binary"],
                "overall_pass": passed,
                "exit_code": 0 if passed else 1,
                "checks_passed": summary["checks_passed"],
                "checks_total": summary["checks_total"],
                "failed_checks": failed,
                "artifacts": {
                    "result": str(self.result_path),
                    "meta": str(self.meta_path),
                    "harness_log": str(self.harness_log_path),
                    "transcript": str(self.transcript_path),
                    "worker_log": str(self.worker_log_path),
                    "stub_log": str(self.stub_log_path),
                    "worker_build_log": str(self.build_log_path),
                    "stub_build_log": str(self.stub_build_log_path),
                },
                "harness_error": self.harness_error,
                "run_dir": str(self.run_dir) if self.args.keep_temp else None,
            }
            write_json(self.meta_path, meta)
        self.exit_code = 0 if passed else (1 if self.checks and self.harness_error is None else 2)
        print(json.dumps(summary, indent=2, ensure_ascii=False))
        return self.exit_code


def parse_args(argv):
    parser = argparse.ArgumentParser(
        description="Laufzeit-Qualifikation der freien Provider-Reihenfolge ueber die bestehende Worker-MCP-Verwaltungs-API.")
    parser.add_argument("--label", default="run", help="Praefix der Evidenzdateien (z.B. red, green)")
    parser.add_argument("--evidence-dir", default=None,
                        help="Verzeichnis fuer Logs/JSON/Meta (Standard: temporaeres Laufverzeichnis)")
    parser.add_argument("--build-from-ref", default=None,
                        help="Worker aus einem Git-Commit/Ref bauen (git archive in Temp), z.B. 136a9c9")
    parser.add_argument("--worker-binary", default=None,
                        help="Vorgebautes Worker-Binary verwenden statt zu bauen")
    parser.add_argument("--keep-temp", action="store_true", help="Temporaeres Laufverzeichnis behalten")
    return parser.parse_args(argv)


def main(argv=None) -> int:
    args = parse_args(sys.argv[1:] if argv is None else argv)
    qualification = Qualification(args)
    return qualification.run()


if __name__ == "__main__":
    sys.exit(main())

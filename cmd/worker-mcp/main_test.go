package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"worker-mcp/internal/auth"
)

func TestRunTokenProducesMatchingEntry(t *testing.T) {
	var out bytes.Buffer
	if err := runToken([]string{"codex", "24", auth.ScopeExecute + "," + auth.ScopeRead}, &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("unexpected output: %q", out.String())
	}
	token := strings.TrimPrefix(lines[0], "token=")
	entry := strings.TrimPrefix(lines[1], "entry=")
	if token == "" || token == lines[0] {
		t.Fatalf("token line malformed: %q", lines[0])
	}
	parsed, err := auth.ParseEntry(entry)
	if err != nil {
		t.Fatalf("entry malformed: %v", err)
	}
	if parsed.Client != "codex" || parsed.Hash != auth.HashToken(token) {
		t.Errorf("entry does not match the token: %+v", parsed)
	}
	if len(parsed.Scopes) != 2 || !parsed.ExpiresAt.After(time.Now()) {
		t.Errorf("unexpected scopes or expiry: %+v", parsed)
	}
	if strings.Contains(out.String(), parsed.Hash+token) {
		t.Error("output mixes token and hash in one field")
	}
}

func TestRunTokenRejectsBadArguments(t *testing.T) {
	var out bytes.Buffer
	for _, args := range [][]string{{}, {"codex", "0"}, {"codex", "abc"}, {""}, {"codex", "24", "  "}} {
		if err := runToken(args, &out); err == nil {
			t.Errorf("arguments %v were accepted", args)
		}
	}
}

func TestRunRejectsUnknownCommand(t *testing.T) {
	if err := run([]string{"deploy"}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Error("unknown command was accepted")
	}
}

func TestRunVersionPrintsAVersion(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"version"}, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) == "" {
		t.Error("version output is empty")
	}
}

func TestHealthcheckCommand(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ready" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	t.Setenv("WORKER_HEALTH_URL", srv.URL+"/ready")
	if err := run([]string{"healthcheck"}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Errorf("healthcheck failed: %v", err)
	}

	t.Setenv("WORKER_HEALTH_URL", "http://127.0.0.1:1/ready")
	if err := run([]string{"healthcheck"}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Error("healthcheck accepted an unreachable service")
	}
}

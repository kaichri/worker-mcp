package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"worker-mcp/internal/auth"
	"worker-mcp/internal/execute"
	"worker-mcp/internal/ledger"
	"worker-mcp/internal/policy"
	"worker-mcp/internal/provider"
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

// closingProvider stands in for a route whose process is terminated by the
// shutdown while an order has already been sent.
type closingProvider struct {
	closed chan struct{}
	once   sync.Once
}

func (p *closingProvider) Name() string { return "mock" }
func (p *closingProvider) Cloud() bool  { return true }

func (p *closingProvider) Estimate(provider.Request) (provider.Estimate, error) {
	return provider.Estimate{ExpectedNanoUSD: 1_000_000, BoundNanoUSD: 1_000_000, Verified: true, Basis: "test"}, nil
}

func (p *closingProvider) Quota(context.Context) (provider.QuotaState, error) {
	remaining := int64(5_000_000)
	return provider.QuotaState{Verified: true, RemainingNano: &remaining}, nil
}

func (p *closingProvider) Infer(context.Context, provider.Request) (provider.Result, error) {
	<-p.closed
	time.Sleep(200 * time.Millisecond)
	return provider.Result{}, &provider.Error{
		Code: provider.CodeUnavailable, Scope: "process", Sent: true, Detail: "process terminated"}
}

func (p *closingProvider) Close() { p.once.Do(func() { close(p.closed) }) }

func attemptState(t *testing.T, side *sql.DB) string {
	t.Helper()
	var state string
	err := side.QueryRow(`SELECT state FROM attempts ORDER BY id DESC LIMIT 1`).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		// The order has not recorded its attempt yet. Polling continues.
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return state
}

// Regression for L-4: an order that was already sent must still be settled
// when the provider is closed during the shutdown. Otherwise the deferred
// close of the ledger cuts off the settlement and the attempt stays open.
func TestFinishShutdownSettlesAnOrderThatWasAlreadySent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "worker.db")
	db, err := ledger.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	prov := &closingProvider{closed: make(chan struct{})}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc, err := execute.New(execute.Config{
		Ledger:   db,
		Provider: prov,
		Profiles: map[string]policy.Profile{"default": {
			Name: "default", Quality: policy.QualityStandard, Cloud: true,
			Provider: "mock", Model: "mock-model", DefaultOutputTokens: 256,
		}},
		DefaultProfile: "default",
		Limits: policy.Limits{
			MaxTaskBytes: 2000, MaxContextBytes: 4000, MaxOutputTokens: 2048,
			DefaultTimeoutMS: 5000, MaxTimeoutMS: 10_000, RequestLimitNano: 5_000_000,
		},
		MonthLimitNano: 10_000_000,
		Logger:         logger,
	})
	if err != nil {
		t.Fatal(err)
	}

	side, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer side.Close()

	done := make(chan execute.Response, 1)
	go func() {
		done <- svc.Execute(context.Background(), "codex",
			json.RawMessage(`{"request_id":"late-1","task":"t","cloud_allowed":true}`))
	}()

	deadline := time.Now().Add(5 * time.Second)
	for attemptState(t, side) != ledger.StateSent && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if state := attemptState(t, side); state != ledger.StateSent {
		t.Fatalf("the order was not sent: state %q", state)
	}

	finishShutdown(logger, svc, prov)
	// main returns here, so the deferred close of the ledger follows at once.
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	<-done

	if state := attemptState(t, side); state != ledger.StateHeld {
		t.Fatalf("the sent order was not settled before the ledger closed: state %q", state)
	}
}

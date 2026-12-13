package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"worker-mcp/internal/adapter"
	"worker-mcp/internal/provider"
	"worker-mcp/internal/qoderapi"
)

type stubRuntime struct{}

func (stubRuntime) Name() string { return "qoder" }

func (stubRuntime) Estimate(provider.Request) (provider.Estimate, error) {
	return provider.Estimate{}, nil
}

func (stubRuntime) Quota(context.Context) (provider.QuotaState, error) {
	return provider.QuotaState{}, nil
}

func (stubRuntime) Infer(context.Context, provider.Request) (provider.Result, error) {
	return provider.Result{Content: "answer"}, nil
}

func (stubRuntime) Close() {}

func TestRunVersion(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"version"}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) == "" {
		t.Error("version printed nothing")
	}
}

func TestRunRefusesUnknownCommandsAndArguments(t *testing.T) {
	for _, args := range [][]string{
		{"exec", "/bin/sh"},
		{"serve", "--allow-any"},
		{"healthcheck", "now"},
		{},
	} {
		if len(args) == 0 {
			continue
		}
		if err := run(args, io.Discard, io.Discard); err == nil {
			t.Errorf("%v was accepted", args)
		}
	}
}

// The healthcheck asks the adapter itself for its handshake over the control
// channel and needs the shared secret.
func TestHealthcheckUsesTheControlChannel(t *testing.T) {
	dir, err := os.MkdirTemp("", "wq")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	socket := filepath.Join(dir, "adapter.sock")
	secretFile := filepath.Join(dir, "adapter.secret")
	if err := os.WriteFile(secretFile, []byte("0123456789abcdef0123456789abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv, err := adapter.New(adapter.Config{
		SocketPath: socket,
		SecretFile: secretFile,
		Hello: qoderapi.Hello{
			Provider:        "qoder",
			Model:           "qoder-model",
			ModelID:         "qoder-model-id",
			Effort:          "medium",
			MaxOutputTokens: 4096,
			CreditBoundNano: 1,
			CLISHA256:       strings.Repeat("a", 64),
			SettingsSHA256:  strings.Repeat("b", 64),
		},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}, stubRuntime{})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Listen(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve() }()
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })

	t.Setenv("WORKER_ADAPTER_SOCKET", socket)
	t.Setenv("WORKER_ADAPTER_SECRET_FILE", secretFile)
	if err := runHealthcheck(); err != nil {
		t.Errorf("the healthcheck failed: %v", err)
	}

	other := filepath.Join(dir, "other.secret")
	if err := os.WriteFile(other, []byte(strings.Repeat("z", 32)), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WORKER_ADAPTER_SECRET_FILE", other)
	if err := runHealthcheck(); err == nil {
		t.Error("the healthcheck accepted a wrong secret")
	}

	t.Setenv("WORKER_ADAPTER_SECRET_FILE", filepath.Join(dir, "missing"))
	if err := runHealthcheck(); err == nil {
		t.Error("the healthcheck accepted a missing secret file")
	}
}

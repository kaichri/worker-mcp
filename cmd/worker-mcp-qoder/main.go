// Command worker-mcp-qoder runs the isolated Qoder adapter container.
//
// The adapter owns the pinned runtime, the Qoder access token and the per order
// work directory. It exposes exactly one control channel over a Unix domain
// socket and no network endpoint at all.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"worker-mcp/internal/adapter"
	"worker-mcp/internal/adapterconfig"
	"worker-mcp/internal/provider/qoder"
	"worker-mcp/internal/qoderapi"
)

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "worker-mcp-qoder:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) > 0 {
		switch args[0] {
		case "serve":
			args = args[1:]
		case "healthcheck":
			if len(args) > 1 {
				return errors.New("unexpected arguments after healthcheck")
			}
			return runHealthcheck()
		case "version":
			fmt.Fprintln(stdout, versionString())
			return nil
		default:
			return fmt.Errorf("unknown command %q (serve, healthcheck, version)", args[0])
		}
	}
	if len(args) > 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(args, " "))
	}
	return serve(stderr)
}

func serve(stderr io.Writer) error {
	cfg, err := adapterconfig.FromEnv()
	if err != nil {
		return err
	}
	logger := newLogger(stderr, cfg.LogLevel)

	// The pinned runtime is verified once at container start.
	rt, err := qoder.New(cfg.Qoder)
	if err != nil {
		return err
	}

	srv, err := adapter.New(adapter.Config{
		SocketPath:      cfg.SocketPath,
		SecretFile:      cfg.SecretFile,
		ShutdownGrace:   cfg.ShutdownGrace,
		MaxRequestBytes: cfg.MaxRequestBytes,
		MaxTimeoutMS:    cfg.MaxTimeoutMS,
		Hello: qoderapi.Hello{
			Build:           versionString(),
			Provider:        qoder.Name,
			Model:           cfg.Qoder.Model,
			ModelID:         cfg.Qoder.ModelID,
			Effort:          cfg.Qoder.Effort,
			Efforts:         cfg.Qoder.Efforts,
			MaxOutputTokens: cfg.Qoder.MaxOutputTokens,
			CreditBoundNano: cfg.Qoder.CreditBoundNano,
			CLISHA256:       cfg.Qoder.CLISHA256,
			SettingsSHA256:  cfg.Qoder.SettingsSHA256,
		},
		Logger: logger,
	}, rt)
	if err != nil {
		rt.Close()
		return err
	}
	if err := srv.Listen(); err != nil {
		rt.Close()
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("worker-mcp-qoder started", "version", versionString(), "socket", cfg.SocketPath,
			"model", cfg.Qoder.Model, "model_id", cfg.Qoder.ModelID, "effort", cfg.Qoder.Effort)
		errCh <- srv.Serve()
	}()

	select {
	case err := <-errCh:
		_ = srv.Shutdown(context.Background())
		return err
	case <-ctx.Done():
	}

	logger.Info("shutdown started", "grace_ms", cfg.ShutdownGrace.Milliseconds())
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Warn("shutdown incomplete", "error", err)
	}
	logger.Info("shutdown complete")
	return nil
}

// runHealthcheck asks the adapter itself for its handshake. It uses the same
// socket and the same secret file as an order and never touches the runtime.
func runHealthcheck() error {
	socket := strings.TrimSpace(os.Getenv("WORKER_ADAPTER_SOCKET"))
	if socket == "" {
		socket = adapterconfig.DefaultSocketPath
	}
	secretFile := strings.TrimSpace(os.Getenv("WORKER_ADAPTER_SECRET_FILE"))
	if secretFile == "" {
		return errors.New("WORKER_ADAPTER_SECRET_FILE is required")
	}
	raw, err := os.ReadFile(secretFile)
	if err != nil {
		return errors.New("secret file is not readable")
	}
	secret := strings.TrimSpace(string(raw))
	if len(secret) < 16 {
		return errors.New("secret must be at least 16 bytes")
	}

	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "unix", socket)
		},
	}
	defer transport.CloseIdleConnections()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://adapter"+qoderapi.HelloPath, nil)
	if err != nil {
		return err
	}
	req.Close = true
	req.Header.Set("Authorization", "Bearer "+secret)
	resp, err := transport.RoundTrip(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("adapter answered status %d", resp.StatusCode)
	}
	return nil
}

func versionString() string {
	if version != "dev" {
		return version
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return version
	}
	revision := ""
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" {
			revision = setting.Value
		}
	}
	if revision == "" {
		return version
	}
	if len(revision) > 12 {
		revision = revision[:12]
	}
	return version + "+" + revision
}

func newLogger(w io.Writer, level string) *slog.Logger {
	var lvl slog.Level
	switch level {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: lvl}))
}

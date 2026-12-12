// Command worker-mcp runs the bounded inference MCP server.
package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"

	"worker-mcp/internal/auth"
	"worker-mcp/internal/config"
	"worker-mcp/internal/execute"
	"worker-mcp/internal/health"
	"worker-mcp/internal/httpx"
	"worker-mcp/internal/ledger"
	"worker-mcp/internal/mcpx"
	"worker-mcp/internal/policy"
	"worker-mcp/internal/provider"
	"worker-mcp/internal/provider/mock"
	"worker-mcp/internal/provider/openrouter"
)

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "worker-mcp:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) > 0 {
		switch args[0] {
		case "serve":
			args = args[1:]
		case "healthcheck":
			return runHealthcheck(args[1:])
		case "token":
			return runToken(args[1:], stdout)
		case "version":
			fmt.Fprintln(stdout, versionString())
			return nil
		default:
			return fmt.Errorf("unknown command %q (serve, healthcheck, token, version)", args[0])
		}
	}
	if len(args) > 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(args, " "))
	}
	return serve(stderr)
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
	return version + "+" + revision
}

func serve(stderr io.Writer) error {
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	logger := newLogger(stderr, cfg.LogLevel)

	store, err := auth.NewStore(cfg.Tokens)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := ledger.Open(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	defer db.Close()
	report, err := db.Recover(ctx, time.Now())
	if err != nil {
		return err
	}
	if report.Released > 0 || report.Held > 0 {
		logger.Warn("recovered interrupted attempts", "released", report.Released, "held", report.Held)
	}

	prov, err := buildProvider(cfg)
	if err != nil {
		return err
	}
	profile := cfg.Profile
	profile.Cloud = prov.Cloud()
	service, err := execute.New(execute.Config{
		Ledger:         db,
		Provider:       prov,
		Profiles:       map[string]policy.Profile{profile.Name: profile},
		DefaultProfile: profile.Name,
		Limits:         cfg.Limits,
		MonthLimitNano: cfg.MonthLimitNano,
		Logger:         logger,
	})
	if err != nil {
		return err
	}

	guard := &httpx.Guard{
		AllowedHosts:   toSet(cfg.AllowedHosts),
		AllowedOrigins: toSet(cfg.AllowedOrigins),
		Store:          store,
		Scope:          auth.ScopeExecute,
		Limiter:        httpx.NewLimiter(cfg.RateLimit, cfg.RateWindow),
		Logger:         logger,
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", guard.Wrap(mcpx.Handler(mcpx.Config{
		Service:            service,
		Version:            versionString(),
		Logger:             logger,
		SessionTimeout:     cfg.SessionTimeout,
		MaxRequestBodyByte: cfg.MaxRequestBodyBytes,
	})))

	healthHandler := &health.Handler{
		Version: versionString(),
		Ready: func(ctx context.Context) error {
			if !service.Accepting() {
				return errors.New("shutting down")
			}
			return db.Ping(ctx)
		},
	}
	healthSrv := &http.Server{
		Addr:              cfg.HealthAddr,
		Handler:           healthHandler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      time.Duration(cfg.Limits.MaxTimeoutMS)*time.Millisecond + time.Minute,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}

	errCh := make(chan error, 2)
	go func() {
		logger.Info("worker-mcp started",
			"version", versionString(),
			"listen", cfg.ListenAddr,
			"health", cfg.HealthAddr,
			"provider", prov.Name(),
			"model", profile.Model,
			"profile", profile.Name,
			"cloud", profile.Cloud,
			"db", cfg.DBPath)
		if err := healthSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("health listener: %w", err)
		}
	}()
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("mcp listener: %w", err)
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	service.BeginShutdown()
	logger.Info("shutdown started", "grace_ms", cfg.ShutdownGrace.Milliseconds())
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Warn("mcp listener shutdown incomplete", "error", err)
		_ = srv.Close()
	}
	if err := healthSrv.Shutdown(shutdownCtx); err != nil {
		_ = healthSrv.Close()
	}
	if !service.WaitIdle(shutdownCtx) {
		logger.Warn("order still in flight at shutdown deadline")
	}
	logger.Info("shutdown complete")
	return nil
}

func buildProvider(cfg config.Config) (provider.Provider, error) {
	switch cfg.Provider.Kind {
	case "mock":
		m := cfg.Provider.Mock
		remaining := m.QuotaRemaining
		return mock.New("mock", false, mock.Behavior{
			Content:      cfg.Provider.MockContent,
			Model:        cfg.Profile.Model,
			Subprovider:  "local",
			InputTokens:  m.InputTokens,
			OutputTokens: m.OutputTokens,
			CostNano:     m.CostNano,
			HasUsage:     true,
			BoundNano:    m.BoundNano,
			Verified:     m.Verified,
			Delay:        time.Duration(m.DelayMS) * time.Millisecond,
			Quota: provider.QuotaState{
				Verified:      m.Verified,
				RemainingNano: &remaining,
			},
		}), nil
	case "openrouter":
		return openrouter.New(cfg.Provider.OpenRouter)
	default:
		return nil, fmt.Errorf("unsupported provider %q", cfg.Provider.Kind)
	}
}

func runHealthcheck(args []string) error {
	if len(args) > 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(args, " "))
	}
	url := strings.TrimSpace(os.Getenv("WORKER_HEALTH_URL"))
	if url == "" {
		addr := strings.TrimSpace(os.Getenv("WORKER_HEALTH_ADDR"))
		if addr == "" {
			addr = "127.0.0.1:8081"
		}
		url = "http://" + addr + "/ready"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return health.Check(ctx, url)
}

func runToken(args []string, stdout io.Writer) error {
	if len(args) < 1 || len(args) > 3 {
		return errors.New("usage: worker-mcp token <client> [ttl_hours] [scopes]")
	}
	client := strings.TrimSpace(args[0])
	if client == "" {
		return errors.New("client must not be empty")
	}
	ttl := 720 * time.Hour
	if len(args) > 1 {
		hours, err := strconv.Atoi(args[1])
		if err != nil || hours <= 0 {
			return errors.New("ttl_hours must be a positive integer")
		}
		ttl = time.Duration(hours) * time.Hour
	}
	scopes := auth.ScopeExecute
	if len(args) > 2 {
		scopes = strings.TrimSpace(args[2])
		if scopes == "" {
			return errors.New("scopes must not be empty")
		}
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	expiry := time.Now().UTC().Add(ttl).Format(time.RFC3339)
	fmt.Fprintf(stdout, "token=%s\n", token)
	fmt.Fprintf(stdout, "entry=%s|%s|%s|%s\n", client, auth.HashToken(token), scopes, expiry)
	return nil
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

func toSet(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, v := range values {
		set[strings.ToLower(v)] = true
	}
	return set
}

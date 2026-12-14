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
	"sort"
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
	"worker-mcp/internal/pool"
	"worker-mcp/internal/provider"
	"worker-mcp/internal/provider/local"
	"worker-mcp/internal/provider/mock"
	"worker-mcp/internal/provider/openrouter"
	"worker-mcp/internal/provider/qoderclient"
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
		case "backup":
			return runBackup(args[1:], stdout)
		case "verify":
			return runVerify(args[1:], stdout)
		case "blocks":
			return runBlocks(args[1:], stdout)
		case "unblock":
			return runUnblock(args[1:], stdout)
		case "version":
			fmt.Fprintln(stdout, versionString())
			return nil
		default:
			return fmt.Errorf("unknown command %q (serve, healthcheck, token, backup, verify, blocks, unblock, version)", args[0])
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

	routes, profiles, err := buildRoutes(cfg)
	if err != nil {
		return err
	}

	profile := cfg.Profile
	routePool, err := pool.New(pool.Config{
		Routes:         routes,
		DefaultProfile: profile.Name,
		Blocks:         blockSource(db),
		Log:            logger,
	})
	if err != nil {
		return err
	}
	go routePool.Run(ctx)
	service, err := execute.New(execute.Config{
		Ledger:                db,
		Selector:              routePool,
		Profiles:              profiles,
		DefaultProfile:        profile.Name,
		Limits:                cfg.Limits,
		MonthLimitNano:        cfg.MonthLimitNano,
		MonthLimitNanoCredits: cfg.MonthLimitNanoCredits,
		Logger:                logger,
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
		OrderLimiter:       httpx.NewLimiter(cfg.OrderRateLimit, cfg.RateWindow),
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
			"routes", len(routes),
			"profile", profile.Name,
			"db", cfg.DBPath)
		for _, s := range routePool.Snapshot() {
			logger.Info("route configured", "route", s.Route, "provider", s.Provider,
				"model", s.Model, "pool", s.Pool, "quality", s.Quality, "priority", s.Priority)
		}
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
		settleCtx, cancelSettle := context.WithTimeout(context.Background(), service.SettleTimeout())
		defer cancelSettle()
		if !service.WaitIdle(settleCtx) {
			logger.Warn("order still in flight after the settlement window; recovery closes it on the next start")
		}
	}
	// Safety net: a provider owned process must not outlive the server.
	finishShutdown(logger, service, routePool)
	logger.Info("shutdown complete")
	return nil
}

// finishShutdown closes the routes and then waits until every order that was
// already sent is written to the ledger. The ledger stays open until that
// write is finished, so a late settlement is not cut off by the deferred close.
func finishShutdown(logger *slog.Logger, service *execute.Service, routes *pool.Pool) {
	routes.Close()
	ctx, cancel := context.WithTimeout(context.Background(), service.SettleTimeout())
	defer cancel()
	if !service.WaitIdle(ctx) {
		logger.Warn("order still in flight after the routes were closed; recovery closes it on the next start")
	}
}

// blockSource adapts the ledger route blocks to the pool.
func blockSource(db *ledger.Ledger) func(ctx context.Context) (map[pool.BlockKey]string, error) {
	return func(ctx context.Context) (map[pool.BlockKey]string, error) {
		blocks, err := db.ActiveBlocks(ctx)
		if err != nil {
			return nil, err
		}
		out := make(map[pool.BlockKey]string, len(blocks))
		for _, b := range blocks {
			out[pool.BlockKey{Provider: b.Provider, Model: b.Model}] = b.Reason
		}
		return out, nil
	}
}

// buildRoutes builds the pool routes and profiles. The legacy single-provider
// configuration becomes one pinned route, so both modes share the same
// selection and health path.
func buildRoutes(cfg config.Config) ([]pool.Route, map[string]policy.Profile, error) {
	profile := cfg.Profile
	profiles := map[string]policy.Profile{}
	var routes []pool.Route
	var qoderPoolEfforts []string
	if !cfg.RoutesMode {
		p, err := buildProvider(cfg)
		if err != nil {
			return nil, nil, err
		}
		profile.Cloud = p.Cloud()
		profiles[profile.Name] = profile
		routes = append(routes, pool.Route{
			Name: profile.Name, Profile: profile.Name, Pool: true, Quality: profile.Quality,
			Model: profile.Model, Provider: p,
		})
		return routes, profiles, nil
	}
	for _, r := range cfg.Routes {
		var prov provider.Provider
		efforts := []string{}
		switch r.Kind {
		case config.RouteKindLocal:
			p, err := local.New(r.Local)
			if err != nil {
				return nil, nil, fmt.Errorf("route %s: %w", r.Name, err)
			}
			prov = p
			efforts = r.Local.AllowedReasoningEfforts
		case config.RouteKindOpenRouter:
			p, err := openrouter.New(r.OpenRouter)
			if err != nil {
				return nil, nil, fmt.Errorf("route %s: %w", r.Name, err)
			}
			prov = p
			efforts = r.OpenRouter.AllowedReasoningEfforts
		case config.RouteKindQoder:
			p, err := qoderclient.New(r.Qoder)
			if err != nil {
				return nil, nil, fmt.Errorf("route %s: %w", r.Name, err)
			}
			prov = p
			efforts = p.Efforts()
			if r.Pool {
				qoderPoolEfforts = efforts
			}
		default:
			return nil, nil, fmt.Errorf("route %s: unsupported kind %q", r.Name, r.Kind)
		}
		profiles[r.Name] = policy.Profile{
			Name: r.Name, Quality: r.Quality, Provider: r.Kind, Model: r.Model,
			Cloud:               prov.Cloud(),
			DefaultOutputTokens: profile.DefaultOutputTokens,
			ReasoningEfforts:    efforts,
		}
		routes = append(routes, pool.Route{
			Name: r.Name, Profile: r.Name, Pool: r.Pool, Quality: r.Quality,
			Priority: r.Priority, CostRank: r.CostRank, Model: r.Model, Provider: prov,
		})
	}
	// The dynamic default profile accepts every effort level that any pool
	// route claims, so a per-order effort reaches the routes that support it.
	// The Qoder route reports its levels in the verified handshake, which the
	// static configuration cannot know.
	poolEfforts := map[string]bool{}
	for _, effort := range profile.ReasoningEfforts {
		poolEfforts[effort] = true
	}
	for _, effort := range qoderPoolEfforts {
		poolEfforts[effort] = true
	}
	profile.ReasoningEfforts = sortedKeys(poolEfforts)
	profiles[profile.Name] = profile
	return routes, profiles, nil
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
	case "local":
		return local.New(cfg.Provider.Local)
	case "qoder":
		return qoderclient.New(cfg.Provider.Qoder)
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

// dbPath returns the configured ledger location for the local admin commands.
func dbPath() string {
	if path := strings.TrimSpace(os.Getenv("WORKER_DB_PATH")); path != "" {
		return path
	}
	return config.DefaultDBPath
}

func runBackup(args []string, stdout io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: worker-mcp backup <destination-file>")
	}
	dest := strings.TrimSpace(args[0])
	if dest == "" {
		return errors.New("destination must not be empty")
	}
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf("destination %s already exists", dest)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	db, err := ledger.Open(ctx, dbPath())
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Backup(ctx, dest); err != nil {
		return err
	}
	info, err := os.Stat(dest)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "backup=%s bytes=%d source=%s\n", dest, info.Size(), db.Path())
	return nil
}

func runVerify(args []string, stdout io.Writer) error {
	if len(args) > 1 {
		return errors.New("usage: worker-mcp verify [db-path]")
	}
	path := dbPath()
	if len(args) == 1 {
		if path = strings.TrimSpace(args[0]); path == "" {
			return errors.New("db path must not be empty")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := ledger.Open(ctx, path)
	if err != nil {
		return err
	}
	defer db.Close()
	summary, err := db.Summary(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "db=%s\nschema_version=%d\njournal_mode=%s\nintegrity=%s\nrequests=%d\n",
		path, summary.SchemaVersion, summary.JournalMode, summary.Integrity, summary.Requests)
	for _, state := range sortedKeys(summary.Attempts) {
		fmt.Fprintf(stdout, "attempts_%s=%d\n", state, summary.Attempts[state])
	}
	for _, state := range sortedKeys(summary.Reservations) {
		fmt.Fprintf(stdout, "reservations_%s=%d\n", state, summary.Reservations[state])
	}
	for _, window := range sortedKeys(summary.BoundByWindow) {
		fmt.Fprintf(stdout, "bound_%s_nano=%d\n", window, summary.BoundByWindow[window])
	}
	for _, window := range sortedKeys(summary.BoundCreditsByWindow) {
		fmt.Fprintf(stdout, "bound_credits_%s_nano=%d\n", window, summary.BoundCreditsByWindow[window])
	}
	for _, block := range summary.ActiveBlocks {
		fmt.Fprintf(stdout, "block=%s/%s reason=%q created=%s\n",
			block.Provider, block.Model, block.Reason, block.CreatedAt)
	}
	if summary.Integrity != "ok" {
		return fmt.Errorf("integrity check reported %q", summary.Integrity)
	}
	return nil
}

func runBlocks(args []string, stdout io.Writer) error {
	if len(args) > 1 {
		return errors.New("usage: worker-mcp blocks [db-path]")
	}
	path := dbPath()
	if len(args) == 1 {
		if path = strings.TrimSpace(args[0]); path == "" {
			return errors.New("db path must not be empty")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := ledger.Open(ctx, path)
	if err != nil {
		return err
	}
	defer db.Close()
	blocks, err := db.ActiveBlocks(ctx)
	if err != nil {
		return err
	}
	for _, block := range blocks {
		unresolved, err := db.UnresolvedCount(ctx, block.Provider, block.Model)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "block=%s/%s unresolved=%d reason=%q created=%s\n",
			block.Provider, block.Model, unresolved, block.Reason, block.CreatedAt)
	}
	if len(blocks) == 0 {
		fmt.Fprintln(stdout, "no active route blocks")
	}
	return nil
}

func runUnblock(args []string, stdout io.Writer) error {
	force := false
	var rest []string
	for _, arg := range args {
		if arg == "--force" {
			force = true
			continue
		}
		rest = append(rest, arg)
	}
	if len(rest) != 3 {
		return errors.New("usage: worker-mcp unblock <provider> <model> <reason> [--force]")
	}
	provider, model, reason := strings.TrimSpace(rest[0]), strings.TrimSpace(rest[1]), strings.TrimSpace(rest[2])
	if provider == "" || model == "" || reason == "" {
		return errors.New("provider, model and reason must not be empty")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := ledger.Open(ctx, dbPath())
	if err != nil {
		return err
	}
	defer db.Close()
	unresolved, err := db.UnresolvedCount(ctx, provider, model)
	if err != nil {
		return err
	}
	if unresolved > 0 && !force {
		return fmt.Errorf("route %s/%s has %d unresolved attempts; verify the billing first and repeat with --force",
			provider, model, unresolved)
	}
	cleared, err := db.Unblock(ctx, provider, model, reason, time.Now())
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "unblocked=%d provider=%s model=%s unresolved=%d reason=%q\n",
		cleared, provider, model, unresolved, reason)
	return nil
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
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

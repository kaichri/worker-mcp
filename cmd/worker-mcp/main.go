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
	"sync/atomic"
	"syscall"
	"time"

	"worker-mcp/internal/admin"
	"worker-mcp/internal/auth"
	"worker-mcp/internal/config"
	"worker-mcp/internal/execute"
	"worker-mcp/internal/health"
	"worker-mcp/internal/httpx"
	"worker-mcp/internal/ledger"
	"worker-mcp/internal/mcpx"
	"worker-mcp/internal/pool"
	"worker-mcp/internal/wiring"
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
		case "downgrade":
			return runDowngrade(args[1:], stdout)
		case "version":
			fmt.Fprintln(stdout, versionString())
			return nil
		default:
			return fmt.Errorf("unknown command %q (serve, healthcheck, token, backup, verify, blocks, unblock, downgrade, version)", args[0])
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

	// The stored overrides become effective before the pool exists: the pool
	// must start with the effective configuration so that no base route can
	// flash active behind a disabling override.
	startup, err := admin.LoadStartup(cfg, os.Getenv)
	if err != nil {
		return err
	}
	cfg = startup.Config

	routes, profiles, err := wiring.Build(cfg, nil)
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
	poolCtx, poolCancel := context.WithCancel(ctx)
	defer poolCancel()
	go routePool.Run(poolCtx)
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
	adminService, err := admin.New(admin.Config{
		BaseEnv:   os.Getenv,
		Effective: cfg,
		Startup:   startup,
		Execute:   service,
		Ledger:    db,
		Logger:    logger,
		Blocks:    blockSource(db),
		RootCtx:   ctx,
		Version:   versionString(),
	}, routePool, poolCancel)
	if err != nil {
		return err
	}

	guard := &httpx.Guard{
		AllowedHosts:   toSet(cfg.AllowedHosts),
		AllowedOrigins: toSet(cfg.AllowedOrigins),
		Store:          store,
		Scopes:         []string{auth.ScopeExecute, auth.ScopeRead, auth.ScopeAdminRead, auth.ScopeAdminWrite},
		Limiter:        httpx.NewLimiter(cfg.RateLimit, cfg.RateWindow),
		Logger:         logger,
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", guard.Wrap(mcpx.Handler(mcpx.Config{
		Service:            service,
		Admin:              adminService,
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
	timeouts := &writeDeadliner{}
	timeouts.set(time.Duration(cfg.Limits.MaxTimeoutMS) * time.Millisecond)
	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           timeouts.middleware(mux),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      time.Duration(cfg.Limits.MaxTimeoutMS)*time.Millisecond + time.Minute,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
	// A committed maximum timeout change extends the listener's write deadline,
	// so an order under the new limit is not cut short by the old deadline.
	// Connections already in flight keep their deadline; new ones adopt it.
	// The margin travels in an atomic and is read per request; the server
	// field stays at its start value as a fallback and is never mutated.
	adminService.SetHTTPTimeoutSync(timeouts.set)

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
	// Safety net: a provider owned process must not outlive the server. The
	// pool that a committed apply installed is the live one, so the shutdown
	// closes the current routes, not the start pool.
	finishShutdown(logger, service, func() *pool.Pool {
		if p := adminService.CurrentPool(); p != nil {
			return p
		}
		return routePool
	})
	logger.Info("shutdown complete")
	return nil
}

// writeDeadliner carries the response write margin of the MCP listener. The
// apply path stores the committed value, the middleware reads it per request
// and extends the connection's write deadline. The value travels in an atomic
// because http.Server fields are read by connection goroutines without a
// lock and must never be mutated while the server runs.
type writeDeadliner struct{ marginNS atomic.Int64 }

// set stores the write margin for a committed maximum timeout: the timeout
// itself plus one minute of settlement margin.
func (w *writeDeadliner) set(maxTimeout time.Duration) {
	w.setMargin(maxTimeout + time.Minute)
}

// setMargin stores a raw write margin; the tests use it to exercise the
// adoption with short margins.
func (w *writeDeadliner) setMargin(margin time.Duration) {
	w.marginNS.Store(margin.Nanoseconds())
}

// middleware extends every response's write deadline to the live margin. A
// connection that is already in flight keeps its deadline; requests accepted
// after a committed change adopt the new margin. A failed deadline extension
// is harmless: the server-level write deadline stays as the fallback.
func (w *writeDeadliner) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if margin := w.marginNS.Load(); margin > 0 {
			_ = http.NewResponseController(rw).SetWriteDeadline(time.Now().Add(time.Duration(margin)))
		}
		next.ServeHTTP(rw, r)
	})
}

// finishShutdown closes the live routes and then waits until every order that
// was already sent is written to the ledger. The ledger stays open until that
// write is finished, so a late settlement is not cut off by the deferred close.
func finishShutdown(logger *slog.Logger, service *execute.Service, routes func() *pool.Pool) {
	if p := routes(); p != nil {
		p.Close()
	}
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

func runDowngrade(args []string, stdout io.Writer) error {
	if len(args) > 1 {
		return errors.New("usage: worker-mcp downgrade [db-path]")
	}
	path := dbPath()
	if len(args) == 1 {
		if path = strings.TrimSpace(args[0]); path == "" {
			return errors.New("db path must not be empty")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	report, err := ledger.Downgrade(ctx, path, "")
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "schema_version=%d changed=%t backup=%s requests=%d attempts=%d reservations=%d blocks=%d events=%d\n",
		report.SchemaVersion, report.Changed, report.Backup, report.Requests, report.Attempts,
		report.Reservations, report.Blocks, report.Events)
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

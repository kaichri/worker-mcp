// The apply path of the management API. One update runs validation, the
// release gate, the route build, the persistence and the runtime swap in this
// order; a failure before the swap leaves the running server untouched.
package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"worker-mcp/internal/config"
	"worker-mcp/internal/execute"
	"worker-mcp/internal/ledger"
	"worker-mcp/internal/pool"
	"worker-mcp/internal/provider"
	"worker-mcp/internal/provider/qoderclient"
	"worker-mcp/internal/wiring"
)

// qoderClient aliases the client type for the retune step.
type qoderClient = qoderclient.Client

// auditTimeout bounds the audit event write of one apply. It is independent
// of the caller's deadline: a slow ledger must not turn a configuration
// change into an unaudited one.
const auditTimeout = 30 * time.Second

// UpdateError is the structured failure of one update attempt.
type UpdateError struct {
	Code   string   `json:"code"`
	Detail string   `json:"detail"`
	Fields []string `json:"fields,omitempty"`
	// Gated lists the changes that need the operator release when the release
	// was missing.
	Gated []string `json:"gated,omitempty"`
}

func (e *UpdateError) Error() string { return e.Code + ": " + e.Detail }

// UpdateRequest is one configuration patch. The keys are environment keys,
// the values are their raw text values. An empty value deletes the override
// so that the environment becomes effective again.
type UpdateRequest struct {
	Kind    string            `json:"kind"`
	Patch   map[string]string `json:"patch"`
	Release string            `json:"operator_release,omitempty"`
}

// UpdateResponse reports one applied update.
type UpdateResponse struct {
	Status   string            `json:"status"`
	Revision int64             `json:"config_revision"`
	Applied  []string          `json:"applied,omitempty"`
	Changes  map[string]string `json:"changes,omitempty"`
}

// maxReleaseLength bounds the free-text release note.
const maxReleaseLength = 512

// Apply runs one update. It is serialized against other updates; orders keep
// running against the configuration they started with.
func (s *Service) Apply(ctx context.Context, client string, req UpdateRequest) (*UpdateResponse, error) {
	// A cancelled request must never reach a state change: the audit event and
	// the runtime swap would run against a context that is already dead.
	if err := ctx.Err(); err != nil {
		return nil, &UpdateError{Code: CodeCancelled, Detail: "request context is already cancelled"}
	}
	if req.Kind != "provider_update" && req.Kind != "config_update" {
		return nil, &UpdateError{Code: CodeInvalidField, Detail: "kind must be provider_update or config_update"}
	}
	if len(req.Patch) == 0 {
		return nil, &UpdateError{Code: CodeInvalidField, Detail: "patch is empty"}
	}
	// The release note is free text: surrounding whitespace never counts as
	// content, and the length bound applies to the trimmed note.
	req.Release = strings.TrimSpace(req.Release)
	if len(req.Release) > maxReleaseLength {
		return nil, &UpdateError{Code: CodeInvalidField,
			Detail: fmt.Sprintf("operator_release must not exceed %d characters", maxReleaseLength)}
	}
	for _, key := range sortedKeys(req.Patch) {
		if len(req.Patch[key]) > 4096 {
			return nil, &UpdateError{Code: CodeInvalidField, Detail: key + " value is too long"}
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	cfg := s.effective
	// Classify the patch before anything else. A patch with one unknown or
	// restart-required key is refused as a whole.
	var restartRequired []string
	for _, key := range sortedKeys(req.Patch) {
		route, kind, dynamic, ok := classifyKey(key, cfg)
		// The two update tools are scoped: a provider patch carries route
		// keys only, a config patch only global keys. Mixing them is refused
		// instead of silently applying half of the patch.
		if ok && req.Kind == "provider_update" && route == "" {
			return nil, &UpdateError{Code: CodeInvalidField,
				Detail: key + " is a global field; use worker_config_update for it"}
		}
		if ok && req.Kind == "config_update" && route != "" {
			return nil, &UpdateError{Code: CodeInvalidField,
				Detail: key + " is a route field; use worker_provider_update for it"}
		}
		switch {
		case !ok:
			detail := key + " is not a configuration field of this server"
			if canonical, found := effectiveRouteKey(key, cfg); found {
				detail = key + " is not read by this server; the effective key is " + canonical
			}
			return nil, &UpdateError{Code: CodeInvalidField, Detail: detail}
		case !dynamic:
			if route != "" {
				restartRequired = append(restartRequired, fmt.Sprintf("%s (route %s, kind %s)", key, route, kind))
			} else {
				restartRequired = append(restartRequired, key)
			}
		}
	}
	if len(restartRequired) > 0 {
		return nil, &UpdateError{Code: CodeRestartRequired,
			Detail: "these fields need a server restart; the patch was not applied", Fields: restartRequired}
	}

	// The persisted file is read before the merge, so an override that another
	// process wrote since the last apply is carried forward instead of being
	// silently overwritten. Its revision is the concurrency token of the save.
	var file *overrideFile
	if s.file != nil {
		loaded, err := s.file.load()
		if err != nil {
			return nil, &UpdateError{Code: CodeUnavailable, Detail: err.Error()}
		}
		file = &loaded
	}
	previous := s.overrides
	if file != nil {
		previous = file.Overrides
	}
	merged := mergeOverrides(previous, req.Patch)
	newCfg, err := config.Load(overlayGet(merged, s.base))
	if err != nil {
		return nil, &UpdateError{Code: CodeInvalidConfig, Detail: err.Error()}
	}

	gated := diffGated(cfg, newCfg)
	if len(gated) > 0 && req.Release == "" {
		return nil, &UpdateError{Code: CodeReleaseRequired,
			Detail: "these changes need the explicit operator release in operator_release", Gated: gated}
	}

	routes, profiles, err := wiring.Build(newCfg, s.reuse)
	if err != nil {
		return nil, &UpdateError{Code: CodeInvalidConfig, Detail: err.Error()}
	}
	newPool, err := pool.New(pool.Config{
		Routes:         routes,
		DefaultProfile: newCfg.Profile.Name,
		Blocks:         s.blockSrc,
		Log:            s.logger,
		Now:            s.now,
	})
	if err != nil {
		return nil, &UpdateError{Code: CodeInvalidConfig, Detail: err.Error()}
	}

	// The audit event is written with its own context before any state
	// changes: a configuration change is never committed without its audit
	// record, and a dead request context cannot swallow the record. A failed
	// audit aborts the apply with the running state untouched; the residue is
	// at most an audit event for an apply that was then refused by the
	// persistence or the swap, which the error response and the server log
	// report.
	changes := map[string]string{}
	for _, key := range sortedKeys(req.Patch) {
		before, hadOverride := previous[key]
		if !hadOverride {
			before = s.base(key)
		}
		after := req.Patch[key]
		if after == "" {
			after = s.base(key)
		}
		changes[key] = formatChange(key, before, after)
	}
	if err := s.recordAudit(client, req, changes, gated, s.revision+1); err != nil {
		return nil, &UpdateError{Code: CodeAuditFailed,
			Detail: "audit event not written; the patch was not applied: " + err.Error()}
	}

	// Persist before the swap: a failed persistence aborts the apply with the
	// running state untouched. The audit event of this apply is already on
	// record, so the failure is documented with its own compensating event;
	// without it the trail would present the refused change as applied.
	if file != nil {
		file.Overrides = merged
		if err := s.file.save(*file, client, s.now()); err != nil {
			s.recordApplyFailure(client, req, s.revision+1, "persistence", err)
			return nil, &UpdateError{Code: CodeUnavailable, Detail: "config file not written: " + err.Error()}
		}
	}

	// Swap the runtime and the pool. From here the apply is committed.
	if err := s.execute.ApplyRuntime(execute.Runtime{
		Selector:              selectorFor(newCfg, newPool),
		Provider:              singleProvider(newCfg, routes),
		Profiles:              profiles,
		DefaultProfile:        newCfg.Profile.Name,
		Limits:                newCfg.Limits,
		MonthLimitNano:        newCfg.MonthLimitNano,
		MonthLimitNanoCredits: newCfg.MonthLimitNanoCredits,
	}); err != nil {
		s.recordApplyFailure(client, req, s.revision+1, "runtime_swap", err)
		return nil, &UpdateError{Code: CodeInvalidConfig, Detail: err.Error()}
	}
	// Only after the commit do the reused qoder clients get their new dynamic
	// fields: a retune before the commit would have changed the running server
	// even when persistence or the swap failed. Wiring only reuses clients
	// whose verified identity is unchanged, so a retune failure here cannot
	// happen; it is logged instead of failing a committed apply.
	for _, r := range newCfg.Routes {
		if r.Kind != config.RouteKindQoder {
			continue
		}
		if client, ok := s.reuse[r.Name].(*qoderClient); ok && client != nil {
			if rerr := client.Retune(r.Qoder); rerr != nil && s.logger != nil {
				s.logger.Error("qoder retune failed", "route", r.Name, "error", rerr)
			}
		}
	}
	runCtx, cancel := context.WithCancel(s.poolCtx)
	go newPool.Run(runCtx)
	if s.cancelRun != nil {
		s.cancelRun()
	}
	s.cancelRun = cancel
	s.pool = newPool
	s.effective = newCfg
	s.overrides = merged
	s.revision++

	// Track the live providers and retire the replaced ones after the
	// settlement grace of an order that may still hold them.
	oldProviders := s.reuse
	nextReuse := map[string]provider.Provider{}
	for _, r := range routes {
		nextReuse[r.Name] = r.Provider
	}
	var retired []provider.Provider
	for name, old := range oldProviders {
		if next, keep := nextReuse[name]; keep && next == old {
			continue
		}
		retired = append(retired, old)
	}
	s.reuse = nextReuse
	// The retire grace follows the committed timeout: a replaced provider
	// must outlast every order that was allowed under the new limits.
	s.retireAfter = retireGrace
	if ms := newCfg.Limits.MaxTimeoutMS; ms > 0 {
		if orderBased := time.Duration(ms)*time.Millisecond + 30*time.Second; orderBased > s.retireAfter {
			s.retireAfter = orderBased
		}
	}
	if len(retired) > 0 {
		// The grace is captured now, under the admin mutex: the goroutine
		// reads it without the mutex, so a concurrent apply that moves
		// s.retireAfter must not race with this read.
		grace := s.retireAfter
		go func(providers []provider.Provider, grace time.Duration) {
			time.Sleep(grace)
			for _, p := range providers {
				if closer, ok := p.(interface{ Close() }); ok {
					closer.Close()
				}
			}
		}(retired, grace)
	}

	// The advertised order schema reports the configured limits; after a
	// committed limit change the tool schema is re-registered so that the
	// discovery of a connecting client never negotiates a stale bound. The
	// bounds travel with the callback: it runs under the admin mutex and must
	// not query the service itself.
	if s.schemaSync != nil {
		s.schemaSync(OrderBounds{
			TaskBytes:       newCfg.Limits.MaxTaskBytes,
			ContextBytes:    newCfg.Limits.MaxContextBytes,
			MaxOutputTokens: newCfg.Limits.MaxOutputTokens,
		})
	}
	// The listener's write deadline follows the committed maximum timeout, so
	// a longer order limit does not run into a listener that cuts the answer
	// short. In-flight connections keep their deadline; new ones adopt it.
	if s.httpTimeoutSync != nil {
		s.httpTimeoutSync(time.Duration(newCfg.Limits.MaxTimeoutMS) * time.Millisecond)
	}

	resp := &UpdateResponse{Status: "ok", Revision: s.revision, Changes: changes}
	for _, key := range sortedKeys(req.Patch) {
		resp.Applied = append(resp.Applied, key)
	}
	return resp, nil
}

// selectorFor returns the selector of the new runtime. The single-provider
// mode has no selector and no pool: the provider serves every profile.
func selectorFor(cfg config.Config, newPool *pool.Pool) execute.Selector {
	if cfg.RoutesMode {
		return newPool
	}
	return nil
}

// singleProvider returns the provider of the single-provider mode, or nil in
// the routes mode.
func singleProvider(cfg config.Config, routes []pool.Route) provider.Provider {
	if !cfg.RoutesMode && len(routes) == 1 {
		return routes[0].Provider
	}
	return nil
}

// recordAudit writes the applied update to the ledger event table. It runs
// before the state changes on a context of its own, so the record neither
// blocks on the caller's deadline nor dies with a cancelled request context.
// A failed write aborts the apply; the change is never committed without its
// audit record.
func (s *Service) recordAudit(client string, req UpdateRequest, changes map[string]string, gated []string, revision int64) error {
	doc := map[string]any{"changes": changes, "kind": req.Kind, "revision": revision}
	if len(gated) > 0 {
		doc["operator_release"] = req.Release
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		raw = []byte("{}")
	}
	event := ledger.EventInput{
		Kind: ledger.EventConfigApplied, Client: client,
		Action: req.Kind, Target: "configuration",
		Detail: string(raw), Timestamp: s.now(),
	}
	ctx, cancel := context.WithTimeout(context.Background(), auditTimeout)
	defer cancel()
	return s.ledger.RecordEvent(ctx, event)
}

// recordApplyFailure documents an apply whose audit event was written but
// which then failed to commit, at the stage that refused it. The trail must
// never present a failed configuration change as applied: next to the
// config_applied record of the attempt stands a config_apply_failed record
// with the same revision. A compensating write that itself fails is logged
// loudly; the ledger is then broken anyway and the error response and the
// server log carry the refusal.
func (s *Service) recordApplyFailure(client string, req UpdateRequest, revision int64, stage string, cause error) {
	doc := map[string]any{"committed": false, "revision": revision, "stage": stage, "error": cause.Error()}
	raw, err := json.Marshal(doc)
	if err != nil {
		raw = []byte("{}")
	}
	event := ledger.EventInput{
		Kind: ledger.EventConfigApplyFailed, Client: client,
		Action: req.Kind, Target: "configuration",
		Detail: string(raw), Timestamp: s.now(),
	}
	ctx, cancel := context.WithTimeout(context.Background(), auditTimeout)
	defer cancel()
	if err := s.ledger.RecordEvent(ctx, event); err != nil && s.logger != nil {
		s.logger.Error("apply failure event not written; the trail cannot record the refused apply",
			"stage", stage, "revision", revision, "error", err)
	}
}

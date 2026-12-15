// The apply path of the management API. One update is a durable attempt:
// validation, release gate and route build first; then the audit intent is
// written, the override file is persisted atomically, the runtime and pool are
// swapped, and only after both are committed is the attempt confirmed as
// config_applied. A failure at any boundary rolls the earlier steps back and
// closes the attempt as config_apply_failed; a process end between the steps
// leaves a started attempt that startup reconciliation resolves against the
// committed override file. The attempt id is independent of the configuration
// revision: only a committed attempt consumes a revision.
package admin

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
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
	Status   string `json:"status"`
	Revision int64  `json:"config_revision"`
	// AttemptID identifies the attempt that committed this revision.
	AttemptID string `json:"attempt_id,omitempty"`
	// Persisted is false for a runtime-only update without a configured
	// override file; such a change is not restored by a restart.
	Persisted bool              `json:"persisted"`
	Applied   []string          `json:"applied,omitempty"`
	Changes   map[string]string `json:"changes,omitempty"`
	// Rejected counts foreign override fields that were dropped because they
	// are unknown, restart-required or credentials. Neither their names nor
	// their values are reported.
	Rejected int `json:"rejected_field_count,omitempty"`
}

// maxReleaseLength bounds the free-text release note.
const maxReleaseLength = 512

// attemptSeq is the fallback counter when the random source for an attempt id
// is unavailable.
var attemptSeq atomic.Uint64

// newAttemptID returns a unique identity for one configuration attempt. It is
// independent of the committed configuration revision.
func newAttemptID(now time.Time) string {
	stamp := now.UTC().Format("20060102T150405.000000000Z")
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Sprintf("%s-%d", stamp, attemptSeq.Add(1))
	}
	return stamp + "-" + hex.EncodeToString(raw[:])
}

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
	if err := ctx.Err(); err != nil {
		return nil, &UpdateError{Code: CodeCancelled, Detail: "request context was cancelled while waiting for the apply lock"}
	}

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
			if key == "WORKER_PROFILE_QUALITY" && cfg.RoutesMode {
				detail = config.ProfileQualityRoutesDetail
			} else if canonical, found := effectiveRouteKey(key, cfg); found {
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
	// silently overwritten. Its revision is the concurrency token of the save
	// and of the committed configuration revision.
	var loaded *overrideFile
	if s.file != nil {
		f, err := s.file.load()
		if err != nil {
			return nil, &UpdateError{Code: CodeUnavailable, Detail: err.Error()}
		}
		loaded = &f
	}

	// Validate the foreign override file completely before adopting anything:
	// unknown, restart-required and credential keys are dropped and counted.
	// Their names and values never enter the merge, the audit or the response.
	rejected := []string{}
	validForeign := map[string]string{}
	if loaded != nil {
		rejected = invalidOverrideKeys(loaded.Overrides, cfg)
		validForeign = validOverrideKeys(loaded.Overrides, cfg)
	}

	// The file revision is the concurrency base of the attempt and the
	// committed revision this server reports after a success. A file that went
	// backwards behind the running revision is refused instead of silently
	// rolling back committed configuration.
	runtimeRev := s.revision
	fileRev := runtimeRev
	if loaded != nil {
		if loaded.Revision < s.revision {
			return nil, &UpdateError{Code: CodeUnavailable,
				Detail: fmt.Sprintf("config file revision %d is behind the running revision %d; refusing to roll back the committed configuration",
					loaded.Revision, s.revision)}
		}
		fileRev = loaded.Revision
	}
	targetRev := fileRev + 1

	merged := mergeOverrides(validForeign, req.Patch)
	newCfg, err := config.Load(overlayGet(merged, s.base))
	if err != nil {
		// A foreign file with valid keys but values that cannot be loaded must
		// not keep a valid patch from applying nor endanger the next start:
		// its content is discarded, the patch is validated against the running
		// state and the rewritten file contains only loadable overrides.
		runtimeMerged := mergeOverrides(s.overrides, req.Patch)
		fallbackCfg, fallbackErr := config.Load(overlayGet(runtimeMerged, s.base))
		if fallbackErr != nil {
			return nil, &UpdateError{Code: CodeInvalidConfig, Detail: err.Error()}
		}
		if loaded != nil {
			rejected = append(rejected, sortedKeys(validForeign)...)
		}
		merged = runtimeMerged
		newCfg = fallbackCfg
	}
	// Defensive: the merged override set must stay runtime-applyable. This
	// also guarantees that the file written below is accepted by LoadStartup.
	if invalid := invalidOverrideKeys(merged, cfg); len(invalid) > 0 {
		return nil, &UpdateError{Code: CodeInvalidConfig,
			Detail: "override set contains fields that cannot be applied at runtime: " + strings.Join(invalid, ", ")}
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

	// The audit diff spans every effective change between the running
	// configuration and the state this attempt would commit, including valid
	// foreign overrides that are adopted now.
	changes := diffEffectiveOverrides(s.overrides, merged, s.base, req.Patch)

	// If the attempt has to be rolled back after the file was written, the
	// previous file state is restored. When that previous state carried
	// foreign content that could not be loaded or started (invalid keys or
	// unloadable values), the rollback target is sanitized instead, so a
	// failed apply can never leave the next start blocked by untrusted content.
	rollbackTarget := overrideFile{}
	if loaded != nil {
		rollbackTarget = *loaded
		rollbackOverrides := validForeign
		if _, err := config.Load(overlayGet(rollbackOverrides, s.base)); err != nil {
			rollbackOverrides = s.overrides
		}
		rollbackTarget.Overrides = rollbackOverrides
	}

	if err := ctx.Err(); err != nil {
		return nil, &UpdateError{Code: CodeCancelled, Detail: "request context was cancelled before the attempt started"}
	}

	attemptID := newAttemptID(s.now())
	persisted := loaded != nil

	// 1. Durable intent. It is written with its own bounded context before any
	// state change; a failed write aborts the attempt with the running state
	// untouched. The trail never confirms an attempt as applied without it.
	if err := s.recordAuditStarted(client, req, attemptID, runtimeRev, fileRev, targetRev, changes, len(rejected), gated); err != nil {
		return nil, &UpdateError{Code: CodeAuditFailed,
			Detail: "audit intent not written; the patch was not applied: " + err.Error()}
	}

	// 2. Persist the override file. The atomic rename is the durable commit
	// point of the file; the runtime still serves the old configuration until
	// the swap below.
	if s.hooks.beforePersist != nil {
		s.hooks.beforePersist()
	}
	if loaded != nil {
		next := *loaded
		next.Overrides = merged
		next.AttemptID = attemptID
		if err := s.saveFile(next, client, s.now()); err != nil {
			// The save refuses before the rename, so the previous file stays
			// in place. Close the attempt with its change set.
			_ = s.recordApplyFailed(client, req, attemptID, runtimeRev, fileRev, targetRev, "persistence", changes, len(rejected), err)
			return nil, &UpdateError{Code: CodeUnavailable, Detail: "config file not written: " + err.Error()}
		}
	}
	if s.hooks.afterPersist != nil {
		s.hooks.afterPersist()
	}

	// 3. Swap the runtime and the pool. From here the change is committed only
	// once the completion audit below is durable as well.
	oldRuntime := s.execute.Runtime()
	if s.hooks.beforeRuntimeSwap != nil {
		s.hooks.beforeRuntimeSwap()
	}
	swap := s.execute.ApplyRuntime
	if s.hooks.applyRuntime != nil {
		swap = s.hooks.applyRuntime
	}
	if err := swap(execute.Runtime{
		Selector:              selectorFor(newCfg, newPool),
		Provider:              singleProvider(newCfg, routes),
		Profiles:              profiles,
		DefaultProfile:        newCfg.Profile.Name,
		Limits:                newCfg.Limits,
		MonthLimitNano:        newCfg.MonthLimitNano,
		MonthLimitNanoCredits: newCfg.MonthLimitNanoCredits,
	}); err != nil {
		// The file is already new: roll it back so the next start does not
		// adopt an attempt that failed. If the rollback itself is impossible,
		// the attempt stays pending and startup reconciliation decides from
		// the file.
		if loaded != nil {
			if rerr := s.restoreFile(rollbackTarget, attemptID); rerr != nil {
				if s.logger != nil {
					s.logger.Error("runtime swap failed and the override file could not be rolled back; the attempt stays pending",
						"attempt_id", attemptID, "error", rerr)
				}
				return nil, &UpdateError{Code: CodeUnavailable,
					Detail: "runtime swap failed and the override file could not be rolled back; restart reconciles the attempt: " + err.Error()}
			}
		}
		_ = s.recordApplyFailed(client, req, attemptID, runtimeRev, fileRev, targetRev, "runtime_swap", changes, len(rejected), err)
		return nil, &UpdateError{Code: CodeInvalidConfig, Detail: err.Error()}
	}
	if s.hooks.afterRuntimeSwap != nil {
		s.hooks.afterRuntimeSwap()
	}

	// 4. Confirm the commit in the audit trail. Only now is an attempt
	// config_applied. If the completion cannot be written, the swap and the
	// persisted file are rolled back so that no refused change stays durable.
	if s.hooks.beforeAuditApplied != nil {
		s.hooks.beforeAuditApplied()
	}
	if err := s.recordAuditApplied(client, req, attemptID, runtimeRev, fileRev, targetRev, changes, len(rejected), gated, persisted); err != nil {
		rollbackErr := s.execute.ApplyRuntime(oldRuntime)
		if rollbackErr == nil && loaded != nil {
			rollbackErr = s.restoreFile(rollbackTarget, attemptID)
		}
		if rollbackErr == nil {
			_ = s.recordApplyFailed(client, req, attemptID, runtimeRev, fileRev, targetRev, "audit", changes, len(rejected), err)
			return nil, &UpdateError{Code: CodeAuditFailed,
				Detail: "audit completion not written; the change was rolled back: " + err.Error()}
		}
		// The commit stays on disk; startup reconciliation completes the
		// attempt from the file and the pending intent.
		if s.logger != nil {
			s.logger.Error("audit completion failed and rollback was incomplete; the attempt stays pending for startup reconciliation",
				"attempt_id", attemptID, "error", rollbackErr)
		}
		return nil, &UpdateError{Code: CodeAuditFailed,
			Detail: "audit completion not written and rollback failed; the change stays committed on disk and is reconciled at the next start: " + rollbackErr.Error()}
	}
	if s.hooks.afterAuditApplied != nil {
		s.hooks.afterAuditApplied()
	}

	// 5. Commit the in-memory state. The order is unchanged: the reused qoder
	// clients get their new dynamic fields only now, and the replaced pool is
	// retired after the committed settlement grace.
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
	s.revision = targetRev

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

	resp := &UpdateResponse{
		Status: "ok", Revision: targetRev, AttemptID: attemptID, Persisted: persisted,
		Changes: changes, Rejected: len(rejected),
	}
	for _, key := range sortedKeys(req.Patch) {
		resp.Applied = append(resp.Applied, key)
	}
	return resp, nil
}

// saveFile persists one override state through the file store.
func (s *Service) saveFile(next overrideFile, client string, now time.Time) error {
	return s.file.save(next, client, now)
}

// restoreFile rolls back a persisted attempt. The file store refuses when a
// concurrent writer has advanced the file in the meantime.
func (s *Service) restoreFile(previous overrideFile, attemptID string) error {
	return s.file.restore(previous, attemptID)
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

// recordApplyEvent writes one configuration attempt event with a bounded
// context of its own, so the record neither blocks on the caller's deadline
// nor dies with a cancelled request context.
func (s *Service) recordApplyEvent(kind, client, action string, d applyAudit) error {
	raw, err := json.Marshal(d)
	if err != nil {
		raw = []byte("{}")
	}
	event := ledger.EventInput{
		Kind: kind, Client: client, Action: action, Target: "configuration",
		Detail: string(raw), Timestamp: s.now(),
	}
	ctx, cancel := context.WithTimeout(context.Background(), auditTimeout)
	defer cancel()
	return s.ledger.RecordEvent(ctx, event)
}

// recordAuditStarted writes the durable intent of an attempt before any state
// change. A failed write aborts the attempt. An intent has not persisted
// anything yet, so its persisted flag is false.
func (s *Service) recordAuditStarted(client string, req UpdateRequest, attemptID string, baseRev, fileRev, targetRev int64, changes map[string]string, rejected int, gated []string) error {
	d := applyAudit{
		AttemptID: attemptID, State: attemptStateStarted, Committed: false, Completed: false,
		Kind: req.Kind, BaseRevision: baseRev, FileRevision: fileRev, TargetRevision: targetRev,
		Revision: baseRev, Persisted: false, Changes: changes, RejectedFields: rejected,
	}
	if len(gated) > 0 {
		d.OperatorRelease = req.Release
	}
	return s.recordApplyEvent(ledger.EventConfigApplyStarted, client, req.Kind, d)
}

// recordAuditApplied confirms a committed attempt after persistence and the
// runtime swap succeeded. This is the only event that presents a change as
// applied; its committed and completed flags are true.
func (s *Service) recordAuditApplied(client string, req UpdateRequest, attemptID string, baseRev, fileRev, targetRev int64, changes map[string]string, rejected int, gated []string, persisted bool) error {
	d := applyAudit{
		AttemptID: attemptID, State: attemptStateCommitted, Committed: true, Completed: true,
		Kind: req.Kind, BaseRevision: baseRev, FileRevision: fileRev, TargetRevision: targetRev,
		Revision: targetRev, Persisted: persisted, Changes: changes, RejectedFields: rejected,
	}
	if len(gated) > 0 {
		d.OperatorRelease = req.Release
	}
	return s.recordApplyEvent(ledger.EventConfigApplied, client, req.Kind, d)
}

// recordApplyFailed closes an attempt that did not commit, at the stage that
// refused it. The event carries the attempt id, the refused change set and
// committed=false; it is never paired with a config_applied event. The caller
// decides whether a failed write is logged or aborts a rollback. A failed
// attempt leaves no persisted state, so its persisted flag is false.
func (s *Service) recordApplyFailed(client string, req UpdateRequest, attemptID string, baseRev, fileRev, targetRev int64, stage string, changes map[string]string, rejected int, cause error) error {
	d := applyAudit{
		AttemptID: attemptID, State: attemptStateFailed, Committed: false, Completed: true,
		Kind: req.Kind, BaseRevision: baseRev, FileRevision: fileRev, TargetRevision: targetRev,
		Revision: baseRev, Persisted: false, Stage: stage, Error: cause.Error(),
		Changes: changes, RejectedFields: rejected,
	}
	err := s.recordApplyEvent(ledger.EventConfigApplyFailed, client, req.Kind, d)
	if err != nil && s.logger != nil {
		s.logger.Error("apply failure event not written; the trail cannot record the refused apply",
			"attempt_id", attemptID, "stage", stage, "error", err)
	}
	return err
}

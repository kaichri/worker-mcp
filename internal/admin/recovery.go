// Startup reconciliation of configuration attempts. An apply is a durable
// attempt: the intent (config_apply_started) is written before any state
// change, the override file is committed atomically, the runtime is swapped and
// the completion event (config_applied) is written last. A process end between
// these steps leaves a started attempt without a completion. At startup the
// committed override file decides the effective configuration; this file only
// closes the audit trail for every pending attempt:
//   - the file carries the attempt id: the durable commit happened and the
//     attempt is confirmed as applied with recovered=true;
//   - the file does not carry it: the change did not commit and the attempt is
//     closed as failed with stage interrupted.
//
// Reconciliation never changes the effective configuration and never rewrites
// the override file.
package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"worker-mcp/internal/ledger"
)

// Attempt states of the durable change contract.
const (
	attemptStateStarted   = "started"
	attemptStateCommitted = "committed"
	attemptStateFailed    = "failed"
	stageInterrupted      = "interrupted"
)

// applyAudit is the durable JSON document of one configuration attempt event.
// AttemptID is independent of the configuration revision: only a committed
// attempt consumes a revision, while every attempt carries its own id.
//
// BaseRevision is the committed runtime revision before the attempt,
// FileRevision the persisted revision the attempt builds on (equal unless a
// foreign writer advanced the file) and TargetRevision the revision a commit
// writes. Revision is the committed revision after the event: TargetRevision
// for a committed attempt, the revision in effect after the event for a
// failed one. Persisted is true only on a confirmed commit that was written to
// the override file; intents, failed attempts and runtime-only applies carry
// false.
type applyAudit struct {
	AttemptID       string            `json:"attempt_id"`
	State           string            `json:"state"`
	Committed       bool              `json:"committed"`
	Completed       bool              `json:"completed"`
	Kind            string            `json:"kind"`
	BaseRevision    int64             `json:"base_revision"`
	FileRevision    int64             `json:"file_revision"`
	TargetRevision  int64             `json:"target_revision"`
	Revision        int64             `json:"revision"`
	Persisted       bool              `json:"persisted"`
	Recovered       bool              `json:"recovered,omitempty"`
	Stage           string            `json:"stage,omitempty"`
	Error           string            `json:"error,omitempty"`
	Changes         map[string]string `json:"changes,omitempty"`
	RejectedFields  int               `json:"rejected_field_count,omitempty"`
	OperatorRelease string            `json:"operator_release,omitempty"`
}

// startedAttempt is one parsed intent event with the client and order of its
// ledger row.
type startedAttempt struct {
	eventID int64
	client  string
	detail  applyAudit
}

// reconcileStartupAttempts closes attempts that a previous process started but
// never completed. It runs during Service construction, after LoadStartup has
// validated the override file. A pending attempt whose id is the committed
// file's attempt id AND whose target revision is exactly the committed file
// revision is confirmed as applied (recovered); every other pending attempt is
// closed as interrupted. A file that carries the attempt id with a different
// revision is not confirmed: the attempt's own commit cannot be proven. A
// failure to read or write the audit trail is returned: the caller refuses to
// start an unaudited configuration change.
func (s *Service) reconcileStartupAttempts() error {
	if s.ledger == nil {
		return nil
	}
	scanCtx, cancel := context.WithTimeout(context.Background(), auditTimeout)
	defer cancel()
	events, err := s.ledger.ConfigAttemptEvents(scanCtx, 10000)
	if err != nil {
		return fmt.Errorf("startup: read configuration attempts: %w", err)
	}
	if len(events) == 0 {
		return nil
	}
	started := map[string]startedAttempt{}
	completed := map[string]bool{}
	// Events are newest first; process oldest first so that a later pending
	// attempt is not shadowed by an earlier one.
	for i := len(events) - 1; i >= 0; i-- {
		e := events[i]
		var d applyAudit
		if err := json.Unmarshal([]byte(e.Detail), &d); err != nil {
			continue
		}
		if d.AttemptID == "" {
			// Legacy events without attempt identity are not part of the
			// durable attempt contract; they are never treated as pending.
			continue
		}
		switch e.Kind {
		case ledger.EventConfigApplyStarted:
			if _, seen := started[d.AttemptID]; !seen {
				started[d.AttemptID] = startedAttempt{eventID: e.ID, client: e.Client, detail: d}
			}
		case ledger.EventConfigApplied, ledger.EventConfigApplyFailed:
			completed[d.AttemptID] = true
		}
	}

	var pending []startedAttempt
	for id, a := range started {
		if !completed[id] {
			pending = append(pending, a)
		}
	}
	sort.Slice(pending, func(i, j int) bool { return pending[i].eventID < pending[j].eventID })

	fileAttempt := ""
	fileRevision := int64(0)
	if s.startup != nil {
		fileAttempt = s.startup.AttemptID
		fileRevision = s.startup.Revision
	}
	for _, p := range pending {
		id := p.detail.AttemptID
		if fileAttempt != "" && id == fileAttempt && fileRevision == p.detail.TargetRevision {
			d := applyAudit{
				AttemptID: id, State: attemptStateCommitted, Committed: true, Completed: true,
				Kind: p.detail.Kind, BaseRevision: p.detail.BaseRevision, FileRevision: p.detail.FileRevision,
				TargetRevision: p.detail.TargetRevision, Revision: fileRevision, Persisted: true, Recovered: true,
				Changes: p.detail.Changes, RejectedFields: p.detail.RejectedFields, OperatorRelease: p.detail.OperatorRelease,
			}
			if err := s.recordApplyEvent(ledger.EventConfigApplied, p.client, p.detail.Kind, d); err != nil {
				return fmt.Errorf("startup: confirm committed configuration attempt %s: %w", id, err)
			}
			if s.logger != nil {
				s.logger.Warn("recovered committed configuration attempt",
					"attempt_id", id, "revision", fileRevision, "base_revision", p.detail.BaseRevision, "target_revision", p.detail.TargetRevision)
			}
			continue
		}
		revisionAfter := p.detail.BaseRevision
		failedFileRevision := p.detail.FileRevision
		if s.startup != nil {
			revisionAfter = s.revision
			failedFileRevision = fileRevision
		}
		errText := "process ended before the configuration change committed"
		if fileAttempt != "" && id == fileAttempt {
			errText = fmt.Sprintf("the committed file revision %d does not match the attempt target revision %d; the attempt was not confirmed",
				fileRevision, p.detail.TargetRevision)
		}
		d := applyAudit{
			AttemptID: id, State: attemptStateFailed, Committed: false, Completed: true,
			Kind: p.detail.Kind, BaseRevision: p.detail.BaseRevision, FileRevision: failedFileRevision,
			TargetRevision: p.detail.TargetRevision, Revision: revisionAfter, Persisted: false,
			Stage: stageInterrupted, Error: errText,
			Changes: p.detail.Changes, RejectedFields: p.detail.RejectedFields,
		}
		if err := s.recordApplyEvent(ledger.EventConfigApplyFailed, p.client, p.detail.Kind, d); err != nil {
			return fmt.Errorf("startup: close interrupted configuration attempt %s: %w", id, err)
		}
		if s.logger != nil {
			s.logger.Warn("closed interrupted configuration attempt",
				"attempt_id", id, "base_revision", p.detail.BaseRevision, "target_revision", p.detail.TargetRevision)
		}
	}
	return nil
}

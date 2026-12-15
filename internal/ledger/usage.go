// Usage queries aggregate the ledger for the management API. Every aggregate
// reads only what was actually stored: a value that was never reported stays
// unknown and is reported as an unknown count, never as zero.
package ledger

import (
	"context"
	"time"
)

// Event kinds of the event table. A configuration change is a durable attempt:
// EventConfigApplyStarted records the intent before any state changes,
// EventConfigApplied confirms a committed configuration revision and
// EventConfigApplyFailed closes an attempt that did not commit. An attempt is
// identified by its attempt_id, which is independent of the configuration
// revision; the trail never presents a failed or interrupted attempt as
// applied.
const (
	EventAudit              = "audit"
	EventRejected           = "rejected"
	EventDuplicate          = "duplicate"
	EventConfigApplyStarted = "config_apply_started"
	EventConfigApplied      = "config_applied"
	EventConfigApplyFailed  = "config_apply_failed"
)

// EventInput is one recorded event. Detail carries a JSON document, for audits
// the changed fields with their before and after values, for rejections the
// error code and scope. Target names the changed object, for example a
// configuration revision or a request id.
type EventInput struct {
	Kind      string
	Client    string
	Action    string
	Target    string
	Detail    string
	Timestamp time.Time
}

// RecordEvent persists one event. A failed event write never fails the
// operation that produced it; the caller logs the error instead.
func (l *Ledger) RecordEvent(ctx context.Context, in EventInput) error {
	if in.Timestamp.IsZero() {
		in.Timestamp = nowUTC()
	}
	_, err := l.db.ExecContext(ctx,
		`INSERT INTO events(kind, client, action, target, detail, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		in.Kind, in.Client, in.Action, in.Target, in.Detail,
		in.Timestamp.UTC().Format(time.RFC3339Nano))
	return err
}

// Event is one stored event row without its full detail document.
type Event struct {
	ID        int64
	Kind      string
	Client    string
	Action    string
	Target    string
	Detail    string
	CreatedAt string
}

// Events lists events of one kind inside a time window, newest first. An empty
// kind lists all kinds. A nil from or to opens that side of the window.
func (l *Ledger) Events(ctx context.Context, kind string, from, to *time.Time, limit int) ([]Event, error) {
	if limit <= 0 {
		limit = 100
	}
	query := `SELECT id, kind, client, action, target, detail, created_at FROM events WHERE created_at >= ? AND created_at < ?`
	args := stampArgs(from, to)
	if kind != "" {
		query = `SELECT id, kind, client, action, target, detail, created_at FROM events WHERE kind = ? AND created_at >= ? AND created_at < ?`
		args = append([]any{kind}, args...)
	}
	query += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := l.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.Kind, &e.Client, &e.Action, &e.Target, &e.Detail, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ConfigAttemptEvents returns the configuration attempt events of all three
// attempt kinds, newest first, up to limit. Startup reconciliation scans them
// to find attempts that were started but never completed.
func (l *Ledger) ConfigAttemptEvents(ctx context.Context, limit int) ([]Event, error) {
	if limit <= 0 {
		limit = 10000
	}
	rows, err := l.db.QueryContext(ctx,
		`SELECT id, kind, client, action, target, detail, created_at FROM events
		 WHERE kind IN (?, ?, ?) ORDER BY id DESC LIMIT ?`,
		EventConfigApplyStarted, EventConfigApplied, EventConfigApplyFailed, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.Kind, &e.Client, &e.Action, &e.Target, &e.Detail, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// stampArgs returns the inclusive from and exclusive to bounds as RFC3339
// strings. An open side uses bounds that every stored stamp satisfies.
func stampArgs(from, to *time.Time) []any {
	fromStamp, toStamp := "0000-01-01T00:00:00Z", "9999-12-31T23:59:59Z"
	if from != nil {
		fromStamp = from.UTC().Format(time.RFC3339Nano)
	}
	if to != nil {
		toStamp = to.UTC().Format(time.RFC3339Nano)
	}
	return []any{fromStamp, toStamp}
}

// ProviderUsage aggregates the attempts of one provider and model inside the
// window. Sums only cover reported values; the unknown counts name the rows
// whose value stayed unknown, so a zero sum with unknown counts is not a zero.
type ProviderUsage struct {
	Provider string
	Model    string
	Attempts int
	// Completed, Failed, Unresolved count the attempts by the final order
	// status. Released attempts that failed the order are part of Failed.
	Completed  int
	Failed     int
	Unresolved int
	// Reserved and Sent are attempts that had not settled inside the window
	// view: Reserved was never sent, Sent is still in flight.
	Reserved int
	Sent     int
	// Truncated and Unconfirmed count the reported finish reasons. A finish
	// reason that was never reported stays unknown.
	Truncated   int
	Unconfirmed int
	Overruns    int
	// Token sums with their unknown counts.
	InputTokens      int64
	InputUnknown     int
	OutputTokens     int64
	OutputUnknown    int
	ReasoningTokens  int64
	ReasoningUnknown int
	// Duration over attempts that finished. Zero with FinishedZero attempts
	// means unknown.
	DurationMSAvg float64
	DurationMSMax int64
	FinishedZero  int
	// Cost in nano units with their unknown counts.
	ReportedNano    int64
	ReportedUnknown int
	BoundNano       int64
	ReportedCredits int64
	CreditsUnknown  int
	BoundCredits    int64
}

// ClientUsage aggregates the orders of one client.
type ClientUsage struct {
	Client     string
	Orders     int
	Completed  int
	Failed     int
	Unresolved int
}

// UsageStats is the aggregate of one window.
type UsageStats struct {
	From       string
	To         string
	Orders     int
	Completed  int
	Failed     int
	Unresolved int
	InProgress int
	// CloudOrders counts orders that carried cloud_allowed.
	CloudOrders int
	// ByProfile, ByDataClass map their value to the order count.
	ByProfile   map[string]int
	ByDataClass map[string]int
	// Providers holds one aggregate per provider and requested model.
	Providers []ProviderUsage
	// Clients holds one aggregate per client, sorted by client name.
	Clients []ClientUsage
	// Duplicates counts duplicate replays that were served from the ledger.
	Duplicates int
	// Rejections maps the error code to the count of orders that were refused
	// before any attempt was made, for example validation, budget or block.
	Rejections map[string]int
}

// UsageStats aggregates orders and attempts whose order was created inside
// the window [from, to). A nil bound opens that side.
func (l *Ledger) UsageStats(ctx context.Context, from, to *time.Time) (UsageStats, error) {
	var stats UsageStats
	fromStamp, toStamp := bounds(from, to)
	stats.From, stats.To = fromStamp, toStamp

	if err := l.db.QueryRowContext(ctx, `SELECT
		COUNT(*),
		COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(cloud_allowed), 0)
		FROM requests WHERE created_at >= ? AND created_at < ?`,
		RequestCompleted, RequestFailed, RequestUnresolved, RequestInProgress,
		fromStamp, toStamp).Scan(&stats.Orders, &stats.Completed, &stats.Failed,
		&stats.Unresolved, &stats.InProgress, &stats.CloudOrders); err != nil {
		return stats, err
	}
	if err := l.groupCounts(ctx, `SELECT profile, COUNT(*) FROM requests`, fromStamp, toStamp, &stats.ByProfile); err != nil {
		return stats, err
	}
	if err := l.groupCounts(ctx, `SELECT data_class, COUNT(*) FROM requests`, fromStamp, toStamp, &stats.ByDataClass); err != nil {
		return stats, err
	}

	// Flexible local routes can answer with a different allowed model than the
	// route requested; the answering model is the metering identity, so the
	// aggregate groups by the actual model and falls back to the requested one
	// only for attempts that never received an answer.
	rows, err := l.db.QueryContext(ctx, `SELECT
		a.provider, COALESCE(a.actual_model, a.requested_model), COUNT(*),
		COALESCE(SUM(CASE WHEN r.status = ? THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN r.status = ? THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN r.status = ? THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN a.state = ? THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN a.state = ? THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN a.finish_reason = 'length' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN a.finish_reason IS NOT NULL AND a.finish_reason <> 'stop' AND a.finish_reason <> 'length' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(a.overrun), 0),
		COALESCE(SUM(a.input_tokens), 0), COALESCE(SUM(CASE WHEN a.input_tokens IS NULL THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(a.output_tokens), 0), COALESCE(SUM(CASE WHEN a.output_tokens IS NULL THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(a.reasoning_tokens), 0), COALESCE(SUM(CASE WHEN a.reasoning_tokens IS NULL THEN 1 ELSE 0 END), 0),
		COALESCE(AVG(a.duration_ms), 0), COALESCE(MAX(a.duration_ms), 0),
		COALESCE(SUM(CASE WHEN a.duration_ms IS NULL THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(a.reported_nano), 0), COALESCE(SUM(CASE WHEN a.reported_nano IS NULL THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(a.bound_nano), 0),
		COALESCE(SUM(a.reported_credits), 0), COALESCE(SUM(CASE WHEN a.reported_credits IS NULL THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(a.bound_credits), 0)
		FROM attempts a JOIN requests r ON r.id = a.request_pk
		WHERE r.created_at >= ? AND r.created_at < ?
		GROUP BY a.provider, COALESCE(a.actual_model, a.requested_model)
		ORDER BY a.provider, COALESCE(a.actual_model, a.requested_model)`,
		RequestCompleted, RequestFailed, RequestUnresolved, StateReserved, StateSent,
		fromStamp, toStamp)
	if err != nil {
		return stats, err
	}
	defer rows.Close()
	for rows.Next() {
		var p ProviderUsage
		if err := rows.Scan(&p.Provider, &p.Model, &p.Attempts,
			&p.Completed, &p.Failed, &p.Unresolved, &p.Reserved, &p.Sent,
			&p.Truncated, &p.Unconfirmed, &p.Overruns,
			&p.InputTokens, &p.InputUnknown, &p.OutputTokens, &p.OutputUnknown,
			&p.ReasoningTokens, &p.ReasoningUnknown,
			&p.DurationMSAvg, &p.DurationMSMax, &p.FinishedZero,
			&p.ReportedNano, &p.ReportedUnknown, &p.BoundNano,
			&p.ReportedCredits, &p.CreditsUnknown, &p.BoundCredits); err != nil {
			return stats, err
		}
		stats.Providers = append(stats.Providers, p)
	}
	if err := rows.Err(); err != nil {
		return stats, err
	}

	clientRows, err := l.db.QueryContext(ctx, `SELECT client,
		COUNT(*),
		COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0)
		FROM requests WHERE created_at >= ? AND created_at < ? GROUP BY client ORDER BY client`,
		RequestCompleted, RequestFailed, RequestUnresolved, fromStamp, toStamp)
	if err != nil {
		return stats, err
	}
	defer clientRows.Close()
	for clientRows.Next() {
		var c ClientUsage
		if err := clientRows.Scan(&c.Client, &c.Orders, &c.Completed, &c.Failed, &c.Unresolved); err != nil {
			return stats, err
		}
		stats.Clients = append(stats.Clients, c)
	}
	if err := clientRows.Err(); err != nil {
		return stats, err
	}

	var duplicates int
	if err := l.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM events WHERE kind = ? AND created_at >= ? AND created_at < ?`,
		EventDuplicate, fromStamp, toStamp).Scan(&duplicates); err != nil {
		return stats, err
	}
	stats.Duplicates = duplicates
	rejections, err := l.countEventsByAction(ctx, EventRejected, fromStamp, toStamp)
	if err != nil {
		return stats, err
	}
	stats.Rejections = rejections
	return stats, nil
}

func (l *Ledger) countEventsByAction(ctx context.Context, kind, fromStamp, toStamp string) (map[string]int, error) {
	rows, err := l.db.QueryContext(ctx,
		`SELECT action, COUNT(*) FROM events WHERE kind = ? AND created_at >= ? AND created_at < ? GROUP BY action`,
		kind, fromStamp, toStamp)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var action string
		var n int
		if err := rows.Scan(&action, &n); err != nil {
			return nil, err
		}
		out[action] = n
	}
	return out, rows.Err()
}

func (l *Ledger) groupCounts(ctx context.Context, base, fromStamp, toStamp string, into *map[string]int) error {
	rows, err := l.db.QueryContext(ctx, base+` WHERE created_at >= ? AND created_at < ? GROUP BY 1`, fromStamp, toStamp)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var key string
		var n int
		if err := rows.Scan(&key, &n); err != nil {
			return err
		}
		out[key] = n
	}
	*into = out
	return rows.Err()
}

func bounds(from, to *time.Time) (string, string) {
	stamps := stampArgs(from, to)
	return stamps[0].(string), stamps[1].(string)
}

// HistoryOptions selects the orders of one history query.
type HistoryOptions struct {
	// Limit bounds the number of orders, 1 to 100.
	Limit int
	// RequestID selects exactly one order of all clients when set. Client is
	// then ignored.
	RequestID string
	// Client filters by client when set.
	Client string
	// Status filters by order status when set.
	Status string
	// IncludeResult returns the stored result text of a single order lookup.
	// List queries never return results.
	IncludeResult bool
}

// HistoryAttempt is one attempt of a history order. Result text, task and
// context are never part of it.
type HistoryAttempt struct {
	AttemptNo      int    `json:"attempt_no"`
	Provider       string `json:"provider"`
	RequestedModel string `json:"requested_model"`
	ActualModel    string `json:"actual_model,omitempty"`
	Subprovider    string `json:"subprovider,omitempty"`
	State          string `json:"state"`
	ErrorCode      string `json:"error_code,omitempty"`
	ErrorScope     string `json:"error_scope,omitempty"`
	FinishReason   string `json:"finish_reason,omitempty"`
	// DurationMS is the measured attempt duration in milliseconds. It is nil
	// when no duration was recorded: attempts still in flight (reserved or
	// sent) and attempts closed by startup recovery (released or held) were
	// never measured, which is unknown and not zero seconds. The field is
	// serialized without omitempty so unknown stays an explicit JSON null
	// while a measured zero remains 0.
	DurationMS      *int64 `json:"duration_ms"`
	InputTokens     *int64 `json:"input_tokens,omitempty"`
	OutputTokens    *int64 `json:"output_tokens,omitempty"`
	ReasoningTokens *int64 `json:"reasoning_tokens,omitempty"`
	ReportedNano    *int64 `json:"reported_nano,omitempty"`
	BoundNano       int64  `json:"bound_nano,omitempty"`
	CostSource      string `json:"cost_source,omitempty"`
	ReportedCredits *int64 `json:"reported_credits,omitempty"`
	BoundCredits    int64  `json:"bound_credits,omitempty"`
	CreditsSource   string `json:"credits_source,omitempty"`
	Overrun         bool   `json:"overrun,omitempty"`
	SentAt          string `json:"sent_at,omitempty"`
	FinishedAt      string `json:"finished_at,omitempty"`
}

// HistoryOrder is one order of the history. The fingerprint is omitted: it is
// an internal identity, not an operational fact.
type HistoryOrder struct {
	Client       string           `json:"client"`
	RequestID    string           `json:"request_id"`
	Profile      string           `json:"profile"`
	DataClass    string           `json:"data_class"`
	CloudAllowed bool             `json:"cloud_allowed"`
	Status       string           `json:"status"`
	CreatedAt    string           `json:"created_at"`
	UpdatedAt    string           `json:"updated_at"`
	Attempts     []HistoryAttempt `json:"attempts,omitempty"`
	// Result is only filled for a single order lookup that asked for it.
	Result string `json:"result,omitempty"`
}

// History lists the newest orders matching the options, newest first. Without
// RequestID it is a list query and never returns stored results. RequestID
// selects across all clients; Client is ignored when RequestID is set.
func (l *Ledger) History(ctx context.Context, opts HistoryOptions) ([]HistoryOrder, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	query := `SELECT id, client, request_id, profile, data_class, cloud_allowed, status, created_at, updated_at
		FROM requests`
	var where []string
	var args []any
	if opts.RequestID != "" {
		where = append(where, "request_id = ?")
		args = append(args, opts.RequestID)
	}
	if opts.Client != "" && opts.RequestID == "" {
		where = append(where, "client = ?")
		args = append(args, opts.Client)
	}
	if opts.Status != "" {
		where = append(where, "status = ?")
		args = append(args, opts.Status)
	}
	if len(where) > 0 {
		query += " WHERE " + where[0]
		for _, w := range where[1:] {
			query += " AND " + w
		}
	}
	query += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := l.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type keyed struct {
		order  HistoryOrder
		pk     int64
		result *string
	}
	var out []keyed
	for rows.Next() {
		var k keyed
		var cloud int
		if err := rows.Scan(&k.pk, &k.order.Client, &k.order.RequestID, &k.order.Profile,
			&k.order.DataClass, &cloud, &k.order.Status, &k.order.CreatedAt, &k.order.UpdatedAt); err != nil {
			return nil, err
		}
		k.order.CloudAllowed = cloud == 1
		out = append(out, k)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		attempts, result, err := l.historyAttempts(ctx, out[i].pk)
		if err != nil {
			return nil, err
		}
		out[i].order.Attempts = attempts
		// Result text is only ever returned for a single request_id lookup.
		if opts.IncludeResult && opts.RequestID != "" && result != nil {
			out[i].order.Result = *result
		}
	}
	orders := make([]HistoryOrder, 0, len(out))
	for _, k := range out {
		orders = append(orders, k.order)
	}
	return orders, nil
}

func (l *Ledger) historyAttempts(ctx context.Context, requestPK int64) ([]HistoryAttempt, *string, error) {
	rows, err := l.db.QueryContext(ctx, `SELECT attempt_no, provider, requested_model, actual_model, subprovider,
		state, error_code, error_scope, finish_reason, duration_ms, input_tokens, output_tokens, reasoning_tokens,
		reported_nano, bound_nano, cost_source, reported_credits, bound_credits, credits_source, overrun,
		sent_at, finished_at, result_json
		FROM attempts WHERE request_pk = ? ORDER BY attempt_no`, requestPK)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var out []HistoryAttempt
	var result *string
	for rows.Next() {
		var a HistoryAttempt
		var actual, subprovider, errorCode, errorScope, finishReason, costSource, creditsSource,
			sentAt, finishedAt *string
		var overrun int
		if err := rows.Scan(&a.AttemptNo, &a.Provider, &a.RequestedModel, &actual, &subprovider,
			&a.State, &errorCode, &errorScope, &finishReason, &a.DurationMS, &a.InputTokens, &a.OutputTokens,
			&a.ReasoningTokens, &a.ReportedNano, &a.BoundNano, &costSource, &a.ReportedCredits,
			&a.BoundCredits, &creditsSource, &overrun, &sentAt, &finishedAt, &result); err != nil {
			return nil, nil, err
		}
		a.ActualModel = deref(actual)
		a.Subprovider = deref(subprovider)
		a.ErrorCode = deref(errorCode)
		a.ErrorScope = deref(errorScope)
		a.FinishReason = deref(finishReason)
		a.CostSource = deref(costSource)
		a.CreditsSource = deref(creditsSource)
		a.SentAt = deref(sentAt)
		a.FinishedAt = deref(finishedAt)
		a.Overrun = overrun == 1
		out = append(out, a)
	}
	return out, result, rows.Err()
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

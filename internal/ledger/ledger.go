// Package ledger persists orders, attempts and cost reservations in SQLite.
package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// SchemaVersion is the current schema revision.
const SchemaVersion = 1

const (
	StateReserved = "reserved"
	StateSent     = "sent"
	StateBooked   = "booked"
	StateReleased = "released"
	StateHeld     = "held"
)

const (
	RequestInProgress = "in_progress"
	RequestCompleted  = "completed"
	RequestFailed     = "failed"
	RequestUnresolved = "unresolved"
)

const unitNanoUSD = "nano_usd"

// Ledger is the single writer on the local SQLite database.
type Ledger struct {
	db   *sql.DB
	path string
}

// Open creates or opens the ledger and applies pending migrations.
func Open(ctx context.Context, path string) (*Ledger, error) {
	if path == "" {
		return nil, errors.New("ledger: empty path")
	}
	dsn := "file:" + filepath.ToSlash(path) + "?" + url.Values{
		"_pragma": []string{
			"journal_mode(WAL)",
			"synchronous(FULL)",
			"busy_timeout(5000)",
			"foreign_keys(1)",
		},
		"_txlock": []string{"immediate"},
	}.Encode()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	l := &Ledger{db: db, path: path}
	if err := l.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return l, nil
}

func (l *Ledger) Close() error { return l.db.Close() }

// Path returns the database file path.
func (l *Ledger) Path() string { return l.path }

func (l *Ledger) migrate(ctx context.Context) error {
	if _, err := l.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_version (
		version INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("ledger: schema_version: %w", err)
	}
	var current int
	if err := l.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_version`).Scan(&current); err != nil {
		return fmt.Errorf("ledger: read version: %w", err)
	}
	if current > SchemaVersion {
		return fmt.Errorf("ledger: database schema %d is newer than supported %d", current, SchemaVersion)
	}
	if current == SchemaVersion {
		return nil
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, schemaV1); err != nil {
		return fmt.Errorf("ledger: apply schema %d: %w", SchemaVersion, err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_version(version, applied_at) VALUES (?, ?)`,
		SchemaVersion, nowUTC().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	return tx.Commit()
}

const schemaV1 = `
CREATE TABLE requests (
	id INTEGER PRIMARY KEY,
	client TEXT NOT NULL,
	request_id TEXT NOT NULL,
	fingerprint TEXT NOT NULL,
	profile TEXT NOT NULL,
	data_class TEXT NOT NULL,
	cloud_allowed INTEGER NOT NULL,
	status TEXT NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	UNIQUE(client, request_id)
);
CREATE TABLE attempts (
	id INTEGER PRIMARY KEY,
	request_pk INTEGER NOT NULL REFERENCES requests(id),
	attempt_no INTEGER NOT NULL,
	provider TEXT NOT NULL,
	requested_model TEXT NOT NULL,
	actual_model TEXT,
	subprovider TEXT,
	state TEXT NOT NULL,
	bound_nano INTEGER NOT NULL,
	reported_nano INTEGER,
	cost_source TEXT,
	input_tokens INTEGER,
	output_tokens INTEGER,
	error_code TEXT,
	error_scope TEXT,
	overrun INTEGER NOT NULL DEFAULT 0,
	sent_at TEXT,
	finished_at TEXT,
	duration_ms INTEGER,
	result_json TEXT,
	UNIQUE(request_pk, attempt_no)
);
CREATE TABLE reservations (
	id INTEGER PRIMARY KEY,
	attempt_pk INTEGER NOT NULL REFERENCES attempts(id),
	window TEXT NOT NULL,
	unit TEXT NOT NULL,
	amount INTEGER NOT NULL,
	state TEXT NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	UNIQUE(attempt_pk, window)
);
CREATE TABLE route_blocks (
	id INTEGER PRIMARY KEY,
	provider TEXT NOT NULL,
	model TEXT NOT NULL,
	reason TEXT NOT NULL,
	active INTEGER NOT NULL,
	created_at TEXT NOT NULL
);
CREATE INDEX reservations_window_state ON reservations(window, state);
CREATE INDEX attempts_request ON attempts(request_pk, attempt_no);
`

// Ping verifies that the database is readable.
func (l *Ledger) Ping(ctx context.Context) error {
	var one int
	return l.db.QueryRowContext(ctx, `SELECT 1`).Scan(&one)
}

// SchemaVersion reads the applied schema revision.
func (l *Ledger) SchemaVersion(ctx context.Context) (int, error) {
	var v int
	err := l.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_version`).Scan(&v)
	return v, err
}

// IntegrityCheck runs SQLite's integrity check.
func (l *Ledger) IntegrityCheck(ctx context.Context) (string, error) {
	var result string
	err := l.db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&result)
	return result, err
}

// JournalMode reports the effective journal mode.
func (l *Ledger) JournalMode(ctx context.Context) (string, error) {
	var mode string
	err := l.db.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode)
	return mode, err
}

// Synchronous reports the effective synchronous setting.
func (l *Ledger) Synchronous(ctx context.Context) (int, error) {
	var level int
	err := l.db.QueryRowContext(ctx, `PRAGMA synchronous`).Scan(&level)
	return level, err
}

// ReserveInput describes one order that wants a payable attempt.
type ReserveInput struct {
	Client           string
	RequestID        string
	Fingerprint      string
	Profile          string
	DataClass        string
	CloudAllowed     bool
	Provider         string
	RequestedModel   string
	BoundNano        int64
	RequestLimitNano int64
	MonthWindow      string
	MonthLimitNano   int64
	Now              time.Time
}

// Stored is the outcome of an already known order.
type Stored struct {
	State    string
	Response string
}

// Outcome reports what Reserve decided.
type Outcome struct {
	RequestPK     int64
	AttemptPK     int64
	AttemptNo     int
	Duplicate     bool
	Mismatch      bool
	RequestLimit  bool
	MonthExceeded bool
	BlockedReason string
	Stored        *Stored
}

// Reserve atomically checks limits and books the attempt, or reports why not.
func (l *Ledger) Reserve(ctx context.Context, in ReserveInput) (Outcome, error) {
	var out Outcome
	if in.BoundNano < 0 || in.RequestLimitNano < 0 || in.MonthLimitNano < 0 {
		return out, errors.New("ledger: negative limit")
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()

	var requestPK int64
	var fingerprint string
	err = tx.QueryRowContext(ctx,
		`SELECT id, fingerprint FROM requests WHERE client = ? AND request_id = ?`,
		in.Client, in.RequestID).Scan(&requestPK, &fingerprint)
	switch {
	case err == nil:
		if fingerprint != in.Fingerprint {
			out.Mismatch = true
			return out, nil
		}
		var attemptPK int64
		var attemptNo int
		var state string
		var response sql.NullString
		err = tx.QueryRowContext(ctx,
			`SELECT id, attempt_no, state, result_json FROM attempts
			 WHERE request_pk = ? ORDER BY attempt_no DESC LIMIT 1`,
			requestPK).Scan(&attemptPK, &attemptNo, &state, &response)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return out, err
		}
		if err == nil && !(state == StateReleased && !response.Valid) {
			out.Duplicate = true
			out.RequestPK = requestPK
			out.AttemptPK = attemptPK
			out.AttemptNo = attemptNo
			out.Stored = &Stored{State: state, Response: response.String}
			return out, nil
		}
		out.AttemptNo = attemptNo + 1
	case errors.Is(err, sql.ErrNoRows):
		requestPK = 0
	default:
		return out, err
	}

	var reason string
	err = tx.QueryRowContext(ctx,
		`SELECT reason FROM route_blocks WHERE provider = ? AND model = ? AND active = 1
		 ORDER BY id DESC LIMIT 1`, in.Provider, in.RequestedModel).Scan(&reason)
	if err == nil {
		out.BlockedReason = reason
		return out, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}

	if in.BoundNano > in.RequestLimitNano {
		out.RequestLimit = true
		return out, nil
	}
	var booked int64
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(amount), 0) FROM reservations
		 WHERE window = ? AND unit = ? AND state IN ('open', 'booked', 'held')`,
		in.MonthWindow, unitNanoUSD).Scan(&booked); err != nil {
		return out, err
	}
	if booked+in.BoundNano > in.MonthLimitNano {
		out.MonthExceeded = true
		return out, nil
	}

	now := in.Now.UTC().Format(time.RFC3339Nano)
	if requestPK == 0 {
		out.AttemptNo = 1
		res, err := tx.ExecContext(ctx,
			`INSERT INTO requests(client, request_id, fingerprint, profile, data_class, cloud_allowed,
			 status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			in.Client, in.RequestID, in.Fingerprint, in.Profile, in.DataClass, boolToInt(in.CloudAllowed),
			RequestInProgress, now, now)
		if err != nil {
			return out, err
		}
		requestPK, err = res.LastInsertId()
		if err != nil {
			return out, err
		}
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO attempts(request_pk, attempt_no, provider, requested_model, state, bound_nano)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		requestPK, out.AttemptNo, in.Provider, in.RequestedModel, StateReserved, in.BoundNano)
	if err != nil {
		return out, err
	}
	attemptPK, err := res.LastInsertId()
	if err != nil {
		return out, err
	}
	for _, window := range []string{in.MonthWindow, "request"} {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO reservations(attempt_pk, window, unit, amount, state, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			attemptPK, window, unitNanoUSD, in.BoundNano, "open", now, now); err != nil {
			return out, err
		}
	}
	if err := tx.Commit(); err != nil {
		return out, err
	}
	out.RequestPK = requestPK
	out.AttemptPK = attemptPK
	return out, nil
}

// MarkSent durably records that the attempt may have been transmitted.
func (l *Ledger) MarkSent(ctx context.Context, attemptPK int64, now time.Time) error {
	res, err := l.db.ExecContext(ctx,
		`UPDATE attempts SET state = ?, sent_at = ? WHERE id = ? AND state = ?`,
		StateSent, now.UTC().Format(time.RFC3339Nano), attemptPK, StateReserved)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return fmt.Errorf("ledger: attempt %d not reservable for send", attemptPK)
	}
	return nil
}

// SettleInput closes an attempt with its final accounting state.
type SettleInput struct {
	AttemptPK    int64
	State        string
	ReportedNano *int64
	CostSource   string
	InputTokens  *int64
	OutputTokens *int64
	ActualModel  string
	Subprovider  string
	ErrorCode    string
	ErrorScope   string
	DurationMS   int64
	Overrun      bool
	Response     string
	Now          time.Time
}

// Settle books the attempt exactly once and updates its reservations.
func (l *Ledger) Settle(ctx context.Context, in SettleInput) error {
	switch in.State {
	case StateBooked, StateReleased, StateHeld:
	default:
		return fmt.Errorf("ledger: invalid settle state %q", in.State)
	}
	if in.State == StateBooked && in.ReportedNano == nil {
		return errors.New("ledger: booked attempt needs a reported amount")
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var requestPK int64
	var current string
	var bound int64
	if err := tx.QueryRowContext(ctx, `SELECT request_pk, state, bound_nano FROM attempts WHERE id = ?`,
		in.AttemptPK).Scan(&requestPK, &current, &bound); err != nil {
		return err
	}
	if current != StateReserved && current != StateSent {
		return fmt.Errorf("ledger: attempt %d already settled (%s)", in.AttemptPK, current)
	}
	now := in.Now.UTC().Format(time.RFC3339Nano)
	if _, err := tx.ExecContext(ctx,
		`UPDATE attempts SET state = ?, reported_nano = ?, cost_source = ?, input_tokens = ?,
		 output_tokens = ?, actual_model = ?, subprovider = ?, error_code = ?, error_scope = ?,
		 overrun = ?, finished_at = ?, duration_ms = ?, result_json = ?
		 WHERE id = ?`,
		in.State, in.ReportedNano, nullString(in.CostSource), in.InputTokens, in.OutputTokens,
		nullString(in.ActualModel), nullString(in.Subprovider), nullString(in.ErrorCode),
		nullString(in.ErrorScope), boolToInt(in.Overrun), now, in.DurationMS, nullString(in.Response),
		in.AttemptPK); err != nil {
		return err
	}
	amount := bound
	switch in.State {
	case StateBooked:
		amount = *in.ReportedNano
	case StateReleased:
		amount = 0
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE reservations SET amount = ?, state = ?, updated_at = ? WHERE attempt_pk = ?`,
		amount, reservationState(in.State), now, in.AttemptPK); err != nil {
		return err
	}
	status := RequestFailed
	switch in.State {
	case StateBooked:
		status = RequestCompleted
	case StateHeld:
		status = RequestUnresolved
	}
	if _, err := tx.ExecContext(ctx, `UPDATE requests SET status = ?, updated_at = ? WHERE id = ?`,
		status, now, requestPK); err != nil {
		return err
	}
	return tx.Commit()
}

func reservationState(attemptState string) string {
	switch attemptState {
	case StateBooked:
		return "booked"
	case StateHeld:
		return "held"
	default:
		return "released"
	}
}

// RecoveryReport counts what startup recovery changed.
type RecoveryReport struct {
	Released int
	Held     int
}

// Recover closes attempts that were interrupted by an unexpected process end.
// Only provably unsent attempts are released; sent attempts stay bound.
func (l *Ledger) Recover(ctx context.Context, now time.Time) (RecoveryReport, error) {
	var report RecoveryReport
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return report, err
	}
	defer tx.Rollback()
	stamp := now.UTC().Format(time.RFC3339Nano)

	rows, err := tx.QueryContext(ctx, `SELECT id, request_pk FROM attempts WHERE state = ?`, StateReserved)
	if err != nil {
		return report, err
	}
	type pair struct{ attempt, request int64 }
	var unsent []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.attempt, &p.request); err != nil {
			rows.Close()
			return report, err
		}
		unsent = append(unsent, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return report, err
	}
	for _, p := range unsent {
		if _, err := tx.ExecContext(ctx,
			`UPDATE attempts SET state = ?, error_code = 'RECOVERED_UNSENT', finished_at = ? WHERE id = ?`,
			StateReleased, stamp, p.attempt); err != nil {
			return report, err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE reservations SET state = 'released', updated_at = ? WHERE attempt_pk = ?`,
			stamp, p.attempt); err != nil {
			return report, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE requests SET status = ?, updated_at = ? WHERE id = ?`,
			RequestFailed, stamp, p.request); err != nil {
			return report, err
		}
	}

	rows, err = tx.QueryContext(ctx, `SELECT id, request_pk FROM attempts WHERE state = ?`, StateSent)
	if err != nil {
		return report, err
	}
	var sent []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.attempt, &p.request); err != nil {
			rows.Close()
			return report, err
		}
		sent = append(sent, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return report, err
	}
	for _, p := range sent {
		if _, err := tx.ExecContext(ctx,
			`UPDATE attempts SET state = ?, error_code = 'RECOVERED_UNRESOLVED', finished_at = ? WHERE id = ?`,
			StateHeld, stamp, p.attempt); err != nil {
			return report, err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE reservations SET state = 'held', updated_at = ? WHERE attempt_pk = ?`,
			stamp, p.attempt); err != nil {
			return report, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE requests SET status = ?, updated_at = ? WHERE id = ?`,
			RequestUnresolved, stamp, p.request); err != nil {
			return report, err
		}
	}

	if err := tx.Commit(); err != nil {
		return report, err
	}
	report.Released = len(unsent)
	report.Held = len(sent)
	return report, nil
}

// MonthBooked returns the amount bound or booked in a window.
func (l *Ledger) MonthBooked(ctx context.Context, window string) (int64, error) {
	var sum int64
	err := l.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(amount), 0) FROM reservations
		 WHERE window = ? AND unit = ? AND state IN ('open', 'booked', 'held')`,
		window, unitNanoUSD).Scan(&sum)
	return sum, err
}

// Block closes a provider and model combination until an operator clears it.
func (l *Ledger) Block(ctx context.Context, provider, model, reason string, now time.Time) error {
	_, err := l.db.ExecContext(ctx,
		`INSERT INTO route_blocks(provider, model, reason, active, created_at) VALUES (?, ?, ?, 1, ?)`,
		provider, model, reason, now.UTC().Format(time.RFC3339Nano))
	return err
}

// ClearBlocks deactivates all blocks for a provider and model combination.
func (l *Ledger) ClearBlocks(ctx context.Context, provider, model string) error {
	_, err := l.db.ExecContext(ctx,
		`UPDATE route_blocks SET active = 0 WHERE provider = ? AND model = ?`, provider, model)
	return err
}

// AttemptState reads the current state of an attempt.
func (l *Ledger) AttemptState(ctx context.Context, attemptPK int64) (string, error) {
	var state string
	err := l.db.QueryRowContext(ctx, `SELECT state FROM attempts WHERE id = ?`, attemptPK).Scan(&state)
	return state, err
}

// CountRequests returns the number of stored orders.
func (l *Ledger) CountRequests(ctx context.Context) (int, error) {
	var n int
	err := l.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM requests`).Scan(&n)
	return n, err
}

func nowUTC() time.Time { return time.Now().UTC() }

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullString(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

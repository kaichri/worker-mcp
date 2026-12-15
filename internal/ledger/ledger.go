// Package ledger persists orders, attempts and cost reservations in SQLite.
package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// SchemaVersion is the current schema revision.
const SchemaVersion = 3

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

const (
	unitNanoUSD    = "nano_usd"
	unitNanoCredit = "nano_credit"
)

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
	db, err := sql.Open("sqlite", dsn(path))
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

func dsn(path string) string {
	return "file:" + filepath.ToSlash(path) + "?" + url.Values{
		"_pragma": []string{
			"journal_mode(WAL)",
			"synchronous(FULL)",
			"busy_timeout(5000)",
			"foreign_keys(1)",
		},
		"_txlock": []string{"immediate"},
	}.Encode()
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
	// Every step is applied once, in order, inside one transaction. An
	// interrupted upgrade therefore leaves the previous version intact and the
	// next start repeats the missing steps.
	for _, step := range []struct {
		version int
		stmt    string
	}{{1, schemaV1}, {2, schemaV2}} {
		if current >= step.version {
			continue
		}
		if _, err := tx.ExecContext(ctx, step.stmt); err != nil {
			return fmt.Errorf("ledger: apply schema %d: %w", step.version, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_version(version, applied_at) VALUES (?, ?)`,
			step.version, nowUTC().Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}
	if current < 3 {
		if err := applyV3(ctx, tx); err != nil {
			return fmt.Errorf("ledger: apply schema 3: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_version(version, applied_at) VALUES (?, ?)`,
			3, nowUTC().Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// applyV3 is idempotent so that a ledger downgraded to schema 2 while keeping
// its v3 columns and events table can be upgraded again without data loss.
func applyV3(ctx context.Context, tx *sql.Tx) error {
	for _, column := range []struct{ name, kind string }{
		{"reasoning_tokens", "INTEGER"},
		{"finish_reason", "TEXT"},
	} {
		exists, err := hasColumn(ctx, tx, "attempts", column.name)
		if err != nil {
			return err
		}
		if !exists {
			if _, err := tx.ExecContext(ctx, `ALTER TABLE attempts ADD COLUMN `+column.name+` `+column.kind); err != nil {
				return err
			}
		}
	}
	_, err := tx.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS events (
	id INTEGER PRIMARY KEY,
	kind TEXT NOT NULL,
	client TEXT NOT NULL,
	action TEXT NOT NULL,
	target TEXT NOT NULL,
	detail TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS events_kind_created ON events(kind, created_at);
CREATE INDEX IF NOT EXISTS events_created ON events(created_at);
`)
	return err
}

func hasColumn(ctx context.Context, tx *sql.Tx, table, column string) (bool, error) {
	rows, err := tx.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

// DowngradeReport describes one schema 3 to schema 2 rollback preparation.
type DowngradeReport struct {
	SchemaVersion int
	Changed       bool
	Backup        string
	Requests      int64
	Attempts      int64
	Reservations  int64
	Blocks        int64
	Events        int64
}

// Downgrade makes a schema 3 ledger readable by the schema 2 binary (v0.0.5).
// It refuses while attempts or requests are unfinished or billing is held,
// writes and verifies a consistent backup first, and keeps every v2 table row
// plus the additive v3 columns and events intact. Re-upgrading to schema 3 is
// idempotent and therefore loses no audit record.
func Downgrade(ctx context.Context, path, backup string) (DowngradeReport, error) {
	var report DowngradeReport
	if path == "" {
		return report, errors.New("ledger: empty path")
	}
	if _, err := os.Stat(path); err != nil {
		return report, fmt.Errorf("ledger: open for downgrade: %w", err)
	}
	db, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return report, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	var current int
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_version`).Scan(&current); err != nil {
		return report, fmt.Errorf("ledger: read version: %w", err)
	}
	report.SchemaVersion = current
	if current <= 2 {
		if err := countRows(ctx, db, &report); err != nil {
			return report, err
		}
		return report, nil
	}
	if current > SchemaVersion {
		return report, fmt.Errorf("ledger: database schema %d is newer than supported %d", current, SchemaVersion)
	}
	var integrity string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&integrity); err != nil {
		return report, err
	}
	if integrity != "ok" {
		return report, fmt.Errorf("ledger: integrity check before downgrade reported %q", integrity)
	}
	var openAttempts, openRequests int64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM attempts WHERE state IN (?, ?, ?)`,
		StateReserved, StateSent, StateHeld).Scan(&openAttempts); err != nil {
		return report, err
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM requests WHERE status IN (?, ?)`,
		RequestInProgress, RequestUnresolved).Scan(&openRequests); err != nil {
		return report, err
	}
	if openAttempts > 0 || openRequests > 0 {
		return report, fmt.Errorf("ledger: %d open attempt(s) and %d open request(s) block the downgrade; reconcile billing first",
			openAttempts, openRequests)
	}
	if backup == "" {
		backup = fmt.Sprintf("%s.schema3-%d.backup", path, nowUTC().UnixNano())
	}
	if _, err := os.Stat(backup); err == nil {
		return report, fmt.Errorf("ledger: backup destination %s already exists", backup)
	}
	if _, err := db.ExecContext(ctx, `VACUUM INTO '`+strings.ReplaceAll(backup, "'", "''")+`'`); err != nil {
		return report, fmt.Errorf("ledger: backup before downgrade: %w", err)
	}
	if err := os.Chmod(backup, 0o600); err != nil {
		return report, fmt.Errorf("ledger: backup permissions: %w", err)
	}
	check, err := sql.Open("sqlite", "file:"+filepath.ToSlash(backup)+"?mode=ro")
	if err != nil {
		return report, err
	}
	var backupIntegrity string
	var backupVersion int
	err = check.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&backupIntegrity)
	if err == nil {
		err = check.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_version`).Scan(&backupVersion)
	}
	_ = check.Close()
	if err != nil || backupIntegrity != "ok" || backupVersion != 3 {
		return report, fmt.Errorf("ledger: downgrade backup verification failed")
	}
	report.Backup = backup
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return report, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM schema_version WHERE version > 2`); err != nil {
		return report, err
	}
	if err := tx.Commit(); err != nil {
		return report, err
	}
	report.SchemaVersion = 2
	report.Changed = true
	if err := countRows(ctx, db, &report); err != nil {
		return report, err
	}
	return report, nil
}

func countRows(ctx context.Context, db *sql.DB, report *DowngradeReport) error {
	for _, item := range []struct {
		table  string
		target *int64
	}{
		{"requests", &report.Requests},
		{"attempts", &report.Attempts},
		{"reservations", &report.Reservations},
		{"route_blocks", &report.Blocks},
		{"events", &report.Events},
	} {
		var count int64
		err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+item.table).Scan(&count)
		if err != nil {
			if item.table == "events" {
				count = 0
			} else {
				return fmt.Errorf("ledger: count %s: %w", item.table, err)
			}
		}
		*item.target = count
	}
	return nil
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

// schemaV2 adds the separate credit unit. Reservations are rebuilt because the
// uniqueness of one reservation per attempt and window must become one
// reservation per attempt, window and unit; existing rows are copied unchanged.
const schemaV2 = `
ALTER TABLE attempts ADD COLUMN bound_credits INTEGER NOT NULL DEFAULT 0;
ALTER TABLE attempts ADD COLUMN reported_credits INTEGER;
ALTER TABLE attempts ADD COLUMN credits_source TEXT;
CREATE TABLE reservations_v2 (
	id INTEGER PRIMARY KEY,
	attempt_pk INTEGER NOT NULL REFERENCES attempts(id),
	window TEXT NOT NULL,
	unit TEXT NOT NULL,
	amount INTEGER NOT NULL,
	state TEXT NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	UNIQUE(attempt_pk, window, unit)
);
INSERT INTO reservations_v2(id, attempt_pk, window, unit, amount, state, created_at, updated_at)
	SELECT id, attempt_pk, window, unit, amount, state, created_at, updated_at FROM reservations;
DROP TABLE reservations;
ALTER TABLE reservations_v2 RENAME TO reservations;
CREATE INDEX reservations_window_state ON reservations(window, state);
`

// schemaV3 adds the reasoning token count and the finish reason to every
// attempt, so that the usage statistics can report them without parsing
// stored results, and the event table for audits, rejections and duplicates.
// All changes are additive: existing rows keep their values, the new attempt
// columns stay NULL for them.
const schemaV3 = `
ALTER TABLE attempts ADD COLUMN reasoning_tokens INTEGER;
ALTER TABLE attempts ADD COLUMN finish_reason TEXT;
CREATE TABLE events (
	id INTEGER PRIMARY KEY,
	kind TEXT NOT NULL,
	client TEXT NOT NULL,
	action TEXT NOT NULL,
	target TEXT NOT NULL,
	detail TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE INDEX events_kind_created ON events(kind, created_at);
CREATE INDEX events_created ON events(created_at);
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

// ReserveInput describes one order that wants a payable attempt. The USD and the
// credit unit are limited independently and are never converted into each other.
type ReserveInput struct {
	Client                  string
	RequestID               string
	Fingerprint             string
	Profile                 string
	DataClass               string
	CloudAllowed            bool
	Provider                string
	RequestedModel          string
	BoundNano               int64
	RequestLimitNano        int64
	MonthWindow             string
	MonthLimitNano          int64
	BoundNanoCredits        int64
	RequestLimitNanoCredits int64
	MonthLimitNanoCredits   int64
	Now                     time.Time
}

// Stored is the outcome of an already known order.
type Stored struct {
	State    string
	Response string
}

// Outcome reports what Reserve decided.
type Outcome struct {
	RequestPK            int64
	AttemptPK            int64
	AttemptNo            int
	Duplicate            bool
	Mismatch             bool
	RequestLimit         bool
	MonthExceeded        bool
	RequestLimitCredits  bool
	MonthExceededCredits bool
	BlockedReason        string
	Stored               *Stored
}

// Reserve atomically checks limits and books the attempt, or reports why not.
// A released attempt was provably never transmitted, so the same request id may
// be retried and creates the next attempt; every other state is replayed.
func (l *Ledger) Reserve(ctx context.Context, in ReserveInput) (Outcome, error) {
	var out Outcome
	if in.BoundNano < 0 || in.RequestLimitNano < 0 || in.MonthLimitNano < 0 ||
		in.BoundNanoCredits < 0 || in.RequestLimitNanoCredits < 0 || in.MonthLimitNanoCredits < 0 {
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
		if err == nil && state != StateReleased {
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

	// The units are limited independently. A unit that this order does not bind
	// is never limited by the consumption of other orders in that unit.
	if in.BoundNano > 0 {
		if in.BoundNano > in.RequestLimitNano {
			out.RequestLimit = true
			return out, nil
		}
		booked, err := l.windowSum(ctx, tx, in.MonthWindow, unitNanoUSD)
		if err != nil {
			return out, err
		}
		if booked+in.BoundNano > in.MonthLimitNano {
			out.MonthExceeded = true
			return out, nil
		}
	}
	if in.BoundNanoCredits > 0 {
		if in.BoundNanoCredits > in.RequestLimitNanoCredits {
			out.RequestLimitCredits = true
			return out, nil
		}
		bookedCredits, err := l.windowSum(ctx, tx, in.MonthWindow, unitNanoCredit)
		if err != nil {
			return out, err
		}
		if bookedCredits+in.BoundNanoCredits > in.MonthLimitNanoCredits {
			out.MonthExceededCredits = true
			return out, nil
		}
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
		`INSERT INTO attempts(request_pk, attempt_no, provider, requested_model, state, bound_nano, bound_credits)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		requestPK, out.AttemptNo, in.Provider, in.RequestedModel, StateReserved, in.BoundNano,
		in.BoundNanoCredits)
	if err != nil {
		return out, err
	}
	attemptPK, err := res.LastInsertId()
	if err != nil {
		return out, err
	}
	for _, window := range []string{in.MonthWindow, "request"} {
		for _, unit := range []struct {
			name   string
			amount int64
		}{{unitNanoUSD, in.BoundNano}, {unitNanoCredit, in.BoundNanoCredits}} {
			if unit.amount == 0 {
				continue
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO reservations(attempt_pk, window, unit, amount, state, created_at, updated_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?)`,
				attemptPK, window, unit.name, unit.amount, "open", now, now); err != nil {
				return out, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return out, err
	}
	out.RequestPK = requestPK
	out.AttemptPK = attemptPK
	return out, nil
}

func (l *Ledger) windowSum(ctx context.Context, tx *sql.Tx, window, unit string) (int64, error) {
	var sum int64
	err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(amount), 0) FROM reservations
		 WHERE window = ? AND unit = ? AND state IN ('open', 'booked', 'held')`,
		window, unit).Scan(&sum)
	return sum, err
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

// SettleInput closes an attempt with its final accounting state. Reported
// amounts are per unit; a unit that was bound needs a reported amount before
// the attempt may be booked. RequestStatus overrides the status that the state
// would imply, so that a failed order with reported consumption stays failed.
type SettleInput struct {
	AttemptPK           int64
	State               string
	ReportedNano        *int64
	CostSource          string
	ReportedNanoCredits *int64
	CreditsSource       string
	InputTokens         *int64
	OutputTokens        *int64
	// ReasoningTokens is the reasoning share of the output, when the route
	// reported a reliable breakdown. Nil means unknown.
	ReasoningTokens *int64
	// FinishReason is the raw finish reason the route reported, stored for
	// the usage statistics. Empty means unknown.
	FinishReason  string
	ActualModel   string
	Subprovider   string
	ErrorCode     string
	ErrorScope    string
	DurationMS    int64
	Overrun       bool
	Response      string
	RequestStatus string
	Now           time.Time
}

// Settle books the attempt exactly once and updates its reservations.
func (l *Ledger) Settle(ctx context.Context, in SettleInput) error {
	switch in.State {
	case StateBooked, StateReleased, StateHeld:
	default:
		return fmt.Errorf("ledger: invalid settle state %q", in.State)
	}
	switch in.RequestStatus {
	case "", RequestCompleted, RequestFailed, RequestUnresolved:
	default:
		return fmt.Errorf("ledger: invalid request status %q", in.RequestStatus)
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var requestPK int64
	var current string
	var bound, boundCredits int64
	if err := tx.QueryRowContext(ctx,
		`SELECT request_pk, state, bound_nano, bound_credits FROM attempts WHERE id = ?`,
		in.AttemptPK).Scan(&requestPK, &current, &bound, &boundCredits); err != nil {
		return err
	}
	if current != StateReserved && current != StateSent {
		return fmt.Errorf("ledger: attempt %d already settled (%s)", in.AttemptPK, current)
	}
	if in.State == StateBooked {
		if in.ReportedNano == nil && in.ReportedNanoCredits == nil {
			return errors.New("ledger: booked attempt needs a reported amount")
		}
		if bound > 0 && in.ReportedNano == nil {
			return errors.New("ledger: booked attempt with a USD bound needs a reported USD amount")
		}
		if boundCredits > 0 && in.ReportedNanoCredits == nil {
			return errors.New("ledger: booked attempt with a credit bound needs a reported credit amount")
		}
	}
	now := in.Now.UTC().Format(time.RFC3339Nano)
	if _, err := tx.ExecContext(ctx,
		`UPDATE attempts SET state = ?, reported_nano = ?, cost_source = ?, reported_credits = ?,
		 credits_source = ?, input_tokens = ?, output_tokens = ?, reasoning_tokens = ?, finish_reason = ?,
		 actual_model = ?, subprovider = ?,
		 error_code = ?, error_scope = ?, overrun = ?, finished_at = ?, duration_ms = ?, result_json = ?
		 WHERE id = ?`,
		in.State, in.ReportedNano, nullString(in.CostSource), in.ReportedNanoCredits,
		nullString(in.CreditsSource), in.InputTokens, in.OutputTokens, in.ReasoningTokens,
		nullString(in.FinishReason),
		nullString(in.ActualModel), nullString(in.Subprovider), nullString(in.ErrorCode),
		nullString(in.ErrorScope), boolToInt(in.Overrun), now, in.DurationMS, nullString(in.Response),
		in.AttemptPK); err != nil {
		return err
	}
	for _, unit := range []struct {
		name     string
		bound    int64
		reported *int64
	}{{unitNanoUSD, bound, in.ReportedNano}, {unitNanoCredit, boundCredits, in.ReportedNanoCredits}} {
		amount := unit.bound
		switch in.State {
		case StateBooked:
			if unit.reported != nil {
				amount = *unit.reported
			}
		case StateReleased:
			amount = 0
		case StateHeld:
			// The reservation stays bound. A reported amount above the bound is
			// consumption that must not disappear from the window.
			if unit.reported != nil && *unit.reported > amount {
				amount = *unit.reported
			}
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE reservations SET amount = ?, state = ?, updated_at = ?
			 WHERE attempt_pk = ? AND unit = ?`,
			amount, reservationState(in.State), now, in.AttemptPK, unit.name)
		if err != nil {
			return err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if affected > 0 || amount == 0 {
			continue
		}
		// A unit without a reservation row was never bound. Its reported
		// consumption still belongs to the windows of this order, so the rows
		// are created here instead of being lost for the month limit.
		windows, err := attemptWindows(ctx, tx, in.AttemptPK, requestPK, in.Now)
		if err != nil {
			return err
		}
		for _, window := range windows {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO reservations(attempt_pk, window, unit, amount, state, created_at, updated_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?)`,
				in.AttemptPK, window, unit.name, amount, reservationState(in.State), now, now); err != nil {
				return err
			}
		}
	}
	status := RequestFailed
	switch in.State {
	case StateBooked:
		status = RequestCompleted
	case StateHeld:
		status = RequestUnresolved
	}
	if in.RequestStatus != "" {
		status = in.RequestStatus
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

// attemptWindows returns the windows in which an attempt is accounted. An
// attempt without any reservation row was never bound; its windows are the
// month of the order and the request window, the same windows Reserve uses.
func attemptWindows(ctx context.Context, tx *sql.Tx, attemptPK, requestPK int64, now time.Time) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT window FROM reservations WHERE attempt_pk = ?`, attemptPK)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var windows []string
	for rows.Next() {
		var window string
		if err := rows.Scan(&window); err != nil {
			return nil, err
		}
		windows = append(windows, window)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(windows) > 0 {
		return windows, nil
	}
	var created string
	if err := tx.QueryRowContext(ctx, `SELECT created_at FROM requests WHERE id = ?`, requestPK).
		Scan(&created); err != nil {
		return nil, err
	}
	month := now.UTC().Format("2006-01")
	if stamp, err := time.Parse(time.RFC3339Nano, created); err == nil {
		month = stamp.UTC().Format("2006-01")
	}
	return []string{month, "request"}, nil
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
	return l.monthBookedUnit(ctx, window, unitNanoUSD)
}

// MonthBookedCredits returns the credit amount bound or booked in a window.
func (l *Ledger) MonthBookedCredits(ctx context.Context, window string) (int64, error) {
	return l.monthBookedUnit(ctx, window, unitNanoCredit)
}

func (l *Ledger) monthBookedUnit(ctx context.Context, window, unit string) (int64, error) {
	var sum int64
	err := l.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(amount), 0) FROM reservations
		 WHERE window = ? AND unit = ? AND state IN ('open', 'booked', 'held')`,
		window, unit).Scan(&sum)
	return sum, err
}

// Block closes a provider and model combination until an operator clears it.
func (l *Ledger) Block(ctx context.Context, provider, model, reason string, now time.Time) error {
	_, err := l.db.ExecContext(ctx,
		`INSERT INTO route_blocks(provider, model, reason, active, created_at) VALUES (?, ?, ?, 1, ?)`,
		provider, model, reason, now.UTC().Format(time.RFC3339Nano))
	return err
}

// RouteBlock is one active block of a provider and model combination.
type RouteBlock struct {
	Provider  string
	Model     string
	Reason    string
	CreatedAt string
}

// ActiveBlocks lists the routes that are currently closed.
func (l *Ledger) ActiveBlocks(ctx context.Context) ([]RouteBlock, error) {
	rows, err := l.db.QueryContext(ctx,
		`SELECT provider, model, reason, created_at FROM route_blocks WHERE active = 1 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var blocks []RouteBlock
	for rows.Next() {
		var b RouteBlock
		if err := rows.Scan(&b.Provider, &b.Model, &b.Reason, &b.CreatedAt); err != nil {
			return nil, err
		}
		blocks = append(blocks, b)
	}
	return blocks, rows.Err()
}

// UnresolvedCount counts attempts of one route whose billing is still open.
func (l *Ledger) UnresolvedCount(ctx context.Context, provider, model string) (int, error) {
	var n int
	err := l.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM attempts WHERE provider = ? AND requested_model = ? AND state = ?`,
		provider, model, StateHeld).Scan(&n)
	return n, err
}

// Unblock reopens one route and records the operator reason. Attempts and
// reservations are never touched, so unresolved billing stays unresolved.
func (l *Ledger) Unblock(ctx context.Context, provider, model, reason string, now time.Time) (int, error) {
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE route_blocks SET active = 0 WHERE provider = ? AND model = ? AND active = 1`, provider, model)
	if err != nil {
		return 0, err
	}
	cleared, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	stamp := now.UTC().Format(time.RFC3339Nano)
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO route_blocks(provider, model, reason, active, created_at) VALUES (?, ?, ?, 0, ?)`,
		provider, model, "unblocked: "+reason, stamp); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return int(cleared), nil
}

// Summary is the operational view used before and after a restore.
type Summary struct {
	SchemaVersion        int
	JournalMode          string
	Integrity            string
	Requests             int
	Attempts             map[string]int
	Reservations         map[string]int
	BoundByWindow        map[string]int64
	BoundCreditsByWindow map[string]int64
	ActiveBlocks         []RouteBlock
}

// Summary collects integrity, counts and bound amounts in one read pass.
func (l *Ledger) Summary(ctx context.Context) (Summary, error) {
	var s Summary
	var err error
	if s.SchemaVersion, err = l.SchemaVersion(ctx); err != nil {
		return s, err
	}
	if s.JournalMode, err = l.JournalMode(ctx); err != nil {
		return s, err
	}
	if s.Integrity, err = l.IntegrityCheck(ctx); err != nil {
		return s, err
	}
	if s.Requests, err = l.CountRequests(ctx); err != nil {
		return s, err
	}
	if s.Attempts, err = l.countByState(ctx, `SELECT state, COUNT(*) FROM attempts GROUP BY state`); err != nil {
		return s, err
	}
	if s.Reservations, err = l.countByState(ctx, `SELECT state, COUNT(*) FROM reservations GROUP BY state`); err != nil {
		return s, err
	}
	if s.BoundByWindow, err = l.boundByWindow(ctx, unitNanoUSD); err != nil {
		return s, err
	}
	if s.BoundCreditsByWindow, err = l.boundByWindow(ctx, unitNanoCredit); err != nil {
		return s, err
	}
	if s.ActiveBlocks, err = l.ActiveBlocks(ctx); err != nil {
		return s, err
	}
	return s, nil
}

func (l *Ledger) boundByWindow(ctx context.Context, unit string) (map[string]int64, error) {
	rows, err := l.db.QueryContext(ctx,
		`SELECT window, COALESCE(SUM(amount), 0) FROM reservations
		 WHERE unit = ? AND state IN ('open', 'booked', 'held') GROUP BY window ORDER BY window`, unit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	bounds := map[string]int64{}
	for rows.Next() {
		var window string
		var amount int64
		if err := rows.Scan(&window, &amount); err != nil {
			return nil, err
		}
		bounds[window] = amount
	}
	return bounds, rows.Err()
}

func (l *Ledger) countByState(ctx context.Context, query string) (map[string]int, error) {
	rows, err := l.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var state string
		var n int
		if err := rows.Scan(&state, &n); err != nil {
			return nil, err
		}
		counts[state] = n
	}
	return counts, rows.Err()
}

// Backup writes a consistent copy of the database, including everything that
// is still in the write-ahead log, to a new file. The destination must not exist.
func (l *Ledger) Backup(ctx context.Context, dest string) error {
	if strings.TrimSpace(dest) == "" {
		return errors.New("ledger: empty backup destination")
	}
	if _, err := l.db.ExecContext(ctx, `VACUUM INTO ?`, dest); err != nil {
		return fmt.Errorf("ledger: backup: %w", err)
	}
	return nil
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

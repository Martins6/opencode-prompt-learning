// Package store persists prompt learning proposals in a single SQLite database.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// ErrNotFound is returned when a proposal id does not exist.
var ErrNotFound = errors.New("proposal not found")

// Proposal lifecycle statuses.
const (
	StatusPending  = "pending"
	StatusApproved = "approved"
	StatusApplied  = "applied"
	StatusRejected = "rejected"
)

// Proposal kinds.
const (
	KindAgentsMD = "agents-md"
	KindSkill    = "skill"
)

// Proposal actions.
const (
	ActionCreate = "create"
	ActionModify = "modify"
)

// Proposal is one reviewable change to an AGENTS.md file or a skill file.
type Proposal struct {
	ID           int64      `json:"id"`
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
	Status       string     `json:"status"`
	Kind         string     `json:"kind"`
	Action       string     `json:"action"`
	Title        string     `json:"title"`
	Rationale    string     `json:"rationale"`
	Location     string     `json:"location,omitempty"`
	Target       string     `json:"target"`
	Diff         string     `json:"diff"`
	BaseSHA256   string     `json:"baseSha256"`
	ApprovedAt   *time.Time `json:"approvedAt,omitempty"`
	AppliedAt    *time.Time `json:"appliedAt,omitempty"`
	RejectedAt   *time.Time `json:"rejectedAt,omitempty"`
	RejectReason string     `json:"rejectReason,omitempty"`
	Source       string     `json:"source,omitempty"`
}

// Event is one audit entry for a proposal.
type Event struct {
	ID         int64     `json:"id"`
	ProposalID int64     `json:"proposalId"`
	At         time.Time `json:"at"`
	Kind       string    `json:"kind"`
	Detail     string    `json:"detail,omitempty"`
}

// Counts are proposal totals by status.
type Counts struct {
	Pending  int `json:"pending"`
	Approved int `json:"approved"`
	Applied  int `json:"applied"`
	Rejected int `json:"rejected"`
}

// ListFilter narrows List. Empty fields and "all" mean no filter.
type ListFilter struct {
	Status   string
	Kind     string
	Location string
}

// Store is the SQLite-backed proposal database.
type Store struct {
	db   *sql.DB
	path string
}

// DefaultPath resolves the database path: PROMPT_LEARNING_DB wins, then
// $XDG_CONFIG_HOME (or ~/.config) /opencode-prompt-learning/learning.db.
func DefaultPath() (string, error) {
	if value := strings.TrimSpace(os.Getenv("PROMPT_LEARNING_DB")); value != "" {
		return expandHome(value)
	}
	dir := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "opencode-prompt-learning", "learning.db"), nil
}

func expandHome(value string) (string, error) {
	if value == "~" || strings.HasPrefix(value, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if value == "~" {
			return home, nil
		}
		return filepath.Join(home, value[2:]), nil
	}
	return value, nil
}

const schema = `
CREATE TABLE IF NOT EXISTS proposals (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	created_at    TEXT NOT NULL,
	updated_at    TEXT NOT NULL,
	status        TEXT NOT NULL DEFAULT 'pending',
	kind          TEXT NOT NULL,
	action        TEXT NOT NULL,
	title         TEXT NOT NULL,
	rationale     TEXT NOT NULL DEFAULT '',
	location      TEXT NOT NULL DEFAULT '',
	target        TEXT NOT NULL,
	diff          TEXT NOT NULL,
	base_sha256   TEXT NOT NULL DEFAULT '',
	approved_at   TEXT,
	applied_at    TEXT,
	rejected_at   TEXT,
	reject_reason TEXT NOT NULL DEFAULT '',
	source        TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS proposals_status ON proposals(status);
CREATE TABLE IF NOT EXISTS events (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	proposal_id INTEGER NOT NULL REFERENCES proposals(id) ON DELETE CASCADE,
	at          TEXT NOT NULL,
	kind        TEXT NOT NULL,
	detail      TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS events_proposal ON events(proposal_id);
`

// Open opens (and initializes) the database at path. An empty path uses
// DefaultPath.
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		resolved, err := DefaultPath()
		if err != nil {
			return nil, err
		}
		path = resolved
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	store := &Store{db: db, path: path}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureApprovedAtColumn(db); err != nil {
		db.Close()
		return nil, err
	}
	_ = os.Chmod(path, 0o600)
	return store, nil
}

// ensureApprovedAtColumn adds approved_at to databases created before the
// approved status existed. CREATE TABLE IF NOT EXISTS leaves old tables alone.
func ensureApprovedAtColumn(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(proposals)`)
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		if name == "approved_at" {
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if found {
		return nil
	}
	_, err = db.Exec(`ALTER TABLE proposals ADD COLUMN approved_at TEXT`)
	return err
}

// Path returns the database file path.
func (s *Store) Path() string { return s.path }

// Close releases the database handle.
func (s *Store) Close() error { return s.db.Close() }

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTime(value string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}
	}
	return t
}

func parseOptionalTime(value sql.NullString) *time.Time {
	if !value.Valid || value.String == "" {
		return nil
	}
	t := parseTime(value.String)
	if t.IsZero() {
		return nil
	}
	return &t
}

// Create inserts a new pending proposal and records a "created" event.
func (s *Store) Create(p *Proposal) error {
	now := time.Now().UTC()
	if p.CreatedAt.IsZero() {
		p.CreatedAt = now
	}
	p.UpdatedAt = now
	if p.Status == "" {
		p.Status = StatusPending
	}
	result, err := s.db.Exec(
		`INSERT INTO proposals (created_at, updated_at, status, kind, action, title, rationale, location, target, diff, base_sha256, source)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		formatTime(p.CreatedAt), formatTime(p.UpdatedAt), p.Status, p.Kind, p.Action, p.Title, p.Rationale,
		p.Location, p.Target, p.Diff, p.BaseSHA256, p.Source,
	)
	if err != nil {
		return err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	p.ID = id
	return s.addEvent(p.ID, now, "created", "")
}

func (s *Store) addEvent(proposalID int64, at time.Time, kind, detail string) error {
	_, err := s.db.Exec(`INSERT INTO events (proposal_id, at, kind, detail) VALUES (?, ?, ?, ?)`,
		proposalID, formatTime(at), kind, detail)
	return err
}

const selectColumns = `id, created_at, updated_at, status, kind, action, title, rationale, location, target, diff, base_sha256, approved_at, applied_at, rejected_at, reject_reason, source`

type scanner interface {
	Scan(dest ...any) error
}

func scanProposal(row scanner) (*Proposal, error) {
	var p Proposal
	var createdAt, updatedAt string
	var approvedAt, appliedAt, rejectedAt sql.NullString
	err := row.Scan(
		&p.ID, &createdAt, &updatedAt, &p.Status, &p.Kind, &p.Action, &p.Title, &p.Rationale,
		&p.Location, &p.Target, &p.Diff, &p.BaseSHA256, &approvedAt, &appliedAt, &rejectedAt, &p.RejectReason, &p.Source,
	)
	if err != nil {
		return nil, err
	}
	p.CreatedAt = parseTime(createdAt)
	p.UpdatedAt = parseTime(updatedAt)
	p.ApprovedAt = parseOptionalTime(approvedAt)
	p.AppliedAt = parseOptionalTime(appliedAt)
	p.RejectedAt = parseOptionalTime(rejectedAt)
	return &p, nil
}

// Get returns one proposal by id.
func (s *Store) Get(id int64) (*Proposal, error) {
	row := s.db.QueryRow(`SELECT `+selectColumns+` FROM proposals WHERE id = ?`, id)
	p, err := scanProposal(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: #%d", ErrNotFound, id)
	}
	return p, err
}

// List returns proposals matching filter, oldest first.
func (s *Store) List(filter ListFilter) ([]*Proposal, error) {
	query := `SELECT ` + selectColumns + ` FROM proposals`
	var conditions []string
	var args []any
	if filter.Status != "" && filter.Status != "all" {
		conditions = append(conditions, "status = ?")
		args = append(args, filter.Status)
	}
	if filter.Kind != "" {
		conditions = append(conditions, "kind = ?")
		args = append(args, filter.Kind)
	}
	if filter.Location != "" {
		conditions = append(conditions, "location = ?")
		args = append(args, filter.Location)
	}
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += " ORDER BY id ASC"
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Proposal{}
	for rows.Next() {
		p, err := scanProposal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// TransitionError reports an invalid status transition.
type TransitionError struct {
	ID   int64
	From string
	To   string
}

func (e *TransitionError) Error() string {
	return fmt.Sprintf("proposal #%d is %s; cannot mark it %s", e.ID, e.From, e.To)
}

// MarkApproved marks a pending proposal as approved without applying it.
// The target file is left untouched: the human accepted the change, for
// example to implement it in a session instead of with git apply.
func (s *Store) MarkApproved(id int64, detail string) (*Proposal, error) {
	return s.transition(id, []string{StatusPending}, StatusApproved, "approved", detail, func(now time.Time) (string, []any) {
		return `status = ?, updated_at = ?, approved_at = ?`, []any{StatusApproved, formatTime(now), formatTime(now)}
	})
}

// MarkApplied marks a pending or approved proposal as applied.
func (s *Store) MarkApplied(id int64, detail string) (*Proposal, error) {
	return s.transition(id, []string{StatusPending, StatusApproved}, StatusApplied, "applied", detail, func(now time.Time) (string, []any) {
		return `status = ?, updated_at = ?, applied_at = ?`, []any{StatusApplied, formatTime(now), formatTime(now)}
	})
}

// MarkRejected marks a pending or approved proposal as rejected.
func (s *Store) MarkRejected(id int64, reason string) (*Proposal, error) {
	return s.transition(id, []string{StatusPending, StatusApproved}, StatusRejected, "rejected", reason, func(now time.Time) (string, []any) {
		return `status = ?, updated_at = ?, rejected_at = ?, reject_reason = ?`,
			[]any{StatusRejected, formatTime(now), formatTime(now), reason}
	})
}

// Reopen moves a rejected or approved proposal back to pending.
func (s *Store) Reopen(id int64) (*Proposal, error) {
	return s.transition(id, []string{StatusRejected, StatusApproved}, StatusPending, "reopened", "", func(now time.Time) (string, []any) {
		return `status = ?, updated_at = ?, rejected_at = NULL, reject_reason = '', approved_at = NULL`,
			[]any{StatusPending, formatTime(now)}
	})
}

func (s *Store) transition(id int64, from []string, to, eventKind, eventDetail string, update func(time.Time) (string, []any)) (*Proposal, error) {
	current, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	allowed := false
	for _, status := range from {
		if current.Status == status {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, &TransitionError{ID: id, From: current.Status, To: to}
	}
	now := time.Now().UTC()
	setClause, args := update(now)
	args = append(args, id)
	if _, err := s.db.Exec(`UPDATE proposals SET `+setClause+` WHERE id = ?`, args...); err != nil {
		return nil, err
	}
	if err := s.addEvent(id, now, eventKind, eventDetail); err != nil {
		return nil, err
	}
	return s.Get(id)
}

// Counts returns proposal totals by status.
func (s *Store) Counts() (Counts, error) {
	rows, err := s.db.Query(`SELECT status, COUNT(*) FROM proposals GROUP BY status`)
	if err != nil {
		return Counts{}, err
	}
	defer rows.Close()
	var counts Counts
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return Counts{}, err
		}
		switch status {
		case StatusPending:
			counts.Pending = n
		case StatusApproved:
			counts.Approved = n
		case StatusApplied:
			counts.Applied = n
		case StatusRejected:
			counts.Rejected = n
		}
	}
	return counts, rows.Err()
}

// Events returns a proposal's audit trail, oldest first.
func (s *Store) Events(proposalID int64) ([]Event, error) {
	rows, err := s.db.Query(`SELECT id, proposal_id, at, kind, detail FROM events WHERE proposal_id = ? ORDER BY id ASC`, proposalID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var e Event
		var at string
		if err := rows.Scan(&e.ID, &e.ProposalID, &at, &e.Kind, &e.Detail); err != nil {
			return nil, err
		}
		e.At = parseTime(at)
		out = append(out, e)
	}
	return out, rows.Err()
}

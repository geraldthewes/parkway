// Package index is the rebuildable SQLite cache of the op log.
package index

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/geraldthewes/parkway/internal/pkerr"
	"github.com/geraldthewes/parkway/internal/ticket"

	_ "modernc.org/sqlite"
)

// schema matches the spec tickets table, column for column.
const schema = `CREATE TABLE IF NOT EXISTS tickets (
  id TEXT PRIMARY KEY,
  repo TEXT NOT NULL,
  title TEXT NOT NULL,
  status TEXT NOT NULL,
  priority TEXT,
  type TEXT,
  tags TEXT NOT NULL,
  branch TEXT,
  external_id TEXT,
  external_url TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  body TEXT NOT NULL,
  file_mtime_nsec INTEGER NOT NULL,
  file_size INTEGER NOT NULL
)`

const logStateSchema = `CREATE TABLE IF NOT EXISTS log_state (
  size INTEGER NOT NULL,
  mtime_nsec INTEGER NOT NULL
)`

const repoTagsSchema = `CREATE TABLE IF NOT EXISTS repo_tags (
  repo TEXT NOT NULL,
  tag TEXT NOT NULL,
  PRIMARY KEY (repo, tag)
)`

const upsertSQL = `INSERT INTO tickets (
  id, repo, title, status, priority, type, tags, branch, external_id, external_url,
  created_at, updated_at, body, file_mtime_nsec, file_size
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  repo = excluded.repo,
  title = excluded.title,
  status = excluded.status,
  priority = excluded.priority,
  type = excluded.type,
  tags = excluded.tags,
  branch = excluded.branch,
  external_id = excluded.external_id,
  external_url = excluded.external_url,
  created_at = excluded.created_at,
  updated_at = excluded.updated_at,
  body = excluded.body,
  file_mtime_nsec = excluded.file_mtime_nsec,
  file_size = excluded.file_size`

// Store is the index.sqlite cache for one PARKWAY_HOME.
type Store struct {
	db *sql.DB
}

// Open opens or creates $PARKWAY_HOME/index.sqlite.
func Open(home string) (*Store, error) {
	dbPath := filepath.Join(home, "index.sqlite")
	db, err := sql.Open("sqlite", sqliteDSN(dbPath))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		return nil, closeDB(db, err)
	}
	if err := ensureTypeColumn(db); err != nil {
		return nil, closeDB(db, err)
	}
	if _, err := db.Exec(logStateSchema); err != nil {
		return nil, closeDB(db, err)
	}
	if _, err := db.Exec(repoTagsSchema); err != nil {
		return nil, closeDB(db, err)
	}
	if err := os.Chmod(dbPath, 0o600); err != nil {
		return nil, closeDB(db, err)
	}
	return &Store{db: db}, nil
}

// sqliteDSN is the modernc.org/sqlite v1.64.0 name for dbPath.
// A plain filename is split at the first '?', so a path containing '?'
// must be a file URI with that byte escaped. The busy timeout is how a
// second pk process waits on the file lock instead of failing at once.
func sqliteDSN(dbPath string) string {
	const query = "_busy_timeout=5000"
	slash := filepath.ToSlash(dbPath)
	if filepath.IsAbs(dbPath) && !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	if strings.HasPrefix(slash, "/") {
		return (&url.URL{Scheme: "file", Path: slash, RawQuery: query}).String()
	}
	parts := strings.Split(slash, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return "file:" + strings.Join(parts, "/") + "?" + query
}

// ensureTypeColumn adds type to an index created before that column existed.
// CREATE TABLE IF NOT EXISTS leaves an older table unchanged. New tables
// already have the column, and ALTER would fail on them.
func ensureTypeColumn(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(tickets)`)
	if err != nil {
		return err
	}
	has := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, colType string
		var dflt sql.NullString
		if err = rows.Scan(&cid, &name, &colType, &notnull, &dflt, &pk); err != nil {
			break
		}
		if name == "type" {
			has = true
		}
	}
	if err == nil {
		err = rows.Err()
	}
	if err = closeRows(rows, err); err != nil {
		return err
	}
	if has {
		return nil
	}
	_, err = db.Exec(`ALTER TABLE tickets ADD COLUMN type TEXT`)
	return err
}

// Close releases the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// SyncRepo rebuilds the cache from ops.jsonl when that file's size or mtime
// differs from the cached signature. A matching signature does not read the
// log. It does not read or write Ticket files.
// repo and onlyID are ignored: the log is one store-wide record.
func (s *Store) SyncRepo(home, _, _ string) error {
	return s.syncLog(home)
}

func (s *Store) syncLog(home string) error {
	sig, err := ticket.StatLog(home)
	if err != nil {
		return err
	}
	prev, ok, err := s.storedSig()
	if err != nil {
		return err
	}
	if ok && prev == sig {
		return nil
	}
	// readSig matches the bytes just read. The earlier stat can be stale.
	data, readSig, err := ticket.ReadLog(home)
	if err != nil {
		return err
	}
	registered, err := ticket.RegisteredRepos(home)
	if err != nil {
		return err
	}
	tickets, tags, err := ticket.Fold(data, registered)
	if err != nil {
		return err
	}
	return s.ReplaceFromLog(home, tickets, tags, readSig)
}

func (s *Store) storedSig() (ticket.LogSig, bool, error) {
	var sig ticket.LogSig
	err := s.db.QueryRow(`SELECT size, mtime_nsec FROM log_state`).Scan(&sig.Size, &sig.Mtime)
	if errors.Is(err, sql.ErrNoRows) {
		return ticket.LogSig{}, false, nil
	}
	if err != nil {
		return ticket.LogSig{}, false, err
	}
	return sig, true, nil
}

// ReplaceFromLog replaces every cached ticket and Repo tag and records sig
// in one transaction. A failure leaves the previous rows and signature in place.
func (s *Store) ReplaceFromLog(home string, tickets []ticket.Ticket, tags map[string][]string, sig ticket.LogSig) error {
	parsed := make([]Parsed, len(tickets))
	for i, tkt := range tickets {
		size, mtime := projectionStat(home, tkt)
		parsed[i] = Parsed{Ticket: tkt, Size: size, Mtime: mtime}
	}
	rows := make([]dbTicket, len(parsed))
	for i, file := range parsed {
		row, err := rowFrom(file)
		if err != nil {
			return err
		}
		rows[i] = row
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM tickets`); err != nil {
		return rollback(tx, err)
	}
	if _, err := tx.Exec(`DELETE FROM repo_tags`); err != nil {
		return rollback(tx, err)
	}
	for repo, names := range tags {
		for _, tag := range names {
			if _, err := tx.Exec(`INSERT INTO repo_tags (repo, tag) VALUES (?, ?)`, repo, tag); err != nil {
				return rollback(tx, err)
			}
		}
	}
	if err := applyTx(tx, nil, rows); err != nil {
		return rollback(tx, err)
	}
	if _, err := tx.Exec(`DELETE FROM log_state`); err != nil {
		return rollback(tx, err)
	}
	if _, err := tx.Exec(`INSERT INTO log_state (size, mtime_nsec) VALUES (?, ?)`, sig.Size, sig.Mtime); err != nil {
		return rollback(tx, err)
	}
	return tx.Commit()
}

func projectionStat(home string, tkt ticket.Ticket) (int64, int64) {
	info, err := os.Stat(filepath.Join(home, "issues", tkt.Repo, tkt.ID+".md"))
	if err != nil {
		return 0, 0
	}
	return info.Size(), info.ModTime().UnixNano()
}

// Signature is the ops.jsonl size and mtime this cache was built from.
// The bool is false when the cache has no signature.
func (s *Store) Signature() (ticket.LogSig, bool, error) {
	return s.storedSig()
}

// HasTicket reports whether id is in the cache.
// A missing id is false, nil.
func (s *Store) HasTicket(id string) (bool, error) {
	_, err := s.Ticket(id)
	if err == nil {
		return true, nil
	}
	var pe *pkerr.Error
	if errors.As(err, &pe) && pe.Code == pkerr.NotFound {
		return false, nil
	}
	return false, err
}

// RepoTags returns the Repo's current Tags in byte order.
// A Repo with none returns an empty slice.
func (s *Store) RepoTags(repo string) ([]string, error) {
	rows, err := s.db.Query(`SELECT tag FROM repo_tags WHERE repo = ? ORDER BY tag`, repo)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for rows.Next() {
		var tag string
		if err = rows.Scan(&tag); err != nil {
			break
		}
		out = append(out, tag)
	}
	if err == nil {
		err = rows.Err()
	}
	if err = closeRows(rows, err); err != nil {
		return nil, err
	}
	return out, nil
}

// Ticket reads one cached Ticket. The id is canonical.
func (s *Store) Ticket(id string) (ticket.Ticket, error) {
	var tkt ticket.Ticket
	var priority, typ, branch, externalID, externalURL sql.NullString
	var tagsJSON string
	err := s.db.QueryRow(`SELECT id, repo, title, status, priority, type, tags, branch, external_id, external_url, created_at, updated_at, body FROM tickets WHERE id = ?`, id).Scan(
		&tkt.ID,
		&tkt.Repo,
		&tkt.Title,
		&tkt.Status,
		&priority,
		&typ,
		&tagsJSON,
		&branch,
		&externalID,
		&externalURL,
		&tkt.CreatedAt,
		&tkt.UpdatedAt,
		&tkt.Body,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return ticket.Ticket{}, pkerr.New(pkerr.NotFound, fmt.Sprintf("unknown ticket %q", id))
	}
	if err != nil {
		return ticket.Ticket{}, err
	}
	tkt.Priority = priority.String
	tkt.Type = typ.String
	tkt.Branch = branch.String
	tkt.ExternalID = externalID.String
	tkt.ExternalURL = externalURL.String
	if err := json.Unmarshal([]byte(tagsJSON), &tkt.Tags); err != nil {
		return ticket.Ticket{}, err
	}
	if tkt.Tags == nil {
		tkt.Tags = []string{}
	}
	tkt.Path = path.Join("issues", tkt.Repo, tkt.ID+".md")
	return tkt, nil
}

// Listed is one Ticket in pk list order, without the body.
type Listed struct {
	ID         string
	Repo       string
	Title      string
	Status     string
	Priority   string
	Type       string
	Tags       []string
	Branch     string
	ExternalID string
	UpdatedAt  string
}

// List returns Tickets for repo after the caller has synced that repo.
// statuses is required. tags keep Tickets that contain every tag.
// priorities keep Tickets whose priority is one of the values; an empty
// priorities slice does not filter. types works the same way for Type.
// Order is updated_at descending, then id.
func (s *Store) List(repo string, statuses, tags, priorities, types []string) ([]Listed, error) {
	rows, err := s.db.Query(`SELECT id, repo, title, status, priority, type, tags, branch, external_id, updated_at, file_mtime_nsec FROM tickets WHERE repo = ?`, repo)
	if err != nil {
		return nil, err
	}
	statusOK := make(map[string]struct{}, len(statuses))
	for _, status := range statuses {
		statusOK[status] = struct{}{}
	}
	var ranked []struct {
		item    Listed
		recency time.Time
	}
	for rows.Next() {
		var item Listed
		var priority, typ, branch, externalID sql.NullString
		var tagsJSON string
		var mtime int64
		if err = rows.Scan(&item.ID, &item.Repo, &item.Title, &item.Status, &priority, &typ, &tagsJSON, &branch, &externalID, &item.UpdatedAt, &mtime); err != nil {
			break
		}
		item.Priority = priority.String
		item.Type = typ.String
		item.Branch = branch.String
		item.ExternalID = externalID.String
		if err = json.Unmarshal([]byte(tagsJSON), &item.Tags); err != nil {
			break
		}
		if item.Tags == nil {
			item.Tags = []string{}
		}
		if _, ok := statusOK[item.Status]; !ok || !hasAllTags(item.Tags, tags) || !matchesAny(item.Priority, priorities) || !matchesAny(item.Type, types) {
			continue
		}
		var when time.Time
		when, err = recency(item.UpdatedAt, mtime)
		if err != nil {
			break
		}
		ranked = append(ranked, struct {
			item    Listed
			recency time.Time
		}{item: item, recency: when})
	}
	if err == nil {
		err = rows.Err()
	}
	if err = closeRows(rows, err); err != nil {
		return nil, err
	}
	sort.Slice(ranked, func(i, j int) bool {
		if !ranked[i].recency.Equal(ranked[j].recency) {
			return ranked[i].recency.After(ranked[j].recency)
		}
		return ranked[i].item.ID < ranked[j].item.ID
	})
	out := make([]Listed, len(ranked))
	for i := range ranked {
		out[i] = ranked[i].item
	}
	return out, nil
}

// Search returns cached Tickets in repos whose status is one of statuses
// and where every token is a case-insensitive substring of the title, the
// body, a tag, or the canonical id. types keeps Tickets whose Type is one
// of the values. Order is updated_at descending, then id.
func (s *Store) Search(repos, statuses, tokens, types []string) ([]Listed, error) {
	rows, err := s.db.Query(`SELECT id, repo, title, status, priority, type, tags, branch, external_id, updated_at, body, file_mtime_nsec FROM tickets`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	repoOK := make(map[string]struct{}, len(repos))
	for _, repo := range repos {
		repoOK[repo] = struct{}{}
	}
	statusOK := make(map[string]struct{}, len(statuses))
	for _, status := range statuses {
		statusOK[status] = struct{}{}
	}
	folded := foldTokens(tokens)
	var ranked []struct {
		item    Listed
		recency time.Time
	}
	for rows.Next() {
		var item Listed
		var priority, typ, branch, externalID sql.NullString
		var tagsJSON, body string
		var mtime int64
		if err := rows.Scan(&item.ID, &item.Repo, &item.Title, &item.Status, &priority, &typ, &tagsJSON, &branch, &externalID, &item.UpdatedAt, &body, &mtime); err != nil {
			return nil, err
		}
		item.Priority = priority.String
		item.Type = typ.String
		item.Branch = branch.String
		item.ExternalID = externalID.String
		if err := json.Unmarshal([]byte(tagsJSON), &item.Tags); err != nil {
			return nil, err
		}
		if item.Tags == nil {
			item.Tags = []string{}
		}
		if _, ok := repoOK[item.Repo]; !ok {
			continue
		}
		if _, ok := statusOK[item.Status]; !ok {
			continue
		}
		if !matchesTokens(item.Title, body, item.ID, item.Tags, folded) || !matchesAny(item.Type, types) {
			continue
		}
		when, err := recency(item.UpdatedAt, mtime)
		if err != nil {
			return nil, err
		}
		ranked = append(ranked, struct {
			item    Listed
			recency time.Time
		}{item: item, recency: when})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sortListed(ranked)
	out := make([]Listed, len(ranked))
	for i := range ranked {
		out[i] = ranked[i].item
	}
	return out, nil
}

func foldTokens(tokens []string) []string {
	folded := make([]string, len(tokens))
	for i, token := range tokens {
		folded[i] = strings.ToLower(token)
	}
	return folded
}

func matchesTokens(title, body, id string, tags, folded []string) bool {
	for _, token := range folded {
		if containsFolded(title, token) || containsFolded(body, token) || containsFolded(id, token) || tagHasToken(tags, token) {
			continue
		}
		return false
	}
	return true
}

func containsFolded(field, token string) bool {
	return strings.Contains(strings.ToLower(field), token)
}

func tagHasToken(tags []string, token string) bool {
	for _, tag := range tags {
		if containsFolded(tag, token) {
			return true
		}
	}
	return false
}

func sortListed(ranked []struct {
	item    Listed
	recency time.Time
}) {
	sort.Slice(ranked, func(i, j int) bool {
		if !ranked[i].recency.Equal(ranked[j].recency) {
			return ranked[i].recency.After(ranked[j].recency)
		}
		return ranked[i].item.ID < ranked[j].item.ID
	})
}

// StatusCounts is how many Tickets in a Repo are open or in progress.
type StatusCounts struct {
	Open       int
	InProgress int
}

// Parsed is one Ticket file to store in the cache.
type Parsed struct {
	Ticket ticket.Ticket
	Size   int64
	Mtime  int64
}

func rowFrom(file Parsed) (dbTicket, error) {
	tags := file.Ticket.Tags
	if tags == nil {
		tags = []string{}
	}
	raw, err := json.Marshal(tags)
	if err != nil {
		return dbTicket{}, err
	}
	return dbTicket{
		id:          file.Ticket.ID,
		repo:        file.Ticket.Repo,
		title:       file.Ticket.Title,
		status:      file.Ticket.Status,
		priority:    file.Ticket.Priority,
		ticketType:  file.Ticket.Type,
		tags:        string(raw),
		branch:      file.Ticket.Branch,
		externalID:  file.Ticket.ExternalID,
		externalURL: file.Ticket.ExternalURL,
		createdAt:   file.Ticket.CreatedAt,
		updatedAt:   file.Ticket.UpdatedAt,
		body:        file.Ticket.Body,
		mtime:       file.Mtime,
		size:        file.Size,
	}, nil
}

func rollback(tx *sql.Tx, err error) error {
	if rerr := tx.Rollback(); rerr != nil {
		return fmt.Errorf("%w (rollback: %v)", err, rerr)
	}
	return err
}

// Counts reports open and in-progress totals keyed by Repo id.
func (s *Store) Counts() (map[string]StatusCounts, error) {
	rows, err := s.db.Query(`SELECT repo, status, COUNT(*) FROM tickets WHERE status IN ('open', 'in-progress') GROUP BY repo, status`)
	if err != nil {
		return nil, err
	}
	out := map[string]StatusCounts{}
	for rows.Next() {
		var repo, status string
		var n int
		if err = rows.Scan(&repo, &status, &n); err != nil {
			break
		}
		item := out[repo]
		switch status {
		case "open":
			item.Open = n
		case "in-progress":
			item.InProgress = n
		}
		out[repo] = item
	}
	if err == nil {
		err = rows.Err()
	}
	if err = closeRows(rows, err); err != nil {
		return nil, err
	}
	return out, nil
}

func recency(updatedAt string, _ int64) (time.Time, error) {
	return time.Parse(time.RFC3339, updatedAt)
}

func hasAllTags(have, want []string) bool {
	if len(want) == 0 {
		return true
	}
	set := make(map[string]struct{}, len(have))
	for _, tag := range have {
		set[tag] = struct{}{}
	}
	for _, tag := range want {
		if _, ok := set[tag]; !ok {
			return false
		}
	}
	return true
}

func matchesAny(value string, want []string) bool {
	if len(want) == 0 {
		return true
	}
	for _, item := range want {
		if value == item {
			return true
		}
	}
	return false
}

type dbTicket struct {
	id          string
	repo        string
	title       string
	status      string
	priority    string
	ticketType  string
	tags        string
	branch      string
	externalID  string
	externalURL string
	createdAt   string
	updatedAt   string
	body        string
	mtime       int64
	size        int64
}

func applyTx(tx *sql.Tx, deletes []string, upserts []dbTicket) error {
	for _, id := range deletes {
		if _, err := tx.Exec(`DELETE FROM tickets WHERE id = ?`, id); err != nil {
			return err
		}
	}
	for _, row := range upserts {
		if _, err := tx.Exec(upsertSQL,
			row.id,
			row.repo,
			row.title,
			row.status,
			nullable(row.priority),
			nullable(row.ticketType),
			row.tags,
			nullable(row.branch),
			nullable(row.externalID),
			nullable(row.externalURL),
			row.createdAt,
			row.updatedAt,
			row.body,
			row.mtime,
			row.size,
		); err != nil {
			return err
		}
	}
	return nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func closeDB(db *sql.DB, err error) error {
	if cerr := db.Close(); cerr != nil {
		return fmt.Errorf("%w (also closing index: %v)", err, cerr)
	}
	return err
}

func closeRows(rows *sql.Rows, err error) error {
	cerr := rows.Close()
	if cerr == nil {
		return err
	}
	if err == nil {
		return cerr
	}
	return fmt.Errorf("%w (also closing rows: %v)", err, cerr)
}

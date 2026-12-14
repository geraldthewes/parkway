// Package index is the rebuildable SQLite cache of Ticket files.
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
  seq INTEGER NOT NULL,
  title TEXT NOT NULL,
  status TEXT NOT NULL,
  priority TEXT,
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

const upsertSQL = `INSERT INTO tickets (
  id, repo, seq, title, status, priority, tags, branch, external_id, external_url,
  created_at, updated_at, body, file_mtime_nsec, file_size
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  repo = excluded.repo,
  seq = excluded.seq,
  title = excluded.title,
  status = excluded.status,
  priority = excluded.priority,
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

// Close releases the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// SyncRepo stats Ticket files for one registered Repo and upserts rows whose
// size or mtime changed. A missing file drops its row.
// onlyID limits the stat to that canonical id and does not drop other rows.
func (s *Store) SyncRepo(home, repo, onlyID string) error {
	if onlyID != "" {
		return s.syncOne(home, repo, onlyID)
	}
	files, err := scanRepo(home, repo)
	if err != nil {
		return err
	}
	return s.syncFiles(repo, files, false)
}

// Ticket reads one cached Ticket. The id is canonical.
func (s *Store) Ticket(id string) (ticket.Ticket, error) {
	var tkt ticket.Ticket
	var priority, branch, externalID, externalURL sql.NullString
	var tagsJSON string
	err := s.db.QueryRow(`SELECT id, repo, title, status, priority, tags, branch, external_id, external_url, created_at, updated_at, body FROM tickets WHERE id = ?`, id).Scan(
		&tkt.ID,
		&tkt.Repo,
		&tkt.Title,
		&tkt.Status,
		&priority,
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
	Seq        int
	Title      string
	Status     string
	Priority   string
	Tags       []string
	Branch     string
	ExternalID string
	UpdatedAt  string
}

// List returns Tickets for repo after the caller has synced that repo.
// statuses is required. tags keep Tickets that contain every tag.
// priorities keep Tickets whose priority is one of the values; an empty
// priorities slice does not filter. Order is recency descending, then sequence.
func (s *Store) List(repo string, statuses, tags, priorities []string) ([]Listed, error) {
	rows, err := s.db.Query(`SELECT id, repo, seq, title, status, priority, tags, branch, external_id, updated_at, file_mtime_nsec FROM tickets WHERE repo = ?`, repo)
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
		var priority, branch, externalID sql.NullString
		var tagsJSON string
		var mtime int64
		if err = rows.Scan(&item.ID, &item.Repo, &item.Seq, &item.Title, &item.Status, &priority, &tagsJSON, &branch, &externalID, &item.UpdatedAt, &mtime); err != nil {
			break
		}
		item.Priority = priority.String
		item.Branch = branch.String
		item.ExternalID = externalID.String
		if err = json.Unmarshal([]byte(tagsJSON), &item.Tags); err != nil {
			break
		}
		if item.Tags == nil {
			item.Tags = []string{}
		}
		if _, ok := statusOK[item.Status]; !ok || !hasAllTags(item.Tags, tags) || !priorityMatch(item.Priority, priorities) {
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
		return ranked[i].item.Seq < ranked[j].item.Seq
	})
	out := make([]Listed, len(ranked))
	for i := range ranked {
		out[i] = ranked[i].item
	}
	return out, nil
}

// Search returns cached Tickets in repos whose status is one of statuses
// and where every token is a case-insensitive substring of the title, the
// body, a tag, or the canonical id. Order is recency descending, then sequence.
func (s *Store) Search(repos, statuses, tokens []string) ([]Listed, error) {
	rows, err := s.db.Query(`SELECT id, repo, seq, title, status, priority, tags, branch, external_id, updated_at, body, file_mtime_nsec FROM tickets`)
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
		var priority, branch, externalID sql.NullString
		var tagsJSON, body string
		var mtime int64
		if err := rows.Scan(&item.ID, &item.Repo, &item.Seq, &item.Title, &item.Status, &priority, &tagsJSON, &branch, &externalID, &item.UpdatedAt, &body, &mtime); err != nil {
			return nil, err
		}
		item.Priority = priority.String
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
		if !matchesTokens(item.Title, body, item.ID, item.Tags, folded) {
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
		if ranked[i].item.Seq != ranked[j].item.Seq {
			return ranked[i].item.Seq < ranked[j].item.Seq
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
	Seq    int
	Size   int64
	Mtime  int64
}

// ReplaceAll replaces every cached ticket row with parsed.
// The delete and the inserts run in one transaction, so a failure leaves the previous rows in place.
func (s *Store) ReplaceAll(parsed []Parsed) error {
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
	if err := applyTx(tx, nil, rows); err != nil {
		return rollback(tx, err)
	}
	return tx.Commit()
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
		seq:         file.Seq,
		title:       file.Ticket.Title,
		status:      file.Ticket.Status,
		priority:    file.Ticket.Priority,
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

func recency(updatedAt string, mtimeNsec int64) (time.Time, error) {
	updated, err := time.Parse(time.RFC3339, updatedAt)
	if err != nil {
		return time.Time{}, err
	}
	mtime := time.Unix(0, mtimeNsec)
	if mtime.After(updated) {
		return mtime, nil
	}
	return updated, nil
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

func priorityMatch(priority string, want []string) bool {
	if len(want) == 0 {
		return true
	}
	for _, item := range want {
		if priority == item {
			return true
		}
	}
	return false
}

type scanned struct {
	id    string
	rel   string
	abs   string
	seq   int
	size  int64
	mtime int64
}

type meta struct {
	size  int64
	mtime int64
}

type dbTicket struct {
	id          string
	repo        string
	seq         int
	title       string
	status      string
	priority    string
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

func (s *Store) syncOne(home, repo, id string) error {
	name := id + ".md"
	seq, ok := canonicalFile(repo, name)
	if !ok {
		return pkerr.New(pkerr.Invalid, fmt.Sprintf("invalid ticket id %q", id))
	}
	abs := filepath.Join(home, "issues", repo, name)
	info, err := os.Stat(abs)
	if errors.Is(err, os.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
		return s.apply([]string{id}, nil)
	}
	if err != nil {
		return err
	}
	file := scanned{
		id:    id,
		rel:   path.Join("issues", repo, name),
		abs:   abs,
		seq:   seq,
		size:  info.Size(),
		mtime: info.ModTime().UnixNano(),
	}
	return s.syncFiles(repo, []scanned{file}, true)
}

// scanRepo stats each ticket file in the repo. docs/spec.md requires that
// before pk repo list answers, Parkway stats each file in scope. That
// per-file stat is the cost of the rule; it is not a separate latency budget.
func scanRepo(home, repo string) ([]scanned, error) {
	dir := filepath.Join(home, "issues", repo)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	files := make([]scanned, 0, len(entries))
	for _, ent := range entries {
		seq, ok := canonicalFile(repo, ent.Name())
		if !ok {
			continue
		}
		abs := filepath.Join(dir, ent.Name())
		info, err := os.Stat(abs)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		id := strings.TrimSuffix(ent.Name(), ".md")
		files = append(files, scanned{
			id:    id,
			rel:   path.Join("issues", repo, ent.Name()),
			abs:   abs,
			seq:   seq,
			size:  info.Size(),
			mtime: info.ModTime().UnixNano(),
		})
	}
	return files, nil
}

func canonicalFile(repo, name string) (int, bool) {
	id, ok := strings.CutSuffix(name, ".md")
	if !ok {
		return 0, false
	}
	gotRepo, seq, err := ticket.ParseID(id)
	if err != nil || gotRepo != repo || ticket.CanonicalID(gotRepo, seq) != id {
		return 0, false
	}
	return seq, true
}

func (s *Store) syncFiles(repo string, files []scanned, sole bool) error {
	var existing map[string]meta
	var err error
	if sole {
		existing, err = s.soleMetas(files)
	} else {
		existing, err = s.metas(repo)
	}
	if err != nil {
		return err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].rel < files[j].rel })
	upserts := make([]dbTicket, 0, len(files))
	for _, file := range files {
		if prev, ok := existing[file.id]; ok && prev.size == file.size && prev.mtime == file.mtime {
			continue
		}
		data, err := os.ReadFile(file.abs)
		if err != nil {
			return err
		}
		tkt, err := ticket.Read(file.rel, data)
		if err != nil {
			return err
		}
		tags := tkt.Tags
		if tags == nil {
			tags = []string{}
		}
		rawTags, err := json.Marshal(tags)
		if err != nil {
			return err
		}
		upserts = append(upserts, dbTicket{
			id:          file.id,
			repo:        repo,
			seq:         file.seq,
			title:       tkt.Title,
			status:      tkt.Status,
			priority:    tkt.Priority,
			tags:        string(rawTags),
			branch:      tkt.Branch,
			externalID:  tkt.ExternalID,
			externalURL: tkt.ExternalURL,
			createdAt:   tkt.CreatedAt,
			updatedAt:   tkt.UpdatedAt,
			body:        tkt.Body,
			mtime:       file.mtime,
			size:        file.size,
		})
	}
	present := make(map[string]struct{}, len(files))
	for _, file := range files {
		present[file.id] = struct{}{}
	}
	var deletes []string
	if !sole {
		for id := range existing {
			if _, ok := present[id]; !ok {
				deletes = append(deletes, id)
			}
		}
	}
	if len(deletes) == 0 && len(upserts) == 0 {
		return nil
	}
	return s.apply(deletes, upserts)
}

func (s *Store) soleMetas(files []scanned) (map[string]meta, error) {
	out := map[string]meta{}
	for _, file := range files {
		var item meta
		err := s.db.QueryRow(`SELECT file_size, file_mtime_nsec FROM tickets WHERE id = ?`, file.id).Scan(&item.size, &item.mtime)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[file.id] = item
	}
	return out, nil
}

func (s *Store) metas(repo string) (map[string]meta, error) {
	rows, err := s.db.Query(`SELECT id, file_size, file_mtime_nsec FROM tickets WHERE repo = ?`, repo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]meta{}
	for rows.Next() {
		var id string
		var item meta
		if err := rows.Scan(&id, &item.size, &item.mtime); err != nil {
			return nil, err
		}
		out[id] = item
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) apply(deletes []string, upserts []dbTicket) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if err := applyTx(tx, deletes, upserts); err != nil {
		if rerr := tx.Rollback(); rerr != nil {
			return fmt.Errorf("%w (rollback: %v)", err, rerr)
		}
		return err
	}
	return tx.Commit()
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
			row.seq,
			row.title,
			row.status,
			nullable(row.priority),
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

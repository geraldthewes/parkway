package index

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestOpenWaitsWhileDatabaseIsLocked is the locked-database trigger: a second
// Open must not fail at once when another connection holds the file lock.
func TestOpenWaitsWhileDatabaseIsLocked(t *testing.T) {
	home := t.TempDir()
	store, err := Open(home)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	locker, err := sql.Open("sqlite", filepath.Join(home, "index.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { locker.Close() })
	locker.SetMaxOpenConns(1)
	conn, err := locker.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if _, err := conn.ExecContext(context.Background(), "BEGIN EXCLUSIVE"); err != nil {
		t.Fatal(err)
	}
	released := false
	release := func() {
		if released {
			return
		}
		released = true
		if _, err := conn.ExecContext(context.Background(), "ROLLBACK"); err != nil {
			t.Errorf("rollback: %v", err)
		}
	}
	t.Cleanup(release)

	errCh := make(chan error, 1)
	go func() {
		opened, err := Open(home)
		if err != nil {
			errCh <- err
			return
		}
		errCh <- opened.Close()
	}()

	// Long enough for Open to attempt the lock, and far under the busy timeout,
	// so go test does not spend seconds here.
	const observe = 100 * time.Millisecond
	select {
	case err := <-errCh:
		t.Fatalf("Open returned while index.sqlite was locked: %v", err)
	case <-time.After(observe):
	}

	release()

	// The busy timeout is 5s. Short steps let Open finish as soon as the
	// lock is released, instead of one 1s deadline.
	const (
		step   = 10 * time.Millisecond
		budget = 5 * time.Second
	)
	deadline := time.Now().Add(budget)
	ticker := time.NewTicker(step)
	defer ticker.Stop()
	for time.Now().Before(deadline) {
		select {
		case err := <-errCh:
			if err != nil {
				t.Fatal(err)
			}
			return
		case <-ticker.C:
		}
	}
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("Open did not finish after the lock was released")
	}
}

func TestOpenAcceptsQuestionMarkInPath(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home?x")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	store, err := Open(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })

	dbPath := filepath.Join(home, "index.sqlite")
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatal(err)
	}
	var timeout string
	if err := store.db.QueryRow(`PRAGMA busy_timeout`).Scan(&timeout); err != nil {
		t.Fatal(err)
	}
	if timeout != "5000" {
		t.Fatalf("busy_timeout = %s, want 5000", timeout)
	}
	var mode string
	if err := store.db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode == "wal" {
		t.Fatalf("journal_mode = %s, want delete", mode)
	}
}

func TestOpenAcceptsRelativeQuestionMarkPath(t *testing.T) {
	base := t.TempDir()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(base); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(wd); err != nil {
			t.Errorf("chdir %s: %v", wd, err)
		}
	})
	home := filepath.Join("park?way")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	store, err := Open(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if _, err := os.Stat(filepath.Join(home, "index.sqlite")); err != nil {
		t.Fatal(err)
	}
	var timeout string
	if err := store.db.QueryRow(`PRAGMA busy_timeout`).Scan(&timeout); err != nil {
		t.Fatal(err)
	}
	if timeout != "5000" {
		t.Fatalf("busy_timeout = %s, want 5000", timeout)
	}
}

func TestSyncLogIgnoresFileEditsUntilTheLogChanges(t *testing.T) {
	home := t.TempDir()
	store, err := Open(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })

	const firstID = "jobforge-00000001-ticket"
	const secondID = "jobforge-00000002-ticket"
	appendLog(t, home, createLine("01ARZ3NDEKTSV4RRFFQ69G5FAV", firstID, "First"))
	appendLog(t, home, createLine("01ARZ3NDEKTSV4RRFFQ69G5FAW", secondID, "Second"))
	first := writeIssue(t, home, "jobforge", firstID, "First")
	if err := store.SyncRepo(home, "jobforge", firstID); err != nil {
		t.Fatal(err)
	}
	if got := ticketTitle(t, store, firstID); got != "First" {
		t.Errorf("ticket %s title = %q, want %q", firstID, got, "First")
	}
	if got := ticketTitle(t, store, secondID); got != "Second" {
		t.Errorf("ticket %s title = %q, want %q", secondID, got, "Second")
	}

	text, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	edited := []byte(strings.Replace(string(text), "title: First\n", "title: Later\n", 1))
	if bytes.Equal(edited, text) {
		t.Fatalf("hand edit did not change %s", first)
	}
	if err := os.WriteFile(first, edited, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.SyncRepo(home, "jobforge", ""); err != nil {
		t.Fatal(err)
	}
	if got := ticketTitle(t, store, firstID); got != "First" {
		t.Errorf("ticket %s title = %q, want %q", firstID, got, "First")
	}

	appendLog(t, home, `{"v":1,"op_id":"01ARZ3NDEKTSV4RRFFQ69G5FAX","at":"2026-12-10T13:20:00Z","actor":"00000000000000000000000000","repo":"jobforge","id":"jobforge-00000001-ticket","op":"update","changes":[{"field":"title","value":"Later"}]}`)
	if err := store.SyncRepo(home, "jobforge", ""); err != nil {
		t.Fatal(err)
	}
	if got := ticketTitle(t, store, firstID); got != "Later" {
		t.Errorf("ticket %s title = %q, want %q", firstID, got, "Later")
	}
	if got := ticketTitle(t, store, secondID); got != "Second" {
		t.Errorf("ticket %s title = %q, want %q", secondID, got, "Second")
	}
}

func createLine(opID, id, title string) string {
	return fmt.Sprintf(`{"v":1,"op_id":"%s","at":"2026-12-10T12:20:00Z","actor":"00000000000000000000000000","repo":"jobforge","id":"%s","op":"create","title":"%s","body":"body\n","status":"open"}`, opID, id, title)
}

func appendLog(t *testing.T, home, line string) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(home, "ops.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(line + "\n"); err != nil {
		t.Fatal(err)
	}
}

func writeIssue(t *testing.T, home, repo, id, title string) string {
	t.Helper()
	dir := filepath.Join(home, "issues", repo)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := "---\nid: " + id + "\nrepo: " + repo + "\ntitle: " + title + "\nstatus: open\ncreated_at: 2026-12-10T12:20:00Z\nupdated_at: 2026-12-10T12:20:00Z\n---\n\nbody\n"
	path := filepath.Join(dir, id+".md")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func ticketTitle(t *testing.T, store *Store, id string) string {
	t.Helper()
	got, err := store.Ticket(id)
	if err != nil {
		t.Fatal(err)
	}
	return got.Title
}

// TestSyncLogMatchingSignatureDoesNotReadTheLog stores a signature, then
// removes read permission from ops.jsonl. A later sync must still succeed:
// the matching size and mtime are enough, and the body is not required.
func TestSyncLogMatchingSignatureDoesNotReadTheLog(t *testing.T) {
	home := t.TempDir()
	store, err := Open(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })

	const id = "jobforge-00000001-ticket"
	appendLog(t, home, createLine("01ARZ3NDEKTSV4RRFFQ69G5FAV", id, "First"))
	if err := store.SyncRepo(home, "jobforge", id); err != nil {
		t.Fatal(err)
	}
	hideLogBody(t, home)
	if err := store.SyncRepo(home, "jobforge", ""); err != nil {
		t.Fatal(err)
	}
	if got := ticketTitle(t, store, id); got != "First" {
		t.Errorf("ticket %s title = %q, want %q", id, got, "First")
	}
}

// hideLogBody drops read permission on ops.jsonl after its signature is stored.
// Stat still works. A sync that reads the body fails.
func hideLogBody(tb testing.TB, home string) {
	tb.Helper()
	logPath := filepath.Join(home, "ops.jsonl")
	if err := os.Chmod(logPath, 0); err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() {
		if err := os.Chmod(logPath, 0o600); err != nil {
			tb.Errorf("chmod %s: %v", logPath, err)
		}
	})
	if _, err := os.ReadFile(logPath); err == nil {
		tb.Fatal("ops.jsonl is still readable with mode 000")
	}
}

// BenchmarkSyncLogMatchingSignature times syncs that see an unchanged
// ops.jsonl signature for 5,000 tickets. The body is unreadable, so a path
// that still reads the log fails. Wall-clock time is not a pass/fail check.
func BenchmarkSyncLogMatchingSignature(b *testing.B) {
	home := b.TempDir()
	store, err := Open(home)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { store.Close() })

	var body strings.Builder
	for n := 1; n <= 5000; n++ {
		fmt.Fprintf(&body, "{\"v\":1,\"op_id\":%q,\"at\":\"2026-12-10T12:20:00Z\",\"actor\":\"00000000000000000000000000\",\"repo\":\"jobforge\",\"id\":%q,\"op\":\"create\",\"title\":\"Ticket\",\"body\":\"\",\"status\":\"open\"}\n", benchULID(n), benchTicketID(n))
	}
	if err := os.WriteFile(filepath.Join(home, "ops.jsonl"), []byte(body.String()), 0o600); err != nil {
		b.Fatal(err)
	}
	if err := store.SyncRepo(home, "jobforge", ""); err != nil {
		b.Fatal(err)
	}
	var n int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM tickets`).Scan(&n); err != nil {
		b.Fatal(err)
	}
	if n != 5000 {
		b.Fatalf("tickets = %d, want 5000", n)
	}
	hideLogBody(b, home)
	b.ResetTimer()
	for b.Loop() {
		if err := store.SyncRepo(home, "jobforge", ""); err != nil {
			b.Fatal(err)
		}
	}
}

func benchULID(n int) string {
	const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	var buf [26]byte
	for i := range buf {
		buf[i] = '0'
	}
	for i := len(buf) - 1; n > 0 && i >= 0; i-- {
		buf[i] = alphabet[n%32]
		n /= 32
	}
	return string(buf[:])
}

func TestOpenAddsTypeColumnToAnExistingIndex(t *testing.T) {
	home := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(home, "index.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	const old = `CREATE TABLE tickets (
  id TEXT PRIMARY KEY,
  repo TEXT NOT NULL,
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
	if _, err := db.Exec(old); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO tickets (
  id, repo, title, status, tags, created_at, updated_at, body, file_mtime_nsec, file_size
) VALUES ('jobforge-00000001-ticket', 'jobforge', 'Retry storm', 'open', '[]', '2026-12-10T17:20:00Z', '2026-12-10T17:20:00Z', 'body\n', 0, 0)`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	store, err := Open(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	listed, err := store.List("jobforge", []string{"open"}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].ID != "jobforge-00000001-ticket" || listed[0].Title != "Retry storm" || listed[0].Type != "" {
		t.Fatalf("listed = %+v", listed)
	}
}

func benchTicketID(n int) string {
	const alphabet = "0123456789abcdefghjkmnpqrstvwxyz"
	var buf [8]byte
	for i := range buf {
		buf[i] = '0'
	}
	for i := len(buf) - 1; n > 0 && i >= 0; i-- {
		buf[i] = alphabet[n%32]
		n /= 32
	}
	return "jobforge-" + string(buf[:]) + "-ticket"
}

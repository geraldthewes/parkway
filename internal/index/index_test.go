package index

import (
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

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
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
		t.Fatalf("missing row title = %q", got)
	}
	if got := ticketTitle(t, store, secondID); got != "Second" {
		t.Fatalf("second title = %q", got)
	}

	text, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(text), "title: First\n", "title: Later\n", 1)
	if err := os.WriteFile(first, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.SyncRepo(home, "jobforge", ""); err != nil {
		t.Fatal(err)
	}
	if got := ticketTitle(t, store, firstID); got != "First" {
		t.Fatalf("file edit title = %q", got)
	}

	appendLog(t, home, `{"v":1,"op_id":"01ARZ3NDEKTSV4RRFFQ69G5FAX","at":"2026-12-10T13:20:00Z","actor":"00000000000000000000000000","repo":"jobforge","id":"jobforge-00000001-ticket","op":"update","changes":[{"field":"title","value":"Later"}]}`)
	if err := store.SyncRepo(home, "jobforge", ""); err != nil {
		t.Fatal(err)
	}
	if got := ticketTitle(t, store, firstID); got != "Later" {
		t.Fatalf("changed title = %q", got)
	}
	if got := ticketTitle(t, store, secondID); got != "Second" {
		t.Fatalf("second title = %q", got)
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

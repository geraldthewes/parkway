package index

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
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

package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewCreatesOneActor(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	if _, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm"); code != 0 {
		t.Fatalf("first exit %d\n%s", code, stderr)
	}
	actorPath := filepath.Join(home, "actor")
	assertMode(t, actorPath, 0o600)
	assertMode(t, filepath.Join(home, "ops.jsonl"), 0o600)
	actor := strings.TrimSpace(string(mustRead(t, actorPath)))
	if len(actor) != 26 {
		t.Fatalf("actor = %q", actor)
	}
	second, stderr, code := runPK(t, home, "new", "jobforge", "Second")
	if code != 0 || stderr != "" {
		t.Fatalf("second exit %d\n%s", code, stderr)
	}
	if got := strings.TrimSpace(string(mustRead(t, actorPath))); got != actor {
		t.Fatalf("actor changed %s -> %s", actor, got)
	}
	logText := string(mustRead(t, filepath.Join(home, "ops.jsonl")))
	if strings.Count(logText, `"actor":"`+actor+`"`) != 2 {
		t.Fatalf("ops.jsonl = %s", logText)
	}
	stdout, stderr, code := runPK(t, home, "--json", "show", printedID(t, second, "second"))
	if code != 0 || stderr != "" || strings.Contains(stdout, actor) {
		t.Fatalf("show exit %d\n%s\n%s", code, stdout, stderr)
	}
}

func TestListIgnoresTrailingPartialLogLine(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Kept", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	f, err := os.OpenFile(filepath.Join(home, "ops.jsonl"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"v":1,"op"`); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket\topen\t-\t-\tKept\n" {
		t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
	}
}

func TestBrokenLogDoesNotReplaceTheIndex(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Kept", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	if _, stderr, code := runPK(t, home, "list", "jobforge"); code != 0 {
		t.Fatalf("list exit %d\n%s", code, stderr)
	}
	f, err := os.OpenFile(filepath.Join(home, "ops.jsonl"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("{}\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runPK(t, home, "--json", "list", "jobforge")
	if code != 1 || stderr != "" {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, "ops.jsonl") {
		t.Fatalf("error = %+v", env.Error)
	}
	if got := indexTitles(t, home); got["jobforge-00000001-ticket"] != "Kept" {
		t.Fatalf("index = %+v", got)
	}
}

func TestListRebuildsAStaleIndexFromTheLog(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "First", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "a\n",
	})
	if _, stderr, code := runPK(t, home, "list", "jobforge"); code != 0 {
		t.Fatalf("list exit %d\n%s", code, stderr)
	}
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000002-ticket", Repo: "jobforge", Title: "Second", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "b\n",
	})
	stdout, stderr, code := runPK(t, home, "list", "jobforge")
	const want = "jobforge-00000001-ticket\topen\t-\t-\tFirst\njobforge-00000002-ticket\topen\t-\t-\tSecond\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
	}
}

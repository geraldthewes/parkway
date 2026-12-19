package cli_test

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateWithoutFlagsIsUsage(t *testing.T) {
	home := t.TempDir()
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"update"}, "ticket id is required"},
		{[]string{"update", "--status", "open"}, "ticket id is required"},
		{[]string{"update", "jobforge-00000001-ticket"}, "at least one flag is required"},
		{[]string{"--json", "update", "jobforge-00000001-ticket"}, "at least one flag is required"},
		{[]string{"update", "--json"}, "ticket id is required"},
		{[]string{"update", "jobforge-00000001-ticket", "--nope"}, "unknown flag --nope"},
		{[]string{"update", "jobforge-00000001-ticket", "--title"}, "--title requires a value"},
		{[]string{"update", "jobforge-00000001-ticket", "extra", "--status", "open"}, "unexpected argument"},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			stdout, stderr, code := runPK(t, home, tc.args...)
			if code != 2 {
				t.Fatalf("exit = %d, want 2\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
			}
			asJSON := false
			for _, arg := range tc.args {
				if arg == "--json" {
					asJSON = true
				}
			}
			if asJSON {
				if stderr != "" {
					t.Fatalf("stderr = %q, want empty", stderr)
				}
				env := decodeEnv(t, stdout)
				if env.Error == nil || env.Error.Code != "usage" || !strings.Contains(env.Error.Message, tc.want) {
					t.Fatalf("error = %+v", env.Error)
				}
				if strings.Contains(env.Error.Message, "not implemented") {
					t.Fatalf("message = %q", env.Error.Message)
				}
				return
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty", stdout)
			}
			if strings.Contains(stderr, "not implemented") || !strings.Contains(stderr, tc.want) {
				t.Fatalf("stderr = %q", stderr)
			}
		})
	}
}

func TestUpdateUnknownIDIsNotFound(t *testing.T) {
	t.Run("missing home", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		stdout, stderr, code := runPK(t, home, "update", "jobforge-00000001-ticket", "--status", "open")
		if code != 1 || stdout != "" || !strings.Contains(stderr, "jobforge-00000001-ticket") {
			t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
		}
		if _, err := os.Stat(home); !os.IsNotExist(err) {
			t.Fatalf("unknown ticket created PARKWAY_HOME: %v", err)
		}
		stdout, stderr, code = runPK(t, home, "--json", "update", "jobforge-00000001-ticket", "--status", "in-progress")
		if code != 1 || stderr != "" {
			t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
		}
		env := decodeEnv(t, stdout)
		if env.Error == nil || env.Error.Code != "not_found" || !strings.Contains(env.Error.Message, "jobforge-00000001-ticket") {
			t.Fatalf("error = %+v", env.Error)
		}
	})

	t.Run("registered repo", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		addJobforge(t, home)
		stdout, stderr, code := runPK(t, home, "--json", "update", "Jobforge-k7m2qx4p-missing", "--status=open")
		if code != 1 || stderr != "" {
			t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
		}
		env := decodeEnv(t, stdout)
		if env.Error == nil || env.Error.Code != "not_found" || !strings.Contains(env.Error.Message, "Jobforge-k7m2qx4p-missing") {
			t.Fatalf("error = %+v", env.Error)
		}
	})
}

func TestUpdateSetsStatusAndBranch(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const body = "## Context\n\nKeep this.\n"
	path := writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Worker retry storm when queue broker hiccups",
		Status: "open", Priority: "high", Tags: []string{"queue", "retries"},
		CreatedAt: stamp, UpdatedAt: stamp, Body: body,
	})

	stdout, stderr, code := runPK(t, home, "update", "jobforge-00000001-ticket", "--status", "in-progress", "--branch", "feat/retry")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket\n" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	title, status := indexedTitleStatus(t, home, "jobforge-00000001-ticket")
	if title != "Worker retry storm when queue broker hiccups" || status != "in-progress" {
		t.Fatalf("index title %q status %q", title, status)
	}
	got := showTicket(t, home, "jobforge-00000001-ticket")
	if got.Status != "in-progress" || got.Branch == nil || *got.Branch != "feat/retry" {
		t.Fatalf("status %s branch %v", got.Status, got.Branch)
	}
	if strings.Join(got.Tags, ",") != "queue,retries" || got.Priority == nil || *got.Priority != "high" {
		t.Fatalf("tags %v priority %v", got.Tags, got.Priority)
	}
	if got.Title != "Worker retry storm when queue broker hiccups" || got.Body != body || got.CreatedAt != stamp {
		t.Fatalf("ticket = %+v", got)
	}
	if got.UpdatedAt == stamp || !stampPattern.MatchString(got.UpdatedAt) || !strings.HasSuffix(got.UpdatedAt, "Z") {
		t.Fatalf("updated_at = %q", got.UpdatedAt)
	}
	keys, _ := splitFrontmatter(t, mustRead(t, path))
	wantKeys := []string{"id", "repo", "title", "status", "priority", "tags", "branch", "created_at", "updated_at"}
	if strings.Join(keys, ",") != strings.Join(wantKeys, ",") {
		t.Fatalf("frontmatter keys = %v", keys)
	}

	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000001-ticket", "--status=open")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket\n" {
		t.Fatalf("reopen stdout %q exit %d\n%s", stdout, code, stderr)
	}
	got = showTicket(t, home, "jobforge-00000001-ticket")
	if got.Status != "open" || got.Branch == nil || *got.Branch != "feat/retry" || strings.Join(got.Tags, ",") != "queue,retries" {
		t.Fatalf("after reopen: status %s branch %v tags %v", got.Status, got.Branch, got.Tags)
	}

	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000001-ticket", "--branch=")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket\n" {
		t.Fatalf("clear branch stdout %q exit %d\n%s", stdout, code, stderr)
	}
	got = showTicket(t, home, "jobforge-00000001-ticket")
	if got.Status != "open" || got.Branch != nil || strings.Join(got.Tags, ",") != "queue,retries" {
		t.Fatalf("after clear: status %s branch %v tags %v", got.Status, got.Branch, got.Tags)
	}
	if got.Priority == nil || *got.Priority != "high" || got.CreatedAt != stamp {
		t.Fatalf("after clear: %+v", got)
	}
	text := string(mustRead(t, path))
	if strings.Contains(text, "branch:") {
		t.Fatalf("branch key still present:\n%s", text)
	}
}

func TestUpdateRepeatingStatusDoesNotRewrite(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	path := writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Worker retry storm when queue broker hiccups",
		Status: "open", Priority: "high", Tags: []string{"queue", "retries"},
		CreatedAt: stamp, UpdatedAt: stamp, Body: "## Context\n\nKeep this.\n",
	})
	before := mustRead(t, path)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runPK(t, home, "update", "jobforge-00000001-ticket", "--status", "open")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket\n" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	after := mustRead(t, path)
	if string(after) != string(before) {
		t.Fatalf("file changed:\n%s", after)
	}
	infoAfter, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !infoAfter.ModTime().Equal(info.ModTime()) || infoAfter.Size() != info.Size() {
		t.Fatalf("stat changed mtime %s -> %s size %d -> %d", info.ModTime(), infoAfter.ModTime(), info.Size(), infoAfter.Size())
	}
	got := showTicket(t, home, "jobforge-00000001-ticket")
	if got.UpdatedAt != stamp || got.Status != "open" {
		t.Fatalf("updated_at %s status %s", got.UpdatedAt, got.Status)
	}

	stdout, stderr, code = runPK(t, home, "--json", "update", "jobforge-00000001-ticket", "--status=open")
	if code != 0 || stderr != "" {
		t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
	if string(mustRead(t, path)) != string(before) {
		t.Fatal("json no-op rewrote the file")
	}
	shown, stderr, code := runPK(t, home, "show", "--json", "jobforge-00000001-ticket")
	if code != 0 || stderr != "" {
		t.Fatalf("show exit %d\n%s\n%s", code, shown, stderr)
	}
	var updateTop, showTop map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stdout), &updateTop); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(shown), &showTop); err != nil {
		t.Fatal(err)
	}
	var showData map[string]json.RawMessage
	if err := json.Unmarshal(showTop["data"], &showData); err != nil {
		t.Fatal(err)
	}
	if string(updateTop["data"]) != string(showData["ticket"]) {
		t.Fatalf("update data\n%s\nshow ticket\n%s", updateTop["data"], showData["ticket"])
	}
}

func TestUpdateRepeatingStatusRefreshesAStaleIndex(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	path := writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	if _, stderr, code := runPK(t, home, "list", "jobforge"); code != 0 {
		t.Fatalf("list exit %d\n%s", code, stderr)
	}
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000002-ticket", Repo: "jobforge", Title: "Second", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "b\n",
	})
	if got := indexTitles(t, home); len(got) != 1 || got["jobforge-00000001-ticket"] != "Retry storm" {
		t.Fatalf("index before update = %+v", got)
	}
	before := string(mustRead(t, path))
	logBefore := string(mustRead(t, filepath.Join(home, "ops.jsonl")))

	stdout, stderr, code := runPK(t, home, "update", "jobforge-00000001-ticket", "--status", "open")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket\n" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	if got := indexTitles(t, home); got["jobforge-00000001-ticket"] != "Retry storm" || got["jobforge-00000002-ticket"] != "Second" {
		t.Errorf("index = %+v, want both tickets", got)
	}
	if got := string(mustRead(t, path)); got != before {
		t.Errorf("file = %s, want unchanged bytes", got)
	}
	if got := string(mustRead(t, filepath.Join(home, "ops.jsonl"))); got != logBefore {
		t.Errorf("ops.jsonl = %s, want no appended op", got)
	}
}

func TestUpdateAppendsBody(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const body = "## Context\n\nKeep this.\n"
	path := writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: body,
	})

	stdout, stderr, code := runPK(t, home, "update", "jobforge-00000001-ticket", "--append", "Added note")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket\n" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	got := showTicket(t, home, "jobforge-00000001-ticket")
	if got.Body != "## Context\n\nKeep this.\n\nAdded note" || got.Status != "open" || got.CreatedAt != stamp {
		t.Fatalf("body %q status %s created %s", got.Body, got.Status, got.CreatedAt)
	}
	if got.UpdatedAt == stamp || !strings.HasSuffix(got.UpdatedAt, "Z") {
		t.Fatalf("updated_at = %q", got.UpdatedAt)
	}

	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000001-ticket", "--append=  indented\n")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket\n" {
		t.Fatalf("second stdout %q exit %d\n%s", stdout, code, stderr)
	}
	got = showTicket(t, home, "jobforge-00000001-ticket")
	const wantChunk = "## Context\n\nKeep this.\n\nAdded note\n\n  indented\n"
	if got.Body != wantChunk {
		t.Fatalf("body = %q", got.Body)
	}

	before := string(mustRead(t, path))
	stdout, stderr, code = runPK(t, home, "--json", "update", "jobforge-00000001-ticket", "--append=")
	if code != 1 || stderr != "" {
		t.Fatalf("empty append exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "invalid" || !strings.Contains(env.Error.Message, "append") {
		t.Fatalf("error = %+v", env.Error)
	}
	if string(mustRead(t, path)) != before {
		t.Fatal("empty append rewrote the file")
	}

	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000002-ticket", Repo: "jobforge", Title: "Blank", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "",
	})
	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000002-ticket", "--append", "Only this")
	if code != 0 || stderr != "" || stdout != "jobforge-00000002-ticket\n" {
		t.Fatalf("empty body stdout %q exit %d\n%s", stdout, code, stderr)
	}
	got = showTicket(t, home, "jobforge-00000002-ticket")
	if got.Body != "Only this" {
		t.Fatalf("empty body became %q", got.Body)
	}

	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000003-ticket", Repo: "jobforge", Title: "Spaces", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "Keep this.  \n\n",
	})
	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000003-ticket", "--append", "Added")
	if code != 0 || stderr != "" {
		t.Fatalf("trim exit %d\n%s", code, stderr)
	}
	got = showTicket(t, home, "jobforge-00000003-ticket")
	if got.Body != "Keep this.\n\nAdded" {
		t.Fatalf("trimmed body = %q", got.Body)
	}
}

func TestUpdatePreservesBodyBytes(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const body = "## No blank\ntrailing  \n"
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: body,
	})

	stdout, stderr, code := runPK(t, home, "update", "jobforge-00000001-ticket", "--status", "closed")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket\n" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	got := showTicket(t, home, "jobforge-00000001-ticket")
	if got.Body != body || got.Status != "closed" || got.CreatedAt != stamp || got.UpdatedAt == stamp {
		t.Fatalf("ticket = %+v", got)
	}
}

func TestUpdateChangesPriorityTagsAndExternal(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	path := writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Retry storm", Status: "in-progress",
		Priority: "high", Tags: []string{"queue", "retries"}, Branch: "feat/retry",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "## Context\n",
	})
	for _, tag := range []string{"queue", "storm", "a"} {
		if _, stderr, code := runPK(t, home, "tag", "create", "jobforge", tag); code != 0 {
			t.Fatalf("tag create %s exit %d\n%s", tag, code, stderr)
		}
	}

	stdout, stderr, code := runPK(t, home, "update", "jobforge-00000001-ticket", "--add-tag", "queue", "--add-tag=storm")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket\n" {
		t.Fatalf("add stdout %q exit %d\n%s", stdout, code, stderr)
	}
	got := showTicket(t, home, "jobforge-00000001-ticket")
	if strings.Join(got.Tags, ",") != "queue,retries,storm" || got.Status != "in-progress" {
		t.Fatalf("tags %v status %s", got.Tags, got.Status)
	}

	before := string(mustRead(t, path))
	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000001-ticket", "--remove-tag", "missing")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket\n" {
		t.Fatalf("missing tag stdout %q exit %d\n%s", stdout, code, stderr)
	}
	if string(mustRead(t, path)) != before {
		t.Fatal("removing a missing tag rewrote the file")
	}

	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000001-ticket", "--add-tag", "a", "--remove-tag", "a")
	if code != 0 || stderr != "" {
		t.Fatalf("add then remove exit %d\n%s", code, stderr)
	}
	got = showTicket(t, home, "jobforge-00000001-ticket")
	if strings.Join(got.Tags, ",") != "queue,retries,storm" {
		t.Fatalf("tags after add/remove = %v", got.Tags)
	}

	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000001-ticket", "--remove-tag=queue", "--add-tag=queue")
	if code != 0 || stderr != "" {
		t.Fatalf("remove then add exit %d\n%s", code, stderr)
	}
	got = showTicket(t, home, "jobforge-00000001-ticket")
	if strings.Join(got.Tags, ",") != "retries,storm,queue" {
		t.Fatalf("tags after remove/add = %v", got.Tags)
	}

	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000001-ticket", "--priority=")
	if code != 0 || stderr != "" {
		t.Fatalf("clear priority exit %d\n%s", code, stderr)
	}
	got = showTicket(t, home, "jobforge-00000001-ticket")
	if got.Priority != nil || got.Branch == nil || *got.Branch != "feat/retry" || got.Status != "in-progress" {
		t.Fatalf("after clear priority: %+v", got)
	}
	if strings.Contains(string(mustRead(t, path)), "priority:") {
		t.Fatalf("priority key remains:\n%s", mustRead(t, path))
	}

	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000001-ticket", "--priority", "low", "--external-id", "JF-123", "--external-url", "https://example.invalid/JF-123")
	if code != 0 || stderr != "" {
		t.Fatalf("external exit %d\n%s", code, stderr)
	}
	got = showTicket(t, home, "jobforge-00000001-ticket")
	if got.Status != "in-progress" || got.Priority == nil || *got.Priority != "low" {
		t.Fatalf("status %s priority %v", got.Status, got.Priority)
	}
	if got.ExternalID == nil || *got.ExternalID != "JF-123" || got.ExternalURL == nil || *got.ExternalURL != "https://example.invalid/JF-123" {
		t.Fatalf("external = %v %v", got.ExternalID, got.ExternalURL)
	}
	if got.Branch == nil || *got.Branch != "feat/retry" || strings.Join(got.Tags, ",") != "retries,storm,queue" {
		t.Fatalf("branch %v tags %v", got.Branch, got.Tags)
	}
	keys, _ := splitFrontmatter(t, mustRead(t, path))
	wantKeys := []string{"id", "repo", "title", "status", "priority", "tags", "branch", "external_id", "external_url", "created_at", "updated_at"}
	if strings.Join(keys, ",") != strings.Join(wantKeys, ",") {
		t.Fatalf("keys = %v", keys)
	}
	text := string(mustRead(t, path))
	if !strings.Contains(text, "tags:\n  - retries\n  - storm\n  - queue\n") {
		t.Fatalf("tags yaml:\n%s", text)
	}

	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000001-ticket", "--status", "completed")
	if code != 0 || stderr != "" {
		t.Fatalf("completed exit %d\n%s", code, stderr)
	}
	got = showTicket(t, home, "jobforge-00000001-ticket")
	if got.Status != "completed" || got.Priority == nil || *got.Priority != "low" || strings.Join(got.Tags, ",") != "retries,storm,queue" {
		t.Fatalf("after status: %+v", got)
	}
	if got.Branch == nil || *got.Branch != "feat/retry" || got.ExternalID == nil || *got.ExternalID != "JF-123" {
		t.Fatalf("status change cleared fields: %+v", got)
	}

	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000001-ticket", "--external-id=", "--external-url=")
	if code != 0 || stderr != "" {
		t.Fatalf("clear external exit %d\n%s", code, stderr)
	}
	got = showTicket(t, home, "jobforge-00000001-ticket")
	if got.Status != "completed" || got.ExternalID != nil || got.ExternalURL != nil || got.Priority == nil || *got.Priority != "low" {
		t.Fatalf("after clear external: %+v", got)
	}

	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000002-ticket", Repo: "jobforge", Title: "No external", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000002-ticket", "--status", "completed")
	if code != 0 || stderr != "" || stdout != "jobforge-00000002-ticket\n" {
		t.Fatalf("completed without external stdout %q exit %d\n%s", stdout, code, stderr)
	}
	got = showTicket(t, home, "jobforge-00000002-ticket")
	if got.Status != "completed" || got.ExternalID != nil {
		t.Fatalf("ticket 2 = %+v", got)
	}

	before = string(mustRead(t, path))
	stdout, stderr, code = runPK(t, home, "--json", "update", "jobforge-00000001-ticket", "--add-tag=")
	if code != 1 || stderr != "" {
		t.Fatalf("empty tag exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "invalid" {
		t.Fatalf("error = %+v", env.Error)
	}
	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000001-ticket", "--remove-tag", "bad\ntag")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "invalid") {
		t.Fatalf("newline tag exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000001-ticket", "--priority", "urgent")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "urgent") {
		t.Fatalf("priority exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	if string(mustRead(t, path)) != before {
		t.Fatal("invalid flags rewrote the file")
	}
}

func TestUpdateReplacesTitle(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	path := writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "## Context\n",
	})

	stdout, stderr, code := runPK(t, home, "update", "jobforge-00000001-ticket", "--title", "  Retry storm  ")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket\n" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	got := showTicket(t, home, "jobforge-00000001-ticket")
	if got.Title != "  Retry storm  " || got.Status != "open" || got.Body != "## Context\n" || got.CreatedAt != stamp {
		t.Fatalf("ticket = %+v", got)
	}

	before := string(mustRead(t, path))
	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000001-ticket", "--title", "  Retry storm  ")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket\n" {
		t.Fatalf("repeat stdout %q exit %d\n%s", stdout, code, stderr)
	}
	if string(mustRead(t, path)) != before {
		t.Fatal("repeating the title rewrote the file")
	}

	stdout, stderr, code = runPK(t, home, "--json", "update", "jobforge-00000001-ticket", "--title=")
	if code != 1 || stderr != "" {
		t.Fatalf("empty title exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "invalid" || !strings.Contains(env.Error.Message, "title") {
		t.Fatalf("error = %+v", env.Error)
	}
	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000001-ticket", "--title", "two\nlines")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "newline") {
		t.Fatalf("newline title exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	if string(mustRead(t, path)) != before {
		t.Fatal("invalid title rewrote the file")
	}

	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000001-ticket", "--title", "Completely different")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket\n" {
		t.Fatalf("renamed title stdout %q exit %d\n%s", stdout, code, stderr)
	}
	got = showTicket(t, home, "jobforge-00000001-ticket")
	if got.Title != "Completely different" || got.ID != "jobforge-00000001-ticket" || got.Path != "issues/jobforge/jobforge-00000001-ticket.md" {
		t.Fatalf("ticket = %+v", got)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateJSONIsTheShowObject(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: `Say "hello": now & <there>`, Status: "open",
		Priority: "high", Tags: []string{"queue", "retries"},
		CreatedAt: stamp, UpdatedAt: stamp, Body: "## Context\n",
	})
	stdout, stderr, code := runPK(t, home, "update", "--json", "jobforge-00000001-ticket", "--status", "closed", "--branch", "feat/retry")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	if strings.Contains(stdout, `\u0026`) || strings.Contains(stdout, `\u003c`) {
		t.Fatalf("json escaped html: %s", stdout)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stdout), &top); err != nil {
		t.Fatal(err)
	}
	if _, ok := top["error"]; ok {
		t.Fatalf("error present: %s", stdout)
	}
	var dataFields map[string]json.RawMessage
	if err := json.Unmarshal(top["data"], &dataFields); err != nil {
		t.Fatal(err)
	}
	if _, ok := dataFields["ticket"]; ok {
		t.Fatalf("update data nests the show object: %s", top["data"])
	}
	if _, ok := dataFields["id"]; !ok {
		t.Fatalf("update data is missing id: %s", top["data"])
	}
	order := []string{`"id"`, `"repo"`, `"title"`, `"status"`, `"priority"`, `"type"`, `"tags"`, `"branch"`, `"external_id"`, `"external_url"`, `"created_at"`, `"updated_at"`, `"body"`, `"path"`}
	blob := string(top["data"])
	prev := -1
	for _, key := range order {
		i := strings.Index(blob, key)
		if i < 0 || i <= prev {
			t.Fatalf("key %s out of order in %s", key, blob)
		}
		prev = i
	}
	shown, stderr, code := runPK(t, home, "--json", "show", "jobforge-00000001-ticket")
	if code != 0 || stderr != "" {
		t.Fatalf("show exit %d\n%s\n%s", code, shown, stderr)
	}
	var showTop map[string]json.RawMessage
	if err := json.Unmarshal([]byte(shown), &showTop); err != nil {
		t.Fatal(err)
	}
	var showData map[string]json.RawMessage
	if err := json.Unmarshal(showTop["data"], &showData); err != nil {
		t.Fatal(err)
	}
	if string(top["data"]) != string(showData["ticket"]) {
		t.Fatalf("update data\n%s\nshow ticket\n%s", top["data"], showData["ticket"])
	}
	got := showTicket(t, home, "jobforge-00000001-ticket")
	if got.Status != "closed" || got.Branch == nil || *got.Branch != "feat/retry" || got.ExternalID != nil || got.Path != "issues/jobforge/jobforge-00000001-ticket.md" {
		t.Fatalf("ticket = %+v", got)
	}
	if got.Priority == nil || *got.Priority != "high" || strings.Join(got.Tags, ",") != "queue,retries" {
		t.Fatalf("ticket = %+v", got)
	}
}

func TestUpdateFlagValueIsNotJSON(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "## Context\n",
	})

	stdout, stderr, code := runPK(t, home, "update", "jobforge-00000001-ticket", "--title", "--json")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket\n" {
		t.Fatalf("title stdout %q exit %d\n%s", stdout, code, stderr)
	}
	got := showTicket(t, home, "jobforge-00000001-ticket")
	if got.Title != "--json" {
		t.Fatalf("title = %q", got.Title)
	}

	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000001-ticket", "--append", "--json")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket\n" || strings.HasPrefix(stdout, "{") {
		t.Fatalf("append stdout %q exit %d\n%s", stdout, code, stderr)
	}
	got = showTicket(t, home, "jobforge-00000001-ticket")
	if got.Body != "## Context\n\n--json" {
		t.Fatalf("body = %q", got.Body)
	}

	stdout, stderr, code = runPK(t, home, "--json", "update", "jobforge-00000001-ticket", "--branch", "--json")
	if code != 0 || stderr != "" || !strings.HasPrefix(stdout, "{") {
		t.Fatalf("branch json stdout %q exit %d\n%s", stdout, code, stderr)
	}
	got = showTicket(t, home, "jobforge-00000001-ticket")
	if got.Branch == nil || *got.Branch != "--json" || got.Title != "--json" {
		t.Fatalf("branch %v title %q", got.Branch, got.Title)
	}
}

func TestUpdateReadsTheFileNotTheIndex(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	path := writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Old title", Status: "open",
		Priority: "high", Tags: []string{"queue"}, Branch: "feat/retry",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "old body\n",
	})
	if got := showTicket(t, home, "jobforge-00000001-ticket"); got.Title != "Old title" || got.Status != "open" {
		t.Fatalf("indexed ticket = %+v", got)
	}
	file := string(mustRead(t, path))
	file = strings.Replace(file, "Old title", "Hand title", 1)
	file = strings.Replace(file, "old body\n", "hand body\n", 1)
	if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runPK(t, home, "update", "jobforge-00000001-ticket", "--status", "in-progress")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket\n" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	title, status := indexedTitleStatus(t, home, "jobforge-00000001-ticket")
	if title != "Old title" || status != "in-progress" {
		t.Fatalf("index title %q status %q", title, status)
	}
	got := showTicket(t, home, "jobforge-00000001-ticket")
	if got.Title != "Old title" || got.Status != "in-progress" || got.Body != "old body\n" {
		t.Fatalf("ticket = %+v", got)
	}
	if got.Priority == nil || *got.Priority != "high" || strings.Join(got.Tags, ",") != "queue" || got.Branch == nil || *got.Branch != "feat/retry" {
		t.Fatalf("update dropped fields: %+v", got)
	}
	repos := readRepos(t, mustRead(t, filepath.Join(home, "repos.toml")))
	if len(repos) != 1 {
		t.Fatalf("repos = %+v", repos)
	}
	assertMode(t, path, 0o600)
}

func TestUpdateIndexFailureLeavesTheWrittenFile(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	path := writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "## Context\n",
	})
	if err := os.Mkdir(filepath.Join(home, "index.sqlite"), 0o700); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runPK(t, home, "update", "jobforge-00000001-ticket", "--status", "closed")
	if code != 1 || stdout != "" || stderr == "" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	if !strings.Contains(stderr, "jobforge-00000001-ticket") {
		t.Errorf("stderr = %q, want jobforge-00000001-ticket", stderr)
	}
	assertCreateAndUpdateOps(t, home, "jobforge-00000001-ticket")
	values := frontmatterValues(t, mustRead(t, path))
	if values["status"] != "closed" || values["title"] != "Retry storm" {
		t.Fatalf("frontmatter = %#v", values)
	}

	t.Run("json", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		addJobforge(t, home)
		path := writeTicket(t, home, ticketDoc{
			ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Retry storm", Status: "open",
			CreatedAt: stamp, UpdatedAt: stamp, Body: "## Context\n",
		})
		if err := os.Mkdir(filepath.Join(home, "index.sqlite"), 0o700); err != nil {
			t.Fatal(err)
		}
		stdout, stderr, code := runPK(t, home, "--json", "update", "jobforge-00000001-ticket", "--status", "closed")
		if code != 1 || stderr != "" {
			t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
		}
		env := decodeEnv(t, stdout)
		if env.OK || env.Error == nil || env.Error.Code == "" {
			t.Fatalf("error = %+v", env.Error)
		}
		if !strings.Contains(env.Error.Message, "jobforge-00000001-ticket") {
			t.Errorf("error = %+v, want jobforge-00000001-ticket", env.Error)
		}
		assertCreateAndUpdateOps(t, home, "jobforge-00000001-ticket")
		values := frontmatterValues(t, mustRead(t, path))
		if values["status"] != "closed" || values["title"] != "Retry storm" {
			t.Fatalf("frontmatter = %#v", values)
		}
	})
}

func assertCreateAndUpdateOps(t *testing.T, home, id string) {
	t.Helper()
	text := string(mustRead(t, filepath.Join(home, "ops.jsonl")))
	var creates, updates int
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		var op struct {
			Kind string `json:"op"`
			ID   string `json:"id"`
		}
		if err := json.Unmarshal([]byte(line), &op); err != nil {
			t.Fatalf("op %q: %v", line, err)
		}
		if op.ID != id {
			t.Errorf("op id = %s, want %s", op.ID, id)
		}
		switch op.Kind {
		case "create":
			creates++
		case "update":
			updates++
		default:
			t.Errorf("op = %s, want create or update", op.Kind)
		}
	}
	if creates != 1 || updates != 1 {
		t.Errorf("create = %d update = %d, want 1 and 1\n%s", creates, updates, text)
	}
}

func TestUpdateRejectsInvalidFields(t *testing.T) {
	t.Run("id", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		stdout, stderr, code := runPK(t, home, "--json", "update", "nope", "--status", "open")
		if code != 1 || stderr != "" {
			t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
		}
		env := decodeEnv(t, stdout)
		if env.Error == nil || env.Error.Code != "invalid" || !strings.Contains(env.Error.Message, "nope") {
			t.Fatalf("error = %+v", env.Error)
		}
		if _, err := os.Stat(home); !os.IsNotExist(err) {
			t.Fatalf("invalid id created PARKWAY_HOME: %v", err)
		}
	})

	t.Run("status branch and partial apply", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		addJobforge(t, home)
		path := writeTicket(t, home, ticketDoc{
			ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Retry storm", Status: "open",
			CreatedAt: stamp, UpdatedAt: stamp, Body: "## Context\n",
		})
		before := string(mustRead(t, path))
		cases := [][]string{
			{"update", "jobforge-00000001-ticket", "--status", "parked"},
			{"update", "jobforge-00000001-ticket", "--status", "Open"},
			{"update", "jobforge-00000001-ticket", "--status="},
			{"update", "jobforge-00000001-ticket", "--branch", "feat\nretry"},
			{"update", "jobforge-00000001-ticket", "--status", "closed", "--nope"},
			{"update", "jobforge-00000001-ticket", "--status", "closed", "--append="},
		}
		for _, args := range cases {
			t.Run(strings.Join(args, " "), func(t *testing.T) {
				stdout, stderr, code := runPK(t, home, args...)
				if code == 0 || stdout != "" {
					t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
				}
				if strings.Contains(stderr, "commands:") && strings.Contains(args[len(args)-1], "parked") {
					t.Fatalf("invalid status printed usage:\n%s", stderr)
				}
				if string(mustRead(t, path)) != before {
					t.Fatal("invalid update rewrote the file")
				}
			})
		}
		got := showTicket(t, home, "jobforge-00000001-ticket")
		if got.Status != "open" || got.UpdatedAt != stamp {
			t.Fatalf("ticket = %+v", got)
		}
	})

	t.Run("unlogged file", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		addJobforge(t, home)
		const raw = "---\nid: jobforge-1\nrepo: jobforge\ntitle: T\nstatus: open\ncreated_at: " + stamp + "\nupdated_at: " + stamp + "\n---\n\nbody\n"
		plant(t, home, "issues/jobforge/jobforge-00000001-ticket.md", raw)
		stdout, stderr, code := runPK(t, home, "--json", "update", "jobforge-00000001-ticket", "--status", "closed")
		if code != 1 || stderr != "" {
			t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
		}
		env := decodeEnv(t, stdout)
		if env.Error == nil || env.Error.Code != "not_found" || !strings.Contains(env.Error.Message, "jobforge-00000001-ticket") {
			t.Fatalf("error = %+v", env.Error)
		}
		if string(mustRead(t, filepath.Join(home, "issues", "jobforge", "jobforge-00000001-ticket.md"))) != raw {
			t.Fatal("update rewrote the unlogged file")
		}
		if _, err := os.Stat(filepath.Join(home, "ops.jsonl")); !os.IsNotExist(err) {
			t.Fatalf("update appended an op: %v", err)
		}
	})
}

func TestUpdateStatusLeavesOtherFields(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Retry storm", Status: "open",
		Priority: "critical", Tags: []string{"queue"}, Branch: "feat/retry",
		ExternalID: "JF-1", ExternalURL: "https://example.invalid/JF-1",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "## Context\n",
	})
	for _, status := range []string{"closed", "in-progress", "completed", "open"} {
		stdout, stderr, code := runPK(t, home, "update", "jobforge-00000001-ticket", "--status", status)
		if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket\n" {
			t.Fatalf("%s stdout %q exit %d\n%s", status, stdout, code, stderr)
		}
		got := showTicket(t, home, "jobforge-00000001-ticket")
		if got.Status != status || got.Priority == nil || *got.Priority != "critical" || strings.Join(got.Tags, ",") != "queue" {
			t.Fatalf("after %s: %+v", status, got)
		}
		if got.Branch == nil || *got.Branch != "feat/retry" || got.ExternalID == nil || *got.ExternalID != "JF-1" || got.ExternalURL == nil || *got.ExternalURL != "https://example.invalid/JF-1" {
			t.Fatalf("after %s fields: %+v", status, got)
		}
		if got.Body != "## Context\n" || got.CreatedAt != stamp {
			t.Fatalf("after %s body: %+v", status, got)
		}
	}
}

func TestUpdateClearsOptionalFieldsAndKeepsTagCase(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	path := writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Retry storm", Status: "open",
		Tags: []string{"queue"}, Branch: "feat/retry",
		ExternalID: "JF-1", ExternalURL: "https://example.invalid/JF-1",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "## Context\n",
	})
	before := string(mustRead(t, path))
	stdout, stderr, code := runPK(t, home, "update", "jobforge-00000001-ticket", "--remove-tag", "Queue", "--priority=")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket\n" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	if string(mustRead(t, path)) != before {
		t.Fatal("case-different tag and empty priority rewrote the file")
	}
	if _, stderr, code := runPK(t, home, "tag", "create", "jobforge", "Queue"); code != 0 {
		t.Fatalf("tag create exit %d\n%s", code, stderr)
	}

	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000001-ticket", "--add-tag", "Queue", "--remove-tag", "queue")
	if code != 0 || stderr != "" {
		t.Fatalf("case add exit %d\n%s", code, stderr)
	}
	got := showTicket(t, home, "jobforge-00000001-ticket")
	if strings.Join(got.Tags, ",") != "Queue" {
		t.Fatalf("tags = %v", got.Tags)
	}

	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000001-ticket", "--remove-tag", "Queue", "--priority", "", "--branch", "", "--external-id", "", "--external-url", "")
	if code != 0 || stderr != "" {
		t.Fatalf("clear exit %d\n%s", code, stderr)
	}
	got = showTicket(t, home, "jobforge-00000001-ticket")
	if len(got.Tags) != 0 || got.Priority != nil || got.Branch != nil || got.ExternalID != nil || got.ExternalURL != nil || got.Status != "open" {
		t.Fatalf("cleared = %+v", got)
	}
	text := string(mustRead(t, path))
	for _, absent := range []string{"priority:", "tags:", "branch:", "external_id:", "external_url:"} {
		if strings.Contains(text, absent) {
			t.Fatalf("file contains %s\n%s", absent, text)
		}
	}

	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000001-ticket", "--append", "one", "--append", "two", "--status", "closed")
	if code != 0 || stderr != "" {
		t.Fatalf("append+status exit %d\n%s", code, stderr)
	}
	got = showTicket(t, home, "jobforge-00000001-ticket")
	if got.Status != "closed" || got.Body != "## Context\n\none\n\ntwo" {
		t.Fatalf("body %q status %s", got.Body, got.Status)
	}

	stdout, stderr, code = runPK(t, home, "update", "jobforge-00000001-ticket", "--external-id", "JF\n123")
	if code != 0 || stderr != "" {
		t.Fatalf("external newline exit %d\n%s", code, stderr)
	}
	got = showTicket(t, home, "jobforge-00000001-ticket")
	if got.ExternalID == nil || *got.ExternalID != "JF\n123" || got.Status != "closed" {
		t.Fatalf("external = %v status %s", got.ExternalID, got.Status)
	}
}

type shownTicket struct {
	ID          string   `json:"id"`
	Repo        string   `json:"repo"`
	Title       string   `json:"title"`
	Status      string   `json:"status"`
	Priority    *string  `json:"priority"`
	Tags        []string `json:"tags"`
	Branch      *string  `json:"branch"`
	ExternalID  *string  `json:"external_id"`
	ExternalURL *string  `json:"external_url"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
	Body        string   `json:"body"`
	Path        string   `json:"path"`
}

func indexedTitleStatus(t *testing.T, home, id string) (string, string) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(home, "index.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var title, status string
	if err := db.QueryRow(`SELECT title, status FROM tickets WHERE id = ?`, id).Scan(&title, &status); err != nil {
		t.Fatalf("index row %s: %v", id, err)
	}
	return title, status
}

func showTicket(t *testing.T, home, id string) shownTicket {
	t.Helper()
	stdout, stderr, code := runPK(t, home, "--json", "show", id)
	if code != 0 || stderr != "" {
		t.Fatalf("show %s: exit %d\n%s\n%s", id, code, stdout, stderr)
	}
	var env struct {
		OK       bool     `json:"ok"`
		Warnings []string `json:"warnings"`
		Data     struct {
			Ticket shownTicket `json:"ticket"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatal(err)
	}
	if !env.OK || len(env.Warnings) != 0 {
		t.Fatalf("show envelope ok=%v warnings=%#v", env.OK, env.Warnings)
	}
	return env.Data.Ticket
}

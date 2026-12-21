package cli_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateTypeAppendsAnOp(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	id := newOpenTicket(t, home, "Retry storm")
	before := string(mustRead(t, filepath.Join(home, "ops.jsonl")))

	stdout, stderr, code := runPK(t, home, "update", id, "--type", "Feat")
	if code != 0 || stderr != "" || stdout != id+"\n" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	logText := string(mustRead(t, filepath.Join(home, "ops.jsonl")))
	if !strings.HasPrefix(logText, before) {
		t.Fatalf("ops.jsonl = %s, want the create op kept", logText)
	}
	appended := strings.TrimPrefix(logText, before)
	var updates int
	for _, line := range strings.Split(strings.TrimRight(appended, "\n"), "\n") {
		var op struct {
			Kind    string `json:"op"`
			Changes []struct {
				Field string `json:"field"`
				Value string `json:"value"`
			} `json:"changes"`
		}
		if err := json.Unmarshal([]byte(line), &op); err != nil {
			t.Fatalf("op %q: %v", line, err)
		}
		updates++
		if op.Kind != "update" || len(op.Changes) != 1 || op.Changes[0].Field != "type" || op.Changes[0].Value != "feat" {
			t.Fatalf("op = %+v", op)
		}
	}
	if updates != 1 {
		t.Fatalf("update ops = %d, want 1\n%s", updates, appended)
	}
	got := showType(t, home, id)
	if got == nil || *got != "feat" {
		t.Fatalf("type = %v, want feat", got)
	}
	keys, _ := splitFrontmatter(t, mustRead(t, filepath.Join(home, "issues", "jobforge", id+".md")))
	if strings.Join(keys, ",") != "id,repo,title,status,type,created_at,updated_at" {
		t.Fatalf("keys = %v", keys)
	}

	again := logText
	stdout, stderr, code = runPK(t, home, "update", id, "--type", "feat")
	if code != 0 || stderr != "" || stdout != id+"\n" {
		t.Fatalf("repeat stdout %q exit %d\n%s", stdout, code, stderr)
	}
	if got := string(mustRead(t, filepath.Join(home, "ops.jsonl"))); got != again {
		t.Fatalf("ops.jsonl changed on a repeat type:\n%s", got)
	}
}

func TestUpdateTypeRejectsAnInvalidNoun(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	id := newOpenTicket(t, home, "Retry storm")
	if _, stderr, code := runPK(t, home, "update", id, "--type", "fix"); code != 0 {
		t.Fatalf("set fix: exit %d\n%s", code, stderr)
	}
	logText := string(mustRead(t, filepath.Join(home, "ops.jsonl")))

	stdout, stderr, code := runPK(t, home, "--json", "update", id, "--type", "feature")
	if code != 1 || stderr != "" {
		t.Fatalf("invalid exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "invalid" || !strings.Contains(env.Error.Message, "feature") {
		t.Fatalf("error = %+v", env.Error)
	}
	if got := string(mustRead(t, filepath.Join(home, "ops.jsonl"))); got != logText {
		t.Fatalf("invalid type wrote the log:\n%s", got)
	}
	if got := showType(t, home, id); got == nil || *got != "fix" {
		t.Fatalf("type after reject = %v", got)
	}
}

func TestUpdateTypeReplacesTheStoredNoun(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	id := newOpenTicket(t, home, "Retry storm")
	if _, stderr, code := runPK(t, home, "update", id, "--type", "fix"); code != 0 {
		t.Fatalf("set fix: exit %d\n%s", code, stderr)
	}

	stdout, stderr, code := runPK(t, home, "update", id, "--type", "fix", "--type", "docs")
	if code != 0 || stderr != "" || stdout != id+"\n" {
		t.Fatalf("replace stdout %q exit %d\n%s", stdout, code, stderr)
	}
	if got := showType(t, home, id); got == nil || *got != "docs" {
		t.Fatalf("type after replace = %v", got)
	}
	replaced := string(mustRead(t, filepath.Join(home, "ops.jsonl")))
	if !strings.Contains(replaced, `"field":"type","value":"fix"`) || !strings.Contains(replaced, `"field":"type","value":"docs"`) {
		t.Fatalf("ops.jsonl = %s", replaced)
	}

	stdout, stderr, code = runPK(t, home, "update", id, "--status", "completed")
	if code != 0 || stderr != "" {
		t.Fatalf("status exit %d\n%s", code, stderr)
	}
	if got := showType(t, home, id); got == nil || *got != "docs" {
		t.Fatalf("type after status = %v", got)
	}
}

func TestUpdateTypeClears(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	id := newOpenTicket(t, home, "Retry storm")
	if _, stderr, code := runPK(t, home, "update", id, "--type", "docs"); code != 0 {
		t.Fatalf("set docs: exit %d\n%s", code, stderr)
	}

	beforeClear := string(mustRead(t, filepath.Join(home, "ops.jsonl")))
	stdout, stderr, code := runPK(t, home, "update", id, "--type=")
	if code != 0 || stderr != "" || stdout != id+"\n" {
		t.Fatalf("clear stdout %q exit %d\n%s", stdout, code, stderr)
	}
	if got := showType(t, home, id); got != nil {
		t.Fatalf("type after clear = %v", got)
	}
	cleared := string(mustRead(t, filepath.Join(home, "ops.jsonl")))
	if !strings.HasPrefix(cleared, beforeClear) || !strings.Contains(strings.TrimPrefix(cleared, beforeClear), `"field":"type","value":""`) {
		t.Fatalf("clear op = %s", strings.TrimPrefix(cleared, beforeClear))
	}
	keys, _ := splitFrontmatter(t, mustRead(t, filepath.Join(home, "issues", "jobforge", id+".md")))
	for _, key := range keys {
		if key == "type" {
			t.Fatalf("cleared file still has type: %v", keys)
		}
	}

	stdout, stderr, code = runPK(t, home, "update", id, "--type=")
	if code != 0 || stderr != "" {
		t.Fatalf("second clear exit %d\n%s", code, stderr)
	}
	if got := string(mustRead(t, filepath.Join(home, "ops.jsonl"))); got != cleared {
		t.Fatalf("clearing an unset type wrote the log")
	}
}

func TestListFiltersType(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	fixID := newOpenTicket(t, home, "Retry storm")
	plainID := newOpenTicket(t, home, "Write the notes")
	for _, tag := range []string{"queue", "fix"} {
		if _, stderr, code := runPK(t, home, "tag", "create", "jobforge", tag); code != 0 {
			t.Fatalf("tag create %s: exit %d\n%s", tag, code, stderr)
		}
	}
	if _, stderr, code := runPK(t, home, "update", fixID, "--type", "fix", "--add-tag", "queue"); code != 0 {
		t.Fatalf("set fix: exit %d\n%s", code, stderr)
	}
	if _, stderr, code := runPK(t, home, "update", plainID, "--add-tag", "fix"); code != 0 {
		t.Fatalf("tag fix: exit %d\n%s", code, stderr)
	}

	stdout, stderr, code := runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" {
		t.Fatalf("list exit %d\n%s", code, stderr)
	}
	if !strings.Contains(stdout, fixID+strings.Repeat(" ", len(plainID)-len(fixID))+"  open  -  fix  Retry storm\n") {
		t.Fatalf("list = %q", stdout)
	}
	if !strings.Contains(stdout, plainID+"  open  -  -    Write the notes\n") {
		t.Fatalf("list = %q", stdout)
	}

	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--type", "FIX")
	if code != 0 || stderr != "" || stdout != fixID+"  open  -  fix  Retry storm\n" {
		t.Fatalf("filter stdout %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--tag", "fix")
	if code != 0 || stderr != "" || !strings.Contains(stdout, plainID) || strings.Contains(stdout, fixID) {
		t.Fatalf("tag filter stdout %q exit %d\n%s", stdout, code, stderr)
	}

	stdout, stderr, code = runPK(t, home, "--json", "list", "jobforge", "--type=")
	if code != 1 || stderr != "" {
		t.Fatalf("empty filter exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "invalid" {
		t.Fatalf("error = %+v", env.Error)
	}
}

func TestSearchFiltersTypeAndIgnoresItInTheQuery(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	id := newOpenTicket(t, home, "Retry storm")
	if _, stderr, code := runPK(t, home, "update", id, "--type", "perf"); code != 0 {
		t.Fatalf("set perf: exit %d\n%s", code, stderr)
	}

	stdout, stderr, code := runPK(t, home, "search", "perf")
	if code != 0 || stderr != "" || stdout != "" {
		t.Fatalf("text search stdout %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "search", "storm", "--type", "PERF")
	if code != 0 || stderr != "" || stdout != id+"  open  -  perf  Retry storm\n" {
		t.Fatalf("typed search stdout %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "search", "storm", "--type", "fix")
	if code != 0 || stderr != "" || stdout != "" {
		t.Fatalf("other type stdout %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "--json", "search", "storm", "--type=")
	if code != 1 || stderr != "" {
		t.Fatalf("empty search type exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "invalid" {
		t.Fatalf("error = %+v", env.Error)
	}
}

func TestPromoteIncludesType(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	id := newOpenTicket(t, home, "Retry storm")
	stdout, stderr, code := runPK(t, home, "--json", "promote", id)
	if code != 0 || stderr != "" || !strings.Contains(stdout, `"type":null`) {
		t.Fatalf("unset promote exit %d\n%s\n%s", code, stdout, stderr)
	}
	if _, stderr, code := runPK(t, home, "update", id, "--type", "docs"); code != 0 {
		t.Fatalf("set docs: exit %d\n%s", code, stderr)
	}
	before := mustRead(t, filepath.Join(home, "issues", "jobforge", id+".md"))
	stdout, stderr, code = runPK(t, home, "--json", "promote", id)
	if code != 0 || stderr != "" || !strings.Contains(stdout, `"type":"docs"`) {
		t.Fatalf("promote exit %d\n%s\n%s", code, stdout, stderr)
	}
	after := mustRead(t, filepath.Join(home, "issues", "jobforge", id+".md"))
	if string(before) != string(after) {
		t.Fatal("promote rewrote the ticket file")
	}
}

func TestNewTicketOmitsType(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	id := newOpenTicket(t, home, "Retry storm")
	if got := showType(t, home, id); got != nil {
		t.Fatalf("new type = %v", got)
	}
	keys, _ := splitFrontmatter(t, mustRead(t, filepath.Join(home, "issues", "jobforge", id+".md")))
	for _, key := range keys {
		if key == "type" {
			t.Fatalf("new file has type: %v", keys)
		}
	}
	logText := string(mustRead(t, filepath.Join(home, "ops.jsonl")))
	if strings.Contains(logText, `"type"`) {
		t.Fatalf("create op mentions type:\n%s", logText)
	}
}

func newOpenTicket(t *testing.T, home, title string) string {
	t.Helper()
	outsideCheckout(t)
	stdout, stderr, code := runPK(t, home, "new", "jobforge", title)
	if code != 0 || stderr != "" {
		t.Fatalf("new %q: exit %d\nstdout %q\nstderr %s", title, code, stdout, stderr)
	}
	return strings.TrimSpace(stdout)
}

func showType(t *testing.T, home, id string) *string {
	t.Helper()
	stdout, stderr, code := runPK(t, home, "--json", "show", id)
	if code != 0 || stderr != "" {
		t.Fatalf("show %s: exit %d\n%s\n%s", id, code, stdout, stderr)
	}
	var env struct {
		Data struct {
			Ticket struct {
				Type *string `json:"type"`
			} `json:"ticket"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatal(err)
	}
	return env.Data.Ticket.Type
}

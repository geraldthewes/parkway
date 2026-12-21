package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/geraldthewes/parkway/internal/cli"
)

func TestRepoInfoEmptyRepoJSON(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)

	stdout, stderr, code := runPK(t, home, "--json", "repo", "info", "jobforge")
	if code != 0 {
		t.Fatalf("exit = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}

	got := decodeRepoInfo(t, stdout)
	absHome := absPath(t, home)
	if got.ID != "jobforge" || got.GitURL != jobforgeURL {
		t.Fatalf("repo = %+v", got)
	}
	if got.Home != absHome {
		t.Fatalf("home = %q, want %q", got.Home, absHome)
	}
	wantDir := filepath.Join(absHome, "issues", "jobforge")
	if got.TicketsDir != wantDir {
		t.Fatalf("tickets_dir = %q, want %q", got.TicketsDir, wantDir)
	}
	if got.Open != 0 || got.InProgress != 0 || got.Completed != 0 || got.Closed != 0 {
		t.Fatalf("counts = %+v", got)
	}
	if got.Tags == nil || len(got.Tags) != 0 {
		t.Fatalf("tags = %#v, want empty array", got.Tags)
	}
	if _, err := os.Stat(wantDir); !os.IsNotExist(err) {
		t.Fatalf("empty repo created %s: %v", wantDir, err)
	}
	assertRepoInfoKeyOrder(t, stdout)
}

func TestRepoInfoHumanEmptyTags(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	absHome := absPath(t, home)

	stdout, stderr, code := runPK(t, home, "repo", "info", "jobforge")
	want := "id: jobforge\n" +
		"git_url: " + jobforgeURL + "\n" +
		"home: " + absHome + "\n" +
		"tickets_dir: " + filepath.Join(absHome, "issues", "jobforge") + "\n" +
		"open: 0\n" +
		"in_progress: 0\n" +
		"completed: 0\n" +
		"closed: 0\n" +
		"tags: ~\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Fatalf("stdout = %q exit %d\nstderr %q\nwant %q", stdout, code, stderr, want)
	}
}

func TestRepoInfoCountsTagsAndRewritesHandEdit(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	if _, stderr, code := runPK(t, home, "tag", "create", "jobforge", "retries"); code != 0 {
		t.Fatalf("tag retries: %d\n%s", code, stderr)
	}
	if _, stderr, code := runPK(t, home, "tag", "create", "jobforge", "queue"); code != 0 {
		t.Fatalf("tag queue: %d\n%s", code, stderr)
	}

	openOut, stderr, code := runPK(t, home, "new", "jobforge", "Open ticket")
	if code != 0 || stderr != "" {
		t.Fatalf("new open: %d\n%s", code, stderr)
	}
	openID := printedID(t, openOut, "open-ticket")
	progressOut, stderr, code := runPK(t, home, "new", "jobforge", "Progress ticket")
	if code != 0 || stderr != "" {
		t.Fatalf("new progress: %d\n%s", code, stderr)
	}
	progressID := printedID(t, progressOut, "progress-ticket")
	doneOut, stderr, code := runPK(t, home, "new", "jobforge", "Done ticket")
	if code != 0 || stderr != "" {
		t.Fatalf("new done: %d\n%s", code, stderr)
	}
	doneID := printedID(t, doneOut, "done-ticket")
	closedOut, stderr, code := runPK(t, home, "new", "jobforge", "Closed ticket")
	if code != 0 || stderr != "" {
		t.Fatalf("new closed: %d\n%s", code, stderr)
	}
	closedID := printedID(t, closedOut, "closed-ticket")

	if _, stderr, code := runPK(t, home, "update", progressID, "--status", "in-progress"); code != 0 {
		t.Fatalf("progress: %d\n%s", code, stderr)
	}
	if _, stderr, code := runPK(t, home, "update", doneID, "--status", "completed"); code != 0 {
		t.Fatalf("completed: %d\n%s", code, stderr)
	}
	if _, stderr, code := runPK(t, home, "update", closedID, "--status", "closed"); code != 0 {
		t.Fatalf("closed: %d\n%s", code, stderr)
	}
	if _, stderr, code := runPK(t, home, "update", openID, "--add-tag", "queue"); code != 0 {
		t.Fatalf("add tag: %d\n%s", code, stderr)
	}

	path := ticketFile(home, openID)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("hand edit\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(ticketFile(home, closedID)); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runPK(t, home, "--json", "repo", "info", "jobforge")
	if code != 0 || stderr != "" {
		t.Fatalf("info: exit %d\nstdout %s\nstderr %s", code, stdout, stderr)
	}
	got := decodeRepoInfo(t, stdout)
	if got.Open != 1 || got.InProgress != 1 || got.Completed != 1 || got.Closed != 1 {
		t.Fatalf("counts = %+v", got)
	}
	if strings.Join(got.Tags, ",") != "queue,retries" {
		t.Fatalf("tags = %v", got.Tags)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("hand edit kept:\n%s", after)
	}
	if _, err := os.Stat(ticketFile(home, closedID)); err != nil {
		t.Fatalf("deleted ticket file not rewritten: %v", err)
	}

	human, stderr, code := runPK(t, home, "repo", "info", "jobforge")
	if code != 0 || stderr != "" {
		t.Fatalf("human: exit %d\n%s", code, stderr)
	}
	if !strings.HasSuffix(human, "tags: queue retries\n") {
		t.Fatalf("human tags line:\n%s", human)
	}
}

func TestRepoInfoUnknownRepoDoesNotCreateHome(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	stdout, stderr, code := runPK(t, home, "repo", "info", "missing")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "missing") {
		t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("unknown repo created PARKWAY_HOME: %v", err)
	}

	stdout, stderr, code = runPK(t, home, "--json", "repo", "info", "job-forge")
	if code != 1 || stderr != "" {
		t.Fatalf("json exit %d stderr %q", code, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "not_found" || !strings.Contains(env.Error.Message, "job-forge") {
		t.Fatalf("error = %+v", env.Error)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("invalid spelling created PARKWAY_HOME: %v", err)
	}
}

func TestRepoInfoUsage(t *testing.T) {
	home := t.TempDir()
	cases := [][]string{
		{"repo", "info"},
		{"repo", "info", "jobforge", "extra"},
		{"repo", "info", "--wat", "jobforge"},
	}
	for _, args := range cases {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			stdout, stderr, code := runPK(t, home, args...)
			if code != 2 || stdout != "" || stderr == "" {
				t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
			}
		})
	}
}

func TestRepoInfoStrayFileIsParse(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	created, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm")
	if code != 0 || stderr != "" {
		t.Fatalf("new: %d\n%s", code, stderr)
	}
	id := printedID(t, created, "retry-storm")
	path := ticketFile(home, id)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("hand edit\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	plant(t, home, "issues/jobforge/notes.md", "stray\n")

	stdout, stderr, code := runPK(t, home, "--json", "repo", "info", "jobforge")
	if code != 1 || stderr != "" {
		t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, "issues/jobforge/notes.md") {
		t.Fatalf("error = %+v", env.Error)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != "hand edit\n" {
		t.Fatalf("stray parse rewrote ticket:\n%s\nbefore log bytes were %d", after, len(before))
	}
}

func TestRepoInfoIgnoresOtherRepoStray(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	plant(t, home, "issues/stray/stray-0001.md", "not a ticket\n")
	stdout, stderr, code := runPK(t, home, "--json", "repo", "info", "jobforge")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
	}
}

func TestRepoInfoIssuesPathNotDirectoryIsParse(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	if err := os.MkdirAll(filepath.Join(home, "issues"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "issues", "jobforge"), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runPK(t, home, "--json", "repo", "info", "jobforge")
	if code != 1 || stderr != "" {
		t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, "issues/jobforge") {
		t.Fatalf("error = %+v", env.Error)
	}
}

func TestRepoInfoRelativeHomeIsAbsolute(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	home := "parkway"
	addJobforge(t, home)
	stdout, stderr, code := runPK(t, home, "--json", "repo", "info", "jobforge")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
	}
	got := decodeRepoInfo(t, stdout)
	absHome := absPath(t, home)
	if got.Home != absHome || got.TicketsDir != filepath.Join(absHome, "issues", "jobforge") {
		t.Fatalf("paths = %+v, want home %q", got, absHome)
	}
	if !filepath.IsAbs(got.Home) || !filepath.IsAbs(got.TicketsDir) {
		t.Fatalf("paths not absolute: %+v", got)
	}
}

func TestRepoInfoTakesAdvisoryLock(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	lockPath := filepath.Join(home, "parkway.lock")
	f, err := os.OpenFile(lockPath, os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	released := false
	release := func() {
		if !released {
			syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			released = true
		}
	}
	defer release()

	done := make(chan int, 1)
	go func() {
		var stdout, stderr strings.Builder
		code := cli.Run([]string{"repo", "info", "jobforge"}, []string{"PARKWAY_HOME=" + home}, &stdout, &stderr)
		done <- code
	}()
	select {
	case code := <-done:
		t.Fatalf("repo info finished while lock held, exit %d", code)
	case <-time.After(200 * time.Millisecond):
	}
	release()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit = %d, want 0", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("repo info stayed blocked after unlock")
	}
}

type repoInfoJSON struct {
	ID         string   `json:"id"`
	GitURL     string   `json:"git_url"`
	Home       string   `json:"home"`
	TicketsDir string   `json:"tickets_dir"`
	Open       int      `json:"open"`
	InProgress int      `json:"in_progress"`
	Completed  int      `json:"completed"`
	Closed     int      `json:"closed"`
	Tags       []string `json:"tags"`
}

func decodeRepoInfo(t *testing.T, stdout string) repoInfoJSON {
	t.Helper()
	var env struct {
		OK   bool `json:"ok"`
		Data struct {
			Repo repoInfoJSON `json:"repo"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatalf("unmarshal %q: %v", stdout, err)
	}
	if !env.OK {
		t.Fatalf("ok = false: %s", stdout)
	}
	return env.Data.Repo
}

func absPath(t *testing.T, path string) string {
	t.Helper()
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(abs)
}

func assertRepoInfoKeyOrder(t *testing.T, stdout string) {
	t.Helper()
	keys := []string{`"id"`, `"git_url"`, `"home"`, `"tickets_dir"`, `"open"`, `"in_progress"`, `"completed"`, `"closed"`, `"tags"`}
	at := 0
	for _, key := range keys {
		i := strings.Index(stdout[at:], key)
		if i < 0 {
			t.Fatalf("missing %s after offset %d in %s", key, at, stdout)
		}
		at += i + len(key)
	}
}

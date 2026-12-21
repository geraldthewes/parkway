package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/geraldthewes/parkway/internal/cli"
)

const (
	jobforgeURL = "git@github.com:org/jobforge.git"
	builtinBody = "## Context\n\n## Technical Details & Observations\n\n## Tracker Promotion Draft\n"
)

var stampPattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)

// TestPKNewHelper is re-exec'd as a child process. PARKWAY_HELPER=new runs one pk command and exits.
func TestPKNewHelper(t *testing.T) {
	if os.Getenv("PARKWAY_HELPER") != "new" {
		return
	}
	os.Exit(cli.Run(argsAfterDash(os.Args), os.Environ(), os.Stdout, os.Stderr))
}

func TestNewUnknownRepoIsNotFound(t *testing.T) {
	outsideCheckout(t)

	t.Run("missing home", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		stdout, stderr, code := runPK(t, home, "--json", "new", "jobforge", "Retry storm")
		if code != 1 {
			t.Fatalf("exit = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
		if stderr != "" {
			t.Fatalf("stderr = %q", stderr)
		}
		env := decodeEnv(t, stdout)
		if env.Error == nil || env.Error.Code != "not_found" || !strings.Contains(env.Error.Message, "jobforge") {
			t.Fatalf("error = %+v", env.Error)
		}
		if _, err := os.Stat(home); !os.IsNotExist(err) {
			t.Fatalf("missing repo created PARKWAY_HOME: %v", err)
		}
	})

	t.Run("other repo", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		if _, stderr, code := runPK(t, home, "repo", "add", "other", "--git-url", "https://github.com/org/other.git"); code != 0 {
			t.Fatalf("repo add: %d\n%s", code, stderr)
		}
		before := mustRead(t, filepath.Join(home, "repos.toml"))
		stdout, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm")
		if code != 1 {
			t.Fatalf("exit = %d, want 1\nstderr:\n%s", code, stderr)
		}
		if stdout != "" {
			t.Fatalf("stdout = %q", stdout)
		}
		if !strings.Contains(stderr, "jobforge") {
			t.Fatalf("stderr = %q", stderr)
		}
		stdout, stderr, code = runPK(t, home, "--json", "new", "jobforge", "Retry storm")
		if code != 1 || stderr != "" {
			t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
		}
		env := decodeEnv(t, stdout)
		if env.Error == nil || env.Error.Code != "not_found" {
			t.Fatalf("error = %+v", env.Error)
		}
		after := mustRead(t, filepath.Join(home, "repos.toml"))
		if !bytes.Equal(before, after) {
			t.Fatalf("repos.toml changed:\n%s", after)
		}
		if _, err := os.Stat(filepath.Join(home, "issues")); !os.IsNotExist(err) {
			t.Fatalf("issues created: %v", err)
		}
	})
}

func TestNewRejectsEmptyOrMultilineTitle(t *testing.T) {
	cases := []struct {
		name  string
		title string
		want  string
	}{
		{name: "empty", title: "", want: "empty"},
		{name: "whitespaceOnly", title: "   \t", want: "empty"},
		{name: "newline", title: "\n", want: "newline"},
		{name: "multiline", title: "bad\ntitle", want: "newline"},
		{name: "carriageReturn", title: "  has\rnewline", want: "newline"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "parkway")
			outsideCheckout(t)
			addJobforge(t, home)
			before := mustRead(t, filepath.Join(home, "repos.toml"))

			stdout, stderr, code := runPK(t, home, "--json", "new", "jobforge", tc.title)
			if code != 1 {
				t.Fatalf("exit = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
			}
			env := decodeEnv(t, stdout)
			if env.Error == nil || env.Error.Code != "invalid" || !strings.Contains(env.Error.Message, tc.want) {
				t.Fatalf("error = %+v", env.Error)
			}
			after := mustRead(t, filepath.Join(home, "repos.toml"))
			if !bytes.Equal(before, after) {
				t.Fatalf("repos.toml changed:\n%s", after)
			}
			if _, err := os.Stat(filepath.Join(home, "issues")); !os.IsNotExist(err) {
				t.Fatalf("issues created for invalid title: %v", err)
			}
		})
	}
}

func TestFailedTicketWriteLeavesNoTicket(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	before := mustRead(t, filepath.Join(home, "repos.toml"))
	if err := os.WriteFile(filepath.Join(home, "issues"), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runPK(t, home, "--json", "new", "jobforge", "Retry storm")
	if code != 1 {
		t.Fatalf("exit = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "io" || !strings.Contains(env.Error.Message, "ticket ") {
		t.Fatalf("error = %+v", env.Error)
	}
	if !bytes.Equal(before, mustRead(t, filepath.Join(home, "repos.toml"))) {
		t.Fatal("repos.toml changed")
	}
	logText := string(mustRead(t, filepath.Join(home, "ops.jsonl")))
	if !strings.Contains(logText, `"op":"create"`) || !strings.Contains(env.Error.Message, "retry-storm") && !strings.Contains(logText, "retry-storm") {
		t.Fatalf("op log = %s\nerror = %+v", logText, env.Error)
	}
	createdID := createIDFromLog(t, logText)
	if !strings.Contains(env.Error.Message, "ticket "+createdID) {
		t.Errorf("error = %+v, want ticket %s", env.Error, createdID)
	}
	info, err := os.Stat(filepath.Join(home, "issues"))
	if err != nil || info.IsDir() {
		t.Fatalf("issues = %v dir=%v", err, info != nil && info.IsDir())
	}

	if err := os.Remove(filepath.Join(home, "issues")); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code = runPK(t, home, "new", "jobforge", "After failure")
	if code != 0 || stderr != "" {
		t.Fatalf("next = %q exit %d\n%s", stdout, code, stderr)
	}
	id := printedID(t, stdout, "after-failure")
	if _, err := os.Stat(ticketFile(home, id)); err != nil {
		t.Fatal(err)
	}
	if _, path := soleTicket(t, home, "jobforge"); path != ticketFile(home, id) {
		t.Fatalf("tickets = %s", path)
	}
	listed, stderr, code := runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || strings.Count(listed, "\n") != 2 {
		t.Fatalf("list = %q exit %d\n%s", listed, code, stderr)
	}
}

func TestNewDoesNotReuseADeletedID(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)

	firstOut, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm")
	if code != 0 || stderr != "" {
		t.Fatalf("first exit %d\n%s", code, stderr)
	}
	first := printedID(t, firstOut, "retry-storm")
	secondOut, stderr, code := runPK(t, home, "new", "jobforge", "Second")
	if code != 0 || stderr != "" {
		t.Fatalf("second exit %d\n%s", code, stderr)
	}
	second := printedID(t, secondOut, "second")
	if first == second {
		t.Fatalf("ids collided: %s", first)
	}
	deleted := ticketFile(home, second)
	if err := os.Remove(deleted); err != nil {
		t.Fatal(err)
	}
	thirdOut, stderr, code := runPK(t, home, "new", "jobforge", "Third")
	if code != 0 || stderr != "" {
		t.Fatalf("third exit %d\n%s", code, stderr)
	}
	third := printedID(t, thirdOut, "third")
	if third == first || third == second {
		t.Fatalf("reused %s", third)
	}
	if _, err := os.Stat(deleted); !os.IsNotExist(err) {
		t.Fatalf("deleted id was reused: %v", err)
	}
	if _, err := os.Stat(ticketFile(home, third)); err != nil {
		t.Fatal(err)
	}
	repos := readRepos(t, mustRead(t, filepath.Join(home, "repos.toml")))
	if len(repos) != 1 || repos[0].GitURL != jobforgeURL {
		t.Fatalf("repos = %+v", repos)
	}
}

func TestNewWritesOpenTicket(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outside := t.TempDir()
	t.Chdir(outside)
	if _, stderr, code := runPK(t, home, "repo", "add", "jobforge", "--git-url", jobforgeURL); code != 0 {
		t.Fatalf("repo add: exit %d\n%s", code, stderr)
	}

	stdout, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm")
	if code != 0 {
		t.Fatalf("exit = %d, want 0\nstderr:\n%s", code, stderr)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	id := printedID(t, stdout, "retry-storm")
	ticketPath := ticketFile(home, id)
	data := mustRead(t, ticketPath)
	assertMode(t, ticketPath, 0o600)
	assertMode(t, filepath.Join(home, "issues"), 0o700)
	assertMode(t, filepath.Join(home, "issues", "jobforge"), 0o700)

	keys, body := splitFrontmatter(t, data)
	wantKeys := []string{"id", "repo", "title", "status", "created_at", "updated_at"}
	if strings.Join(keys, ",") != strings.Join(wantKeys, ",") {
		t.Fatalf("frontmatter keys = %v", keys)
	}
	if body != "\n"+builtinBody {
		t.Errorf("body = %q", body)
	}
	values := frontmatterValues(t, data)
	if values["id"] != id || values["repo"] != "jobforge" || values["title"] != "Retry storm" || values["status"] != "open" {
		t.Errorf("frontmatter = %#v", values)
	}
	if values["created_at"] != values["updated_at"] {
		t.Fatalf("timestamps differ: created %s updated %s", values["created_at"], values["updated_at"])
	}
	if !stampPattern.MatchString(values["created_at"]) || !strings.HasSuffix(values["created_at"], "Z") {
		t.Fatalf("created_at = %q", values["created_at"])
	}
	for _, absent := range []string{"priority:", "tags:", "branch:", "external_id:", "external_url:"} {
		if strings.Contains(string(data), absent) {
			t.Fatalf("file contains %s\n%s", absent, data)
		}
	}
	if strings.Contains(string(data), jobforgeURL) || strings.Contains(string(data), outside) {
		t.Fatalf("file contains checkout path or git url:\n%s", data)
	}

	templatePath := filepath.Join(home, "templates", "default.md")
	assertMode(t, filepath.Join(home, "templates"), 0o700)
	assertMode(t, templatePath, 0o600)
	if string(mustRead(t, templatePath)) != builtinBody {
		t.Fatalf("template = %q", mustRead(t, templatePath))
	}

	repos := readRepos(t, mustRead(t, filepath.Join(home, "repos.toml")))
	if len(repos) != 1 || repos[0].GitURL != jobforgeURL {
		t.Fatalf("repos = %+v", repos)
	}
	assertMode(t, filepath.Join(home, "index.sqlite"), 0o600)
}

func TestNewIndexFailureKeepsTheFileAndNamesTheID(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	before := mustRead(t, filepath.Join(home, "repos.toml"))
	if err := os.Mkdir(filepath.Join(home, "index.sqlite"), 0o700); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm")
	if code != 1 || stdout != "" || stderr == "" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	id, path := soleTicket(t, home, "jobforge")
	if !strings.Contains(stderr, "ticket "+id) {
		t.Fatalf("stderr = %q", stderr)
	}
	assertOneCreateOp(t, home, id)
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, mustRead(t, filepath.Join(home, "repos.toml"))) {
		t.Fatal("repos.toml changed")
	}

	t.Run("json", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		outsideCheckout(t)
		addJobforge(t, home)
		before := mustRead(t, filepath.Join(home, "repos.toml"))
		if err := os.Mkdir(filepath.Join(home, "index.sqlite"), 0o700); err != nil {
			t.Fatal(err)
		}
		stdout, stderr, code := runPK(t, home, "--json", "new", "jobforge", "Retry storm")
		if code != 1 || stderr != "" {
			t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
		}
		env := decodeEnv(t, stdout)
		id, _ := soleTicket(t, home, "jobforge")
		if env.Error == nil || env.Error.Code != "io" || !strings.Contains(env.Error.Message, "ticket "+id) {
			t.Fatalf("error = %+v", env.Error)
		}
		assertOneCreateOp(t, home, id)
		if !bytes.Equal(before, mustRead(t, filepath.Join(home, "repos.toml"))) {
			t.Fatal("repos.toml changed")
		}
	})
}

func createIDFromLog(t *testing.T, logText string) string {
	t.Helper()
	var id string
	var creates int
	for _, line := range strings.Split(strings.TrimRight(logText, "\n"), "\n") {
		var op struct {
			Kind string `json:"op"`
			ID   string `json:"id"`
		}
		if err := json.Unmarshal([]byte(line), &op); err != nil {
			t.Fatal(err)
		}
		if op.Kind == "create" {
			creates++
			id = op.ID
		}
	}
	if creates != 1 || id == "" {
		t.Fatalf("create ops = %d id %q\n%s", creates, id, logText)
	}
	return id
}

func assertOneCreateOp(t *testing.T, home, id string) {
	t.Helper()
	text := string(mustRead(t, filepath.Join(home, "ops.jsonl")))
	var creates int
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		var op struct {
			Kind string `json:"op"`
			ID   string `json:"id"`
		}
		if err := json.Unmarshal([]byte(line), &op); err != nil {
			t.Fatalf("op %q: %v", line, err)
		}
		if op.Kind == "create" && op.ID == id {
			creates++
			continue
		}
		t.Errorf("op = %s %s, want one create for %s", op.Kind, op.ID, id)
	}
	if creates != 1 {
		t.Errorf("create ops = %d, want 1\n%s", creates, text)
	}
}

func TestNewTrimsTitle(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	stdout, stderr, code := runPK(t, home, "new", "jobforge", "  Retry storm  ")
	if code != 0 || stderr != "" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	id := printedID(t, stdout, "retry-storm")
	values := frontmatterValues(t, mustRead(t, ticketFile(home, id)))
	if values["title"] != "Retry storm" {
		t.Fatalf("title = %q", values["title"])
	}
}

func TestNewJSONShowObject(t *testing.T) {
	const title = `Say "hello": now & <there>`
	cases := []struct {
		name string
		args []string
	}{
		{name: "jsonBefore", args: []string{"--json", "new", "jobforge", title}},
		{name: "jsonAfter", args: []string{"new", "jobforge", title, "--json"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "parkway")
			outsideCheckout(t)
			addJobforge(t, home)
			stdout, stderr, code := runPK(t, home, tc.args...)
			if code != 0 {
				t.Fatalf("exit = %d\n%s\n%s", code, stdout, stderr)
			}
			if stderr != "" {
				t.Fatalf("stderr = %q", stderr)
			}
			if strings.Contains(stdout, `\u0026`) || strings.Contains(stdout, `\u003c`) {
				t.Fatalf("json escaped html: %s", stdout)
			}
			assertShowObject(t, stdout, title, "say-hello-now-there")
			_, path := soleTicket(t, home, "jobforge")
			data := mustRead(t, path)
			var fm struct {
				Title  string `yaml:"title"`
				Status string `yaml:"status"`
			}
			if err := yaml.Unmarshal(frontmatterBytes(t, data), &fm); err != nil {
				t.Fatal(err)
			}
			if fm.Title != title || fm.Status != "open" {
				t.Fatalf("frontmatter title = %#v status = %#v", fm.Title, fm.Status)
			}
		})
	}
}

func TestNewCutsSlugTo32(t *testing.T) {
	outsideCheckout(t)
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	stdout, stderr, code := runPK(t, home, "new", "jobforge", "alpha beta gamma delta epsilon zeta eta theta iota")
	if code != 0 || stderr != "" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	printedID(t, stdout, "alpha-beta-gamma-delta-epsilon")
}

func TestNewFreezesTheSlug(t *testing.T) {
	outsideCheckout(t)
	home := filepath.Join(t.TempDir(), "parkway")
	seedRepos(t, home, `[[repos]]
id = "jobforge"
git_url = "git@github.com:org/jobforge.git"
`)
	before := mustRead(t, filepath.Join(home, "repos.toml"))
	stdout, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm")
	if code != 0 || stderr != "" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	first := printedID(t, stdout, "retry-storm")
	stdout, stderr, code = runPK(t, home, "new", "jobforge", "Past four digits")
	if code != 0 || stderr != "" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	second := printedID(t, stdout, "past-four-digits")
	if first == second {
		t.Fatalf("ids collided: %s", first)
	}
	values := frontmatterValues(t, mustRead(t, ticketFile(home, second)))
	if values["id"] != second || values["status"] != "open" {
		t.Fatalf("frontmatter = %#v", values)
	}
	if !bytes.Equal(before, mustRead(t, filepath.Join(home, "repos.toml"))) {
		t.Fatal("repos.toml changed")
	}

	t.Run("hyphenated repo", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		const body = `[[repos]]
id = "job-forge"
git_url = "git@github.com:org/job-forge.git"
`
		seedRepos(t, home, body)
		stdout, stderr, code := runPK(t, home, "--json", "new", "job-forge", "Hyphen")
		if code != 1 || stderr != "" {
			t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
		}
		env := decodeEnv(t, stdout)
		if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, "job-forge") {
			t.Fatalf("error = %+v", env.Error)
		}
		if _, err := os.Stat(filepath.Join(home, "issues")); !os.IsNotExist(err) {
			t.Fatalf("issues created: %v", err)
		}
	})
}

func TestNewUsage(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{name: "missingRepo", args: []string{"new"}, want: "repo is required"},
		{name: "missingTitle", args: []string{"new", "jobforge"}, want: "title is required"},
		{name: "unexpectedArgument", args: []string{"new", "jobforge", "Retry storm", "extra"}, want: "unexpected argument"},
		{name: "unknownFlag", args: []string{"new", "--priority", "high", "jobforge", "Retry storm"}, want: "unknown flag --priority"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "parkway")
			stdout, stderr, code := runPK(t, home, tc.args...)
			if code != 2 || stdout != "" || !strings.Contains(stderr, tc.want) {
				t.Fatalf("exit %d stdout %q stderr %q", code, stdout, stderr)
			}
			if _, err := os.Stat(home); !os.IsNotExist(err) {
				t.Fatalf("usage created PARKWAY_HOME: %v", err)
			}
		})
	}
	home := filepath.Join(t.TempDir(), "parkway")
	stdout, stderr, code := runPK(t, home, "--json", "new")
	if code != 2 || stderr != "" {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "usage" || !strings.Contains(env.Error.Message, "repo is required") {
		t.Fatalf("error = %+v", env.Error)
	}
}

func TestNewLeavesOtherReposAlone(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	if _, stderr, code := runPK(t, home, "repo", "add", "jobforge", "--git-url", jobforgeURL); code != 0 {
		t.Fatalf("jobforge: %d\n%s", code, stderr)
	}
	const otherURL = "https://github.com/org/other.git"
	if _, stderr, code := runPK(t, home, "repo", "add", "other", "--git-url", otherURL); code != 0 {
		t.Fatalf("other: %d\n%s", code, stderr)
	}
	stdout, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm")
	if code != 0 || stderr != "" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	printedID(t, stdout, "retry-storm")
	repos := readRepos(t, mustRead(t, filepath.Join(home, "repos.toml")))
	if len(repos) != 2 {
		t.Fatalf("repos = %+v", repos)
	}
	if repos[0].ID != "jobforge" || repos[0].GitURL != jobforgeURL {
		t.Fatalf("jobforge = %+v", repos[0])
	}
	if repos[1].ID != "other" || repos[1].GitURL != otherURL {
		t.Fatalf("other = %+v", repos[1])
	}
}

func TestNewUsesExistingTemplate(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	dir := filepath.Join(home, "templates")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	const custom = "notes only"
	path := filepath.Join(dir, "default.md")
	if err := os.WriteFile(path, []byte(custom), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runPK(t, home, "--json", "new", "jobforge", "Retry storm")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	if string(mustRead(t, path)) != custom {
		t.Fatalf("template was rewritten: %q", mustRead(t, path))
	}
	var env struct {
		Data struct {
			Ticket struct {
				Body string `json:"body"`
			} `json:"ticket"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatal(err)
	}
	if env.Data.Ticket.Body != custom {
		t.Fatalf("body = %q", env.Data.Ticket.Body)
	}
	_, written := soleTicket(t, home, "jobforge")
	_, body := splitFrontmatter(t, mustRead(t, written))
	if body != "\n"+custom {
		t.Fatalf("file body = %q", body)
	}
}

func TestNewRepoIDIsCaseSensitive(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	before := mustRead(t, filepath.Join(home, "repos.toml"))
	stdout, stderr, code := runPK(t, home, "--json", "new", "Jobforge", "Retry storm")
	if code != 1 || stderr != "" {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "not_found" {
		t.Fatalf("error = %+v", env.Error)
	}
	if !bytes.Equal(before, mustRead(t, filepath.Join(home, "repos.toml"))) {
		t.Fatal("repos.toml changed")
	}
}

func TestNewBrokenRegistryIsParse(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	const body = "[[repos\n"
	seedRepos(t, home, body)
	stdout, stderr, code := runPK(t, home, "--json", "new", "jobforge", "Retry storm")
	if code != 1 || stderr != "" {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, "repos.toml") {
		t.Fatalf("error = %+v", env.Error)
	}
	if string(mustRead(t, filepath.Join(home, "repos.toml"))) != body {
		t.Fatal("repos.toml changed")
	}
	if _, err := os.Stat(filepath.Join(home, "issues")); !os.IsNotExist(err) {
		t.Fatalf("issues created: %v", err)
	}
}

type newOK struct {
	OK       bool     `json:"ok"`
	Warnings []string `json:"warnings"`
	Data     struct {
		Ticket struct {
			ID   string `json:"id"`
			Path string `json:"path"`
		} `json:"ticket"`
	} `json:"data"`
}

func decodeOK(t *testing.T, stdout string) newOK {
	t.Helper()
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stdout), &top); err != nil {
		t.Fatalf("unmarshal %q: %v", stdout, err)
	}
	if _, ok := top["error"]; ok {
		t.Fatalf("success envelope includes error: %s", stdout)
	}
	var env newOK
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatalf("unmarshal %q: %v", stdout, err)
	}
	if !env.OK {
		t.Fatalf("ok = false: %s", stdout)
	}
	return env
}

func argsAfterDash(args []string) []string {
	for i, arg := range args {
		if arg == "--" {
			return args[i+1:]
		}
	}
	return nil
}

func seedRepos(t *testing.T, home, body string) {
	t.Helper()
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "repos.toml"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func frontmatterBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	text := string(data)
	if !strings.HasPrefix(text, "---\n") {
		t.Fatalf("missing frontmatter:\n%s", text)
	}
	rest := text[len("---\n"):]
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		t.Fatalf("missing closing frontmatter:\n%s", text)
	}
	return []byte(rest[:end])
}

func assertShowObject(t *testing.T, stdout, title, slug string) {
	t.Helper()
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stdout), &top); err != nil {
		t.Fatalf("unmarshal %q: %v", stdout, err)
	}
	if _, ok := top["error"]; ok {
		t.Fatalf("error present: %s", stdout)
	}
	var env struct {
		OK       bool     `json:"ok"`
		Warnings []string `json:"warnings"`
		Data     struct {
			Ticket struct {
				ID          string   `json:"id"`
				Repo        string   `json:"repo"`
				Title       string   `json:"title"`
				Status      string   `json:"status"`
				Priority    *string  `json:"priority"`
				Type        *string  `json:"type"`
				Tags        []string `json:"tags"`
				Branch      *string  `json:"branch"`
				ExternalID  *string  `json:"external_id"`
				ExternalURL *string  `json:"external_url"`
				CreatedAt   string   `json:"created_at"`
				UpdatedAt   string   `json:"updated_at"`
				Body        string   `json:"body"`
				Path        string   `json:"path"`
			} `json:"ticket"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatal(err)
	}
	if !env.OK || len(env.Warnings) != 0 {
		t.Fatalf("envelope ok=%v warnings=%#v", env.OK, env.Warnings)
	}
	ticket := env.Data.Ticket
	if !strings.HasSuffix(ticket.ID, "-"+slug) || ticket.Repo != "jobforge" || ticket.Title != title || ticket.Status != "open" {
		t.Fatalf("ticket = %+v", ticket)
	}
	if ticket.Priority != nil || ticket.Type != nil || ticket.Branch != nil || ticket.ExternalID != nil || ticket.ExternalURL != nil {
		t.Fatalf("optional fields set: %+v", ticket)
	}
	if len(ticket.Tags) != 0 || ticket.Body != builtinBody || ticket.Path != "issues/jobforge/"+ticket.ID+".md" {
		t.Fatalf("ticket = %+v", ticket)
	}
	if ticket.CreatedAt != ticket.UpdatedAt || !stampPattern.MatchString(ticket.CreatedAt) || !strings.HasSuffix(ticket.CreatedAt, "Z") {
		t.Fatalf("timestamps %q %q", ticket.CreatedAt, ticket.UpdatedAt)
	}
	var raw struct {
		Data struct {
			Ticket map[string]json.RawMessage `json:"ticket"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &raw); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"priority", "type", "branch", "external_id", "external_url"} {
		if string(raw.Data.Ticket[key]) != "null" {
			t.Fatalf("%s = %s", key, raw.Data.Ticket[key])
		}
	}
	if string(raw.Data.Ticket["tags"]) != "[]" {
		t.Fatalf("tags = %s", raw.Data.Ticket["tags"])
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
}

func outsideCheckout(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
}

func addJobforge(t *testing.T, home string) {
	t.Helper()
	if _, stderr, code := runPK(t, home, "repo", "add", "jobforge", "--git-url", jobforgeURL); code != 0 {
		t.Fatalf("repo add: exit %d\n%s", code, stderr)
	}
}

func splitFrontmatter(t *testing.T, data []byte) (keys []string, body string) {
	t.Helper()
	text := string(data)
	if !strings.HasPrefix(text, "---\n") {
		t.Fatalf("missing opening frontmatter:\n%s", text)
	}
	rest := text[len("---\n"):]
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		t.Fatalf("missing closing frontmatter:\n%s", text)
	}
	fm := rest[:end]
	body = rest[end+len("\n---\n"):]
	for _, line := range strings.Split(fm, "\n") {
		if line == "" || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "-") {
			continue
		}
		key, _, ok := strings.Cut(line, ":")
		if !ok {
			t.Fatalf("frontmatter line %q", line)
		}
		keys = append(keys, key)
	}
	return keys, body
}

func frontmatterValues(t *testing.T, data []byte) map[string]string {
	t.Helper()
	text := string(data)
	rest := strings.TrimPrefix(text, "---\n")
	end := strings.Index(rest, "\n---\n")
	values := map[string]string{}
	for _, line := range strings.Split(rest[:end], "\n") {
		key, raw, ok := strings.Cut(line, ":")
		if !ok || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "-") {
			continue
		}
		v := strings.TrimSpace(raw)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		values[key] = v
	}
	return values
}

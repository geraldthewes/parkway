package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/geraldthewes/parkway/internal/cli"
)

const (
	jobforgeURL = "git@github.com:org/jobforge.git"
	builtinBody = "## Context\n\n## Technical Details & Observations\n\n## Tracker Promotion Draft\n"
)

var stampPattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}[+-][0-9]{2}:[0-9]{2}$`)

func TestConcurrentNewAssignsDistinctIDs(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	type result struct {
		stdout string
		stderr string
		err    error
	}
	ch := make(chan result, 2)
	for range 2 {
		go func() {
			cmd := exec.Command(bin, "-test.run=^TestPKNewHelper$", "--", "new", "jobforge", "Retry storm")
			cmd.Env = helperEnv(home)
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			err := cmd.Run()
			ch <- result{stdout: stdout.String(), stderr: stderr.String(), err: err}
		}()
	}

	got := make([]result, 0, 2)
	timer := time.NewTimer(20 * time.Second)
	defer timer.Stop()
	for len(got) < 2 {
		select {
		case r := <-ch:
			got = append(got, r)
		case <-timer.C:
			t.Fatal("timed out waiting for concurrent pk new")
		}
	}

	ids := map[string]bool{}
	for _, r := range got {
		if r.err != nil {
			t.Fatalf("pk new: %v\nstdout: %s\nstderr: %s", r.err, r.stdout, r.stderr)
		}
		if r.stderr != "" {
			t.Fatalf("stderr = %q", r.stderr)
		}
		ids[r.stdout] = true
	}
	if !ids["jobforge-0001\n"] || !ids["jobforge-0002\n"] || len(ids) != 2 {
		t.Fatalf("ids = %#v", ids)
	}
	for _, id := range []string{"jobforge-0001.md", "jobforge-0002.md"} {
		if _, err := os.Stat(filepath.Join(home, "issues", "jobforge", id)); err != nil {
			t.Fatal(err)
		}
	}
	repos := readRepos(t, mustRead(t, filepath.Join(home, "repos.toml")))
	if len(repos) != 1 || repos[0].NextID != 3 {
		t.Fatalf("next_id = %+v", repos)
	}
}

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

func TestNewWarnsWhenCheckoutRemoteDoesNotMatch(t *testing.T) {
	const wantMsg = "checkout remotes do not match jobforge (git@github.com:org/jobforge.git)"
	for _, jsonFlag := range []bool{false, true} {
		name := "text"
		if jsonFlag {
			name = "json"
		}
		t.Run(name, func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "parkway")
			checkout := initCheckout(t, map[string]string{"origin": "https://github.com/org/other.git"})
			t.Chdir(checkout)
			addJobforge(t, home)

			args := []string{"new", "jobforge", "Retry storm"}
			if jsonFlag {
				args = []string{"--json", "new", "jobforge", "Retry storm"}
			}
			stdout, stderr, code := runPK(t, home, args...)
			if code != 0 {
				t.Fatalf("exit = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
			}
			if stderr != "warning: "+wantMsg+"\n" {
				t.Fatalf("stderr = %q", stderr)
			}
			data := mustRead(t, filepath.Join(home, "issues", "jobforge", "jobforge-0001.md"))
			for _, absent := range []string{jobforgeURL, checkout, "branch:", "feat/not-stored", "https://github.com/org/other.git"} {
				if strings.Contains(string(data), absent) {
					t.Fatalf("ticket file contains %q\n%s", absent, data)
				}
			}
			if jsonFlag {
				env := decodeOK(t, stdout)
				if len(env.Warnings) != 1 || env.Warnings[0] != wantMsg {
					t.Fatalf("warnings = %#v", env.Warnings)
				}
				if env.Data.Ticket.ID != "jobforge-0001" || env.Data.Ticket.Path != "issues/jobforge/jobforge-0001.md" {
					t.Fatalf("ticket = %+v", env.Data.Ticket)
				}
				return
			}
			if stdout != "jobforge-0001\n" {
				t.Fatalf("stdout = %q", stdout)
			}
		})
	}
}

func TestFailedTicketWriteConsumesSequence(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	if err := os.WriteFile(filepath.Join(home, "issues"), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runPK(t, home, "--json", "new", "jobforge", "Retry storm")
	if code != 1 {
		t.Fatalf("exit = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "io" || env.Error.Message == "" {
		t.Fatalf("error = %+v", env.Error)
	}
	repos := readRepos(t, mustRead(t, filepath.Join(home, "repos.toml")))
	if len(repos) != 1 || repos[0].NextID != 2 || repos[0].GitURL != jobforgeURL {
		t.Fatalf("next_id after failed write = %+v", repos)
	}

	if err := os.Remove(filepath.Join(home, "issues")); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code = runPK(t, home, "new", "jobforge", "After failure")
	if code != 0 || stderr != "" || stdout != "jobforge-0002\n" {
		t.Fatalf("next = %q exit %d\n%s", stdout, code, stderr)
	}
	if _, err := os.Stat(filepath.Join(home, "issues", "jobforge", "jobforge-0001.md")); !os.IsNotExist(err) {
		t.Fatalf("consumed id was written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, "issues", "jobforge", "jobforge-0002.md")); err != nil {
		t.Fatal(err)
	}
}

func TestNewSequenceIsNotReusedAfterDelete(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)

	first, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm")
	if code != 0 || stderr != "" || first != "jobforge-0001\n" {
		t.Fatalf("first = %q exit %d\n%s", first, code, stderr)
	}
	second, stderr, code := runPK(t, home, "new", "jobforge", "Second")
	if code != 0 || stderr != "" || second != "jobforge-0002\n" {
		t.Fatalf("second = %q exit %d\n%s", second, code, stderr)
	}
	deleted := filepath.Join(home, "issues", "jobforge", "jobforge-0002.md")
	if err := os.Remove(deleted); err != nil {
		t.Fatal(err)
	}
	third, stderr, code := runPK(t, home, "new", "jobforge", "Third")
	if code != 0 || stderr != "" || third != "jobforge-0003\n" {
		t.Fatalf("third = %q exit %d\n%s", third, code, stderr)
	}
	if _, err := os.Stat(deleted); !os.IsNotExist(err) {
		t.Fatalf("deleted id was reused: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, "issues", "jobforge", "jobforge-0003.md")); err != nil {
		t.Fatal(err)
	}
	repos := readRepos(t, mustRead(t, filepath.Join(home, "repos.toml")))
	if len(repos) != 1 || repos[0].NextID != 4 {
		t.Fatalf("next_id = %+v", repos)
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
	if stdout != "jobforge-0001\n" {
		t.Fatalf("stdout = %q", stdout)
	}

	ticketPath := filepath.Join(home, "issues", "jobforge", "jobforge-0001.md")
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
		t.Fatalf("body = %q", body)
	}
	values := frontmatterValues(t, data)
	if values["id"] != "jobforge-0001" || values["repo"] != "jobforge" || values["title"] != "Retry storm" || values["status"] != "open" {
		t.Fatalf("frontmatter = %#v", values)
	}
	if values["created_at"] != values["updated_at"] {
		t.Fatalf("timestamps differ: created %s updated %s", values["created_at"], values["updated_at"])
	}
	if !stampPattern.MatchString(values["created_at"]) || strings.Contains(values["created_at"], "Z") {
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
	if len(repos) != 1 || repos[0].NextID != 2 || repos[0].GitURL != jobforgeURL {
		t.Fatalf("repos = %+v", repos)
	}
	if _, err := os.Stat(filepath.Join(home, "index.sqlite")); !os.IsNotExist(err) {
		t.Fatalf("index.sqlite exists: %v", err)
	}
}

func TestNewTrimsTitle(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	stdout, stderr, code := runPK(t, home, "new", "jobforge", "  Retry storm  ")
	if code != 0 || stderr != "" || stdout != "jobforge-0001\n" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	values := frontmatterValues(t, mustRead(t, filepath.Join(home, "issues", "jobforge", "jobforge-0001.md")))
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
			assertShowObject(t, stdout, title)
			data := mustRead(t, filepath.Join(home, "issues", "jobforge", "jobforge-0001.md"))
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

func TestNewCanonicalIDBoundary(t *testing.T) {
	outsideCheckout(t)
	t.Run("9999 then 10000", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		seedRepos(t, home, `[[repos]]
id = "jobforge"
git_url = "git@github.com:org/jobforge.git"
next_id = 9999
`)
		stdout, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm")
		if code != 0 || stderr != "" || stdout != "jobforge-9999\n" {
			t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
		}
		if _, err := os.Stat(filepath.Join(home, "issues", "jobforge", "jobforge-9999.md")); err != nil {
			t.Fatal(err)
		}
		stdout, stderr, code = runPK(t, home, "new", "jobforge", "Past four digits")
		if code != 0 || stderr != "" || stdout != "jobforge-10000\n" {
			t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
		}
		path := filepath.Join(home, "issues", "jobforge", "jobforge-10000.md")
		values := frontmatterValues(t, mustRead(t, path))
		if values["id"] != "jobforge-10000" || values["status"] != "open" {
			t.Fatalf("frontmatter = %#v", values)
		}
		repos := readRepos(t, mustRead(t, filepath.Join(home, "repos.toml")))
		if len(repos) != 1 || repos[0].NextID != 10001 {
			t.Fatalf("next_id = %+v", repos)
		}
	})

	t.Run("hyphenated repo", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		seedRepos(t, home, `[[repos]]
id = "job-forge"
git_url = "git@github.com:org/job-forge.git"
next_id = 10000
`)
		stdout, stderr, code := runPK(t, home, "new", "job-forge", "Hyphen")
		if code != 0 || stderr != "" || stdout != "job-forge-10000\n" {
			t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
		}
		path := filepath.Join(home, "issues", "job-forge", "job-forge-10000.md")
		values := frontmatterValues(t, mustRead(t, path))
		if values["id"] != "job-forge-10000" || values["repo"] != "job-forge" {
			t.Fatalf("frontmatter = %#v", values)
		}
	})
}

func TestNewTimestampUsesPlusZeroInUTC(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outside := t.TempDir()
	addJobforge(t, home)
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-test.run=^TestPKNewHelper$", "--", "new", "jobforge", "Retry storm")
	cmd.Dir = outside
	cmd.Env = setEnv(helperEnv(home), "TZ", "UTC")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}
	if stderr.String() != "" || stdout.String() != "jobforge-0001\n" {
		t.Fatalf("stdout %q stderr %q", stdout.String(), stderr.String())
	}
	values := frontmatterValues(t, mustRead(t, filepath.Join(home, "issues", "jobforge", "jobforge-0001.md")))
	if values["created_at"] != values["updated_at"] {
		t.Fatalf("timestamps %q %q", values["created_at"], values["updated_at"])
	}
	if !stampPattern.MatchString(values["created_at"]) || !strings.HasSuffix(values["created_at"], "+00:00") || strings.Contains(values["created_at"], "Z") {
		t.Fatalf("created_at = %q", values["created_at"])
	}
}

func TestNewMatchingCheckoutIsQuiet(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	checkout := initCheckout(t, map[string]string{
		"other":  "https://github.com/org/other.git",
		"origin": "ssh://git@github.com/org/jobforge",
	})
	t.Chdir(checkout)
	addJobforge(t, home)
	stdout, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm")
	if code != 0 || stderr != "" || stdout != "jobforge-0001\n" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	data := mustRead(t, filepath.Join(home, "issues", "jobforge", "jobforge-0001.md"))
	for _, absent := range []string{jobforgeURL, checkout, "branch:", "feat/not-stored"} {
		if strings.Contains(string(data), absent) {
			t.Fatalf("ticket contains %q\n%s", absent, data)
		}
	}
}

func TestNewWarnsWhenCheckoutHasNoRemotes(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	checkout := initCheckout(t, nil)
	t.Chdir(checkout)
	addJobforge(t, home)
	stdout, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm")
	if code != 0 || stdout != "jobforge-0001\n" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	const want = "warning: checkout remotes do not match jobforge (git@github.com:org/jobforge.git)\n"
	if stderr != want {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestNewStaysQuietWhenGitFails(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: /no/such/gitdir\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	addJobforge(t, home)
	stdout, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm")
	if code != 0 || stderr != "" || stdout != "jobforge-0001\n" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	if _, err := os.Stat(filepath.Join(home, "issues", "jobforge", "jobforge-0001.md")); err != nil {
		t.Fatal(err)
	}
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

func TestNewHoldsLockForTheMutation(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	f, err := os.OpenFile(filepath.Join(home, "parkway.lock"), os.O_RDWR, 0o600)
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

	done := make(chan struct{})
	var stdout, stderr string
	var code int
	go func() {
		var out, errb bytes.Buffer
		code = cli.Run(
			[]string{"new", "jobforge", "Retry storm"},
			[]string{"PARKWAY_HOME=" + home},
			&out,
			&errb,
		)
		stdout = out.String()
		stderr = errb.String()
		close(done)
	}()
	select {
	case <-done:
		t.Fatalf("new finished while lock held: exit %d\n%s\n%s", code, stdout, stderr)
	case <-time.After(300 * time.Millisecond):
	}
	repos := readRepos(t, mustRead(t, filepath.Join(home, "repos.toml")))
	if len(repos) != 1 || repos[0].NextID != 1 {
		t.Fatalf("next_id changed while lock held: %+v", repos)
	}
	if _, err := os.Stat(filepath.Join(home, "issues", "jobforge", "jobforge-0001.md")); !os.IsNotExist(err) {
		t.Fatal("ticket written while lock held")
	}
	release()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("new did not finish after the lock was released")
	}
	if code != 0 || stderr != "" || stdout != "jobforge-0001\n" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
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
	if code != 0 || stderr != "" || stdout != "jobforge-0001\n" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	repos := readRepos(t, mustRead(t, filepath.Join(home, "repos.toml")))
	if len(repos) != 2 {
		t.Fatalf("repos = %+v", repos)
	}
	if repos[0].ID != "jobforge" || repos[0].GitURL != jobforgeURL || repos[0].NextID != 2 {
		t.Fatalf("jobforge = %+v", repos[0])
	}
	if repos[1].ID != "other" || repos[1].GitURL != otherURL || repos[1].NextID != 1 {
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
	_, body := splitFrontmatter(t, mustRead(t, filepath.Join(home, "issues", "jobforge", "jobforge-0001.md")))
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

func initCheckout(t *testing.T, remotes map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = isolatedGitEnv(t)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-b", "main")
	for name, url := range remotes {
		git("remote", "add", name, url)
	}
	git("symbolic-ref", "HEAD", "refs/heads/feat/not-stored")
	return dir
}

func isolatedGitEnv(t *testing.T) []string {
	t.Helper()
	cfg := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(cfg, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	env := make([]string, 0, len(os.Environ())+6)
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "GIT_") {
			continue
		}
		env = append(env, entry)
	}
	return append(env,
		"GIT_CONFIG_GLOBAL="+cfg,
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=parkway",
		"GIT_AUTHOR_EMAIL=parkway@example.invalid",
		"GIT_COMMITTER_NAME=parkway",
		"GIT_COMMITTER_EMAIL=parkway@example.invalid",
	)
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

func helperEnv(home string) []string {
	env := make([]string, 0, len(os.Environ())+2)
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "PARKWAY_HOME=") || strings.HasPrefix(entry, "PARKWAY_HELPER=") {
			continue
		}
		env = append(env, entry)
	}
	return append(env, "PARKWAY_HOME="+home, "PARKWAY_HELPER=new")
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

func setEnv(env []string, key, val string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			continue
		}
		out = append(out, entry)
	}
	return append(out, prefix+val)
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

func assertShowObject(t *testing.T, stdout, title string) {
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
	if ticket.ID != "jobforge-0001" || ticket.Repo != "jobforge" || ticket.Title != title || ticket.Status != "open" {
		t.Fatalf("ticket = %+v", ticket)
	}
	if ticket.Priority != nil || ticket.Branch != nil || ticket.ExternalID != nil || ticket.ExternalURL != nil {
		t.Fatalf("optional fields set: %+v", ticket)
	}
	if len(ticket.Tags) != 0 || ticket.Body != builtinBody || ticket.Path != "issues/jobforge/jobforge-0001.md" {
		t.Fatalf("ticket = %+v", ticket)
	}
	if ticket.CreatedAt != ticket.UpdatedAt || !stampPattern.MatchString(ticket.CreatedAt) || strings.Contains(ticket.CreatedAt, "Z") {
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
	for _, key := range []string{"priority", "branch", "external_id", "external_url"} {
		if string(raw.Data.Ticket[key]) != "null" {
			t.Fatalf("%s = %s", key, raw.Data.Ticket[key])
		}
	}
	if string(raw.Data.Ticket["tags"]) != "[]" {
		t.Fatalf("tags = %s", raw.Data.Ticket["tags"])
	}
	order := []string{`"id"`, `"repo"`, `"title"`, `"status"`, `"priority"`, `"tags"`, `"branch"`, `"external_id"`, `"external_url"`, `"created_at"`, `"updated_at"`, `"body"`, `"path"`}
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

package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/geraldthewes/parkway/internal/cli"
)

func runPK(t *testing.T, home string, args ...string) (string, string, int) {
	t.Helper()
	return runEnv(t, []string{"PARKWAY_HOME=" + home}, args...)
}

func runEnv(t *testing.T, env []string, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cli.Run(args, env, &stdout, &stderr)
	return stdout.String(), stderr.String(), code
}

func printedID(t *testing.T, stdout, slug string) string {
	t.Helper()
	id := strings.TrimSuffix(stdout, "\n")
	if stdout != id+"\n" || !strings.HasSuffix(id, "-"+slug) {
		t.Fatalf("stdout = %q, want slug %s", stdout, slug)
	}
	head := strings.TrimSuffix(id, "-"+slug)
	dash := strings.IndexByte(head, '-')
	if dash <= 0 || len(head)-dash-1 != 8 {
		t.Fatalf("id = %q", id)
	}
	return id
}

func ticketFile(home, id string) string {
	repo, _, _ := strings.Cut(id, "-")
	return filepath.Join(home, "issues", repo, id+".md")
}

func soleTicket(t *testing.T, home, repo string) (string, string) {
	t.Helper()
	dir := filepath.Join(home, "issues", repo)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".md") {
			names = append(names, entry.Name())
		}
	}
	if len(names) != 1 {
		t.Fatalf("tickets in %s = %v", repo, names)
	}
	id := strings.TrimSuffix(names[0], ".md")
	return id, filepath.Join(dir, names[0])
}

func ticketIDFromJSON(t *testing.T, stdout string) string {
	t.Helper()
	var env struct {
		Data struct {
			Ticket struct {
				ID string `json:"id"`
			} `json:"ticket"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatal(err)
	}
	if env.Data.Ticket.ID == "" {
		t.Fatalf("missing id in %s", stdout)
	}
	return env.Data.Ticket.ID
}

func subtestToken(args []string) string {
	return strings.NewReplacer(" ", "_", "/", "_").Replace(strings.Join(args, " "))
}

func TestNoArgsIsUsageAndNamesCommands(t *testing.T) {
	home := t.TempDir()
	stdout, stderr, code := runPK(t, home)
	if code != 2 {
		t.Fatalf("exit = %d, want 2\nstderr:\n%s", code, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty", stdout)
	}
	for _, line := range []string{
		"\n  repo add ",
		"\n  repo list\n",
		"\n  repo info ",
		"\n  new ",
		"\n  list ",
		"\n  show ",
		"\n  update ",
		"\n  tag create ",
		"\n  tag list ",
		"\n  tag delete ",
		"\n  search ",
		"\n  promote ",
		"\n  reindex\n",
	} {
		if !strings.Contains(stderr, line) {
			t.Errorf("usage missing %q\n%s", line, stderr)
		}
	}
}

func TestRepoAddCreatesRepo(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	const gitURL = "git@github.com:org/jobforge.git"
	stdout, stderr, code := runPK(t, home, "repo", "add", "jobforge", "--git-url", gitURL)
	if code != 0 {
		t.Fatalf("exit = %d, want 0\nstderr:\n%s", code, stderr)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	if stdout != "jobforge\t"+gitURL+"\n" {
		t.Fatalf("stdout = %q", stdout)
	}

	data, err := os.ReadFile(filepath.Join(home, "repos.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "[[repos]]") {
		t.Fatalf("repos.toml = %s", data)
	}
	var doc struct {
		Repos []struct {
			ID     string `toml:"id"`
			GitURL string `toml:"git_url"`
		} `toml:"repos"`
	}
	if err := toml.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Repos) != 1 {
		t.Fatalf("repos = %+v", doc.Repos)
	}
	got := doc.Repos[0]
	if got.ID != "jobforge" || got.GitURL != gitURL {
		t.Fatalf("repo = %+v", got)
	}
}

func TestRepoAddJSONEnvelope(t *testing.T) {
	const gitURL = "git@github.com:org/jobforge.git"
	cases := [][]string{
		{"--json", "repo", "add", "jobforge", "--git-url", gitURL},
		{"repo", "add", "jobforge", "--git-url", gitURL, "--json"},
	}
	for _, args := range cases {
		t.Run(subtestToken(args), func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "parkway")
			stdout, stderr, code := runPK(t, home, args...)
			if code != 0 {
				t.Fatalf("exit = %d, want 0\nstderr:\n%s", code, stderr)
			}
			if stderr != "" {
				t.Fatalf("stderr = %q, want empty", stderr)
			}
			var env struct {
				OK       bool            `json:"ok"`
				Warnings json.RawMessage `json:"warnings"`
				Data     struct {
					Repo struct {
						ID     string `json:"id"`
						GitURL string `json:"git_url"`
					} `json:"repo"`
				} `json:"data"`
				Error json.RawMessage `json:"error"`
			}
			if err := json.Unmarshal([]byte(stdout), &env); err != nil {
				t.Fatalf("unmarshal %q: %v", stdout, err)
			}
			if !env.OK {
				t.Fatalf("ok = false, stdout = %s", stdout)
			}
			if string(bytes.TrimSpace(env.Warnings)) != "[]" {
				t.Fatalf("warnings = %s", env.Warnings)
			}
			if len(env.Error) != 0 {
				t.Fatalf("error = %s, want omitted", env.Error)
			}
			if env.Data.Repo.ID != "jobforge" || env.Data.Repo.GitURL != gitURL {
				t.Fatalf("data = %+v", env.Data.Repo)
			}
		})
	}
}

func TestRepoAddRejectsRemoteAlreadyRegistered(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	const (
		sshURL   = "git@github.com:org/jobforge.git"
		httpsURL = "https://github.com/org/jobforge.git"
		otherURL = "ssh://git@GitHub.com/org/jobforge"
	)
	if _, stderr, code := runPK(t, home, "repo", "add", "jobforge", "--git-url", sshURL); code != 0 {
		t.Fatalf("add jobforge: exit %d\n%s", code, stderr)
	}
	if _, stderr, code := runPK(t, home, "repo", "add", "JF", "--git-url", httpsURL); code != 0 {
		t.Fatalf("add JF: exit %d\n%s", code, stderr)
	}
	before, err := os.ReadFile(filepath.Join(home, "repos.toml"))
	if err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runPK(t, home, "repo", "add", "other", "--git-url", otherURL)
	if code != 1 {
		t.Fatalf("exit = %d, want 1\nstderr:\n%s", code, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "jobforge") {
		t.Fatalf("stderr does not name jobforge:\n%s", stderr)
	}
	after, err := os.ReadFile(filepath.Join(home, "repos.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("repos.toml changed\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestRepoAddRejectsDifferentRemoteForExistingID(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	const original = "git@github.com:org/jobforge.git"
	if _, stderr, code := runPK(t, home, "repo", "add", "jobforge", "--git-url", original); code != 0 {
		t.Fatalf("add: exit %d\n%s", code, stderr)
	}
	before, err := os.ReadFile(filepath.Join(home, "repos.toml"))
	if err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runPK(t, home, "repo", "add", "jobforge", "--git-url", "git@github.com:gerald/jobforge.git")
	if code != 1 {
		t.Fatalf("exit = %d, want 1\nstderr:\n%s", code, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty", stdout)
	}
	after, err := os.ReadFile(filepath.Join(home, "repos.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("original URL was not left in place\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if !strings.Contains(string(after), original) {
		t.Fatalf("repos.toml missing original URL:\n%s", after)
	}
}

func TestRepoAddUpdatesSpellingOnly(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	const seeded = `[[repos]]
id = "jobforge"
git_url = "git@github.com:org/jobforge.git"

[[repos]]
id = "JF"
git_url = "https://github.com/org/auth-service.git"
`
	if err := os.WriteFile(filepath.Join(home, "repos.toml"), []byte(seeded), 0o600); err != nil {
		t.Fatal(err)
	}
	const spelling = "ssh://git@github.com/org/jobforge"
	stdout, stderr, code := runPK(t, home, "--json", "repo", "add", "jobforge", "--git-url", spelling)
	if code != 0 {
		t.Fatalf("exit = %d, want 0\nstderr:\n%s", code, stderr)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q", stderr)
	}
	var env struct {
		OK   bool `json:"ok"`
		Data struct {
			Repo struct {
				ID     string `json:"id"`
				GitURL string `json:"git_url"`
			} `json:"repo"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatalf("unmarshal %q: %v", stdout, err)
	}
	if !env.OK || env.Data.Repo.ID != "jobforge" || env.Data.Repo.GitURL != spelling {
		t.Fatalf("data = %+v", env.Data.Repo)
	}

	data, err := os.ReadFile(filepath.Join(home, "repos.toml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Repos []struct {
			ID     string `toml:"id"`
			GitURL string `toml:"git_url"`
		} `toml:"repos"`
	}
	if err := toml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("unmarshal %s: %v", data, err)
	}
	if len(doc.Repos) != 2 {
		t.Fatalf("repos = %+v", doc.Repos)
	}
	if doc.Repos[0].ID != "jobforge" || doc.Repos[0].GitURL != spelling {
		t.Fatalf("jobforge = %+v", doc.Repos[0])
	}
	if doc.Repos[1].ID != "JF" || doc.Repos[1].GitURL != "https://github.com/org/auth-service.git" {
		t.Fatalf("JF = %+v", doc.Repos[1])
	}
}

func TestRepoIDsAreCaseSensitive(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	jfURL := "git@github.com:org/auth-service.git"
	lowerURL := "https://github.com/org/other.git"
	if _, stderr, code := runPK(t, home, "repo", "add", "JF", "--git-url", jfURL); code != 0 {
		t.Fatalf("JF: exit %d\n%s", code, stderr)
	}
	if _, stderr, code := runPK(t, home, "repo", "add", "jf", "--git-url", lowerURL); code != 0 {
		t.Fatalf("jf: exit %d\n%s", code, stderr)
	}
	for _, id := range []string{"my.repo", "job-forge", "a_b1", "1forge"} {
		stdout, stderr, code := runPK(t, home, "repo", "add", id, "--git-url", "https://github.com/org/other-remote.git")
		if code != 1 || stdout != "" || !strings.Contains(stderr, id) {
			t.Fatalf("%s: exit %d stdout %q stderr %s", id, code, stdout, stderr)
		}
	}

	data, err := os.ReadFile(filepath.Join(home, "repos.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "[[repos]]") {
		t.Fatalf("repos.toml = %s", data)
	}
	if strings.Contains(string(data), "[repos.") {
		t.Fatalf("dotted id was nested:\n%s", data)
	}
	repos := readRepos(t, data)
	if len(repos) != 2 {
		t.Fatalf("repos = %+v", repos)
	}
	want := []struct {
		id, gitURL string
	}{
		{"JF", jfURL},
		{"jf", lowerURL},
	}
	for i, w := range want {
		if repos[i].ID != w.id || repos[i].GitURL != w.gitURL {
			t.Fatalf("repo %d = %+v, want %+v", i, repos[i], w)
		}
	}
}

func TestRepoAddRejectsInvalidIDs(t *testing.T) {
	ids := []string{"-x", "x-", "", ".dot", "_under", "a-", "has space", "a/b", "ü", "job-forge", "my.repo", "a_b1", "1forge", "a1"}
	for _, id := range ids {
		name := subtestToken([]string{id})
		if name == "" {
			name = "empty"
		}
		t.Run(name, func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "parkway")
			stdout, stderr, code := runPK(t, home, "repo", "add", id, "--git-url", "git@github.com:org/jobforge.git")
			if code != 1 {
				t.Fatalf("id %q exit = %d, want 1\nstderr:\n%s", id, code, stderr)
			}
			if stdout != "" {
				t.Fatalf("id %q stdout = %q, want empty", id, stdout)
			}
			if stderr == "" {
				t.Fatalf("id %q stderr empty", id)
			}
			if _, err := os.Stat(home); !os.IsNotExist(err) {
				t.Fatalf("PARKWAY_HOME created for invalid id %q: %v", id, err)
			}
			stdout, stderr, code = runPK(t, home, "--json", "repo", "add", id, "--git-url", "git@github.com:org/jobforge.git")
			if code != 1 {
				t.Fatalf("id %q json exit = %d\n%s\n%s", id, code, stdout, stderr)
			}
			env := decodeEnv(t, stdout)
			if env.Error == nil || env.Error.Code != "invalid" {
				t.Fatalf("id %q error = %+v", id, env.Error)
			}
		})
	}
}

func TestRepoAddRejectsURLWithoutSchemeOrHost(t *testing.T) {
	urls := []string{"not a url", "   ", "http://", "ssh:///org/jobforge", "/org/jobforge"}
	for _, gitURL := range urls {
		t.Run(subtestToken([]string{gitURL}), func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "parkway")
			stdout, stderr, code := runPK(t, home, "repo", "add", "jobforge", "--git-url", gitURL)
			if code != 1 {
				t.Fatalf("url %q exit = %d, want 1\nstderr:\n%s", gitURL, code, stderr)
			}
			if stdout != "" {
				t.Fatalf("url %q stdout = %q, want empty", gitURL, stdout)
			}
			if stderr == "" {
				t.Fatalf("url %q stderr empty", gitURL)
			}
			if _, err := os.Stat(home); !os.IsNotExist(err) {
				t.Fatalf("PARKWAY_HOME created for invalid url %q: %v", gitURL, err)
			}

			stdout, stderr, code = runPK(t, home, "--json", "repo", "add", "jobforge", "--git-url", gitURL)
			if code != 1 {
				t.Fatalf("url %q json exit = %d, want 1\nstdout:\n%s\nstderr:\n%s", gitURL, code, stdout, stderr)
			}
			if stderr != "" {
				t.Fatalf("url %q json stderr = %q, want empty", gitURL, stderr)
			}
			env := decodeEnv(t, stdout)
			if env.OK {
				t.Fatalf("url %q ok = true", gitURL)
			}
			if env.Error == nil || env.Error.Code != "invalid" {
				t.Fatalf("url %q error = %+v", gitURL, env.Error)
			}
		})
	}
}

func TestDuplicateRepoIDIsParse(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	const seeded = `[[repos]]
id = "jobforge"
git_url = "git@github.com:org/jobforge.git"

[[repos]]
id = "jobforge"
git_url = "https://github.com/org/auth-service.git"
`
	path := filepath.Join(home, "repos.toml")
	if err := os.WriteFile(path, []byte(seeded), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runPK(t, home, "--json", "repo", "add", "other", "--git-url", "git@github.com:org/other.git")
	if code != 1 {
		t.Fatalf("exit = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "parse" {
		t.Fatalf("error = %+v", env.Error)
	}
	if !strings.Contains(env.Error.Message, "jobforge") || !strings.Contains(env.Error.Message, "repos.toml") {
		t.Fatalf("message = %q", env.Error.Message)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != seeded {
		t.Fatalf("repos.toml changed:\n%s", after)
	}
}

func TestReposTomlThatBreaksTheSpecIsParse(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{name: "broken", body: "[[repos\n"},
		{name: "next-id", body: "[[repos]]\nid = \"jobforge\"\ngit_url = \"git@github.com:org/jobforge.git\"\nnext_id = 1\n"},
		{name: "hyphenated-id", body: "[[repos]]\nid = \"job-forge\"\ngit_url = \"git@github.com:org/job-forge.git\"\n"},
		{name: "empty-url", body: "[[repos]]\nid = \"jobforge\"\ngit_url = \"\"\n"},
		{name: "bad-id", body: "[[repos]]\nid = \"-x\"\ngit_url = \"git@github.com:org/jobforge.git\"\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "parkway")
			if err := os.MkdirAll(home, 0o700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(home, "repos.toml")
			if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			stdout, stderr, code := runPK(t, home, "--json", "repo", "add", "other", "--git-url", "git@github.com:org/other.git")
			if code != 1 {
				t.Fatalf("exit = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
			}
			env := decodeEnv(t, stdout)
			if env.Error == nil || env.Error.Code != "parse" {
				t.Fatalf("error = %+v, stdout = %s, stderr = %s", env.Error, stdout, stderr)
			}
			if !strings.Contains(env.Error.Message, "repos.toml") {
				t.Fatalf("message = %q", env.Error.Message)
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(after) != tc.body {
				t.Fatalf("repos.toml changed:\n%s", after)
			}
		})
	}
}

func TestRepoAddJSONReportsConflict(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	const gitURL = "git@github.com:org/jobforge.git"
	if _, stderr, code := runPK(t, home, "repo", "add", "jobforge", "--git-url", gitURL); code != 0 {
		t.Fatalf("add: exit %d\n%s", code, stderr)
	}
	before, err := os.ReadFile(filepath.Join(home, "repos.toml"))
	if err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runPK(t, home, "repo", "add", "--json", "other", "--git-url", "ssh://git@github.com/org/jobforge.git")
	if code != 1 {
		t.Fatalf("exit = %d, want 1\n%s", code, stdout)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "conflict" || !strings.Contains(env.Error.Message, "jobforge") {
		t.Fatalf("error = %+v", env.Error)
	}
	after, err := os.ReadFile(filepath.Join(home, "repos.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("wrote on conflict:\n%s", after)
	}
}

func TestJSONUsageNamesCommands(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	stdout, stderr, code := runPK(t, home, "--json")
	if code != 2 {
		t.Fatalf("exit = %d, want 2\n%s\n%s", code, stdout, stderr)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "usage" {
		t.Fatalf("error = %+v", env.Error)
	}
	for _, line := range []string{
		"\n  repo add ",
		"\n  repo list\n",
		"\n  repo info ",
		"\n  new ",
		"\n  list ",
		"\n  show ",
		"\n  update ",
		"\n  tag create ",
		"\n  tag list ",
		"\n  tag delete ",
		"\n  search ",
		"\n  promote ",
		"\n  reindex\n",
	} {
		if !strings.Contains(env.Error.Message, line) {
			t.Errorf("usage missing %q\n%s", line, env.Error.Message)
		}
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("usage created PARKWAY_HOME: %v", err)
	}
}

func TestRepoAddRejectsUnknownFlag(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	stdout, stderr, code := runPK(t, home, "--json", "repo", "add", "jobforge", "--tag", "queue", "--git-url", "git@github.com:org/jobforge.git")
	if code != 2 {
		t.Fatalf("exit = %d, want 2\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "usage" || !strings.Contains(env.Error.Message, "--tag") {
		t.Fatalf("error = %+v", env.Error)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("unknown flag created PARKWAY_HOME: %v", err)
	}
}

func TestRepoAddAcceptsGitURLEqualsForm(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	const gitURL = "git@github.com:org/jobforge.git"
	stdout, stderr, code := runPK(t, home, "repo", "add", "jobforge", "--git-url="+gitURL)
	if code != 0 {
		t.Fatalf("exit = %d\n%s", code, stderr)
	}
	if stdout != "jobforge\t"+gitURL+"\n" {
		t.Fatalf("stdout = %q", stdout)
	}
}

func TestRepoAddStoresTypedSpelling(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	const typed = "  git@github.com:org/jobforge.git"
	if _, stderr, code := runPK(t, home, "repo", "add", "jobforge", "--git-url", typed); code != 0 {
		t.Fatalf("add: exit %d\n%s", code, stderr)
	}
	repos := readRepos(t, mustRead(t, filepath.Join(home, "repos.toml")))
	if len(repos) != 1 || repos[0].GitURL != typed {
		t.Fatalf("stored = %+v", repos)
	}
	const spelling = "ssh://git@github.com/org/jobforge"
	if _, stderr, code := runPK(t, home, "repo", "add", "jobforge", "--git-url", spelling); code != 0 {
		t.Fatalf("respell: exit %d\n%s", code, stderr)
	}
	repos = readRepos(t, mustRead(t, filepath.Join(home, "repos.toml")))
	if len(repos) != 1 || repos[0].GitURL != spelling {
		t.Fatalf("updated = %+v", repos)
	}
}

func TestRepoAddRejectsURLOwnedByAnotherRepo(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	if _, stderr, code := runPK(t, home, "repo", "add", "jobforge", "--git-url", "git@github.com:org/jobforge.git"); code != 0 {
		t.Fatalf("jobforge: %d\n%s", code, stderr)
	}
	const otherURL = "https://github.com/org/auth-service.git"
	if _, stderr, code := runPK(t, home, "repo", "add", "other", "--git-url", otherURL); code != 0 {
		t.Fatalf("other: %d\n%s", code, stderr)
	}
	before := mustRead(t, filepath.Join(home, "repos.toml"))
	stdout, stderr, code := runPK(t, home, "repo", "add", "jobforge", "--git-url", otherURL)
	if code != 1 {
		t.Fatalf("exit = %d, want 1\n%s", code, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q", stdout)
	}
	if !strings.Contains(stderr, "other") {
		t.Fatalf("stderr does not name other:\n%s", stderr)
	}
	after := mustRead(t, filepath.Join(home, "repos.toml"))
	if !bytes.Equal(before, after) {
		t.Fatalf("wrote on conflict:\n%s", after)
	}
}

func TestParkwayHomeModesAndNoTempFiles(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	if _, stderr, code := runPK(t, home, "repo", "add", "jobforge", "--git-url", "git@github.com:org/jobforge.git"); code != 0 {
		t.Fatalf("add: %d\n%s", code, stderr)
	}
	assertMode(t, home, 0o700)
	assertMode(t, filepath.Join(home, "repos.toml"), 0o600)
	assertMode(t, filepath.Join(home, "parkway.lock"), 0o600)
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if strings.Join(names, ",") != "parkway.lock,repos.toml" {
		t.Errorf("home entries = %v", names)
	}
}

func TestDefaultHomeIsDotParkway(t *testing.T) {
	base := t.TempDir()
	stdout, stderr, code := runEnv(t, []string{"HOME=" + base, "USERPROFILE=" + base}, "repo", "add", "jobforge", "--git-url", "git@github.com:org/jobforge.git")
	if code != 0 {
		t.Fatalf("exit = %d\n%s", code, stderr)
	}
	if stdout == "" {
		t.Fatal("empty stdout")
	}
	if _, err := os.Stat(filepath.Join(base, ".parkway", "repos.toml")); err != nil {
		t.Fatal(err)
	}
}

func TestFailedWriteLeavesPreviousReposToml(t *testing.T) {
	// Mode 0555 does not deny creates when the process is root (CAP_DAC_OVERRIDE).
	if os.Geteuid() == 0 {
		t.Skip("write denial depends on DAC, which euid 0 bypasses")
	}
	home := filepath.Join(t.TempDir(), "parkway")
	if _, stderr, code := runPK(t, home, "repo", "add", "jobforge", "--git-url", "git@github.com:org/jobforge.git"); code != 0 {
		t.Fatalf("add: %d\n%s", code, stderr)
	}
	before := mustRead(t, filepath.Join(home, "repos.toml"))
	if err := os.Chmod(home, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		os.Chmod(home, 0o700)
	})
	stdout, stderr, code := runPK(t, home, "--json", "repo", "add", "other", "--git-url", "https://github.com/org/other.git")
	if code != 1 {
		t.Fatalf("exit = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.OK || env.Error == nil || env.Error.Message == "" {
		t.Fatalf("error = %+v", env.Error)
	}
	after := mustRead(t, filepath.Join(home, "repos.toml"))
	if !bytes.Equal(before, after) {
		t.Fatalf("previous file was replaced:\n%s", after)
	}
}

func TestRepoAddHoldsLockForTheMutation(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(home, "parkway.lock")
	f, err := os.OpenFile(lockPath, os.O_RDWR|os.O_CREATE, 0o600)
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
			[]string{"repo", "add", "jobforge", "--git-url", "git@github.com:org/jobforge.git"},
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
		t.Fatalf("add finished while lock held: exit %d\n%s\n%s", code, stdout, stderr)
	case <-time.After(300 * time.Millisecond):
	}
	if _, err := os.Stat(filepath.Join(home, "repos.toml")); !os.IsNotExist(err) {
		t.Fatal("repos.toml written while lock held")
	}
	release()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("add did not finish after the lock was released")
	}
	if code != 0 {
		t.Fatalf("exit = %d\n%s", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(home, "repos.toml")); err != nil {
		t.Fatal(err)
	}
}

func TestRepoAddRequiresIDAndGitURL(t *testing.T) {
	home := t.TempDir()
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"repo", "add"}, "repo id is required"},
		{[]string{"repo", "add", "jobforge"}, "--git-url is required"},
		{[]string{"repo", "add", "--git-url", "git@github.com:org/jobforge.git"}, "repo id is required"},
		{[]string{"repo", "add", "jobforge", "--git-url"}, "--git-url requires a value"},
		{[]string{"repo", "add", "jobforge", "extra", "--git-url", "git@github.com:org/jobforge.git"}, "unexpected argument"},
	}
	for _, tc := range cases {
		t.Run(subtestToken(tc.args), func(t *testing.T) {
			stdout, stderr, code := runPK(t, home, tc.args...)
			if code != 2 {
				t.Fatalf("exit = %d, want 2\nstderr:\n%s", code, stderr)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty", stdout)
			}
			if !strings.Contains(stderr, tc.want) {
				t.Fatalf("stderr missing %q\n%s", tc.want, stderr)
			}
		})
	}
}

type repoRow struct {
	ID     string `toml:"id"`
	GitURL string `toml:"git_url"`
}

type envelope struct {
	OK       bool            `json:"ok"`
	Warnings json.RawMessage `json:"warnings"`
	Error    *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func decodeEnv(t *testing.T, stdout string) envelope {
	t.Helper()
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stdout), &top); err != nil {
		t.Fatalf("unmarshal %q: %v", stdout, err)
	}
	if _, ok := top["data"]; ok {
		t.Fatalf("failure envelope includes data: %s", stdout)
	}
	var env envelope
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatalf("unmarshal %q: %v", stdout, err)
	}
	if string(bytes.TrimSpace(env.Warnings)) != "[]" {
		t.Fatalf("warnings = %s", env.Warnings)
	}
	return env
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func assertMode(t *testing.T, path string, perm os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != perm {
		t.Fatalf("%s mode = %o, want %o", path, got, perm)
	}
}

func readRepos(t *testing.T, data []byte) []repoRow {
	t.Helper()
	var doc struct {
		Repos []repoRow `toml:"repos"`
	}
	if err := toml.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Repos
}

func TestUnimplementedCommandIsUsage(t *testing.T) {
	home := t.TempDir()
	commands := [][]string{
		{"nope"},
		{"repo"},
	}
	for _, args := range commands {
		t.Run(subtestToken(args), func(t *testing.T) {
			stdout, stderr, code := runPK(t, home, args...)
			if code != 2 {
				t.Fatalf("exit = %d, want 2\nstderr:\n%s", code, stderr)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty", stdout)
			}
			if stderr == "" {
				t.Fatal("stderr empty, want usage")
			}
		})
	}
}

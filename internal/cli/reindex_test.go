package cli_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/geraldthewes/parkway/internal/cli"
	"github.com/geraldthewes/parkway/internal/registry"
)

func TestReindexReportsTicketAndRepoCounts(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})

	stdout, stderr, code := runPK(t, home, "reindex")
	if code != 0 {
		t.Fatalf("exit = %d, want 0\nstderr:\n%s", code, stderr)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	if stdout != "tickets: 1\nrepos: 1\n" {
		t.Fatalf("stdout = %q, want %q", stdout, "tickets: 1\nrepos: 1\n")
	}
	if got := indexTitles(t, home); len(got) != 1 || got["jobforge-00000001-ticket"] != "Retry storm" {
		t.Fatalf("index = %+v", got)
	}

	stdout, stderr, code = runPK(t, home, "--json", "reindex")
	if code != 0 || stderr != "" {
		t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
	const want = `{"ok":true,"warnings":[],"data":{"tickets":1,"repos":1}}` + "\n"
	if stdout != want {
		t.Fatalf("stdout = %q, want %q", stdout, want)
	}
	var env struct {
		OK   bool `json:"ok"`
		Data struct {
			Tickets int `json:"tickets"`
			Repos   int `json:"repos"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatal(err)
	}
	if !env.OK || env.Data.Tickets != 1 || env.Data.Repos != 1 {
		t.Fatalf("data = %+v", env.Data)
	}

	listed, stderr, code := runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || listed != "jobforge-00000001-ticket  open  -  -  Retry storm\n" {
		t.Fatalf("list = %q exit %d\n%s", listed, code, stderr)
	}
	shown, stderr, code := runPK(t, home, "show", "jobforge-00000001-ticket")
	if code != 0 || stderr != "" || shown != string(mustRead(t, filepath.Join(home, "issues", "jobforge", "jobforge-00000001-ticket.md"))) {
		t.Fatalf("show exit %d\nstdout %q\nstderr %s", code, shown, stderr)
	}
}

func TestReindexCountsReposWithoutFiles(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	if _, stderr, code := runPK(t, home, "repo", "add", "other", "--git-url", "https://github.com/org/other.git"); code != 0 {
		t.Fatalf("add other: exit %d\n%s", code, stderr)
	}
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000002-ticket", Repo: "jobforge", Title: "Second", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})

	stdout, stderr, code := runPK(t, home, "reindex")
	if code != 0 || stderr != "" || stdout != "tickets: 2\nrepos: 2\n" {
		t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "reindex", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
	const want = `{"ok":true,"warnings":[],"data":{"tickets":2,"repos":2}}` + "\n"
	if stdout != want {
		t.Fatalf("stdout = %q, want %q", stdout, want)
	}
}

func TestReindexIndexesHandWrittenFileWithoutChangingRegistry(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	before := mustRead(t, filepath.Join(home, "repos.toml"))
	hand := writeTicket(t, home, ticketDoc{
		ID: "jobforge-0000001j-ticket", Repo: "jobforge", Title: "Hand written", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	handBefore := mustRead(t, hand)

	stdout, stderr, code := runPK(t, home, "reindex")
	if code != 0 || stderr != "" || stdout != "tickets: 1\nrepos: 1\n" {
		t.Fatalf("stdout = %q exit %d\nstderr %q", stdout, code, stderr)
	}
	if after := mustRead(t, filepath.Join(home, "repos.toml")); !bytes.Equal(before, after) {
		t.Fatalf("repos.toml changed\n%s", after)
	}
	if got := indexTitles(t, home); got["jobforge-0000001j-ticket"] != "Hand written" {
		t.Fatalf("index = %+v", got)
	}

	stdout, stderr, code = runPK(t, home, "new", "jobforge", "After repair")
	if code != 0 || stderr != "" {
		t.Fatalf("new exit %d\n%s\n%s", code, stdout, stderr)
	}
	id := printedID(t, stdout, "after-repair")
	if id == "jobforge-0000001j-ticket" {
		t.Fatal("new reused the hand-written id")
	}
	if after := mustRead(t, hand); !bytes.Equal(handBefore, after) {
		t.Fatal("hand-written file changed")
	}
	if _, err := os.Stat(ticketFile(home, id)); err != nil {
		t.Fatal(err)
	}
}

func TestReindexIndexFailureLeavesTheHandWrittenFile(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	before := mustRead(t, filepath.Join(home, "repos.toml"))
	hand := writeTicket(t, home, ticketDoc{
		ID: "jobforge-0000001j-ticket", Repo: "jobforge", Title: "Hand written", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	handBefore := mustRead(t, hand)
	if err := os.Mkdir(filepath.Join(home, "index.sqlite"), 0o700); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runPK(t, home, "reindex")
	if code == 0 {
		t.Fatalf("exit = 0, want failure\nstdout:\n%s\nstderr:\n%s", stdout, stderr)
	}
	if after := mustRead(t, filepath.Join(home, "repos.toml")); !bytes.Equal(before, after) {
		t.Fatal("repos.toml changed")
	}
	if after := mustRead(t, hand); !bytes.Equal(handBefore, after) {
		t.Fatal("hand-written file changed")
	}
	if err := os.RemoveAll(filepath.Join(home, "index.sqlite")); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code = runPK(t, home, "new", "jobforge", "After index failure")
	if code != 0 || stderr != "" {
		t.Fatalf("new = %q exit %d\n%s", stdout, code, stderr)
	}
	id := printedID(t, stdout, "after-index-failure")
	if id == "jobforge-0000001j-ticket" {
		t.Fatal("new reused the hand-written id")
	}
	if after := mustRead(t, hand); !bytes.Equal(handBefore, after) {
		t.Fatal("hand-written file changed")
	}
}

func TestReindexProjectionFailureNamesTheTicket(t *testing.T) {
	home, id := homeWithUnprojectableTicket(t)

	stdout, stderr, code := runPK(t, home, "reindex")
	if code != 1 || stdout != "" {
		t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "ticket "+id) {
		t.Errorf("stderr = %q, want ticket %s", stderr, id)
	}
	if got := indexTitles(t, home); got[id] != "Retry storm" {
		t.Errorf("index = %+v, want %s recorded", got, id)
	}

	home, id = homeWithUnprojectableTicket(t)
	stdout, stderr, code = runPK(t, home, "--json", "reindex")
	if code != 1 || stderr != "" {
		t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "io" || !strings.Contains(env.Error.Message, "ticket "+id) {
		t.Errorf("error = %+v, want io naming ticket %s", env.Error, id)
	}
	if got := indexTitles(t, home); got[id] != "Retry storm" {
		t.Errorf("index = %+v, want %s recorded", got, id)
	}
}

func TestReindexRejectsUnregisteredDirectory(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Kept", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	if _, stderr, code := runPK(t, home, "list", "jobforge"); code != 0 {
		t.Fatalf("list: exit %d\n%s", code, stderr)
	}
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0000001j-ticket", Repo: "jobforge", Title: "Would advance", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	plant(t, home, "issues/stray/stray-0001.md", "not a ticket\n")
	before := mustRead(t, filepath.Join(home, "repos.toml"))
	indexed := indexTitles(t, home)

	stdout, stderr, code := runPK(t, home, "reindex")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "issues/stray") || strings.Contains(stderr, "stray-0001") {
		t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	stdout, stderr, code = runPK(t, home, "--json", "reindex")
	if code != 1 || stderr != "" {
		t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, "issues/stray") || strings.Contains(env.Error.Message, "stray-0001") {
		t.Fatalf("error = %+v", env.Error)
	}
	if after := mustRead(t, filepath.Join(home, "repos.toml")); string(after) != string(before) {
		t.Fatalf("repos.toml changed\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if got := indexTitles(t, home); len(got) != 1 || got["jobforge-00000001-ticket"] != indexed["jobforge-00000001-ticket"] || got["jobforge-0000001j-ticket"] != "" {
		t.Fatalf("index = %+v, want only the previous row %+v", got, indexed)
	}
}

func TestReindexRejectsNonCanonicalFilename(t *testing.T) {
	cases := []struct {
		name string
		rel  string
		want string
	}{
		{name: "unpadded", rel: "issues/jobforge/jobforge-1.md", want: "issues/jobforge/jobforge-1.md"},
		{name: "notes", rel: "issues/jobforge/notes.md", want: "issues/jobforge/notes.md"},
		{name: "directory", rel: "issues/jobforge/extra/nope.md", want: "issues/jobforge/extra"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "parkway")
			addJobforge(t, home)
			writeTicket(t, home, ticketDoc{
				ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Kept", Status: "open",
				CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
			})
			if _, stderr, code := runPK(t, home, "list", "jobforge"); code != 0 {
				t.Fatalf("list: exit %d\n%s", code, stderr)
			}
			writeTicket(t, home, ticketDoc{
				ID: "jobforge-0000001j-ticket", Repo: "jobforge", Title: "Would advance", Status: "open",
				CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
			})
			plant(t, home, tc.rel, "not a ticket\n")
			before := mustRead(t, filepath.Join(home, "repos.toml"))

			stdout, stderr, code := runPK(t, home, "reindex")
			if code != 1 || stdout != "" || !strings.Contains(stderr, tc.want) {
				t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
			}
			stdout, stderr, code = runPK(t, home, "--json", "reindex")
			if code != 1 || stderr != "" {
				t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
			}
			env := decodeEnv(t, stdout)
			if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, tc.want) {
				t.Fatalf("error = %+v", env.Error)
			}
			if after := mustRead(t, filepath.Join(home, "repos.toml")); string(after) != string(before) {
				t.Fatalf("repos.toml changed\nbefore:\n%s\nafter:\n%s", before, after)
			}
			if got := indexTitles(t, home); len(got) != 1 || got["jobforge-00000001-ticket"] != "Kept" {
				t.Fatalf("index = %+v", got)
			}
		})
	}
}

func TestReindexRejectsTicketReadFailure(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{
			name: "id disagrees",
			body: "---\nid: jobforge-00000001-ticket\nrepo: jobforge\ntitle: Bad\nstatus: open\ncreated_at: " + stamp + "\nupdated_at: " + stamp + "\n---\n\n",
		},
		{
			name: "not frontmatter",
			body: "not a ticket\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "parkway")
			addJobforge(t, home)
			writeTicket(t, home, ticketDoc{
				ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Kept", Status: "open",
				CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
			})
			if _, stderr, code := runPK(t, home, "list", "jobforge"); code != 0 {
				t.Fatalf("list: exit %d\n%s", code, stderr)
			}
			writeTicket(t, home, ticketDoc{
				ID: "jobforge-0000001j-ticket", Repo: "jobforge", Title: "Would advance", Status: "open",
				CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
			})
			const rel = "issues/jobforge/jobforge-00000002-ticket.md"
			plant(t, home, rel, tc.body)
			before := mustRead(t, filepath.Join(home, "repos.toml"))

			stdout, stderr, code := runPK(t, home, "reindex")
			if code != 1 || stdout != "" || !strings.Contains(stderr, rel) {
				t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
			}
			stdout, stderr, code = runPK(t, home, "--json", "reindex")
			if code != 1 || stderr != "" {
				t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
			}
			env := decodeEnv(t, stdout)
			if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, rel) {
				t.Fatalf("error = %+v", env.Error)
			}
			if after := mustRead(t, filepath.Join(home, "repos.toml")); string(after) != string(before) {
				t.Fatalf("repos.toml changed\nbefore:\n%s\nafter:\n%s", before, after)
			}
			if got := indexTitles(t, home); len(got) != 1 || got["jobforge-00000001-ticket"] != "Kept" {
				t.Fatalf("index = %+v", got)
			}
		})
	}
}

func TestReindexRebuildsTicketWhenSizeAndMtimeMatch(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	when := mustTime(t, stamp)
	path := writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Alpha", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Mtime: when, Body: "body\n",
	})
	stdout, stderr, code := runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket  open  -  -  Alpha\n" {
		t.Fatalf("list = %q exit %d\n%s", stdout, code, stderr)
	}
	text := string(mustRead(t, path))
	edited := strings.Replace(text, "title: Alpha\n", "title: Bravo\n", 1)
	if edited == text || len(edited) != len(text) {
		t.Fatalf("edit did not keep the file size\nbefore %d\nafter %d\n%s", len(text), len(edited), text)
	}
	if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket  open  -  -  Alpha\n" {
		t.Fatalf("refresh saw the edit: %q exit %d\n%s", stdout, code, stderr)
	}

	stdout, stderr, code = runPK(t, home, "reindex")
	if code != 0 || stderr != "" || stdout != "tickets: 1\nrepos: 1\n" {
		t.Fatalf("reindex stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket  open  -  -  Alpha\n" {
		t.Fatalf("list after reindex = %q exit %d\n%s", stdout, code, stderr)
	}
	if strings.Contains(string(mustRead(t, path)), "title: Bravo\n") {
		t.Fatal("reindex left the hand edit in the ticket file")
	}
	shown, stderr, code := runPK(t, home, "show", "jobforge-00000001-ticket")
	if code != 0 || stderr != "" || !strings.Contains(shown, "title: Alpha\n") {
		t.Fatalf("show exit %d\nstdout %q\nstderr %s", code, shown, stderr)
	}
}

func TestReindexDropsTicketWhoseFileIsGone(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	when := mustTime(t, stamp)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Kept", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Mtime: when, Body: "body\n",
	})
	gone := writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000002-ticket", Repo: "jobforge", Title: "Gone", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Mtime: when, Body: "body\n",
	})
	stdout, stderr, code := runPK(t, home, "list", "jobforge")
	const both = "jobforge-00000001-ticket  open  -  -  Kept\njobforge-00000002-ticket  open  -  -  Gone\n"
	if code != 0 || stderr != "" || stdout != both {
		t.Fatalf("list = %q exit %d\n%s", stdout, code, stderr)
	}
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code = runPK(t, home, "reindex")
	if code != 0 || stderr != "" || stdout != "tickets: 2\nrepos: 1\n" {
		t.Fatalf("reindex stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	if got := indexTitles(t, home); len(got) != 2 || got["jobforge-00000001-ticket"] != "Kept" || got["jobforge-00000002-ticket"] != "Gone" {
		t.Fatalf("index = %+v", got)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || stdout != both {
		t.Fatalf("list = %q exit %d\n%s", stdout, code, stderr)
	}
	if _, err := os.Stat(gone); err != nil {
		t.Fatalf("reindex did not restore the ticket file: %v", err)
	}
	stdout, stderr, code = runPK(t, home, "show", "jobforge-00000002-ticket")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "title: Gone\n") {
		t.Fatalf("show exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
}

func TestReindexRejectsHyphenatedRepoID(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	seedRepos(t, home, "[[repos]]\nid = \"job-forge\"\ngit_url = \"git@github.com:org/job-forge.git\"\n")
	stdout, stderr, code := runPK(t, home, "--json", "reindex")
	if code != 1 || stderr != "" {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, "job-forge") {
		t.Fatalf("error = %+v", env.Error)
	}
	if _, err := os.Stat(filepath.Join(home, "index.sqlite")); !os.IsNotExist(err) {
		t.Fatalf("index created: %v", err)
	}
}

func TestReindexRejectsLooseFileUnderIssues(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0000001j-ticket", Repo: "jobforge", Title: "Would advance", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	plant(t, home, "issues/notes.md", "not a ticket\n")
	before := mustRead(t, filepath.Join(home, "repos.toml"))

	stdout, stderr, code := runPK(t, home, "--json", "reindex")
	if code != 1 || stderr != "" {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, "issues/notes.md") {
		t.Fatalf("error = %+v", env.Error)
	}
	if after := mustRead(t, filepath.Join(home, "repos.toml")); string(after) != string(before) {
		t.Fatalf("repos.toml changed\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if _, err := os.Stat(filepath.Join(home, "index.sqlite")); !os.IsNotExist(err) {
		t.Fatalf("index.sqlite created on parse error: %v", err)
	}
}

func TestReindexBrokenRegistryDoesNotReplaceIndex(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Kept", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	if _, stderr, code := runPK(t, home, "list", "jobforge"); code != 0 {
		t.Fatalf("list: exit %d\n%s", code, stderr)
	}
	const broken = "[[repos\n"
	if err := os.WriteFile(filepath.Join(home, "repos.toml"), []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runPK(t, home, "--json", "reindex")
	if code != 1 || stderr != "" {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, "repos.toml") {
		t.Fatalf("error = %+v", env.Error)
	}
	if string(mustRead(t, filepath.Join(home, "repos.toml"))) != broken {
		t.Fatal("repos.toml changed")
	}
	if got := indexTitles(t, home); len(got) != 1 || got["jobforge-00000001-ticket"] != "Kept" {
		t.Fatalf("index = %+v", got)
	}
}

func TestReindexRejectsUnexpectedArguments(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	before := mustRead(t, filepath.Join(home, "repos.toml"))
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"reindex", "extra"}, "unexpected argument"},
		{[]string{"reindex", "--force"}, "unknown flag --force"},
		{[]string{"--json", "reindex", "extra"}, "unexpected argument"},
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
					t.Fatalf("stderr = %q", stderr)
				}
				env := decodeEnv(t, stdout)
				if env.Error == nil || env.Error.Code != "usage" || !strings.Contains(env.Error.Message, tc.want) {
					t.Fatalf("error = %+v", env.Error)
				}
				return
			}
			if stdout != "" || !strings.Contains(stderr, tc.want) {
				t.Fatalf("stdout %q\nstderr %s", stdout, stderr)
			}
		})
	}
	if after := mustRead(t, filepath.Join(home, "repos.toml")); string(after) != string(before) {
		t.Fatalf("repos.toml changed\n%s", after)
	}
	if _, err := os.Stat(filepath.Join(home, "index.sqlite")); !os.IsNotExist(err) {
		t.Fatalf("usage created index.sqlite: %v", err)
	}
}

func TestReindexHoldsLockForTheMutation(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0000001j-ticket", Repo: "jobforge", Title: "Hand written", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	lockPath := filepath.Join(home, "parkway.lock")
	f, err := os.OpenFile(lockPath, os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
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
	t.Cleanup(release)

	// The flock is a real system call. The wait, poll, and deadline use the bubble clock.
	synctest.Test(t, func(t *testing.T) {
		probed := make(chan struct{})
		registry.SetLockProbe(func() { close(probed) })
		t.Cleanup(func() { registry.SetLockProbe(nil) })

		done := make(chan struct{})
		var stdout, stderr string
		var code int
		go func() {
			var out, errb bytes.Buffer
			code = cli.Run([]string{"reindex"}, []string{"PARKWAY_HOME=" + home}, &out, &errb)
			stdout = out.String()
			stderr = errb.String()
			close(done)
		}()

		indexPath := filepath.Join(home, "index.sqlite")
		deadline := time.NewTimer(30 * time.Second)
		defer deadline.Stop()
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-probed:
				if _, err := os.Stat(indexPath); !os.IsNotExist(err) {
					t.Fatalf("index.sqlite written while lock held: %v", err)
				}
				release()
				select {
				case <-done:
				case <-time.After(30 * time.Second):
					t.Fatal("reindex did not finish after the lock was released")
				}
				if code != 0 || stderr != "" || stdout != "tickets: 1\nrepos: 1\n" {
					t.Fatalf("stdout = %q exit %d\nstderr %q", stdout, code, stderr)
				}
				return
			case <-done:
				t.Fatalf("reindex finished while lock held: exit %d\n%s\n%s", code, stdout, stderr)
			case <-ticker.C:
				if _, err := os.Stat(indexPath); !os.IsNotExist(err) {
					t.Fatalf("index.sqlite written while lock held: %v", err)
				}
			case <-deadline.C:
				t.Fatal("reindex did not acquire the lock")
			}
		}
	})
}

// homeWithUnprojectableTicket registers a Repo and appends a create op whose
// projection filename is longer than NAME_MAX (255). The index path still
// fits, so reindex rebuilds the index and then fails in WriteProjected.
func homeWithUnprojectableTicket(t *testing.T) (home, id string) {
	t.Helper()
	repo := strings.Repeat("a", 200)
	slug := strings.Repeat("b", 43)
	id = repo + "-00000001-" + slug
	if len(id+".md") <= 255 {
		t.Fatalf("filename length %d, want > 255", len(id+".md"))
	}
	home = filepath.Join(t.TempDir(), "parkway")
	if _, stderr, code := runPK(t, home, "repo", "add", repo, "--git-url", "git@github.com:org/jobforge.git"); code != 0 {
		t.Fatalf("add: exit %d\n%s", code, stderr)
	}
	recordFixture(t, home, ticketDoc{
		ID: id, Repo: repo, Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	return home, id
}

func indexTitles(t *testing.T, home string) map[string]string {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(home, "index.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT id, title FROM tickets ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, title string
		if err := rows.Scan(&id, &title); err != nil {
			t.Fatal(err)
		}
		out[id] = title
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

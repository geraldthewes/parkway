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
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/geraldthewes/parkway/internal/cli"
)

func TestReindexReportsTicketAndRepoCounts(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	setNextID(t, home, "jobforge", 2)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0001", Repo: "jobforge", Title: "Retry storm", Status: "open",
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
		t.Fatalf("stdout = %q", stdout)
	}
	if got := indexTitles(t, home); len(got) != 1 || got["jobforge-0001"] != "Retry storm" {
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
	if code != 0 || stderr != "" || listed != "jobforge-0001\topen\t-\tRetry storm\n" {
		t.Fatalf("list = %q exit %d\n%s", listed, code, stderr)
	}
	shown, stderr, code := runPK(t, home, "show", "jobforge-0001")
	if code != 0 || stderr != "" || shown != string(mustRead(t, filepath.Join(home, "issues", "jobforge", "jobforge-0001.md"))) {
		t.Fatalf("show exit %d\nstdout %q\nstderr %s", code, shown, stderr)
	}
}

func TestReindexCountsReposWithoutFiles(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	if _, stderr, code := runPK(t, home, "repo", "add", "other", "--git-url", "https://github.com/org/other.git"); code != 0 {
		t.Fatalf("add other: exit %d\n%s", code, stderr)
	}
	setNextID(t, home, "jobforge", 3)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0001", Repo: "jobforge", Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0002", Repo: "jobforge", Title: "Second", Status: "open",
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

func TestReindexAdvancesCounterPastHandWrittenSequence(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	setNextID(t, home, "jobforge", 3)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0050", Repo: "jobforge", Title: "Hand written", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})

	stdout, stderr, code := runPK(t, home, "reindex")
	if code != 0 {
		t.Fatalf("exit = %d, want 0\nstderr:\n%s", code, stderr)
	}
	if stderr != "warning: counter_advanced\n" {
		t.Fatalf("stderr = %q", stderr)
	}
	if stdout != "tickets: 1\nrepos: 1\n" {
		t.Fatalf("stdout = %q", stdout)
	}
	if got := nextID(t, home, "jobforge"); got != 51 {
		t.Fatalf("next_id = %d, want 51", got)
	}
	if got := indexTitles(t, home); got["jobforge-0050"] != "Hand written" {
		t.Fatalf("index = %+v", got)
	}

	setNextID(t, home, "jobforge", 3)
	stdout, stderr, code = runPK(t, home, "--json", "reindex")
	if code != 0 {
		t.Fatalf("json exit = %d\n%s\n%s", code, stdout, stderr)
	}
	if stderr != "warning: counter_advanced\n" {
		t.Fatalf("json stderr = %q", stderr)
	}
	var env struct {
		OK       bool     `json:"ok"`
		Warnings []string `json:"warnings"`
		Data     struct {
			Tickets int `json:"tickets"`
			Repos   int `json:"repos"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatalf("unmarshal %s: %v", stdout, err)
	}
	if !env.OK || len(env.Warnings) != 1 || env.Warnings[0] != "counter_advanced" || env.Data.Tickets != 1 || env.Data.Repos != 1 {
		t.Fatalf("envelope = %+v\n%s", env, stdout)
	}
	if strings.Contains(stdout, "warning:") {
		t.Fatalf("json warnings include the stderr prefix: %s", stdout)
	}
	if got := nextID(t, home, "jobforge"); got != 51 {
		t.Fatalf("next_id = %d, want 51", got)
	}

	listed, stderr, code := runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || listed != "jobforge-0050\topen\t-\tHand written\n" {
		t.Fatalf("list = %q exit %d\n%s", listed, code, stderr)
	}
	shown, stderr, code := runPK(t, home, "show", "jobforge-50")
	if code != 0 || stderr != "" || !strings.Contains(shown, "title: Hand written\n") {
		t.Fatalf("show exit %d\nstdout %q\nstderr %s", code, shown, stderr)
	}
}

func TestReindexRepairFeedsNewPastHandWrittenFile(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	setNextID(t, home, "jobforge", 3)
	hand := writeTicket(t, home, ticketDoc{
		ID: "jobforge-0050", Repo: "jobforge", Title: "Hand written", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	before := mustRead(t, hand)

	stdout, stderr, code := runPK(t, home, "reindex")
	if code != 0 {
		t.Fatalf("exit = %d, want 0\nstderr:\n%s", code, stderr)
	}
	if stderr != "warning: counter_advanced\n" {
		t.Fatalf("stderr = %q", stderr)
	}
	if got := nextID(t, home, "jobforge"); got != 51 {
		t.Fatalf("next_id = %d, want 51", got)
	}

	stdout, stderr, code = runPK(t, home, "new", "jobforge", "After repair")
	if code != 0 || stderr != "" || stdout != "jobforge-0051\n" {
		t.Fatalf("new = %q exit %d\n%s", stdout, code, stderr)
	}
	if after := mustRead(t, hand); !bytes.Equal(before, after) {
		t.Fatalf("jobforge-0050.md changed\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestReindexIndexFailureDoesNotReuseHandWrittenID(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	setNextID(t, home, "jobforge", 50)
	hand := writeTicket(t, home, ticketDoc{
		ID: "jobforge-0050", Repo: "jobforge", Title: "Hand written", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	before := mustRead(t, hand)
	if err := os.Mkdir(filepath.Join(home, "index.sqlite"), 0o700); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runPK(t, home, "reindex")
	if code == 0 {
		t.Fatalf("exit = 0, want failure\nstdout:\n%s\nstderr:\n%s", stdout, stderr)
	}
	if got := nextID(t, home, "jobforge"); got != 51 {
		t.Fatalf("next_id = %d, want 51", got)
	}
	if err := os.RemoveAll(filepath.Join(home, "index.sqlite")); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code = runPK(t, home, "new", "jobforge", "After index failure")
	if code != 0 || stderr != "" || stdout != "jobforge-0051\n" {
		t.Fatalf("new = %q exit %d\n%s", stdout, code, stderr)
	}
	if after := mustRead(t, hand); !bytes.Equal(before, after) {
		t.Fatalf("jobforge-0050.md changed\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestReindexDoesNotLowerCounter(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	setNextID(t, home, "jobforge", 15)
	before := mustRead(t, filepath.Join(home, "repos.toml"))
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0010", Repo: "jobforge", Title: "Ten", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0012", Repo: "jobforge", Title: "Twelve", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})

	stdout, stderr, code := runPK(t, home, "reindex")
	if code != 0 || stderr != "" || stdout != "tickets: 2\nrepos: 1\n" {
		t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	if after := mustRead(t, filepath.Join(home, "repos.toml")); string(after) != string(before) {
		t.Fatalf("repos.toml changed\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if got := nextID(t, home, "jobforge"); got != 15 {
		t.Fatalf("next_id = %d, want 15", got)
	}
}

func TestReindexAdvancesOnceToGreatestSequence(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	setNextID(t, home, "jobforge", 15)
	for _, doc := range []ticketDoc{
		{ID: "jobforge-0010", Title: "Ten"},
		{ID: "jobforge-0020", Title: "Twenty"},
		{ID: "jobforge-0012", Title: "Twelve"},
	} {
		doc.Repo = "jobforge"
		doc.Status = "open"
		doc.CreatedAt = stamp
		doc.UpdatedAt = stamp
		doc.Body = "body\n"
		writeTicket(t, home, doc)
	}

	stdout, stderr, code := runPK(t, home, "reindex")
	if code != 0 {
		t.Fatalf("exit = %d\n%s", code, stderr)
	}
	if stderr != "warning: counter_advanced\n" {
		t.Fatalf("stderr = %q", stderr)
	}
	if stdout != "tickets: 3\nrepos: 1\n" {
		t.Fatalf("stdout = %q", stdout)
	}
	if got := nextID(t, home, "jobforge"); got != 21 {
		t.Fatalf("next_id = %d, want 21", got)
	}
}

func TestReindexAdvancesWhenSequenceEqualsCounter(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	setNextID(t, home, "jobforge", 20)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0020", Repo: "jobforge", Title: "Equal", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})

	stdout, stderr, code := runPK(t, home, "reindex")
	if code != 0 || stderr != "warning: counter_advanced\n" || stdout != "tickets: 1\nrepos: 1\n" {
		t.Fatalf("stdout = %q exit %d\nstderr %q", stdout, code, stderr)
	}
	if got := nextID(t, home, "jobforge"); got != 21 {
		t.Fatalf("next_id = %d, want 21", got)
	}
}

func TestReindexWarnsOnceForEachAdvancedRepo(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const otherURL = "https://github.com/org/other.git"
	if _, stderr, code := runPK(t, home, "repo", "add", "other", "--git-url", otherURL); code != 0 {
		t.Fatalf("add other: exit %d\n%s", code, stderr)
	}
	setNextID(t, home, "jobforge", 3)
	setNextID(t, home, "other", 9)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0050", Repo: "jobforge", Title: "High", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	writeTicket(t, home, ticketDoc{
		ID: "other-0002", Repo: "other", Title: "Low", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})

	stdout, stderr, code := runPK(t, home, "reindex")
	if code != 0 || stdout != "tickets: 2\nrepos: 2\n" {
		t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	if stderr != "warning: counter_advanced\n" {
		t.Fatalf("stderr = %q", stderr)
	}
	if got := nextID(t, home, "jobforge"); got != 51 {
		t.Fatalf("jobforge next_id = %d, want 51", got)
	}
	if got := nextID(t, home, "other"); got != 9 {
		t.Fatalf("other next_id = %d, want 9", got)
	}
	repos := readRepos(t, mustRead(t, filepath.Join(home, "repos.toml")))
	if len(repos) != 2 || repos[0].ID != "jobforge" || repos[0].GitURL != jobforgeURL || repos[1].ID != "other" || repos[1].GitURL != otherURL {
		t.Fatalf("repos = %+v", repos)
	}

	setNextID(t, home, "jobforge", 3)
	setNextID(t, home, "other", 2)
	stdout, stderr, code = runPK(t, home, "--json", "reindex")
	if code != 0 {
		t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
	if stderr != "warning: counter_advanced\nwarning: counter_advanced\n" {
		t.Fatalf("stderr = %q", stderr)
	}
	var env struct {
		OK       bool     `json:"ok"`
		Warnings []string `json:"warnings"`
		Data     struct {
			Tickets int `json:"tickets"`
			Repos   int `json:"repos"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatalf("unmarshal %s: %v", stdout, err)
	}
	if !env.OK || len(env.Warnings) != 2 || env.Warnings[0] != "counter_advanced" || env.Warnings[1] != "counter_advanced" {
		t.Fatalf("warnings = %#v\n%s", env.Warnings, stdout)
	}
	if env.Data.Tickets != 2 || env.Data.Repos != 2 {
		t.Fatalf("data = %+v", env.Data)
	}
	if nextID(t, home, "jobforge") != 51 || nextID(t, home, "other") != 3 {
		t.Fatalf("jobforge=%d other=%d", nextID(t, home, "jobforge"), nextID(t, home, "other"))
	}
}

func TestReindexRejectsUnregisteredDirectory(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	setNextID(t, home, "jobforge", 3)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0001", Repo: "jobforge", Title: "Kept", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	if _, stderr, code := runPK(t, home, "list", "jobforge"); code != 0 {
		t.Fatalf("list: exit %d\n%s", code, stderr)
	}
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0050", Repo: "jobforge", Title: "Would advance", Status: "open",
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
	if got := indexTitles(t, home); len(got) != 1 || got["jobforge-0001"] != indexed["jobforge-0001"] || got["jobforge-0050"] != "" {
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
			setNextID(t, home, "jobforge", 3)
			writeTicket(t, home, ticketDoc{
				ID: "jobforge-0001", Repo: "jobforge", Title: "Kept", Status: "open",
				CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
			})
			if _, stderr, code := runPK(t, home, "list", "jobforge"); code != 0 {
				t.Fatalf("list: exit %d\n%s", code, stderr)
			}
			writeTicket(t, home, ticketDoc{
				ID: "jobforge-0050", Repo: "jobforge", Title: "Would advance", Status: "open",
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
			if got := indexTitles(t, home); len(got) != 1 || got["jobforge-0001"] != "Kept" {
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
			body: "---\nid: jobforge-0001\nrepo: jobforge\ntitle: Bad\nstatus: open\ncreated_at: " + stamp + "\nupdated_at: " + stamp + "\n---\n\n",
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
			setNextID(t, home, "jobforge", 3)
			writeTicket(t, home, ticketDoc{
				ID: "jobforge-0001", Repo: "jobforge", Title: "Kept", Status: "open",
				CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
			})
			if _, stderr, code := runPK(t, home, "list", "jobforge"); code != 0 {
				t.Fatalf("list: exit %d\n%s", code, stderr)
			}
			writeTicket(t, home, ticketDoc{
				ID: "jobforge-0050", Repo: "jobforge", Title: "Would advance", Status: "open",
				CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
			})
			const rel = "issues/jobforge/jobforge-0002.md"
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
			if got := indexTitles(t, home); len(got) != 1 || got["jobforge-0001"] != "Kept" {
				t.Fatalf("index = %+v", got)
			}
		})
	}
}

func TestReindexRebuildsTicketWhenSizeAndMtimeMatch(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	setNextID(t, home, "jobforge", 2)
	when := mustTime(t, stamp)
	path := writeTicket(t, home, ticketDoc{
		ID: "jobforge-0001", Repo: "jobforge", Title: "Alpha", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Mtime: when, Body: "body\n",
	})
	stdout, stderr, code := runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || stdout != "jobforge-0001\topen\t-\tAlpha\n" {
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
	if code != 0 || stderr != "" || stdout != "jobforge-0001\topen\t-\tAlpha\n" {
		t.Fatalf("refresh saw the edit: %q exit %d\n%s", stdout, code, stderr)
	}

	stdout, stderr, code = runPK(t, home, "reindex")
	if code != 0 || stderr != "" || stdout != "tickets: 1\nrepos: 1\n" {
		t.Fatalf("reindex stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || stdout != "jobforge-0001\topen\t-\tBravo\n" {
		t.Fatalf("list after reindex = %q exit %d\n%s", stdout, code, stderr)
	}
	shown, stderr, code := runPK(t, home, "show", "jobforge-1")
	if code != 0 || stderr != "" || !strings.Contains(shown, "title: Bravo\n") {
		t.Fatalf("show exit %d\nstdout %q\nstderr %s", code, shown, stderr)
	}
}

func TestReindexDropsTicketWhoseFileIsGone(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	setNextID(t, home, "jobforge", 4)
	when := mustTime(t, stamp)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0001", Repo: "jobforge", Title: "Kept", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Mtime: when, Body: "body\n",
	})
	gone := writeTicket(t, home, ticketDoc{
		ID: "jobforge-0002", Repo: "jobforge", Title: "Gone", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Mtime: when, Body: "body\n",
	})
	stdout, stderr, code := runPK(t, home, "list", "jobforge")
	const both = "jobforge-0001\topen\t-\tKept\njobforge-0002\topen\t-\tGone\n"
	if code != 0 || stderr != "" || stdout != both {
		t.Fatalf("list = %q exit %d\n%s", stdout, code, stderr)
	}
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code = runPK(t, home, "reindex")
	if code != 0 || stderr != "" || stdout != "tickets: 1\nrepos: 1\n" {
		t.Fatalf("reindex stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	if got := indexTitles(t, home); len(got) != 1 || got["jobforge-0001"] != "Kept" {
		t.Fatalf("index = %+v", got)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || stdout != "jobforge-0001\topen\t-\tKept\n" {
		t.Fatalf("list = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "show", "jobforge-0002")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "jobforge-0002") {
		t.Fatalf("show exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
}

func TestReindexAcceptsWideSequence(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	if _, stderr, code := runPK(t, home, "repo", "add", "job-forge", "--git-url", "git@github.com:org/job-forge.git"); code != 0 {
		t.Fatalf("add: exit %d\n%s", code, stderr)
	}
	setNextID(t, home, "job-forge", 3)
	writeTicket(t, home, ticketDoc{
		ID: "job-forge-10000", Repo: "job-forge", Title: "Wide", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})

	stdout, stderr, code := runPK(t, home, "reindex")
	if code != 0 || stderr != "warning: counter_advanced\n" || stdout != "tickets: 1\nrepos: 1\n" {
		t.Fatalf("stdout = %q exit %d\nstderr %q", stdout, code, stderr)
	}
	if got := nextID(t, home, "job-forge"); got != 10001 {
		t.Fatalf("next_id = %d, want 10001", got)
	}
	stdout, stderr, code = runPK(t, home, "list", "job-forge")
	if code != 0 || stderr != "" || stdout != "job-forge-10000\topen\t-\tWide\n" {
		t.Fatalf("list = %q exit %d\n%s", stdout, code, stderr)
	}
	shown, stderr, code := runPK(t, home, "show", "job-forge-10000")
	if code != 0 || stderr != "" || !strings.Contains(shown, "title: Wide\n") {
		t.Fatalf("show exit %d\nstdout %q\nstderr %s", code, shown, stderr)
	}
}

func TestReindexRejectsLooseFileUnderIssues(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	setNextID(t, home, "jobforge", 3)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0050", Repo: "jobforge", Title: "Would advance", Status: "open",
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
	setNextID(t, home, "jobforge", 2)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0001", Repo: "jobforge", Title: "Kept", Status: "open",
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
	if got := indexTitles(t, home); len(got) != 1 || got["jobforge-0001"] != "Kept" {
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
	setNextID(t, home, "jobforge", 3)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0050", Repo: "jobforge", Title: "Hand written", Status: "open",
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

	select {
	case <-done:
		t.Fatalf("reindex finished while lock held: exit %d\n%s\n%s", code, stdout, stderr)
	case <-time.After(300 * time.Millisecond):
	}
	if got := nextID(t, home, "jobforge"); got != 3 {
		t.Fatalf("next_id = %d while lock held", got)
	}
	if _, err := os.Stat(filepath.Join(home, "index.sqlite")); !os.IsNotExist(err) {
		t.Fatalf("index.sqlite written while lock held: %v", err)
	}
	release()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.Now().Add(30 * time.Second)
	finished := false
	for !finished {
		select {
		case <-done:
			finished = true
		case <-ticker.C:
			if !time.Now().Before(deadline) {
				select {
				case <-done:
					finished = true
				default:
					t.Fatal("reindex did not finish after the lock was released")
				}
			}
		}
	}
	ticker.Stop()
	if code != 0 || stderr != "warning: counter_advanced\n" || stdout != "tickets: 1\nrepos: 1\n" {
		t.Fatalf("stdout = %q exit %d\nstderr %q", stdout, code, stderr)
	}
	if got := nextID(t, home, "jobforge"); got != 51 {
		t.Fatalf("next_id = %d, want 51", got)
	}
}

func setNextID(t *testing.T, home, id string, next int) {
	t.Helper()
	path := filepath.Join(home, "repos.toml")
	repos := readRepos(t, mustRead(t, path))
	found := false
	for i := range repos {
		if repos[i].ID == id {
			repos[i].NextID = next
			found = true
		}
	}
	if !found {
		t.Fatalf("repo %s not found in %+v", id, repos)
	}
	var doc struct {
		Repos []repoRow `toml:"repos"`
	}
	doc.Repos = repos
	data, err := toml.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 || data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func nextID(t *testing.T, home, id string) int {
	t.Helper()
	repos := readRepos(t, mustRead(t, filepath.Join(home, "repos.toml")))
	for _, repo := range repos {
		if repo.ID == id {
			return repo.NextID
		}
	}
	t.Fatalf("repo %s not found in %+v", id, repos)
	return 0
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

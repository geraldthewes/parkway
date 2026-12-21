package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSearchRequiresOneQuery(t *testing.T) {
	home := t.TempDir()
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"search"}, "query is required"},
		{[]string{"search", "--status", "open"}, "query is required"},
		{[]string{"--json", "search"}, "query is required"},
		{[]string{"search", "--json"}, "query is required"},
		{[]string{"search", "--repo=jobforge"}, "query is required"},
		{[]string{"search", "retry", "storm"}, "unexpected argument"},
		{[]string{"search", "retry", "extra", "--status", "open"}, "unexpected argument"},
		{[]string{"search", "--nope", "retry"}, "unknown flag --nope"},
		{[]string{"search", "--tag", "queue", "retry"}, "unknown flag --tag"},
		{[]string{"search", "--priority", "high", "retry"}, "unknown flag --priority"},
		{[]string{"search", "--repo"}, "--repo requires a value"},
		{[]string{"search", "--status"}, "--status requires a value"},
		{[]string{"--json", "search", "retry", "storm"}, "unexpected argument"},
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

func TestSearchRejectsBlankQuery(t *testing.T) {
	home := t.TempDir()
	cases := [][]string{
		{"search", ""},
		{"search", " "},
		{"search", " \t\n"},
		{"search", "\u00a0"},
		{"search", "\u2003"},
		{"--json", "search", " \u00a0\t"},
		{"search", "--status", "open", " \t"},
	}
	for _, args := range cases {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			stdout, stderr, code := runPK(t, home, args...)
			if code != 1 {
				t.Fatalf("exit = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
			}
			asJSON := false
			for _, arg := range args {
				if arg == "--json" {
					asJSON = true
				}
			}
			if asJSON {
				if stderr != "" {
					t.Fatalf("stderr = %q, want empty", stderr)
				}
				env := decodeEnv(t, stdout)
				if env.Error == nil || env.Error.Code != "invalid" || !strings.Contains(env.Error.Message, "query is empty") {
					t.Fatalf("error = %+v", env.Error)
				}
				if strings.Contains(env.Error.Message, "commands:") {
					t.Fatalf("invalid query printed usage: %s", env.Error.Message)
				}
				return
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty", stdout)
			}
			if !strings.Contains(stderr, "query is empty") || strings.Contains(stderr, "commands:") {
				t.Fatalf("stderr = %q", stderr)
			}
		})
	}
}

func TestSearchAlignsColumnsAcrossRepos(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	if _, stderr, code := runPK(t, home, "repo", "add", "JF", "--git-url", "https://github.com/org/jf.git"); code != 0 {
		t.Fatalf("repo add: exit %d\n%s", code, stderr)
	}
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-retry-storm", Repo: "jobforge", Title: "Retry storm",
		Status: "open", CreatedAt: stamp, UpdatedAt: "2026-12-10T18:00:00Z", Body: "retry storm\n",
	})
	writeTicket(t, home, ticketDoc{
		ID: "JF-00000002-a", Repo: "JF", Title: "A",
		Status: "in-progress", Priority: "high",
		CreatedAt: stamp, UpdatedAt: "2026-12-10T12:00:00Z", Body: "retry storm\n",
	})
	stdout, stderr, code := runPK(t, home, "search", "storm")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d\n%s", code, stderr)
	}
	want := "jobforge-00000001-retry-storm  open         -     -  Retry storm\n" +
		"JF-00000002-a                  in-progress  high  -  A\n"
	if stdout != want {
		t.Fatalf("stdout = %q\nwant %q", stdout, want)
	}
}

func TestSearchMatchesTitleIgnoringCase(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Worker retry storm when queue broker hiccups",
		Status: "open", Priority: "high", CreatedAt: stamp, UpdatedAt: stamp, Body: "## Context\n",
	})
	stdout, stderr, code := runPK(t, home, "search", "STORM")
	const want = "jobforge-00000001-ticket  open  high  -  Worker retry storm when queue broker hiccups\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Fatalf("stdout = %q\nwant %q exit %d\n%s", stdout, want, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "search", "absent")
	if code != 0 || stderr != "" || stdout != "" {
		t.Fatalf("miss stdout = %q exit %d\n%s", stdout, code, stderr)
	}
}

func TestSearchRequiresEveryTokenInTitleBodyTagOrID(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	when := mustTime(t, stamp)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0000001a-ticket", Repo: "jobforge", Title: "Alpha", Status: "open",
		Tags: []string{"Queue"}, CreatedAt: stamp, UpdatedAt: stamp, Mtime: when,
		Body: "beta detail\n",
	})
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000007-ticket", Repo: "jobforge", Title: "Plain", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Mtime: when, Body: "nothing\n",
	})

	cases := []struct {
		query string
		want  string
	}{
		{"alpha beta", "jobforge-0000001a-ticket  open  -  -  Alpha\n"},
		{"ALPHA QUEUE", "jobforge-0000001a-ticket  open  -  -  Alpha\n"},
		{"0000001a beta", "jobforge-0000001a-ticket  open  -  -  Alpha\n"},
		{"JOBFORGE-0000001A", "jobforge-0000001a-ticket  open  -  -  Alpha\n"},
		{"alpha\u00a0beta", "jobforge-0000001a-ticket  open  -  -  Alpha\n"},
		{"  alpha   beta  ", "jobforge-0000001a-ticket  open  -  -  Alpha\n"},
		{"alpha missing", ""},
		{"0007", "jobforge-00000007-ticket  open  -  -  Plain\n"},
		{"beta", "jobforge-0000001a-ticket  open  -  -  Alpha\n"},
		{"queue", "jobforge-0000001a-ticket  open  -  -  Alpha\n"},
	}
	for _, tc := range cases {
		t.Run(tc.query, func(t *testing.T) {
			stdout, stderr, code := runPK(t, home, "search", tc.query)
			if code != 0 || stderr != "" || stdout != tc.want {
				t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
			}
		})
	}
}

func TestSearchIgnoresPriorityBranchAndExternalReference(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Keep", Status: "completed",
		Priority: "critical", Tags: []string{"kept"}, Branch: "feat/onlybranch",
		ExternalID: "EXTONLY99", ExternalURL: "https://example.invalid/urlonlytoken",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "visible body word\n",
	})
	hidden := []string{"onlybranch", "feat/onlybranch", "EXTONLY99", "urlonlytoken", "critical", "completed"}
	for _, query := range hidden {
		t.Run(query, func(t *testing.T) {
			stdout, stderr, code := runPK(t, home, "search", query)
			if code != 0 || stderr != "" || stdout != "" {
				t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
			}
		})
	}
	stdout, stderr, code := runPK(t, home, "search", "visible")
	const want = "jobforge-00000001-ticket  completed  critical  -  Keep\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
	}
}

func TestSearchMatchesAcrossReposAndStatuses(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	if _, stderr, code := runPK(t, home, "repo", "add", "other", "--git-url", "https://github.com/org/other.git"); code != 0 {
		t.Fatalf("repo add: exit %d\n%s", code, stderr)
	}
	docs := []ticketDoc{
		{ID: "other-00000001-ticket", Repo: "other", Title: "RETRY", Status: "in-progress", Tags: []string{"Storm"}, UpdatedAt: "2026-12-10T20:00:00Z", Body: "x\n"},
		{ID: "other-00000002-ticket", Repo: "other", Title: "Quiet", Status: "closed", UpdatedAt: "2026-12-10T12:00:00Z", Body: "The retry storm passed.\n"},
		{ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Retry storm", Status: "completed", UpdatedAt: "2026-12-10T11:00:00Z", Body: "done\n"},
		{ID: "jobforge-00000005-ticket", Repo: "jobforge", Title: "retry storm", Status: "open", UpdatedAt: "2026-12-10T09:00:00Z", Body: "open\n"},
		{ID: "jobforge-00000003-ticket", Repo: "jobforge", Title: "Retry only", Status: "open", UpdatedAt: "2026-12-10T21:00:00Z", Body: "unrelated\n"},
	}
	for _, doc := range docs {
		doc.CreatedAt = stamp
		doc.Mtime = mustTime(t, doc.UpdatedAt)
		writeTicket(t, home, doc)
	}
	const all = "other-00000001-ticket     in-progress  -  -  RETRY\n" +
		"other-00000002-ticket     closed       -  -  Quiet\n" +
		"jobforge-00000001-ticket  completed    -  -  Retry storm\n" +
		"jobforge-00000005-ticket  open         -  -  retry storm\n"
	for _, query := range []string{"retry storm", "RETRY STORM"} {
		t.Run(query, func(t *testing.T) {
			stdout, stderr, code := runPK(t, home, "search", query)
			if code != 0 || stderr != "" || stdout != all {
				t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
			}
		})
	}

	stdout, stderr, code := runPK(t, home, "search", "--repo", "jobforge", "retry storm")
	const jobforgeOnly = "jobforge-00000001-ticket  completed  -  -  Retry storm\n" +
		"jobforge-00000005-ticket  open       -  -  retry storm\n"
	if code != 0 || stderr != "" || stdout != jobforgeOnly {
		t.Fatalf("repo stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "search", "--status", "closed", "retry storm")
	if code != 0 || stderr != "" || stdout != "other-00000002-ticket  closed  -  -  Quiet\n" {
		t.Fatalf("status stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "search", "--repo", "jobforge", "--status", "closed", "retry storm")
	if code != 0 || stderr != "" || stdout != "" {
		t.Fatalf("narrowed stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "search", "--repo=jobforge", "--status=completed", "--status=open", "retry storm")
	if code != 0 || stderr != "" || stdout != jobforgeOnly {
		t.Fatalf("replaced status stdout = %q exit %d\n%s", stdout, code, stderr)
	}

	stdout, stderr, code = runPK(t, home, "list", "other", "--tag", "storm")
	if code != 0 || stderr != "" || stdout != "" {
		t.Fatalf("list tag case stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "list", "other", "--tag", "Storm")
	if code != 0 || stderr != "" || stdout != "other-00000001-ticket  in-progress  -  -  RETRY\n" {
		t.Fatalf("list exact tag stdout = %q exit %d\n%s", stdout, code, stderr)
	}
}

func TestSearchUnknownRepoAndBadStatus(t *testing.T) {
	t.Run("missing home", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		stdout, stderr, code := runPK(t, home, "search", "--repo", "missing", "storm")
		if code != 1 || stdout != "" || !strings.Contains(stderr, "missing") {
			t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
		}
		if _, err := os.Stat(home); !os.IsNotExist(err) {
			t.Fatalf("unknown repo created PARKWAY_HOME: %v", err)
		}
		stdout, stderr, code = runPK(t, home, "--json", "search", "--repo", "missing", "storm")
		if code != 1 || stderr != "" {
			t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
		}
		env := decodeEnv(t, stdout)
		if env.Error == nil || env.Error.Code != "not_found" || !strings.Contains(env.Error.Message, "missing") {
			t.Fatalf("error = %+v", env.Error)
		}
	})

	t.Run("other spelling", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		addJobforge(t, home)
		stdout, stderr, code := runPK(t, home, "--json", "search", "--repo", "Jobforge", "storm")
		if code != 1 || stderr != "" {
			t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
		}
		env := decodeEnv(t, stdout)
		if env.Error == nil || env.Error.Code != "not_found" || !strings.Contains(env.Error.Message, "Jobforge") {
			t.Fatalf("error = %+v", env.Error)
		}
		stdout, stderr, code = runPK(t, home, "search", "--repo=", "storm")
		if code != 1 || stdout != "" || !strings.Contains(stderr, `""`) {
			t.Fatalf("empty repo exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
		}
	})

	t.Run("bad status", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "missing")
		cases := [][]string{
			{"--json", "search", "--status", "parked", "storm"},
			{"--json", "search", "--status", "Open", "storm"},
			{"--json", "search", "--status=", "storm"},
		}
		for _, args := range cases {
			t.Run(strings.Join(args, " "), func(t *testing.T) {
				stdout, stderr, code := runPK(t, home, args...)
				if code != 1 || stderr != "" {
					t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
				}
				env := decodeEnv(t, stdout)
				if env.Error == nil || env.Error.Code != "invalid" {
					t.Fatalf("error = %+v", env.Error)
				}
				if _, err := os.Stat(home); !os.IsNotExist(err) {
					t.Fatalf("bad status created PARKWAY_HOME: %v", err)
				}
			})
		}
		stdout, stderr, code := runPK(t, home, "search", "--status", "parked", "storm")
		if code != 1 || stdout != "" || !strings.Contains(stderr, "invalid status") || strings.Contains(stderr, "commands:") {
			t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
		}
	})

	t.Run("repo value is not json", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		addJobforge(t, home)
		stdout, stderr, code := runPK(t, home, "search", "--repo", "--json", "storm")
		if code != 1 || stdout != "" || !strings.Contains(stderr, "--json") {
			t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
		}
	})
}

func TestSearchOrdersByUpdatedAtThenID(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	if _, stderr, code := runPK(t, home, "repo", "add", "other", "--git-url", "https://github.com/org/other.git"); code != 0 {
		t.Fatalf("repo add: exit %d\n%s", code, stderr)
	}
	docs := []ticketDoc{
		{ID: "jobforge-00000002-ticket", Repo: "jobforge", Title: "NewerUpdate", Status: "open", UpdatedAt: "2026-12-10T18:00:00Z", Mtime: mustTime(t, "2026-12-10T10:00:00Z")},
		{ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "NewerFile", Status: "closed", UpdatedAt: "2026-12-10T10:00:00Z", Mtime: mustTime(t, "2026-12-10T16:00:00Z")},
		{ID: "other-00000001-ticket", Repo: "other", Title: "SameTime", Status: "completed", UpdatedAt: "2026-12-10T12:00:00Z", Mtime: mustTime(t, "2026-12-10T12:00:00Z")},
		{ID: "jobforge-00000009-ticket", Repo: "jobforge", Title: "LaterSeq", Status: "open", UpdatedAt: "2026-12-10T12:00:00Z", Mtime: mustTime(t, "2026-12-10T12:00:00Z")},
	}
	for _, doc := range docs {
		doc.CreatedAt = stamp
		doc.Body = "hit\n"
		writeTicket(t, home, doc)
	}
	stdout, stderr, code := runPK(t, home, "search", "hit")
	const want = "jobforge-00000002-ticket  open       -  -  NewerUpdate\n" +
		"jobforge-00000009-ticket  open       -  -  LaterSeq\n" +
		"other-00000001-ticket     completed  -  -  SameTime\n" +
		"jobforge-00000001-ticket  closed     -  -  NewerFile\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
	}

	t.Run("id tie-break", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		if _, stderr, code := runPK(t, home, "repo", "add", "other", "--git-url", "https://github.com/org/other.git"); code != 0 {
			t.Fatalf("repo add: exit %d\n%s", code, stderr)
		}
		addJobforge(t, home)
		when := mustTime(t, "2026-12-10T12:00:00Z")
		docs := []ticketDoc{
			{ID: "other-00000001-ticket", Repo: "other", Title: "LaterID", Status: "open", UpdatedAt: "2026-12-10T12:00:00Z", Mtime: when},
			{ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "EarlierID", Status: "closed", UpdatedAt: "2026-12-10T12:00:00Z", Mtime: when},
		}
		for _, doc := range docs {
			doc.CreatedAt = stamp
			doc.Body = "hit\n"
			writeTicket(t, home, doc)
		}
		stdout, stderr, code := runPK(t, home, "search", "hit")
		const want = "jobforge-00000001-ticket  closed  -  -  EarlierID\n" +
			"other-00000001-ticket     open    -  -  LaterID\n"
		if code != 0 || stderr != "" || stdout != want {
			t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
		}
	})
}

func TestSearchJSONUsesListShape(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Worker retry storm when queue broker hiccups",
		Status: "open", Priority: "high", Tags: []string{"queue"},
		CreatedAt: stamp, UpdatedAt: stamp, Body: "secret body\n",
	})
	stdout, stderr, code := runPK(t, home, "search", "--json", "storm")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	var env struct {
		OK       bool     `json:"ok"`
		Warnings []string `json:"warnings"`
		Data     struct {
			Tickets []struct {
				ID         string   `json:"id"`
				Repo       string   `json:"repo"`
				Title      string   `json:"title"`
				Status     string   `json:"status"`
				Priority   *string  `json:"priority"`
				Type       *string  `json:"type"`
				Tags       []string `json:"tags"`
				Branch     *string  `json:"branch"`
				ExternalID *string  `json:"external_id"`
				UpdatedAt  string   `json:"updated_at"`
			} `json:"tickets"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatalf("unmarshal %s: %v", stdout, err)
	}
	if !env.OK || len(env.Warnings) != 0 || len(env.Data.Tickets) != 1 {
		t.Fatalf("envelope %+v", env)
	}
	got := env.Data.Tickets[0]
	if got.ID != "jobforge-00000001-ticket" || got.Repo != "jobforge" || got.Title != "Worker retry storm when queue broker hiccups" || got.Status != "open" {
		t.Fatalf("ticket = %+v", got)
	}
	if got.Priority == nil || *got.Priority != "high" || got.Type != nil || strings.Join(got.Tags, ",") != "queue" || got.Branch != nil || got.ExternalID != nil || got.UpdatedAt != stamp {
		t.Fatalf("ticket = %+v", got)
	}
	var raw struct {
		Data struct {
			Tickets []map[string]json.RawMessage `json:"tickets"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &raw); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"body", "path", "created_at", "external_url"} {
		if _, ok := raw.Data.Tickets[0][key]; ok {
			t.Fatalf("search object includes %s: %s", key, stdout)
		}
	}
	if string(raw.Data.Tickets[0]["branch"]) != "null" || string(raw.Data.Tickets[0]["external_id"]) != "null" || string(raw.Data.Tickets[0]["type"]) != "null" {
		t.Fatalf("nulls = %s", stdout)
	}
	if string(raw.Data.Tickets[0]["tags"]) != `["queue"]` {
		t.Fatalf("tags = %s", raw.Data.Tickets[0]["tags"])
	}

	if _, stderr, code := runPK(t, home, "update", "jobforge-00000001-ticket", "--type", "docs"); code != 0 {
		t.Fatalf("set type: exit %d\n%s", code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "search", "--json", "storm")
	if code != 0 || stderr != "" {
		t.Fatalf("typed search exit %d\n%s\n%s", code, stdout, stderr)
	}
	if err := json.Unmarshal([]byte(stdout), &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw.Data.Tickets) != 1 || string(raw.Data.Tickets[0]["type"]) != `"docs"` {
		t.Fatalf("type = %s", stdout)
	}

	stdout, stderr, code = runPK(t, home, "--json", "search", "absent")
	if code != 0 || stderr != "" || !strings.Contains(stdout, `"tickets":[]`) {
		t.Fatalf("empty stdout = %s exit %d\n%s", stdout, code, stderr)
	}

	logText := string(mustRead(t, filepath.Join(home, "ops.jsonl")))
	stdout, stderr, code = runPK(t, home, "--json", "search", "x", "--type", "feature")
	if code != 1 || stderr != "" {
		t.Fatalf("feature exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	failure := decodeEnv(t, stdout)
	if failure.Error == nil || failure.Error.Code != "invalid" || !strings.Contains(failure.Error.Message, "feature") {
		t.Fatalf("error = %+v", failure.Error)
	}
	if got := string(mustRead(t, filepath.Join(home, "ops.jsonl"))); got != logText {
		t.Fatalf("invalid type wrote the log:\n%s", got)
	}
}

func TestSearchIgnoresDirectBodyEditAndReturnsLog(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	when := mustTime(t, stamp)
	path := writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Keep", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Mtime: when, Body: "alpha word\n",
	})
	gone := writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000002-ticket", Repo: "jobforge", Title: "Gone", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Mtime: when, Body: "alpha word\n",
	})
	stdout, stderr, code := runPK(t, home, "search", "alpha")
	const both = "jobforge-00000001-ticket  open  -  -  Keep\njobforge-00000002-ticket  open  -  -  Gone\n"
	if code != 0 || stderr != "" || stdout != both {
		t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	text := string(mustRead(t, path))
	edited := strings.Replace(text, "alpha word\n", "omega word\n", 1)
	if len(edited) != len(text) {
		t.Fatalf("edit changed size %d to %d", len(text), len(edited))
	}
	if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	later := mustTime(t, "2026-12-10T18:00:00Z")
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code = runPK(t, home, "search", "omega")
	if code != 0 || stderr != "" || stdout != "" {
		t.Fatalf("edited stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "search", "alpha")
	if code != 0 || stderr != "" || stdout != both {
		t.Fatalf("logged stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	if _, err := os.Stat(gone); !os.IsNotExist(err) {
		t.Fatal("search recreated the deleted ticket file")
	}
	stdout, stderr, code = runPK(t, home, "show", "jobforge-00000001-ticket")
	if code != 0 || stderr != "" || stdout != text {
		t.Fatalf("show = %q exit %d\n%s", stdout, code, stderr)
	}
	if string(mustRead(t, path)) != text {
		t.Fatal("show left the hand edit in the ticket file")
	}
}

func TestSearchWithNoReposPrintsNothing(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	stdout, stderr, code := runPK(t, home, "search", "storm")
	if code != 0 || stderr != "" || stdout != "" {
		t.Fatalf("exit %d stdout %q\n%s", code, stdout, stderr)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("search created PARKWAY_HOME: %v", err)
	}
	stdout, stderr, code = runPK(t, home, "--json", "search", "storm")
	if code != 0 || stderr != "" || !strings.Contains(stdout, `"tickets":[]`) {
		t.Fatalf("json stdout = %s exit %d\n%s", stdout, code, stderr)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("json search created PARKWAY_HOME: %v", err)
	}
}

func TestSearchIgnoresUnregisteredFiles(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Kept", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "alpha\n",
	})
	plant(t, home, "issues/stray/stray-0001.md", "---\ntitle: alpha stray\n---\n\nalpha\n")
	plant(t, home, "issues/jobforge/notes.md", "alpha\n")
	stdout, stderr, code := runPK(t, home, "search", "alpha")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket  open  -  -  Kept\n" {
		t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
	}
}

func TestSearchDoesNotSkipUnreadableTicket(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Keep", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "alpha\n",
	})
	plant(t, home, "issues/jobforge/jobforge-00000002-ticket.md", "---\nid: jobforge-2\nrepo: jobforge\ntitle: Bad\nstatus: open\ncreated_at: "+stamp+"\nupdated_at: "+stamp+"\n---\n\nalpha\n")
	stdout, stderr, code := runPK(t, home, "search", "alpha")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket  open  -  -  Keep\n" {
		t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	stdout, stderr, code = runPK(t, home, "--json", "search", "alpha")
	if code != 0 || stderr != "" || !strings.Contains(stdout, `"id":"jobforge-00000001-ticket"`) {
		t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
}

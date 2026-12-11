package cli_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/geraldthewes/parkway/internal/cli"
)

const stamp = "2026-12-10T12:20:00-05:00"

func TestListWithoutRepoIsUsage(t *testing.T) {
	home := t.TempDir()
	cases := [][]string{
		{"list"},
		{"--json", "list"},
		{"list", "--status", "open"},
	}
	for _, args := range cases {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			stdout, stderr, code := runPK(t, home, args...)
			if code != 2 {
				t.Fatalf("exit = %d, want 2\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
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
				if env.Error == nil || env.Error.Code != "usage" || !strings.Contains(env.Error.Message, "pk repo list") {
					t.Fatalf("error = %+v", env.Error)
				}
				return
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty", stdout)
			}
			if !strings.Contains(stderr, "pk repo list") {
				t.Fatalf("stderr does not mention pk repo list:\n%s", stderr)
			}
		})
	}
}

func TestListUnknownRepoIsNotFound(t *testing.T) {
	t.Run("missing home", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		stdout, stderr, code := runPK(t, home, "list", "missing")
		if code != 1 {
			t.Fatalf("exit = %d, want 1\nstderr:\n%s", code, stderr)
		}
		if stdout != "" {
			t.Fatalf("stdout = %q, want empty", stdout)
		}
		if !strings.Contains(stderr, "missing") {
			t.Fatalf("stderr = %q", stderr)
		}
		if _, err := os.Stat(home); !os.IsNotExist(err) {
			t.Fatalf("unknown repo created PARKWAY_HOME: %v", err)
		}

		stdout, stderr, code = runPK(t, home, "--json", "list", "missing")
		if code != 1 || stderr != "" {
			t.Fatalf("json exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
		env := decodeEnv(t, stdout)
		if env.Error == nil || env.Error.Code != "not_found" || !strings.Contains(env.Error.Message, "missing") {
			t.Fatalf("error = %+v", env.Error)
		}
	})

	t.Run("other spelling", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		addJobforge(t, home)
		stdout, stderr, code := runPK(t, home, "--json", "list", "Jobforge")
		if code != 1 || stderr != "" {
			t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
		}
		env := decodeEnv(t, stdout)
		if env.Error == nil || env.Error.Code != "not_found" || !strings.Contains(env.Error.Message, "Jobforge") {
			t.Fatalf("error = %+v", env.Error)
		}
	})
}

func TestShowFindsAnyDigitSpelling(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	if _, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm"); code != 0 {
		t.Fatalf("new: exit %d\n%s", code, stderr)
	}
	want := string(mustRead(t, filepath.Join(home, "issues", "jobforge", "jobforge-0001.md")))
	for _, id := range []string{"jobforge-1", "jobforge-01", "jobforge-0001"} {
		t.Run(id, func(t *testing.T) {
			stdout, stderr, code := runPK(t, home, "show", id)
			if code != 0 {
				t.Fatalf("exit = %d, want 0\nstderr:\n%s", code, stderr)
			}
			if stderr != "" {
				t.Fatalf("stderr = %q", stderr)
			}
			if stdout != want {
				t.Fatalf("stdout = %q\nwant %q", stdout, want)
			}
		})
	}
}

func TestShowJSONMatchesNewTicket(t *testing.T) {
	const title = `Say "hello": now & <there>`
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	created, stderr, code := runPK(t, home, "--json", "new", "jobforge", title)
	if code != 0 || stderr != "" {
		t.Fatalf("new: exit %d\n%s\n%s", code, created, stderr)
	}
	stdout, stderr, code := runPK(t, home, "show", "--json", "jobforge-1")
	if code != 0 || stderr != "" {
		t.Fatalf("show: exit %d\n%s\n%s", code, stdout, stderr)
	}
	assertShowObject(t, stdout, title)
	if stdout != created {
		t.Fatalf("show JSON\n%s\nnew JSON\n%s", stdout, created)
	}
}

func TestShowJSONObject(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const body = "## Context\n"
	writeTicket(t, home, ticketDoc{
		ID:        "jobforge-0001",
		Repo:      "jobforge",
		Title:     "Worker retry storm when queue broker hiccups",
		Status:    "open",
		Priority:  "high",
		Tags:      []string{"queue", "retries"},
		CreatedAt: "2026-12-10T12:20:00-05:00",
		UpdatedAt: "2026-12-10T12:20:00-05:00",
		Body:      body,
	})
	stdout, stderr, code := runPK(t, home, "--json", "show", "jobforge-0001")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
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
	got := env.Data.Ticket
	if got.ID != "jobforge-0001" || got.Repo != "jobforge" || got.Title != "Worker retry storm when queue broker hiccups" || got.Status != "open" {
		t.Fatalf("ticket = %+v", got)
	}
	if got.Priority == nil || *got.Priority != "high" || got.Branch != nil || got.ExternalID != nil || got.ExternalURL != nil {
		t.Fatalf("optional = %+v", got)
	}
	if strings.Join(got.Tags, ",") != "queue,retries" || got.Body != body || got.Path != "issues/jobforge/jobforge-0001.md" {
		t.Fatalf("ticket = %+v", got)
	}
	if got.CreatedAt != "2026-12-10T12:20:00-05:00" || got.UpdatedAt != got.CreatedAt {
		t.Fatalf("timestamps %q %q", got.CreatedAt, got.UpdatedAt)
	}
	var raw struct {
		Data struct {
			Ticket map[string]json.RawMessage `json:"ticket"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &raw); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"branch", "external_id", "external_url"} {
		if string(raw.Data.Ticket[key]) != "null" {
			t.Fatalf("%s = %s", key, raw.Data.Ticket[key])
		}
	}
	if string(raw.Data.Ticket["tags"]) != `["queue","retries"]` {
		t.Fatalf("tags = %s", raw.Data.Ticket["tags"])
	}
}

func TestShowReturnsDirectBodyEdit(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	if _, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm"); code != 0 {
		t.Fatalf("new: exit %d\n%s", code, stderr)
	}
	path := filepath.Join(home, "issues", "jobforge", "jobforge-0001.md")
	if _, stderr, code := runPK(t, home, "show", "jobforge-0001"); code != 0 {
		t.Fatalf("first show: exit %d\n%s", code, stderr)
	}
	original := string(mustRead(t, path))
	const edited = "edited body\n"
	if !strings.Contains(original, builtinBody) {
		t.Fatalf("file missing template body:\n%s", original)
	}
	updated := strings.Replace(original, builtinBody, edited, 1)
	if err := os.WriteFile(path, []byte(updated), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runPK(t, home, "show", "jobforge-1")
	if code != 0 || stderr != "" {
		t.Fatalf("show: exit %d\n%s", code, stderr)
	}
	if stdout != updated {
		t.Fatalf("stdout = %q\nwant %q", stdout, updated)
	}
	stdout, stderr, code = runPK(t, home, "--json", "show", "jobforge-0001")
	if code != 0 || stderr != "" {
		t.Fatalf("json show: exit %d\n%s\n%s", code, stdout, stderr)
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
	if env.Data.Ticket.Body != edited {
		t.Fatalf("body = %q", env.Data.Ticket.Body)
	}
}

func TestShowCanonicalAndHyphenatedRepo(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	if _, stderr, code := runPK(t, home, "repo", "add", "jobforge", "--git-url", jobforgeURL); code != 0 {
		t.Fatalf("jobforge: %d\n%s", code, stderr)
	}
	if _, stderr, code := runPK(t, home, "repo", "add", "job-forge", "--git-url", "git@github.com:org/job-forge.git"); code != 0 {
		t.Fatalf("job-forge: %d\n%s", code, stderr)
	}
	wide := writeTicket(t, home, ticketDoc{
		ID: "jobforge-10000", Repo: "jobforge", Title: "Past four digits", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "wide\n",
	})
	hyphen := writeTicket(t, home, ticketDoc{
		ID: "job-forge-0001", Repo: "job-forge", Title: "Hyphenated repo", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "hyphen\n",
	})
	for _, tc := range []struct {
		id   string
		path string
	}{
		{id: "jobforge-10000", path: wide},
		{id: "jobforge-010000", path: wide},
		{id: "job-forge-1", path: hyphen},
	} {
		t.Run(tc.id, func(t *testing.T) {
			stdout, stderr, code := runPK(t, home, "show", tc.id)
			if code != 0 || stderr != "" {
				t.Fatalf("exit %d\n%s", code, stderr)
			}
			if stdout != string(mustRead(t, tc.path)) {
				t.Fatalf("stdout = %q", stdout)
			}
		})
	}
	stdout, stderr, code := runPK(t, home, "--json", "show", "jobforge-10000")
	if code != 0 || stderr != "" {
		t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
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
	if env.Data.Ticket.ID != "jobforge-10000" {
		t.Fatalf("id = %q", env.Data.Ticket.ID)
	}
}

func TestShowUnknownTicketIsNotFound(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	stdout, stderr, code := runPK(t, home, "show", "jobforge-1")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "jobforge-0001") {
		t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	stdout, stderr, code = runPK(t, home, "--json", "show", "Jobforge-0001")
	if code != 1 || stderr != "" {
		t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "not_found" || !strings.Contains(env.Error.Message, "Jobforge-0001") {
		t.Fatalf("error = %+v", env.Error)
	}
}

func TestShowInvalidIDIsInvalid(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	stdout, stderr, code := runPK(t, home, "show")
	if code != 2 || stdout != "" || !strings.Contains(stderr, "ticket id is required") {
		t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("usage created PARKWAY_HOME: %v", err)
	}
	stdout, stderr, code = runPK(t, home, "--json", "show", "nope")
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
}

func TestFrontmatterIDDisagreeingWithPathIsParse(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	plant(t, home, "issues/jobforge/jobforge-0001.md", `---
id: jobforge-1
repo: jobforge
title: Worker retry storm when queue broker hiccups
status: open
created_at: 2026-12-10T12:20:00-05:00
updated_at: 2026-12-10T12:20:00-05:00
---

## Context
`)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0002", Repo: "jobforge", Title: "Still readable", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "ok\n",
	})
	stdout, stderr, code := runPK(t, home, "show", "jobforge-0001")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "issues/jobforge/jobforge-0001.md") {
		t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	stdout, stderr, code = runPK(t, home, "--json", "show", "jobforge-1")
	if code != 1 || stderr != "" {
		t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, "issues/jobforge/jobforge-0001.md") {
		t.Fatalf("error = %+v", env.Error)
	}
	stdout, stderr, code = runPK(t, home, "show", "jobforge-0002")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "Still readable") {
		t.Fatalf("sibling show exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
}

func TestTicketFileThatBreaksTheSpecIsParse(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{name: "unparsed", body: "this is not a ticket\n"},
		{name: "repo", body: "---\nid: jobforge-0001\nrepo: other\ntitle: T\nstatus: open\ncreated_at: " + stamp + "\nupdated_at: " + stamp + "\n---\n\n"},
		{name: "status", body: "---\nid: jobforge-0001\nrepo: jobforge\ntitle: T\nstatus: parked\ncreated_at: " + stamp + "\nupdated_at: " + stamp + "\n---\n\n"},
		{name: "priority", body: "---\nid: jobforge-0001\nrepo: jobforge\ntitle: T\nstatus: open\npriority: urgent\ncreated_at: " + stamp + "\nupdated_at: " + stamp + "\n---\n\n"},
		{name: "title", body: "---\nid: jobforge-0001\nrepo: jobforge\ntitle: \"\"\nstatus: open\ncreated_at: " + stamp + "\nupdated_at: " + stamp + "\n---\n\n"},
		{name: "tag", body: "---\nid: jobforge-0001\nrepo: jobforge\ntitle: T\nstatus: open\ntags:\n  - \"\"\ncreated_at: " + stamp + "\nupdated_at: " + stamp + "\n---\n\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "parkway")
			addJobforge(t, home)
			plant(t, home, "issues/jobforge/jobforge-0001.md", tc.body)
			stdout, stderr, code := runPK(t, home, "--json", "show", "jobforge-0001")
			if code != 1 || stderr != "" {
				t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
			}
			env := decodeEnv(t, stdout)
			if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, "issues/jobforge/jobforge-0001.md") {
				t.Fatalf("error = %+v", env.Error)
			}
		})
	}
}

func TestListDefaultLine(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0001", Repo: "jobforge", Title: "Worker retry storm when queue broker hiccups",
		Status: "open", Priority: "high", CreatedAt: stamp, UpdatedAt: stamp, Body: "## Context\n",
	})
	stdout, stderr, code := runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d\n%s", code, stderr)
	}
	const want = "jobforge-0001\topen\thigh\tWorker retry storm when queue broker hiccups\n"
	if stdout != want {
		t.Fatalf("stdout = %q\nwant %q", stdout, want)
	}
}

func TestListOrdersByRecencyThenSequence(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	docs := []ticketDoc{
		{ID: "jobforge-0006", Title: "UpdatedWins", Status: "open", UpdatedAt: "2026-12-10T18:00:00-05:00", Mtime: mustTime(t, "2026-12-10T10:00:00-05:00")},
		{ID: "jobforge-0001", Title: "MtimeWins", Status: "in-progress", UpdatedAt: "2026-12-10T10:00:00-05:00", Mtime: mustTime(t, "2026-12-10T16:00:00-05:00")},
		{ID: "jobforge-0002", Title: "Newest", Status: "open", UpdatedAt: "2026-12-10T15:00:00-05:00", Mtime: mustTime(t, "2026-12-10T15:00:00-05:00")},
		{ID: "jobforge-9999", Title: "Older", Status: "open", UpdatedAt: "2026-12-10T12:00:00-05:00", Mtime: mustTime(t, "2026-12-10T12:00:00-05:00")},
		{ID: "jobforge-10000", Title: "OldestSeq", Status: "open", UpdatedAt: "2026-12-10T12:00:00-05:00", Mtime: mustTime(t, "2026-12-10T12:00:00-05:00")},
		{ID: "jobforge-0003", Title: "Hidden", Status: "completed", UpdatedAt: "2026-12-10T17:00:00-05:00", Mtime: mustTime(t, "2026-12-10T09:00:00-05:00")},
		{ID: "jobforge-0004", Title: "Closed", Status: "closed", UpdatedAt: "2026-12-10T08:00:00-05:00", Mtime: mustTime(t, "2026-12-10T08:00:00-05:00")},
	}
	for _, doc := range docs {
		doc.Repo = "jobforge"
		doc.CreatedAt = stamp
		doc.Body = "x\n"
		writeTicket(t, home, doc)
	}
	stdout, stderr, code := runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d\n%s", code, stderr)
	}
	const want = "jobforge-0006\topen\t-\tUpdatedWins\n" +
		"jobforge-0001\tin-progress\t-\tMtimeWins\n" +
		"jobforge-0002\topen\t-\tNewest\n" +
		"jobforge-9999\topen\t-\tOlder\n" +
		"jobforge-10000\topen\t-\tOldestSeq\n"
	if stdout != want {
		t.Fatalf("stdout = %q\nwant %q", stdout, want)
	}

	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--status", "completed")
	if code != 0 || stderr != "" || stdout != "jobforge-0003\tcompleted\t-\tHidden\n" {
		t.Fatalf("completed stdout = %q exit %d\n%s", stdout, code, stderr)
	}

	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--status", "completed", "--status", "closed")
	const both = "jobforge-0003\tcompleted\t-\tHidden\njobforge-0004\tclosed\t-\tClosed\n"
	if code != 0 || stderr != "" || stdout != both {
		t.Fatalf("replaced stdout = %q exit %d\n%s", stdout, code, stderr)
	}

	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--status", "open")
	const opens = "jobforge-0006\topen\t-\tUpdatedWins\njobforge-0002\topen\t-\tNewest\njobforge-9999\topen\t-\tOlder\njobforge-10000\topen\t-\tOldestSeq\n"
	if code != 0 || stderr != "" || stdout != opens {
		t.Fatalf("open stdout = %q exit %d\n%s", stdout, code, stderr)
	}
}

func TestListFiltersTagsAndPriority(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	when := mustTime(t, stamp)
	docs := []ticketDoc{
		{ID: "jobforge-0001", Title: "Both", Status: "open", Priority: "high", Tags: []string{"a", "b"}},
		{ID: "jobforge-0002", Title: "OnlyA", Status: "open", Priority: "high", Tags: []string{"a"}},
		{ID: "jobforge-0003", Title: "NoPri", Status: "open", Tags: []string{"a", "b"}},
		{ID: "jobforge-0004", Title: "Done", Status: "completed", Priority: "high", Tags: []string{"a", "b"}},
		{ID: "jobforge-0005", Title: "Case", Status: "open", Priority: "high", Tags: []string{"A", "b"}},
		{ID: "jobforge-0006", Title: "Low", Status: "open", Priority: "low"},
	}
	for _, doc := range docs {
		doc.Repo = "jobforge"
		doc.CreatedAt = stamp
		doc.UpdatedAt = stamp
		doc.Mtime = when
		doc.Body = "x\n"
		writeTicket(t, home, doc)
	}
	stdout, stderr, code := runPK(t, home, "list", "jobforge", "--tag", "a", "--tag", "b")
	const both = "jobforge-0001\topen\thigh\tBoth\njobforge-0003\topen\t-\tNoPri\n"
	if code != 0 || stderr != "" || stdout != both {
		t.Fatalf("tags stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--priority", "high")
	const highs = "jobforge-0001\topen\thigh\tBoth\njobforge-0002\topen\thigh\tOnlyA\njobforge-0005\topen\thigh\tCase\n"
	if code != 0 || stderr != "" || stdout != highs {
		t.Fatalf("priority stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--tag=a", "--tag=b", "--priority=high")
	if code != 0 || stderr != "" || stdout != "jobforge-0001\topen\thigh\tBoth\n" {
		t.Fatalf("both filters stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--status=completed", "--tag=a")
	if code != 0 || stderr != "" || stdout != "jobforge-0004\tcompleted\thigh\tDone\n" {
		t.Fatalf("completed tag stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--priority", "low", "--priority", "high")
	const either = "jobforge-0001\topen\thigh\tBoth\n" +
		"jobforge-0002\topen\thigh\tOnlyA\n" +
		"jobforge-0005\topen\thigh\tCase\n" +
		"jobforge-0006\topen\tlow\tLow\n"
	if code != 0 || stderr != "" || stdout != either {
		t.Fatalf("priority or stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--priority", "low")
	if code != 0 || stderr != "" || stdout != "jobforge-0006\topen\tlow\tLow\n" {
		t.Fatalf("low stdout = %q exit %d\n%s", stdout, code, stderr)
	}
}

func TestListRejectsBadFilters(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	cases := [][]string{
		{"--json", "list", "jobforge", "--status", "parked"},
		{"--json", "list", "jobforge", "--status", "Open"},
		{"--json", "list", "jobforge", "--status="},
		{"--json", "list", "jobforge", "--priority", "urgent"},
		{"--json", "list", "jobforge", "--priority="},
		{"--json", "list", "jobforge", "--tag="},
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
		})
	}
}

func TestListFlagValueIsNotJSON(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	stdout, stderr, code := runPK(t, home, "list", "jobforge", "--status", "--json")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "invalid") {
		t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--tag", "--json")
	if code != 0 || stderr != "" || stdout != "" {
		t.Fatalf("tag --json exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	if strings.HasPrefix(stdout, "{") {
		t.Fatalf("stdout = %s", stdout)
	}
}

func TestListJSONOmitsBody(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0001", Repo: "jobforge", Title: "Worker retry storm when queue broker hiccups",
		Status: "open", Priority: "high", Tags: []string{"queue"}, Branch: "",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "secret body\n",
	})
	stdout, stderr, code := runPK(t, home, "list", "jobforge", "--json", "--status=open")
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
	if got.ID != "jobforge-0001" || got.Repo != "jobforge" || got.Title != "Worker retry storm when queue broker hiccups" || got.Status != "open" {
		t.Fatalf("ticket = %+v", got)
	}
	if got.Priority == nil || *got.Priority != "high" || strings.Join(got.Tags, ",") != "queue" || got.Branch != nil || got.ExternalID != nil || got.UpdatedAt != stamp {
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
			t.Fatalf("list object includes %s: %s", key, stdout)
		}
	}
	if string(raw.Data.Tickets[0]["branch"]) != "null" || string(raw.Data.Tickets[0]["external_id"]) != "null" {
		t.Fatalf("nulls = %s", stdout)
	}
	if string(raw.Data.Tickets[0]["tags"]) != `["queue"]` {
		t.Fatalf("tags = %s", raw.Data.Tickets[0]["tags"])
	}
}

func TestListEmptyRepoPrintsNothing(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	stdout, stderr, code := runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || stdout != "" {
		t.Fatalf("exit %d stdout %q\n%s", code, stdout, stderr)
	}
	stdout, stderr, code = runPK(t, home, "--json", "list", "jobforge")
	if code != 0 || stderr != "" {
		t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
	var env struct {
		OK   bool `json:"ok"`
		Data struct {
			Tickets []json.RawMessage `json:"tickets"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatal(err)
	}
	if !env.OK || len(env.Data.Tickets) != 0 || !strings.Contains(stdout, `"tickets":[]`) {
		t.Fatalf("stdout = %s", stdout)
	}
}

func TestListDropsMissingFileAndSeesTitleEdit(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	when := mustTime(t, stamp)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0001", Repo: "jobforge", Title: "First", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Mtime: when, Body: "a\n",
	})
	second := writeTicket(t, home, ticketDoc{
		ID: "jobforge-0002", Repo: "jobforge", Title: "Second", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Mtime: when, Body: "b\n",
	})
	stdout, stderr, code := runPK(t, home, "list", "jobforge")
	const both = "jobforge-0001\topen\t-\tFirst\njobforge-0002\topen\t-\tSecond\n"
	if code != 0 || stderr != "" || stdout != both {
		t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	if err := os.Remove(second); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || stdout != "jobforge-0001\topen\t-\tFirst\n" {
		t.Fatalf("after delete stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "show", "jobforge-0002")
	if code != 1 || stdout != "" {
		t.Fatalf("show deleted exit %d stdout %q\n%s", code, stdout, stderr)
	}
	path := filepath.Join(home, "issues", "jobforge", "jobforge-0001.md")
	text := string(mustRead(t, path))
	if !strings.Contains(text, "title: First\n") {
		t.Fatalf("file = %s", text)
	}
	edited := strings.Replace(text, "title: First\n", "title: Renamed\n", 1)
	if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || stdout != "jobforge-0001\topen\t-\tRenamed\n" {
		t.Fatalf("renamed stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	sameSize := strings.Replace(edited, "title: Renamed\n", "title: Retitle\n", 1)
	if len(sameSize) != len(edited) {
		t.Fatalf("same-size edit changed length %d to %d", len(edited), len(sameSize))
	}
	if err := os.WriteFile(path, []byte(sameSize), 0o600); err != nil {
		t.Fatal(err)
	}
	later := mustTime(t, "2026-12-10T18:00:00-05:00")
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || stdout != "jobforge-0001\topen\t-\tRetitle\n" {
		t.Fatalf("mtime edit stdout = %q exit %d\n%s", stdout, code, stderr)
	}
}

func TestListIgnoresFilesOutsideRegisteredRepos(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0001", Repo: "jobforge", Title: "Kept", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "a\n",
	})
	plant(t, home, "issues/stray/stray-0001.md", "not frontmatter\n")
	stdout, stderr, code := runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || stdout != "jobforge-0001\topen\t-\tKept\n" {
		t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
	}

	for _, rel := range []string{"issues/jobforge/notes.md", "issues/jobforge/jobforge-1.md"} {
		t.Run(rel, func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "parkway")
			addJobforge(t, home)
			writeTicket(t, home, ticketDoc{
				ID: "jobforge-0001", Repo: "jobforge", Title: "Kept", Status: "open",
				CreatedAt: stamp, UpdatedAt: stamp, Body: "a\n",
			})
			plant(t, home, "issues/stray/stray-0001.md", "not frontmatter\n")
			plant(t, home, rel, "not frontmatter\n")
			stdout, stderr, code := runPK(t, home, "list", "jobforge")
			if code != 1 || stdout != "" || !strings.Contains(stderr, rel) {
				t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
			}
			stdout, stderr, code = runPK(t, home, "--json", "list", "jobforge")
			if code != 1 || stderr != "" {
				t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
			}
			env := decodeEnv(t, stdout)
			if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, rel) {
				t.Fatalf("error = %+v", env.Error)
			}
		})
	}
}

func TestListDoesNotSkipUnreadableTicket(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0001", Repo: "jobforge", Title: "Keep", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "a\n",
	})
	plant(t, home, "issues/jobforge/jobforge-0002.md", "---\nid: jobforge-2\nrepo: jobforge\ntitle: Bad\nstatus: open\ncreated_at: "+stamp+"\nupdated_at: "+stamp+"\n---\n\n")
	stdout, stderr, code := runPK(t, home, "list", "jobforge")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "issues/jobforge/jobforge-0002.md") {
		t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	if strings.Contains(stdout, "Keep") {
		t.Fatalf("skipped the bad file and listed Keep: %q", stdout)
	}
	stdout, stderr, code = runPK(t, home, "--json", "list", "jobforge")
	if code != 1 || stderr != "" {
		t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, "issues/jobforge/jobforge-0002.md") {
		t.Fatalf("error = %+v", env.Error)
	}
}

func TestRepoListShowsCounts(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	when := mustTime(t, stamp)
	for _, doc := range []ticketDoc{
		{ID: "jobforge-0001", Title: "One", Status: "open"},
		{ID: "jobforge-0002", Title: "Two", Status: "open"},
		{ID: "jobforge-0003", Title: "Three", Status: "in-progress"},
		{ID: "jobforge-0004", Title: "Four", Status: "completed"},
		{ID: "jobforge-0005", Title: "Five", Status: "closed"},
	} {
		doc.Repo = "jobforge"
		doc.CreatedAt = stamp
		doc.UpdatedAt = stamp
		doc.Mtime = when
		doc.Body = "x\n"
		writeTicket(t, home, doc)
	}
	stdout, stderr, code := runPK(t, home, "repo", "list")
	const want = "jobforge\tgit@github.com:org/jobforge.git\topen=2\tin_progress=1\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
	}
}

func TestRepoListOrdersByIDBytes(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	repos := []struct {
		id, url string
	}{
		{id: "b", url: "ssh://git@github.com/org/b.git"},
		{id: "A", url: "git@github.com:org/A.git"},
		{id: "a", url: "https://github.com/org/a.git"},
	}
	for _, repo := range repos {
		if _, stderr, code := runPK(t, home, "repo", "add", repo.id, "--git-url", repo.url); code != 0 {
			t.Fatalf("%s: %d\n%s", repo.id, code, stderr)
		}
	}
	when := mustTime(t, stamp)
	for _, doc := range []ticketDoc{
		{ID: "A-0001", Repo: "A", Title: "A1", Status: "open"},
		{ID: "A-0002", Repo: "A", Title: "A2", Status: "open"},
		{ID: "a-0001", Repo: "a", Title: "a1", Status: "in-progress"},
	} {
		doc.CreatedAt = stamp
		doc.UpdatedAt = stamp
		doc.Mtime = when
		doc.Body = "x\n"
		writeTicket(t, home, doc)
	}
	stdout, stderr, code := runPK(t, home, "repo", "list")
	const want = "A\tgit@github.com:org/A.git\topen=2\tin_progress=0\n" +
		"a\thttps://github.com/org/a.git\topen=0\tin_progress=1\n" +
		"b\tssh://git@github.com/org/b.git\topen=0\tin_progress=0\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
	}
}

func TestRepoListJSON(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0001", Repo: "jobforge", Title: "One", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "x\n",
	})
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-0002", Repo: "jobforge", Title: "Two", Status: "in-progress",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "x\n",
	})
	stdout, stderr, code := runPK(t, home, "--json", "repo", "list")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	var env struct {
		OK       bool     `json:"ok"`
		Warnings []string `json:"warnings"`
		Data     struct {
			Repos []struct {
				ID         string `json:"id"`
				GitURL     string `json:"git_url"`
				Open       int    `json:"open"`
				InProgress int    `json:"in_progress"`
			} `json:"repos"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatalf("unmarshal %s: %v", stdout, err)
	}
	if !env.OK || len(env.Warnings) != 0 || len(env.Data.Repos) != 1 {
		t.Fatalf("envelope %+v", env)
	}
	got := env.Data.Repos[0]
	if got.ID != "jobforge" || got.GitURL != jobforgeURL || got.Open != 1 || got.InProgress != 1 {
		t.Fatalf("repo = %+v", got)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stdout), &top); err != nil {
		t.Fatal(err)
	}
	if _, ok := top["error"]; ok {
		t.Fatalf("error present: %s", stdout)
	}
	order := []string{`"id"`, `"git_url"`, `"open"`, `"in_progress"`}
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

func TestRepoListZeroRepos(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	stdout, stderr, code := runPK(t, home, "repo", "list")
	if code != 0 || stderr != "" || stdout != "" {
		t.Fatalf("exit %d stdout %q\n%s", code, stdout, stderr)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("empty list created PARKWAY_HOME: %v", err)
	}
	stdout, stderr, code = runPK(t, home, "--json", "repo", "list")
	if code != 0 || stderr != "" {
		t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("json list created PARKWAY_HOME: %v", err)
	}
	var env struct {
		OK   bool `json:"ok"`
		Data struct {
			Repos []json.RawMessage `json:"repos"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatal(err)
	}
	if !env.OK || len(env.Data.Repos) != 0 || !strings.Contains(stdout, `"repos":[]`) {
		t.Fatalf("stdout = %s", stdout)
	}
}

func TestRepoListIncludesDirectEdit(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	if _, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm"); code != 0 {
		t.Fatalf("new: %d\n%s", code, stderr)
	}
	stdout, stderr, code := runPK(t, home, "repo", "list")
	const openLine = "jobforge\tgit@github.com:org/jobforge.git\topen=1\tin_progress=0\n"
	if code != 0 || stderr != "" || stdout != openLine {
		t.Fatalf("before stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	path := filepath.Join(home, "issues", "jobforge", "jobforge-0001.md")
	text := string(mustRead(t, path))
	edited := strings.Replace(text, "status: open\n", "status: in-progress\n", 1)
	if edited == text {
		t.Fatalf("status line missing:\n%s", text)
	}
	if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code = runPK(t, home, "repo", "list")
	const progress = "jobforge\tgit@github.com:org/jobforge.git\topen=0\tin_progress=1\n"
	if code != 0 || stderr != "" || stdout != progress {
		t.Fatalf("after stdout = %q exit %d\n%s", stdout, code, stderr)
	}
}

func TestRepoListDoesNotSkipUnreadableTicket(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	plant(t, home, "issues/jobforge/jobforge-0001.md", "not a ticket\n")
	plant(t, home, "issues/stray/stray-0001.md", "not a ticket\n")
	stdout, stderr, code := runPK(t, home, "repo", "list")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "issues/jobforge/jobforge-0001.md") {
		t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	stdout, stderr, code = runPK(t, home, "--json", "repo", "list")
	if code != 1 || stderr != "" {
		t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, "issues/jobforge/jobforge-0001.md") {
		t.Fatalf("error = %+v", env.Error)
	}
}

func TestRepoListRejectsNonCanonicalFile(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	plant(t, home, "issues/stray/stray-0001.md", "not a ticket\n")
	const rel = "issues/jobforge/notes.md"
	plant(t, home, rel, "not a ticket\n")
	stdout, stderr, code := runPK(t, home, "repo", "list")
	if code != 1 || stdout != "" || !strings.Contains(stderr, rel) {
		t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	stdout, stderr, code = runPK(t, home, "--json", "repo", "list")
	if code != 1 || stderr != "" {
		t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, rel) {
		t.Fatalf("error = %+v", env.Error)
	}
}

func TestRepoListIgnoresUnregisteredDirectory(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	plant(t, home, "issues/stray/stray-0001.md", "not a ticket\n")
	stdout, stderr, code := runPK(t, home, "repo", "list")
	const want = "jobforge\tgit@github.com:org/jobforge.git\topen=0\tin_progress=0\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
	}
}

func TestReadDoesNotTakeAdvisoryLock(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	if _, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm"); code != 0 {
		t.Fatalf("new: %d\n%s", code, stderr)
	}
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

	type result struct {
		args           []string
		stdout, stderr string
		code           int
	}
	done := make(chan []result, 1)
	go func() {
		commands := [][]string{
			{"show", "jobforge-0001"},
			{"list", "jobforge"},
			{"repo", "list"},
			{"search", "Retry"},
			{"promote", "jobforge-0001"},
		}
		got := make([]result, 0, len(commands))
		for _, args := range commands {
			var stdout, stderr bytes.Buffer
			code := cli.Run(args, []string{"PARKWAY_HOME=" + home}, &stdout, &stderr)
			got = append(got, result{args: args, stdout: stdout.String(), stderr: stderr.String(), code: code})
		}
		done <- got
	}()
	var got []result
	select {
	case got = <-done:
	case <-time.After(2 * time.Second):
		release()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		t.Fatal("reader blocked on parkway.lock")
	}
	for _, r := range got {
		if r.code != 0 || r.stderr != "" || r.stdout == "" {
			t.Fatalf("%v exit %d\nstdout %q\nstderr %s", r.args, r.code, r.stdout, r.stderr)
		}
	}
}

func TestIndexSchemaMatchesSpec(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	if _, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm"); code != 0 {
		t.Fatalf("new: %d\n%s", code, stderr)
	}
	indexPath := filepath.Join(home, "index.sqlite")
	if _, err := os.Stat(indexPath); err != nil {
		t.Fatalf("pk new did not write index.sqlite: %v", err)
	}
	if _, stderr, code := runPK(t, home, "show", "jobforge-0001"); code != 0 {
		t.Fatalf("show: %d\n%s", code, stderr)
	}
	assertMode(t, indexPath, 0o600)
	db, err := sql.Open("sqlite", indexPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`PRAGMA table_info(tickets)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type col struct {
		name, typ   string
		notnull, pk int
	}
	var got []col
	for rows.Next() {
		var cid int
		var item col
		var dflt sql.NullString
		if err := rows.Scan(&cid, &item.name, &item.typ, &item.notnull, &dflt, &item.pk); err != nil {
			t.Fatal(err)
		}
		got = append(got, item)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := []col{
		{"id", "TEXT", 0, 1},
		{"repo", "TEXT", 1, 0},
		{"seq", "INTEGER", 1, 0},
		{"title", "TEXT", 1, 0},
		{"status", "TEXT", 1, 0},
		{"priority", "TEXT", 0, 0},
		{"tags", "TEXT", 1, 0},
		{"branch", "TEXT", 0, 0},
		{"external_id", "TEXT", 0, 0},
		{"external_url", "TEXT", 0, 0},
		{"created_at", "TEXT", 1, 0},
		{"updated_at", "TEXT", 1, 0},
		{"body", "TEXT", 1, 0},
		{"file_mtime_nsec", "INTEGER", 1, 0},
		{"file_size", "INTEGER", 1, 0},
	}
	if len(got) != len(want) {
		t.Fatalf("columns = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("column %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	ticketPath := filepath.Join(home, "issues", "jobforge", "jobforge-0001.md")
	info, err := os.Stat(ticketPath)
	if err != nil {
		t.Fatal(err)
	}
	var (
		id, title, status, tags, body string
		priority                      sql.NullString
		seq                           int
		mtime, size                   int64
	)
	err = db.QueryRow(`SELECT id, seq, title, status, priority, tags, body, file_mtime_nsec, file_size FROM tickets`).Scan(
		&id, &seq, &title, &status, &priority, &tags, &body, &mtime, &size,
	)
	if err != nil {
		t.Fatal(err)
	}
	if id != "jobforge-0001" || seq != 1 || title != "Retry storm" || status != "open" || priority.Valid || tags != "[]" || body != builtinBody {
		t.Fatalf("row id=%s seq=%d title=%s status=%s priority=%+v tags=%s body=%q", id, seq, title, status, priority, tags, body)
	}
	if size != info.Size() || mtime != info.ModTime().UnixNano() {
		t.Fatalf("file stat size=%d mtime=%d, index size=%d mtime=%d", info.Size(), info.ModTime().UnixNano(), size, mtime)
	}
}

type ticketDoc struct {
	ID          string
	Repo        string
	Title       string
	Status      string
	Priority    string
	Tags        []string
	Branch      string
	ExternalID  string
	ExternalURL string
	CreatedAt   string
	UpdatedAt   string
	Body        string
	Mtime       time.Time
}

func writeTicket(t *testing.T, home string, doc ticketDoc) string {
	t.Helper()
	if doc.Repo == "" || doc.ID == "" || doc.Title == "" || doc.Status == "" || doc.CreatedAt == "" || doc.UpdatedAt == "" {
		t.Fatalf("incomplete ticket: %+v", doc)
	}
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "id: %s\n", doc.ID)
	fmt.Fprintf(&b, "repo: %s\n", doc.Repo)
	fmt.Fprintf(&b, "title: %s\n", yamlPlain(doc.Title))
	fmt.Fprintf(&b, "status: %s\n", doc.Status)
	if doc.Priority != "" {
		fmt.Fprintf(&b, "priority: %s\n", doc.Priority)
	}
	if len(doc.Tags) > 0 {
		b.WriteString("tags:\n")
		for _, tag := range doc.Tags {
			fmt.Fprintf(&b, "  - %s\n", yamlPlain(tag))
		}
	}
	if doc.Branch != "" {
		fmt.Fprintf(&b, "branch: %s\n", yamlPlain(doc.Branch))
	}
	if doc.ExternalID != "" {
		fmt.Fprintf(&b, "external_id: %s\n", yamlPlain(doc.ExternalID))
	}
	if doc.ExternalURL != "" {
		fmt.Fprintf(&b, "external_url: %s\n", yamlPlain(doc.ExternalURL))
	}
	fmt.Fprintf(&b, "created_at: %s\n", doc.CreatedAt)
	fmt.Fprintf(&b, "updated_at: %s\n", doc.UpdatedAt)
	b.WriteString("---\n\n")
	b.WriteString(doc.Body)
	dir := filepath.Join(home, "issues", doc.Repo)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, doc.ID+".md")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	if !doc.Mtime.IsZero() {
		if err := os.Chtimes(path, doc.Mtime, doc.Mtime); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func yamlPlain(s string) string {
	if s == "" {
		return `""`
	}
	if strings.ContainsAny(s, ":#{}[]&*!|>%@`'\",\n") || strings.HasPrefix(s, " ") || strings.HasSuffix(s, " ") {
		return strconv.Quote(s)
	}
	return s
}

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return ts
}

func plant(t *testing.T, home, rel, contents string) {
	t.Helper()
	abs := filepath.Join(home, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

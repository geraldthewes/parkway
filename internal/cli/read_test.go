package cli_test

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/geraldthewes/parkway/internal/cli"
	"github.com/geraldthewes/parkway/internal/ticket"
)

const stamp = "2026-12-10T12:20:00Z"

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
				t.Errorf("exit = %d, want 2\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
			}
			asJSON := false
			for _, arg := range args {
				if arg == "--json" {
					asJSON = true
				}
			}
			if asJSON {
				if stderr != "" {
					t.Errorf("stderr = %q, want empty", stderr)
				}
				env := decodeEnv(t, stdout)
				if env.Error == nil || env.Error.Code != "usage" || !strings.Contains(env.Error.Message, "pk repo list") {
					t.Fatalf("error = %+v, want code usage mentioning %q", env.Error, "pk repo list")
				}
				return
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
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
			t.Errorf("exit = %d, want 1\nstderr:\n%s", code, stderr)
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if !strings.Contains(stderr, "missing") {
			t.Errorf("stderr = %q, want it to contain %q", stderr, "missing")
		}
		if _, err := os.Stat(home); !os.IsNotExist(err) {
			t.Errorf("unknown repo created PARKWAY_HOME: %v", err)
		}

		stdout, stderr, code = runPK(t, home, "--json", "list", "missing")
		if code != 1 || stderr != "" {
			t.Errorf("json exit %d, want 1\nstdout:\n%s\nstderr = %q, want empty", code, stdout, stderr)
		}
		env := decodeEnv(t, stdout)
		if env.Error == nil || env.Error.Code != "not_found" || !strings.Contains(env.Error.Message, "missing") {
			t.Fatalf("error = %+v, want code not_found mentioning %q", env.Error, "missing")
		}
	})

	t.Run("other spelling", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		addJobforge(t, home)
		stdout, stderr, code := runPK(t, home, "--json", "list", "Jobforge")
		if code != 1 || stderr != "" {
			t.Errorf("exit %d, want 1\nstdout:\n%s\nstderr = %q, want empty", code, stdout, stderr)
		}
		env := decodeEnv(t, stdout)
		if env.Error == nil || env.Error.Code != "not_found" || !strings.Contains(env.Error.Message, "Jobforge") {
			t.Fatalf("error = %+v, want code not_found mentioning %q", env.Error, "Jobforge")
		}
	})
}

func TestShowRequiresTheFullID(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	outsideCheckout(t)
	addJobforge(t, home)
	created, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm")
	if code != 0 || stderr != "" {
		t.Fatalf("new: exit %d\n%s", code, stderr)
	}
	id := printedID(t, created, "retry-storm")
	want := string(mustRead(t, ticketFile(home, id)))
	stdout, stderr, code := runPK(t, home, "show", id)
	if code != 0 || stderr != "" || stdout != want {
		t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	for _, bad := range []string{"jobforge-1", "jobforge-0001", "jobforge-00000001"} {
		t.Run(bad, func(t *testing.T) {
			stdout, stderr, code := runPK(t, home, "--json", "show", bad)
			if code != 1 || stderr != "" {
				t.Errorf("%s exit %d\n%s\n%s", bad, code, stdout, stderr)
			}
			env := decodeEnv(t, stdout)
			if env.Error == nil || env.Error.Code != "invalid" || !strings.Contains(env.Error.Message, bad) {
				t.Errorf("%s error = %+v", bad, env.Error)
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
	id := ticketIDFromJSON(t, created)
	stdout, stderr, code := runPK(t, home, "show", "--json", id)
	if code != 0 || stderr != "" {
		t.Errorf("show: exit %d\n%s\n%s", code, stdout, stderr)
	}
	assertShowObject(t, stdout, title, "say-hello-now-there")
	if stdout != created {
		t.Fatalf("show JSON\n%s\nnew JSON\n%s", stdout, created)
	}
}

func TestShowJSONObject(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const body = "## Context\n"
	writeTicket(t, home, ticketDoc{
		ID:        "jobforge-00000001-ticket",
		Repo:      "jobforge",
		Title:     "Worker retry storm when queue broker hiccups",
		Status:    "open",
		Priority:  "high",
		Tags:      []string{"queue", "retries"},
		CreatedAt: "2026-12-10T12:20:00Z",
		UpdatedAt: "2026-12-10T12:20:00Z",
		Body:      body,
	})
	stdout, stderr, code := runPK(t, home, "--json", "show", "jobforge-00000001-ticket")
	if code != 0 || stderr != "" {
		t.Errorf("exit %d\n%s\n%s", code, stdout, stderr)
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
		t.Errorf("envelope ok=%v warnings=%#v", env.OK, env.Warnings)
	}
	got := env.Data.Ticket
	if got.ID != "jobforge-00000001-ticket" || got.Repo != "jobforge" || got.Title != "Worker retry storm when queue broker hiccups" || got.Status != "open" {
		t.Errorf("ticket = %+v", got)
	}
	if got.Priority == nil || *got.Priority != "high" || got.Branch != nil || got.ExternalID != nil || got.ExternalURL != nil {
		t.Errorf("optional = %+v", got)
	}
	if strings.Join(got.Tags, ",") != "queue,retries" || got.Body != body || got.Path != "issues/jobforge/jobforge-00000001-ticket.md" {
		t.Errorf("ticket = %+v", got)
	}
	if got.CreatedAt != "2026-12-10T12:20:00Z" || got.UpdatedAt != got.CreatedAt {
		t.Errorf("timestamps %q %q", got.CreatedAt, got.UpdatedAt)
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
			t.Errorf("%s = %s", key, raw.Data.Ticket[key])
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
	created, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm")
	if code != 0 || stderr != "" {
		t.Fatalf("new: exit %d\n%s", code, stderr)
	}
	id := printedID(t, created, "retry-storm")
	path := ticketFile(home, id)
	if _, stderr, code := runPK(t, home, "show", id); code != 0 {
		t.Errorf("first show: exit %d\n%s", code, stderr)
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
	stdout, stderr, code := runPK(t, home, "show", id)
	if code != 0 || stderr != "" {
		t.Errorf("show: exit %d\n%s", code, stderr)
	}
	if stdout != original {
		t.Errorf("stdout = %q\nwant the logged body", stdout)
	}
	if string(mustRead(t, path)) != original {
		t.Errorf("show left the hand edit in the ticket file")
	}
	stdout, stderr, code = runPK(t, home, "--json", "show", id)
	if code != 0 || stderr != "" {
		t.Errorf("json show: exit %d\n%s\n%s", code, stdout, stderr)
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
	if env.Data.Ticket.Body != builtinBody {
		t.Fatalf("body = %q", env.Data.Ticket.Body)
	}
}

func TestShowCanonicalID(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	if _, stderr, code := runPK(t, home, "repo", "add", "jobforge", "--git-url", jobforgeURL); code != 0 {
		t.Fatalf("jobforge: %d\n%s", code, stderr)
	}
	wide := writeTicket(t, home, ticketDoc{
		ID: "jobforge-000009rg-ticket", Repo: "jobforge", Title: "Past four digits", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "wide\n",
	})
	stdout, stderr, code := runPK(t, home, "show", "jobforge-000009rg-ticket")
	if code != 0 || stderr != "" || stdout != string(mustRead(t, wide)) {
		t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	for _, bad := range []string{"jobforge-10000", "job-forge-1"} {
		t.Run(bad, func(t *testing.T) {
			stdout, stderr, code := runPK(t, home, "--json", "show", bad)
			if code != 1 || stderr != "" {
				t.Errorf("%s exit %d\n%s\n%s", bad, code, stdout, stderr)
			}
			env := decodeEnv(t, stdout)
			if env.Error == nil || env.Error.Code != "invalid" {
				t.Errorf("%s error = %+v", bad, env.Error)
			}
		})
	}
	stdout, stderr, code = runPK(t, home, "--json", "show", "jobforge-000009rg-ticket")
	if code != 0 || stderr != "" {
		t.Errorf("json exit %d\n%s\n%s", code, stdout, stderr)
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
	if env.Data.Ticket.ID != "jobforge-000009rg-ticket" {
		t.Fatalf("id = %q", env.Data.Ticket.ID)
	}
}

func TestShowUnknownTicketIsNotFound(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	stdout, stderr, code := runPK(t, home, "show", "jobforge-00000001-ticket")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "jobforge-00000001-ticket") {
		t.Errorf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	stdout, stderr, code = runPK(t, home, "--json", "show", "Jobforge-k7m2qx4p-missing")
	if code != 1 || stderr != "" {
		t.Errorf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "not_found" || !strings.Contains(env.Error.Message, "Jobforge-k7m2qx4p-missing") {
		t.Fatalf("error = %+v", env.Error)
	}
}

func TestShowInvalidIDIsInvalid(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	stdout, stderr, code := runPK(t, home, "show")
	if code != 2 || stdout != "" || !strings.Contains(stderr, "ticket id is required") {
		t.Errorf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("usage created PARKWAY_HOME: %v", err)
	}
	stdout, stderr, code = runPK(t, home, "--json", "show", "nope")
	if code != 1 || stderr != "" {
		t.Errorf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "invalid" || !strings.Contains(env.Error.Message, "nope") {
		t.Errorf("error = %+v", env.Error)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("invalid id created PARKWAY_HOME: %v", err)
	}
}

func TestShowOfUnloggedFileIsNotFound(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const rel = "issues/jobforge/jobforge-00000001-ticket.md"
	const raw = `---
id: jobforge-1
repo: jobforge
title: Worker retry storm when queue broker hiccups
status: open
created_at: 2026-12-10T12:20:00Z
updated_at: 2026-12-10T12:20:00Z
---

## Context
`
	plant(t, home, rel, raw)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000002-ticket", Repo: "jobforge", Title: "Still readable", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "ok\n",
	})
	stdout, stderr, code := runPK(t, home, "show", "jobforge-00000001-ticket")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "jobforge-00000001-ticket") {
		t.Errorf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	stdout, stderr, code = runPK(t, home, "--json", "show", "jobforge-00000001-ticket")
	if code != 1 || stderr != "" {
		t.Errorf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "not_found" || !strings.Contains(env.Error.Message, "jobforge-00000001-ticket") {
		t.Errorf("error = %+v", env.Error)
	}
	if string(mustRead(t, filepath.Join(home, "issues", "jobforge", "jobforge-00000001-ticket.md"))) != raw {
		t.Errorf("show rewrote the unlogged file")
	}
	stdout, stderr, code = runPK(t, home, "show", "jobforge-00000002-ticket")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "Still readable") {
		t.Fatalf("sibling show exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	stdout, stderr, code = runPK(t, home, "--json", "reindex")
	if code != 1 || stderr != "" {
		t.Fatalf("reindex exit %d\n%s\n%s", code, stdout, stderr)
	}
	env = decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, rel) {
		t.Fatalf("reindex error = %+v", env.Error)
	}
	if got := indexTitles(t, home); got["jobforge-00000001-ticket"] != "" || got["jobforge-00000002-ticket"] != "Still readable" {
		t.Fatalf("index = %+v", got)
	}
}

func TestShowOverwritesABrokenProjection(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{name: "unparsed", body: "this is not a ticket\n"},
		{name: "repo", body: "---\nid: jobforge-00000001-ticket\nrepo: other\ntitle: T\nstatus: open\ncreated_at: " + stamp + "\nupdated_at: " + stamp + "\n---\n\n"},
		{name: "status", body: "---\nid: jobforge-00000001-ticket\nrepo: jobforge\ntitle: T\nstatus: parked\ncreated_at: " + stamp + "\nupdated_at: " + stamp + "\n---\n\n"},
		{name: "priority", body: "---\nid: jobforge-00000001-ticket\nrepo: jobforge\ntitle: T\nstatus: open\npriority: urgent\ncreated_at: " + stamp + "\nupdated_at: " + stamp + "\n---\n\n"},
		{name: "title", body: "---\nid: jobforge-00000001-ticket\nrepo: jobforge\ntitle: \"\"\nstatus: open\ncreated_at: " + stamp + "\nupdated_at: " + stamp + "\n---\n\n"},
		{name: "tag", body: "---\nid: jobforge-00000001-ticket\nrepo: jobforge\ntitle: T\nstatus: open\ntags:\n  - \"\"\ncreated_at: " + stamp + "\nupdated_at: " + stamp + "\n---\n\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "parkway")
			addJobforge(t, home)
			path := writeTicket(t, home, ticketDoc{
				ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Kept", Status: "open",
				CreatedAt: stamp, UpdatedAt: stamp, Body: "ok\n",
			})
			if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			stdout, stderr, code := runPK(t, home, "show", "jobforge-00000001-ticket")
			if code != 0 || stderr != "" || !strings.Contains(stdout, "title: Kept\n") || strings.Contains(stdout, tc.body) {
				t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
			}
			if string(mustRead(t, path)) != stdout {
				t.Errorf("show left the broken projection in place")
			}
			got := showTicket(t, home, "jobforge-00000001-ticket")
			if got.Title != "Kept" || got.Status != "open" || got.Body != "ok\n" {
				t.Fatalf("ticket = %+v", got)
			}
		})
	}
}

func TestShowKeeps48CharacterPriorSlug(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	id := "jobforge-00000001-" + strings.Repeat("b", 48)
	writeTicket(t, home, ticketDoc{
		ID: id, Repo: "jobforge", Title: "Long",
		Status: "open", CreatedAt: stamp, UpdatedAt: stamp, Body: "x\n",
	})
	stdout, stderr, code := runPK(t, home, "show", id)
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d\n%s", code, stderr)
	}
	if !strings.Contains(stdout, "id: "+id+"\n") {
		t.Fatalf("show = %q", stdout)
	}
}

func TestListAlignsColumnsWhenIDsAndStatusesDiffer(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	longSlug := strings.Repeat("b", 48)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000002-" + longSlug, Repo: "jobforge", Title: "Long",
		Status: "open", CreatedAt: stamp, UpdatedAt: "2026-12-10T18:00:00Z", Body: "x\n",
	})
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-a", Repo: "jobforge", Title: "C++",
		Status: "in-progress", Priority: "critical", Type: "refactor",
		CreatedAt: stamp, UpdatedAt: "2026-12-10T12:00:00Z", Body: "x\n",
	})
	stdout, stderr, code := runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d\n%s", code, stderr)
	}
	want := "jobforge-00000002-" + longSlug + "  open         -         -         Long\n" +
		"jobforge-00000001-a                                                 in-progress  critical  refactor  C++\n"
	if stdout != want {
		t.Fatalf("stdout = %q\nwant %q", stdout, want)
	}
}

func TestListDefaultLine(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Worker retry storm when queue broker hiccups",
		Status: "open", Priority: "high", CreatedAt: stamp, UpdatedAt: stamp, Body: "## Context\n",
	})
	stdout, stderr, code := runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" {
		t.Errorf("exit %d\n%s", code, stderr)
	}
	const want = "jobforge-00000001-ticket  open  high  -  Worker retry storm when queue broker hiccups\n"
	if stdout != want {
		t.Fatalf("stdout = %q\nwant %q", stdout, want)
	}
}

func TestListOrdersByUpdatedAtThenID(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	docs := []ticketDoc{
		{ID: "jobforge-00000006-ticket", Title: "UpdatedWins", Status: "open", UpdatedAt: "2026-12-10T18:00:00Z", Mtime: mustTime(t, "2026-12-10T10:00:00Z")},
		{ID: "jobforge-00000001-ticket", Title: "MtimeWins", Status: "in-progress", UpdatedAt: "2026-12-10T10:00:00Z", Mtime: mustTime(t, "2026-12-10T16:00:00Z")},
		{ID: "jobforge-00000002-ticket", Title: "Newest", Status: "open", UpdatedAt: "2026-12-10T15:00:00Z", Mtime: mustTime(t, "2026-12-10T15:00:00Z")},
		{ID: "jobforge-000009rf-ticket", Title: "Older", Status: "open", UpdatedAt: "2026-12-10T12:00:00Z", Mtime: mustTime(t, "2026-12-10T12:00:00Z")},
		{ID: "jobforge-000009rg-ticket", Title: "OldestSeq", Status: "open", UpdatedAt: "2026-12-10T12:00:00Z", Mtime: mustTime(t, "2026-12-10T12:00:00Z")},
		{ID: "jobforge-00000003-ticket", Title: "Hidden", Status: "completed", UpdatedAt: "2026-12-10T17:00:00Z", Mtime: mustTime(t, "2026-12-10T09:00:00Z")},
		{ID: "jobforge-00000004-ticket", Title: "Closed", Status: "closed", UpdatedAt: "2026-12-10T08:00:00Z", Mtime: mustTime(t, "2026-12-10T08:00:00Z")},
	}
	for _, doc := range docs {
		doc.Repo = "jobforge"
		doc.CreatedAt = stamp
		doc.Body = "x\n"
		writeTicket(t, home, doc)
	}
	stdout, stderr, code := runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" {
		t.Errorf("exit %d\n%s", code, stderr)
	}
	const want = "jobforge-00000006-ticket  open         -  -  UpdatedWins\n" +
		"jobforge-00000002-ticket  open         -  -  Newest\n" +
		"jobforge-000009rf-ticket  open         -  -  Older\n" +
		"jobforge-000009rg-ticket  open         -  -  OldestSeq\n" +
		"jobforge-00000001-ticket  in-progress  -  -  MtimeWins\n"
	if stdout != want {
		t.Errorf("stdout = %q\nwant %q", stdout, want)
	}

	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--status", "completed")
	if code != 0 || stderr != "" {
		t.Errorf("completed exit %d\n%s", code, stderr)
	}
	const completed = "jobforge-00000003-ticket  completed  -  -  Hidden\n"
	if stdout != completed {
		t.Errorf("completed stdout = %q\nwant %q", stdout, completed)
	}

	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--status", "completed", "--status", "closed")
	const both = "jobforge-00000003-ticket  completed  -  -  Hidden\njobforge-00000004-ticket  closed     -  -  Closed\n"
	if code != 0 || stderr != "" {
		t.Errorf("replaced exit %d\n%s", code, stderr)
	}
	if stdout != both {
		t.Errorf("replaced stdout = %q\nwant %q", stdout, both)
	}

	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--status", "open")
	const opens = "jobforge-00000006-ticket  open  -  -  UpdatedWins\njobforge-00000002-ticket  open  -  -  Newest\njobforge-000009rf-ticket  open  -  -  Older\njobforge-000009rg-ticket  open  -  -  OldestSeq\n"
	if code != 0 || stderr != "" {
		t.Errorf("open exit %d\n%s", code, stderr)
	}
	if stdout != opens {
		t.Errorf("open stdout = %q\nwant %q", stdout, opens)
	}
}

func TestListFiltersTagsAndPriority(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	when := mustTime(t, stamp)
	docs := []ticketDoc{
		{ID: "jobforge-00000001-ticket", Title: "Both", Status: "open", Priority: "high", Tags: []string{"a", "b"}},
		{ID: "jobforge-00000002-ticket", Title: "OnlyA", Status: "open", Priority: "high", Tags: []string{"a"}},
		{ID: "jobforge-00000003-ticket", Title: "NoPri", Status: "open", Tags: []string{"a", "b"}},
		{ID: "jobforge-00000004-ticket", Title: "Done", Status: "completed", Priority: "high", Tags: []string{"a", "b"}},
		{ID: "jobforge-00000005-ticket", Title: "Case", Status: "open", Priority: "high", Tags: []string{"A", "b"}},
		{ID: "jobforge-00000006-ticket", Title: "Low", Status: "open", Priority: "low"},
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
	const both = "jobforge-00000001-ticket  open  high  -  Both\njobforge-00000003-ticket  open  -     -  NoPri\n"
	if code != 0 || stderr != "" || stdout != both {
		t.Errorf("tags stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--priority", "high")
	const highs = "jobforge-00000001-ticket  open  high  -  Both\njobforge-00000002-ticket  open  high  -  OnlyA\njobforge-00000005-ticket  open  high  -  Case\n"
	if code != 0 || stderr != "" || stdout != highs {
		t.Errorf("priority stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--tag=a", "--tag=b", "--priority=high")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket  open  high  -  Both\n" {
		t.Errorf("both filters stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--status=completed", "--tag=a")
	if code != 0 || stderr != "" || stdout != "jobforge-00000004-ticket  completed  high  -  Done\n" {
		t.Errorf("completed tag stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--priority", "low", "--priority", "high")
	const either = "jobforge-00000001-ticket  open  high  -  Both\n" +
		"jobforge-00000002-ticket  open  high  -  OnlyA\n" +
		"jobforge-00000005-ticket  open  high  -  Case\n" +
		"jobforge-00000006-ticket  open  low   -  Low\n"
	if code != 0 || stderr != "" || stdout != either {
		t.Errorf("priority or stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--priority", "low")
	if code != 0 || stderr != "" || stdout != "jobforge-00000006-ticket  open  low  -  Low\n" {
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
				t.Errorf("exit %d\n%s\n%s", code, stdout, stderr)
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
		t.Errorf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--tag", "--json")
	if code != 0 || stderr != "" || stdout != "" {
		t.Errorf("tag --json exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	if strings.HasPrefix(stdout, "{") {
		t.Fatalf("stdout = %s", stdout)
	}
}

func TestListJSONOmitsBody(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Worker retry storm when queue broker hiccups",
		Status: "open", Priority: "high", Tags: []string{"queue"}, Branch: "",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "secret body\n",
	})
	stdout, stderr, code := runPK(t, home, "list", "jobforge", "--json", "--status=open")
	if code != 0 || stderr != "" {
		t.Errorf("exit %d\n%s\n%s", code, stdout, stderr)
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
		t.Errorf("ticket = %+v", got)
	}
	if got.Priority == nil || *got.Priority != "high" || got.Type != nil || strings.Join(got.Tags, ",") != "queue" || got.Branch != nil || got.ExternalID != nil || got.UpdatedAt != stamp {
		t.Errorf("ticket = %+v", got)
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
			t.Errorf("list object includes %s: %s", key, stdout)
		}
	}
	if string(raw.Data.Tickets[0]["branch"]) != "null" || string(raw.Data.Tickets[0]["external_id"]) != "null" || string(raw.Data.Tickets[0]["type"]) != "null" {
		t.Errorf("nulls = %s", stdout)
	}
	if string(raw.Data.Tickets[0]["tags"]) != `["queue"]` {
		t.Fatalf("tags = %s", raw.Data.Tickets[0]["tags"])
	}

	if _, stderr, code := runPK(t, home, "update", "jobforge-00000001-ticket", "--type", "feat"); code != 0 {
		t.Fatalf("set type: exit %d\n%s", code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--json", "--status=open")
	if code != 0 || stderr != "" {
		t.Fatalf("typed list exit %d\n%s\n%s", code, stdout, stderr)
	}
	if err := json.Unmarshal([]byte(stdout), &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw.Data.Tickets) != 1 || string(raw.Data.Tickets[0]["type"]) != `"feat"` {
		t.Fatalf("type = %s", stdout)
	}

	logText := string(mustRead(t, filepath.Join(home, "ops.jsonl")))
	stdout, stderr, code = runPK(t, home, "--json", "list", "jobforge", "--type", "feature")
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

func TestListEmptyRepoPrintsNothing(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	stdout, stderr, code := runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || stdout != "" {
		t.Errorf("exit %d stdout %q\n%s", code, stdout, stderr)
	}
	stdout, stderr, code = runPK(t, home, "--json", "list", "jobforge")
	if code != 0 || stderr != "" {
		t.Errorf("json exit %d\n%s\n%s", code, stdout, stderr)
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
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "First", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Mtime: when, Body: "a\n",
	})
	second := writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000002-ticket", Repo: "jobforge", Title: "Second", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Mtime: when, Body: "b\n",
	})
	stdout, stderr, code := runPK(t, home, "list", "jobforge")
	const both = "jobforge-00000001-ticket  open  -  -  First\njobforge-00000002-ticket  open  -  -  Second\n"
	if code != 0 || stderr != "" || stdout != both {
		t.Errorf("stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	if err := os.Remove(second); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || stdout != both {
		t.Errorf("after delete stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	if _, err := os.Stat(second); !os.IsNotExist(err) {
		t.Fatal("list recreated the deleted ticket file")
	}
	stdout, stderr, code = runPK(t, home, "show", "jobforge-00000002-ticket")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "title: Second\n") {
		t.Errorf("show deleted exit %d stdout %q\n%s", code, stdout, stderr)
	}
	if _, err := os.Stat(second); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, "issues", "jobforge", "jobforge-00000001-ticket.md")
	text := string(mustRead(t, path))
	if !strings.Contains(text, "title: First\n") {
		t.Fatalf("file = %s", text)
	}
	edited := strings.Replace(text, "title: First\n", "title: Renamed\n", 1)
	if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "jobforge-00000001-ticket  open  -  -  First\n") {
		t.Errorf("renamed stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	if string(mustRead(t, path)) != edited {
		t.Fatal("list rewrote the hand-edited ticket file")
	}
}

func TestListIgnoresFilesOutsideRegisteredRepos(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Kept", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "a\n",
	})
	plant(t, home, "issues/stray/stray-0001.md", "not frontmatter\n")
	plant(t, home, "issues/jobforge/notes.md", "not frontmatter\n")
	plant(t, home, "issues/jobforge/jobforge-1.md", "not frontmatter\n")
	stdout, stderr, code := runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket  open  -  -  Kept\n" {
		t.Fatalf("stdout = %q exit %d\n%s", stdout, code, stderr)
	}
}

func TestListDoesNotSkipUnreadableTicket(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "Keep", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "a\n",
	})
	plant(t, home, "issues/jobforge/jobforge-00000002-ticket.md", "---\nid: jobforge-2\nrepo: jobforge\ntitle: Bad\nstatus: open\ncreated_at: "+stamp+"\nupdated_at: "+stamp+"\n---\n\n")
	stdout, stderr, code := runPK(t, home, "list", "jobforge")
	if code != 0 || stderr != "" || stdout != "jobforge-00000001-ticket  open  -  -  Keep\n" {
		t.Errorf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	stdout, stderr, code = runPK(t, home, "--json", "list", "jobforge")
	if code != 0 || stderr != "" || !strings.Contains(stdout, `"id":"jobforge-00000001-ticket"`) {
		t.Errorf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
}

func TestRepoListShowsCounts(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	when := mustTime(t, stamp)
	for _, doc := range []ticketDoc{
		{ID: "jobforge-00000001-ticket", Title: "One", Status: "open"},
		{ID: "jobforge-00000002-ticket", Title: "Two", Status: "open"},
		{ID: "jobforge-00000003-ticket", Title: "Three", Status: "in-progress"},
		{ID: "jobforge-00000004-ticket", Title: "Four", Status: "completed"},
		{ID: "jobforge-00000005-ticket", Title: "Five", Status: "closed"},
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
		{ID: "A-aaaaaaaa-one", Repo: "A", Title: "A1", Status: "open"},
		{ID: "A-bbbbbbbb-two", Repo: "A", Title: "A2", Status: "open"},
		{ID: "a-cccccccc-one", Repo: "a", Title: "a1", Status: "in-progress"},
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
		ID: "jobforge-00000001-ticket", Repo: "jobforge", Title: "One", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "x\n",
	})
	writeTicket(t, home, ticketDoc{
		ID: "jobforge-00000002-ticket", Repo: "jobforge", Title: "Two", Status: "in-progress",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "x\n",
	})
	stdout, stderr, code := runPK(t, home, "--json", "repo", "list")
	if code != 0 || stderr != "" {
		t.Errorf("exit %d\n%s\n%s", code, stdout, stderr)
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
		t.Errorf("repo = %+v", got)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stdout), &top); err != nil {
		t.Fatal(err)
	}
	if _, ok := top["error"]; ok {
		t.Fatalf("error present: %s", stdout)
	}
}

func TestRepoListZeroRepos(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	stdout, stderr, code := runPK(t, home, "repo", "list")
	if code != 0 || stderr != "" || stdout != "" {
		t.Errorf("exit %d stdout %q\n%s", code, stdout, stderr)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("empty list created PARKWAY_HOME: %v", err)
	}
	stdout, stderr, code = runPK(t, home, "--json", "repo", "list")
	if code != 0 || stderr != "" {
		t.Errorf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("json list created PARKWAY_HOME: %v", err)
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
	created, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm")
	if code != 0 || stderr != "" {
		t.Fatalf("new: %d\n%s", code, stderr)
	}
	printedID(t, created, "retry-storm")
	stdout, stderr, code := runPK(t, home, "repo", "list")
	const openLine = "jobforge\tgit@github.com:org/jobforge.git\topen=1\tin_progress=0\n"
	if code != 0 || stderr != "" || stdout != openLine {
		t.Errorf("before stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	_, path := soleTicket(t, home, "jobforge")
	text := string(mustRead(t, path))
	edited := strings.Replace(text, "status: open\n", "status: in-progress\n", 1)
	if edited == text {
		t.Fatalf("status line missing:\n%s", text)
	}
	if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code = runPK(t, home, "repo", "list")
	if code != 0 || stderr != "" || stdout != openLine {
		t.Fatalf("after stdout = %q exit %d\n%s", stdout, code, stderr)
	}
	if string(mustRead(t, path)) != edited {
		t.Fatal("repo list rewrote the hand-edited ticket file")
	}
}

func TestRepoListDoesNotSkipUnreadableTicket(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	plant(t, home, "issues/jobforge/jobforge-00000001-ticket.md", "not a ticket\n")
	plant(t, home, "issues/stray/stray-0001.md", "not a ticket\n")
	stdout, stderr, code := runPK(t, home, "repo", "list")
	const want = "jobforge\tgit@github.com:org/jobforge.git\topen=0\tin_progress=0\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Errorf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	stdout, stderr, code = runPK(t, home, "--json", "repo", "list")
	if code != 0 || stderr != "" || !strings.Contains(stdout, `"open":0`) {
		t.Errorf("json exit %d\n%s\n%s", code, stdout, stderr)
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
	created, stderr, code := runPK(t, home, "new", "jobforge", "Retry storm")
	if code != 0 || stderr != "" {
		t.Fatalf("new: %d\n%s", code, stderr)
	}
	id := printedID(t, created, "retry-storm")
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
			{"show", id},
			{"list", "jobforge"},
			{"repo", "list"},
			{"search", "Retry"},
			{"promote", id},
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
	case <-time.After(45 * time.Second):
		release()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		t.Fatal("reader blocked on parkway.lock")
	}
	for _, r := range got {
		if r.code != 0 || r.stderr != "" || r.stdout == "" {
			t.Errorf("%v exit %d\nstdout %q\nstderr %s", r.args, r.code, r.stdout, r.stderr)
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
		{"title", "TEXT", 1, 0},
		{"status", "TEXT", 1, 0},
		{"priority", "TEXT", 0, 0},
		{"type", "TEXT", 0, 0},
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
			t.Errorf("column %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	wantID, ticketPath := soleTicket(t, home, "jobforge")
	info, err := os.Stat(ticketPath)
	if err != nil {
		t.Fatal(err)
	}
	var (
		id, title, status, tags, body string
		priority                      sql.NullString
		mtime, size                   int64
	)
	err = db.QueryRow(`SELECT id, title, status, priority, tags, body, file_mtime_nsec, file_size FROM tickets`).Scan(
		&id, &title, &status, &priority, &tags, &body, &mtime, &size,
	)
	if err != nil {
		t.Fatal(err)
	}
	if id != wantID || title != "Retry storm" || status != "open" || priority.Valid || tags != "[]" || body != builtinBody {
		t.Errorf("row id=%s title=%s status=%s priority=%+v tags=%s body=%q", id, title, status, priority, tags, body)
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
	Type        string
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
	recordFixture(t, home, doc)
	tkt := ticket.Ticket{
		ID:          doc.ID,
		Repo:        doc.Repo,
		Title:       doc.Title,
		Status:      doc.Status,
		Priority:    doc.Priority,
		Type:        doc.Type,
		Tags:        doc.Tags,
		Branch:      doc.Branch,
		ExternalID:  doc.ExternalID,
		ExternalURL: doc.ExternalURL,
		CreatedAt:   doc.CreatedAt,
		UpdatedAt:   doc.UpdatedAt,
		Body:        doc.Body,
	}
	if err := ticket.WriteProjected(home, tkt); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, "issues", doc.Repo, doc.ID+".md")
	if !doc.Mtime.IsZero() {
		if err := os.Chtimes(path, doc.Mtime, doc.Mtime); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

// fixtureActor is a valid ULID so planted ops replay.
const fixtureActor = "00000000000000000000000000"

func recordFixture(tb testing.TB, home string, doc ticketDoc) {
	tb.Helper()
	appendFixture(tb, home, fixtureCreate{
		V: 1, OpID: fixtureULID(tb), At: doc.CreatedAt, Actor: fixtureActor,
		Repo: doc.Repo, ID: doc.ID, Op: "create",
		Title: doc.Title, Body: doc.Body, Status: doc.Status,
	})
	var changes []fixtureChange
	if doc.Priority != "" {
		changes = append(changes, fixtureChange{Field: "priority", Value: doc.Priority})
	}
	if doc.Type != "" {
		changes = append(changes, fixtureChange{Field: "type", Value: doc.Type})
	}
	for _, tag := range doc.Tags {
		changes = append(changes, fixtureChange{Field: "add_tag", Value: tag})
	}
	if doc.Branch != "" {
		changes = append(changes, fixtureChange{Field: "branch", Value: doc.Branch})
	}
	if doc.ExternalID != "" {
		changes = append(changes, fixtureChange{Field: "external_id", Value: doc.ExternalID})
	}
	if doc.ExternalURL != "" {
		changes = append(changes, fixtureChange{Field: "external_url", Value: doc.ExternalURL})
	}
	if doc.UpdatedAt != doc.CreatedAt && len(changes) == 0 {
		changes = append(changes, fixtureChange{Field: "title", Value: doc.Title})
	}
	if len(changes) == 0 {
		return
	}
	appendFixture(tb, home, fixtureUpdate{
		V: 1, OpID: fixtureULID(tb), At: doc.UpdatedAt, Actor: fixtureActor,
		Repo: doc.Repo, ID: doc.ID, Op: "update", Changes: changes,
	})
}

type fixtureChange struct {
	Field string `json:"field"`
	Value string `json:"value"`
}

type fixtureCreate struct {
	V      int    `json:"v"`
	OpID   string `json:"op_id"`
	At     string `json:"at"`
	Actor  string `json:"actor"`
	Repo   string `json:"repo"`
	ID     string `json:"id"`
	Op     string `json:"op"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	Status string `json:"status"`
}

type fixtureUpdate struct {
	V       int             `json:"v"`
	OpID    string          `json:"op_id"`
	At      string          `json:"at"`
	Actor   string          `json:"actor"`
	Repo    string          `json:"repo"`
	ID      string          `json:"id"`
	Op      string          `json:"op"`
	Changes []fixtureChange `json:"changes"`
}

func appendFixture(tb testing.TB, home string, op any) {
	tb.Helper()
	raw, err := json.Marshal(op)
	if err != nil {
		tb.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(home, "ops.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		tb.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Write(append(raw, '\n')); err != nil {
		tb.Fatal(err)
	}
}

func fixtureULID(tb testing.TB) string {
	tb.Helper()
	id, err := ulid.New(ulid.Timestamp(time.Now()), rand.Reader)
	if err != nil {
		tb.Fatal(err)
	}
	return id.String()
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

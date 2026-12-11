package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPromotePrintsGitURLAndFullBodyWithoutChangingFile(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const body = "## Context\n\nThe queue retries forever.\n"
	path := writeTicket(t, home, ticketDoc{
		ID:        "jobforge-0001",
		Repo:      "jobforge",
		Title:     "Retry storm",
		Status:    "in-progress",
		Branch:    "feat/retry-storm",
		CreatedAt: stamp,
		UpdatedAt: stamp,
		Body:      body,
	})
	before := mustRead(t, path)
	reposBefore := mustRead(t, filepath.Join(home, "repos.toml"))

	stdout, stderr, code := runPK(t, home, "promote", "jobforge-0001")

	const want = "id: jobforge-0001\n" +
		"repo: jobforge\n" +
		"git_url: git@github.com:org/jobforge.git\n" +
		"title: Retry storm\n" +
		"status: in-progress\n" +
		"priority: ~\n" +
		"tags: []\n" +
		"branch: feat/retry-storm\n" +
		"external_id: ~\n" +
		"external_url: ~\n" +
		"\n" +
		body
	if code != 0 || stderr != "" || stdout != want {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if !bytes.Equal(mustRead(t, path), before) {
		t.Fatal("promote changed the ticket file")
	}
	if !bytes.Equal(mustRead(t, filepath.Join(home, "repos.toml")), reposBefore) {
		t.Fatal("promote changed repos.toml")
	}
}

func TestPromoteJSONPayloadUsesNullsAndOmitsShowFields(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const body = "## Context\n\nThe queue retries forever.\n"
	path := writeTicket(t, home, ticketDoc{
		ID:        "jobforge-0001",
		Repo:      "jobforge",
		Title:     "Retry storm",
		Status:    "in-progress",
		Branch:    "feat/retry-storm",
		CreatedAt: stamp,
		UpdatedAt: stamp,
		Body:      body,
	})
	before := mustRead(t, path)
	const want = `{"ok":true,"warnings":[],"data":{"payload":{"id":"jobforge-0001","repo":"jobforge","git_url":"git@github.com:org/jobforge.git","title":"Retry storm","status":"in-progress","priority":null,"tags":[],"branch":"feat/retry-storm","external_id":null,"external_url":null,"body":"## Context\n\nThe queue retries forever.\n"}}}` + "\n"

	for _, args := range [][]string{
		{"--json", "promote", "jobforge-0001"},
		{"promote", "--json", "jobforge-0001"},
	} {
		t.Run(args[0], func(t *testing.T) {
			stdout, stderr, code := runPK(t, home, args...)
			if code != 0 || stderr != "" || stdout != want {
				t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
			}
			if !bytes.Equal(mustRead(t, path), before) {
				t.Fatal("promote changed the ticket file")
			}
		})
	}
}

func TestPromotePrintsSetFieldsAndTagArray(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const body = "draft line without a trailing newline"
	writeTicket(t, home, ticketDoc{
		ID:        "jobforge-0001",
		Repo:      "jobforge",
		Title:     "Retry storm",
		Status:    "in-progress",
		Priority:  "high",
		Tags:      []string{"queue", "a,b"},
		Branch:    "feat/retry-storm",
		CreatedAt: stamp,
		UpdatedAt: stamp,
		Body:      body,
	})

	stdout, stderr, code := runPK(t, home, "promote", "jobforge-0001")

	const want = "id: jobforge-0001\n" +
		"repo: jobforge\n" +
		"git_url: git@github.com:org/jobforge.git\n" +
		"title: Retry storm\n" +
		"status: in-progress\n" +
		"priority: high\n" +
		"tags: [\"queue\",\"a,b\"]\n" +
		"branch: feat/retry-storm\n" +
		"external_id: ~\n" +
		"external_url: ~\n" +
		"\n" +
		body
	if code != 0 || stderr != "" || stdout != want {
		t.Fatalf("exit %d\nstdout:\n%q\nstderr:\n%s", code, stdout, stderr)
	}
}

func TestPromoteIncludesExternalIDWithoutChangingStatus(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const body = "## Context\n\nThe queue retries forever.\n"
	path := writeTicket(t, home, ticketDoc{
		ID:        "jobforge-0001",
		Repo:      "jobforge",
		Title:     "Retry storm",
		Status:    "in-progress",
		Branch:    "feat/retry-storm",
		CreatedAt: stamp,
		UpdatedAt: stamp,
		Body:      body,
	})

	stdout, stderr, code := runPK(t, home, "promote", "jobforge-0001")
	const first = "id: jobforge-0001\n" +
		"repo: jobforge\n" +
		"git_url: git@github.com:org/jobforge.git\n" +
		"title: Retry storm\n" +
		"status: in-progress\n" +
		"priority: ~\n" +
		"tags: []\n" +
		"branch: feat/retry-storm\n" +
		"external_id: ~\n" +
		"external_url: ~\n" +
		"\n" +
		body
	if code != 0 || stderr != "" || stdout != first {
		t.Fatalf("first promote exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}

	stdout, stderr, code = runPK(t, home, "update", "jobforge-0001", "--external-id", "JF-123", "--external-url", "https://example.invalid/JF-123")
	if code != 0 || stderr != "" || stdout != "jobforge-0001\n" {
		t.Fatalf("update exit %d stdout %q\n%s", code, stdout, stderr)
	}
	updated := mustRead(t, path)
	if !bytes.Contains(updated, []byte("status: in-progress\n")) {
		t.Fatalf("status changed:\n%s", updated)
	}

	before := mustRead(t, path)
	stdout, stderr, code = runPK(t, home, "promote", "jobforge-0001")
	const second = "id: jobforge-0001\n" +
		"repo: jobforge\n" +
		"git_url: git@github.com:org/jobforge.git\n" +
		"title: Retry storm\n" +
		"status: in-progress\n" +
		"priority: ~\n" +
		"tags: []\n" +
		"branch: feat/retry-storm\n" +
		"external_id: JF-123\n" +
		"external_url: https://example.invalid/JF-123\n" +
		"\n" +
		body
	if code != 0 || stderr != "" || stdout != second {
		t.Fatalf("second promote exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if !bytes.Equal(mustRead(t, path), before) {
		t.Fatal("second promote changed the ticket file")
	}

	stdout, stderr, code = runPK(t, home, "--json", "promote", "jobforge-0001")
	const jsonWant = `{"ok":true,"warnings":[],"data":{"payload":{"id":"jobforge-0001","repo":"jobforge","git_url":"git@github.com:org/jobforge.git","title":"Retry storm","status":"in-progress","priority":null,"tags":[],"branch":"feat/retry-storm","external_id":"JF-123","external_url":"https://example.invalid/JF-123","body":"## Context\n\nThe queue retries forever.\n"}}}` + "\n"
	if code != 0 || stderr != "" || stdout != jsonWant {
		t.Fatalf("json promote exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if !bytes.Equal(mustRead(t, path), before) {
		t.Fatal("json promote changed the ticket file")
	}
}

func TestPromotePrintsHandEditedBody(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	when := mustTime(t, stamp)
	path := writeTicket(t, home, ticketDoc{
		ID:        "jobforge-0001",
		Repo:      "jobforge",
		Title:     "Retry storm",
		Status:    "open",
		CreatedAt: stamp,
		UpdatedAt: stamp,
		Mtime:     when,
		Body:      "alpha word\n",
	})
	stdout, stderr, code := runPK(t, home, "promote", "jobforge-0001")
	if code != 0 || stderr != "" || !strings.HasSuffix(stdout, "\nalpha word\n") {
		t.Fatalf("first promote exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}

	text := string(mustRead(t, path))
	edited := strings.Replace(text, "alpha word\n", "omega word\n", 1)
	if len(edited) != len(text) || edited == text {
		t.Fatalf("edit is not a same-size body change")
	}
	if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	later := mustTime(t, "2026-12-10T18:00:00-05:00")
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code = runPK(t, home, "promote", "jobforge-1")
	const want = "id: jobforge-0001\n" +
		"repo: jobforge\n" +
		"git_url: git@github.com:org/jobforge.git\n" +
		"title: Retry storm\n" +
		"status: open\n" +
		"priority: ~\n" +
		"tags: []\n" +
		"branch: ~\n" +
		"external_id: ~\n" +
		"external_url: ~\n" +
		"\n" +
		"omega word\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if string(mustRead(t, path)) != edited {
		t.Fatal("promote changed the edited ticket file")
	}
}

func TestPromotePrintsCurrentRegistrySpelling(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	const typed = "  git@github.com:org/jobforge.git"
	if _, stderr, code := runPK(t, home, "repo", "add", "jobforge", "--git-url", typed); code != 0 {
		t.Fatalf("add: exit %d\n%s", code, stderr)
	}
	const body = "body\n"
	path := writeTicket(t, home, ticketDoc{
		ID:        "jobforge-0001",
		Repo:      "jobforge",
		Title:     "Retry storm",
		Status:    "open",
		CreatedAt: stamp,
		UpdatedAt: stamp,
		Body:      body,
	})
	before := mustRead(t, path)

	stdout, stderr, code := runPK(t, home, "promote", "jobforge-0001")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "git_url: "+typed+"\n") {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	stdout, stderr, code = runPK(t, home, "--json", "promote", "jobforge-0001")
	if code != 0 || stderr != "" || !strings.Contains(stdout, `"git_url":"`+typed+`"`) {
		t.Fatalf("json exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}

	const spelling = "ssh://git@github.com/org/jobforge"
	if _, stderr, code := runPK(t, home, "repo", "add", "jobforge", "--git-url", spelling); code != 0 {
		t.Fatalf("respell: exit %d\n%s", code, stderr)
	}
	reposAfter := mustRead(t, filepath.Join(home, "repos.toml"))
	stdout, stderr, code = runPK(t, home, "promote", "jobforge-0001")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "git_url: "+spelling+"\n") {
		t.Fatalf("respell promote exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if strings.Contains(stdout, typed) || strings.Contains(stdout, "git@github.com:org/jobforge.git") {
		t.Fatalf("stdout kept the old spelling:\n%s", stdout)
	}
	if !bytes.Equal(mustRead(t, path), before) {
		t.Fatal("promote changed the ticket file")
	}
	if !bytes.Equal(mustRead(t, filepath.Join(home, "repos.toml")), reposAfter) {
		t.Fatal("promote changed repos.toml")
	}
}

func TestPromoteUnknownIDIsNotFound(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	stdout, stderr, code := runPK(t, home, "promote", "jobforge-1")
	if code != 1 || stdout != "" || !strings.Contains(stderr, `unknown ticket "jobforge-0001"`) {
		t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}

	stdout, stderr, code = runPK(t, home, "--json", "promote", "jobforge-0099")
	if code != 1 || stderr != "" {
		t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "not_found" || !strings.Contains(env.Error.Message, "jobforge-0099") {
		t.Fatalf("error = %+v", env.Error)
	}

	path := writeTicket(t, home, ticketDoc{
		ID: "jobforge-0001", Repo: "jobforge", Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	if _, stderr, code := runPK(t, home, "promote", "jobforge-0001"); code != 0 {
		t.Fatalf("promote existing: exit %d\n%s", code, stderr)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code = runPK(t, home, "--json", "promote", "jobforge-0001")
	if code != 1 || stderr != "" {
		t.Fatalf("deleted exit %d\n%s\n%s", code, stdout, stderr)
	}
	env = decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "not_found" || !strings.Contains(env.Error.Message, "jobforge-0001") {
		t.Fatalf("deleted error = %+v", env.Error)
	}
}

func TestPromoteUnregisteredRepoIsNotFound(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	path := writeTicket(t, home, ticketDoc{
		ID: "other-0001", Repo: "other", Title: "Elsewhere", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "not this repo\n",
	})
	before := mustRead(t, path)

	stdout, stderr, code := runPK(t, home, "promote", "other-1")
	if code != 1 || stdout != "" || !strings.Contains(stderr, `unknown ticket "other-0001"`) {
		t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	if !bytes.Equal(mustRead(t, path), before) {
		t.Fatal("promote changed the unregistered ticket file")
	}

	stdout, stderr, code = runPK(t, home, "--json", "promote", "Jobforge-0001")
	if code != 1 || stderr != "" {
		t.Fatalf("json exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "not_found" || !strings.Contains(env.Error.Message, "Jobforge-0001") {
		t.Fatalf("error = %+v", env.Error)
	}

	empty := filepath.Join(t.TempDir(), "empty")
	stdout, stderr, code = runPK(t, empty, "promote", "jobforge-0001")
	if code != 1 || stdout != "" || !strings.Contains(stderr, `unknown ticket "jobforge-0001"`) {
		t.Fatalf("empty home exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
}

func TestPromoteMissingIDOrExtraArgIsUsage(t *testing.T) {
	home := filepath.Join(t.TempDir(), "missing")
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"promote"}, "ticket id is required"},
		{[]string{"--json", "promote"}, "ticket id is required"},
		{[]string{"promote", "--json"}, "ticket id is required"},
		{[]string{"promote", "jobforge-0001", "extra"}, "unexpected argument"},
		{[]string{"promote", "jobforge-0001", "jobforge-0002"}, "unexpected argument"},
		{[]string{"--json", "promote", "jobforge-1", "extra"}, "unexpected argument"},
		{[]string{"promote", "--nope", "jobforge-0001"}, "unknown flag --nope"},
		{[]string{"promote", "--status", "open", "jobforge-0001"}, "unknown flag --status"},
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
			if strings.Contains(stderr, "not implemented") || !strings.Contains(stderr, tc.want) || !strings.Contains(stderr, "promote <id>") {
				t.Fatalf("stderr = %q", stderr)
			}
		})
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("usage created PARKWAY_HOME: %v", err)
	}
}

func TestPromoteInvalidIDIsInvalid(t *testing.T) {
	home := filepath.Join(t.TempDir(), "missing")
	ids := []string{"nope", "jobforge-", "jobforge-0", "-1", "jobforge-x"}
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			stdout, stderr, code := runPK(t, home, "--json", "promote", id)
			if code != 1 || stderr != "" {
				t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
			}
			env := decodeEnv(t, stdout)
			if env.Error == nil || env.Error.Code != "invalid" || !strings.Contains(env.Error.Message, id) {
				t.Fatalf("error = %+v", env.Error)
			}
			if strings.Contains(env.Error.Message, "not_found") || strings.Contains(env.Error.Message, "commands:") {
				t.Fatalf("message = %q", env.Error.Message)
			}
		})
	}
	stdout, stderr, code := runPK(t, home, "promote", "nope")
	if code != 1 || stdout != "" || !strings.Contains(stderr, `invalid ticket id "nope"`) {
		t.Fatalf("exit %d\nstdout %q\nstderr %s", code, stdout, stderr)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("invalid id created PARKWAY_HOME: %v", err)
	}
}

func TestPromoteJSONEncodesTagsAndBody(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const body = "a & b <c>"
	writeTicket(t, home, ticketDoc{
		ID:        "jobforge-0001",
		Repo:      "jobforge",
		Title:     `Say "hello"`,
		Status:    "open",
		Priority:  "high",
		Tags:      []string{`say "hi"`, "a&b", "q,r"},
		CreatedAt: stamp,
		UpdatedAt: stamp,
		Body:      body,
	})

	stdout, stderr, code := runPK(t, home, "promote", "jobforge-0001")
	const human = "id: jobforge-0001\n" +
		"repo: jobforge\n" +
		"git_url: git@github.com:org/jobforge.git\n" +
		"title: Say \"hello\"\n" +
		"status: open\n" +
		"priority: high\n" +
		"tags: [\"say \\\"hi\\\"\",\"a&b\",\"q,r\"]\n" +
		"branch: ~\n" +
		"external_id: ~\n" +
		"external_url: ~\n" +
		"\n" +
		body
	if code != 0 || stderr != "" || stdout != human {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}

	stdout, stderr, code = runPK(t, home, "--json", "promote", "jobforge-1")
	const want = `{"ok":true,"warnings":[],"data":{"payload":{"id":"jobforge-0001","repo":"jobforge","git_url":"git@github.com:org/jobforge.git","title":"Say \"hello\"","status":"open","priority":"high","tags":["say \"hi\"","a&b","q,r"],"branch":null,"external_id":null,"external_url":null,"body":"a & b <c>"}}}` + "\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Fatalf("json exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
}

func TestPromoteIncludesExternalIDWhenURLIsUnset(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const body = "draft\n"
	writeTicket(t, home, ticketDoc{
		ID:         "jobforge-0001",
		Repo:       "jobforge",
		Title:      "Retry storm",
		Status:     "open",
		ExternalID: "JF-123",
		CreatedAt:  stamp,
		UpdatedAt:  stamp,
		Body:       body,
	})

	stdout, stderr, code := runPK(t, home, "promote", "jobforge-0001")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "external_id: JF-123\nexternal_url: ~\n\n"+body) {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	stdout, stderr, code = runPK(t, home, "--json", "promote", "jobforge-0001")
	if code != 0 || stderr != "" || !strings.Contains(stdout, `"external_id":"JF-123","external_url":null`) {
		t.Fatalf("json exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
}

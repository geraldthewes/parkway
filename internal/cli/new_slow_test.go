//go:build slow

package cli_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/geraldthewes/parkway/internal/cli"
)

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
		id := printedID(t, r.stdout, "retry-storm")
		ids[id] = true
		if _, err := os.Stat(ticketFile(home, id)); err != nil {
			t.Fatal(err)
		}
	}
	if len(ids) != 2 {
		t.Fatalf("ids = %#v", ids)
	}
	repos := readRepos(t, mustRead(t, filepath.Join(home, "repos.toml")))
	if len(repos) != 1 || repos[0].GitURL != jobforgeURL {
		t.Fatalf("repos = %+v", repos)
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
			id, path := soleTicket(t, home, "jobforge")
			data := mustRead(t, path)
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
				if env.Data.Ticket.ID != id || env.Data.Ticket.Path != "issues/jobforge/"+id+".md" || !strings.HasSuffix(id, "-retry-storm") {
					t.Fatalf("ticket = %+v", env.Data.Ticket)
				}
				return
			}
			if printedID(t, stdout, "retry-storm") != id {
				t.Fatalf("stdout = %q", stdout)
			}
		})
	}
}

func TestNewTimestampUsesZulu(t *testing.T) {
	t.Run("UTC", func(t *testing.T) {
		assertNewTimestampZulu(t, "UTC")
	})
	t.Run("Pacific/Auckland", func(t *testing.T) {
		assertNewTimestampZulu(t, "Pacific/Auckland")
	})
}

func assertNewTimestampZulu(t *testing.T, zone string) {
	t.Helper()
	home := filepath.Join(t.TempDir(), "parkway")
	outside := t.TempDir()
	addJobforge(t, home)
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-test.run=^TestPKNewHelper$", "--", "new", "jobforge", "Retry storm")
	cmd.Dir = outside
	cmd.Env = setEnv(helperEnv(home), "TZ", zone)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}
	if stderr.String() != "" {
		t.Fatalf("stderr %q", stderr.String())
	}
	id := printedID(t, stdout.String(), "retry-storm")
	values := frontmatterValues(t, mustRead(t, ticketFile(home, id)))
	if values["created_at"] != values["updated_at"] {
		t.Fatalf("timestamps %q %q", values["created_at"], values["updated_at"])
	}
	if !stampPattern.MatchString(values["created_at"]) || !strings.HasSuffix(values["created_at"], "Z") {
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
	if code != 0 || stderr != "" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	id := printedID(t, stdout, "retry-storm")
	data := mustRead(t, ticketFile(home, id))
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
	if code != 0 {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	printedID(t, stdout, "retry-storm")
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
	if code != 0 || stderr != "" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	id := printedID(t, stdout, "retry-storm")
	if _, err := os.Stat(ticketFile(home, id)); err != nil {
		t.Fatal(err)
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
	if _, err := os.Stat(filepath.Join(home, "issues")); !os.IsNotExist(err) {
		t.Fatal("ticket written while lock held")
	}
	release()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("new did not finish after the lock was released")
	}
	if code != 0 || stderr != "" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	printedID(t, stdout, "retry-storm")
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

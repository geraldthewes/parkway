package cli_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/geraldthewes/parkway/internal/cli"
	"github.com/geraldthewes/parkway/internal/ticket"
)

// BenchmarkListShowUpdateSearch builds 5,000 Tickets and runs pk list,
// pk show, pk update, and pk search. Wall-clock time is not a pass/fail check.
// go test does not run benchmarks.
func BenchmarkListShowUpdateSearch(b *testing.B) {
	home := b.TempDir()
	env := []string{"PARKWAY_HOME=" + home}
	var stdout, stderr bytes.Buffer
	run := func(args ...string) string {
		b.Helper()
		stdout.Reset()
		stderr.Reset()
		code := cli.Run(args, env, &stdout, &stderr)
		if code != 0 {
			b.Fatalf("%v: exit %d\n%s", args, code, stderr.String())
		}
		return stdout.String()
	}
	if out := run("repo", "add", "jobforge", "--git-url", jobforgeURL); out != "jobforge\t"+jobforgeURL+"\n" {
		b.Fatalf("repo add: %s", out)
	}
	dir := filepath.Join(home, "issues", "jobforge")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		b.Fatal(err)
	}
	const when = "2026-12-10T12:20:00-05:00"
	for n := 1; n <= 5000; n++ {
		id := ticket.CanonicalID("jobforge", n)
		title := "Ticket"
		if n == 1 {
			title = "Retry storm"
		}
		body := fmt.Sprintf("---\nid: %s\nrepo: jobforge\ntitle: %s\nstatus: open\ncreated_at: %s\nupdated_at: %s\n---\n\nnote\n", id, title, when, when)
		if err := os.WriteFile(filepath.Join(dir, id+".md"), []byte(body), 0o600); err != nil {
			b.Fatal(err)
		}
	}
	run("list", "jobforge")
	b.ResetTimer()
	i := 0
	for b.Loop() {
		listed := run("list", "jobforge")
		if line := "jobforge-5000\topen\t-\tTicket\n"; !strings.Contains(listed, line) {
			b.Fatalf("list(%q) did not include jobforge-5000\ngot %s\nwant %s", "jobforge", listed, line)
		}
		shown := run("show", "jobforge-0001")
		if !strings.Contains(shown, "Retry storm") {
			b.Fatalf("show = %s", shown)
		}
		status := "in-progress"
		if i%2 == 1 {
			status = "open"
		}
		if id := run("update", "jobforge-0001", "--status", status); id != "jobforge-0001\n" {
			b.Fatalf("update = %q", id)
		}
		found := run("search", "retry storm")
		want := "jobforge-0001\t" + status + "\t-\tRetry storm\n"
		if found != want {
			b.Fatalf("search = %q", found)
		}
		i++
	}
}

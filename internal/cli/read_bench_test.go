package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/geraldthewes/parkway/internal/cli"
	"github.com/geraldthewes/parkway/internal/ticket"
)

// BenchmarkList and BenchmarkShow time the real pk list and pk show paths
// over 5,000 tickets, including index sync. go test does not run them; there
// is no wall-clock gate.
func BenchmarkList(b *testing.B) {
	home := benchTicketHome(b)
	env := []string{"PARKWAY_HOME=" + home}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var stdout, stderr bytes.Buffer
		if code := cli.Run([]string{"list", "jobforge"}, env, &stdout, &stderr); code != 0 {
			b.Fatalf("list exit %d\n%s", code, stderr.String())
		}
	}
}

// BenchmarkRepoList times pk repo list over the op log.
// It runs only under go test -bench.
func BenchmarkRepoList(b *testing.B) {
	home := benchTicketHome(b)
	env := []string{"PARKWAY_HOME=" + home}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var stdout, stderr bytes.Buffer
		if code := cli.Run([]string{"repo", "list"}, env, &stdout, &stderr); code != 0 {
			b.Fatalf("repo list exit %d\n%s", code, stderr.String())
		}
	}
}

func BenchmarkShow(b *testing.B) {
	home := benchTicketHome(b)
	env := []string{"PARKWAY_HOME=" + home}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var stdout, stderr bytes.Buffer
		if code := cli.Run([]string{"show", "jobforge-00000001-ticket"}, env, &stdout, &stderr); code != 0 {
			b.Fatalf("show exit %d\n%s", code, stderr.String())
		}
	}
}

// BenchmarkUpdate times pk update --status over 5,000 tickets. Iterations
// alternate jobforge-00000001-ticket between in-progress and open so each measured
// call writes. go test does not run it; there is no wall-clock gate.
func BenchmarkUpdate(b *testing.B) {
	home := benchTicketHome(b)
	env := []string{"PARKWAY_HOME=" + home}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		status := "in-progress"
		if i%2 == 1 {
			status = "open"
		}
		var stdout, stderr bytes.Buffer
		if code := cli.Run([]string{"update", "jobforge-00000001-ticket", "--status", status}, env, &stdout, &stderr); code != 0 {
			b.Fatalf("update exit %d\n%s", code, stderr.String())
		}
	}
}

// BenchmarkUpdateAddTag times pk update --add-tag over a current 5,000-ticket
// index. The tag is already on the repo, so the command does not ask.
// go test does not run it; there is no wall-clock gate.
func BenchmarkUpdateAddTag(b *testing.B) {
	home := benchTicketHome(b)
	env := []string{"PARKWAY_HOME=" + home}
	var stdout, stderr bytes.Buffer
	if code := cli.Run([]string{"tag", "create", "jobforge", "queues"}, env, &stdout, &stderr); code != 0 {
		b.Fatalf("tag create exit %d\n%s", code, stderr.String())
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		stdout.Reset()
		stderr.Reset()
		if code := cli.Run([]string{"update", "jobforge-00000001-ticket", "--add-tag", "queues"}, env, &stdout, &stderr); code != 0 {
			b.Fatalf("update --add-tag exit %d\n%s", code, stderr.String())
		}
	}
}

func benchTicketHome(b *testing.B) string {
	b.Helper()
	home := b.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "issues", "jobforge"), 0o700); err != nil {
		b.Fatal(err)
	}
	const repos = "[[repos]]\nid = \"jobforge\"\ngit_url = \"git@github.com:org/jobforge.git\"\n"
	if err := os.WriteFile(filepath.Join(home, "repos.toml"), []byte(repos), 0o600); err != nil {
		b.Fatal(err)
	}
	const stamp = "2026-12-10T12:20:00Z"
	for seq := 1; seq <= 5000; seq++ {
		id := fixedID("jobforge", seq)
		doc := ticketDoc{
			ID: id, Repo: "jobforge", Title: "T", Status: "open",
			CreatedAt: stamp, UpdatedAt: stamp, Body: "",
		}
		recordFixture(b, home, doc)
		if err := ticket.WriteProjected(home, ticket.Ticket{
			ID: id, Repo: "jobforge", Title: "T", Status: "open",
			CreatedAt: stamp, UpdatedAt: stamp,
		}); err != nil {
			b.Fatal(err)
		}
	}
	return home
}

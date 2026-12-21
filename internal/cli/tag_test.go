package cli_test

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/mattn/go-isatty"
	"golang.org/x/sys/unix"

	"github.com/geraldthewes/parkway/internal/cli"
	"github.com/geraldthewes/parkway/internal/index"
	"github.com/geraldthewes/parkway/internal/ticket"
)

func runIO(t *testing.T, home string, stdin io.Reader, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cli.RunIO(args, []string{"PARKWAY_HOME=" + home}, stdin, &stdout, &stderr)
	return stdout.String(), stderr.String(), code
}

func openPTY(t *testing.T) (*os.File, *os.File) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("pty unsupported: %v", err)
	}
	t.Cleanup(func() { master.Close() })
	var n uint32
	if err := ioctl(master, unix.TIOCGPTN, uintptr(unsafe.Pointer(&n))); err != nil {
		t.Skipf("pty unsupported: %v", err)
	}
	var unlock int32
	if err := ioctl(master, unix.TIOCSPTLCK, uintptr(unsafe.Pointer(&unlock))); err != nil {
		t.Skipf("pty unsupported: %v", err)
	}
	slave, err := os.OpenFile("/dev/pts/"+strconv.Itoa(int(n)), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("pty unsupported: %v", err)
	}
	t.Cleanup(func() { slave.Close() })
	if !isatty.IsTerminal(slave.Fd()) {
		t.Skip("pty slave is not a terminal")
	}
	return master, slave
}

func ioctl(f *os.File, req uint, arg uintptr) error {
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, f.Fd(), uintptr(req), arg)
	if errno != 0 {
		return errno
	}
	return nil
}

// ptyHardCap bounds a hang. A command that finishes, or that settles blocked
// on stdin, returns well inside it.
const ptyHardCap = 30 * time.Second

// runAnswered writes answer, then runs args. If the command parks in
// readAnswer after consuming that answer, the master is closed so the
// extra read returns. The prompt is what shows the command saw a terminal;
// a parked readAnswer is that same wait, without a fixed sleep.
func runAnswered(t *testing.T, home string, master, slave *os.File, answer string, args ...string) (string, string, int) {
	t.Helper()
	if _, err := io.WriteString(master, answer); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	var code int
	done := make(chan struct{})
	go func() {
		code = cli.RunIO(args, []string{"PARKWAY_HOME=" + home}, slave, &stdout, &stderr)
		close(done)
	}()
	waitCommand(t, done, master, true, "command did not finish")
	return stdout.String(), stderr.String(), code
}

// runNoStdin runs args and fails if the command waits on stdin.
// Quiescence is the command returning, or settling inside readAnswer.
func runNoStdin(t *testing.T, home string, master, slave *os.File, why string, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr string
	var code int
	done := make(chan struct{})
	go func() {
		stdout, stderr, code = runIO(t, home, slave, args...)
		close(done)
	}()
	waitCommand(t, done, master, false, why)
	return stdout, stderr, code
}

// waitCommand waits until done. A readAnswer that stays on the stack across
// two polls is parked: the command has seen the terminal and is waiting on
// stdin. closeOnRead closes master so that read ends. Otherwise parking,
// and the hard cap, fail with why.
func waitCommand(t *testing.T, done <-chan struct{}, master *os.File, closeOnRead bool, why string) {
	t.Helper()
	deadline := time.NewTimer(ptyHardCap)
	defer deadline.Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	parked := false
	for {
		select {
		case <-done:
			return
		case <-tick.C:
			if !blockedInReadAnswer() {
				parked = false
				continue
			}
			if !parked {
				parked = true
				continue
			}
			master.Close()
			<-done
			if !closeOnRead {
				t.Fatal(why)
			}
			return
		case <-deadline.C:
			master.Close()
			<-done
			t.Fatal(why)
		}
	}
}

func blockedInReadAnswer() bool {
	buf := make([]byte, 64<<10)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			return bytes.Contains(buf[:n], []byte("readAnswer("))
		}
		buf = make([]byte, len(buf)*2)
	}
}

type loggedOp struct {
	Kind    string `json:"op"`
	Tag     string `json:"tag"`
	ID      string `json:"id"`
	Changes []struct {
		Field string `json:"field"`
		Value string `json:"value"`
	} `json:"changes"`
}

func readOps(t *testing.T, home string) []loggedOp {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(home, "ops.jsonl"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	text := strings.TrimRight(string(raw), "\n")
	if text == "" {
		return nil
	}
	var ops []loggedOp
	for _, line := range strings.Split(text, "\n") {
		var op loggedOp
		if err := json.Unmarshal([]byte(line), &op); err != nil {
			t.Fatalf("op %q: %v", line, err)
		}
		ops = append(ops, op)
	}
	return ops
}

func countKind(ops []loggedOp, kind string) int {
	n := 0
	for _, op := range ops {
		if op.Kind == kind {
			n++
		}
	}
	return n
}

func TestTagCreateListAndJSON(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)

	stdout, stderr, code := runPK(t, home, "tag", "list", "jobforge")
	if code != 0 || stderr != "" || stdout != "" {
		t.Fatalf("empty list stdout %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "--json", "tag", "list", "jobforge")
	if code != 0 || stderr != "" {
		t.Fatalf("json list exit %d\n%s\n%s", code, stdout, stderr)
	}
	var listed struct {
		OK   bool `json:"ok"`
		Data struct {
			Tags []string `json:"tags"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &listed); err != nil {
		t.Fatal(err)
	}
	if !listed.OK || listed.Data.Tags == nil || len(listed.Data.Tags) != 0 {
		t.Fatalf("empty json list = %s", stdout)
	}

	stdout, stderr, code = runPK(t, home, "tag", "create", "jobforge", "queues")
	if code != 0 || stderr != "" || stdout != "queues\n" {
		t.Fatalf("create stdout %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "tag", "create", "jobforge", "queues")
	if code != 0 || stderr != "" || stdout != "queues\n" {
		t.Fatalf("second create stdout %q exit %d\n%s", stdout, code, stderr)
	}
	if got := countKind(readOps(t, home), "tag_create"); got != 1 {
		t.Fatalf("tag_create ops = %d, want 1", got)
	}

	for _, tag := range []string{"queue", "Queue", "broker"} {
		if _, stderr, code := runPK(t, home, "tag", "create", "jobforge", tag); code != 0 {
			t.Fatalf("create %s exit %d\n%s", tag, code, stderr)
		}
	}
	stdout, stderr, code = runPK(t, home, "tag", "list", "jobforge")
	const want = "Queue\nbroker\nqueue\nqueues\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Fatalf("list = %q, want %q\n%s", stdout, want, stderr)
	}

	stdout, stderr, code = runPK(t, home, "--json", "tag", "create", "jobforge", "storm")
	if code != 0 || stderr != "" {
		t.Fatalf("json create exit %d\n%s\n%s", code, stdout, stderr)
	}
	var created struct {
		OK   bool `json:"ok"`
		Data struct {
			Tag string `json:"tag"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &created); err != nil {
		t.Fatal(err)
	}
	if !created.OK || created.Data.Tag != "storm" {
		t.Fatalf("json create = %s", stdout)
	}

	stdout, stderr, code = runPK(t, home, "tag", "create", "jobforge", " ")
	if code != 0 || stderr != "" || stdout != " \n" {
		t.Fatalf("space tag stdout %q exit %d\n%s", stdout, code, stderr)
	}

	stdout, stderr, code = runPK(t, home, "tag", "create", "jobforge", "")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "invalid tag") {
		t.Fatalf("empty tag exit %d\nstdout %q\n%s", code, stdout, stderr)
	}
	stdout, stderr, code = runPK(t, home, "tag", "create", "jobforge", "bad\ntag")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "invalid tag") {
		t.Fatalf("newline tag exit %d\nstdout %q\n%s", code, stdout, stderr)
	}
}

func TestTagCreateRejectsUnknownRepo(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	stdout, stderr, code := runPK(t, home, "tag", "create", "missing", "queues")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "unknown repo") {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("unknown repo created PARKWAY_HOME: %v", err)
	}
	stdout, stderr, code = runPK(t, home, "tag", "create", "job-forge", "queues")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "invalid repo id") {
		t.Fatalf("invalid repo exit %d\n%s", code, stderr)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("invalid repo created PARKWAY_HOME: %v", err)
	}
}

func TestTagNotFoundJSONCodes(t *testing.T) {
	t.Run("create_missing_repo", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		stdout, stderr, code := runPK(t, home, "--json", "tag", "create", "missing", "queues")
		if code != 1 || stderr != "" {
			t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
		}
		env := decodeEnv(t, stdout)
		if env.Error == nil || env.Error.Code != "not_found" {
			t.Fatalf("error = %+v", env.Error)
		}
	})
	t.Run("list_missing_repo", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		stdout, stderr, code := runPK(t, home, "--json", "tag", "list", "missing")
		if code != 1 || stderr != "" {
			t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
		}
		env := decodeEnv(t, stdout)
		if env.Error == nil || env.Error.Code != "not_found" {
			t.Fatalf("error = %+v", env.Error)
		}
	})
	t.Run("delete_absent_tag", func(t *testing.T) {
		home := filepath.Join(t.TempDir(), "parkway")
		addJobforge(t, home)
		stdout, stderr, code := runPK(t, home, "--json", "tag", "delete", "jobforge", "absent")
		if code != 1 || stderr != "" {
			t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
		}
		env := decodeEnv(t, stdout)
		if env.Error == nil || env.Error.Code != "not_found" {
			t.Fatalf("error = %+v", env.Error)
		}
		if _, err := os.Stat(filepath.Join(home, "ops.jsonl")); !os.IsNotExist(err) {
			t.Fatalf("missing delete appended an op: %v", err)
		}
	})
}

func TestTagCommandsUsage(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	cases := [][]string{
		{"tag"},
		{"tag", "create"},
		{"tag", "create", "jobforge"},
		{"tag", "create", "jobforge", "queues", "extra"},
		{"tag", "create", "jobforge", "queues", "--force"},
		{"tag", "list"},
		{"tag", "list", "jobforge", "extra"},
		{"tag", "delete"},
		{"tag", "delete", "jobforge"},
		{"tag", "nope"},
	}
	for _, args := range cases {
		stdout, stderr, code := runPK(t, home, args...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "usage:") {
			t.Fatalf("%v exit %d\nstdout %q\n%s", args, code, stdout, stderr)
		}
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("usage created PARKWAY_HOME: %v", err)
	}
}

func TestTagDeleteRefusesLiveTicketsAndKeepsOldSpellings(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const id = "jobforge-00000001-ticket"
	writeTicket(t, home, ticketDoc{
		ID: id, Repo: "jobforge", Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	if _, stderr, code := runPK(t, home, "tag", "create", "jobforge", "queues"); code != 0 {
		t.Fatalf("create exit %d\n%s", code, stderr)
	}
	if _, stderr, code := runPK(t, home, "update", id, "--add-tag", "queues"); code != 0 {
		t.Fatalf("add exit %d\n%s", code, stderr)
	}

	stdout, stderr, code := runPK(t, home, "tag", "delete", "jobforge", "queues")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "open or in-progress") {
		t.Fatalf("open delete stdout %q exit %d\n%s", stdout, code, stderr)
	}
	if _, stderr, code := runPK(t, home, "update", id, "--status", "in-progress"); code != 0 {
		t.Fatalf("in-progress exit %d\n%s", code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "--json", "tag", "delete", "jobforge", "queues")
	if code != 1 || stderr != "" {
		t.Fatalf("json delete exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "conflict" {
		t.Fatalf("error = %+v", env.Error)
	}
	if got := countKind(readOps(t, home), "tag_delete"); got != 0 {
		t.Fatalf("tag_delete ops = %d, want 0", got)
	}

	if _, stderr, code := runPK(t, home, "update", id, "--status", "completed"); code != 0 {
		t.Fatalf("completed exit %d\n%s", code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "tag", "delete", "jobforge", "queues")
	if code != 0 || stderr != "" || stdout != "queues\n" {
		t.Fatalf("delete stdout %q exit %d\n%s", stdout, code, stderr)
	}
	if got := countKind(readOps(t, home), "tag_delete"); got != 1 {
		t.Fatalf("tag_delete ops = %d, want 1", got)
	}
	stdout, stderr, code = runPK(t, home, "tag", "list", "jobforge")
	if code != 0 || stderr != "" || stdout != "" {
		t.Fatalf("list after delete = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--status", "completed", "--tag", "queues")
	if code != 0 || stderr != "" || !strings.Contains(stdout, id+"  completed  ") {
		t.Fatalf("completed list = %q exit %d\n%s", stdout, code, stderr)
	}
	if tags := showTicket(t, home, id).Tags; len(tags) != 1 || tags[0] != "queues" {
		t.Fatalf("tags after delete = %v", tags)
	}

	if _, stderr, code := runPK(t, home, "update", id, "--status", "open"); code != 0 {
		t.Fatalf("reopen exit %d\n%s", code, stderr)
	}
	if tags := showTicket(t, home, id).Tags; len(tags) != 1 || tags[0] != "queues" {
		t.Fatalf("tags after reopen = %v", tags)
	}
	stdout, stderr, code = runPK(t, home, "tag", "list", "jobforge")
	if stdout != "" || code != 0 {
		t.Fatalf("list after reopen = %q exit %d", stdout, code)
	}
	stdout, stderr, code = runPK(t, home, "tag", "delete", "jobforge", "queues")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "not on repo") {
		t.Fatalf("second delete stdout %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--tag", "queues")
	if code != 0 || !strings.Contains(stdout, id+"  open  ") {
		t.Fatalf("open list = %q exit %d\n%s", stdout, code, stderr)
	}
}

func TestTagDeleteMissingWritesNothing(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	stdout, stderr, code := runPK(t, home, "tag", "delete", "jobforge", "queues")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "not on repo") {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	if _, err := os.Stat(filepath.Join(home, "ops.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("missing delete appended an op: %v", err)
	}
}

func TestTagDeleteIgnoresAnotherRepo(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	if _, stderr, code := runPK(t, home, "repo", "add", "other", "--git-url", "https://github.com/org/other.git"); code != 0 {
		t.Fatalf("repo add exit %d\n%s", code, stderr)
	}
	writeTicket(t, home, ticketDoc{
		ID: "other-00000001-ticket", Repo: "other", Title: "Other", Status: "open",
		Tags: []string{"queues"}, CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	for _, repo := range []string{"jobforge", "other"} {
		if _, stderr, code := runPK(t, home, "tag", "create", repo, "queues"); code != 0 {
			t.Fatalf("create %s exit %d\n%s", repo, code, stderr)
		}
	}
	stdout, stderr, code := runPK(t, home, "tag", "delete", "jobforge", "queues")
	if code != 0 || stderr != "" || stdout != "queues\n" {
		t.Fatalf("delete stdout %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "tag", "list", "other")
	if code != 0 || stdout != "queues\n" {
		t.Fatalf("other list = %q exit %d\n%s", stdout, code, stderr)
	}
}

func TestUpdateAddTagWithoutATerminalWritesNothing(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const id = "jobforge-00000001-ticket"
	writeTicket(t, home, ticketDoc{
		ID: id, Repo: "jobforge", Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	before := string(mustRead(t, filepath.Join(home, "ops.jsonl")))
	stdout, stderr, code := runPK(t, home, "update", id, "--status", "in-progress", "--add-tag", "queues")
	if code != 1 || stdout != "" || !strings.Contains(stderr, `tag "queues" is not on repo "jobforge"`) {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	got := showTicket(t, home, id)
	if got.Status != "open" || len(got.Tags) != 0 {
		t.Fatalf("ticket = %+v", got)
	}
	if string(mustRead(t, filepath.Join(home, "ops.jsonl"))) != before {
		t.Fatal("invalid add-tag appended an op")
	}
}

func TestUpdateAddTagOnATerminal(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const id = "jobforge-00000001-ticket"
	writeTicket(t, home, ticketDoc{
		ID: id, Repo: "jobforge", Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	before := string(mustRead(t, filepath.Join(home, "ops.jsonl")))

	master, slave := openPTY(t)
	stdout, stderr, code := runAnswered(t, home, master, slave, "no\n", "update", id, "--status", "closed", "--add-tag", "queues")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "Do you want to create new tag queues yes/no\n") || !strings.Contains(stderr, "was not confirmed") {
		t.Fatalf("no stdout %q exit %d\nstderr %q", stdout, code, stderr)
	}
	got := showTicket(t, home, id)
	if got.Status != "open" || len(got.Tags) != 0 {
		t.Fatalf("after no: %+v", got)
	}
	if string(mustRead(t, filepath.Join(home, "ops.jsonl"))) != before {
		t.Fatal("no appended an op")
	}

	updates := countKind(readOps(t, home), "update")
	master, slave = openPTY(t)
	stdout, stderr, code = runAnswered(t, home, master, slave, "yes\n", "update", id, "--add-tag", "queues")
	if code != 0 || stderr != "Do you want to create new tag queues yes/no\n" || stdout != id+"\n" {
		t.Fatalf("yes stdout %q exit %d\nstderr %q", stdout, code, stderr)
	}
	got = showTicket(t, home, id)
	if got.Status != "open" || len(got.Tags) != 1 || got.Tags[0] != "queues" {
		t.Fatalf("after yes: %+v", got)
	}
	if countKind(readOps(t, home), "tag_create") != 1 {
		t.Fatal("yes did not append one tag_create")
	}
	if gotUpdates := countKind(readOps(t, home), "update"); gotUpdates != updates+1 {
		t.Fatalf("update ops = %d, want %d", gotUpdates, updates+1)
	}

	master, slave = openPTY(t)
	stdout, stderr, code = runAnswered(t, home, master, slave, "yes\n", "update", id, "--add-tag", "broker", "--add-tag", "broker")
	if code != 0 || stdout != id+"\n" || stderr != "Do you want to create new tag broker yes/no\n" {
		t.Fatalf("duplicate ask stdout %q exit %d\nstderr %q", stdout, code, stderr)
	}
	if countKind(readOps(t, home), "tag_create") != 2 {
		t.Fatal("duplicate spelling appended more than one tag_create")
	}

	master, slave = openPTY(t)
	stdout, stderr, code = runAnswered(t, home, master, slave, "YES\n", "update", id, "--add-tag", "Queue")
	if code != 0 || stdout != id+"\n" {
		t.Fatalf("YES stdout %q exit %d\n%s", stdout, code, stderr)
	}

	master, slave = openPTY(t)
	logBefore := string(mustRead(t, filepath.Join(home, "ops.jsonl")))
	stdout, stderr, code = runAnswered(t, home, master, slave, "yes\n", "update", id, "--status", "in-progress", "--add-tag", "left", "--add-tag", "right")
	if code != 1 || stdout != "" {
		t.Fatalf("one yes stdout %q exit %d\n%s", stdout, code, stderr)
	}
	if !strings.Contains(stderr, "Do you want to create new tag left yes/no\n") || !strings.Contains(stderr, "Do you want to create new tag right yes/no\n") {
		t.Fatalf("stderr = %q", stderr)
	}
	got = showTicket(t, home, id)
	if got.Status != "open" {
		t.Fatalf("status after one yes = %s", got.Status)
	}
	if string(mustRead(t, filepath.Join(home, "ops.jsonl"))) != logBefore {
		t.Fatal("one yes appended an op")
	}

	master, slave = openPTY(t)
	stdout, stderr, code = runAnswered(t, home, master, slave, "yes\nyes\n", "update", id, "--status", "in-progress", "--add-tag", "left", "--add-tag", "right")
	if code != 0 || stdout != id+"\n" {
		t.Fatalf("two yes stdout %q exit %d\n%s", stdout, code, stderr)
	}
	const questions = "Do you want to create new tag left yes/no\nDo you want to create new tag right yes/no\n"
	if stderr != questions {
		t.Fatalf("stderr = %q", stderr)
	}
	ops := readOps(t, home)
	if len(ops) < 3 {
		t.Fatalf("ops = %+v", ops)
	}
	tail := ops[len(ops)-3:]
	if tail[0].Kind != "tag_create" || tail[0].Tag != "left" || tail[0].ID != "" {
		t.Fatalf("first tail = %+v", tail[0])
	}
	if tail[1].Kind != "tag_create" || tail[1].Tag != "right" || tail[1].ID != "" {
		t.Fatalf("second tail = %+v", tail[1])
	}
	if tail[2].Kind != "update" || tail[2].ID != id {
		t.Fatalf("update = %+v", tail[2])
	}
	wantChanges := []string{"status=in-progress", "add_tag=left", "add_tag=right"}
	var gotChanges []string
	for _, change := range tail[2].Changes {
		gotChanges = append(gotChanges, change.Field+"="+change.Value)
	}
	if strings.Join(gotChanges, ",") != strings.Join(wantChanges, ",") {
		t.Fatalf("changes = %v", gotChanges)
	}
	got = showTicket(t, home, id)
	if got.Status != "in-progress" || strings.Join(got.Tags, ",") != "queues,broker,Queue,left,right" {
		t.Fatalf("after two yes: %+v", got)
	}
}

// TestUpdateKeepsConfirmedTagWhenTicketAppendFails locks the rule that a
// tag_create already in ops.jsonl stays when the later Ticket append fails.
func TestUpdateKeepsConfirmedTagWhenTicketAppendFails(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const id = "jobforge-00000001-ticket"
	writeTicket(t, home, ticketDoc{
		ID: id, Repo: "jobforge", Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	if _, stderr, code := runPK(t, home, "list", "jobforge"); code != 0 {
		t.Fatalf("list exit %d\n%s", code, stderr)
	}
	updates := countKind(readOps(t, home), "update")
	info, err := os.Stat(filepath.Join(home, "ops.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	// op_id, at, and actor are fixed width, so the next line's size is known.
	// The limit is exactly that tag_create. The Ticket update is the next
	// write and does not fit. Nothing in the production path is changed.
	lineLen := tagCreateAppendLen(t, "jobforge", "queues")
	var old unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_FSIZE, &old); err != nil {
		t.Fatal(err)
	}
	signal.Ignore(unix.SIGXFSZ)
	t.Cleanup(func() {
		signal.Reset(unix.SIGXFSZ)
		if err := unix.Setrlimit(unix.RLIMIT_FSIZE, &old); err != nil {
			t.Errorf("restore RLIMIT_FSIZE: %v", err)
		}
	})
	lim := old
	lim.Cur = uint64(info.Size()) + uint64(lineLen)
	if lim.Cur > lim.Max {
		t.Fatalf("file size limit %d exceeds max %d", lim.Cur, lim.Max)
	}
	if err := unix.Setrlimit(unix.RLIMIT_FSIZE, &lim); err != nil {
		t.Fatal(err)
	}

	master, slave := openPTY(t)
	if _, err := io.WriteString(master, "yes\n"); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr string
	var code int
	done := make(chan struct{})
	go func() {
		stdout, stderr, code = runIO(t, home, slave, "update", id, "--add-tag", "queues")
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		master.Close()
		<-done
		t.Fatal("update did not finish")
	}
	if code == 0 || stdout != "" || !strings.Contains(stderr, "Do you want to create new tag queues yes/no\n") {
		t.Fatalf("stdout %q exit %d\nstderr %q", stdout, code, stderr)
	}
	if err := unix.Setrlimit(unix.RLIMIT_FSIZE, &old); err != nil {
		t.Fatal(err)
	}

	ops := readOps(t, home)
	if got := countKind(ops, "tag_create"); got != 1 {
		t.Fatalf("tag_create = %d, want 1", got)
	}
	if got := countKind(ops, "update"); got != updates {
		t.Fatalf("update ops = %d, want %d", got, updates)
	}
	data, _, err := ticket.ReadLog(home)
	if err != nil {
		t.Fatal(err)
	}
	registered, err := ticket.RegisteredRepos(home)
	if err != nil {
		t.Fatal(err)
	}
	folded, tags, err := ticket.Fold(data, registered)
	if err != nil {
		t.Fatal(err)
	}
	if len(tags["jobforge"]) != 1 || tags["jobforge"][0] != "queues" {
		t.Fatalf("fold tags = %#v", tags)
	}
	for _, tkt := range folded {
		if tkt.ID == id && len(tkt.Tags) != 0 {
			t.Fatalf("ticket tags = %v, want none", tkt.Tags)
		}
	}
}

func TestMissingTagsUsesCurrentIndexWithoutReadingTheLog(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("read denial depends on DAC, which euid 0 bypasses")
	}
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const id = "jobforge-00000001-ticket"
	writeTicket(t, home, ticketDoc{
		ID: id, Repo: "jobforge", Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	if _, stderr, code := runPK(t, home, "tag", "create", "jobforge", "queues"); code != 0 {
		t.Fatalf("create exit %d\n%s", code, stderr)
	}
	logPath := filepath.Join(home, "ops.jsonl")
	if err := os.Chmod(logPath, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(logPath, 0o600); err != nil {
			t.Errorf("chmod %s: %v", logPath, err)
		}
	})
	store, err := index.Open(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	ops := []ticket.Op{{Kind: "add-tag", Value: "queues"}, {Kind: "add-tag", Value: "other"}}
	missing, err := ticket.MissingTags(home, id, ops, store)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 1 || missing[0] != "other" {
		t.Fatalf("missing = %v", missing)
	}
}

func TestMissingTagsFoldsWhenTheIndexSignatureIsStale(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const id = "jobforge-00000001-ticket"
	writeTicket(t, home, ticketDoc{
		ID: id, Repo: "jobforge", Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	if _, stderr, code := runPK(t, home, "list", "jobforge"); code != 0 {
		t.Fatalf("list exit %d\n%s", code, stderr)
	}
	appendRawOp(t, home, `{"v":1,"op_id":"01ARZ3NDEKTSV4RRFFQ69G5FAW","at":"2026-12-17T14:00:00Z","actor":"00000000000000000000000000","repo":"jobforge","op":"tag_create","tag":"queues"}`)
	store, err := index.Open(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	missing, err := ticket.MissingTags(home, id, []ticket.Op{{Kind: "add-tag", Value: "queues"}}, store)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 0 {
		t.Fatalf("stale index hid queues: %v", missing)
	}
}

type closedStderr struct{}

func (closedStderr) Write([]byte) (int, error) {
	return 0, io.ErrClosedPipe
}

func TestUpdateAddTagPromptWriteFailureCreatesNothing(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const id = "jobforge-00000001-ticket"
	writeTicket(t, home, ticketDoc{
		ID: id, Repo: "jobforge", Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	before := string(mustRead(t, filepath.Join(home, "ops.jsonl")))
	master, slave := openPTY(t)
	if _, err := io.WriteString(master, "yes\n"); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	code := cli.RunIO([]string{"update", id, "--add-tag", "queues"}, []string{"PARKWAY_HOME=" + home}, slave, &stdout, closedStderr{})
	if code == 0 || stdout.Len() != 0 {
		t.Fatalf("stdout %q exit %d", stdout.String(), code)
	}
	if string(mustRead(t, filepath.Join(home, "ops.jsonl"))) != before {
		t.Fatal("failed prompt appended an op")
	}
	got := showTicket(t, home, id)
	if got.Status != "open" || len(got.Tags) != 0 {
		t.Fatalf("ticket = %+v", got)
	}
}

func TestUpdateAddTagJSONOnATerminalDoesNotAsk(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const id = "jobforge-00000001-ticket"
	writeTicket(t, home, ticketDoc{
		ID: id, Repo: "jobforge", Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	master, slave := openPTY(t)
	stdout, stderr, code := runNoStdin(t, home, master, slave, "--json read stdin", "--json", "update", id, "--add-tag", "queues")
	if code != 1 || stderr != "" {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "invalid" || strings.Contains(stdout, "Do you want") {
		t.Fatalf("error = %+v\n%s", env.Error, stdout)
	}
	if countKind(readOps(t, home), "tag_create") != 0 {
		t.Fatal("--json appended tag_create")
	}
}

func TestUpdateAddTagOfAnExistingTagDoesNotAsk(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const id = "jobforge-00000001-ticket"
	writeTicket(t, home, ticketDoc{
		ID: id, Repo: "jobforge", Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	if _, stderr, code := runPK(t, home, "tag", "create", "jobforge", "queues"); code != 0 {
		t.Fatalf("create exit %d\n%s", code, stderr)
	}
	master, slave := openPTY(t)
	stdout, stderr, code := runNoStdin(t, home, master, slave, "existing tag read stdin", "update", id, "--add-tag", "queues")
	if code != 0 || stderr != "" || stdout != id+"\n" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
	if tags := showTicket(t, home, id).Tags; len(tags) != 1 || tags[0] != "queues" {
		t.Fatalf("tags = %v", tags)
	}
}

func TestUpdateCreatingATagLeavesUpdatedAtWhenTheTicketDoesNotChange(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const id = "jobforge-00000001-ticket"
	writeTicket(t, home, ticketDoc{
		ID: id, Repo: "jobforge", Title: "Retry storm", Status: "open",
		Tags: []string{"queues"}, CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	before := showTicket(t, home, id)
	updates := countKind(readOps(t, home), "update")
	master, slave := openPTY(t)
	stdout, stderr, code := runAnswered(t, home, master, slave, "yes\n", "update", id, "--add-tag", "queues")
	if code != 0 || stdout != id+"\n" || stderr != "Do you want to create new tag queues yes/no\n" {
		t.Fatalf("stdout %q exit %d\nstderr %q", stdout, code, stderr)
	}
	got := showTicket(t, home, id)
	if got.UpdatedAt != before.UpdatedAt || strings.Join(got.Tags, ",") != "queues" {
		t.Fatalf("ticket = %+v, before updated_at %s", got, before.UpdatedAt)
	}
	if countKind(readOps(t, home), "update") != updates {
		t.Fatal("unchanged ticket appended an update")
	}
	if countKind(readOps(t, home), "tag_create") != 1 {
		t.Fatal("missing tag_create")
	}

	master, slave = openPTY(t)
	stdout, stderr, code = runAnswered(t, home, master, slave, "yes\n", "update", id, "--add-tag", "gone", "--remove-tag", "gone")
	if code != 0 || stdout != id+"\n" {
		t.Fatalf("add/remove stdout %q exit %d\n%s", stdout, code, stderr)
	}
	got = showTicket(t, home, id)
	if got.UpdatedAt != stamp || strings.Join(got.Tags, ",") != "queues" {
		t.Fatalf("after add/remove = %+v", got)
	}
	stdout, stderr, code = runPK(t, home, "tag", "list", "jobforge")
	if stdout != "gone\nqueues\n" {
		t.Fatalf("list = %q\n%s", stdout, stderr)
	}
}

func TestRemoveTagDoesNotDeleteTheRepoTag(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const id = "jobforge-00000001-ticket"
	writeTicket(t, home, ticketDoc{
		ID: id, Repo: "jobforge", Title: "Retry storm", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	if _, stderr, code := runPK(t, home, "tag", "create", "jobforge", "queues"); code != 0 {
		t.Fatalf("create exit %d\n%s", code, stderr)
	}
	if _, stderr, code := runPK(t, home, "update", id, "--add-tag", "queues"); code != 0 {
		t.Fatalf("add exit %d\n%s", code, stderr)
	}
	if _, stderr, code := runPK(t, home, "update", id, "--remove-tag", "queues"); code != 0 {
		t.Fatalf("remove exit %d\n%s", code, stderr)
	}
	stdout, stderr, code := runPK(t, home, "tag", "list", "jobforge")
	if code != 0 || stdout != "queues\n" {
		t.Fatalf("list = %q exit %d\n%s", stdout, code, stderr)
	}
	if countKind(readOps(t, home), "tag_delete") != 0 {
		t.Fatal("remove-tag appended tag_delete")
	}
	if tags := showTicket(t, home, id).Tags; len(tags) != 0 {
		t.Fatalf("tags = %v", tags)
	}
}

func TestReindexRebuildsTagsAndDoesNotInventThem(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const id = "jobforge-00000001-ticket"
	writeTicket(t, home, ticketDoc{
		ID: id, Repo: "jobforge", Title: "Retry storm", Status: "open",
		Tags: []string{"queue"}, CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	stdout, stderr, code := runPK(t, home, "tag", "list", "jobforge")
	if code != 0 || stdout != "" {
		t.Fatalf("list before = %q exit %d\n%s", stdout, code, stderr)
	}
	if _, stderr, code := runPK(t, home, "reindex"); code != 0 {
		t.Fatalf("reindex exit %d\n%s", code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "tag", "list", "jobforge")
	if code != 0 || stdout != "" {
		t.Fatalf("list after reindex = %q exit %d\n%s", stdout, code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "list", "jobforge", "--tag", "queue")
	if code != 0 || !strings.Contains(stdout, id+"  ") {
		t.Fatalf("ticket list = %q exit %d\n%s", stdout, code, stderr)
	}
	if _, stderr, code := runPK(t, home, "tag", "create", "jobforge", "kept"); code != 0 {
		t.Fatalf("create exit %d\n%s", code, stderr)
	}
	if err := os.Remove(filepath.Join(home, "index.sqlite")); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code := runPK(t, home, "reindex"); code != 0 {
		t.Fatalf("second reindex exit %d\n%s", code, stderr)
	}
	stdout, stderr, code = runPK(t, home, "tag", "list", "jobforge")
	if code != 0 || stdout != "kept\n" {
		t.Fatalf("list after rebuild = %q exit %d\n%s", stdout, code, stderr)
	}
}

func TestUnregisteredTagOpDoesNotReplaceTheIndex(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	const id = "jobforge-00000001-ticket"
	writeTicket(t, home, ticketDoc{
		ID: id, Repo: "jobforge", Title: "Kept", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	if _, stderr, code := runPK(t, home, "list", "jobforge"); code != 0 {
		t.Fatalf("list exit %d\n%s", code, stderr)
	}
	appendRawOp(t, home, `{"v":1,"op_id":"01ARZ3NDEKTSV4RRFFQ69G5FAV","at":"2026-12-17T14:00:00Z","actor":"00000000000000000000000000","repo":"other","op":"tag_create","tag":"queue"}`)
	stdout, stderr, code := runPK(t, home, "--json", "list", "jobforge")
	if code != 1 || stderr != "" {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	env := decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, "not registered") {
		t.Fatalf("error = %+v", env.Error)
	}
	if got := indexTitles(t, home); got[id] != "Kept" {
		t.Fatalf("index = %+v", got)
	}

	home = filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	writeTicket(t, home, ticketDoc{
		ID: id, Repo: "jobforge", Title: "Kept", Status: "open",
		CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
	})
	if _, stderr, code := runPK(t, home, "list", "jobforge"); code != 0 {
		t.Fatalf("list exit %d\n%s", code, stderr)
	}
	appendRawOp(t, home, `{"v":1,"op_id":"01ARZ3NDEKTSV4RRFFQ69G5FAV","at":"2026-12-17T14:00:00Z","actor":"00000000000000000000000000","repo":"jobforge","id":"jobforge-00000001-ticket","op":"tag_create","tag":"queue"}`)
	stdout, stderr, code = runPK(t, home, "--json", "tag", "list", "jobforge")
	if code != 1 || stderr != "" {
		t.Fatalf("id op exit %d\n%s\n%s", code, stdout, stderr)
	}
	env = decodeEnv(t, stdout)
	if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, "includes id") {
		t.Fatalf("error = %+v", env.Error)
	}
	if got := indexTitles(t, home); got[id] != "Kept" {
		t.Fatalf("index = %+v", got)
	}
}

func TestDecodeOpRejectsMixedTagFields(t *testing.T) {
	const id = "jobforge-00000001-ticket"
	const head = `{"v":1,"op_id":"01ARZ3NDEKTSV4RRFFQ69G5FAV","at":"2026-12-17T14:00:00Z","actor":"00000000000000000000000000","repo":"jobforge"`
	cases := []struct {
		name string
		line string
		want string
	}{
		{
			name: "missing_tag",
			line: head + `,"op":"tag_create"}`,
			want: "missing tag",
		},
		{
			name: "tag_op_fields",
			line: head + `,"op":"tag_create","tag":"queue","title":"Nope"}`,
			want: "tag op fields",
		},
		{
			name: "ticket_op_includes_tag",
			line: head + `,"id":"jobforge-00000001-ticket","op":"update","tag":"queue","changes":[{"field":"title","value":"Nope"}]}`,
			want: "includes tag",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "parkway")
			addJobforge(t, home)
			writeTicket(t, home, ticketDoc{
				ID: id, Repo: "jobforge", Title: "Kept", Status: "open",
				CreatedAt: stamp, UpdatedAt: stamp, Body: "body\n",
			})
			if _, stderr, code := runPK(t, home, "list", "jobforge"); code != 0 {
				t.Fatalf("list exit %d\n%s", code, stderr)
			}
			appendRawOp(t, home, tc.line)
			stdout, stderr, code := runPK(t, home, "--json", "tag", "list", "jobforge")
			if code != 1 || stderr != "" {
				t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
			}
			env := decodeEnv(t, stdout)
			if env.Error == nil || env.Error.Code != "parse" || !strings.Contains(env.Error.Message, tc.want) {
				t.Fatalf("error = %+v", env.Error)
			}
			if got := indexTitles(t, home); got[id] != "Kept" {
				t.Fatalf("index = %+v", got)
			}
		})
	}
}

func TestTagCreateOnATerminalDoesNotAsk(t *testing.T) {
	home := filepath.Join(t.TempDir(), "parkway")
	addJobforge(t, home)
	master, slave := openPTY(t)
	stdout, stderr, code := runNoStdin(t, home, master, slave, "pk tag create read stdin", "tag", "create", "jobforge", "queues")
	if code != 0 || stderr != "" || stdout != "queues\n" {
		t.Fatalf("stdout %q exit %d\n%s", stdout, code, stderr)
	}
}

// tagCreateAppendLen is the size of one tag_create line appendOp writes.
// The ULID and UTC timestamp widths match newULID and time.RFC3339.
func tagCreateAppendLen(t *testing.T, repo, tag string) int {
	t.Helper()
	const (
		ulidWidth = 26
		atWidth   = 20
	)
	id := strings.Repeat("0", ulidWidth)
	at := time.Now().UTC().Truncate(time.Second).Format(time.RFC3339)
	if len(at) != atWidth {
		t.Fatalf("timestamp %q width %d, want %d", at, len(at), atWidth)
	}
	raw, err := json.Marshal(struct {
		V     int    `json:"v"`
		OpID  string `json:"op_id"`
		At    string `json:"at"`
		Actor string `json:"actor"`
		Repo  string `json:"repo"`
		Kind  string `json:"op"`
		Tag   string `json:"tag"`
	}{
		V: 1, OpID: id, At: at, Actor: id, Repo: repo, Kind: "tag_create", Tag: tag,
	})
	if err != nil {
		t.Fatal(err)
	}
	return len(raw) + 1
}

func appendRawOp(t *testing.T, home, line string) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(home, "ops.jsonl"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(line + "\n"); err != nil {
		t.Fatal(err)
	}
}

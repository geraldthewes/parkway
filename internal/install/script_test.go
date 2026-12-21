package install_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const (
	needGo    = "Install Go 1.27.5 or newer from https://go.dev/dl/\n"
	skillFail = "pk is installed and the skill was not updated\n"
	missing   = "skill files are missing from the downloaded module\n"
	resolved  = "v0.0.0-20261215170000-aaaaaaaaaaaa"
	skillBody = "---\nname: pk\n"
)

func TestMissingGoTellsTheUserToInstallIt(t *testing.T) {
	home := t.TempDir()
	stdout, stderr, code := runInstall(t, []string{
		"PATH=" + t.TempDir(),
		"HOME=" + home,
	})
	if code != 1 || stdout != "" || stderr != needGo {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	assertAbsent(t, filepath.Join(home, ".agents"))
	assertAbsent(t, filepath.Join(home, ".claude"))
}

func TestOlderGoTellsTheUserToInstallIt(t *testing.T) {
	for _, version := range []string{
		"go1.27.4",
		"go1.27.5rc1",
		"go1.27rc1",
		"go1.26.9",
		"devel",
	} {
		t.Run(version, func(t *testing.T) {
			home := t.TempDir()
			log := filepath.Join(t.TempDir(), "go.log")
			stdout, stderr, code := runInstall(t, scriptEnv(t, home, log, "go version "+version+" linux/amd64", "", "", t.TempDir()))
			if code != 1 || stdout != "" || stderr != needGo {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			recorded := mustRead(t, log)
			if strings.Contains(recorded, "download") || strings.Contains(recorded, "install") || strings.Contains(recorded, "list") {
				t.Fatalf("go was asked to build:\n%s", recorded)
			}
			assertAbsent(t, filepath.Join(home, ".agents"))
			assertAbsent(t, filepath.Join(home, ".claude"))
		})
	}
}

func TestNewEnoughGoInstallsPkAndTheSkill(t *testing.T) {
	for _, version := range []string{"go1.27.5", "go1.27.10", "go1.28.0", "go1.28rc1"} {
		t.Run(version, func(t *testing.T) {
			home := t.TempDir()
			gobin := filepath.Join(t.TempDir(), "gobin")
			mod := writeModuleSkill(t, skillBody)
			log := filepath.Join(t.TempDir(), "go.log")
			codex := filepath.Join(home, ".codex", "skills", "pk", "SKILL.md")
			if err := os.MkdirAll(filepath.Dir(codex), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(codex, []byte("legacy\n"), 0o644); err != nil {
				t.Fatal(err)
			}

			stdout, stderr, code := runInstall(t, scriptEnv(t, home, log, "go version "+version+" linux/amd64", gobin, "", mod))
			if code != 0 || stderr != "" {
				t.Fatalf("exit=%d stderr=%q\nstdout:\n%s", code, stderr, stdout)
			}
			agents := filepath.Join(home, ".agents", "skills", "pk")
			claude := filepath.Join(home, ".claude", "skills", "pk")
			want := gobin + "/pk\n" + agents + "\n" + claude + "\n"
			if stdout != want {
				t.Fatalf("stdout = %q, want %q", stdout, want)
			}
			if mustRead(t, filepath.Join(agents, "SKILL.md")) != skillBody {
				t.Fatalf("skill = %q", mustRead(t, filepath.Join(agents, "SKILL.md")))
			}
			if mustRead(t, filepath.Join(agents, "references", "note.md")) != "note\n" {
				t.Fatal("references/note.md was not copied")
			}
			assertRealDir(t, agents)
			assertSymlink(t, claude, agents)
			assertAbsent(t, filepath.Join(home, ".agents", "skills", ".pk.new"))
			if mustRead(t, codex) != "legacy\n" {
				t.Fatal("codex skill was changed")
			}
			recorded := mustRead(t, log)
			wantInstall := "install github.com/geraldthewes/parkway/cmd/pk@" + resolved + " cgo=0 goproxy=\n"
			if !strings.Contains(recorded, "github.com/geraldthewes/parkway@main") || !strings.Contains(recorded, wantInstall) {
				t.Fatalf("log = %s", recorded)
			}
			if strings.Count(recorded, "invoke mod download -json github.com/geraldthewes/parkway@main ") != 1 {
				t.Fatalf("main was not resolved once:\n%s", recorded)
			}
		})
	}
}

func TestPrintsPathLineWhenGoBinIsOffPath(t *testing.T) {
	home := t.TempDir()
	gobin := filepath.Join(t.TempDir(), "gobin")
	mod := writeModuleSkill(t, skillBody)
	log := filepath.Join(t.TempDir(), "go.log")
	env := scriptEnv(t, home, log, "go version go1.27.5 linux/amd64", gobin, "", mod)
	env = withoutPathEntry(env, gobin)
	stdout, stderr, code := runInstall(t, env)
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q\nstdout:\n%s", code, stderr, stdout)
	}
	agents := filepath.Join(home, ".agents", "skills", "pk")
	claude := filepath.Join(home, ".claude", "skills", "pk")
	want := gobin + "/pk\n" +
		"export PATH=\"" + gobin + ":$PATH\"\n" +
		agents + "\n" +
		claude + "\n"
	if stdout != want {
		t.Fatalf("stdout = %q, want %q", stdout, want)
	}
	if mustRead(t, filepath.Join(mod, ".agents", "skills", "pk", "SKILL.md")) != skillBody {
		t.Fatal("module skill changed")
	}
}

func TestUsesGopathBinWhenGOBINIsUnset(t *testing.T) {
	home := t.TempDir()
	gopath := filepath.Join(t.TempDir(), "gopath")
	mod := writeModuleSkill(t, skillBody)
	log := filepath.Join(t.TempDir(), "go.log")
	stdout, stderr, code := runInstall(t, scriptEnv(t, home, log, "go version go1.27.5 linux/amd64", "", gopath, mod))
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q\nstdout:\n%s", code, stderr, stdout)
	}
	bin := filepath.Join(gopath, "bin")
	agents := filepath.Join(home, ".agents", "skills", "pk")
	claude := filepath.Join(home, ".claude", "skills", "pk")
	want := bin + "/pk\n" +
		"export PATH=\"" + bin + ":$PATH\"\n" +
		agents + "\n" +
		claude + "\n"
	if stdout != want {
		t.Fatalf("stdout = %q, want %q", stdout, want)
	}
}

func TestRerunReplacesTheSkillDirectory(t *testing.T) {
	home := t.TempDir()
	gobin := filepath.Join(t.TempDir(), "gobin")
	mod := writeModuleSkill(t, "one\n")
	keep := filepath.Join(mod, ".agents", "skills", "pk", "KEEP.md")
	if err := os.WriteFile(keep, []byte("k\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	side := filepath.Join(t.TempDir(), "side")
	if err := os.MkdirAll(side, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(side, "notes.md"), []byte("note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(side, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { makeTreeWritable(side) })
	sideInfo, err := os.Lstat(side)
	if err != nil {
		t.Fatal(err)
	}
	sideMode := sideInfo.Mode()
	agents := filepath.Join(home, ".agents", "skills", "pk")
	if err := os.MkdirAll(filepath.Dir(agents), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(side, agents); err != nil {
		t.Fatal(err)
	}
	claude := filepath.Join(home, ".claude", "skills", "pk")
	if err := os.MkdirAll(claude, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(claude, "extra.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	log := filepath.Join(t.TempDir(), "go.log")
	stdout, stderr, code := runInstall(t, scriptEnv(t, home, log, "go version go1.27.5 linux/amd64", gobin, "", mod))
	if code != 0 || stderr != "" {
		t.Fatalf("first exit=%d stderr=%q\nstdout:\n%s", code, stderr, stdout)
	}
	assertRealDir(t, agents)
	if mustRead(t, filepath.Join(agents, "SKILL.md")) != "one\n" {
		t.Fatal("first skill content")
	}
	if mustRead(t, filepath.Join(agents, "KEEP.md")) != "k\n" {
		t.Fatal("KEEP.md was not copied")
	}
	assertAbsent(t, filepath.Join(agents, "notes.md"))
	if mustRead(t, filepath.Join(side, "notes.md")) != "note\n" {
		t.Fatal("symlink target was modified")
	}
	gotSide, err := os.Lstat(side)
	if err != nil {
		t.Fatal(err)
	}
	if gotSide.Mode() != sideMode {
		t.Fatalf("%s mode = %s, want %s", side, gotSide.Mode(), sideMode)
	}
	assertSymlink(t, claude, agents)
	assertAbsent(t, filepath.Join(claude, "extra.txt"))

	if err := os.Remove(keep); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mod, ".agents", "skills", "pk", "SKILL.md"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code = runInstall(t, scriptEnv(t, home, log, "go version go1.27.5 linux/amd64", gobin, "", mod))
	if code != 0 || stderr != "" {
		t.Fatalf("second exit=%d stderr=%q\nstdout:\n%s", code, stderr, stdout)
	}
	if mustRead(t, filepath.Join(agents, "SKILL.md")) != "two\n" {
		t.Fatal("skill was not replaced")
	}
	assertAbsent(t, filepath.Join(agents, "KEEP.md"))
	assertSymlink(t, claude, agents)
}

func TestInstallReplacesAClaudeSymlink(t *testing.T) {
	home := t.TempDir()
	gobin := filepath.Join(t.TempDir(), "gobin")
	mod := writeModuleSkill(t, skillBody)
	side := filepath.Join(t.TempDir(), "side")
	if err := os.MkdirAll(side, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(side, "keep.md")
	if err := os.WriteFile(marker, []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	claude := filepath.Join(home, ".claude", "skills", "pk")
	if err := os.MkdirAll(filepath.Dir(claude), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(side, claude); err != nil {
		t.Fatal(err)
	}

	log := filepath.Join(t.TempDir(), "go.log")
	stdout, stderr, code := runInstall(t, scriptEnv(t, home, log, "go version go1.27.5 linux/amd64", gobin, "", mod))
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q\nstdout:\n%s", code, stderr, stdout)
	}
	agents := filepath.Join(home, ".agents", "skills", "pk")
	assertRealDir(t, agents)
	if got := mustRead(t, filepath.Join(agents, "SKILL.md")); got != skillBody {
		t.Fatalf("skill = %q, want %q", got, skillBody)
	}
	assertSymlink(t, claude, agents)
	assertRealDir(t, side)
	if got := mustRead(t, marker); got != "keep\n" {
		t.Fatalf("%s = %q, want %q", marker, got, "keep\n")
	}
}

func TestRerunReplacesAReadOnlyModuleSkill(t *testing.T) {
	skipWithoutPOSIXDAC(t, "read-only directory removal")
	home := t.TempDir()
	t.Cleanup(func() { makeTreeWritable(home) })
	gobin := filepath.Join(t.TempDir(), "gobin")
	mod := writeModuleSkill(t, "one\n")
	makeModuleSkillReadOnly(t, mod)

	log := filepath.Join(t.TempDir(), "go.log")
	stdout, stderr, code := runInstall(t, scriptEnv(t, home, log, "go version go1.27.5 linux/amd64", gobin, "", mod))
	if code != 0 || stderr != "" {
		t.Fatalf("first exit=%d stderr=%q\nstdout:\n%s", code, stderr, stdout)
	}
	agents := filepath.Join(home, ".agents", "skills", "pk")
	claude := filepath.Join(home, ".claude", "skills", "pk")
	skill := filepath.Join(agents, "SKILL.md")
	if got := mustRead(t, skill); got != "one\n" {
		t.Fatalf("%s = %q, want %q", skill, got, "one\n")
	}

	replaceModuleSkill(t, mod, "two\n")
	makeModuleSkillReadOnly(t, mod)
	stdout, stderr, code = runInstall(t, scriptEnv(t, home, log, "go version go1.27.5 linux/amd64", gobin, "", mod))
	if code != 0 || stderr != "" {
		t.Fatalf("second exit=%d stderr=%q\nstdout:\n%s", code, stderr, stdout)
	}
	if got := mustRead(t, skill); got != "two\n" {
		t.Fatalf("%s = %q, want %q", skill, got, "two\n")
	}
	assertSymlink(t, claude, agents)
}

func TestJustInstallReplacesAReadOnlySkill(t *testing.T) {
	skipWithoutPOSIXDAC(t, "read-only directory removal")
	if _, err := exec.LookPath("just"); err != nil {
		t.Fatal("just is required to cover the justfile install recipe")
	}
	home := t.TempDir()
	t.Cleanup(func() { makeTreeWritable(home) })

	agents := filepath.Join(home, ".agents", "skills", "pk")
	if err := os.MkdirAll(agents, 0o755); err != nil {
		t.Fatal(err)
	}
	skill := filepath.Join(agents, "SKILL.md")
	if err := os.WriteFile(skill, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(skill, 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(agents, 0o555); err != nil {
		t.Fatal(err)
	}

	log := filepath.Join(t.TempDir(), "go.log")
	stub := writeStub(t)
	stdout, stderr, code := runJustInstall(t, []string{
		"PATH=" + stub + ":/usr/bin:/bin",
		"HOME=" + home,
		"GO_LOG=" + log,
	})
	if code != 0 {
		t.Fatalf("exit=%d stderr=%q\nstdout:\n%s", code, stderr, stdout)
	}
	want := mustRead(t, filepath.Join(repoRoot(t), ".agents", "skills", "pk", "SKILL.md"))
	if got := mustRead(t, skill); got != want {
		t.Fatalf("%s = %q, want %q", skill, got, want)
	}
	assertRealDir(t, agents)
	assertSymlink(t, filepath.Join(home, ".claude", "skills", "pk"), agents)
	assertAbsent(t, filepath.Join(home, ".agents", "skills", ".pk.new"))
	recorded := mustRead(t, log)
	if !strings.Contains(recorded, "invoke install ./cmd/pk cgo=0") {
		t.Fatalf("just install did not run the local go install:\n%s", recorded)
	}
}

func TestUnlockTreeHelpersStayIdentical(t *testing.T) {
	script := unlockTreeBody(t, mustRead(t, scriptPath(t)))
	recipe := unlockTreeBody(t, mustRead(t, filepath.Join(repoRoot(t), "justfile")))
	if script != recipe {
		t.Fatalf("install.sh unlock_tree =\n%s\njustfile unlock_tree =\n%s", script, recipe)
	}
}

func TestInstallRemovesAReadOnlyLeftoverStage(t *testing.T) {
	skipWithoutPOSIXDAC(t, "read-only directory removal")
	home := t.TempDir()
	t.Cleanup(func() { makeTreeWritable(home) })
	agents := filepath.Join(home, ".agents", "skills", "pk")
	if err := os.MkdirAll(agents, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agents, "SKILL.md"), []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(home, ".agents", "skills", ".pk.new")
	if err := os.MkdirAll(stage, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "SKILL.md"), []byte("stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(stage, "SKILL.md"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stage, 0o555); err != nil {
		t.Fatal(err)
	}

	gobin := filepath.Join(t.TempDir(), "gobin")
	mod := writeModuleSkill(t, skillBody)
	log := filepath.Join(t.TempDir(), "go.log")
	stdout, stderr, code := runInstall(t, scriptEnv(t, home, log, "go version go1.27.5 linux/amd64", gobin, "", mod))
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q\nstdout:\n%s", code, stderr, stdout)
	}
	if got := mustRead(t, filepath.Join(agents, "SKILL.md")); got != skillBody {
		t.Fatalf("skill = %q, want %q", got, skillBody)
	}
	assertAbsent(t, stage)
	assertSymlink(t, filepath.Join(home, ".claude", "skills", "pk"), agents)
}

func TestCopyFailureCleansTheStageAndKeepsTheSkill(t *testing.T) {
	skipWithoutPOSIXDAC(t, "copy denial")
	home := t.TempDir()
	t.Cleanup(func() { makeTreeWritable(home) })
	agents := filepath.Join(home, ".agents", "skills", "pk", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(agents), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agents, []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mod := writeModuleSkill(t, skillBody)
	makeModuleSkillReadOnly(t, mod)
	ref := filepath.Join(moduleSkillDir(mod), "references")
	note := filepath.Join(ref, "note.md")
	if err := os.Chmod(ref, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(note, 0o000); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(ref, 0o555); err != nil {
		t.Fatal(err)
	}

	log := filepath.Join(t.TempDir(), "go.log")
	stdout, stderr, code := runInstall(t, scriptEnv(t, home, log, "go version go1.27.5 linux/amd64", filepath.Join(t.TempDir(), "gobin"), "", mod))
	if code != 1 || stdout != "" || !strings.HasSuffix(stderr, skillFail) {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if got := mustRead(t, agents); got != "keep\n" {
		t.Fatalf("skill = %q, want %q", got, "keep\n")
	}
	assertAbsent(t, filepath.Join(home, ".agents", "skills", ".pk.new"))
}

func TestGoInstallFailureLeavesTheSkill(t *testing.T) {
	home := t.TempDir()
	agents := filepath.Join(home, ".agents", "skills", "pk", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(agents), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agents, []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mod := writeModuleSkill(t, skillBody)
	log := filepath.Join(t.TempDir(), "go.log")
	env := scriptEnv(t, home, log, "go version go1.27.5 linux/amd64", filepath.Join(t.TempDir(), "gobin"), "", mod)
	env = append(env, "STUB_INSTALL_FAIL=1")
	stdout, stderr, code := runInstall(t, env)
	if code != 1 || stdout != "" || stderr != "stub install failed\n" {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if mustRead(t, agents) != "keep\n" {
		t.Fatal("skill changed")
	}
	assertAbsent(t, filepath.Join(home, ".claude", "skills", "pk"))
}

func TestSkillWriteFailureReportsTheBinary(t *testing.T) {
	skipWithoutPOSIXDAC(t, "write denial")
	home := t.TempDir()
	agents := filepath.Join(home, ".agents", "skills", "pk", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(agents), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agents, []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	skills := filepath.Join(home, ".agents", "skills")
	if err := os.Chmod(skills, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		os.Chmod(skills, 0o755)
	})
	mod := writeModuleSkill(t, skillBody)
	log := filepath.Join(t.TempDir(), "go.log")
	stdout, stderr, code := runInstall(t, scriptEnv(t, home, log, "go version go1.27.5 linux/amd64", filepath.Join(t.TempDir(), "gobin"), "", mod))
	if code != 1 || stdout != "" || !strings.HasSuffix(stderr, skillFail) {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if mustRead(t, agents) != "keep\n" {
		t.Fatal("skill changed")
	}
}

func TestMissingSkillFilesDoesNotInstallTheBinary(t *testing.T) {
	home := t.TempDir()
	mod := t.TempDir()
	log := filepath.Join(t.TempDir(), "go.log")
	stdout, stderr, code := runInstall(t, scriptEnv(t, home, log, "go version go1.27.5 linux/amd64", filepath.Join(t.TempDir(), "gobin"), "", mod))
	if code != 1 || stdout != "" || stderr != missing {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	recorded := mustRead(t, log)
	if strings.Contains(recorded, "install ") {
		t.Fatalf("binary was installed:\n%s", recorded)
	}
	assertAbsent(t, filepath.Join(home, ".agents"))
}

func TestStaleProxySnapshotIsNotInstalled(t *testing.T) {
	home := t.TempDir()
	gobin := filepath.Join(t.TempDir(), "gobin")
	stale := t.TempDir()
	fresh := writeModuleSkill(t, skillBody)
	log := filepath.Join(t.TempDir(), "go.log")
	env := scriptEnv(t, home, log, "go version go1.27.5 linux/amd64", gobin, "", stale)
	env = append(env, "STUB_DIRECT_MODDIR="+fresh)

	stdout, stderr, code := runInstall(t, env)
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q\nstdout:\n%s", code, stderr, stdout)
	}
	agents := filepath.Join(home, ".agents", "skills", "pk")
	claude := filepath.Join(home, ".claude", "skills", "pk")
	if mustRead(t, filepath.Join(agents, "SKILL.md")) != skillBody {
		t.Fatalf("skill = %q", mustRead(t, filepath.Join(agents, "SKILL.md")))
	}
	assertRealDir(t, agents)
	assertSymlink(t, claude, agents)
	recorded := mustRead(t, log)
	if !strings.Contains(recorded, "invoke mod download -json github.com/geraldthewes/parkway@main cgo= goproxy=direct\n") {
		t.Fatalf("main was not fetched from the origin:\n%s", recorded)
	}
	wantInstall := "install github.com/geraldthewes/parkway/cmd/pk@" + resolved + " cgo=0 goproxy=\n"
	if !strings.Contains(recorded, wantInstall) {
		t.Fatalf("log = %s", recorded)
	}
}

func TestUnsetHomeFailsBeforeInstall(t *testing.T) {
	log := filepath.Join(t.TempDir(), "go.log")
	env := scriptEnv(t, t.TempDir(), log, "go version go1.27.5 linux/amd64", filepath.Join(t.TempDir(), "gobin"), "", writeModuleSkill(t, skillBody))
	filtered := env[:0]
	for _, kv := range env {
		if !strings.HasPrefix(kv, "HOME=") {
			filtered = append(filtered, kv)
		}
	}
	stdout, stderr, code := runInstall(t, filtered)
	if code != 1 || stdout != "" || stderr != "HOME is not set\n" {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if b, err := os.ReadFile(log); err == nil {
		if strings.Contains(string(b), "install ") || strings.Contains(string(b), "download ") || strings.Contains(string(b), "list ") {
			t.Fatalf("go was invoked:\n%s", b)
		}
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

// skipWithoutPOSIXDAC skips when directory mode bits may not gate writes.
// These tests assume POSIX DAC on Linux and macOS; euid 0 bypasses that check.
func skipWithoutPOSIXDAC(t *testing.T, op string) {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip(op + " depends on POSIX DAC directory modes, which this test assumes on Linux and macOS")
	}
	if os.Geteuid() == 0 {
		t.Skip(op + " depends on DAC, which euid 0 bypasses")
	}
}

func scriptEnv(t *testing.T, home, log, goVersion, gobin, gopath, mod string) []string {
	t.Helper()
	stub := writeStub(t)
	if gopath == "" {
		gopath = filepath.Join(t.TempDir(), "unused-gopath")
	}
	path := stub + ":/usr/bin:/bin"
	if gobin != "" {
		path = stub + ":" + gobin + ":/usr/bin:/bin"
	}
	env := []string{
		"PATH=" + path,
		"HOME=" + home,
		"GO_LOG=" + log,
		"STUB_GO_VERSION=" + goVersion,
		"STUB_VERSION=" + resolved,
		"STUB_MODDIR=" + mod,
		"STUB_GOPATH=" + gopath,
	}
	if gobin != "" {
		env = append(env, "STUB_GOBIN="+gobin)
	}
	return env
}

func withoutPathEntry(env []string, dir string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			parts := strings.Split(strings.TrimPrefix(kv, "PATH="), ":")
			kept := make([]string, 0, len(parts))
			for _, part := range parts {
				if part != dir {
					kept = append(kept, part)
				}
			}
			kv = "PATH=" + strings.Join(kept, ":")
		}
		out = append(out, kv)
	}
	return out
}

func writeModuleSkill(t *testing.T, body string) string {
	t.Helper()
	mod := t.TempDir()
	dir := filepath.Join(mod, ".agents", "skills", "pk", "references")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mod, ".agents", "skills", "pk", "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "note.md"), []byte("note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return mod
}

func moduleSkillDir(mod string) string {
	return filepath.Join(mod, ".agents", "skills", "pk")
}

func makeTreeWritable(root string) {
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		_ = os.Chmod(path, 0o755)
		return nil
	})
}

func makeModuleSkillReadOnly(t *testing.T, mod string) {
	t.Helper()
	root := moduleSkillDir(mod)
	t.Cleanup(func() { makeTreeWritable(root) })
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return os.Chmod(path, 0o555)
		}
		return os.Chmod(path, 0o444)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func replaceModuleSkill(t *testing.T, mod, body string) {
	t.Helper()
	root := moduleSkillDir(mod)
	makeTreeWritable(root)
	if err := os.WriteFile(filepath.Join(root, "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeStub(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "go")
	if err := os.WriteFile(path, []byte(stubGo), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func runInstall(t *testing.T, env []string) (string, string, int) {
	t.Helper()
	return runCmd(t, exec.Command("sh", scriptPath(t)), env)
}

func runJustInstall(t *testing.T, env []string) (string, string, int) {
	t.Helper()
	cmd := exec.Command("just", "install")
	cmd.Dir = repoRoot(t)
	return runCmd(t, cmd, env)
}

func runCmd(t *testing.T, cmd *exec.Cmd, env []string) (string, string, int) {
	t.Helper()
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return stdout.String(), stderr.String(), 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return stdout.String(), stderr.String(), exitErr.ExitCode()
	}
	t.Fatal(err)
	return "", "", 1
}

func scriptPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(repoRoot(t), "install.sh")
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func unlockTreeBody(t *testing.T, src string) string {
	t.Helper()
	var body []string
	in := false
	for _, line := range strings.Split(src, "\n") {
		trim := strings.TrimSpace(line)
		if !in {
			if trim == "unlock_tree() {" {
				in = true
			}
			continue
		}
		if trim == "}" {
			if len(body) == 0 {
				t.Fatal("unlock_tree is empty")
			}
			return strings.Join(body, "\n")
		}
		body = append(body, trim)
	}
	t.Fatal("unlock_tree is missing or unterminated")
	return ""
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func assertAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("%s exists: %v", path, err)
	}
}

func assertRealDir(t *testing.T, path string) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		t.Fatalf("%s mode = %s", path, info.Mode())
	}
}

func assertSymlink(t *testing.T, path, target string) {
	t.Helper()
	got, err := os.Readlink(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != target {
		t.Fatalf("symlink = %s, want %s", got, target)
	}
}

const stubGo = `#!/bin/sh
set -eu
printf 'invoke %s cgo=%s goproxy=%s\n' "$*" "${CGO_ENABLED-}" "${GOPROXY-}" >> "${GO_LOG:?}"
cmd=$1
shift
case "$cmd" in
version)
  printf '%s\n' "${STUB_GO_VERSION:?}"
  ;;
env)
  name=$1
  case "$name" in
  GOBIN) printf '%s\n' "${STUB_GOBIN-}" ;;
  GOPATH) printf '%s\n' "${STUB_GOPATH:?}" ;;
  *) echo "unexpected env $name" >&2; exit 1 ;;
  esac
  ;;
mod)
  joined="$*"
  case "$joined" in
  'download -json github.com/geraldthewes/parkway@main')
    if [ "${STUB_LIST_FAIL-}" = 1 ]; then
      echo "stub list failed" >&2
      exit 1
    fi
    moddir=${STUB_MODDIR:?}
    if [ "${GOPROXY-}" = "direct" ] && [ -n "${STUB_DIRECT_MODDIR-}" ]; then
      moddir=$STUB_DIRECT_MODDIR
    fi
    printf '%s\n' '{'
    printf '\t"Version": "%s",\n' "${STUB_VERSION:?}"
    printf '\t"Dir": "%s"\n' "$moddir"
    printf '%s\n' '}'
    ;;
  *)
    echo "unexpected mod: $joined" >&2
    exit 1
    ;;
  esac
  ;;
install)
  if [ "${STUB_INSTALL_FAIL-}" = 1 ]; then
    echo "stub install failed" >&2
    exit 1
  fi
  ;;
*)
  echo "unexpected go $cmd" >&2
  exit 1
  ;;
esac
`

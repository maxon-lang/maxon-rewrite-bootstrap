package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// The landing is tried on a bare repository of the test's own as origin, with two clones that stand for two agents: never
// on the real origin. The gate's steps are the test's, so that none of them runs a compiler.

var testCtx = context.Background()

// gitTestEnv is what keeps the user's and the system's git configuration out of a test repository, and gives it an author. It is
// the environment of the whole test run, which no other test of the package runs git in.
var gitTestEnv = []string{
	"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
	"GIT_AUTHOR_NAME=tester", "GIT_AUTHOR_EMAIL=tester@example.invalid",
	"GIT_COMMITTER_NAME=tester", "GIT_COMMITTER_EMAIL=tester@example.invalid",
}

// templateDir holds the fixture, which TestMain makes once and every test copies: a repository takes git a dozen commands to
// make, which would be most of a test's time. The clones name origin by a path relative to themselves, which a copy keeps.
var templateDir string

func TestMain(m *testing.M) {
	code := 1
	defer func() { os.Exit(code) }()
	root, err := os.MkdirTemp("", "gate-land-template")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer os.RemoveAll(root)
	for _, kv := range gitTestEnv {
		k, v, _ := strings.Cut(kv, "=")
		os.Setenv(k, v)
	}
	if err := buildTemplate(root); err != nil {
		fmt.Println(err)
		return
	}
	templateDir = root
	code = m.Run()
}

func buildTemplate(root string) error {
	origin, a, b := filepath.Join(root, "origin.git"), filepath.Join(root, "a"), filepath.Join(root, "b")
	g := landGit{dir: root}
	// No template directory keeps the sample hooks out of the copies.
	if _, err := g.run(testCtx, "init", "--quiet", "--bare", "--template=", "--initial-branch=main", origin); err != nil {
		return err
	}
	if err := fastImport(origin, "main", "The base", "base.txt", "base\n", ""); err != nil {
		return err
	}
	for _, clone := range []string{a, b} {
		if _, err := g.run(testCtx, "clone", "--quiet", "--template=", origin, clone); err != nil {
			return err
		}
		if _, err := (landGit{dir: clone}).run(testCtx, "remote", "set-url", landRemote, "../origin.git"); err != nil {
			return err
		}
		// The reflogs are history that no test reads, and each is a file of every copy.
		if err := os.RemoveAll(filepath.Join(clone, ".git", "logs")); err != nil {
			return err
		}
	}
	return nil
}

// fastImport commits a file to a branch of the repository in one command, on the commit that parent names ("" for none).
func fastImport(repo, branch, message, name, text, parent string) error {
	stream := fmt.Sprintf("commit refs/heads/%s\ncommitter tester <tester@example.invalid> %d +0000\ndata %d\n%s\n", branch, time.Now().Unix(), len(message), message)
	if parent != "" {
		stream += "from " + parent + "\n"
	}
	stream += fmt.Sprintf("M 100644 inline %s\ndata %d\n%s\n", name, len(text), text)
	cmd := exec.Command(gitProgram(), "fast-import", "--quiet")
	cmd.Dir = repo
	cmd.Stdin = strings.NewReader(stream)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git fast-import: %w: %s", err, out)
	}
	return nil
}

type landFixture struct {
	t      *testing.T
	origin string
	a      string
	root   string
}

func newLandFixture(t *testing.T) *landFixture {
	t.Helper()
	// Every test has a repository of its own, and git is most of the time of one.
	t.Parallel()
	// Each file that a copy touches is a line of the test's log, which `go test` checks against the cache by a lookup of the
	// path of each: so a test copies only the repositories it uses, the second clone only when it asks for it.
	fx := &landFixture{t: t, root: t.TempDir()}
	fx.origin, fx.a = fx.copyOf("origin.git"), fx.copyOf("a")
	return fx
}

// copyOf copies one repository of the template into the fixture's directory and gives its path.
func (fx *landFixture) copyOf(name string) string {
	fx.t.Helper()
	from, err := fs.Sub(os.DirFS(templateDir), name)
	if err != nil {
		fx.t.Fatal(err)
	}
	dir := filepath.Join(fx.root, name)
	if err := os.CopyFS(dir, from); err != nil {
		fx.t.Fatal(err)
	}
	return dir
}

// second is the second clone, the checkout of another machine.
func (fx *landFixture) second() string { return fx.copyOf("b") }

func (fx *landFixture) git(dir string, args ...string) string {
	fx.t.Helper()
	out, err := landGit{dir: dir}.run(testCtx, args...)
	if err != nil {
		fx.t.Fatal(err)
	}
	return out
}

// commit writes a file and commits it.
func (fx *landFixture) commit(dir, name, text, message string) {
	fx.t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		fx.t.Fatal(err)
	}
	fx.git(dir, "add", name)
	fx.git(dir, "commit", "--quiet", "--message="+message)
}

// moveMain lands a commit on main of origin, as an agent that holds no lock does.
func (fx *landFixture) moveMain(name, text string) {
	fx.t.Helper()
	if err := fastImport(fx.origin, "main", "Main gains "+name, name, text, "refs/heads/main^0"); err != nil {
		fx.t.Fatal(err)
	}
}

// branch starts a branch in the first clone with a commit.
func (fx *landFixture) branch(name, file, text string) {
	fx.t.Helper()
	if err := fastImport(fx.a, name, "The landing adds "+file, file, text, "refs/heads/main^0"); err != nil {
		fx.t.Fatal(err)
	}
	fx.git(fx.a, "switch", "--quiet", name)
}

// lockMessage is the message of the lock on origin, "" when there is none.
func (fx *landFixture) lockMessage() string {
	out, err := landGit{dir: fx.origin}.run(testCtx, "log", "-1", "--format=%s", landLockRef)
	if err != nil {
		return ""
	}
	return out
}

func (fx *landFixture) mainLog() []string {
	return strings.Split(fx.git(fx.origin, "log", "--format=%s", "main"), "\n")
}

var testTiming = lockTiming{stale: landLockStale, refresh: time.Hour, poll: 10 * time.Millisecond, wait: 100 * time.Millisecond}

func (fx *landFixture) lock(dir, who string, now func() time.Time, out *bytes.Buffer) *landLock {
	return &landLock{git: landGit{dir: dir}, who: who, branch: "feature", timing: testTiming, now: now, out: out}
}

// ticking is a clock that runs fast, by the step at each reading, so that a wait for the lock ends after a few polls and not
// after as long as git takes.
func ticking(step time.Duration) func() time.Time {
	now := time.Now()
	return func() time.Time {
		now = now.Add(step)
		return now
	}
}

func (fx *landFixture) landing(dir string, o landOptions) (*landing, *bytes.Buffer) {
	out := &bytes.Buffer{}
	o.who, o.wait = "agent-a", 100*time.Millisecond
	return &landing{
		git: landGit{dir: dir}, out: out, opts: o, now: time.Now, timing: testTiming,
		focused:   func() error { return nil },
		tiered:    func(landTier) error { return nil },
		gateTimes: func() string { return "0.0 min, slowest none" },
	}, out
}

func TestLandLockIsTakenAndReleased(t *testing.T) {
	fx := newLandFixture(t)
	var out bytes.Buffer
	k := fx.lock(fx.a, "machine-1", time.Now, &out)
	if err := k.acquire(testCtx); err != nil {
		t.Fatal(err)
	}
	if msg := fx.lockMessage(); !strings.HasPrefix(msg, "machine-1 feature ") || !strings.HasSuffix(msg, "Z") {
		t.Fatalf("the lock's message is %q, want \"<machine> <branch> <UTC time>\"", msg)
	}
	if err := k.release(testCtx); err != nil {
		t.Fatal(err)
	}
	if msg := fx.lockMessage(); msg != "" {
		t.Fatalf("the lock is still on origin after its release: %q", msg)
	}
	if err := k.release(testCtx); err != nil {
		t.Errorf("a second release is not a no-op: %v", err)
	}
}

func TestLandLockIsRefusedWhileHeld(t *testing.T) {
	fx := newLandFixture(t)
	var out bytes.Buffer
	first := fx.lock(fx.a, "machine-1", time.Now, &out)
	if err := first.acquire(testCtx); err != nil {
		t.Fatal(err)
	}
	second := fx.lock(fx.second(), "machine-2", ticking(30*time.Millisecond), &out)
	err := second.acquire(testCtx)
	if err == nil || !strings.Contains(err.Error(), "machine-1 feature") {
		t.Fatalf("a held lock was not refused, or not by naming its holder: %v", err)
	}
	if !strings.Contains(out.String(), "Waiting for the lock held by \"machine-1 feature") {
		t.Errorf("the wait did not print the holder:\n%s", out.String())
	}
	if msg := fx.lockMessage(); !strings.HasPrefix(msg, "machine-1 ") {
		t.Errorf("the holder's lock is %q after the refusal", msg)
	}
	if err := first.release(testCtx); err != nil {
		t.Fatal(err)
	}
}

func TestLandLockIsBrokenWhenStale(t *testing.T) {
	fx := newLandFixture(t)
	var out bytes.Buffer
	long := func() time.Time { return time.Now().Add(-landLockStale - time.Minute) }
	dead := fx.lock(fx.a, "machine-1", long, &out)
	if err := dead.acquire(testCtx); err != nil {
		t.Fatal(err)
	}
	fresh := fx.lock(fx.second(), "machine-2", time.Now, &out)
	if err := fresh.acquire(testCtx); err != nil {
		t.Fatalf("a stale lock was not broken: %v", err)
	}
	if !strings.Contains(out.String(), "Broke the lock of \"machine-1 feature") {
		t.Errorf("the break did not say whose lock it was:\n%s", out.String())
	}
	if msg := fx.lockMessage(); !strings.HasPrefix(msg, "machine-2 ") {
		t.Fatalf("the lock is %q, want machine-2's", msg)
	}
	// A landing stopped for longer than the staleness asks origin whether the lock is still its own.
	dead.fresh = dead.fresh.Add(-time.Hour)
	if err := dead.stillHeld(testCtx); err == nil || !strings.Contains(err.Error(), "lost") {
		t.Errorf("a broken lock was not found out: %v", err)
	}
	// The one whose lock was broken must not delete the one that took it.
	if err := dead.release(testCtx); err == nil {
		t.Error("releasing a broken lock claimed success")
	}
	if msg := fx.lockMessage(); !strings.HasPrefix(msg, "machine-2 ") {
		t.Fatalf("the late release deleted another's lock: %q", msg)
	}
	if err := fresh.release(testCtx); err != nil {
		t.Fatal(err)
	}
}

func TestLandLockIsRefreshedWhileHeld(t *testing.T) {
	fx := newLandFixture(t)
	var out bytes.Buffer
	// The clock moves a minute at each reading, so that a refresh writes another time (a commit's time is in seconds), and
	// the refresh is due when the test sends the tick and is waited for by what it signals, not by a time that a loaded
	// machine can exceed.
	k := fx.lock(fx.a, "machine-1", ticking(time.Minute), &out)
	tick, refreshed := make(chan time.Time), make(chan struct{})
	k.after = func(time.Duration) <-chan time.Time { return tick }
	k.refreshed = func() { refreshed <- struct{}{} }
	if err := k.acquire(testCtx); err != nil {
		t.Fatal(err)
	}
	taken := fx.git(fx.origin, "rev-parse", landLockRef)
	tick <- time.Time{}
	<-refreshed
	if fx.git(fx.origin, "rev-parse", landLockRef) == taken {
		t.Error("the lock was not refreshed")
	}
	if err := k.stillHeld(testCtx); err != nil {
		t.Error(err)
	}
	if err := k.release(testCtx); err != nil {
		t.Fatal(err)
	}
	if msg := fx.lockMessage(); msg != "" {
		t.Fatalf("the refreshed lock was not released: %q", msg)
	}
}

func TestLandingDryRunPushesNothingAndReleases(t *testing.T) {
	fx := newLandFixture(t)
	fx.branch("feature", "feature.txt", "feature\n")
	l, out := fx.landing(fx.a, landOptions{dryRun: true})
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if log := fx.mainLog(); len(log) != 1 {
		t.Errorf("a dry run pushed to main: %v", log)
	}
	if msg := fx.lockMessage(); msg != "" {
		t.Errorf("the lock is still held after a dry run: %q", msg)
	}
	if !strings.Contains(out.String(), "Landing:") || strings.Contains(out.String(), "Landed:") {
		t.Errorf("a dry run holds the lock and does not land:\n%s", out)
	}
}

func TestLandingSquashesToOneCommitWithTheFilesMessage(t *testing.T) {
	fx := newLandFixture(t)
	fx.branch("feature", "one.txt", "1\n")
	fx.commit(fx.a, "two.txt", "2\n", "A second commit")
	message := filepath.Join(t.TempDir(), "message.txt")
	if err := os.WriteFile(message, []byte("One commit for both\n\nCo-Authored-By: Someone <someone@example.invalid>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	l, out := fx.landing(fx.a, landOptions{squash: true, messageFile: message})
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	log := fx.mainLog()
	if len(log) != 2 || log[0] != "One commit for both" {
		t.Errorf("main is %v, want the base and one squashed commit", log)
	}
	if files := fx.git(fx.origin, "show", "--name-only", "--format=", "main"); !slices.Equal(strings.Fields(files), []string{"one.txt", "two.txt"}) {
		t.Errorf("the squashed commit has %q", files)
	}
	if msg := fx.lockMessage(); msg != "" {
		t.Errorf("the lock is still held: %q", msg)
	}
	for _, want := range []string{"Landing: One commit for both (feature) holds " + landLockRef, "Landed: One commit for both at ", "(gate 0.0 min, slowest none; tier none)"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the output lacks %q:\n%s", want, out)
		}
	}
}

func TestLandingWithoutTheLockWhenOriginRefusesIt(t *testing.T) {
	fx := newLandFixture(t)
	if err := os.MkdirAll(filepath.Join(fx.origin, "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	hook := "#!/bin/sh\nwhile read old new ref; do\n  if [ \"$ref\" = " + landLockRef + " ]; then echo 'no refs outside your own' >&2; exit 1; fi\ndone\n"
	if err := os.WriteFile(filepath.Join(fx.origin, "hooks", "pre-receive"), []byte(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	fx.branch("feature", "feature.txt", "feature\n")
	l, landOut := fx.landing(fx.a, landOptions{})
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, landOut)
	}
	if !strings.Contains(landOut.String(), "Landing WITHOUT the lock") || fx.mainLog()[0] != "The landing adds feature.txt" {
		t.Errorf("the landing did not go on without the lock:\n%s", landOut)
	}
}

func TestLandingReleasesTheLockWhenTheRebaseConflicts(t *testing.T) {
	fx := newLandFixture(t)
	fx.branch("feature", "base.txt", "the landing's text\n")
	fx.moveMain("base.txt", "main's text\n")
	before := fx.git(fx.a, "rev-parse", "HEAD")
	l, out := fx.landing(fx.a, landOptions{})
	err := l.run(testCtx)
	if err == nil || !strings.Contains(err.Error(), "conflicts in base.txt") {
		t.Fatalf("a conflict did not stop the landing with the file named: %v\n%s", err, out)
	}
	if msg := fx.lockMessage(); msg != "" {
		t.Errorf("the lock is still held: %q", msg)
	}
	if fx.git(fx.a, "rev-parse", "HEAD") != before || fx.git(fx.a, "status", "--porcelain") != "" {
		t.Error("the branch is not as it was before the rebase")
	}
	if log := fx.mainLog(); log[0] != "Main gains base.txt" {
		t.Errorf("main is %v: nothing is to be pushed", log)
	}
}

func TestLandingReleasesTheLockWhenAStepOfTheTierFails(t *testing.T) {
	fx := newLandFixture(t)
	fx.branch("feature", "feature.txt", "feature\n")
	fx.moveMain("other.txt", "other\n")
	l, out := fx.landing(fx.a, landOptions{})
	l.tiered = func(landTier) error { return errors.New("selftest failed") }
	err := l.run(testCtx)
	if err == nil || !strings.Contains(err.Error(), "tier i checks") || !strings.Contains(err.Error(), "selftest failed") {
		t.Fatalf("the failing step was not named: %v\n%s", err, out)
	}
	if msg := fx.lockMessage(); msg != "" {
		t.Errorf("the lock is still held: %q", msg)
	}
	if log := fx.mainLog(); log[0] != "Main gains other.txt" {
		t.Errorf("main is %v: a failing step pushed", log)
	}
}

func TestLandingTakesNoLockWhenTheGateOnTheBranchFails(t *testing.T) {
	fx := newLandFixture(t)
	fx.branch("feature", "feature.txt", "feature\n")
	l, _ := fx.landing(fx.a, landOptions{})
	l.focused = func() error { return errors.New("specs failed") }
	if err := l.run(testCtx); err == nil || !strings.Contains(err.Error(), "specs failed") {
		t.Fatalf("the failing gate did not stop the landing: %v", err)
	}
	if msg := fx.lockMessage(); msg != "" || len(fx.mainLog()) != 1 {
		t.Errorf("the lock %q or main %v moved without a gate that passed", msg, fx.mainLog())
	}
}

// noLock is the lock of a landing under test that has no other landing to wait for, for the tests of what a landing does once
// it holds the lock; the lock has tests of its own.
type noLock struct{}

func (noLock) acquire(context.Context) error   { return nil }
func (noLock) stillHeld(context.Context) error { return nil }
func (noLock) release(context.Context) error   { return nil }

// movingPush is the push of a landing that origin refuses because another session pushed to main since the landing's
// fetch, for the first refusals times: it makes that push (commit by fast-import, which costs git one command) and gives
// the refusal that git gives. The refusal is told from another by the fetch and the ancestry of the landing's own, which are
// git's. Then it pushes for real.
func movingPush(fx *landFixture, l *landing, refusals int32, pushes *atomic.Int32) func(context.Context) error {
	return func(ctx context.Context) error {
		if n := pushes.Add(1); n <= refusals {
			fx.moveMain("pushed-meanwhile-"+string(rune('a'+n))+".txt", "x\n")
			return errors.New("! [rejected] HEAD -> main (fetch first)")
		}
		_, err := l.git.run(ctx, "push", "--quiet", landRemote, "HEAD:main")
		return err
	}
}

// A session without the lock (the cloud agent) can push while a landing runs its checks: the refused push goes through the
// rebase and the checks once more, and a second refusal ends the landing.
func TestLandingRetriesThePushOnceWhenMainMoved(t *testing.T) {
	fx := newLandFixture(t)
	fx.branch("feature", "feature.txt", "feature\n")
	l, out := fx.landing(fx.a, landOptions{})
	var pushes, checks atomic.Int32
	l.pushTip = movingPush(fx, l, 1, &pushes)
	l.tiered = func(landTier) error { checks.Add(1); return nil }
	if err := l.rebaseAndPush(testCtx, noLock{}, "The landing adds feature.txt"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if pushes.Load() != 2 || checks.Load() != 1 {
		t.Errorf("%d pushes and %d runs of the checks, want the refused push, the rebase over what main gained, its checks and the second push", pushes.Load(), checks.Load())
	}
	if log := fx.mainLog(); !slices.Equal(log, []string{"The landing adds feature.txt", "Main gains pushed-meanwhile-b.txt", "The base"}) {
		t.Errorf("main is %v", log)
	}
	if !strings.Contains(out.String(), "Main moved before the push") || !strings.Contains(out.String(), "; tier i)") {
		t.Errorf("the retry is not said:\n%s", out)
	}
}

func TestLandingStopsWhenMainMovesAgainAfterTheRetry(t *testing.T) {
	fx := newLandFixture(t)
	fx.branch("feature", "feature.txt", "feature\n")
	l, out := fx.landing(fx.a, landOptions{})
	var pushes atomic.Int32
	l.pushTip = movingPush(fx, l, 2, &pushes)
	err := l.rebaseAndPush(testCtx, noLock{}, "The landing adds feature.txt")
	if err == nil || !strings.Contains(err.Error(), "main moved again after the retry") {
		t.Fatalf("a second refusal did not end the landing: %v\n%s", err, out)
	}
	if pushes.Load() != 2 || slices.Contains(fx.mainLog(), "The landing adds feature.txt") {
		t.Errorf("%d pushes, and main %v", pushes.Load(), fx.mainLog())
	}
}

// A refusal that is not for main having moved (a hook, a permission) is no reason to rebase again.
func TestLandingDoesNotRetryARefusalThatIsNotForMainMoving(t *testing.T) {
	fx := newLandFixture(t)
	fx.branch("feature", "feature.txt", "feature\n")
	l, out := fx.landing(fx.a, landOptions{})
	var pushes atomic.Int32
	l.pushTip = func(context.Context) error { pushes.Add(1); return errors.New("remote: protected branch") }
	if err := l.rebaseAndPush(testCtx, noLock{}, "The landing adds feature.txt"); err == nil || !strings.Contains(err.Error(), "protected branch") || strings.Contains(err.Error(), "moved") {
		t.Fatalf("the refusal was taken for main having moved, or lost: %v\n%s", err, out)
	}
	if pushes.Load() != 1 {
		t.Errorf("%d pushes, want the one that was refused", pushes.Load())
	}
}

func TestLandingTierIsChosenByWhatMainGained(t *testing.T) {
	fx := newLandFixture(t)
	fx.branch("feature", "feature.txt", "feature\n")
	fx.moveMain("self_x.txt", "x\n")
	l, out := fx.landing(fx.a, landOptions{})
	var tiers []landTier
	l.tiered = func(t landTier) error { tiers = append(tiers, t); return nil }
	if err := l.rebaseAndPush(testCtx, noLock{}, "The landing adds feature.txt"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !slices.Equal(tiers, []landTier{tierLibrary}) || !strings.Contains(out.String(), "tier i:") || !strings.Contains(out.String(), "; tier i)") {
		t.Errorf("tiers %v, output:\n%s", tiers, out)
	}
}

func TestClassifyLanding(t *testing.T) {
	for _, c := range []struct {
		name      string
		own, over []string
		want      landTier
	}{
		{"nothing in common", []string{"cmd/other/a.go"}, []string{"internal/x/y.go"}, tierLibrary},
		{"one side only in the compiler", []string{"self/check/a.maxon"}, []string{"internal/x/y.go"}, tierLibrary},
		{"documents", []string{"docs/a.md"}, []string{"docs/b.md"}, tierLibrary},
		{"both in the compiler", []string{"self/check/a.maxon"}, []string{"self/parse/b.maxon"}, tierCompiler},
		{"the runtime and the compiler", []string{"runtime/a.maxon"}, []string{"self/parse/b.maxon"}, tierCompiler},
		{"a common file", []string{"self/check/a.maxon", "tests/run/t.maxon"}, []string{"self/check/a.maxon"}, tierFull},
		{"a common file outside the compiler", []string{"tests/run/t.maxon"}, []string{"tests/run/t.maxon"}, tierFull},
		{"the library on the landing's side", []string{"stdlib/text/a.maxon"}, []string{"docs/b.md"}, tierFull},
		{"the library on main's side", []string{"docs/b.md"}, []string{"stdlib/text/a.maxon"}, tierFull},
		{"the converter", []string{"cmd/convert/main.go"}, []string{"docs/b.md"}, tierFull},
		{"the gate", []string{"docs/b.md"}, []string{"cmd/gate/main.go"}, tierFull},
		{"the README alone in common", []string{"README.md", "docs/a.md"}, []string{"README.md"}, tierLibrary},
		{"the skip table alone in common", []string{"self/driver/skips.tsv"}, []string{"self/driver/skips.tsv"}, tierCompiler},
		{"the skip table and its generated file", []string{"self/driver/skips.tsv", "self/driver/skips_gen.maxon"}, []string{"self/driver/skips.tsv", "self/driver/skips_gen.maxon", "docs/b.md"}, tierCompiler},
		{"a generated file of another table is a common file", []string{"self/diag/codes_gen.maxon"}, []string{"self/diag/codes_gen.maxon"}, tierFull},
		{"the skip table with another common file", []string{"self/driver/skips.tsv", "self/check/a.maxon"}, []string{"self/driver/skips.tsv", "self/check/a.maxon"}, tierFull},
	} {
		if got, why := classifyLanding(c.own, c.over); got != c.want || why == "" {
			t.Errorf("%s: tier %s (%q), want %s", c.name, got, why, c.want)
		}
	}
}

// Every name of a tier's steps is a step of the gate's lists, so that a renamed step cannot leave a tier running less.
func TestTierStepsNameStepsOfTheLists(t *testing.T) {
	for _, tier := range []landTier{tierLibrary, tierCompiler} {
		steps, err := tierSteps(testCandidates(false), tier)
		if err != nil || len(steps) != len(tierStepNames[tier]) {
			t.Errorf("tier %s: %d steps, %v", tier, len(steps), err)
		}
	}
	if _, err := tierSteps(testCandidates(false), tierFull); err == nil {
		t.Error("the full gate has no steps of a tier of its own")
	}
}

func TestParseLand(t *testing.T) {
	if _, err := parseLand([]string{"--squash"}); err == nil {
		t.Error("--squash without a message was accepted")
	}
	if _, err := parseLand([]string{"--message-file=m.txt"}); err == nil {
		t.Error("a message without --squash was accepted")
	}
	if _, err := parseLand([]string{"--who=two words"}); err == nil {
		t.Error("a name with a space was accepted: the lock's message could not be read back")
	}
	if _, err := parseLand([]string{"--wait=soon"}); err == nil {
		t.Error("a wait that is no duration was accepted")
	}
	stdlib := t.TempDir()
	o, err := parseLand([]string{"--who=cloud", "--wait=3m", "--gated", "--dry-run", "--maxon-stdlib=" + stdlib})
	if err != nil || o.who != "cloud" || o.wait != 3*time.Minute || !o.gated || !o.dryRun || o.maxonStdlib != stdlib {
		t.Errorf("%+v, %v", o, err)
	}
}

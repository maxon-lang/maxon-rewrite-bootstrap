package main

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// The landing's logic is tried on a fake of its git (landfake_test.go), with a clock the test moves and no wait for a time, so
// that each test costs no process and no file. That the real git commands do what the fake assumes is held by landgit_test.go.

var testCtx = context.Background()

const (
	featureFile    = "feature.txt"
	featureSubject = "The landing adds " + featureFile
	// tierLibraryName is how a landing's lines name the tier that a main which gained an unrelated file calls for.
	tierLibraryName = "tier i"
)

var testTiming = lockTiming{stale: landLockStale, refresh: time.Hour, poll: 10 * time.Millisecond, wait: 100 * time.Millisecond}

// elapsed is a timer that has ended, for a wait that a test does not sit through.
func elapsed(time.Duration) <-chan time.Time {
	ended := make(chan time.Time, 1)
	ended <- time.Time{}
	return ended
}

func newTestLock(repo *fakeRepo, who string, clock *fakeClock, out *bytes.Buffer) *landLock {
	return &landLock{git: repo, who: who, branch: "feature", timing: testTiming, now: clock.now, out: out}
}

// newTestLanding is a landing of the repository's branch, whose steps of the gate succeed.
func newTestLanding(repo *fakeRepo, o landOptions) (*landing, *bytes.Buffer) {
	out := &bytes.Buffer{}
	o.who, o.wait = "agent-a", 100*time.Millisecond
	if o.rounds == 0 {
		o.rounds = landRounds
	}
	return &landing{
		git: repo, out: out, opts: o, now: newClock(0).now, timing: testTiming,
		focused:    func() error { return nil },
		tiered:     func(landCheck) error { return nil },
		regenerate: func() error { return nil },
		gateTimes:  func() string { return "0.0 min, slowest none" },
	}, out
}

// newFeatureRepo is a repository with the branch of a landing: one commit that adds a file.
func newFeatureRepo() *fakeRepo {
	repo := newFakeRepo()
	repo.branchWith("feature", featureSubject, featureFile)
	return repo
}

func TestLandLockIsTakenAndReleased(t *testing.T) {
	repo := newFakeRepo()
	var out bytes.Buffer
	k := newTestLock(repo, "machine-1", newClock(0), &out)
	if err := k.acquire(testCtx); err != nil {
		t.Fatal(err)
	}
	if want := "machine-1 feature " + clockStart.Format(time.RFC3339); repo.lockText() != want {
		t.Fatalf("the lock's message is %q, want %q", repo.lockText(), want)
	}
	if err := k.release(testCtx); err != nil {
		t.Fatal(err)
	}
	if msg := repo.lockText(); msg != "" {
		t.Fatalf("the lock is still on origin after its release: %q", msg)
	}
	if err := k.release(testCtx); err != nil {
		t.Errorf("a second release is not a no-op: %v", err)
	}
}

func TestLandLockIsRefusedWhileHeld(t *testing.T) {
	repo := newFakeRepo()
	var out bytes.Buffer
	first := newTestLock(repo, "machine-1", newClock(0), &out)
	if err := first.acquire(testCtx); err != nil {
		t.Fatal(err)
	}
	// The clock runs fast, by the step at each reading, so that the wait ends after a poll.
	second := newTestLock(repo, "machine-2", newClock(30*time.Millisecond), &out)
	polls := 0
	second.after = func(d time.Duration) <-chan time.Time { polls++; return elapsed(d) }
	err := second.acquire(testCtx)
	if err == nil || !strings.Contains(err.Error(), "machine-1 feature") {
		t.Fatalf("a held lock was not refused, or not by naming its holder: %v", err)
	}
	if polls == 0 || !strings.Contains(out.String(), "Waiting for the lock held by \"machine-1 feature") {
		t.Errorf("the wait did not print the holder, or did not look again (%d polls):\n%s", polls, out.String())
	}
	if msg := repo.lockText(); !strings.HasPrefix(msg, "machine-1 ") {
		t.Errorf("the holder's lock is %q after the refusal", msg)
	}
	if err := first.release(testCtx); err != nil {
		t.Fatal(err)
	}
}

func TestLandLockIsBrokenWhenStale(t *testing.T) {
	repo := newFakeRepo()
	var out bytes.Buffer
	clock := newClock(0)
	dead := newTestLock(repo, "machine-1", clock, &out)
	if err := dead.acquire(testCtx); err != nil {
		t.Fatal(err)
	}
	clock.advance(landLockStale + time.Minute)
	fresh := newTestLock(repo, "machine-2", clock, &out)
	if err := fresh.acquire(testCtx); err != nil {
		t.Fatalf("a stale lock was not broken: %v", err)
	}
	if !strings.Contains(out.String(), "Broke the lock of \"machine-1 feature") {
		t.Errorf("the break did not say whose lock it was:\n%s", out.String())
	}
	if msg := repo.lockText(); !strings.HasPrefix(msg, "machine-2 ") {
		t.Fatalf("the lock is %q, want machine-2's", msg)
	}
	// A landing stopped for longer than the staleness asks origin whether the lock is still its own.
	if err := dead.stillHeld(testCtx); err == nil || !strings.Contains(err.Error(), "lost") {
		t.Errorf("a broken lock was not found out: %v", err)
	}
	// The one whose lock was broken must not delete the one that took it.
	if err := dead.release(testCtx); err == nil {
		t.Error("releasing a broken lock claimed success")
	}
	if msg := repo.lockText(); !strings.HasPrefix(msg, "machine-2 ") {
		t.Fatalf("the late release deleted another's lock: %q", msg)
	}
	if err := fresh.release(testCtx); err != nil {
		t.Fatal(err)
	}
}

func TestLandLockIsRefreshedWhileHeld(t *testing.T) {
	repo := newFakeRepo()
	var out bytes.Buffer
	// The clock moves a minute at each reading, so that a refresh writes another time, and the refresh is due when the test
	// sends the tick and is waited for by what it signals.
	k := newTestLock(repo, "machine-1", newClock(time.Minute), &out)
	tick, refreshed := make(chan time.Time), make(chan struct{})
	k.after = func(time.Duration) <-chan time.Time { return tick }
	k.refreshed = func() { refreshed <- struct{}{} }
	if err := k.acquire(testCtx); err != nil {
		t.Fatal(err)
	}
	taken := repo.lockText()
	tick <- time.Time{}
	<-refreshed
	if repo.lockText() == taken {
		t.Error("the lock was not refreshed")
	}
	if err := k.stillHeld(testCtx); err != nil {
		t.Error(err)
	}
	if err := k.release(testCtx); err != nil {
		t.Fatal(err)
	}
	if msg := repo.lockText(); msg != "" {
		t.Fatalf("the refreshed lock was not released: %q", msg)
	}
}

// A refresh that origin refuses (the lock was broken meanwhile) is the landing's to learn before it pushes.
func TestLandLockLostInARefreshIsFoundOut(t *testing.T) {
	repo := newFakeRepo()
	var out bytes.Buffer
	k := newTestLock(repo, "machine-1", newClock(time.Minute), &out)
	tick, refreshed := make(chan time.Time), make(chan struct{})
	k.after = func(time.Duration) <-chan time.Time { return tick }
	k.refreshed = func() { refreshed <- struct{}{} }
	if err := k.acquire(testCtx); err != nil {
		t.Fatal(err)
	}
	held, err := repo.lockRef(testCtx)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.deleteLock(testCtx, held); err != nil {
		t.Fatal(err)
	}
	tick <- time.Time{}
	<-refreshed
	if err := k.stillHeld(testCtx); err == nil || !strings.Contains(err.Error(), "the lock was lost") {
		t.Errorf("a lock that a refresh found broken was still held: %v", err)
	}
	if !strings.Contains(out.String(), "The lock could not be refreshed") {
		t.Errorf("the failed refresh was not said:\n%s", out.String())
	}
	k.release(testCtx)
}

func TestLandingDryRunPushesNothingAndReleases(t *testing.T) {
	repo := newFeatureRepo()
	l, out := newTestLanding(repo, landOptions{dryRun: true})
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if log := repo.mainSubjects(); len(log) != 1 || repo.pushes.Load() != 0 {
		t.Errorf("a dry run pushed to main: %v", log)
	}
	if msg := repo.lockText(); msg != "" {
		t.Errorf("the lock is still held after a dry run: %q", msg)
	}
	if !strings.Contains(out.String(), "Landing:") || strings.Contains(out.String(), "Landed:") {
		t.Errorf("a dry run holds the lock and does not land:\n%s", out)
	}
}

func TestLandingSquashesToOneCommitWithTheFilesMessage(t *testing.T) {
	repo := newFeatureRepo()
	repo.commit("A second commit", "two.txt")
	const message = "message.txt"
	repo.messages[message] = "One commit for both\n\nCo-Authored-By: Someone <someone@example.invalid>\n"
	l, out := newTestLanding(repo, landOptions{squash: true, messageFile: message})
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if log := repo.mainSubjects(); len(log) != 2 || log[0] != "One commit for both" {
		t.Errorf("main is %v, want the base and one squashed commit", log)
	}
	if files := repo.mainTip().paths; !slices.Equal(files, []string{featureFile, "two.txt"}) {
		t.Errorf("the squashed commit has %q", files)
	}
	if msg := repo.lockText(); msg != "" {
		t.Errorf("the lock is still held: %q", msg)
	}
	for _, want := range []string{"Landing: One commit for both (feature) holds " + landLockRef, "Landed: One commit for both at ", "(gate 0.0 min, slowest none; tier none)"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the output lacks %q:\n%s", want, out)
		}
	}
}

func TestLandingWithoutTheLockWhenOriginRefusesIt(t *testing.T) {
	repo := newFeatureRepo()
	repo.lockRefused = errors.New("remote: no refs outside your own")
	l, out := newTestLanding(repo, landOptions{})
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out.String(), "Landing WITHOUT the lock") || repo.mainSubjects()[0] != featureSubject {
		t.Errorf("the landing did not go on without the lock:\n%s", out)
	}
}

func TestLandingReleasesTheLockWhenTheRebaseConflicts(t *testing.T) {
	repo := newFakeRepo()
	repo.conflicts = []string{"base.txt"}
	repo.branchWith("feature", featureSubject, "base.txt")
	repo.advanceMain("Main gains base.txt", "base.txt")
	before := repo.headID()
	l, out := newTestLanding(repo, landOptions{})
	err := l.run(testCtx)
	if err == nil || !strings.Contains(err.Error(), "conflicts in base.txt") {
		t.Fatalf("a conflict did not stop the landing with the file named: %v\n%s", err, out)
	}
	if msg := repo.lockText(); msg != "" {
		t.Errorf("the lock is still held: %q", msg)
	}
	if repo.headID() != before {
		t.Error("the branch is not as it was before the rebase")
	}
	if log := repo.mainSubjects(); log[0] != "Main gains base.txt" || repo.pushes.Load() != 0 {
		t.Errorf("main is %v: nothing is to be pushed", log)
	}
}

func TestLandingReleasesTheLockWhenAStepOfTheTierFails(t *testing.T) {
	repo := newFeatureRepo()
	repo.advanceMain("Main gains other.txt", "other.txt")
	l, out := newTestLanding(repo, landOptions{})
	l.tiered = func(landCheck) error { return errors.New("selftest failed") }
	err := l.run(testCtx)
	if err == nil || !strings.Contains(err.Error(), "tier i checks") || !strings.Contains(err.Error(), "selftest failed") {
		t.Fatalf("the failing step was not named: %v\n%s", err, out)
	}
	if msg := repo.lockText(); msg != "" {
		t.Errorf("the lock is still held: %q", msg)
	}
	if log := repo.mainSubjects(); log[0] != "Main gains other.txt" {
		t.Errorf("main is %v: a failing step pushed", log)
	}
}

func TestLandingTakesNoLockWhenTheGateOnTheBranchFails(t *testing.T) {
	repo := newFeatureRepo()
	l, _ := newTestLanding(repo, landOptions{})
	l.focused = func() error { return errors.New("specs failed") }
	if err := l.run(testCtx); err == nil || !strings.Contains(err.Error(), "specs failed") {
		t.Fatalf("the failing gate did not stop the landing: %v", err)
	}
	if repo.lockPushes.Load() != 0 || len(repo.mainSubjects()) != 1 {
		t.Errorf("the lock was taken (%d pushes) or main %v moved without a gate that passed", repo.lockPushes.Load(), repo.mainSubjects())
	}
}

func TestLandingGatedByTheCallerRunsNoGateBeforeTheLock(t *testing.T) {
	repo := newFeatureRepo()
	l, out := newTestLanding(repo, landOptions{gated: true})
	l.focused = func() error { return errors.New("the gate ran again") }
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out.String(), "The focused gate is not run again") {
		t.Errorf("the output does not say that the gate was not run:\n%s", out)
	}
}

// A step of the gate that writes a tracked file that no generator writes leaves it for the landing to commit, which a landing
// refuses before it takes the lock (one that a generator writes is amended into the tip: landregenerated_test.go).
func TestLandingStopsWhenTheGateLeavesATrackedFileChanged(t *testing.T) {
	repo := newFeatureRepo()
	l, _ := newTestLanding(repo, landOptions{})
	l.focused = func() error { repo.dirty = " M specs/README.md"; return nil }
	err := l.run(testCtx)
	if err == nil || !strings.Contains(err.Error(), "the focused gate left tracked files") || !strings.Contains(err.Error(), "specs/README.md") {
		t.Fatalf("a changed tracked file did not stop the landing: %v", err)
	}
	if repo.lockPushes.Load() != 0 {
		t.Error("the lock was taken after the gate left the checkout changed")
	}
}

func TestLandingStopsWhenTheBranchHasNothingMainLacks(t *testing.T) {
	l, _ := newTestLanding(newFakeRepo(), landOptions{})
	if err := l.run(testCtx); err == nil || !strings.Contains(err.Error(), "no commit that "+landMain+" lacks") {
		t.Fatalf("a branch with nothing to land was not refused: %v", err)
	}
}

// lostLock is the lock of a landing that another broke as stale.
type lostLock struct{}

func (lostLock) acquire(context.Context) error   { return nil }
func (lostLock) stillHeld(context.Context) error { return errors.New("the lock was lost") }
func (lostLock) release(context.Context) error   { return nil }

func TestLandingDoesNotPushWithALostLock(t *testing.T) {
	for _, rounds := range []int{1, landRounds} {
		repo := newFeatureRepo()
		l, _ := newTestLanding(repo, landOptions{rounds: rounds})
		l.newLock = func() landLocker { return lostLock{} }
		if err := l.run(testCtx); err == nil || !strings.Contains(err.Error(), "before the push") {
			t.Fatalf("%d rounds: a lost lock did not stop the landing: %v", rounds, err)
		}
		if repo.pushes.Load() != 0 {
			t.Errorf("%d rounds: a landing pushed without its lock", rounds)
		}
	}
}

// movesMainOnPushes makes the first pushes of a landing fail by another machine's push to main, as a session without the lock
// (the cloud agent) does while a landing runs its checks.
func movesMainOnPushes(repo *fakeRepo, refusals int) {
	repo.onPushMain = func(n int) {
		if n <= refusals {
			repo.advanceMain("Main gains pushed-meanwhile-"+string(rune('a'+n))+".txt", "pushed-meanwhile.txt")
		}
	}
}

// The push that main refuses ends the round, and the next one goes through the rebase and the checks once more, with the lock
// held; the last round's refusal is tried once more, and a second one ends the landing.
func TestLandingRetriesThePushWhenMainMoved(t *testing.T) {
	repo := newFeatureRepo()
	movesMainOnPushes(repo, 1)
	l, out := newTestLanding(repo, landOptions{})
	var checks int
	l.tiered = func(landCheck) error { checks++; return nil }
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if repo.pushes.Load() != 2 || checks != 1 {
		t.Errorf("%d pushes and %d runs of the checks, want the refused push, the next round's rebase over what main gained, its checks and the second push", repo.pushes.Load(), checks)
	}
	if log := repo.mainSubjects(); !slices.Equal(log, []string{featureSubject, "Main gains pushed-meanwhile-b.txt", "The base"}) {
		t.Errorf("main is %v", log)
	}
	if !strings.Contains(out.String(), "Main moved before the push") || !strings.Contains(out.String(), "; "+tierLibraryName+")") {
		t.Errorf("the retry is not said:\n%s", out)
	}
	if msg := repo.lockText(); msg != "" {
		t.Errorf("the lock is still held: %q", msg)
	}
}

func TestLandingStopsWhenMainMovesAgainAfterTheRetry(t *testing.T) {
	repo := newFeatureRepo()
	// The refusal of the first round, and the two of the last.
	movesMainOnPushes(repo, 3)
	l, out := newTestLanding(repo, landOptions{rounds: 2})
	err := l.run(testCtx)
	if err == nil || !strings.Contains(err.Error(), "main moved again after the retry") {
		t.Fatalf("a second refusal did not end the landing: %v\n%s", err, out)
	}
	if repo.pushes.Load() != 3 || slices.Contains(repo.mainSubjects(), featureSubject) {
		t.Errorf("%d pushes, and main %v", repo.pushes.Load(), repo.mainSubjects())
	}
	if msg := repo.lockText(); msg != "" {
		t.Errorf("the lock is still held: %q", msg)
	}
}

// A refusal that is not for main having moved (a hook, a permission) is no reason to rebase again.
func TestLandingDoesNotRetryARefusalThatIsNotForMainMoving(t *testing.T) {
	repo := newFeatureRepo()
	repo.pushMainErr = errors.New("remote: protected branch")
	l, out := newTestLanding(repo, landOptions{})
	if err := l.run(testCtx); err == nil || !strings.Contains(err.Error(), "protected branch") || strings.Contains(err.Error(), "moved") {
		t.Fatalf("the refusal was taken for main having moved, or lost: %v\n%s", err, out)
	}
	if repo.pushes.Load() != 1 {
		t.Errorf("%d pushes, want the one that was refused", repo.pushes.Load())
	}
}

func TestLandingTierIsChosenByWhatMainGained(t *testing.T) {
	repo := newFeatureRepo()
	repo.advanceMain("Main gains self_x.txt", "self_x.txt")
	l, out := newTestLanding(repo, landOptions{})
	var tiers []landTier
	l.tiered = func(c landCheck) error { tiers = append(tiers, c.tier); return nil }
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !slices.Equal(tiers, []landTier{tierLibrary}) || !strings.Contains(out.String(), tierLibraryName+":") || !strings.Contains(out.String(), "; "+tierLibraryName+")") {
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
		{"main gained only rows of the self compile times", []string{"self/check/a.maxon"}, []string{selfTimesPath}, tierNone},
		{"the rows of both sides are no file in common", []string{selfTimesPath, "docs/a.md"}, []string{selfTimesPath, "internal/x/y.go"}, tierLibrary},
		{"the landing's rows and main's compiler", []string{selfTimesPath, "self/check/a.maxon"}, []string{selfTimesPath, "self/parse/b.maxon"}, tierCompiler},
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
		{"the skip table alone in common", []string{"self/driver/skips.tsv"}, []string{"self/driver/skips.tsv"}, tierRegenerated},
		{"the skip table and its generated file", []string{"self/driver/skips.tsv", "self/driver/skips_gen.maxon"}, []string{"self/driver/skips.tsv", "self/driver/skips_gen.maxon", "docs/b.md"}, tierRegenerated},
		{"a generated file of another table", []string{"self/diag/codes_gen.maxon"}, []string{"self/diag/codes_gen.maxon"}, tierRegenerated},
		{"the list of passes and the spec files", []string{"specs/passed.txt", "specs/abs.md", "docs/a.md"}, []string{"specs/passed.txt", "specs/abs.md"}, tierRegenerated},
		{"a generated file on one side only", []string{"self/driver/skips_gen.maxon"}, []string{"docs/b.md"}, tierLibrary},
		{"the specs' README is written by hand", []string{"specs/README.md"}, []string{"specs/README.md"}, tierFull},
		{"the pin of the specs is written by hand", []string{"specs/SOURCE"}, []string{"specs/SOURCE"}, tierFull},
		{"a generator's input is written by hand", []string{"self/diag/codes.tsv", "self/diag/codes_gen.maxon"}, []string{"self/diag/codes.tsv", "self/diag/codes_gen.maxon"}, tierFull},
		{"the skip table with another common file", []string{"self/driver/skips.tsv", "self/check/a.maxon"}, []string{"self/driver/skips.tsv", "self/check/a.maxon"}, tierFull},
		{"generated files in common and the library on main's side", []string{"specs/passed.txt"}, []string{"specs/passed.txt", "stdlib/text/a.maxon"}, tierFull},
		{"generated files in common and the converter on the landing's side", []string{"specs/passed.txt", "cmd/convert/convert.go"}, []string{"specs/passed.txt"}, tierFull},
	} {
		if got, why := classifyLanding(c.own, c.over, false); got != c.want || why == "" {
			t.Errorf("%s: tier %s (%q), want %s", c.name, got, why, c.want)
		}
	}
}

// After a recheck passed, the commits that main gained since are what is classified: the landing's files count for the files in
// common and for what is compiled together, and a landing that changes the library, the converter or the gate is no reason for
// the full gate against commits that came after its own passed.
func TestClassifyLandingAfterACheckedRecheck(t *testing.T) {
	for _, c := range []struct {
		name      string
		own, over []string
		first     landTier
		checked   landTier
	}{
		{"the library on the landing's side", []string{"stdlib/text/a.maxon"}, []string{"docs/b.md"}, tierFull, tierLibrary},
		{"the gate on the landing's side", []string{"cmd/gate/land.go", "docs/a.md"}, []string{"internal/x/y.go"}, tierFull, tierLibrary},
		{"the converter on the landing's side", []string{"cmd/convert/main.go"}, []string{"docs/b.md"}, tierFull, tierLibrary},
		{"the library on main's side", []string{"docs/b.md"}, []string{"stdlib/text/a.maxon"}, tierFull, tierFull},
		{"the converter on main's side", []string{"docs/b.md"}, []string{"cmd/convert/main.go"}, tierFull, tierFull},
		{"a hand-written file in common", []string{"stdlib/text/a.maxon", "tests/run/t.maxon"}, []string{"tests/run/t.maxon"}, tierFull, tierFull},
		{"the library on both sides", []string{"stdlib/text/a.maxon"}, []string{"stdlib/text/a.maxon"}, tierFull, tierFull},
		{"a generated file in common", []string{"stdlib/text/a.maxon", "specs/passed.txt"}, []string{"specs/passed.txt"}, tierFull, tierRegenerated},
		{"the landing's library and main's compiler", []string{"stdlib/text/a.maxon"}, []string{"self/parse/b.maxon"}, tierFull, tierCompiler},
		{"both in the compiler", []string{"self/check/a.maxon"}, []string{"self/parse/b.maxon"}, tierCompiler, tierCompiler},
		{"nothing in common", []string{"self/check/a.maxon", "cmd/gate/land.go"}, []string{"docs/b.md"}, tierFull, tierLibrary},
	} {
		if got, why := classifyLanding(c.own, c.over, false); got != c.first || why == "" {
			t.Errorf("%s: the first classification is tier %s (%q), want %s", c.name, got, why, c.first)
		}
		if got, why := classifyLanding(c.own, c.over, true); got != c.checked || why == "" {
			t.Errorf("%s: after a passed recheck tier %s (%q), want %s", c.name, got, why, c.checked)
		}
	}
}

// Every name of a tier's steps is a step of the gate's lists, so that a renamed step cannot leave a tier running less.
func TestTierStepsNameStepsOfTheLists(t *testing.T) {
	for _, tier := range []landTier{tierLibrary, tierCompiler, tierRegenerated} {
		steps, err := tierSteps(testCandidates(false), landCheck{tier: tier, changed: []string{specsPassedPath}})
		if err != nil || len(steps) != len(tierStepNames[tier]) {
			t.Errorf("tier %s: %d steps, %v", tier, len(steps), err)
		}
	}
	if _, err := tierSteps(testCandidates(false), landCheck{tier: tierFull}); err == nil {
		t.Error("the full gate has no steps of a tier of its own")
	}
}

// The regeneration of specs/ is a step of the regenerating tier when what changed calls for it, run just before the spec step
// that requires the listed passes, which is a step of it always.
func TestRegeneratingTierRegeneratesSpecsWhenTheirInputsChanged(t *testing.T) {
	names := func(changed ...string) []string {
		steps, err := tierSteps(testCandidates(false), landCheck{tier: tierRegenerated, changed: changed})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, s := range steps {
			got = append(got, s.name)
		}
		return got
	}
	for _, changed := range [][]string{{"specs/passed.txt"}, {"self/driver/skips.tsv"}, {"specs/abs.md", "docs/a.md"}} {
		got := names(changed...)
		if at := slices.Index(got, specsRegenerates); at < 0 || at+1 >= len(got) || got[at+1] != "specs" {
			t.Errorf("a change of %v chose %v, want the regeneration of specs/ and then the spec step", changed, got)
		}
	}
	if got := names("self/diag/codes_gen.maxon"); slices.Contains(got, specsRegenerates) || !slices.Contains(got, "specs") {
		t.Errorf("a generated table alone chose %v, want the spec step and no regeneration of specs/", got)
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
	o, err := parseLand([]string{"--who=cloud", "--wait=3m", "--gated", "--dry-run", "--rounds=5", "--maxon-stdlib=" + stdlib})
	if err != nil || o.who != "cloud" || o.wait != 3*time.Minute || !o.gated || !o.dryRun || o.rounds != 5 || o.maxonStdlib != stdlib {
		t.Errorf("%+v, %v", o, err)
	}
	// Two rounds check without the lock and the third holds it: the README and the land skill say so.
	const defaultRounds = 3
	if o, err := parseLand(nil); err != nil || o.rounds != defaultRounds || landRounds != defaultRounds {
		t.Errorf("the default rounds are %d (%v), landRounds is %d, want %d", o.rounds, err, landRounds, defaultRounds)
	}
	for _, bad := range []string{"--rounds=0", "--rounds=many", "--rounds=-1"} {
		if _, err := parseLand([]string{bad}); err == nil {
			t.Errorf("%s was accepted: a landing has a last round at least", bad)
		}
	}
}

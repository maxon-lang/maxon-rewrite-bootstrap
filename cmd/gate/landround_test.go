package main

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// The rounds of a landing (land.go) and the tiers that regenerate (landtier.go, landregen.go), tried on the fake of git and with
// steps that only note when they ran and whether the landing lock was held then.

const (
	withLock    = " (lock)"
	withoutLock = " (no lock)"
	// stdlibFile is a file of the library, which a main that gained it calls for the full gate by.
	stdlibFile = "stdlib/text/gained.maxon"
	otherFile  = "other.txt"
)

// roundScript records the steps of a landing in the order they ran, each with whether the lock was held, and lets a test hook
// into them.
type roundScript struct {
	repo *fakeRepo
	log  []string
}

func (s *roundScript) note(step string) {
	if s.repo.lockText() != "" {
		step += withLock
	} else {
		step += withoutLock
	}
	s.log = append(s.log, step)
}

// scripted is a landing whose steps note themselves: tiered as "tier <t>", the full gate as "full gate" (the branch's own gate is
// given as run, so it is no step), regenerate as "regenerate" and the push as "push". onTier runs when a tier's checks start,
// with how many have started, and may fail them.
func scripted(repo *fakeRepo, o landOptions, onTier func(n int, check landCheck) error) (*landing, *roundScript, *bytes.Buffer) {
	l, out := newTestLanding(repo, o)
	s := &roundScript{repo: repo}
	var tiers int
	l.tiered = func(check landCheck) error {
		tiers++
		s.note("tier " + check.tier.String())
		if onTier != nil {
			return onTier(tiers, check)
		}
		return nil
	}
	l.focused = func() error { s.note("full gate"); return nil }
	l.regenerate = func() error { s.note("regenerate"); return nil }
	repo.onPushMain = func(int) { s.note("push") }
	return l, s, out
}

func TestOptimisticRoundPushesWithTheLockHeldForThePushAlone(t *testing.T) {
	repo := newFeatureRepo()
	repo.advanceMain("Main gains "+otherFile, otherFile)
	l, script, out := scripted(repo, landOptions{gated: true}, nil)
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := []string{"tier i" + withoutLock, "push" + withLock}; !slices.Equal(script.log, want) {
		t.Errorf("the steps ran as %v, want %v", script.log, want)
	}
	if log := repo.mainSubjects(); !slices.Equal(log, []string{featureSubject, "Main gains " + otherFile, "The base"}) {
		t.Errorf("main is %v", log)
	}
	if strings.Contains(out.String(), "Round 2") || !strings.Contains(out.String(), "Round 1 of 3: tier i;") || !strings.Contains(out.String(), "; pushed") {
		t.Errorf("the landing was not one round:\n%s", out)
	}
	if msg := repo.lockText(); msg != "" {
		t.Errorf("the lock is still held: %q", msg)
	}
}

func TestOptimisticRoundPushesAfterAMainThatDidNotMove(t *testing.T) {
	repo := newFeatureRepo()
	l, script, out := scripted(repo, landOptions{gated: true}, nil)
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := []string{"push" + withLock}; !slices.Equal(script.log, want) {
		t.Errorf("the steps ran as %v, want only the push, under the lock", script.log)
	}
}

// Each round says its tier, how long its checks took without the lock and under it, and how long it held the lock.
func TestRoundsReportTheirTiersAndTimes(t *testing.T) {
	repo := newFeatureRepo()
	repo.advanceMain("Main gains "+otherFile, otherFile)
	clock := newClock(0)
	l, _, out := scripted(repo, landOptions{gated: true}, func(int, landCheck) error { clock.advance(3 * time.Minute); return nil })
	l.now = clock.now
	repo.onPushMain = func(int) { clock.advance(2 * time.Second) }
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	const want = "Round 1 of 3: tier i; recheck 3m0s without the lock and 0s under it; lock held 2s; pushed"
	if !strings.Contains(out.String(), want) {
		t.Errorf("the round's line is not %q:\n%s", want, out)
	}
	const total = "Landing time: 3m2s working, 0s waiting for this machine's lock, 0s waiting for the landing lock, from start to push 3m2s\nLanded: "
	if !strings.Contains(out.String(), total) {
		t.Errorf("the landing's times are not %q before the Landed line:\n%s", total, out)
	}
}

// The time waiting for the lock is counted apart from the time holding it.
func TestLandingTimeCountsTheWaitForTheLock(t *testing.T) {
	repo := newFeatureRepo()
	clock := newClock(0)
	holder := newTestLock(repo, "machine-2", clock, &bytes.Buffer{})
	if err := holder.acquire(testCtx); err != nil {
		t.Fatal(err)
	}
	l, _, out := scripted(repo, landOptions{gated: true}, nil)
	l.now = clock.now
	polls := 0
	// The other landing lets go after the second look, and each look is a minute on the clock. The refresh's timer never ends.
	l.newLock = func() landLocker {
		k := l.ownLock()
		k.after = func(d time.Duration) <-chan time.Time {
			if d != testTiming.poll {
				return make(chan time.Time)
			}
			if polls++; polls == 2 {
				holder.release(testCtx)
			}
			clock.advance(time.Minute)
			return elapsed(d)
		}
		k.timing.wait = time.Hour
		return k
	}
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := "Landing time: 0s working, 0s waiting for this machine's lock, 2m0s waiting for the landing lock, from start to push 2m0s"; !strings.Contains(out.String(), want) {
		t.Errorf("the wait is not counted (%q):\n%s", want, out)
	}
}

// A main that moved by a change of tier i while the checks ran is checked under the lock and pushed, with no other round.
func TestMainMovedByATierIChangeIsCheckedUnderTheLock(t *testing.T) {
	repo := newFeatureRepo()
	repo.advanceMain("Main gains "+otherFile, otherFile)
	l, script, out := scripted(repo, landOptions{gated: true}, func(n int, _ landCheck) error {
		if n == 1 {
			repo.advanceMain("Main gains another.txt", "another.txt")
		}
		return nil
	})
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := []string{"tier i" + withoutLock, "tier i" + withLock, "push" + withLock}; !slices.Equal(script.log, want) {
		t.Errorf("the steps ran as %v, want %v", script.log, want)
	}
	if log := repo.mainSubjects(); log[0] != featureSubject || !slices.Contains(log, "Main gains another.txt") {
		t.Errorf("main is %v", log)
	}
	if strings.Contains(out.String(), "Round 2") || !strings.Contains(out.String(), "Main moved while the checks ran without the lock") {
		t.Errorf("the second move was not handled in the round:\n%s", out)
	}
}

// A main that moved by more than tier i ends the round: the lock is let go, and the next round, the last, holds it through its
// checks.
func TestMainMovedByABiggerChangeStartsAnotherRound(t *testing.T) {
	repo := newFeatureRepo()
	repo.advanceMain("Main gains "+otherFile, otherFile)
	l, script, out := scripted(repo, landOptions{gated: true, rounds: 2}, func(n int, _ landCheck) error {
		if n == 1 {
			repo.advanceMain("Main gains the library", stdlibFile)
		}
		return nil
	})
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := []string{"tier i" + withoutLock, "full gate" + withLock, "push" + withLock}; !slices.Equal(script.log, want) {
		t.Errorf("the steps ran as %v, want %v", script.log, want)
	}
	if got := repo.lockPushes.Load(); got != 2 {
		t.Errorf("%d pushes of the lock, want it taken and let go in the first round, taken and let go in the second", got)
	}
	for _, want := range []string{"Round 1 of 2: tier i;", "another round", "Round 2 of 2: tier iii;", "; pushed"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the output lacks %q:\n%s", want, out)
		}
	}
	if log := repo.mainSubjects(); log[0] != featureSubject || log[1] != "Main gains the library" {
		t.Errorf("main is %v", log)
	}
}

// The undone rebase of a round that was left must not let the next one skip what it owed: the next round rebases over every
// commit that main gained since the checks.
func TestARoundLeftForABiggerChangeChecksItInTheNextRound(t *testing.T) {
	repo := newFeatureRepo()
	repo.advanceMain("Main gains "+otherFile, otherFile)
	l, script, out := scripted(repo, landOptions{gated: true}, func(n int, _ landCheck) error {
		if n == 1 {
			repo.advanceMain("Main gains the library", stdlibFile)
		}
		return nil
	})
	l.focused = func() error {
		script.note("full gate")
		if !slices.Contains(repo.pathsSince(repo.mergeBaseLocked(), landHead), featureFile) {
			t.Error("the full gate ran on a tip without the landing's commit")
		}
		if repo.tracking != repo.origin[fakeMainRef] || !slices.Contains(repo.chain(repo.head), repo.origin[fakeMainRef]) {
			t.Error("the full gate ran on a tip that is not rebased over the main that gained the library")
		}
		return nil
	}
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestLastRoundHoldsTheLockThroughItsChecks(t *testing.T) {
	repo := newFeatureRepo()
	repo.advanceMain("Main gains "+otherFile, otherFile)
	l, script, out := scripted(repo, landOptions{gated: true, rounds: 1}, nil)
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := []string{"tier i" + withLock, "push" + withLock}; !slices.Equal(script.log, want) {
		t.Errorf("the steps ran as %v, want the checks under the lock", script.log)
	}
	if !strings.Contains(out.String(), "Round 1 of 1: tier i; recheck 0s without the lock and 0s under it;") {
		t.Errorf("the round's line is not there:\n%s", out)
	}
}

func TestMoreRoundsCheckWithoutTheLockUntilTheLast(t *testing.T) {
	repo := newFeatureRepo()
	repo.advanceMain("Main gains "+otherFile, otherFile)
	l, script, out := scripted(repo, landOptions{gated: true, rounds: 3}, func(n int, _ landCheck) error {
		if n == 1 {
			repo.advanceMain("Main gains the library again", stdlibFile)
		}
		return nil
	})
	var gateRuns int
	l.focused = func() error {
		script.note("full gate")
		if gateRuns++; gateRuns == 1 {
			repo.advanceMain("Main gains the library once more", stdlibFile)
		}
		return nil
	}
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{"Round 1 of 3:", "Round 2 of 3:", "Round 3 of 3:"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the output lacks %q:\n%s", want, out)
		}
	}
	// The second round's full gate runs without the lock, and the third's under it.
	var gates []string
	for _, step := range script.log {
		if strings.HasPrefix(step, "full gate") {
			gates = append(gates, step)
		}
	}
	if want := []string{"full gate" + withoutLock, "full gate" + withLock}; !slices.Equal(gates, want) {
		t.Errorf("the full gates ran as %v, want %v: %v", gates, want, script.log)
	}
}

// A landing that changes the library is the full gate against the main it was rebased onto first, and after that gate passed only
// what main gained since is classified: a commit that changes nothing of the library or the compiler is tier i, which the lock is
// held for, where it used to be tier iii for the landing's own library files and another round.
func TestAfterAPassedFullGateMainsNewCommitsAreClassifiedAlone(t *testing.T) {
	repo := newFakeRepo()
	repo.branchWith("feature", featureSubject, "stdlib/text/landing.maxon")
	repo.advanceMain("Main gains "+otherFile, otherFile)
	l, script, out := scripted(repo, landOptions{gated: true}, nil)
	var gates int
	l.focused = func() error {
		script.note("full gate")
		if gates++; gates == 1 {
			repo.advanceMain("Main gains another.txt", "another.txt")
		}
		return nil
	}
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := []string{"full gate" + withoutLock, "tier i" + withLock, "push" + withLock}; !slices.Equal(script.log, want) {
		t.Errorf("the steps ran as %v, want %v\n%s", script.log, want, out)
	}
	if strings.Contains(out.String(), "Round 2") || !strings.Contains(out.String(), "Round 1 of 3: tier iii;") {
		t.Errorf("the landing was not one round of the full gate:\n%s", out)
	}
}

// A round after a recheck that passed classifies the commits that main gained since that recheck's main, not those since the
// branch's base: what the checks are given of main's side is those commits' files alone, and the landing's own.
func TestALaterRoundClassifiesOnlyTheCommitsGainedSinceTheRecheck(t *testing.T) {
	const landingFile, firstGain, secondGain = "self/check/landing.maxon", "docs/first.md", "self/parse/second.maxon"
	repo := newFakeRepo()
	repo.branchWith("feature", featureSubject, landingFile)
	repo.advanceMain("Main gains the first", firstGain)
	var checks []landCheck
	l, script, out := scripted(repo, landOptions{gated: true}, func(n int, check landCheck) error {
		checks = append(checks, check)
		if n == 1 {
			// Both sides change the compiler: more than the lock is held for, so that the next round checks it without.
			repo.advanceMain("Main gains the second", secondGain)
		}
		return nil
	})
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := []string{"tier i" + withoutLock, "tier ii" + withoutLock, "push" + withLock}; !slices.Equal(script.log, want) {
		t.Fatalf("the steps ran as %v, want %v\n%s", script.log, want, out)
	}
	if len(checks) != 2 || !slices.Equal(checks[0].changed, []string{landingFile, firstGain}) {
		t.Fatalf("the first round's checks were given %+v, want the landing's file and the first commit's", checks)
	}
	if want := []string{landingFile, secondGain}; !slices.Equal(checks[1].changed, want) {
		t.Errorf("the second round's checks were given %v, want the landing's file and the commit gained since, %v", checks[1].changed, want)
	}
	if !strings.Contains(out.String(), "Rebased onto origin/main, over 1 changed files of main; tier ii:") {
		t.Errorf("the second round did not classify the one commit gained since:\n%s", out)
	}
}

// What the landing shares with a commit that came after a recheck passed still makes the full gate, as it does against the commits
// of the first round.
func TestACommitGainedLaterThatSharesAHandWrittenFileIsTierIII(t *testing.T) {
	const shared = "tests/run/shared.maxon"
	repo := newFakeRepo()
	repo.branchWith("feature", featureSubject, "stdlib/text/landing.maxon", shared)
	repo.advanceMain("Main gains "+otherFile, otherFile)
	l, script, out := scripted(repo, landOptions{gated: true}, nil)
	var gates int
	l.focused = func() error {
		script.note("full gate")
		if gates++; gates == 1 {
			repo.advanceMain("Main gains the shared file", shared)
		}
		return nil
	}
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := []string{"full gate" + withoutLock, "full gate" + withoutLock, "push" + withLock}; !slices.Equal(script.log, want) {
		t.Errorf("the steps ran as %v, want %v\n%s", script.log, want, out)
	}
	for _, want := range []string{"tier iii: both sides changed " + shared, "Round 2 of 3: tier iii;"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the output lacks %q:\n%s", want, out)
		}
	}
}

// A failing step ends the landing in whichever round it is in, with the step named, with nothing pushed and with the lock let go.
func TestAFailingStepInAnyRoundPushesNothingAndReleasesTheLock(t *testing.T) {
	failed := errors.New("selftest failed")
	for _, c := range []struct {
		name   string
		rounds int
		// setup moves main as the steps run, and returns the steps' failure.
		setup func(repo *fakeRepo, l *landing, n int) error
		want  string
	}{
		{"the checks without the lock", 2, func(_ *fakeRepo, _ *landing, n int) error { return failed }, "tier i checks"},
		{"the checks under the lock after main moved again", 2, func(repo *fakeRepo, _ *landing, n int) error {
			if n == 1 {
				repo.advanceMain("Main gains another.txt", "another.txt")
				return nil
			}
			return failed
		}, "tier i checks"},
		{"the full gate of the last round", 2, func(repo *fakeRepo, l *landing, n int) error {
			l.focused = func() error { return failed }
			repo.advanceMain("Main gains the library", stdlibFile)
			return nil
		}, "tier iii checks"},
		{"the checks of the only round", 1, func(_ *fakeRepo, _ *landing, n int) error { return failed }, "tier i checks"},
	} {
		repo := newFeatureRepo()
		repo.advanceMain("Main gains "+otherFile, otherFile)
		var l *landing
		l, _, out := scripted(repo, landOptions{gated: true, rounds: c.rounds}, func(n int, _ landCheck) error { return c.setup(repo, l, n) })
		err := l.run(testCtx)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: the failing step was not named (%q): %v\n%s", c.name, c.want, err, out)
		}
		if repo.pushes.Load() != 0 {
			t.Errorf("%s: %d pushes to main after a failing step", c.name, repo.pushes.Load())
		}
		if msg := repo.lockText(); msg != "" {
			t.Errorf("%s: the lock is still held: %q", c.name, msg)
		}
		if slices.Contains(repo.mainSubjects(), featureSubject) {
			t.Errorf("%s: the landing is on main after a failing step", c.name)
		}
	}
}

// A common generated file does not call for the full gate: tier ii with the generated files written again, the checks, and the
// files that the regeneration changed put into the tip's commit.
func TestACommonGeneratedFileGivesTierIIWithRegeneration(t *testing.T) {
	repo := newFakeRepo()
	repo.branchWith("feature", featureSubject, specsPassedPath, "specs/abs.md", "self/driver/skips.tsv", featureFile)
	repo.advanceMain("Main gains passes", specsPassedPath, "specs/abs.md", "self/driver/skips.tsv", "self/driver/skips_gen.maxon")
	var checks []landCheck
	l, script, out := scripted(repo, landOptions{gated: true}, func(_ int, check landCheck) error {
		checks = append(checks, check)
		repo.dirty = " M " + specsPassedPath + "\n M self/driver/skips_gen.maxon"
		return nil
	})
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := []string{"regenerate" + withoutLock, "tier ii+regenerated" + withoutLock, "push" + withLock}; !slices.Equal(script.log, want) {
		t.Errorf("the steps ran as %v, want %v", script.log, want)
	}
	if len(checks) != 1 || !slices.Contains(checks[0].changed, specsPassedPath) {
		t.Errorf("the checks were given %+v, want the paths of both sides, the list of passes among them", checks)
	}
	if repo.amended != 1 || repo.dirty != "" {
		t.Errorf("%d amended tips and %q left over, want the regenerated files in one amended tip", repo.amended, repo.dirty)
	}
	if paths := repo.mainTip().paths; !slices.Contains(paths, "self/driver/skips_gen.maxon") || !slices.Contains(paths, featureFile) {
		t.Errorf("the landed commit changes %v, want the landing's file and the regenerated one", paths)
	}
	if !strings.Contains(out.String(), "tier ii+regenerated: both sides changed") || !strings.Contains(out.String(), "tier ii+regenerated)") {
		t.Errorf("the tier is not said:\n%s", out)
	}
}

// A file that differs after the regeneration and that nothing writes is not the landing's to commit.
func TestARegeneratingTierRefusesAFileThatNoGeneratorWrites(t *testing.T) {
	repo := newFakeRepo()
	repo.branchWith("feature", featureSubject, specsPassedPath)
	repo.advanceMain("Main gains passes", specsPassedPath)
	l, script, out := scripted(repo, landOptions{gated: true}, func(int, landCheck) error {
		repo.dirty = " M self/check/a.maxon\n M " + specsPassedPath
		return nil
	})
	err := l.run(testCtx)
	if err == nil || !strings.Contains(err.Error(), "no generator or regeneration of specs/ writes") || !strings.Contains(err.Error(), "self/check/a.maxon") {
		t.Fatalf("a file that nothing writes was committed, or not named: %v\n%s", err, out)
	}
	if repo.pushes.Load() != 0 || repo.amended != 0 || slices.Contains(script.log, "push"+withLock) {
		t.Errorf("a landing with a stray file pushed (%d) or amended (%d)", repo.pushes.Load(), repo.amended)
	}
}

// The full gate regenerates specs/ too: what it writes again goes into the tip's commit, and the landing pushes.
func TestTierIIIAmendsWhatTheGateRegeneratesAndPushes(t *testing.T) {
	repo := newFakeRepo()
	repo.branchWith("feature", featureSubject, "tests/run/t.maxon", specsPassedPath)
	repo.advanceMain("Main gains the test", "tests/run/t.maxon", specsPassedPath)
	l, script, out := scripted(repo, landOptions{gated: true}, nil)
	l.focused = func() error {
		script.note("full gate")
		repo.dirty = " M " + specsPassedPath + "\n M specs/abs.md\n M self/driver/skips_gen.maxon"
		return nil
	}
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := []string{"full gate" + withoutLock, "push" + withLock}; !slices.Equal(script.log, want) {
		t.Errorf("the steps ran as %v, want the full gate and the push", script.log)
	}
	if repo.amended != 1 || repo.dirty != "" {
		t.Errorf("%d amended tips and %q left over, want the regenerated files in one amended tip", repo.amended, repo.dirty)
	}
	paths := repo.mainTip().paths
	for _, want := range []string{specsPassedPath, "specs/abs.md", "self/driver/skips_gen.maxon", "tests/run/t.maxon"} {
		if !slices.Contains(paths, want) {
			t.Errorf("the landed commit changes %v, want %s among them", paths, want)
		}
	}
	for _, want := range []string{specsPassedPath, "specs/abs.md", "self/driver/skips_gen.maxon"} {
		if !strings.Contains(out.String(), "put into the tip's commit") || !strings.Contains(out.String(), want) {
			t.Errorf("the amended file %s is not printed:\n%s", want, out)
		}
	}
}

// The list of passes alone is a status of one line, which starts with a space: the amend takes it as the list of passes.
func TestTierIIIAmendsTheListOfPassesWhenItIsTheOnlyFileRegenerated(t *testing.T) {
	repo := newFakeRepo()
	repo.branchWith("feature", featureSubject, "tests/run/t.maxon", specsPassedPath)
	repo.advanceMain("Main gains the test", "tests/run/t.maxon", specsPassedPath)
	l, _, out := scripted(repo, landOptions{gated: true}, nil)
	l.focused = func() error {
		repo.dirty = " M " + specsPassedPath
		return nil
	}
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if repo.amended != 1 || repo.dirty != "" {
		t.Errorf("%d amended tips and %q left over, want the list of passes in one amended tip", repo.amended, repo.dirty)
	}
	if !slices.Contains(repo.mainTip().paths, specsPassedPath) {
		t.Errorf("the landed commit changes %v, want %s among them", repo.mainTip().paths, specsPassedPath)
	}
}

// A hand-written file that the full gate changes is not the landing's to commit, and nothing is pushed.
func TestTierIIIStopsWhenTheGateChangesAHandWrittenFile(t *testing.T) {
	repo := newFakeRepo()
	repo.branchWith("feature", featureSubject, "tests/run/t.maxon", specsPassedPath)
	repo.advanceMain("Main gains the test", "tests/run/t.maxon", specsPassedPath)
	l, script, out := scripted(repo, landOptions{gated: true}, nil)
	l.focused = func() error {
		script.note("full gate")
		repo.dirty = " M " + specsPassedPath + "\n M self/check/a.maxon"
		return nil
	}
	err := l.run(testCtx)
	if err == nil || !strings.Contains(err.Error(), "no generator or regeneration of specs/ writes") || !strings.Contains(err.Error(), "self/check/a.maxon") {
		t.Fatalf("a hand-written file changed by the gate did not stop the landing, or is not named: %v\n%s", err, out)
	}
	if repo.pushes.Load() != 0 || repo.amended != 0 || slices.Contains(script.log, "push"+withLock) {
		t.Errorf("a landing with a changed hand-written file pushed (%d) or amended (%d)", repo.pushes.Load(), repo.amended)
	}
}

// A common file that is written by hand keeps the full gate, whatever else the sides share.
func TestACommonHandWrittenFileGivesTierIII(t *testing.T) {
	repo := newFakeRepo()
	repo.branchWith("feature", featureSubject, "tests/run/t.maxon", specsPassedPath)
	repo.advanceMain("Main gains the test", "tests/run/t.maxon", specsPassedPath)
	l, script, out := scripted(repo, landOptions{gated: true}, nil)
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := []string{"full gate" + withoutLock, "push" + withLock}; !slices.Equal(script.log, want) {
		t.Errorf("the steps ran as %v, want the full gate and no regeneration", script.log)
	}
	if !strings.Contains(out.String(), "tier iii: both sides changed tests/run/t.maxon") {
		t.Errorf("the common file is not named:\n%s", out)
	}
}

// A conflict in the list of passes or the skip table is resolved by tool, and the rebased tip is then regenerated and checked.
func TestAConflictInATableIsResolvedByTool(t *testing.T) {
	repo := newFakeRepo()
	repo.conflicts = []string{specsPassedPath, skipTable, "self/driver/skips_gen.maxon"}
	repo.branchWith("feature", featureSubject, specsPassedPath, skipTable, "self/driver/skips_gen.maxon")
	repo.advanceMain("Main gains rows", specsPassedPath, skipTable, "self/driver/skips_gen.maxon")
	l, script, out := scripted(repo, landOptions{gated: true}, nil)
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := []string{"regenerate" + withoutLock, "tier ii+regenerated" + withoutLock, "push" + withLock}; !slices.Equal(script.log, want) {
		t.Errorf("the steps ran as %v, want %v", script.log, want)
	}
	for _, want := range []string{
		"The rebase conflicted in " + specsPassedPath + ", resolved by tool: the rows of both sides, sorted",
		"The rebase conflicted in " + skipTable + ", resolved by tool: the rows of both sides, each where it was",
		"The rebase conflicted in self/driver/skips_gen.maxon, resolved by tool: written again from the merged inputs",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the output lacks %q:\n%s", want, out)
		}
	}
	if repo.mainSubjects()[0] != featureSubject {
		t.Errorf("the landing is not on main: %v", repo.mainSubjects())
	}
}

// A conflict in a file that no tool merges still aborts the rebase, and names every file that conflicted.
func TestAConflictInAnotherFileAborts(t *testing.T) {
	for _, rounds := range []int{1, landRounds} {
		repo := newFakeRepo()
		repo.conflicts = []string{specsPassedPath, "base.txt"}
		repo.branchWith("feature", featureSubject, specsPassedPath, "base.txt")
		repo.advanceMain("Main gains both", specsPassedPath, "base.txt")
		before := repo.headID()
		l, script, out := scripted(repo, landOptions{gated: true, rounds: rounds}, nil)
		err := l.run(testCtx)
		if err == nil || !strings.Contains(err.Error(), "conflicts in") || !strings.Contains(err.Error(), "base.txt") || !strings.Contains(err.Error(), specsPassedPath) {
			t.Fatalf("%d rounds: the conflict did not stop the landing with the files named: %v\n%s", rounds, err, out)
		}
		if repo.headID() != before || repo.pushes.Load() != 0 || slices.Contains(script.log, "regenerate"+withLock) {
			t.Errorf("%d rounds: the branch moved, or a step ran, or something was pushed after the conflict: %v", rounds, script.log)
		}
		if msg := repo.lockText(); msg != "" {
			t.Errorf("%d rounds: the lock is still held: %q", rounds, msg)
		}
	}
}

func TestUnionOfRows(t *testing.T) {
	for _, c := range []struct {
		name               string
		sorted             bool
		base, ours, theirs string
		want               string
	}{
		{"sorted: both added in one place", true, "a\nc\n", "a\ne\nc\n", "a\nb\nc\n", "a\nb\nc\ne\n"},
		{"sorted: the same row on both sides is one", true, "a\n", "a\nb\n", "a\nb\nc\n", "a\nb\nc\n"},
		{"sorted: a row that main dropped stays dropped", true, "a\nb\n", "a\n", "a\nb\nc\n", "a\nc\n"},
		{"sorted: a row that the landing dropped stays dropped", true, "a\nb\n", "a\nb\nx\n", "a\n", "a\nx\n"},
		{"sorted: no common ancestor", true, "", "b\n", "a\n", "a\nb\n"},
		{"in order: both appended", false, "# header\nrow1\n", "# header\nrow1\nmain\n", "# header\nrow1\nmine\n", "# header\nrow1\nmain\nmine\n"},
		{"in order: the landing's run goes after the row it followed", false, "h\nr1\nr2\n", "h\nr1\nmain\nr2\n", "h\nr1\nr2\nmine\nmine2\n", "h\nr1\nmain\nr2\nmine\nmine2\n"},
		{"in order: a row at the top", false, "r1\n", "r1\nmain\n", "top\nr1\n", "top\nr1\nmain\n"},
		{"in order: the same row on both sides is one", false, "h\n", "h\nsame\nmain\n", "h\nsame\nmine\n", "h\nsame\nmain\nmine\n"},
		{"in order: a row that main dropped stays dropped", false, "h\nold\n", "h\n", "h\nold\nmine\n", "h\nmine\n"},
		{"in order: a row that the landing dropped stays dropped", false, "h\nold\n", "h\nold\nmain\n", "h\n", "h\nmain\n"},
		{"in order: no common ancestor", false, "", "a\n", "b\n", "a\nb\n"},
	} {
		got := unionRows(c.base, c.ours, c.theirs)
		if c.sorted {
			var err error
			if got, err = unionPassedRows(c.base, c.ours, c.theirs); err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
		}
		if got != c.want {
			t.Errorf("%s: the union is %q, want %q", c.name, got, c.want)
		}
	}
}

func TestResolutionsAreOfTheFilesThatAreWrittenAgain(t *testing.T) {
	for path, want := range map[string]conflictResolution{
		"specs/passed.txt":                 resolveRowsSorted,
		"self/driver/skips.tsv":            resolveRowsInFileOrder,
		"docs/self-compile-times.md":       resolveSelfTimes,
		"specs/abs.md":                     resolveRegenerate,
		"self/driver/skips_gen.maxon":      resolveRegenerate,
		"self/diag/codes_gen.maxon":        resolveRegenerate,
		"runtime/layout_gen.maxon":         resolveRegenerate,
		"specs/README.md":                  resolveByHand,
		"specs/SOURCE":                     resolveByHand,
		"specs/sub/abs.md":                 resolveByHand,
		"README.md":                        resolveByHand,
		"self/diag/codes.tsv":              resolveByHand,
		"self/check/check.maxon":           resolveByHand,
		"docs/specs/abs.md":                resolveByHand,
		"stdlib/text/characterset/a.maxon": resolveByHand,
	} {
		if got := resolutionOf(path); got != want {
			t.Errorf("%s: resolution %d, want %d", path, got, want)
		}
	}
}

func TestPorcelainPaths(t *testing.T) {
	got := porcelainPaths(" M specs/passed.txt\nM  a.go\nR  old.go -> new.go\n\n")
	if want := []string{"specs/passed.txt", "a.go", "new.go"}; !slices.Equal(got, want) {
		t.Errorf("the paths are %v, want %v", got, want)
	}
	// The one line of a status that only the worktree changed starts with the space of the index's column.
	if got, want := porcelainPaths(" M specs/passed.txt"), []string{"specs/passed.txt"}; !slices.Equal(got, want) {
		t.Errorf("the paths of one line are %v, want %v", got, want)
	}
}

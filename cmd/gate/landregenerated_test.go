package main

import (
	"slices"
	"strings"
	"testing"
)

// A file that a step of the gate writes again (regeneratedFile) goes into the tip's commit and is pushed with it, whichever step
// of the landing wrote it: the focused gate on the branch before the first rebase, or the checks of any tier after one. A tracked
// file that is hand-written stops the landing.

const (
	// regeneratedDirty is the status of a file that the regeneration of specs/ rewrote, the one a landing stopped on in the focused gate
	// on the branch.
	regeneratedDirty = " M specs/services.md"
	regeneratedFile1 = "specs/services.md"
	handWrittenDirty = " M README.md"
)

// regeneratingLanding is a landing whose every step of the gate (the branch's, a tier's, the full gate's) leaves the status dirty.
func regeneratingLanding(repo *fakeRepo, o landOptions, dirty string) *landing {
	l, _ := newTestLanding(repo, o)
	leave := func() error { repo.dirty = dirty; return nil }
	l.focused = leave
	l.tiered = func(landCheck) error { return leave() }
	return l
}

func TestAFileTheGateRegeneratesGoesIntoTheTipAndIsPushed(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(repo *fakeRepo)
		// first is whether the gate on the branch runs: the landing is not --gated.
		first bool
	}{
		{"the focused gate on the branch", func(*fakeRepo) {}, true},
		{"tier i", func(repo *fakeRepo) { repo.advanceMain("Main gains "+otherFile, otherFile) }, false},
		{"tier ii", func(repo *fakeRepo) { repo.advanceMain("Main gains the compiler", "self/parse/b.maxon") }, false},
		{"tier ii+regenerated", func(repo *fakeRepo) { repo.advanceMain("Main gains passes", specsPassedPath) }, false},
		{"tier iii", func(repo *fakeRepo) { repo.advanceMain("Main gains the test", "tests/run/t.maxon") }, false},
	} {
		repo := newFakeRepo()
		repo.branchWith("feature", featureSubject, featureFile, "self/check/a.maxon", specsPassedPath, "tests/run/t.maxon")
		c.setup(repo)
		l := regeneratingLanding(repo, landOptions{gated: !c.first}, regeneratedDirty)
		var out strings.Builder
		l.out = &out
		if err := l.run(testCtx); err != nil {
			t.Errorf("%s: %v\n%s", c.name, err, &out)
			continue
		}
		tip := repo.mainTip()
		if tip.subject != featureSubject || !slices.Contains(tip.paths, regeneratedFile1) {
			t.Errorf("%s: the tip on main is %q with %v, want the landing's commit with %s", c.name, tip.subject, tip.paths, regeneratedFile1)
		}
		if repo.dirty != "" || repo.amended == 0 {
			t.Errorf("%s: the status is %q and the tip was amended %d times", c.name, repo.dirty, repo.amended)
		}
	}
}

func TestAHandWrittenFileTheGateLeavesChangedStopsTheLanding(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(repo *fakeRepo)
		first bool
	}{
		{"the focused gate on the branch", func(*fakeRepo) {}, true},
		{"tier i", func(repo *fakeRepo) { repo.advanceMain("Main gains "+otherFile, otherFile) }, false},
		{"tier iii", func(repo *fakeRepo) { repo.advanceMain("Main gains the test", "tests/run/t.maxon") }, false},
	} {
		repo := newFakeRepo()
		repo.branchWith("feature", featureSubject, featureFile, "tests/run/t.maxon")
		c.setup(repo)
		l := regeneratingLanding(repo, landOptions{gated: !c.first}, regeneratedDirty+"\n"+handWrittenDirty)
		err := l.run(testCtx)
		if err == nil || !strings.Contains(err.Error(), "README.md") {
			t.Errorf("%s: a hand-written file left changed did not stop the landing: %v", c.name, err)
		}
		if repo.pushes.Load() != 0 || repo.amended != 0 {
			t.Errorf("%s: %d pushes and %d amends after a hand-written file was left changed", c.name, repo.pushes.Load(), repo.amended)
		}
	}
}

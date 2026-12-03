package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"minimaxon/internal/hosts"
)

func TestPartOfTakesTheFlagOutOfTheArguments(t *testing.T) {
	part, rest, err := partOf([]string{"--host-only", "--part=cross", "tests/run"})
	if err != nil || part != partCross || !slices.Equal(rest, []string{"--host-only", "tests/run"}) {
		t.Errorf("partOf gave %q, %v, %v", part, rest, err)
	}
	if part, rest, err := partOf([]string{"tests/run"}); err != nil || part != "" || !slices.Equal(rest, []string{"tests/run"}) {
		t.Errorf("partOf of no flag gave %q, %v, %v", part, rest, err)
	}
	if _, _, err := partOf([]string{"--part=fast"}); err == nil || !strings.Contains(err.Error(), "the parts are main, fuzz, cross") {
		t.Errorf("partOf of an unknown part gave %v", err)
	}
	if _, _, err := partOf([]string{"--part=main,fast"}); err == nil {
		t.Error("partOf of a list with an unknown part gave no error")
	}
	// A list runs the lanes of each part, and the Go checks when main is in it.
	if part, _, err := partOf([]string{"--part=main,fuzz"}); err != nil || !partRuns(part, fuzzLane) || !partRuns(part, "specs") || partRuns(part, crossLane) {
		t.Errorf("--part=main,fuzz: %q, %v", part, err)
	}
	if !partHas("main,fuzz", partMain) || partHas("main,fuzz", partCross) || !partHas("", partCross) {
		t.Error("partHas is wrong")
	}
}

// A part other than main leaves the Go checks to main, and still builds the compiler from the seed, which every part needs.
func TestAPartOtherThanMainRunsOnlyTheCompilerFromTheSeed(t *testing.T) {
	h := host{target: "x64-linux"}
	all := checkSteps(h, nil)
	for _, part := range []string{"", partMain} {
		h.part = part
		if got := partChecks(h, all); len(got) != len(all) {
			t.Errorf("part %q: %d steps, want all %d", part, len(got), len(all))
		}
	}
	h.part = partCross
	got := partChecks(h, all)
	if len(got) != len(all) {
		t.Fatalf("the cross part has %d steps, want %d, each run or named as left out", len(got), len(all))
	}
	for i, s := range got {
		if s.name != all[i].name {
			t.Errorf("step %d is %q, want %q", i, s.name, all[i].name)
		}
	}
}

// CI runs every part of the gate on Linux, each as a job of its own: a part that no job runs is a check that no push makes.
func TestCIRunsEveryPartOfTheGateOnLinux(t *testing.T) {
	text, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range partNames {
		if !strings.Contains(string(text), "./check.sh "+partFlag+part+"\n") {
			t.Errorf(".github/workflows/ci.yml has no job that runs ./check.sh %s%s", partFlag, part)
		}
	}
	// macOS has two jobs, the cross part and the rest of the gate, the fuzz steps with it: every part is run on it too.
	if got := strings.Count(string(text), "./check.sh "+partFlag+partCross+"\n"); got != 2 {
		t.Errorf("the cross part has %d jobs, want a Linux one and a macOS one", got)
	}
	if !strings.Contains(string(text), "./check.sh "+partFlag+partMain+","+partFuzz+"\n") {
		t.Errorf(".github/workflows/ci.yml has no macOS job that runs ./check.sh %s%s,%s", partFlag, partMain, partFuzz)
	}
	// Windows has two jobs as well, one of them the part cross, and the parts main and fuzz together are the other.
	windows := "go run ./cmd/gate check --host-only " + partFlag
	for _, part := range []string{partCross, partMain + "," + partFuzz} {
		if got := strings.Count(string(text), windows+part+"\n"); got != 1 {
			t.Errorf(".github/workflows/ci.yml has %d Windows jobs that run `%s%s`, want 1", got, windows, part)
		}
	}
}

// The proof that the host's seed reproduces itself is made by every run of the whole gate and of the parts that include
// main, on every host that has a seed, and by no other run.
func TestOnlyARunWithTheMainPartProvesReproduction(t *testing.T) {
	for _, target := range []string{"x64-windows", "x64-linux", "arm64-macos"} {
		h := host{target: target, seed: hosts.SeedPath(target)}
		for _, c := range []struct {
			part string
			want bool
		}{{"", true}, {partMain, true}, {partMain + "," + partFuzz, true}, {partFuzz, false}, {partCross, false}} {
			h.part = c.part
			if got := provesReproduction(h); got != c.want {
				t.Errorf("%s, part %q: provesReproduction is %v, want %v", target, c.part, got, c.want)
			}
		}
	}
	if provesReproduction(host{target: "arm64-linux"}) {
		t.Error("arm64 Linux, which has no seed, proves that a seed reproduces itself")
	}
}

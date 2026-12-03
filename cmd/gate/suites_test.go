package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"minimaxon/internal/hosts"
)

// hostsOfX64 are the x64 hosts the gate runs on, each as a run on it can be asked for. A Windows host that is not host-only
// is left out of the lists of steps, whose building asks WSL whether it runs x64-linux's executables.
func hostsOfX64() []host {
	windowsHost, linuxHost := host{target: "x64-windows"}, host{target: "x64-linux"}
	windowsHostOnly := windowsHost.ownTargetOnly()
	return []host{
		windowsHost,
		windowsHostOnly,
		linuxHost,
		linuxHost.ownTargetOnly(),
	}
}

// No lane of an x64 host runs an arm64-linux executable: the gate uses no emulator, and arm64-linux's executables run on the
// native arm64 job alone. What an x64 host does for arm64-linux is compile.
func TestNoLaneOfAnX64HostRunsArm64Linux(t *testing.T) {
	for _, h := range hostsOfX64() {
		why, err := runsTarget(h, "arm64-linux")
		if err != nil || why == "" {
			t.Errorf("%s host (host-only %v): runsTarget gave %q, %v for arm64-linux, want a reason that it does not run them", h.target, h.hostOnly, why, err)
		}
		if _, why, err := faultRunner(h, "arm64-linux", testProgram(t)); err != nil || why == "" {
			t.Errorf("%s host (host-only %v): the fault line of arm64-linux's program has a runner (%q, %v)", h.target, h.hostOnly, why, err)
		}
	}
	for _, h := range slices.DeleteFunc(hostsOfX64(), func(h host) bool { return h.windows() && !h.hostOnly }) {
		steps, phases := suiteRun{h: h, compiler: "minimaxon"}.steps()
		for _, lane := range slices.Concat(phases...) {
			if strings.Contains(lane, "arm64-linux") {
				t.Errorf("%s host (host-only %v) has the lane %q", h.target, h.hostOnly, lane)
			}
		}
		for _, s := range steps {
			if strings.Contains(s.name, "arm64-linux") && !strings.HasPrefix(s.name, "compiles for ") && !strings.HasPrefix(s.name, "self tests compile for ") {
				t.Errorf("%s host (host-only %v) has the step %q, which is not a compile", h.target, h.hostOnly, s.name)
			}
		}
		for _, want := range []string{"compiles for arm64-linux", "self tests compile for arm64-linux", "self compiles for arm64"} {
			if !slices.ContainsFunc(steps, func(s laneStep) bool { return s.name == want }) {
				t.Errorf("%s host (host-only %v) has no step %q", h.target, h.hostOnly, want)
			}
		}
	}
}

// The native arm64 job (`gate suites` on arm64 Linux, which holds armLinuxLanes) reaches the steps that only it can run: the
// compiler's own suites, the debug info with the fault line of an arm64-linux program, the corpus and the behaviours reruns.
func TestTheArm64LinuxJobReachesWhatOnlyItRuns(t *testing.T) {
	h := host{target: "arm64-linux", lanes: armLinuxLanes, lanesWhy: "the compiler is another host's build"}
	steps, phases := suiteRun{h: h, compiler: "minimaxon"}.steps()
	reached := slices.Concat(phases...)
	for _, name := range []string{"selftest", "debug info", "corpus", "behaviours"} {
		i := slices.IndexFunc(steps, func(s laneStep) bool { return s.name == name })
		if i < 0 {
			t.Errorf("no step %q", name)
			continue
		}
		if !slices.Contains(reached, steps[i].lane) {
			t.Errorf("the step %q is in the lane %q, which the lanes %v of the arm64 job leave out", name, steps[i].lane, reached)
		}
	}
	if _, why, err := faultRunner(h, "arm64-linux", testProgram(t)); err != nil || why != "" {
		t.Errorf("an arm64 Linux host does not run the fault line of arm64-linux's program: %q, %v", why, err)
	}
}

// The parts of the gate (partFlag) are the whole of it, each lane in exactly one, and the steps that make CI's jobs long are
// where the parts put them: the fuzz steps in `fuzz`, the compiles for the other targets in `cross`, everything else in `main`.
func TestThePartsOfTheGateAreTheWholeOfIt(t *testing.T) {
	macHost := host{target: "arm64-macos"}
	hosts := []host{{target: "x64-linux"}, host{target: "x64-linux"}.ownTargetOnly(), macHost, host{target: "x64-windows"}.ownTargetOnly(), {target: "arm64-linux", lanes: armLinuxLanes}}
	for _, h := range hosts {
		steps, phases := suiteRun{h: h, compiler: "minimaxon"}.steps()
		for _, lane := range slices.Concat(phases...) {
			var runBy []string
			for _, part := range partNames {
				if partRuns(part, lane) {
					runBy = append(runBy, part)
				}
			}
			if len(runBy) != 1 {
				t.Errorf("%s host (host-only %v): the lane %q is run by the parts %v, want one", h.target, h.hostOnly, lane, runBy)
			}
		}
		inPart := func(part string) []string {
			var names []string
			for _, s := range steps {
				if s.lane != "prelude" && partRuns(part, s.lane) && slices.Contains(slices.Concat(phases...), s.lane) {
					names = append(names, s.name)
				}
			}
			return names
		}
		// The arm64 job's lanes (armLinuxLanes) hold the fuzz steps too, since it runs them natively.
		if got := inPart(partFuzz); !slices.Equal(got, []string{"fuzz", "fuzz proofs", "fuzz services", "fuzz concurrent"}) {
			t.Errorf("%s host (host-only %v): the fuzz part is %v", h.target, h.hostOnly, got)
		}
		if h.armLinux() {
			continue
		}
		var wantCross []string
		for _, target := range foreignTargets(h) {
			wantCross = append(wantCross, "compiles for "+target, "self tests compile for "+target)
		}
		if got := inPart(partCross); !slices.Equal(got, wantCross) {
			t.Errorf("%s host (host-only %v): the cross part is %v, want %v", h.target, h.hostOnly, got, wantCross)
		}
		rest := inPart(partMain)
		for _, want := range []string{"Go tests", "selftest", "self compiles for arm64", "benchmarks compile", "specs", "corpus", "behaviours"} {
			if !slices.Contains(rest, want) {
				t.Errorf("%s host (host-only %v): the main part has no step %q: %v", h.target, h.hostOnly, want, rest)
			}
		}
		for _, name := range rest {
			if strings.HasPrefix(name, "fuzz") || strings.HasPrefix(name, "compiles for ") || strings.HasPrefix(name, "self tests compile for ") {
				t.Errorf("%s host (host-only %v): the main part has the step %q", h.target, h.hostOnly, name)
			}
		}
	}
}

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

func TestSpecToolsFindsTheLineOfSlowToolStarts(t *testing.T) {
	out := "12 passed, 0 failed, 3 skipped\nSlow tool starts: a.md: one 5230.0 ms; b.md: two 410.2 ms\n\nslowest tests\n"
	if got, want := specTools.FindString(out), "Slow tool starts: a.md: one 5230.0 ms; b.md: two 410.2 ms"; got != want {
		t.Errorf("found %q, want %q", got, want)
	}
	if got := specTools.FindString("12 passed, 0 failed, 3 skipped\n"); got != "" {
		t.Errorf("found %q in a run that started no slow tool", got)
	}
}

// The prefix the gate looks for is the one the spec runner prints.
func TestSpecToolRunsPrefixIsTheRunners(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "self", "driver", "spec.maxon"))
	if err != nil {
		t.Fatal(err)
	}
	if want := `let toolRunsPrefix = "` + specToolRunsPrefix + `"`; !strings.Contains(string(source), want) {
		t.Errorf("self/driver/spec.maxon does not declare %s", want)
	}
}

func TestARunnerThatPrintedNoCountSaysHowItEnded(t *testing.T) {
	wrapped := fmt.Errorf("minimaxon spec-test: %w", fakeExit(92))
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"an exit code", wrapped, "it exited with code 92"},
		{"an exit with no error", nil, "it exited with code 0"},
		{"a command that did not run", errors.New("file not found"), "it did not run to an exit: file not found"},
	}
	for _, c := range cases {
		if got := runnerEnd(c.err); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	err := noCountError("the output\n", wrapped)
	if got, want := err.Error(), "the output\n\nthe spec runner printed no count: it exited with code 92"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestARunnerThatASignalEndedSaysSo(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no signal that ends a process: it gives an exit code")
	}
	err := exec.Command("sh", "-c", "kill -9 $$").Run()
	if got, want := runnerEnd(err), "it was terminated: signal: killed"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// testProgram is the path of the test's own executable, a program that exists, for a test that asks which command would run it:
// a bare name is searched for in every directory of PATH, and `go test` logs each of those lookups and checks it at each run.
func testProgram(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return exe
}

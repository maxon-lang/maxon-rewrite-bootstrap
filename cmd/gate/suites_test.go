package main

import (
	"os"
	"slices"
	"strings"
	"testing"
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

func TestSpecToolsFindsTheLineOfPowerShellStarts(t *testing.T) {
	out := "12 passed, 0 failed, 3 skipped\nPowerShell starts: a.md: one 5230.0 ms; b.md: two 410.2 ms\n\nslowest tests\n"
	if got, want := specTools.FindString(out), "PowerShell starts: a.md: one 5230.0 ms; b.md: two 410.2 ms"; got != want {
		t.Errorf("found %q, want %q", got, want)
	}
	if got := specTools.FindString("12 passed, 0 failed, 3 skipped\n"); got != "" {
		t.Errorf("found %q in a run that started no PowerShell", got)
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

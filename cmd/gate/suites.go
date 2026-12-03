package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The suites a compiler must pass are gate/'s (gate suites, gate/suites): this gate runs them as a command of gate/, and the
// focused gate asks it for their steps (--list) and runs each one it chose (--step=).

// suitesCommand is gate/'s command that runs the suites on a compiler.
const suitesCommand = "suites"

// The flags of gate suites that the focused gate gives (gate/suites/suites.maxon): the list of the steps, one step alone, the
// checks of the host's target alone, the spec step without the interpreter, and the unshared spec step over every test.
const (
	suitesListFlag        = "--list"
	suitesStepFlag        = "--step="
	onlyHostTargetFlag    = "--only-host-target"
	plainSpecsFlag        = "--plain-specs"
	everySpecUnsharedFlag = "--every-spec-unshared"
	suitesLaneSeparator   = "\t"
)

// laneTimesVariable names the file that gate suites writes its steps' times to, for this gate's table of the steps.
const laneTimesVariable = "MINIMAXON_LANE_TIMES"

// The lanes of the suites that the hosts and the parts of the gate name (main.go).
const (
	fuzzLane      = "fuzz"
	crossLane     = "cross"
	debugInfoLane = "debug-info"
)

// The steps of the suites that the focused gate's rules name (focused.go).
const (
	singleLineIfStep  = "single-line ifs"
	nightlyFuzzStep   = "nightly fuzz runner"
	benchRunnerStep   = "bench runner"
	specsUnsharedStep = "specs unshared"
)

// The programs of the repository that the suites build into bin/ (bindir.go).
const (
	envRunnerSource   = "envrun"
	fuzzShardsSource  = "fuzzshards"
	benchRunnerSource = "benchrun"
	sampleSource      = "sample"
)

// targets are every target the compiler compiles for.
var targets = []string{"x64-windows", "x64-linux", "arm64-linux", "arm64-macos"}

// hashSeedPin and hashTierPin are the hash seed and tier of every program a test runner starts (gate/suites pins them for its
// own runs): the spec results are kept under a stamp that holds them, so the regeneration of the specs that this gate starts
// runs under them too. A seed or tier already in the environment is kept.
const (
	hashSeedPin = "1111111111111111"
	hashTierPin = "software"
)

// pinHashSeed sets the hash seed and tier of the programs the gate starts.
func pinHashSeed() {
	if os.Getenv("MAXON_HASH_SEED") == "" {
		os.Setenv("MAXON_HASH_SEED", hashSeedPin)
	}
	if os.Getenv("MAXON_HASH_TIER") == "" {
		os.Setenv("MAXON_HASH_TIER", hashTierPin)
	}
	// WSL passes on only the variables that WSLENV names.
	passToWsl("MAXON_HASH_SEED")
	passToWsl("MAXON_HASH_TIER")
}

// passToWsl names a variable in WSLENV, so that the Linux programs WSL starts get it.
func passToWsl(name string) {
	os.Setenv("WSLENV", wslVariables(os.Getenv("WSLENV"), name))
}

// wslVariables is the value of WSLENV that names the variables of have and name.
func wslVariables(have, name string) string {
	if slices.Contains(strings.Split(have, ":"), name) {
		return have
	}
	if have == "" {
		return name
	}
	return have + ":" + name
}

// envRunnerPath is where gate/ builds envrun/ (gate program, gate/programs).
func envRunnerPath() string {
	exe := ""
	if os.PathSeparator == '\\' {
		exe = ".exe"
	}
	return filepath.Join(binDirName, envRunnerSource+exe)
}

// suitesArgs are the arguments of gate suites on the compiler for the host, then rest.
func suitesArgs(h host, compiler string, rest ...string) []string {
	args := []string{abs(compiler)}
	if h.hostOnly {
		args = append(args, hostOnlyFlag)
	}
	if h.part != "" {
		args = append(args, partFlag+h.part)
	}
	return append(args, rest...)
}

// suites runs gate suites on the compiler and adds the times of its steps to this run's table.
func suites(h host, compiler string, args []string) error {
	dir, err := scratchDir("minimaxon-suites-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	gate, err := gateProgram()
	if err != nil {
		return err
	}
	times := filepath.Join(dir, "times")
	err = run([]string{laneTimesVariable + "=" + times}, gate, append([]string{suitesCommand}, suitesArgs(h, compiler, args...)...)...)
	readStepTimes(times)
	return err
}

// listSuiteSteps gives gate suites's lines of its steps for the arguments (--list), `<lane>\t<name>` each.
var listSuiteSteps = func(args []string) ([]string, error) {
	return maxonGateOutput(suitesCommand, args...)
}

// suiteSteps are the steps of the suites in the order the focused gate runs them, each run alone by gate suites, with the
// checks of the host's target alone, the spec step under the interpreter when o.interpret, and the unshared spec step over every
// test when o.reach.
func suiteSteps(h host, compiler string, o focusedOptions) ([]step, error) {
	flags := []string{onlyHostTargetFlag}
	if !o.interpret {
		flags = append(flags, plainSpecsFlag)
	}
	if o.reach {
		flags = append(flags, everySpecUnsharedFlag)
	}
	lines, err := listSuiteSteps(suitesArgs(h, compiler, append([]string{suitesListFlag}, flags...)...))
	if err != nil {
		return nil, err
	}
	var steps []step
	for _, line := range lines {
		_, name, ok := strings.Cut(strings.TrimSuffix(line, "\r"), suitesLaneSeparator)
		if !ok {
			return nil, fmt.Errorf("gate suites %s: %q is no line `<lane>\\t<step>`", suitesListFlag, line)
		}
		steps = append(steps, step{name, func() error {
			return maxonGate(suitesCommand, suitesArgs(h, compiler, append([]string{suitesStepFlag + name}, flags...)...)...)
		}})
	}
	return steps, nil
}

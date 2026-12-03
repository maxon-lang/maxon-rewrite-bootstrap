// Command gate holds the repository's checks in one place for every host the compiler is built on: the gate (check), the
// suites it runs on a compiler (suites), the renewal of the seeds (seed), the regeneration of specs/ (specs) and of stdlib/
// (stdlib), the landing of a branch on main (land, land.go) and the day-to-day build (build), each with the one compiler
// bin/minimaxon, which gate/ builds and stamps (gate/compilers, maxongate.go). check.ps1, seed.ps1,
// specs.ps1, stdlib.ps1 and build.ps1 on Windows and check.sh on Linux and macOS only call it, so the hosts cannot drift
// apart in what they check. A step that cannot run on the host says so and why, and is skipped; every other step that fails
// stops the command. Every command begins by cleaning bin/ of what no tool owns (bindir.go).
//
//	go run ./cmd/gate check [--host-only] [--record-specs=<maxon specs dir>] [test args...]
//	go run ./cmd/gate check --focused [--since=<rev>] [--maxon-specs=<dir>] [--maxon-stdlib=<dir>]
//	go run ./cmd/gate land [--squash --message-file=<path>] [--gated] [--dry-run] [--who=<name>] [--wait=<duration>] [--rounds=<n>] [--maxon-specs=<dir>] [--maxon-stdlib=<dir>]
//	go run ./cmd/gate suites [--host-only] <compiler> [test args...]
//	go run ./cmd/gate selftime [--tree=<dir>] [--commit=<rev>] [--note=<text>] [--table=<file>]
//	go run ./cmd/gate seed [--staged | --from=<rev>]
//	go run ./cmd/gate specs [--advance-source] <maxon specs dir>
//	go run ./cmd/gate specs --record
//	go run ./cmd/gate stdlib [--check] <maxon stdlib dir>
//	go run ./cmd/gate build
//	go run ./cmd/gate compiler
//	go run ./cmd/gate generate
//	go run ./cmd/gate selfab [--base=<rev>] [--base-compiler=<exe>] [--runs=N] [--full] [--root=.] [--note=TEXT]
package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"minimaxon/internal/heavylock"
	"minimaxon/internal/hosts"
)

const usage = `usage:
  gate check [--host-only] [--record-specs=<maxon specs dir>] [test args...]
                                     the gate: Go checks, generators, a compiler from the seed and the suites on it; with
                                     --record-specs it first converts the specs from maxon's and its spec step also writes
                                     specs/passed.txt; --host-only runs only the lanes of the host's own target and names each
                                     step it leaves out (CI's Windows runner has no WSL or Mac), and on Windows then also
                                     checks that the compiler reproduces itself
  gate check --part=main|fuzz|cross  one part of the gate (also for gate suites; parts join with commas): the fuzz steps, the compiles
                                     for the other targets, or the rest; CI runs each as a job of its own (README, "Continuous integration")
  gate check --focused [--since=<rev>] [--maxon-specs=<dir>] [--maxon-stdlib=<dir>]
                                     the landing gate: the steps of the gate that the paths changed since the revision (default: the
                                     merge base with origin/main) and the working tree call for, each timed (README, "Tests")
  gate land [--squash --message-file=<path>] [--gated] [--dry-run] [--who=<name>] [--wait=<duration>] [--rounds=<n>] [--maxon-specs=<dir>] [--maxon-stdlib=<dir>]
                                     land the branch on main: the focused gate on it, then rounds of a rebase onto origin/main and
                                     as much of the gate again as what main gained calls for, without the landing lock on origin,
                                     and a fast-forward push under it (the last round holds the lock through its checks);
                                     --squash makes the branch's commits one with the message of the file, --gated skips the first
                                     focused gate (it has just run on this tip), --dry-run does all but the push to main (README, "Tests")
  gate suites [--host-only] <compiler> [args...]
                                     the suites a compiler must pass (on arm64 Linux, which has no seed, the lanes it runs natively)
  gate selftime [--tree=<dir>] [--commit=<rev>] [--note=<text>] [--table=<file>]
                                     build self/ with the seed, C1 and C2 (the best of 3 builds) and write one row of the times, the
                                     size of C2's code, its memory and this host to docs/self-compile-times.md (README, "Tests")
  gate seed [--staged | --from=<rev>]
                                     renew the three seeds, built here (C2 = C3 checked); --staged for a change of a layout
                                     the seed bakes in, which it cannot compile the runtime of: run before committing it;
                                     --from for a change that makes the compiler prove more than the seed: C0 is built of the
                                     self/ and runtime/ of <rev>, an ancestor of HEAD, and builds C1 of the working tree
  gate specs [--advance-source] <maxon specs dir>
                                     regenerate specs/ from maxon's spec tests and write specs/passed.txt again; specs/SOURCE
                                     pins the content they are converted from, and the flag moves the pin on purpose
  gate specs --record                write specs/passed.txt again from a run of the specs as they are, under the gate's pins of the
                                     hash's seed and tier and with the interpreter: the one way to record a spec test that passes
  gate stdlib [--check] <maxon stdlib dir>
                                     regenerate stdlib/ from maxon's library; --check fails when that differs from what is committed
  gate build                         build bin/minimaxon, the day-to-day compiler: the seed builds C1, C1 builds self/ (gate/compilers)
  gate compiler [--from-seed]        build bin/minimaxon from the seed unless it is built from the sources as they are; with
                                     --from-seed whether or not it is (gate/compilers)
  gate preempt [--runs=<n>]          the stress of fast preemption, run by hand: the compiler built with --fast-preemption builds
                                     self/ n times (30 by default), uncached, three at once, and each build that fails is named
  gate generate                      run every generator of gen/, built by bin/minimaxon (README, "Generated code")
  gate program <source>              build the Maxon program of the directory (convert, gen) with bin/minimaxon unless its stamp
                                     says it is built from its inputs as they are, and print its path (gate/programs)
  gate selfargs <compiler> <path> [flags...]
                                     print the arguments that have the compiler build self/ to the path, a line each
  gate digest [--exclude=<file>] [--exclude-suffix=<suffix>] <path>...
                                     print the stamp digest of the files at the paths (gate/stamp)
  gate cache <compiler>              hold the build cache to what an uncached build makes (the gate's step cache)
  gate convertspecs --compiler=<exe> [--advance-source] <maxon specs dir>
                                     convert maxon's spec tests into specs/ and fix them with the compiler, unless what that reads
                                     and wrote is as it was when it last ended (gate/specs); gate specs runs it, then the spec tests
  gate selfab [--base=<rev>] [--base-compiler=<exe>] [--runs=N] [--full] [--root=.] [--note=TEXT]
                                     compare the build of self/ by two versions of the compiler, A (a revision, HEAD by default)
                                     and B (the working tree), run by hand on a quiet machine (gate/selfab, README "Tools")
`

func main() {
	gate()
	os.Exit(code)
}

// gate runs the command, holding the machine's lock until it returns.
func gate() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	// Set once for the gate's own process: everything it starts inherits it, and a waiting gate holds no core.
	if err := lowerPriority(); err != nil {
		fail(err)
	}
	root, err := repoRoot()
	if err != nil {
		fail(err)
	}
	if launchDir, err = os.Getwd(); err != nil {
		fail(err)
	}
	if err := os.Chdir(root); err != nil {
		fail(err)
	}
	h, err := currentHost()
	if err != nil {
		fail(err)
	}
	if h.seed != "" {
		gateBuilder = abs(h.seed)
	}
	args := os.Args[2:]
	if (os.Args[1] == "check" || os.Args[1] == "suites") && slices.Contains(args, hostOnlyFlag) {
		args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == hostOnlyFlag })
		h = h.ownTargetOnly()
	}
	if os.Args[1] == "check" || os.Args[1] == "suites" {
		part, rest, err := partOf(args)
		if err != nil {
			fail(err)
		}
		if part != "" && slices.Contains(rest, focusedFlag) {
			fail(errors.New(partFlag + part + ": the focused gate runs the steps that the changes call for, not a part of the gate"))
		}
		args, h.part = rest, part
	}
	if h.seed == "" && os.Args[1] != "suites" {
		fail(fmt.Errorf("%s: %s has no committed seed to build the compiler from; it runs the lanes of a compiler that another host built: gate suites <compiler> (README, \"Continuous integration\")", os.Args[1], h.target))
	}
	// A landing holds the machine's lock only while it runs a step of the gate, and not while it waits for the landing lock
	// (land.go); a lane's process runs under the gate that started it, which cleaned already and whose other lanes are using bin/.
	if !isLane(os.Args[1], args) && os.Args[1] != landCommand {
		release, err := heavylock.HoldObserved(gateClock.waiter(waitMachine))
		if err != nil {
			fail(err)
		}
		defer release()
		cleanBin(binDirName, binKeeps(os.Args[1], args)...)
	}
	switch os.Args[1] {
	case "check":
		if slices.Contains(args, focusedFlag) {
			err = focusedGate(h, args)
			break
		}
		err = check(h, args)
		printStepTable()
		if err == nil {
			fmt.Println("all checks passed")
		}
	case landCommand:
		err = land(h, args)
	case "suites":
		if len(args) < 1 {
			fail(errors.New("suites: name the compiler"))
		}
		err = suites(h, args[0], args[1:])
		if !isLane(os.Args[1], args) {
			printStepTable()
		}
	case selfTimeCommand:
		err = selfTimeMain(h, args)
	case "seed":
		opts, perr := parseSeedArgs(args)
		if perr != nil {
			fail(perr)
		}
		err = renewSeeds(h, opts)
		printStepTable()
	case "specs":
		if len(args) == 1 && args[0] == recordFlag {
			err = recordSpecs(h)
			break
		}
		advance := len(args) > 0 && args[0] == advanceSourceFlag
		if advance {
			args = args[1:]
		}
		if len(args) != 1 {
			fail(errors.New("specs: name maxon's specs directory"))
		}
		err = regenerateSpecs(h, args[0], advance)
	case "stdlib":
		checkOnly := len(args) > 0 && args[0] == "--check"
		if checkOnly {
			args = args[1:]
		}
		if len(args) != 1 {
			fail(errors.New("stdlib: name maxon's stdlib directory"))
		}
		if checkOnly {
			err = stdlib(h, true, args[0])
		} else {
			err = stdlib(h, false, args[0])
		}
	case buildCommand, compilerCommand, generateCommand, preemptCommand, selfabCommand, programCommand, selfArgsCommand, digestCommand, cacheCommand, convertSpecsCommand:
		err = maxonGate(os.Args[1], args...)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Println(err)
		code = 1
	}
}

// code is what the gate exits with, once main has let the machine's lock go.
var code int

func fail(err error) {
	fmt.Println(err)
	os.Exit(1)
}

// repoRoot is the directory that holds go.mod and self/, found from the working directory upward.
func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if isFile(filepath.Join(dir, "go.mod")) && isDir(filepath.Join(dir, "self")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("gate: run it inside the repository")
		}
		dir = parent
	}
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// host is the system the gate runs on, as the compiler names targets, and what it has to run another target's executables.
type host struct {
	// target is the compiler's name of the host's target, as --target spells it.
	target string
	// exe ends the name of an executable of the host.
	exe string
	// seed is the committed compiler that builds self/ on this host, "" where there is none (arm64 Linux).
	seed string
	// lanes are the only lanes of the suites that this host runs, nil for all of them. A host without a seed gets its
	// compiler from another host, and runs the lanes that only it can: the other lanes are that host's.
	lanes []string
	// lanesWhy is why the host runs only those lanes, which a run says for each step it leaves out.
	lanesWhy string
	// hostOnly is whether the run is --host-only: it runs no other target's executables, and says so.
	hostOnly bool
	// part is the part of the gate that the run is limited to (partFlag), "" for all of it.
	part string
}

// partFlag, with the name of a part after it, has `gate check` or `gate suites` run one part of the gate: CI runs the parts
// as jobs of their own, in parallel, so that no job takes the sum of them (README, "Continuous integration"). The parts
// together are the whole gate, each lane in exactly one of them: `fuzz` is the fuzz lane, `cross` the compiles for the targets
// whose executables the host does not run, and `main` the rest. A part other than `main` skips the Go checks that come before
// the suites (format, go fix, vet, the generators), which `main` runs, and builds the compiler from the seed. A run with no
// part is the whole gate, and parts joined by commas (`main,fuzz`) are run together.
const partFlag = "--part="

// The parts of the gate.
const (
	partMain  = "main"
	partFuzz  = "fuzz"
	partCross = "cross"
)

// partNames are the parts, in the order CI's jobs list them.
var partNames = []string{partMain, partFuzz, partCross}

// partWhy is what a run says of each step it leaves out.
const partWhy = "another part of the gate has this step (--part), and CI runs each part as a job of its own"

// partRuns is whether a run of the part runs the steps of the lane: the part of no name runs every lane, and a list of parts
// separated by commas (`--part=main,fuzz`, macOS's job: it has no job for the fuzz steps) runs the lanes of each.
func partRuns(part, lane string) bool {
	if part == "" {
		return true
	}
	for name := range strings.SplitSeq(part, ",") {
		switch name {
		case partFuzz:
			if lane == fuzzLane {
				return true
			}
		case partCross:
			if lane == crossLane {
				return true
			}
		default:
			if lane != fuzzLane && lane != crossLane {
				return true
			}
		}
	}
	return false
}

// partHas is whether the run's part is, or lists, the named part; a run of no part has them all.
func partHas(part, name string) bool {
	return part == "" || slices.Contains(strings.Split(part, ","), name)
}

// partOf takes the part's flag out of the arguments and gives its name, "" when there is none, and an error for a name that is
// no part's.
func partOf(args []string) (string, []string, error) {
	part := ""
	rest := slices.DeleteFunc(slices.Clone(args), func(a string) bool {
		if name, ok := strings.CutPrefix(a, partFlag); ok {
			part = name
			return true
		}
		return false
	})
	if part != "" {
		for name := range strings.SplitSeq(part, ",") {
			if !slices.Contains(partNames, name) {
				return "", nil, fmt.Errorf("%s%s: the parts are %s, which a list of them joins with commas", partFlag, part, strings.Join(partNames, ", "))
			}
		}
	}
	return part, rest, nil
}

// hostOnlyFlag has a host run only the lanes of its own target, which is the gate of a host with no way to run the others'
// code: GitHub's Windows runner has no WSL for x64-linux's corpus and no Mac. A Windows machine
// without WSL fails those lanes instead (runsTarget), so leaving them out is asked for, and each step left out is named in
// the output. The compiles for the other targets, which run nothing, stay.
const hostOnlyFlag = "--host-only"

// hostOnlyWhy is what a run says of each step it leaves out.
const hostOnlyWhy = hostOnlyFlag + ": the other targets' executables run on other hosts, and only their compiles run here"

// ownLanes are the lanes of the host's own target: the compiler's suites, the debug info, the specs and the corpus and the
// behaviours reruns that run natively. A lane for another target is left out of a host-only run.
var ownLanes = []string{"checks", fuzzLane, "builds", crossLane, debugInfoLane, "specs", "native", "native-behaviours"}

// ownTargetOnly is the host as a host-only run has it.
func (h host) ownTargetOnly() host {
	h.hostOnly = true
	if h.lanes == nil {
		h.lanes = ownLanes
		h.lanesWhy = hostOnlyWhy
	}
	return h
}

// armLinuxLanes are the lanes that arm64 Linux runs natively on a compiler that x64 Linux cross-built (gate suites): the
// compiler's own suites, the debug info (whose fault line of an arm64-linux program only this host runs), and the corpus and
// the reruns of the programs that schedule behaviours for arm64-linux. No other host runs arm64-linux's executables: the gate
// uses no emulator.
var armLinuxLanes = []string{"checks", fuzzLane, debugInfoLane, "native", "native-behaviours"}

func currentHost() (host, error) {
	name, err := hosts.Target()
	if err != nil {
		return host{}, fmt.Errorf("gate: %w", err)
	}
	h := host{target: name, seed: hosts.SeedPath(name)}
	if name == "arm64-linux" {
		h.lanes = armLinuxLanes
		h.lanesWhy = "the compiler is another host's build, and the other lanes are that host's"
	}
	if runtime.GOOS == "windows" {
		h.exe = ".exe"
	}
	return h, nil
}

func (h host) windows() bool { return h.target == "x64-windows" }

func (h host) linux() bool { return h.target == "x64-linux" }

func (h host) macos() bool { return h.target == "arm64-macos" }

func (h host) armLinux() bool { return h.target == "arm64-linux" }

// compiler is the path of a compiler called name that the gate builds into bin/.
func (h host) compiler(name string) string {
	return filepath.Join(binDirName, name+h.exe)
}

// run runs a command with the gate's standard streams, its standard input empty: a program that reads it would otherwise
// wait until a deadline ends it.
func run(env []string, name string, args ...string) error {
	cmd := exec.Command(resolved(name), args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), env...)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

// output runs a command and gives what it wrote to both streams, and whether it exited 0.
func output(env []string, dir string, name string, args ...string) (string, error) {
	cmd := exec.Command(resolved(name), args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	err := cmd.Run()
	if err != nil {
		err = fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return out.String(), err
}

// quiet runs a command, and shows what it wrote only when it fails.
func quiet(env []string, name string, args ...string) error {
	out, err := output(env, "", name, args...)
	if err != nil {
		return fmt.Errorf("%s%w", out, err)
	}
	return nil
}

// cacheVariable names the environment variable that turns the compiler's build cache off, or names its directory.
const cacheVariable = "MINIMAXON_CACHE"

// cacheOffEnvironment is the environment of a compile that neither reads nor writes the build cache. It also names the variable
// in WSLENV, since a compiler that wsl.exe starts gets only the variables that WSLENV names.
func cacheOffEnvironment() []string {
	return []string{cacheVariable + "=off", "WSLENV=" + wslVariables(os.Getenv("WSLENV"), cacheVariable)}
}

// skip says that a step does not run on this host and why.
func skip(step, why string) {
	fmt.Printf("%s: skipped on this host, %s\n", step, why)
}

// step runs one step, and names it when it fails.
type step struct {
	name string
	run  func() error
}

func runSteps(steps []step) error {
	for _, s := range steps {
		if err := timed(s.name, s.run); err != nil {
			return fmt.Errorf("%v\ncheck failed at: %s", err, s.name)
		}
	}
	return nil
}

// scratchDir makes a new directory for a step's files in the compiler's own directory of the system's temporary files
// (ast.temporaryPath), so that what the gate builds is where the compiler's own test executables are.
func scratchDir(prefix string) (string, error) {
	parent := filepath.Join(os.TempDir(), "minimaxon")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", err
	}
	return os.MkdirTemp(parent, prefix)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func sameBytes(a, b string) (bool, error) {
	x, err := os.ReadFile(a)
	if err != nil {
		return false, err
	}
	y, err := os.ReadFile(b)
	if err != nil {
		return false, err
	}
	return bytes.Equal(x, y), nil
}

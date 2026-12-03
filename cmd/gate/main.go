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
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	if h.seed == "" && os.Args[1] != suitesCommand {
		fail(fmt.Errorf("%s: %s has no committed seed to build the compiler from; it runs the lanes of a compiler that another host built: gate suites <compiler> (README, \"Continuous integration\")", os.Args[1], h.target))
	}
	// A landing holds the machine's lock only while it runs a step of the gate, and not while it waits for the landing lock
	// (gate/land), which takes it for each.
	if os.Args[1] != landCommand {
		release, err := heavylock.Hold()
		if err != nil {
			fail(err)
		}
		defer release()
		cleanBin(binDirName, binKeeps(os.Args[1], args)...)
	}
	switch os.Args[1] {
	case "check":
		err = maxonGate(checkCommand, args...)
	case landCommand:
		err = maxonGate(landCommand, fromLaunchDirFlags(args, messageFileFlag, maxonSpecsFlag, maxonStdlibFlag)...)
	case suitesCommand:
		// A host with no seed (arm64 Linux) builds gate/ with the compiler whose suites it runs.
		if compiler := suitesCompiler(args); gateBuilder == "" && compiler != "" {
			gateBuilder = abs(compiler)
		}
		err = maxonGate(suitesCommand, args...)
	case selfTimeCommand:
		err = maxonGate(selfTimeCommand, fromLaunchDirFlags(args, treeFlag, tableFlag)...)
	case stdlibCommand, buildCommand, compilerCommand, generateCommand, preemptCommand, selfabCommand, programCommand, selfArgsCommand, digestCommand, cacheCommand, convertSpecsCommand, specsCommand, seedCommand:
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

// launchDir is the directory the gate was started in, which a path in its arguments is relative to: the gate itself runs in the
// repository's root.
var launchDir string

// The flags whose paths are made absolute from launchDir before gate/ is given them.
const (
	treeFlag        = "--tree="
	tableFlag       = "--table="
	messageFileFlag = "--message-file="
	maxonSpecsFlag  = "--maxon-specs="
	maxonStdlibFlag = "--maxon-stdlib="
	landCommand     = "land"
)

// fromLaunchDirFlags is the arguments with the paths of the flags made absolute from where the gate was started, since gate/ runs
// in the repository's root.
func fromLaunchDirFlags(args []string, flags ...string) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		for _, f := range flags {
			if after, ok := strings.CutPrefix(a, f); ok && after != "" && !filepath.IsAbs(after) {
				a = f + filepath.Join(launchDir, after)
			}
		}
		out = append(out, a)
	}
	return out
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

// host is the system the gate runs on, as the compiler names targets.
type host struct {
	// target is the compiler's name of the host's target, as --target spells it.
	target string
	// exe ends the name of an executable of the host.
	exe string
	// seed is the committed compiler that builds self/ on this host, "" where there is none (arm64 Linux).
	seed string
}

func currentHost() (host, error) {
	name, err := hosts.Target()
	if err != nil {
		return host{}, fmt.Errorf("gate: %w", err)
	}
	h := host{target: name, seed: hosts.SeedPath(name)}
	if runtime.GOOS == "windows" {
		h.exe = ".exe"
	}
	return h, nil
}

// compiler is the path of a compiler called name that the gate builds into bin/.
func (h host) compiler(name string) string {
	return filepath.Join(binDirName, name+h.exe)
}

// run runs a command with the gate's standard streams, its standard input empty: a program that reads it would otherwise
// wait until a deadline ends it.
func run(env []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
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
	cmd := exec.Command(name, args...)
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

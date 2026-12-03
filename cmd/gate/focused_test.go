package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func testCandidates(interpret bool) []candidate {
	h := host{target: "x64-windows", exe: ".exe", seed: filepath.Join("seed", "minimaxon-x64-windows.exe")}
	all, err := focusedCandidates(h, focusedOptions{interpret: interpret})
	if err != nil {
		panic(err)
	}
	return all
}

func chosenNames(t *testing.T, changed ...string) []string {
	t.Helper()
	run, _, _ := plan(testCandidates(false), changed, focusedOptions{})
	var names []string
	for _, p := range run {
		names = append(names, p.name)
	}
	return names
}

// Every rule names a step of the lists: a step that is renamed does not leave its rule behind to match nothing.
func TestEveryFocusedRuleNamesAStep(t *testing.T) {
	var names []string
	for _, c := range testCandidates(false) {
		names = append(names, c.name)
	}
	for name := range focusedRules {
		if !slices.Contains(names, name) {
			t.Errorf("the rule for %q names no step of the gate's lists: %s", name, strings.Join(names, ", "))
		}
	}
}

// The steps that a landing always runs are there whatever changed, and in the order of the lists.
func TestFocusedAlwaysRunsTheCoreSteps(t *testing.T) {
	got := chosenNames(t, "README.md")
	want := []string{"compiler from the seed", "envrun", "selftest", "runtime", "stdlib", "self", "converter", nightlyFuzzStep, benchRunnerStep, gateTestStep, "layout", singleLineIfStep, "specs", specsUnsharedStep, "corpus", "compiler reproduces itself"}
	if !slices.Equal(got, want) {
		t.Fatalf("a change of README.md chose %v, want %v", got, want)
	}
}

func TestFocusedChoosesGoStepsForGoChanges(t *testing.T) {
	for _, path := range []string{"cmd/gate/main.go", "internal/hosts/hosts.go", "tools/x.go", "go.mod"} {
		got := chosenNames(t, path)
		if !slices.Contains(got, "vet") || !slices.Contains(got, "Go tests") || slices.Contains(got, "behaviours") {
			t.Errorf("%s chose %v, want vet and Go tests, and no behaviours", path, got)
		}
	}
	if got := chosenNames(t, ".claude/skills/land/SKILL.md", "README.md"); slices.Contains(got, "vet") || slices.Contains(got, "Go tests") {
		t.Errorf("documents chose %v, want no Go step", got)
	}
}

// The Go tests read self/, runtime/ and stdlib/, so a change of them alone runs the Go tests, and vet does not run for it.
func TestFocusedChoosesTheGoTestsForTheSourcesTheyRead(t *testing.T) {
	for _, path := range []string{"self/check/policies.maxon", "runtime/socket.maxon", "stdlib/bytes/bytes.maxon"} {
		got := chosenNames(t, path)
		if !slices.Contains(got, "Go tests") || slices.Contains(got, "vet") {
			t.Errorf("%s chose %v, want the Go tests and no vet", path, got)
		}
	}
}

// An optimization that moves a value changes the locals that the debug info names (c375ef8a went red so), so the focused
// gate runs the debug info step for the optimizer, the IR and the back end, and not for the checker.
func TestFocusedChoosesTheDebugInfoForTheOptimizerAndTheBackEnd(t *testing.T) {
	for _, path := range []string{"self/opt/scalar.maxon", "self/ir/ir.maxon", "self/backend/x64.maxon", "gate/suites/debuginfo.maxon"} {
		if got := chosenNames(t, path); !slices.Contains(got, "debug info") {
			t.Errorf("%s chose %v, want debug info", path, got)
		}
	}
	if got := chosenNames(t, "self/check/access.maxon"); slices.Contains(got, "debug info") {
		t.Errorf("a change of the checker chose %v, want no debug info", got)
	}
}

func TestFocusedChoosesBehavioursForTheRuntimeAndTheBackEnd(t *testing.T) {
	for _, path := range []string{"runtime/sched.maxon", "self/backend/x64.maxon", "self/ir/ir.maxon", "self/interp/os.maxon"} {
		if got := chosenNames(t, path); !slices.Contains(got, "behaviours") {
			t.Errorf("%s chose %v, want behaviours", path, got)
		}
	}
	if got := chosenNames(t, "self/driver/test.maxon", "self/interpreter-notes.md"); slices.Contains(got, "behaviours") {
		t.Errorf("chose %v, want no behaviours", got)
	}
}

func TestFocusedChoosesBehavioursForATestThatUsesTheScheduler(t *testing.T) {
	t.Chdir(t.TempDir())
	write := func(path, text string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tests/run/waits.maxon", "function main()\n\tsleep(10)\nend 'main'\n")
	write("tests/run/adds.maxon", "function main()\n\tprint(1)\nend 'main'\n")
	if got := chosenNames(t, "tests/run/waits.maxon"); !slices.Contains(got, "behaviours") {
		t.Errorf("a test that sleeps chose %v, want behaviours", got)
	}
	if got := chosenNames(t, "tests/run/adds.maxon", "tests/run/removed.maxon"); slices.Contains(got, "behaviours") {
		t.Errorf("a test that does not schedule, and a removed one, chose %v, want no behaviours", got)
	}
}

func TestFocusedChoosesTheRegenerationForTheConversionsInputs(t *testing.T) {
	for _, path := range []string{"convert/main.maxon", "self/driver/skips.tsv", "stdlib/bytes/bytes.maxon", "specs/ints.md"} {
		if got := chosenNames(t, path); !slices.Contains(got, specsRegenerates) {
			t.Errorf("%s chose %v, want the regeneration of the specs", path, got)
		}
	}
	// fix writes specs/: its driver files, the checker whose diagnostics it applies and the codes a fix is chosen by.
	for _, path := range []string{"self/driver/fix.maxon", "self/driver/fixrun.maxon", "self/driver/qualify.maxon", "self/check/literals.maxon", "self/diag/codes.tsv"} {
		if got := chosenNames(t, path); !slices.Contains(got, specsRegenerates) {
			t.Errorf("a change of %s chose %v, want the regeneration of the specs", path, got)
		}
	}
	for _, path := range []string{"self/resolve/resolve.maxon", "self/ast/types.maxon", "self/syntax/parser.maxon"} {
		if got := chosenNames(t, path); slices.Contains(got, specsRegenerates) {
			t.Errorf("a change of %s chose %v, want no regeneration of the specs", path, got)
		}
	}
	if got := chosenNames(t, "self/driver/test.maxon"); slices.Contains(got, specsRegenerates) {
		t.Errorf("a change of the driver chose %v: only its skip table and fix are read by the conversion", got)
	}
	got := chosenNames(t, "stdlib/bytes/bytes.maxon")
	if !slices.Contains(got, "library regenerates") {
		t.Errorf("a change of stdlib/ chose %v, want the check that it regenerates", got)
	}
	if got := chosenNames(t, "specs/ints.md"); slices.Contains(got, "library regenerates") {
		t.Errorf("a change of specs/ chose %v, want no check of stdlib/", got)
	}
	// The conversion's fix applies the front end's diagnostics to the library, so a change of the checker can change it.
	for _, path := range []string{"self/check/literals.maxon", "self/resolve/resolve.maxon", "self/driver/fix.maxon"} {
		if got := chosenNames(t, path); !slices.Contains(got, "library regenerates") {
			t.Errorf("a change of %s chose %v, want the check that stdlib/ regenerates", path, got)
		}
	}
	if got := chosenNames(t, "self/backend/x64.maxon"); slices.Contains(got, "library regenerates") {
		t.Errorf("a change of the back end chose %v, which the conversion's fix does not run", got)
	}
}

// convert/builtins_gen.maxon is rewritten by gen/builtin for any row of the tables of built-ins, a runtime-only __Raw one included, and the
// conversion of the specs reads none of it (TestSpecConversionNeverReadsTheBuiltinTables): its change alone calls for neither
// the regeneration nor the spec step under the interpreter, and the plan says why.
func TestFocusedSkipsTheRegenerationForTheBuiltinTablesAlone(t *testing.T) {
	changed := []string{libraryOnlyTables, "self/ast/builtins_raw.tsv"}
	run, notNeeded, _ := plan(testCandidates(false), changed, focusedOptions{})
	if !slices.ContainsFunc(run, func(p plannedStep) bool { return p.name == "library regenerates" }) {
		t.Errorf("a change of %s did not choose the library's regeneration, which reads its tables", libraryOnlyTables)
	}
	for _, p := range run {
		if p.name == specsRegenerates {
			t.Fatalf("a change of %s chose the regeneration: %s", libraryOnlyTables, p.why)
		}
		if p.name == "specs" && !strings.Contains(p.why, "without --interpret") {
			t.Errorf("the spec step says %q, want it without --interpret", p.why)
		}
	}
	var skipped string
	for _, n := range notNeeded {
		if strings.HasPrefix(n, specsRegenerates) {
			skipped = n
		}
	}
	if !strings.Contains(skipped, "builtins_gen.maxon does not count: "+libraryOnlyWhy) {
		t.Errorf("the plan's line for the regeneration is %q, want it to say why the change does not count", skipped)
	}
	if len(matching(changed, interpretChange)) > 0 {
		t.Errorf("a change of %s puts --interpret on the spec step", libraryOnlyTables)
	}
}

// Anything else that the conversion reads still calls for the regeneration, with the tables' file beside it too.
func TestFocusedRegeneratesWhenTheTablesChangeWithAnInputOfTheConversion(t *testing.T) {
	for _, other := range []string{"convert/convert.maxon", "convert/reserved_gen.maxon", "self/driver/skips.tsv", "stdlib/bytes/bytes.maxon", "specs/ints.md"} {
		changed := []string{libraryOnlyTables, other}
		run, _, _ := plan(testCandidates(false), changed, focusedOptions{})
		var why string
		for _, p := range run {
			if p.name == specsRegenerates {
				why = p.why
			}
		}
		if !strings.HasPrefix(why, "changed: "+other) || !strings.Contains(why, "builtins_gen.maxon does not count") {
			t.Errorf("%s with %s: the regeneration's line is %q, want it to run for %s and say that the tables do not count", libraryOnlyTables, other, why, other)
		}
		if len(matching(changed, interpretChange)) != 1 {
			t.Errorf("%s with %s: the interpreter's paths are %v, want only %s", libraryOnlyTables, other, matching(changed, interpretChange), other)
		}
	}
	if len(matching([]string{libraryOnlyTables}, goTestsChange)) != 1 || len(matching([]string{libraryOnlyTables}, generatorChange)) != 1 {
		t.Errorf("the tables' file is a file of the converter that a generator writes: it still calls for the Go tests and the generators")
	}
}

// A change of the front end that stops a program compiling for another target showed only on CI (63c15921: the benchmark
// service-messages-to-many-services, and three programs that Windows does not run), so a change of the checker, the tree, the
// syntax or the names compiles the benchmarks and the programs the host does not run, which the focused gate runs on no target
// but its own. So does a change of the IR, whose lowering can refuse a program for one target alone; the backend, the runtime
// and the library are no such change.
func TestFocusedCompilesWhatItDoesNotRunForAChangeOfTheFrontEnd(t *testing.T) {
	for _, path := range []string{"self/check/owners.maxon", "self/ast/types.maxon", "self/syntax/parser.maxon", "self/resolve/resolve.maxon", "self/ir/lower.maxon"} {
		got := chosenNames(t, path)
		for _, name := range []string{"benchmarks compile", hostSkippedStep} {
			if !slices.Contains(got, name) {
				t.Errorf("a change of %s chose %v, want %q", path, got, name)
			}
		}
		if slices.Index(got, "benchmarks compile") > slices.Index(got, hostSkippedStep) {
			t.Errorf("chose %v, want the benchmarks before %q", got, hostSkippedStep)
		}
	}
	for _, path := range []string{"README.md", "self/driver/test.maxon", "self/opt/scalar.maxon", "self/backend/x64.maxon", "stdlib/Text.maxon", "runtime/sched.maxon", "tests/run/arithmetic.maxon"} {
		got := chosenNames(t, path)
		for _, name := range []string{"benchmarks compile", hostSkippedStep} {
			if slices.Contains(got, name) {
				t.Errorf("a change of %s chose %v, want no %q", path, got, name)
			}
		}
	}
}

// A benchmark that changes is compiled; so is a program that lists targets it does not run on, whichever they are, and not one
// that lists none.
func TestFocusedCompilesAChangedBenchmarkAndAChangedProgramOfOneTarget(t *testing.T) {
	t.Chdir(t.TempDir())
	write := func(path, text string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tests/run/os-io.maxon", "// unsupported-targets: x64-linux, arm64-macos\nfunction main()\nend 'main'\n")
	write("tests/run/adds.maxon", "function main()\nend 'main'\n")
	if got := chosenNames(t, "tests/bench/timers.maxon"); !slices.Contains(got, "benchmarks compile") || slices.Contains(got, hostSkippedStep) {
		t.Errorf("a change of a benchmark chose %v, want its compile and not that of the programs the host skips", got)
	}
	if got := chosenNames(t, "tests/run/os-io.maxon"); !slices.Contains(got, hostSkippedStep) || slices.Contains(got, "benchmarks compile") {
		t.Errorf("a change of a program that lists targets chose %v, want the compile of the programs the host skips", got)
	}
	if got := chosenNames(t, "tests/run/adds.maxon", "tests/run/removed.maxon"); slices.Contains(got, hostSkippedStep) {
		t.Errorf("a change of a program that lists none, and a removed one, chose %v, want no %q", got, hostSkippedStep)
	}
}

// The regeneration runs before the spec step that replays its results.
func TestFocusedRegeneratesBeforeTheSpecStep(t *testing.T) {
	got := chosenNames(t, "specs/ints.md")
	if slices.Index(got, specsRegenerates) < 0 || slices.Index(got, specsRegenerates) > slices.Index(got, "specs") {
		t.Errorf("chose %v, want %q before \"specs\"", got, specsRegenerates)
	}
}

// The steps for another target are named by the host the tests run on, since gate suites --list makes the list of the host it
// runs on: x64-linux's corpus is "corpus" on Linux and "corpus on x64-linux" on Windows, and no host compiles for its own
// target as a foreign one. Every host has a corpus of another target and compiles for others, which are left out.
func TestFocusedLeavesOutWhatCIRuns(t *testing.T) {
	_, _, left := plan(testCandidates(false), []string{"README.md"}, focusedOptions{})
	for _, name := range []string{"fuzz", "cache", "self compiles for arm64"} {
		if !slices.Contains(left, name) {
			t.Errorf("%q is not left out: %v", name, left)
		}
	}
	general := generalized(left)
	for _, each := range []string{"corpus on <target>", "compiles for <target>"} {
		if !slices.Contains(general, each) {
			t.Errorf("%q is not left out: %v", each, general)
		}
	}
	if slices.ContainsFunc(targets, func(target string) bool {
		return slices.ContainsFunc(general, func(n string) bool { return strings.HasSuffix(n, " "+target) })
	}) {
		t.Errorf("the steps that are for each target are not one: %v", general)
	}
}

// The spec step says whether it runs under the interpreter, by the paths that changed.
func TestFocusedInterpretsSpecsOnlyForTheirInputs(t *testing.T) {
	for path, want := range map[string]bool{"README.md": false, "runtime/x.maxon": false, "specs/ints.md": true, "stdlib/a/b.maxon": true, "convert/x.maxon": true, "self/interp/os.maxon": true, "self/driver/test.maxon": true} {
		if got := len(matching([]string{path}, interpretChange)) > 0; got != want {
			t.Errorf("%s: interprets %v, want %v", path, got, want)
		}
	}
}

// The step that compiles each spec test on its own reach is always run, over the tests that expect a compile error, and over every
// test when the scan itself changed (libscan and the library's index), and not for the task that reaches the modules.
func TestFocusedHoldsSpecsToTheReachOfAUsersProgram(t *testing.T) {
	for path, want := range map[string]bool{"README.md": false, "self/driver/compile.maxon": false, "self/project/project.maxon": false, "self/driver/tasks.maxon": false, "self/project/libscan.maxon": true, "self/project/libscan.maxtest": true, "self/driver/libindex.maxon": true} {
		changed := []string{path}
		o := focusedOptions{}.withChanged(changed)
		if o.reach != want {
			t.Errorf("%s: reach %v, want %v", path, o.reach, want)
		}
		run, _, _ := plan(testCandidates(false), changed, o)
		var why string
		for _, p := range run {
			if p.name == specsUnsharedStep {
				why = p.why
			}
		}
		if why == "" || strings.Contains(why, "over every test") != want {
			t.Errorf("%s: the unshared spec step says %q, want it over every test: %v", path, why, want)
		}
	}
}

// The words that make a program one that schedules are the compiler's own (self/driver/test.maxon).
func TestSchedulerWordsAreTheTestRunners(t *testing.T) {
	text, err := os.ReadFile(filepath.Join("..", "..", "self", "driver", "test.maxon"))
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range schedulerWords {
		if !strings.Contains(string(text), fmt.Sprintf("Word = %q", word)) {
			t.Errorf("self/driver/test.maxon has no `Word = %q`: schedulerWords no longer follows mentionsConcurrency", word)
		}
	}
}

func TestParseFocused(t *testing.T) {
	o, err := parseFocused([]string{"--focused", "--since=HEAD~5", "--maxon-specs=/m/specs", "--maxon-stdlib=/m/stdlib"})
	if err != nil || o.since != "HEAD~5" || o.maxonSpecs != "/m/specs" || o.maxonStdlib != "/m/stdlib" {
		t.Fatalf("got %+v, %v", o, err)
	}
	if _, err := parseFocused([]string{"--focused", "--behaviours"}); err == nil {
		t.Fatal("an argument that the focused gate does not take was accepted")
	}
}

// The test that runs git is a step of its own, which the focused gate runs when the real git commands (or the test) changed, and
// not for a change of the rest of the gate, whose tests run on a fake of them.
func TestFocusedRunsTheRealGitTestsForAChangeOfTheGitCommands(t *testing.T) {
	for _, path := range []string{"cmd/gate/landgit.go", "cmd/gate/landgit_test.go", "cmd/gate/landgitregen_test.go", "gate/main.maxon", "gate/programs/programs.maxon"} {
		if got := chosenNames(t, path); !slices.Contains(got, realGitStep) {
			t.Errorf("%s chose %v, want %q", path, got, realGitStep)
		}
	}
	for _, path := range []string{"cmd/gate/land.go", "cmd/gate/landlock.go", "cmd/gate/main.go", "README.md"} {
		if got := chosenNames(t, path); slices.Contains(got, realGitStep) {
			t.Errorf("%s chose %v, want no %q", path, got, realGitStep)
		}
	}
}

// A cancelled run of main says nothing about main: the reading passes over it to the newest run that succeeded or failed.
func TestLastDecidedRunSkipsCancelled(t *testing.T) {
	runs := []ciRun{{Conclusion: "cancelled", HeadSha: "c"}, {Conclusion: "failure", HeadSha: "f"}, {Conclusion: "success", HeadSha: "s"}}
	if r, found := lastDecidedRun(runs); !found || r.HeadSha != "f" {
		t.Errorf("lastDecidedRun = %v, %v; want the failed run", r, found)
	}
	if _, found := lastDecidedRun([]ciRun{{Conclusion: "cancelled"}}); found {
		t.Error("lastDecidedRun found a decided run among cancelled ones")
	}
}

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// The focused gate (`gate check --focused`, README "Tests", .claude/skills/land) is what a landing runs on its rebased tip,
// where CI runs the full gate on main. It is built from the gate's own step lists (checkSteps, the suites' steps and the
// proof that the compiler reproduces itself) and holds no list of steps of its own: focusedRules says, for each step by its
// name, whether the focused gate always runs it or only when a path that the change touches is one that the step reads.
// A step with no rule is left out and named as such (the cross-target lanes and compiles, fuzz, debug info, the cache). A
// test (focused_test.go) holds every name of the rules to a step of the lists, so a renamed step cannot leave a rule behind.

const (
	focusedFlag      = "--focused"
	sinceFlag        = "--since="
	maxonSpecsFlag   = "--maxon-specs="
	maxonStdlibFlag  = "--maxon-stdlib="
	maxonSpecsEnv    = "MAXON_SPECS"
	specsRegenerates = "specs regeneration"
	// hostSkippedStep is the focused gate's own step after "benchmarks compile": the full gate runs those programs on the
	// targets that run them, or compiles them for the targets it does not run (hostskipped.go).
	hostSkippedStep = "programs the host skips compile"
)

// A trigger is a set of paths, the repository's from its root with slashes, that a step reads.
type trigger struct {
	// about says what the paths are, for the line that tells why a step was left out.
	about   string
	matches func(path string) bool
	// exempt is the paths of the trigger that the step does not read after all, and why: a change of one of them alone calls
	// for nothing, and the plan says so. It is nil for a trigger without an exemption.
	exempt    func(path string) bool
	exemptWhy string
}

// except is the trigger without the paths that the step does not read, whose change the plan names as not counting.
func except(t trigger, why string, paths ...string) trigger {
	t.exempt = func(path string) bool { return slices.Contains(paths, path) }
	t.exemptWhy = why
	return t
}

// under is the paths below the directories, or the files of that name.
func under(names ...string) trigger {
	return trigger{about: strings.Join(names, ", "), matches: func(path string) bool {
		return slices.ContainsFunc(names, func(n string) bool { return strings.HasPrefix(path, n) })
	}}
}

// suffixed is the paths that end in one of the suffixes.
func suffixed(about string, suffixes ...string) trigger {
	return trigger{about: about, matches: func(path string) bool {
		return slices.ContainsFunc(suffixes, func(s string) bool { return strings.HasSuffix(path, s) })
	}}
}

// either is the paths of any of the triggers.
func either(triggers ...trigger) trigger {
	var about []string
	for _, t := range triggers {
		about = append(about, t.about)
	}
	return trigger{about: strings.Join(about, ", "), matches: func(path string) bool {
		return slices.ContainsFunc(triggers, func(t trigger) bool { return t.matches(path) })
	}}
}

// schedulerWords are the words of which a test program has one when it runs the scheduler, so that it runs under several
// worker counts: self/driver/test.maxon's `mentionsConcurrency` takes the same ones (asyncWord and the others, which
// focused_test.go holds to this list).
var schedulerWords = []string{"async", "sleep", "Scheduler", "parallel", "spawn", "post", "notifyAfter", "Timer"}

// schedulerTest is a program or a test of the corpus (tests/) that has one of the words of a program that schedules behaviours.
var schedulerTest = trigger{about: "a program of tests/ that uses the scheduler", matches: func(path string) bool {
	if !strings.HasPrefix(path, "tests/") || !strings.HasSuffix(path, ".maxon") {
		return false
	}
	text, err := os.ReadFile(path)
	return err == nil && slices.ContainsFunc(schedulerWords, func(w string) bool { return strings.Contains(string(text), w) })
}}

// hostSkippedTest is a program or a project file of the corpus (tests/) that lists targets it does not run on, one of which may
// be the host's: such a program is run by no step of a focused gate, so a change of one is compiled for the other targets.
var hostSkippedTest = trigger{about: "a program of tests/ that lists targets it does not run on", matches: func(path string) bool {
	if !strings.HasPrefix(path, corpusDir+"/") || !strings.HasSuffix(path, programExtension) {
		return false
	}
	text, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(text), unsupportedTargetsDirective)
}}

var (
	// frontEndChange is a change to the stages that every program passes before it has a target: a check, a name or a node
	// that a program stops compiling for turns up on the targets that run it only, where the host runs the others'.
	frontEndChange = under("self/check/", "self/ast/", "self/syntax/", "self/resolve/")
	// loweringChange is a change to the IR and its lowering, which can refuse a program for one target alone. The backend, the
	// runtime and the library are left out: they do not decide whether a program compiles, and the host's own steps run them.
	loweringChange = under("self/ir/")
	// benchmarksChange is what the compile of the benchmarks reads beside the front end and the lowering: the benchmarks.
	benchmarksChange = either(frontEndChange, loweringChange, under("tests/"+corpusBenchDir+"/"))
	// hostSkippedChange is what the compile of the programs that the host does not run reads: the front end, the lowering and
	// those programs.
	hostSkippedChange = either(frontEndChange, loweringChange, hostSkippedTest)
	// goTestsChange is what a Go test reads: Go, and the sources that cmd/gate's tests read from self/, runtime/, stdlib/ and
	// convert/ (the reach of the converter's tables is one of them).
	goTestsChange = either(goChange, under("self/", "runtime/", "stdlib/", "convert/"))
	goChange      = either(under("internal/", "cmd/"), suffixed("any .go file", ".go"), trigger{about: "go.mod, go.sum", matches: func(p string) bool { return p == "go.mod" || p == "go.sum" }})
	// realGitChange is what the tests that run git read: the real git commands of the landing, the regeneration after a rebase
	// (gate generate and the build of gen/) and the tests themselves. The rest of the landing's code is tried on a fake of them.
	realGitChange = either(trigger{about: "cmd/gate/landgit.go, landgit_test.go, landgitregen_test.go, gate/main.maxon", matches: func(p string) bool {
		return slices.Contains([]string{"cmd/gate/landgit.go", "cmd/gate/landgit_test.go", "cmd/gate/landgitregen_test.go", "gate/main.maxon"}, p)
	}}, under("gate/programs/"))
	schedulerChange = either(under("runtime/", "self/backend/", "self/ir/", "self/interp/", envRunnerSource+"/"), schedulerTest)
	// conversionChange is what writes specs/: the converter and the skip table, stdlib/ and specs/ themselves, and fix as it
	// rewrites a converted test: its driver files and the checker whose diagnostics it applies, a fix chosen by the code
	// (self/diag's codes and messages). The rest of the front end rarely changes what fix writes, and a file it left stale is
	// regenerated by the next landing that runs the step.
	conversionChange = except(either(under("convert/", "self/driver/skips", "stdlib/", "specs/", "self/check/"),
		trigger{about: "fix: self/driver/fix*.maxon, qualify.maxon, self/diag/codes.tsv, messages.tsv", matches: func(p string) bool {
			return strings.HasPrefix(p, "self/driver/fix") || p == "self/driver/qualify.maxon" || p == "self/diag/codes.tsv" || p == "self/diag/messages.tsv"
		}}), libraryOnlyWhy, libraryOnlyTables)
	interpretChange = except(under("specs/", "stdlib/", "convert/", "self/interp/", "self/driver/"), libraryOnlyWhy, libraryOnlyTables)
	// reachChange is the scan itself, which decides which modules of the library a program's compile parses: the scan of the
	// library's files and its index. A change of one is held to every spec test compiled as a user's program is
	// (specsUnsharedStep), where any other change is held to the ones that expect a compile error: the corpus compiles its
	// ordinary programs that way already.
	reachChange = under("self/project/libscan", "self/driver/libindex")
	// debugInfoChange is what the debug info step proves: the code and the frames the back end gives the locals of a program,
	// which an optimization that moves a value (a box made slots, a value made a register) changes, and the reader of the
	// sidecar and the step itself.
	debugInfoChange = under("self/opt/", "self/ir/", "self/backend/", "self/mxdbg/", "self/debugger/", "cmd/gate/debuginfo.go")
	// libraryChange is what the library's conversion reads: stdlib/ and the converter, builtins_gen.maxon's table among it,
	// which the library's conversion alone reads (libraryOnlyWhy), and the compiler's front end, whose diagnostics the
	// conversion's fix applies to the converted library (a change of the checker's typing changes the casts the fix adds). A
	// graduated file of stdlib/ counts too: the fix and the curves' generated tables compile the whole library.
	libraryChange = under("stdlib/", "convert/", gateSource+"/library/", gateSource+"/listing/", gateSource+"/sys/", "self/check/", "self/resolve/", "self/ast/", "self/syntax/", "self/diag/", "self/project/", "self/driver/")
	// generatorChange is a change to a generator (internal/, gen/) or to a file one reads outside it, or to a generated file
	// itself: the inputs are the ones the generators name by path.
	generatorChange = either(under("internal/", generatorsSource+"/"), trigger{about: "a generator's input or a *_gen.* file", matches: func(path string) bool {
		return slices.Contains(generatorInputs, path) || isGeneratedFile(path)
	}})
	// generatorsTestChange is what the tests of gen/ read: the generators and their inputs, and the sources whose calls of
	// libSystem functions gen/abi's test holds to the ABI table's imports.
	generatorsTestChange = either(generatorChange, under("runtime/", "self/backend/", "tests/runtime/"))
)

// libraryOnlyTables is the file that gen/builtin writes from the tables of built-ins, whose test of a name (isBuiltinName)
// the converter consults only for a source file of maxon's library (stdlib.ps1), never for
// a spec test: a change of it, whichever row, writes the same specs/. TestSpecConversionNeverReadsTheBuiltinTables holds the
// converter to that.
const libraryOnlyTables = "convert/builtins_gen.maxon"

const libraryOnlyWhy = "the specs' conversion never reads its tables, only the library's does"

// generatorInputs are the files outside internal/ and gen/ that a generator reads (the generators name them by path).
var generatorInputs = []string{
	"self/diag/codes.tsv", "self/diag/messages.tsv", "self/driver/skips.tsv", "self/syntax/Maxon.g4",
	"runtime/hashfold.maxon", "runtime/textops.maxon", "stdlib/files.txt", "self/backend/targets.tsv",
	"self/backend/x64.tsv", "self/backend/arm64.tsv", "self/ir/ops.tsv", "self/ir/commutative.tsv", "self/driver/cache.tsv", "runtime/unicode.tsv", "runtime/ucd/GraphemeBreakProperty.txt", "runtime/ucd/emoji-data.txt",
	"runtime/ucd/DerivedGeneralCategory.txt", "self/backend/abi.tsv",
	"self/opt/generic.rules", "self/opt/pressure.rules", "self/backend/x64.rules", "self/backend/arm64.rules",
	"self/ast/builtins_types.tsv", "runtime/ucd.maxon", "self/ir/runtime_entries.tsv", "self/ast/builtins_functions.tsv",
	"self/ast/builtins_library.tsv", "self/ast/builtins_raw.tsv",
}

// focusRule says when the focused gate runs a step: always, or when a changed path is one of the trigger's.
type focusRule struct {
	always bool
	when   trigger
}

var always = focusRule{always: true}

func when(t trigger) focusRule { return focusRule{when: t} }

// focusedRules are the steps of the gate's lists that the focused gate runs, by name, and when. The steps of the lists that
// are not here are left out.
var focusedRules = map[string]focusRule{
	"format":                     when(goChange),
	"go fix":                     when(goChange),
	"vet":                        when(goChange),
	"generators":                 when(generatorChange),
	"Go tests":                   when(goTestsChange),
	realGitStep:                  when(realGitChange),
	"compiler from the seed":     always,
	"envrun":                     always,
	"layout":                     always,
	singleLineIfStep:             always,
	"self":                       always,
	"converter":                  always,
	nightlyFuzzStep:              always,
	generatorsTestStep:           when(generatorsTestChange),
	gateTestStep:                 always,
	"runtime":                    always,
	"stdlib":                     always,
	"selftest":                   always,
	"corpus":                     always,
	"benchmarks compile":         when(benchmarksChange),
	hostSkippedStep:              when(hostSkippedChange),
	"specs":                      always,
	specsUnsharedStep:            always,
	"compiler reproduces itself": always,
	"behaviours":                 when(schedulerChange),
	"debug info":                 when(debugInfoChange),
	specsRegenerates:             when(conversionChange),
	"library regenerates":        when(libraryChange),
}

// vetSystems are the systems whose Go the focused gate vets: the three that CI's lanes build for.
var vetSystems = []string{"windows", "linux", "darwin"}

// focusedOptions are how a focused gate runs.
type focusedOptions struct {
	since string
	// maxonSpecs is maxon's specs directory, which the regeneration of specs/ reads.
	maxonSpecs string
	// maxonStdlib is maxon's stdlib directory, for the check that stdlib/ regenerates as committed.
	maxonStdlib string
	// interpret is whether the spec step runs the tests under the interpreter too.
	interpret bool
	// reach is whether the unshared spec step runs every test (reachChange), and not only those that expect a compile error.
	reach bool
}

// withChanged sets the options that the changed paths decide.
func (o focusedOptions) withChanged(changed []string) focusedOptions {
	o.interpret = len(matching(changed, interpretChange)) > 0
	o.reach = len(matching(changed, reachChange)) > 0
	return o
}

// candidate is a step of the lists and what the focused gate makes of it.
type candidate struct {
	step
	rule focusRule
	// ruled is whether the focused gate has a rule for the step: one without is left out.
	ruled bool
}

// focusedCandidates are every step of the gate's lists, in the order the focused gate runs them: the steps of check, then
// the suites' steps (with the regeneration of the specs in front of the spec step), then the proof that the compiler
// reproduces itself.
func focusedCandidates(h host, o focusedOptions) []candidate {
	compiler := abs(h.compiler("minimaxon"))
	run := suiteRun{h: h, compiler: compiler, onlyHostTarget: true, plainSpecs: !o.interpret, everySpecUnshared: o.reach}
	var steps []step
	steps = append(steps, checkSteps(h, vetSystems)...)
	suiteSteps, _ := run.steps()
	for _, s := range suiteSteps {
		if s.name == "specs" {
			steps = append(steps, step{specsRegenerates, func() error { return regenerateSpecsReporting(h, o.maxonSpecs) }})
		}
		steps = append(steps, s.step)
		if s.name == "benchmarks compile" {
			steps = append(steps, step{hostSkippedStep, func() error { return hostSkippedProgramsCompile(h, compiler, run.testArgs) }})
		}
	}
	steps = append(steps, chainStep(h))
	var all []candidate
	for _, s := range steps {
		rule, ok := focusedRules[s.name]
		all = append(all, candidate{s, rule, ok})
	}
	return all
}

// plannedStep is a step that a focused gate runs, and why.
type plannedStep struct {
	step
	why string
}

// plan chooses the steps from the candidates by the paths that changed. It gives what it runs, and the names of the steps
// with a rule that nothing changed calls for, each with what they would have needed, and of those with no rule.
func plan(all []candidate, changed []string, o focusedOptions) (run []plannedStep, notNeeded, leftOut []string) {
	for _, c := range all {
		switch {
		case !c.ruled:
			leftOut = append(leftOut, c.name)
		case c.rule.always:
			why := "always"
			if c.name == "specs" {
				why += specsInterpretWhy(changed, o.interpret)
			}
			if c.name == specsUnsharedStep {
				why += specsUnsharedWhy(changed, o.reach)
			}
			run = append(run, plannedStep{c.step, why})
		default:
			hit, ignored := matching(changed, c.rule.when), exempted(changed, c.rule.when)
			if len(hit) > 0 {
				run = append(run, plannedStep{c.step, "changed: " + summarize(hit) + notCounting(ignored, c.rule.when)})
			} else {
				notNeeded = append(notNeeded, c.name+" (needs a change under "+c.rule.when.about+")"+notCounting(ignored, c.rule.when))
			}
		}
	}
	return run, notNeeded, leftOut
}

func specsInterpretWhy(changed []string, interpret bool) string {
	ignored := notCounting(exempted(changed, interpretChange), interpretChange)
	if !interpret {
		return ", without --interpret: nothing under " + interpretChange.about + " changed" + ignored
	}
	return ", with --interpret: changed " + summarize(matching(changed, interpretChange)) + ignored
}

func specsUnsharedWhy(changed []string, reach bool) string {
	if !reach {
		return ", over the tests that expect a compile error: nothing under " + reachChange.about + " changed"
	}
	return ", over every test: changed " + summarize(matching(changed, reachChange))
}

// matching is the changed paths that the trigger's step reads.
func matching(changed []string, t trigger) []string {
	return slices.DeleteFunc(slices.Clone(changed), func(p string) bool { return !t.matches(p) || t.exempt != nil && t.exempt(p) })
}

// exempted is the changed paths of the trigger that its step does not read after all.
func exempted(changed []string, t trigger) []string {
	if t.exempt == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(changed), func(p string) bool { return !t.matches(p) || !t.exempt(p) })
}

// notCounting says, for the plan's line, which changed paths do not call for the step and why.
func notCounting(ignored []string, t trigger) string {
	if len(ignored) == 0 {
		return ""
	}
	return "; " + summarize(ignored) + " does not count: " + t.exemptWhy
}

// summarize names the first of the paths and counts the rest.
func summarize(paths []string) string {
	const shown = 3
	if len(paths) <= shown {
		return strings.Join(paths, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(paths[:shown], ", "), len(paths)-shown)
}

// generalized is the names of the steps with a target's name written <target> and each name once, so that the steps that are
// for each of the targets are one in a list.
func generalized(names []string) []string {
	var out []string
	for _, n := range names {
		for _, t := range targets {
			n = strings.ReplaceAll(n, t, "<target>")
		}
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// parseFocused reads the arguments of `check --focused`.
func parseFocused(args []string) (focusedOptions, error) {
	o := focusedOptions{maxonSpecs: os.Getenv(maxonSpecsEnv), maxonStdlib: os.Getenv(maxonStdlibVariable)}
	for _, a := range args {
		switch {
		case a == focusedFlag:
		case strings.HasPrefix(a, sinceFlag):
			o.since = strings.TrimPrefix(a, sinceFlag)
		case strings.HasPrefix(a, maxonSpecsFlag):
			o.maxonSpecs = strings.TrimPrefix(a, maxonSpecsFlag)
		case strings.HasPrefix(a, maxonStdlibFlag):
			o.maxonStdlib = strings.TrimPrefix(a, maxonStdlibFlag)
		default:
			return o, fmt.Errorf("check --focused: no argument %q: it takes %s<rev>, %s<dir> and %s<dir>", a, sinceFlag, maxonSpecsFlag, maxonStdlibFlag)
		}
	}
	return o, nil
}

// changedPaths are the files that the change touches against the revision: those of its commits, the working tree's
// uncommitted changes and the files that git does not know yet, as the repository's paths with slashes. Without a revision it
// is the merge base with origin/main, which is what a rebased tip adds to main.
func changedPaths(since string) (string, []string, error) {
	if since == "" {
		out, err := output(nil, "", "git", "merge-base", "origin/main", "HEAD")
		if err != nil {
			return "", nil, fmt.Errorf("%s: name the revision the change is made on with %s<rev>, or fetch origin/main", out, sinceFlag)
		}
		since = strings.TrimSpace(out)
	}
	diff, err := output(nil, "", "git", "diff", "--name-only", "--no-renames", since)
	if err != nil {
		return since, nil, fmt.Errorf("%s%w", diff, err)
	}
	untracked, err := output(nil, "", "git", "ls-files", "--others", "--exclude-standard")
	if err != nil {
		return since, nil, fmt.Errorf("%s%w", untracked, err)
	}
	var paths []string
	for line := range strings.FieldsSeq(diff + "\n" + untracked) {
		if !slices.Contains(paths, line) {
			paths = append(paths, line)
		}
	}
	slices.Sort(paths)
	return since, paths, nil
}

// mainCINote says what main's last finished CI run ended as, and for a red one that it is a note and not a stop: the owner's
// rule is that a landing goes ahead on a red main whose red has a known cause and an owner. A failure to ask is a note too.
func mainCINote() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", "run", "list", "--branch", "main", "--status", "completed", "--limit", "1", "--json", "conclusion,headSha,workflowName,url")
	text, err := cmd.Output()
	var runs []struct {
		Conclusion   string `json:"conclusion"`
		HeadSha      string `json:"headSha"`
		WorkflowName string `json:"workflowName"`
		URL          string `json:"url"`
	}
	if err == nil {
		err = json.Unmarshal(text, &runs)
	}
	if err == nil && len(runs) == 0 {
		err = errors.New("no finished run")
	}
	if err != nil {
		fmt.Printf("NOTE: main's last finished CI run is not known (gh run list: %v): look it up before the report\n", err)
		return
	}
	r := runs[0]
	short := r.HeadSha
	if len(short) > 8 {
		short = short[:8]
	}
	if r.Conclusion == "success" {
		fmt.Printf("main's last finished CI run: %s %s (%s)\n", short, r.Conclusion, r.WorkflowName)
		return
	}
	fmt.Printf("NOTE: main is red: its last finished CI run is %s %s (%s, %s); a red main with a known owner does not stop a landing: name what is red and who has it in the report, and hold only if nobody owns it or this change touches what fails\n", short, r.Conclusion, r.WorkflowName, r.URL)
}

// regenerateSpecsReporting is `gate specs`, which says in a line what its run counted (the runner's list of the failures of
// the tests that are not listed is some thousand lines) and what failed it, then the files it changed in specs/, which are
// the change's to commit.
func regenerateSpecsReporting(h host, maxonSpecs string) error {
	out, replayed, err := regeneratedSpecs(h, maxonSpecs, false)
	if counts := specCounts.FindString(out); counts != "" {
		line := fmt.Sprintf("specs regenerated: %s; %d new, %d dropped", counts, len(specNew.FindAllString(out, -1)), len(specDropped.FindAllString(out, -1)))
		if scoped, scopedErr := listedScopedCount(); scopedErr != nil {
			err = errors.Join(err, scopedErr)
		} else {
			line += "; " + scoped
		}
		fmt.Println(line)
	}
	if replayed != "" {
		fmt.Println(replayed)
	}
	if err != nil {
		if lost := specLost.FindAllString(out, -1); len(lost) > 0 {
			fmt.Println(strings.Join(lost, "\n"))
		} else {
			lines := strings.Split(strings.TrimSpace(out), "\n")
			fmt.Println(strings.Join(lines[max(0, len(lines)-20):], "\n"))
		}
	}
	if changes, _ := output(nil, "", "git", "status", "--short", "--", "specs"); strings.TrimSpace(changes) != "" {
		fmt.Printf("NOTE: the regeneration left these files of specs/ differing from the commit, which the landing carries:\n%s", changes)
	}
	return err
}

// focusedGate is `check --focused`: it chooses the steps from the paths that changed, runs them and says how long each took.
func focusedGate(h host, args []string) error {
	o, err := parseFocused(args)
	if err != nil {
		return err
	}
	// The other targets' executables are CI's, and a focused gate asks nothing of WSL to find that out.
	h = h.ownTargetOnly()
	pinHashSeed()
	mainCINote()
	since, changed, err := changedPaths(o.since)
	if err != nil {
		return err
	}
	o = o.withChanged(changed)
	chosen, notNeeded, leftOut := plan(focusedCandidates(h, o), changed, o)
	fmt.Printf("focused gate on %s since %s: %d changed paths\n", head(), shortRev(since), len(changed))
	for _, p := range chosen {
		fmt.Printf("  run  %-28s %s\n", p.name, p.why)
	}
	for _, n := range notNeeded {
		fmt.Printf("  skip %s\n", n)
	}
	fmt.Printf("left out, as CI runs them: %s\n", strings.Join(generalized(leftOut), ", "))
	if err := requireMaxon(chosen, o); err != nil {
		return err
	}
	var steps []step
	for _, p := range chosen {
		steps = append(steps, p.step)
	}
	err = runSteps(steps)
	printFocusedTimes()
	if err == nil {
		fmt.Println("focused gate passed")
	}
	return err
}

// requireMaxonSpecs refuses the regeneration of specs/ when maxon's specs directory is not named.
func requireMaxonSpecs(o focusedOptions) error {
	if !isDir(o.maxonSpecs) {
		return fmt.Errorf("the change calls for the regeneration of specs/: name maxon's specs directory with %s<dir> or %s (%q is not a directory)", maxonSpecsFlag, maxonSpecsEnv, o.maxonSpecs)
	}
	return nil
}

// requireMaxon refuses a run before it starts when a chosen step reads maxon's checkout and none is named: skipping the step
// would pass a gate that did not hold what the change touched.
func requireMaxon(chosen []plannedStep, o focusedOptions) error {
	needs := func(name string) bool {
		return slices.ContainsFunc(chosen, func(p plannedStep) bool { return p.name == name })
	}
	if needs(specsRegenerates) {
		if err := requireMaxonSpecs(o); err != nil {
			return err
		}
	}
	if needs("library regenerates") {
		if !isDir(o.maxonStdlib) {
			return fmt.Errorf("the change calls for the check that stdlib/ regenerates: name maxon's stdlib directory with %s<dir> or %s (%q is not a directory)", maxonStdlibFlag, maxonStdlibVariable, o.maxonStdlib)
		}
		// The step is the full gate's, which reads the directory from the environment.
		return os.Setenv(maxonStdlibVariable, o.maxonStdlib)
	}
	return nil
}

func head() string {
	out, err := output(nil, "", "git", "rev-parse", "--short=8", "HEAD")
	if err != nil {
		return "HEAD"
	}
	return strings.TrimSpace(out)
}

func shortRev(rev string) string {
	if len(rev) > 8 && !strings.ContainsAny(rev, "~^@:") {
		return rev[:8]
	}
	return rev
}

// printFocusedTimes ends the run with its total and slowest steps, and the time of each step in the order they ran.
func printFocusedTimes() {
	var all []string
	for _, s := range stepTimes {
		all = append(all, fmt.Sprintf("%s %.0f", s.name, s.elapsed.Seconds()))
	}
	fmt.Printf("gate time: total %.1f min; slowest: %s\n", sinceRun().Minutes(), strings.Join(slowestSteps(2), ", "))
	fmt.Printf("step times (s): %s\n", strings.Join(all, "; "))
}

// slowestSteps names the n longest steps run so far, each with its time, the longest first.
func slowestSteps(n int) []string {
	slowest := slices.Clone(stepTimes)
	slices.SortStableFunc(slowest, func(a, b stepTime) int { return int(b.elapsed - a.elapsed) })
	var top []string
	for _, s := range slowest[:min(n, len(slowest))] {
		top = append(top, fmt.Sprintf("%s %.1f min", s.name, s.elapsed.Minutes()))
	}
	return top
}

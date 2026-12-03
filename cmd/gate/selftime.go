package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// `gate selftime` records how long the compiler takes to build self/, so that the cost of the compiler's own build is on record
// at every landing (`gate land` runs it after a push that changes the compiler, land.go) and not only when somebody remembers.
// It builds self/ with the seed (C1), with C1 (C2) and with C2 once more, each without the build cache, and appends a row to
// docs/self-compile-times.md. A row holds the lines of self/, the three wall times, the size of C2's code, the peaks of the
// memory of C2's build, the host and C2's rebuild with a warm cache after one module is touched (timeCachedRebuild), which is the machine's name and its target: the times of two machines are not comparable, even of
// one target, and the watch (selftimewatch.go) compares a machine only with itself. The numbers are a record and not a benchmark, except that C2's time is the best of selfTimeRuns builds.

const (
	selfTimeCommand = "selftime"
	treeFlag        = "--tree="
	commitFlag      = "--commit="
	noteFlag        = "--note="
	tableFlag       = "--table="
)

// selfTimeUsage is what a refused argument is told the arguments are.
const selfTimeUsage = treeFlag + "<dir> " + commitFlag + "<rev> " + noteFlag + "<text> " + tableFlag + "<file>"

// selfTimeMachineVariable names the machine of the rows when it is set, in place of the machine's hostname: a cloud container, whose
// hostname is different every time, is `cloud` in every row.
const selfTimeMachineVariable = "MAXON_SELFTIME_MACHINE"

// selfTimeMachine is the name that the machine's rows carry: the variable's value when it is set, else the hostname, lowercased,
// with each run of blanks one hyphen and no bar, which a name in a cell could not hold. The lookup and the hostname are the
// system's, which a test replaces.
func selfTimeMachine(lookup func(string) string, hostname func() (string, error)) (string, error) {
	name := lookup(selfTimeMachineVariable)
	if name == "" {
		var err error
		if name, err = hostname(); err != nil {
			return "", fmt.Errorf("selftime: the machine's name is not known (%w): set %s", err, selfTimeMachineVariable)
		}
	}
	name = strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(name, cellSeparator, "-")), "-"))
	if name == "" {
		return "", fmt.Errorf("selftime: the machine's name is empty: set %s", selfTimeMachineVariable)
	}
	return name, nil
}

// selfTimeRuns is how many times C2 builds self/, of which the fastest is the row's C2 time.
const selfTimeRuns = 3

// isSelfTimes is whether the path (with slashes) is the table of the rows.
func isSelfTimes(path string) bool { return path == selfTimesPath }

// selfTimeTrigger is what a landing changes to have the build of self/ on its commit timed: the compiler and its runtime, but not the
// skip table, whose rows say which spec tests run and change no code of the compiler. A landing of specs, tools or documents has no
// effect on the time of the build.
var selfTimeTrigger = except(under("self/", "runtime/"), "a row of the skip table changes no code of the compiler", skipTable)

// callsForSelfTime is whether the files that a landing changes call for a timing of the build.
func callsForSelfTime(changed []string) bool { return len(matching(changed, selfTimeTrigger)) > 0 }

// tableMode is the mode a table of rows is written with, which an existing file keeps.
const tableMode = 0o644

// selfTimeOptions are the arguments of `gate selftime`.
type selfTimeOptions struct {
	// tree is the checkout whose self/ is built, with its own seed, runtime/ and stdlib/: the repository's own by default. A
	// measurement of an older commit is made in a worktree of it.
	tree string
	// commit is the revision of the tree that the row is for (HEAD by default), and note is what the row says of it (its subject).
	commit, note string
	// table is the file the row is written to.
	table string
}

func parseSelfTime(args []string) (selfTimeOptions, error) {
	o := selfTimeOptions{tree: ".", commit: landHead, table: selfTimesPath}
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, treeFlag):
			o.tree = fromLaunchDir(strings.TrimPrefix(a, treeFlag))
		case strings.HasPrefix(a, commitFlag):
			o.commit = strings.TrimPrefix(a, commitFlag)
		case strings.HasPrefix(a, noteFlag):
			o.note = strings.TrimPrefix(a, noteFlag)
		case strings.HasPrefix(a, tableFlag):
			o.table = fromLaunchDir(strings.TrimPrefix(a, tableFlag))
		default:
			return o, fmt.Errorf("selftime: no argument %q: it takes %s", a, selfTimeUsage)
		}
	}
	return o, nil
}

// selfTimeMain is `gate selftime`: it measures, writes the row and says it.
func selfTimeMain(h host, args []string) error {
	o, err := parseSelfTime(args)
	if err != nil {
		return err
	}
	// The table is read before the builds, which take a while to end in a file that cannot take their row.
	if err := checkSelfTimeTable(o.table); err != nil {
		return err
	}
	record, err := measureSelfTime(context.Background(), h, o, os.Stdout)
	if err != nil {
		return err
	}
	watch, err := recordSelfTime(o.table, &record)
	if err != nil {
		return err
	}
	fmt.Println(record.row())
	if text := watch.text(); text != "" {
		fmt.Println(text)
	}
	return nil
}

// memoryPeaks are the most memory a process held, in bytes, 0 for one that the system does not tell.
type memoryPeaks struct {
	// resident is the most physical memory it held at once: its peak working set on Windows, its maximum resident set elsewhere.
	resident uint64
	// commit is the most it had committed, which only Windows tells.
	commit uint64
}

// buildTime is a build of self/ as it was measured.
type buildTime struct {
	elapsed time.Duration
	memoryPeaks
}

// selfBuilder runs the compiler on self/ of the tree, uncached, and writes the executable to output.
type selfBuilder func(tree, compiler, output string) (buildTime, error)

// codeSizer is the size of the code of an executable.
type codeSizer func(executable string) (uint64, error)

// measureSelfTime builds self/ of the options' tree with the seed, C1 and C2, and gives the record of the builds: everything but
// the watch. The caller holds the machine's lock of the heavy commands, which the builds take every core of.
func measureSelfTime(ctx context.Context, h host, o selfTimeOptions, out io.Writer) (selfTimeRecord, error) {
	o.tree = abs(o.tree)
	git := landGit{dir: o.tree}
	info, err := git.run(ctx, "log", "-1", "--abbrev="+tipAbbrev, "--format=%h%n%cs%n%s", o.commit)
	if err != nil {
		return selfTimeRecord{}, err
	}
	commit, rest, _ := strings.Cut(info, "\n")
	date, subject, _ := strings.Cut(rest, "\n")
	if o.note == "" {
		o.note = subject
	}
	lines, err := countSelfLines(o.tree)
	if err != nil {
		return selfTimeRecord{}, err
	}
	machine, err := selfTimeMachine(os.Getenv, os.Hostname)
	if err != nil {
		return selfTimeRecord{}, err
	}
	// The compilers that self/ builds find runtime/ and stdlib/ by walking up from their own executable: they are built inside the tree.
	work := filepath.Join(o.tree, binDirName, fmt.Sprintf("selftime-%d", os.Getpid()))
	if err := os.MkdirAll(work, 0o755); err != nil {
		return selfTimeRecord{}, err
	}
	defer os.RemoveAll(work)
	// gate/ is built before the measurement, which it would otherwise take part in.
	gate, err := gateProgram(h)
	if err != nil {
		return selfTimeRecord{}, err
	}
	if err := checkQuietMachine(); err != nil {
		return selfTimeRecord{}, err
	}
	watch := watchQuietMachine()
	builds, err := timeSelfBuilds(selfTimeTools{tree: o.tree, seed: filepath.Join(o.tree, h.seed), work: work, exe: h.exe, build: buildSelf, size: codeSize, rebuild: timeCachedRebuild(gate), out: out})
	if quietErr := watch.stop(); quietErr != nil {
		return selfTimeRecord{}, quietErr
	}
	if err != nil {
		return selfTimeRecord{}, err
	}
	builds.date, builds.commit, builds.note, builds.host, builds.lines = date, commit, o.note, hostCell(machine, h.target), lines
	return builds, nil
}

// selfTimeTools is what the builds of a measurement are made with, which a test replaces.
type selfTimeTools struct {
	tree, seed, work, exe string
	build                 selfBuilder
	size                  codeSizer
	rebuild               cachedRebuilder
	out                   io.Writer
}

// timeSelfBuilds is the seed's build of self/ into C1, C1's into C2, and C2's selfTimeRuns builds of it, the fastest of which is
// the row's. A compiler that cannot build self/ leaves its own cell and the cells after it empty, as the first rows have them,
// except the seed, whose failure is the repository's.
func timeSelfBuilds(t selfTimeTools) (selfTimeRecord, error) {
	var record selfTimeRecord
	c1, c2, c3 := filepath.Join(t.work, "c1"+t.exe), filepath.Join(t.work, "c2"+t.exe), filepath.Join(t.work, "c3"+t.exe)
	bySeed, err := t.build(t.tree, t.seed, c1)
	if err != nil {
		return record, fmt.Errorf("selftime: the seed does not build self/: %w", err)
	}
	record.seed = bySeed.elapsed
	fmt.Fprintf(t.out, "the seed builds self/ in %d ms\n", bySeed.elapsed.Milliseconds())
	byC1, err := t.build(t.tree, c1, c2)
	if err != nil {
		fmt.Fprintf(t.out, "selftime: C1 does not build self/: %v\n", err)
		return record, nil
	}
	record.c1 = byC1.elapsed
	fmt.Fprintf(t.out, "C1 builds self/ in %d ms\n", byC1.elapsed.Milliseconds())
	var best buildTime
	for run := 1; run <= selfTimeRuns; run++ {
		byC2, err := t.build(t.tree, c2, c3)
		if err != nil {
			fmt.Fprintf(t.out, "selftime: C2 does not build self/: %v\n", err)
			return record, nil
		}
		fmt.Fprintf(t.out, "C2 builds self/ in %d ms (run %d of %d)\n", byC2.elapsed.Milliseconds(), run, selfTimeRuns)
		if run == 1 || byC2.elapsed < best.elapsed {
			best = byC2
		}
	}
	record.c2, record.peakResident, record.peakCommit = best.elapsed, best.resident, best.commit
	if record.textBytes, err = t.size(c2); err != nil {
		return record, fmt.Errorf("selftime: %w", err)
	}
	cached, err := t.rebuild(t.tree, c2, t.out)
	if err != nil {
		fmt.Fprintf(t.out, "selftime: C2 does not rebuild self/ with its cache: %v\n", err)
		return record, nil
	}
	record.cached = cached
	return record, nil
}

// cachedRebuilder is the best time of the compiler rebuilding self/ of the tree with a warm build cache after one module's source
// is touched.
type cachedRebuilder func(tree, compiler string, out io.Writer) (time.Duration, error)

// cachedModule is the module whose touch the Cached column times: one in the middle of the graph, which the back end and the
// driver name and which names the front end, so that the rebuild compiles it again and links every module.
const cachedModule = "check"

// timeCachedRebuild is the cached rebuilder of gate/ (gate cachedrebuild, gate/selftouch): it builds self/ in a copy of the tree
// with a build cache of the copy's own, which fills it, then touches cachedModule and builds again, selfTimeRuns times, says
// each rebuild and gives the fastest.
func timeCachedRebuild(gate string) cachedRebuilder {
	return func(tree, compiler string, out io.Writer) (time.Duration, error) {
		said, err := output(nil, "", gate, cachedRebuildCommand, tree, compiler, cachedModule, strconv.Itoa(selfTimeRuns))
		if err != nil {
			return 0, fmt.Errorf("%w\n%s", err, said)
		}
		body := strings.TrimSuffix(said, "\n")
		runs, last := "", body
		if i := strings.LastIndex(body, "\n"); i >= 0 {
			runs, last = body[:i+1], body[i+1:]
		}
		nanos, ok := strings.CutPrefix(last, cachedRebuildBest)
		best, err := strconv.ParseInt(nanos, 10, 64)
		if !ok || err != nil {
			return 0, fmt.Errorf("gate %s: no line %q<nanoseconds> ends\n%s", cachedRebuildCommand, cachedRebuildBest, said)
		}
		fmt.Fprint(out, runs)
		return time.Duration(best), nil
	}
}

// cachedRebuildBest starts the last line of gate cachedrebuild, which gives the fastest rebuild in nanoseconds.
const cachedRebuildBest = "best "

// buildSelf is the builder of a measurement: the compiler as a process, its wall time and the peaks of its memory.
func buildSelf(tree, compiler, output string) (buildTime, error) {
	args, err := selfBuildArgs(compiler, output)
	if err != nil {
		return buildTime{}, err
	}
	cmd := exec.Command(compiler, args...)
	cmd.Dir = tree
	cmd.Env = append(os.Environ(), cacheVariable+"=off")
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	start := gateClock.mark()
	peaks, err := runMeasured(cmd)
	elapsed := gateClock.working(start)
	if err != nil {
		return buildTime{}, fmt.Errorf("%s build self: %w\n%s", compiler, err, log.String())
	}
	if !isFile(output) {
		return buildTime{}, fmt.Errorf("%s build self wrote no %s", compiler, output)
	}
	return buildTime{elapsed, peaks}, nil
}

// countSelfLines is the lines of the tree's self/ that are not blank, which is what the rows have counted since the first.
func countSelfLines(tree string) (int, error) {
	lines := 0
	root := filepath.Join(tree, "self")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && skipsProducts(d, path, root) {
			return filepath.SkipDir
		}
		if err != nil || d.IsDir() || filepath.Ext(path) != ".maxon" {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		lines += countNonBlankLines(string(data))
		return nil
	})
	return lines, err
}

func countNonBlankLines(text string) int {
	n := 0
	for line := range strings.Lines(text) {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n
}

// checkSelfTimeTable fails when the file cannot take a row: it is missing or has no table of rows, or has a row that is not read.
func checkSelfTimeTable(table string) error {
	text, err := os.ReadFile(table)
	if err != nil {
		return err
	}
	if _, err := readSelfTimeRows(string(text)); err != nil {
		return fmt.Errorf("%s: %w", table, err)
	}
	return nil
}

// recordSelfTime marks the record by the watch against the table's rows and writes its row into the table, in the order of the
// dates and in place of the row of its commit that a measurement made before.
func recordSelfTime(table string, record *selfTimeRecord) (selfTimeWatch, error) {
	text, err := os.ReadFile(table)
	if err != nil {
		return selfTimeWatch{}, err
	}
	rows, err := readSelfTimeRows(string(text))
	if err != nil {
		return selfTimeWatch{}, fmt.Errorf("%s: %w", table, err)
	}
	watch := watchSelfTime(rows, *record)
	record.watch = watch.cell
	updated, err := insertSelfTimeRow(string(text), *record)
	if err != nil {
		return selfTimeWatch{}, fmt.Errorf("%s: %w", table, err)
	}
	return watch, os.WriteFile(table, []byte(updated), tableMode)
}

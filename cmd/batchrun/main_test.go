package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// childVariable makes the test binary behave as an executable of a batch, which the rows of these tests run: the value says
// what it does.
const childVariable = "BATCHRUN_TEST_CHILD"

const (
	childQuiet = "quiet"
	// childWrites has the executable write a file of a fixed name in its working directory, and read it back after the time that
	// a run of the same name beside it has to overwrite it, as a program that uses fixed file names does.
	childWrites = "writes"
	// childOverwriteTime is that time.
	childOverwriteTime = 150 * time.Millisecond
)

func TestMain(m *testing.M) {
	switch os.Getenv(childVariable) {
	case "":
		os.Exit(m.Run())
	case childQuiet:
		os.Exit(0)
	case childWrites:
		os.Exit(writesAFixedName())
	}
	fmt.Fprintln(os.Stderr, "an unknown child", os.Getenv(childVariable))
	os.Exit(3)
}

// fixedName is the file that the child of childWrites writes.
const fixedName = "shared.txt"

func writesAFixedName() int {
	dir, err := os.Getwd()
	if err != nil {
		return 4
	}
	mine := os.Getenv(workerCountVariable) + "/" + strconv.Itoa(os.Getpid())
	if err := os.WriteFile(fixedName, []byte(mine), 0o644); err != nil {
		return 5
	}
	time.Sleep(childOverwriteTime)
	got, err := os.ReadFile(fixedName)
	if err != nil {
		return 6
	}
	fmt.Printf("dir=%s own=%t temp=%t\n", dir, string(got) == mine, samePlace(os.TempDir(), dir))
	return 0
}

// samePlace is whether two paths name the same directory. They are compared by the directory each resolves to, since one
// directory has several names: on macOS the temporary directory is given under /var and the working directory is
// reported under /private/var, which /var links to. A path that cannot be resolved is compared as it is cleaned. Only
// Windows, whose file names do not differ by case, compares without regard to it; elsewhere two names that differ in case
// are two directories.
func samePlace(a, b string) bool {
	a, b = resolved(a), resolved(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func resolved(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return filepath.Clean(real)
	}
	return filepath.Clean(path)
}

// newStage is an empty stage, and the directory the test runs in, where a program that writes beside the batch would leave
// its files.
func newStage(t *testing.T) string {
	t.Helper()
	t.Chdir(t.TempDir())
	return filepath.Join(t.TempDir(), "stage")
}

// asRow has the test binary stand for an executable under the worker count (or none, for "") when a row of it is recorded or
// replayed, as the environment of the test runner's runner gives it.
func asRow(t *testing.T, kind, workers string) {
	t.Helper()
	t.Setenv(childVariable, kind)
	if workers == "" {
		t.Setenv(workerCountVariable, "")
	} else {
		t.Setenv(workerCountVariable, workers)
	}
}

func testExecutable(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return exe
}

// asked are the worker counts of the runs that the test runner asks for of one executable when its runs all pass: each of the
// counts in turn, runs times each, or the runner's own count (the empty one) when it has none.
func asked(counts []string, runs int) []string {
	if len(counts) == 0 {
		counts = []string{""}
	}
	var all []string
	for _, count := range counts {
		for range runs {
			all = append(all, count)
		}
	}
	return all
}

// recordRuns records each of the runs, as the runner starts the runner command for each.
func recordRuns(t *testing.T, stage string, runs []string) {
	t.Helper()
	for _, workers := range runs {
		asRow(t, childQuiet, workers)
		if err := record([]string{stage, testExecutable(t)}); err != nil {
			t.Fatalf("record under %q: %v", workers, err)
		}
	}
}

// replayRuns replays each of the runs, and gives the error of each that no result answers.
func replayRuns(t *testing.T, stage string, runs []string) []error {
	t.Helper()
	var missing []error
	for _, workers := range runs {
		asRow(t, childQuiet, workers)
		code, err := replay([]string{stage, testExecutable(t)})
		if err == nil && code != 0 {
			t.Fatalf("replay under %q exited %d", workers, code)
		}
		if err != nil {
			missing = append(missing, err)
		}
	}
	return missing
}

func runStage(t *testing.T, stage string, args ...string) {
	t.Helper()
	if err := run(append(args, stage)); err != nil {
		t.Fatal(err)
	}
}

// The settings of the runs of the test runner that differ in what they ask for: a program that runs once under the runner's own
// count (the corpus), one that schedules behaviours and runs twice (the corpus again), and the runs of the behaviours of the
// gate, under one count and under several, each repeated, which are the runs that the staging once left out.
var askedSettings = []struct {
	name   string
	counts []string
	runs   int
}{
	{"one run under the runner's count", nil, 1},
	{"repeated runs under the runner's count", nil, 2},
	{"repeated runs under one count", []string{"1"}, 2},
	{"one run under each of several counts", []string{"1", "2", "4"}, 1},
	{"repeated runs under each of several counts", []string{"1", "2", "4"}, 2},
}

// A replay gets an answer for every run of the test runner that the same flags ask for when every run before it passed, which a
// replay of results that pass does, if the recording asked for them all too (the runner does when it is told that it records,
// --runner-records, since what its runner gives back is no result and every run of it fails).
func TestEveryRunAReplayAsksForIsInTheStagedBatch(t *testing.T) {
	for _, setting := range askedSettings {
		t.Run(setting.name, func(t *testing.T) {
			stage := newStage(t)
			runs := asked(setting.counts, setting.runs)
			recordRuns(t, stage, runs)
			asRow(t, childQuiet, "")
			runStage(t, stage, "-repeat", strconv.Itoa(setting.runs))
			if missing := replayRuns(t, stage, runs); len(missing) > 0 {
				t.Fatalf("%d runs of a replay have no result: %v", len(missing), missing)
			}
		})
	}
}

// What the staging once did: a run that fails ends the runs of the runner, and every run of a recording fails, so each
// executable was kept under its first count alone, and a replay, whose first run passed, asked for the second.
func TestARecordingThatStopsAtItsFirstRunLeavesTheReplayRunsWithoutResults(t *testing.T) {
	stage := newStage(t)
	counts := []string{"1", "2", "4"}
	recordRuns(t, stage, asked(counts, 2)[:1])
	asRow(t, childQuiet, "")
	runStage(t, stage)
	missing := replayRuns(t, stage, asked(counts, 2))
	// Every run of the counts after the first has no row; the first count's two runs are answered, as `run` repeats a row.
	if len(missing) != 4 {
		t.Fatalf("%d runs have no result, want the 4 runs under counts 2 and 4: %v", len(missing), missing)
	}
}

// Two runs of programs that write a file of one fixed name must not write the same file: the rows are run at once, each in
// a directory of its own that is removed after it.
func TestTwoRowsOfOneTestDoNotShareAWorkingDirectory(t *testing.T) {
	stage := newStage(t)
	workers := asked([]string{"1", "2", "4"}, 2)
	for _, count := range workers {
		asRow(t, childWrites, count)
		if err := record([]string{stage, testExecutable(t)}); err != nil {
			t.Fatal(err)
		}
	}
	asRow(t, childWrites, "")
	runStage(t, stage, "-j", strconv.Itoa(len(workers)), "-repeat", "2")
	outputs, err := filepath.Glob(filepath.Join(stage, "out", "*.stdout"))
	if err != nil || len(outputs) != len(workers) {
		t.Fatalf("%d outputs (%v), want %d", len(outputs), err, len(workers))
	}
	dirs := map[string]bool{}
	for _, output := range outputs {
		text, err := os.ReadFile(output)
		if err != nil {
			t.Fatal(err)
		}
		line := strings.TrimSpace(string(text))
		dir, rest, ok := strings.Cut(strings.TrimPrefix(line, "dir="), " own=")
		if !ok || rest != "true temp=true" {
			t.Errorf("%s says %q: the file it wrote was not the one it read back, or its temporary directory is not its own", filepath.Base(output), line)
		}
		dirs[dir] = true
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Errorf("the working directory %s of %s is still there (%v)", dir, filepath.Base(output), err)
		}
	}
	if len(dirs) != len(workers) {
		t.Errorf("%d rows ran in %d directories, want one each: %v", len(workers), len(dirs), dirs)
	}
	if _, err := os.Stat(filepath.Join(stage, workDir)); !os.IsNotExist(err) {
		t.Errorf("the stage keeps its directory of working directories (%v)", err)
	}
	if _, err := os.Stat(fixedName); !os.IsNotExist(err) {
		t.Errorf("a row wrote %s where batchrun runs (%v)", fixedName, err)
	}
}

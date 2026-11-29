package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The timing of a landing is tried on the fake repository, with a measurement that answers at once: no test builds a compiler.

// selfTimeLanding is a landing of a branch that changes the files, with the timing given by the test.
type selfTimeLanding struct {
	*landing
	repo *fakeRepo
	out  *bytes.Buffer
	// table is the file the rows are written to.
	table string
	// measured counts the measurements, and lockDuring is the landing lock's message while the last one ran.
	measured   int
	lockDuring string
	// during runs while a measurement does, as another machine's landing does.
	during func()
	// failure is what the measurement fails with, nil for none.
	failure error
	// panics is what the measurement panics with, nil for none, and block holds it until the channel is closed.
	panics any
	block  chan struct{}
}

// newSelfTimeLanding is a landing of a branch with one commit that changes the files, and a table of the rows.
func newSelfTimeLanding(t *testing.T, record selfTimeRecord, history []selfTimeRecord, files ...string) *selfTimeLanding {
	t.Helper()
	repo := newFakeRepo()
	repo.branchWith("feature", featureSubject, files...)
	var rows []string
	for _, h := range history {
		rows = append(rows, h.row())
	}
	table := filepath.Join(t.TempDir(), "times.md")
	if err := os.WriteFile(table, []byte(tableOf(rows...)), tableMode); err != nil {
		t.Fatal(err)
	}
	l, out := newTestLanding(repo, landOptions{gated: true})
	s := &selfTimeLanding{landing: l, repo: repo, out: out, table: table}
	l.selfTime = &selfTimer{
		measure: func(context.Context) (selfTimeRecord, error) {
			s.measured++
			s.lockDuring = repo.lockText()
			if s.during != nil {
				s.during()
			}
			if s.block != nil {
				<-s.block
			}
			if s.panics != nil {
				panic(s.panics)
			}
			return record, s.failure
		},
		record: func(r *selfTimeRecord) (selfTimeWatch, error) { return recordSelfTime(table, r) },
	}
	return s
}

// at is a record of the machine eric-pc for the commit, of 190000 lines and the C2 time.
func at(commit string, c2 time.Duration) selfTimeRecord {
	return rowOf("eric-pc x64-windows", "2026-11-29", commit, 190000, c2)
}

// landedLine is the line of the output that starts with Landed.
func landedLine(out *bytes.Buffer) string {
	for line := range strings.Lines(out.String()) {
		if strings.HasPrefix(line, "Landed: ") {
			return line
		}
	}
	return ""
}

func TestLandingTimesTheBuildAfterThePushWithoutTheLandingLock(t *testing.T) {
	s := newSelfTimeLanding(t, at("aaaaaaaa", 2259*time.Millisecond), nil, "self/check/a.maxon")
	if err := s.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, s.out)
	}
	if s.measured != 1 || s.lockDuring != "" {
		t.Errorf("%d measurements, and the landing lock was %q while one ran: it is held for no timing", s.measured, s.lockDuring)
	}
	if subjects := s.repo.mainSubjects(); len(subjects) != 3 || subjects[1] != featureSubject || !strings.HasPrefix(subjects[0], "Self compile time of aaaaaaaa: C2 2259 ms on eric-pc x64-windows") {
		t.Errorf("main is %v: the landing and then a commit of the row", subjects)
	}
	if tip := s.repo.mainTip(); !slices.Equal(tip.paths, []string{selfTimesPath}) {
		t.Errorf("the row's commit changes %v, want the table alone", tip.paths)
	}
	text, err := os.ReadFile(s.table)
	if err != nil || !strings.Contains(string(text), at("aaaaaaaa", 2259*time.Millisecond).row()) {
		t.Errorf("the row is not in the table (%v):\n%s", err, text)
	}
	line := landedLine(s.out)
	for _, want := range []string{"Landed: " + featureSubject, "self compile C2 2259 ms on eric-pc x64-windows", "11.9 ms per 1000 lines", "its row is on main"} {
		if !strings.Contains(line, want) {
			t.Errorf("the Landed line lacks %q:\n%s", want, s.out)
		}
	}
	if strings.Contains(line, "WATCH") {
		t.Errorf("a first row is marked:\n%s", line)
	}
	if msg := s.repo.lockText(); msg != "" {
		t.Errorf("the lock is still held: %q", msg)
	}
	// The lock is taken for the landing's push and for the row's, and the timing, between the two, is outside both.
	if s.repo.lockPushes.Load() < 2 {
		t.Errorf("the lock was pushed %d times: the row's push should have had it", s.repo.lockPushes.Load())
	}
}

func TestLandingTimesOnlyWhatChangesTheCompiler(t *testing.T) {
	for _, c := range []struct {
		name  string
		files []string
		want  int
	}{
		{"the compiler", []string{"self/ir/a.maxon"}, 1},
		{"the runtime", []string{"runtime/alloc.maxon"}, 1},
		{"specs only", []string{"specs/passed.txt", "specs/abs.md"}, 0},
		{"the skip table", []string{skipTable}, 0},
		{"the gate", []string{"cmd/gate/land.go"}, 0},
		{"documents", []string{"docs/a.md", "README.md"}, 0},
		{"the library", []string{"stdlib/text/a.maxon"}, 0},
	} {
		s := newSelfTimeLanding(t, at("aaaaaaaa", 2000*time.Millisecond), nil, c.files...)
		if err := s.run(testCtx); err != nil {
			t.Fatalf("%s: %v\n%s", c.name, err, s.out)
		}
		if s.measured != c.want {
			t.Errorf("%s: %d measurements, want %d", c.name, s.measured, c.want)
		}
		if got := strings.Contains(landedLine(s.out), "self compile"); got != (c.want == 1) {
			t.Errorf("%s: the Landed line says of the timing %v:\n%s", c.name, got, s.out)
		}
		if n := len(s.repo.mainSubjects()); n != 2+c.want {
			t.Errorf("%s: main has %d commits, the landing's and the base and the row's when it is timed", c.name, n)
		}
	}
}

func TestADryRunTimesNothing(t *testing.T) {
	s := newSelfTimeLanding(t, at("aaaaaaaa", 2000*time.Millisecond), nil, "self/ir/a.maxon")
	s.opts.dryRun = true
	if err := s.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, s.out)
	}
	if s.measured != 0 || len(s.repo.mainSubjects()) != 1 {
		t.Errorf("a dry run measured %d times and main is %v", s.measured, s.repo.mainSubjects())
	}
}

func TestTheRowIsRebasedOverWhatMainGainedDuringTheTiming(t *testing.T) {
	s := newSelfTimeLanding(t, at("aaaaaaaa", 2000*time.Millisecond), nil, "self/ir/a.maxon")
	s.during = func() { s.repo.advanceMain("Another machine lands", "elsewhere.txt") }
	if err := s.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, s.out)
	}
	subjects := s.repo.mainSubjects()
	if len(subjects) != 4 || !strings.HasPrefix(subjects[0], "Self compile time of") || subjects[1] != "Another machine lands" || subjects[2] != featureSubject {
		t.Errorf("main is %v", subjects)
	}
	if !strings.Contains(landedLine(s.out), "its row is on main") {
		t.Errorf("the row is not said to be on main:\n%s", s.out)
	}
}

func TestTheRowsOfTwoMachinesMeetInAConflictOfTheTableAndAreUnited(t *testing.T) {
	s := newSelfTimeLanding(t, at("aaaaaaaa", 2000*time.Millisecond), nil, "self/ir/a.maxon")
	s.repo.conflicts = []string{selfTimesPath}
	s.during = func() { s.repo.advanceMain("Another machine's row", selfTimesPath) }
	if err := s.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, s.out)
	}
	if want := "The rebase of the row conflicted in " + selfTimesPath + ", resolved by tool: the rows of both sides, in the order of the dates of their commits, one for each commit and machine"; !strings.Contains(s.out.String(), want) {
		t.Errorf("the output lacks %q:\n%s", want, s.out)
	}
	if subjects := s.repo.mainSubjects(); len(subjects) != 4 || !strings.HasPrefix(subjects[0], "Self compile time of") {
		t.Errorf("main is %v", subjects)
	}
}

func TestTheRowIsPushedAgainWhenMainMovesBeforeItsPush(t *testing.T) {
	s := newSelfTimeLanding(t, at("aaaaaaaa", 2000*time.Millisecond), nil, "self/ir/a.maxon")
	// The landing's own push is the first; the row's first push is refused as main moved, and its second goes through.
	s.repo.onPushMain = func(n int) {
		if n == 2 {
			s.repo.advanceMain("Pushed without the lock", "elsewhere.txt")
		}
	}
	if err := s.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, s.out)
	}
	if subjects := s.repo.mainSubjects(); len(subjects) != 4 || !strings.HasPrefix(subjects[0], "Self compile time of") {
		t.Errorf("main is %v", subjects)
	}
	if !strings.Contains(s.out.String(), "Main moved before the push of the row") || s.repo.pushes.Load() != 3 {
		t.Errorf("%d pushes, output:\n%s", s.repo.pushes.Load(), s.out)
	}
}

func TestARowThatCannotBeRecordedDoesNotFailTheLanding(t *testing.T) {
	// The measurement fails: nothing is written, and the line says so.
	s := newSelfTimeLanding(t, selfTimeRecord{}, nil, "self/ir/a.maxon")
	s.failure = errors.New("the seed does not build self/\nthe compiler's output")
	if err := s.run(testCtx); err != nil {
		t.Fatalf("a failed timing failed a landing that was pushed: %v\n%s", err, s.out)
	}
	if line := landedLine(s.out); !strings.Contains(line, "self compile time NOT recorded: the seed does not build self/") || strings.Contains(line, "the compiler's output") {
		t.Errorf("the Landed line is %q", line)
	}
	if subjects := s.repo.mainSubjects(); len(subjects) != 2 {
		t.Errorf("main is %v", subjects)
	}

	// The push of the row is refused: the row stays a commit of the checkout, and the line says that it is not on main.
	s = newSelfTimeLanding(t, at("aaaaaaaa", 2000*time.Millisecond), nil, "self/ir/a.maxon")
	s.repo.onPushMain = func(n int) {
		if n == 2 {
			s.repo.pushMainErr = errors.New("denied")
		}
	}
	if err := s.run(testCtx); err != nil {
		t.Fatalf("a refused row failed a landing that was pushed: %v\n%s", err, s.out)
	}
	if line := landedLine(s.out); !strings.Contains(line, "its row is committed here and NOT on main: the push of the row: ") {
		t.Errorf("the Landed line is %q", line)
	}
	if msg := s.repo.lockText(); msg != "" {
		t.Errorf("the lock is still held: %q", msg)
	}
}

// A landing that is pushed prints its Landed line whatever the timing does after the push: it fails, panics, or is interrupted while
// it waits for the machine's lock, which only the process's end ends. The line says that no row is recorded, and why.
func TestTheLandedLineIsPrintedWhenTheTimingPanics(t *testing.T) {
	s := newSelfTimeLanding(t, selfTimeRecord{}, nil, "self/ir/a.maxon")
	s.panics = "the table of rows is gone"
	if err := s.run(testCtx); err != nil {
		t.Fatalf("a timing that panicked failed a landing that was pushed: %v\n%s", err, s.out)
	}
	if line := landedLine(s.out); !strings.Contains(line, "self compile time NOT recorded: the timing panicked: the table of rows is gone") {
		t.Errorf("the Landed line is %q:\n%s", line, s.out)
	}
	if subjects := s.repo.mainSubjects(); len(subjects) != 2 || subjects[0] != featureSubject {
		t.Errorf("main is %v", subjects)
	}
}

func TestTheLandedLineIsPrintedWhenTheLandingIsInterruptedDuringTheTiming(t *testing.T) {
	s := newSelfTimeLanding(t, at("aaaaaaaa", 2000*time.Millisecond), nil, "self/ir/a.maxon")
	ctx, interrupt := context.WithCancel(testCtx)
	defer interrupt()
	// The measurement waits for a lock that nothing wakes it from.
	s.block = make(chan struct{})
	defer close(s.block)
	s.during = interrupt
	if err := s.run(ctx); err != nil {
		t.Fatalf("an interrupted timing failed a landing that was pushed: %v\n%s", err, s.out)
	}
	if line := landedLine(s.out); !strings.Contains(line, "self compile time NOT recorded: the landing was interrupted during the timing: context canceled") {
		t.Errorf("the Landed line is %q:\n%s", line, s.out)
	}
}

func TestTheLandedLineIsPrintedForALandingInterruptedBeforeTheTiming(t *testing.T) {
	s := newSelfTimeLanding(t, at("aaaaaaaa", 2000*time.Millisecond), nil, "self/ir/a.maxon")
	ctx, interrupt := context.WithCancel(testCtx)
	s.repo.onPushMain = func(int) { interrupt() }
	if err := s.run(ctx); err != nil {
		t.Fatalf("an interrupt after the push failed a landing that was pushed: %v\n%s", err, s.out)
	}
	if line := landedLine(s.out); !strings.Contains(line, "self compile time NOT recorded: the landing was interrupted before the timing started") || s.measured != 0 {
		t.Errorf("the Landed line is %q after %d measurements:\n%s", line, s.measured, s.out)
	}
}

// The timing is announced before it starts, so that the output that ends at the push says that the Landed line follows.
func TestTheTimingIsAnnouncedBeforeTheLandedLine(t *testing.T) {
	s := newSelfTimeLanding(t, at("aaaaaaaa", 2000*time.Millisecond), nil, "self/ir/a.maxon")
	if err := s.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, s.out)
	}
	out := s.out.String()
	announced, landed := strings.Index(out, "Timing the build of self/"), strings.Index(out, "Landed: ")
	if announced < 0 || landed < announced || strings.Index(out, "Landing time: ") > announced {
		t.Errorf("the output is not the landing's time, the announcement and the Landed line, in that order:\n%s", out)
	}
}

// tipFailsAfterAPush is a repository whose tip cannot be read once a push went through, as it cannot when the command is interrupted.
type tipFailsAfterAPush struct{ *fakeRepo }

func (r tipFailsAfterAPush) tip(ctx context.Context) (string, string, error) {
	if r.pushes.Load() > 0 {
		return "", "", errors.New("git rev-parse: signal: interrupt\nits output")
	}
	return r.fakeRepo.tip(ctx)
}

func TestTheLandedLineIsPrintedWhenTheTipCannotBeReadAfterThePush(t *testing.T) {
	repo := newFeatureRepo()
	l, out := newTestLanding(repo, landOptions{gated: true})
	l.git = tipFailsAfterAPush{repo}
	if err := l.run(testCtx); err != nil {
		t.Fatalf("a tip that cannot be read after the push failed a landing that was pushed: %v\n%s", err, out)
	}
	if line := landedLine(out); !strings.Contains(line, "Landed: "+featureSubject+" at an unknown commit (git rev-parse: signal: interrupt)") {
		t.Errorf("the Landed line is %q:\n%s", line, out)
	}
	if subjects := repo.mainSubjects(); subjects[0] != featureSubject {
		t.Errorf("main is %v: the landing is not pushed", subjects)
	}
}

func TestTheLandingSaysInWordsWhenTheBuildIsSlower(t *testing.T) {
	var history []selfTimeRecord
	for i, commit := range []string{"11111111", "22222222", "33333333", "44444444", "55555555"} {
		row := at(commit, 2000*time.Millisecond)
		row.date = "2026-11-2" + string(rune('0'+i))
		history = append(history, row)
	}
	slow := newSelfTimeLanding(t, at("aaaaaaaa", 2300*time.Millisecond), history, "self/ir/a.maxon")
	if err := slow.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, slow.out)
	}
	line := landedLine(slow.out)
	for _, want := range []string{"WATCH: C2 took 2300 ms, 15.0% over the median 2000 ms", "last 5 rows of eric-pc x64-windows"} {
		if !strings.Contains(line, want) {
			t.Errorf("the Landed line lacks %q:\n%s", want, line)
		}
	}
	text, err := os.ReadFile(slow.table)
	if err != nil || !strings.Contains(string(text), "| C2 +15.0%, ms per 1000 lines +15.0% |") {
		t.Errorf("the row is not marked (%v):\n%s", err, text)
	}

	fine := newSelfTimeLanding(t, at("aaaaaaaa", 2040*time.Millisecond), history, "self/ir/a.maxon")
	if err := fine.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, fine.out)
	}
	if line := landedLine(fine.out); strings.Contains(line, "WATCH") || !strings.Contains(line, "self compile C2 2040 ms") {
		t.Errorf("a build within 3%% is marked, or not told:\n%s", line)
	}
}

func TestLandingOverARowOfMainCallsForNoCheck(t *testing.T) {
	repo := newFakeRepo()
	repo.branchWith("feature", featureSubject, "self/check/a.maxon")
	repo.advanceMain("Another landing's row", selfTimesPath)
	l, script, out := scripted(repo, landOptions{gated: true}, nil)
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := []string{"push" + withLock}; !slices.Equal(script.log, want) {
		t.Errorf("the steps ran as %v, want %v", script.log, want)
	}
	if !strings.Contains(out.String(), "tier none: main gained only rows of "+selfTimesPath) || !strings.Contains(landedLine(out), "tier none)") {
		t.Errorf("the tier is not none:\n%s", out)
	}
	if subjects := repo.mainSubjects(); subjects[0] != featureSubject || subjects[1] != "Another landing's row" {
		t.Errorf("the landing is not on main's row: %v", subjects)
	}
}

func TestLandingOverARowAndAnotherChangeChecksByTheOtherChange(t *testing.T) {
	repo := newFakeRepo()
	repo.branchWith("feature", featureSubject, featureFile)
	repo.advanceMain("Another landing's row", selfTimesPath)
	repo.advanceMain("Main gains "+otherFile, otherFile)
	l, script, out := scripted(repo, landOptions{gated: true}, nil)
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := []string{"tier i" + withoutLock, "push" + withLock}; !slices.Equal(script.log, want) {
		t.Errorf("the steps ran as %v, want %v", script.log, want)
	}
}

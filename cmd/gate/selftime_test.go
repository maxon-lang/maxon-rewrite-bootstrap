package main

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The tests of `gate selftime` build no compiler: the builds are given by a function that answers with the times a test chooses.

const (
	// legacyRow is a row as selftime.ps1 wrote it: no Host cell, no Watch cell.
	legacyRow = "| 2026-11-24 | 1130276f | maps without Option, readers lend (1130276f); machine busy | 142299 | 1699 | 1462 | 1473 | 4785962 | 572.5 | 589.8 |"
	// shortRow is one of the first rows, which stop after C2's time and the dash of the code's size.
	shortRow = "| 2026-11-21 | 750979c | cutover: seed, Go compiler removed | 49378 | 7723 | 7850 | 7355 | — |"
	// tablePrefix is a file's text before the rows, and tableSuffix the text that follows them, which no operation changes.
	tablePrefix = "# Compile time\n\n" + selfTimesHeader + "\n" + selfTimesSeparator + "\n"
	tableSuffix = "\n## The next table\n\n| Date | Commit |\n|---|---|\n| 2026-11-24 | d1f764dd |\n"
)

// rowOf is a row of a host: its date, commit, lines and C2 time.
func rowOf(host, date, commit string, lines int, c2 time.Duration) selfTimeRecord {
	return selfTimeRecord{date: date, commit: commit, note: "note " + commit, host: host, lines: lines, c2: c2,
		seed: c2 + 200*time.Millisecond, c1: c2 + 50*time.Millisecond, textBytes: 7_000_000, peakResident: 600 << 20, peakCommit: 620 << 20}
}

// tableOf is the text of a file with the rows between its prefix and its suffix.
func tableOf(rows ...string) string {
	return tablePrefix + strings.Join(rows, "\n") + "\n" + tableSuffix
}

func TestSelfTimeRowHasTheHostAndWatchCells(t *testing.T) {
	record := rowOf(hostCell("eric-mac", "arm64-macos"), "2026-11-29", "abcdef12", 190000, 2259*time.Millisecond)
	record.watch = "C2 +4.1%"
	record.cached = 1534 * time.Millisecond
	want := "| 2026-11-29 | abcdef12 | note abcdef12 | 190000 | 2459 | 2309 | 2259 | 7000000 | 600.0 | 620.0 | eric-mac arm64-macos | C2 +4.1% | 1534 |"
	if got := record.row(); got != want {
		t.Fatalf("the row is\n%s\nwant\n%s", got, want)
	}
	cells := strings.Split(strings.Trim(selfTimesHeader, cellSeparator), cellSeparator)
	if len(cells) != cellCount || strings.Count(selfTimesSeparator, cellSeparator) != cellCount+1 {
		t.Errorf("the header has %d cells, the separator %d bars, and a row has %d", len(cells), strings.Count(selfTimesSeparator, cellSeparator), cellCount)
	}
	row, ok := parseSelfTimeRow(record.row())
	if !ok || row.host != "eric-mac arm64-macos" || row.commit != "abcdef12" || row.lines != 190000 || row.c2 != 2259 {
		t.Errorf("the row is read as %+v (%v)", row, ok)
	}
}

func TestSelfTimeRowHoldsWhatTheSystemDoesNotTellAsADash(t *testing.T) {
	record := rowOf("cloud x64-linux", "2026-11-29", "abcdef12", 190000, 2000*time.Millisecond)
	record.peakCommit, record.c1, record.c2, record.textBytes = 0, 0, 0, 0
	record.note = "a | b\nc"
	want := "| 2026-11-29 | abcdef12 | a / b c | 190000 | 2200 | — | — | — | 600.0 | — | cloud x64-linux |  | — |"
	if got := record.row(); got != want {
		t.Errorf("the row is\n%s\nwant\n%s", got, want)
	}
	if row, ok := parseSelfTimeRow(record.row()); !ok || row.c2 != 0 || row.host != "cloud x64-linux" {
		t.Errorf("the row is read as %+v (%v)", row, ok)
	}
}

func TestOldRowsAreReadAsTheCoordinators(t *testing.T) {
	old, ok := parseSelfTimeRow(legacyRow)
	if !ok || old.host != "coordinator x64-windows" || old.commit != "1130276f" || old.date != "2026-11-24" || old.lines != 142299 || old.c2 != 1473 {
		t.Errorf("the row without a host is read as %+v (%v)", old, ok)
	}
	// A row of the Host column before the machine's name has the target alone, and is the coordinator's on that target.
	for target, want := range map[string]string{"x64-windows": "coordinator x64-windows", "arm64-macos": "coordinator arm64-macos", "x64-linux": "coordinator x64-linux"} {
		row, ok := parseSelfTimeRow("| 2026-11-29 | 134702cd | a note | 191430 | 3101 | 3125 | 3108 | 7161783 | 657.4 | 686.2 | " + target + " |  |")
		if !ok || row.host != want {
			t.Errorf("the row of the host cell %q is read as %+v (%v), want %q", target, row, ok, want)
		}
	}
	named, ok := parseSelfTimeRow("| 2026-11-29 | 134702cd | a note | 191430 | 3101 | 3125 | 3108 | 7161783 | 657.4 | 686.2 | eric-pc x64-windows |  |")
	if !ok || named.host != "eric-pc x64-windows" {
		t.Errorf("a row that names its machine is read as %+v (%v)", named, ok)
	}
	short, ok := parseSelfTimeRow(shortRow)
	if !ok || short.host != legacyHost || short.c2 != 7355 {
		t.Errorf("a first row, which stops after the code's size, is read as %+v (%v)", short, ok)
	}
	if _, ok := parseSelfTimeRow("|---|---|"); ok {
		t.Error("a separator row was read as a row")
	}
	if _, ok := parseSelfTimeRow("not a row"); ok {
		t.Error("a line of text was read as a row")
	}
	// Every row of the file the repository has is read.
	text, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(selfTimesPath)))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := readSelfTimeRows(string(text))
	if err != nil || len(rows) < 30 {
		t.Fatalf("%d rows of %s are read: %v", len(rows), selfTimesPath, err)
	}
	if rows[0].commit != "750979c" || rows[0].host != legacyHost {
		t.Errorf("the first row is %+v", rows[0])
	}
}

func TestInsertPutsTheRowAtTheEndOfItsTableInTheOrderOfDates(t *testing.T) {
	text := tableOf(shortRow, legacyRow)
	added, err := insertSelfTimeRow(text, rowOf("coordinator x64-windows", "2026-11-29", "aaaaaaaa", 190000, 2259*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	first := rowOf("coordinator x64-windows", "2026-11-29", "aaaaaaaa", 190000, 2259*time.Millisecond).row()
	if want := tableOf(shortRow, legacyRow, first); added != want {
		t.Errorf("the row is not at the end of its table:\n%s\nwant\n%s", added, want)
	}
	// A row of the same day goes after the rows of that day, and one of an earlier date before the later ones.
	same, err := insertSelfTimeRow(added, rowOf("mac arm64-macos", "2026-11-29", "bbbbbbbb", 190000, 2000*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	earlier, err := insertSelfTimeRow(same, rowOf("coordinator x64-windows", "2026-11-22", "cccccccc", 100000, 1500*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := readSelfTimeRows(earlier)
	if err != nil {
		t.Fatal(err)
	}
	var commits []string
	for _, r := range rows {
		commits = append(commits, r.commit)
	}
	if want := []string{"750979c", "cccccccc", "1130276f", "aaaaaaaa", "bbbbbbbb"}; !slices.Equal(commits, want) {
		t.Errorf("the rows are %v, want %v", commits, want)
	}
	if !strings.HasSuffix(earlier, tableSuffix) || !strings.HasPrefix(earlier, tablePrefix) {
		t.Errorf("the text around the table changed:\n%s", earlier)
	}
}

func TestInsertReplacesTheRowOfTheSameCommitAndMachine(t *testing.T) {
	text := tableOf(legacyRow)
	// 1130276f on the coordinator is the legacy row's commit and machine, and is replaced; on the Mac, or on another machine of the
	// same target, it is another row. A shorter hash of the same commit is the same.
	again, err := insertSelfTimeRow(text, rowOf("coordinator x64-windows", "2026-11-24", "1130276f", 142299, 1500*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	shorter, err := insertSelfTimeRow(again, rowOf("coordinator x64-windows", "2026-11-24", "1130276", 142299, 1400*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	mac, err := insertSelfTimeRow(shorter, rowOf("mac arm64-macos", "2026-11-24", "1130276f", 142299, 1300*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	other, err := insertSelfTimeRow(mac, rowOf("eric-pc x64-windows", "2026-11-24", "1130276f", 142299, 2000*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := readSelfTimeRows(other)
	if err != nil || len(rows) != 3 {
		t.Fatalf("%d rows, want one each for the three machines: %v\n%s", len(rows), err, other)
	}
	if rows[0].host != "coordinator x64-windows" || rows[0].c2 != 1400 || rows[1].host != "mac arm64-macos" || rows[1].c2 != 1300 || rows[2].host != "eric-pc x64-windows" || rows[2].c2 != 2000 {
		t.Errorf("the rows are %+v", rows)
	}
}

func TestInsertIntoAFileWithoutTheTableFails(t *testing.T) {
	_, err := insertSelfTimeRow("# Nothing\n", rowOf("cloud x64-linux", "2026-11-29", "aaaaaaaa", 1, time.Second))
	if !errors.Is(err, errNoSelfTimeTable) {
		t.Errorf("a file without the table: %v", err)
	}
}

func TestUnionOfSelfTimeRows(t *testing.T) {
	win := func(date, commit string, c2 int) string {
		return rowOf("coordinator x64-windows", date, commit, 190000, time.Duration(c2)*time.Millisecond).row()
	}
	pc := func(date, commit string, c2 int) string {
		return rowOf("eric-pc x64-windows", date, commit, 190000, time.Duration(c2)*time.Millisecond).row()
	}
	mac := func(date, commit string, c2 int) string {
		return rowOf("mac arm64-macos", date, commit, 190000, time.Duration(c2)*time.Millisecond).row()
	}
	base := tableOf(legacyRow)
	for _, c := range []struct {
		name         string
		ours, theirs []string
		want         []string
	}{
		{"both appended", []string{legacyRow, win("2026-11-29", "aaaaaaaa", 2200)}, []string{legacyRow, mac("2026-11-29", "bbbbbbbb", 1900)},
			[]string{legacyRow, win("2026-11-29", "aaaaaaaa", 2200), mac("2026-11-29", "bbbbbbbb", 1900)}},
		{"theirs has the earlier commit", []string{legacyRow, win("2026-11-30", "aaaaaaaa", 2200)}, []string{legacyRow, mac("2026-11-29", "bbbbbbbb", 1900)},
			[]string{legacyRow, mac("2026-11-29", "bbbbbbbb", 1900), win("2026-11-30", "aaaaaaaa", 2200)}},
		{"one row for a commit and machine", []string{legacyRow, win("2026-11-29", "aaaaaaaa", 2200)}, []string{legacyRow, win("2026-11-29", "aaaaaaaa", 2300), win("2026-11-29", "cccccccc", 2100)},
			[]string{legacyRow, win("2026-11-29", "aaaaaaaa", 2200), win("2026-11-29", "cccccccc", 2100)}},
		{"a commit measured on two hosts keeps both", []string{legacyRow, win("2026-11-29", "aaaaaaaa", 2200)}, []string{legacyRow, mac("2026-11-29", "aaaaaaaa", 1900)},
			[]string{legacyRow, win("2026-11-29", "aaaaaaaa", 2200), mac("2026-11-29", "aaaaaaaa", 1900)}},
		{"a commit measured on two machines of one target keeps both", []string{legacyRow, win("2026-11-29", "aaaaaaaa", 2200)}, []string{legacyRow, pc("2026-11-29", "aaaaaaaa", 3100)},
			[]string{legacyRow, win("2026-11-29", "aaaaaaaa", 2200), pc("2026-11-29", "aaaaaaaa", 3100)}},
		{"a row of the target alone is the coordinator's", []string{legacyRow, "| 2026-11-29 | aaaaaaaa | note | 190000 | 2400 | 2300 | 2200 | 7000000 | 600.0 | 620.0 | x64-windows |  |"},
			[]string{legacyRow, win("2026-11-29", "aaaaaaaa", 2300)},
			[]string{legacyRow, "| 2026-11-29 | aaaaaaaa | note | 190000 | 2400 | 2300 | 2200 | 7000000 | 600.0 | 620.0 | x64-windows |  |"}},
		{"a landing's row of a commit the legacy row has", []string{legacyRow}, []string{legacyRow, win("2026-11-24", "1130276f", 1500)},
			[]string{legacyRow}},
	} {
		got, err := unionSelfTimeRows(base, tableOf(c.ours...), tableOf(c.theirs...))
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if want := tableOf(c.want...); got != want {
			t.Errorf("%s: the union is\n%s\nwant\n%s", c.name, got, want)
		}
	}
}

func TestUnionOfSelfTimeRowsRefusesARowItCannotRead(t *testing.T) {
	if _, err := unionSelfTimeRows(tableOf(), tableOf("| 2026-11-29 |"), tableOf()); err == nil {
		t.Error("a row with no commit was merged")
	}
}

// watched is the watch of a record against the rows of the history, which are read back from their text.
func watched(t *testing.T, record selfTimeRecord, history ...selfTimeRecord) selfTimeWatch {
	t.Helper()
	var rows []selfTimeRow
	for i, h := range history {
		if h.commit == "" {
			h.commit = fmt.Sprintf("%08d", i)
		}
		if h.date == "" {
			h.date = "2026-11-28"
		}
		row, ok := parseSelfTimeRow(h.row())
		if !ok {
			t.Fatalf("the row %q cannot be read", h.row())
		}
		rows = append(rows, row)
	}
	return watchSelfTime(rows, record)
}

// flat is a row of C2's time ms on the coordinator, of 190000 lines.
func flat(ms int) selfTimeRecord {
	return selfTimeRecord{host: "coordinator x64-windows", lines: 190000, c2: time.Duration(ms) * time.Millisecond}
}

// flatOn is flat on another machine.
func flatOn(host string, ms int) selfTimeRecord {
	r := flat(ms)
	r.host = host
	return r
}

func TestWatchMarksATimeMoreThanThreePercentOverTheMedian(t *testing.T) {
	history := []selfTimeRecord{flat(2000), flat(2000), flat(2000), flat(2000), flat(2000)}
	for _, c := range []struct {
		ms     int
		marked bool
	}{{2000, false}, {2059, false}, {2062, true}, {2300, true}, {1500, false}} {
		got := watched(t, flat(c.ms), history...)
		if got.marked() != c.marked {
			t.Errorf("C2 of %d ms against 2000: marked %v (%q), want %v", c.ms, got.marked(), got.cell, c.marked)
		}
	}
	got := watched(t, flat(2300), history...)
	for _, want := range []string{"WATCH", "C2 took 2300 ms", "15.0% over the median 2000 ms", "last 5 rows of coordinator x64-windows"} {
		if !strings.Contains(got.words, want) {
			t.Errorf("the words %q lack %q", got.words, want)
		}
	}
	if got.cell != "C2 +15.0%, ms per 1000 lines +15.0%" {
		t.Errorf("the cell is %q", got.cell)
	}
}

func TestWatchMarksATimePerThousandLinesThatRoseWhileTheTimeDidNot(t *testing.T) {
	history := []selfTimeRecord{flat(2000), flat(2000), flat(2000)}
	smaller := flat(2040)
	smaller.lines = 185000 // 2.6% fewer lines, within the rows' 3%, and 2% more time: 4.8% more per line
	got := watched(t, smaller, history...)
	if !got.marked() || strings.Contains(got.cell, "C2 +") || !strings.Contains(got.cell, "ms per 1000 lines +4.8") {
		t.Errorf("the cell is %q", got.cell)
	}
	bigger := flat(2050)
	bigger.lines = 195000 // slower by 2.5% but over 2.6% more lines: faster per line
	if got := watched(t, bigger, history...); got.marked() {
		t.Errorf("a time within 3%% over more lines was marked: %q", got.cell)
	}
}

// The comparison per line is made only with rows of about this many lines of self/: a drop of the line count, as 9ca14809's 6%,
// has the watch say it skipped that comparison, and C2's time keeps its rule.
func TestWatchComparesTheTimePerLineOnlyWithRowsOfAboutTheSameLines(t *testing.T) {
	history := []selfTimeRecord{flat(2000), flat(2000), flat(2000), flat(2000), flat(2000)}
	withLines := func(ms, lines int) selfTimeRecord {
		r := flat(ms)
		r.lines = lines
		return r
	}
	// Lines steady: the time per line is watched as it is, and 2.5% fewer lines for 2.5% more time is 5.1% more per line.
	steady := watched(t, withLines(2050, 185250), history...)
	if !steady.marked() || strings.Contains(steady.cell, "C2 +") || !strings.Contains(steady.cell, "ms per 1000 lines +5.1") || steady.note != "" {
		t.Errorf("steady lines: the cell is %q, the note %q", steady.cell, steady.note)
	}
	// A 6.3% drop of the lines with C2 faster: nothing is marked, and the line says the per-line watch was skipped.
	dropped := watched(t, withLines(1900, 178000), history...)
	if dropped.marked() || dropped.note != "line count changed, per-line watch skipped" || dropped.text() != dropped.note {
		t.Errorf("a drop of the lines: marked %v (%q), the note %q", dropped.marked(), dropped.cell, dropped.note)
	}
	// C2 4% over, lines steady: marked, and over both.
	slow := watched(t, flat(2080), history...)
	if !slow.marked() || slow.cell != "C2 +4.0%, ms per 1000 lines +4.0%" || slow.note != "" {
		t.Errorf("C2 4%% over: the cell is %q, the note %q", slow.cell, slow.note)
	}
	// C2 4% over after a drop of the lines: marked for C2 alone, and its words say the per-line watch was skipped.
	both := watched(t, withLines(2080, 178000), history...)
	if both.cell != "C2 +4.0%" || !strings.Contains(both.words, "WATCH: C2 took 2080 ms, 4.0% over the median 2000 ms") || !strings.Contains(both.words, "line count changed, per-line watch skipped") {
		t.Errorf("C2 4%% over after a drop: the cell is %q, the words %q", both.cell, both.words)
	}
	// Rows of the old size count when three of the last five are of about the new size: two such rows are not enough.
	mixed := []selfTimeRecord{withLines(2000, 178000), withLines(2000, 178000), flat(2000), flat(2000), flat(2000)}
	if got := watched(t, withLines(2000, 178000), mixed...); got.note == "" {
		t.Errorf("two rows of the new size were compared per line: %+v", got)
	}
	mixed[2].lines = 178000
	if got := watched(t, withLines(2000, 178000), mixed...); got.note != "" || got.marked() {
		t.Errorf("three rows of the new size were not compared per line: %+v", got)
	}
}

func TestWatchMarksACachedRebuildMoreThanThreePercentOverTheMedian(t *testing.T) {
	withCached := func(c2, cached int) selfTimeRecord {
		r := flat(c2)
		r.cached = time.Duration(cached) * time.Millisecond
		return r
	}
	history := []selfTimeRecord{withCached(2000, 500), withCached(2000, 500), withCached(2000, 500), flat(2000)}
	if got := watched(t, withCached(2000, 514), history...); got.marked() {
		t.Errorf("a cached rebuild 2.8%% over was marked: %q", got.cell)
	}
	got := watched(t, withCached(2000, 530), history...)
	if got.cell != "Cached +6.0%" || !strings.Contains(got.words, "the cached rebuild after a touch took 530 ms, 6.0% over the median 500 ms") || strings.Contains(got.words, "C2 took") {
		t.Errorf("a cached rebuild 6%% over: the cell is %q, the words %q", got.cell, got.words)
	}
	both := watched(t, withCached(2100, 530), history...)
	if both.cell != "C2 +5.0%, ms per 1000 lines +5.0%, Cached +6.0%" {
		t.Errorf("both over: the cell is %q", both.cell)
	}
	// Two rows with the column are too few for a median.
	if got := watched(t, withCached(2000, 900), withCached(2000, 500), withCached(2000, 500), flat(2000)); got.marked() {
		t.Errorf("two rows with a cached time were compared: %q", got.cell)
	}
}

func TestWatchKeepsTwoMachinesOfOneTargetApart(t *testing.T) {
	// The coordinator's rows are 2000 ms and this PC's 3000 ms for the same target: neither machine's row is judged by the other's.
	coordinator := []selfTimeRecord{flat(2000), flat(2000), flat(2000), flat(2000), flat(2000)}
	pc := []selfTimeRecord{flatOn("eric-pc x64-windows", 3000), flatOn("eric-pc x64-windows", 3000), flatOn("eric-pc x64-windows", 3000)}
	both := slices.Concat(coordinator, pc)
	if got := watched(t, flatOn("eric-pc x64-windows", 3050), both...); got.marked() {
		t.Errorf("the coordinator's rows moved the median of this PC's: %q", got.cell)
	}
	if got := watched(t, flat(2050), both...); got.marked() {
		t.Errorf("this PC's rows moved the median of the coordinator's: %q", got.cell)
	}
	got := watched(t, flatOn("eric-pc x64-windows", 3300), both...)
	if !got.marked() || !strings.Contains(got.words, "last 3 rows of eric-pc x64-windows") || !strings.Contains(got.words, "median 3000 ms") {
		t.Errorf("a slow row of this PC is not marked against its own three rows: %q", got.words)
	}
	// A machine with no rows of its own has no history, whatever the others' rows are.
	if got := watched(t, flatOn("cloud x64-windows", 9000), both...); got.marked() {
		t.Errorf("a machine with no rows was judged by another's: %q", got.cell)
	}
	// A row of the target alone is the coordinator's.
	targetOnly := "| 2026-11-28 | %08d | note | 190000 | 2000 | 2000 | 2000 | 7000000 | 600.0 | 620.0 | x64-windows |  |"
	var rows []selfTimeRow
	for i := range 3 {
		row, ok := parseSelfTimeRow(fmt.Sprintf(targetOnly, i))
		if !ok {
			t.Fatal("a row of the target alone is not read")
		}
		rows = append(rows, row)
	}
	if got := watchSelfTime(rows, flat(2300)); !got.marked() || !strings.Contains(got.words, "rows of coordinator x64-windows") {
		t.Errorf("rows of the target alone are not the coordinator's history: %q", got.words)
	}
}

func TestWatchComparesOnlyTheLastFiveRowsOfTheHost(t *testing.T) {
	mac := flat(100)
	mac.host = "mac arm64-macos"
	slowOld := flat(9000)
	history := []selfTimeRecord{slowOld, slowOld, slowOld, mac, mac, flat(2000), flat(2000), flat(2000), flat(2000), flat(2000)}
	if got := watched(t, flat(2050), history...); got.marked() {
		t.Errorf("rows of another host or older than five were counted: %q", got.cell)
	}
	if got := watched(t, flat(2100), history...); !got.marked() || !strings.Contains(got.words, "last 5 rows") {
		t.Errorf("a time 5%% over the five was not marked: %q", got.words)
	}
	// The median, not the mean: one slow row among the five does not move it.
	spike := []selfTimeRecord{flat(2000), flat(2000), flat(9000), flat(2000), flat(2000)}
	if got := watched(t, flat(2050), spike...); got.marked() {
		t.Errorf("a spike moved the median: %q", got.cell)
	}
}

func TestWatchSaysNothingWithoutEnoughRows(t *testing.T) {
	two := []selfTimeRecord{flat(1000), flat(1000)}
	if got := watched(t, flat(3000), two...); got.marked() {
		t.Errorf("two rows are no history: %q", got.cell)
	}
	three := append(two, flat(1000))
	if got := watched(t, flat(3000), three...); !got.marked() || !strings.Contains(got.words, "last 3 rows") {
		t.Errorf("three rows are history: %q", got.words)
	}
	// A row that has no C2 time counts for nothing, and the same commit's earlier row is the one that is replaced.
	noC2 := flat(0)
	same := flat(1000)
	same.commit = "samecommit"
	again := flat(3000)
	again.commit = "samecommit"
	if got := watched(t, again, flat(1000), flat(1000), noC2, same); got.marked() {
		t.Errorf("rows without a C2 time or of the commit itself counted: %q", got.cell)
	}
	if got := watched(t, flat(0), three...); got.marked() {
		t.Errorf("a record without a C2 time was marked: %q", got.cell)
	}
}

func TestRecordWritesTheRowAndMarksIt(t *testing.T) {
	table := filepath.Join(t.TempDir(), "times.md")
	if err := os.WriteFile(table, []byte(tableOf(legacyRow, shortRow)), tableMode); err != nil {
		t.Fatal(err)
	}
	// The rows without a host are the coordinator's, which is this record's host.
	record := rowOf("coordinator x64-windows", "2026-11-29", "aaaaaaaa", 142299, 1600*time.Millisecond)
	watch, err := recordSelfTime(table, &record)
	if err != nil {
		t.Fatal(err)
	}
	// Only two rows of the host are history: nothing is said.
	if watch.marked() || record.watch != "" {
		t.Errorf("two rows are marked: %+v", watch)
	}
	text, err := os.ReadFile(table)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), record.row()) {
		t.Errorf("the row is not in the file:\n%s", text)
	}
	if _, err := recordSelfTime(filepath.Join(t.TempDir(), "missing.md"), &record); err == nil {
		t.Error("a table that does not exist was written")
	}
}

func TestATableThatCannotTakeARowIsFoundBeforeTheBuilds(t *testing.T) {
	dir := t.TempDir()
	if err := checkSelfTimeTable(filepath.Join(dir, "missing.md")); err == nil {
		t.Error("a table that does not exist can take a row")
	}
	empty := filepath.Join(dir, "empty.md")
	if err := os.WriteFile(empty, []byte("# Nothing\n"), tableMode); err != nil {
		t.Fatal(err)
	}
	if err := checkSelfTimeTable(empty); err == nil || !strings.Contains(err.Error(), "no table of self compile times") {
		t.Errorf("a file with no table: %v", err)
	}
	good := filepath.Join(dir, "good.md")
	if err := os.WriteFile(good, []byte(tableOf(legacyRow)), tableMode); err != nil {
		t.Fatal(err)
	}
	if err := checkSelfTimeTable(good); err != nil {
		t.Errorf("a table with a row: %v", err)
	}
}

// builds is the builder of a test: it answers each run with the next time of its script, by the compiler asked, and notes the calls.
type builds struct {
	calls  []string
	script map[string][]time.Duration
	fail   map[string]bool
}

func (b *builds) build(_, compiler, output string) (buildTime, error) {
	name := filepath.Base(compiler)
	b.calls = append(b.calls, name+">"+filepath.Base(output))
	if b.fail[name] {
		return buildTime{}, errors.New(name + " cannot build")
	}
	times := b.script[name]
	b.script[name] = times[1:]
	return buildTime{times[0], memoryPeaks{uint64(times[0].Milliseconds()) << 20, uint64(times[0].Milliseconds()) << 21}}, nil
}

func (b *builds) tools(out *bytes.Buffer) selfTimeTools {
	return selfTimeTools{tree: "tree", seed: filepath.Join("tree", "seed.exe"), work: "work", exe: ".exe", build: b.build, out: out,
		size: func(string) (uint64, error) { return 7_100_000, nil }, rebuild: b.rebuild}
}

// rebuild is the cached rebuild of a test: it notes the compiler and answers with cachedTime.
func (b *builds) rebuild(_, compiler string, _ io.Writer) (time.Duration, error) {
	b.calls = append(b.calls, filepath.Base(compiler)+" cached")
	return cachedTime, nil
}

const cachedTime = 1500 * time.Millisecond

func TestC2IsTheBestOfThreeBuildsWithItsOwnMemory(t *testing.T) {
	b := &builds{script: map[string][]time.Duration{
		"seed.exe": {2000 * time.Millisecond},
		"c1.exe":   {1800 * time.Millisecond},
		"c2.exe":   {2300 * time.Millisecond, 2100 * time.Millisecond, 2200 * time.Millisecond},
	}}
	var out bytes.Buffer
	record, err := timeSelfBuilds(b.tools(&out))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"seed.exe>c1.exe", "c1.exe>c2.exe", "c2.exe>c3.exe", "c2.exe>c3.exe", "c2.exe>c3.exe", "c2.exe cached"}; !slices.Equal(b.calls, want) {
		t.Errorf("the builds are %v, want %v", b.calls, want)
	}
	if record.seed != 2000*time.Millisecond || record.c1 != 1800*time.Millisecond || record.c2 != 2100*time.Millisecond || record.cached != cachedTime {
		t.Errorf("the times are seed %v, C1 %v, C2 %v, cached %v", record.seed, record.c1, record.c2, record.cached)
	}
	if record.peakResident != 2100<<20 || record.peakCommit != 2100<<21 || record.textBytes != 7_100_000 {
		t.Errorf("the memory is %d and %d, the code %d: not those of the best build", record.peakResident, record.peakCommit, record.textBytes)
	}
}

func TestACompilerThatCannotBuildLeavesItsCellsEmpty(t *testing.T) {
	b := &builds{script: map[string][]time.Duration{"seed.exe": {2000 * time.Millisecond}}, fail: map[string]bool{"c1.exe": true}}
	record, err := timeSelfBuilds(b.tools(&bytes.Buffer{}))
	if err != nil || record.seed == 0 || record.c1 != 0 || record.c2 != 0 || record.textBytes != 0 {
		t.Errorf("C1 failing gives %+v (%v)", record, err)
	}
	b = &builds{script: map[string][]time.Duration{"seed.exe": {2000 * time.Millisecond}, "c1.exe": {1800 * time.Millisecond}}, fail: map[string]bool{"c2.exe": true}}
	record, err = timeSelfBuilds(b.tools(&bytes.Buffer{}))
	if err != nil || record.c1 == 0 || record.c2 != 0 || record.textBytes != 0 {
		t.Errorf("C2 failing gives %+v (%v)", record, err)
	}
	b = &builds{script: map[string][]time.Duration{}, fail: map[string]bool{"seed.exe": true}}
	if _, err := timeSelfBuilds(b.tools(&bytes.Buffer{})); err == nil || !strings.Contains(err.Error(), "the seed does not build self/") {
		t.Errorf("a seed that cannot build self/: %v", err)
	}
}

func TestTheMachineIsTheLowercasedHostnameUnlessTheVariableNamesIt(t *testing.T) {
	hostname := func(name string, err error) func() (string, error) {
		return func() (string, error) { return name, err }
	}
	env := func(value string) func(string) string {
		return func(name string) string {
			if name != selfTimeMachineVariable {
				t.Errorf("the lookup is of %q", name)
			}
			return value
		}
	}
	for _, c := range []struct {
		name     string
		variable string
		hostname func() (string, error)
		want     string
	}{
		{"the hostname", "", hostname("ERIC-PC", nil), "eric-pc"},
		{"the variable in place of it", "cloud", hostname("a1b2c3d4e5f6", nil), "cloud"},
		{"the variable is lowercased too", "Cloud", hostname("x", nil), "cloud"},
		{"blanks and bars cannot split a cell", " My Mac | 2 ", hostname("x", nil), "my-mac---2"},
		{"the variable need not have a hostname", "cloud", hostname("", errors.New("no hostname")), "cloud"},
	} {
		got, err := selfTimeMachine(env(c.variable), c.hostname)
		if err != nil || got != c.want {
			t.Errorf("%s: %q (%v), want %q", c.name, got, err, c.want)
		}
	}
	if _, err := selfTimeMachine(env(""), hostname("", errors.New("no hostname"))); err == nil || !strings.Contains(err.Error(), selfTimeMachineVariable) {
		t.Errorf("a machine with no name: %v", err)
	}
	if _, err := selfTimeMachine(env(""), hostname(" ", nil)); err == nil {
		t.Error("an empty hostname is a name")
	}
}

func TestParseSelfTime(t *testing.T) {
	o, err := parseSelfTime([]string{"--commit=abc", "--note=a note", "--table=" + filepath.Join(t.TempDir(), "x.md")})
	if err != nil || o.commit != "abc" || o.note != "a note" || o.tree != "." || !strings.HasSuffix(o.table, "x.md") {
		t.Errorf("the options are %+v (%v)", o, err)
	}
	if o, _ := parseSelfTime(nil); o.table != selfTimesPath || o.commit != landHead {
		t.Errorf("the defaults are %+v", o)
	}
	if _, err := parseSelfTime([]string{"--nothing"}); err == nil || !strings.Contains(err.Error(), selfTimeUsage) {
		t.Errorf("an argument that is none: %v", err)
	}
}

func TestCountNonBlankLines(t *testing.T) {
	if got := countNonBlankLines("a\n\n  \t\nb\r\n\nc"); got != 3 {
		t.Errorf("%d lines, want 3", got)
	}
}

func TestCountSelfLinesCountsTheMaxonFilesOfSelfOnly(t *testing.T) {
	tree := t.TempDir()
	for name, text := range map[string]string{
		"self/a.maxon":         "x\n\ny\n",
		"self/sub/b.maxon":     "z\n",
		"self/sub/notes.txt":   "not counted\n",
		"runtime/c.maxon":      "not counted\n",
		"self/sub/blank.maxon": "\n\n",
	} {
		path := filepath.Join(tree, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := countSelfLines(tree); err != nil || got != 3 {
		t.Errorf("%d lines (%v), want 3", got, err)
	}
}

// The test's own executable is one of the host's, and has code.
func TestCodeSizeOfAnExecutable(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if size, err := codeSize(exe); err != nil || size < 1<<20 {
		t.Errorf("the code of the test's executable is %d bytes (%v)", size, err)
	}
	if _, err := codeSize(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("a file that does not exist has a code size")
	}
	notExecutable := filepath.Join(t.TempDir(), "text")
	if err := os.WriteFile(notExecutable, []byte("not an executable"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := codeSize(notExecutable); err == nil {
		t.Error("a text file has a code size")
	}
}

// elfSegment is an entry of the program headers of a fake ELF file.
type elfSegment struct {
	kind, flags    uint32
	offset, filesz uint64
}

// elfOf is the bytes of an ELF file of 64 bits, little endian, that has the segments and nothing else.
func elfOf(segments ...elfSegment) []byte {
	const (
		entrySize   = 56
		versionAt   = 0x14
		identClass  = 4
		identData   = 5
		identVer    = 6
		kindAt      = 0
		flagsAt     = 4
		offsetAt    = 8
		fileSizeAt  = 32
		class64     = 2
		littleEnd   = 1
		currentVers = 1
	)
	data := make([]byte, elfHeaderBytes+len(segments)*entrySize)
	copy(data, elfMagic)
	data[identClass], data[identData], data[identVer] = class64, littleEnd, currentVers
	binary.LittleEndian.PutUint32(data[versionAt:], currentVers)
	binary.LittleEndian.PutUint64(data[elfProgramHeadersAt:], elfHeaderBytes)
	binary.LittleEndian.PutUint16(data[elfProgramHeaderSizeAt:], entrySize)
	binary.LittleEndian.PutUint16(data[elfProgramHeaderCountAt:], uint16(len(segments)))
	for i, s := range segments {
		entry := data[elfHeaderBytes+i*entrySize:]
		binary.LittleEndian.PutUint32(entry[kindAt:], s.kind)
		binary.LittleEndian.PutUint32(entry[flagsAt:], s.flags)
		binary.LittleEndian.PutUint64(entry[offsetAt:], s.offset)
		binary.LittleEndian.PutUint64(entry[fileSizeAt:], s.filesz)
	}
	return data
}

func TestElfCodeSizeIsTheFirstExecutableSegmentAfterTheHeaders(t *testing.T) {
	const (
		entrySize = 56
		segment   = 0x5000
	)
	load := elfSegment{kind: uint32(elf.PT_LOAD), flags: uint32(elf.PF_R | elf.PF_X), filesz: segment}
	data := elfOf(load, elfSegment{kind: uint32(elf.PT_LOAD), flags: uint32(elf.PF_R), offset: segment, filesz: 0x100})
	if got, err := elfCodeSize(data); err != nil || got != segment-(elfHeaderBytes+2*entrySize) {
		t.Errorf("the code is %d bytes (%v)", got, err)
	}
	if _, err := elfCodeSize(data[:elfHeaderBytes-1]); err == nil {
		t.Error("a truncated header was read")
	}
	short := load
	short.filesz = elfHeaderBytes
	if _, err := elfCodeSize(elfOf(short)); err == nil {
		t.Error("a segment that ends inside the headers was read")
	}
	if _, err := elfCodeSize(elfOf(elfSegment{kind: uint32(elf.PT_LOAD), flags: uint32(elf.PF_R), filesz: segment})); err == nil {
		t.Error("an executable with no executable segment has code")
	}
}

// Go's linker, which builds the tests' executable, writes a PT_PHDR before the segment of the code; the first entry is not it.
func TestElfCodeSizeSkipsTheEntriesBeforeTheCode(t *testing.T) {
	const (
		entrySize = 56
		entries   = 3
		segment   = 0x5000
	)
	data := elfOf(
		elfSegment{kind: uint32(elf.PT_PHDR), flags: uint32(elf.PF_R), offset: elfHeaderBytes, filesz: entries * entrySize},
		elfSegment{kind: uint32(elf.PT_NOTE), flags: uint32(elf.PF_R), offset: 0xf78, filesz: 0x64},
		elfSegment{kind: uint32(elf.PT_LOAD), flags: uint32(elf.PF_R | elf.PF_X), filesz: segment},
	)
	if got, err := elfCodeSize(data); err != nil || got != segment-(elfHeaderBytes+entries*entrySize) {
		t.Errorf("the code is %d bytes (%v)", got, err)
	}
}

// A segment of code that starts after the file's headers has no headers in it to take off.
func TestElfCodeSizeOfASegmentPastTheHeadersIsItsWholeSize(t *testing.T) {
	const segment = 0x5000
	data := elfOf(elfSegment{kind: uint32(elf.PT_LOAD), flags: uint32(elf.PF_R | elf.PF_X), offset: 0x1000, filesz: segment})
	if got, err := elfCodeSize(data); err != nil || got != segment {
		t.Errorf("the code is %d bytes (%v)", got, err)
	}
}

func TestSelfTimeIsCalledForByTheCompilerAndItsRuntimeOnly(t *testing.T) {
	for _, c := range []struct {
		name    string
		changed []string
		want    bool
	}{
		{"the compiler", []string{"self/check/a.maxon"}, true},
		{"the runtime", []string{"runtime/alloc.maxon"}, true},
		{"the compiler among others", []string{"README.md", "cmd/gate/land.go", "self/ir/b.maxon"}, true},
		{"specs only", []string{"specs/passed.txt", "specs/abs.md"}, false},
		{"the skip table alone", []string{skipTable}, false},
		{"the skip table and its generated file", []string{skipTable, "specs/passed.txt"}, false},
		{"the skip table with code", []string{skipTable, "self/check/a.maxon"}, true},
		{"the tools", []string{"cmd/gate/land.go", "internal/x/y.go"}, false},
		{"documents", []string{"docs/a.md", "README.md", selfTimesPath}, false},
		{"the library", []string{"stdlib/text/a.maxon"}, false},
		{"nothing", nil, false},
	} {
		if got := callsForSelfTime(c.changed); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

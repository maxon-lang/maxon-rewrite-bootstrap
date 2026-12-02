package main

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The rows of docs/self-compile-times.md that `gate selftime` writes (selftime.go): one row per build of self/ measured on a machine,
// in the table that starts at selfTimesHeader. The file is append-only and every landing that changes the compiler adds a row, so
// two landings on two machines add rows at the same place and conflict: the rows of both are kept, in the order of the dates of
// the commits they measure, and a commit that one host measured twice has one row (unionSelfTimeRows).

const (
	// selfTimesPath is the file of the rows, with slashes as git names it.
	selfTimesPath = "docs/self-compile-times.md"
	// selfTimesHeader is the header of the table that the rows are in, and the line that finds it. The separator row below it is
	// not matched.
	selfTimesHeader = "| Date | Commit | Stage | `self/` lines | Seed ms | C1 ms | C2 ms | `.text` bytes | Peak MB | Commit MB | Host | Watch | Cached ms |"
	// selfTimesSeparator is the row below the header.
	selfTimesSeparator = "|---|---|---|---:|---:|---:|---:|---:|---:|---:|---|---|---:|"
	// absentCell is a cell of a value that the row lacks: a compiler that did not build, a memory peak that the system does not give.
	absentCell = "—"
	// legacyMachine is the machine of a row whose Host cell names none, which is a row of the coordinator's: the rows before the
	// column (selftime.ps1) and those with a target alone were all taken on its machine.
	legacyMachine = "coordinator"
	// legacyHost is the Host cell of a row that has none.
	legacyHost = legacyMachine + " " + legacyTarget
	// legacyTarget is the only target that the rows before the machine's name were taken for.
	legacyTarget = "x64-windows"
	// hostSeparator divides the machine's name from the target in a Host cell.
	hostSeparator = " "
	// cellSeparator divides the cells of a row.
	cellSeparator = "|"
)

// The cells of a row, in the order of the header.
const (
	cellDate = iota
	cellCommit
	cellNote
	cellLines
	cellSeed
	cellC1
	cellC2
	cellText
	cellPeak
	cellCommitMB
	cellHost
	cellWatch
	cellCached
	cellCount
)

// bytesPerMegabyte is what the memory columns divide by.
const bytesPerMegabyte = 1 << 20

// selfTimeRecord is one measurement of the builds of self/, which row writes as a row. A duration or a size of 0 is one that was
// not measured, and its cell is absentCell.
type selfTimeRecord struct {
	// date is the day of the commit measured, as `git log --format=%cs` gives it: the rows are in the order of the commits.
	date, commit, note string
	// host is the Host cell: the machine's name and its target (hostCell).
	host string
	// lines are the lines of self/ that are not blank.
	lines int
	// seed, c1 and c2 are the wall time of the seed, of C1 and of C2 (the best of its runs) building self/.
	seed, c1, c2 time.Duration
	// textBytes is the size of C2's code (codeSize).
	textBytes uint64
	// peakResident and peakCommit are the most physical memory and the most committed memory of the C2 build whose time is c2.
	// Every system gives the first; only Windows gives the second.
	peakResident, peakCommit uint64
	// watch is the cell of the Watch column: what rose over the median of the host's last rows, "" when nothing did.
	watch string
	// cached is the wall time of C2 rebuilding self/ with a warm build cache after one module's source is touched (the best of
	// its runs, timeCachedRebuild), which the rows before the column lack.
	cached time.Duration
}

func millisCell(d time.Duration) string {
	if d == 0 {
		return absentCell
	}
	return strconv.FormatInt(d.Milliseconds(), 10)
}

func megabytesCell(bytes uint64) string {
	if bytes == 0 {
		return absentCell
	}
	return strconv.FormatFloat(float64(bytes)/bytesPerMegabyte, 'f', 1, 64)
}

func bytesCell(bytes uint64) string {
	if bytes == 0 {
		return absentCell
	}
	return strconv.FormatUint(bytes, 10)
}

// plainCell is text that a cell can hold: a bar or a line end in it would start another cell or row.
func plainCell(text string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(text, cellSeparator, "/")), " ")
}

// row is the line of the table that holds the record.
func (r selfTimeRecord) row() string {
	cells := [cellCount]string{
		cellDate:     r.date,
		cellCommit:   r.commit,
		cellNote:     plainCell(r.note),
		cellLines:    strconv.Itoa(r.lines),
		cellSeed:     millisCell(r.seed),
		cellC1:       millisCell(r.c1),
		cellC2:       millisCell(r.c2),
		cellText:     bytesCell(r.textBytes),
		cellPeak:     megabytesCell(r.peakResident),
		cellCommitMB: megabytesCell(r.peakCommit),
		cellHost:     r.host,
		cellWatch:    plainCell(r.watch),
		cellCached:   millisCell(r.cached),
	}
	return cellSeparator + " " + strings.Join(cells[:], " "+cellSeparator+" ") + " " + cellSeparator
}

// hostCell is the Host cell of a machine's row: its name and its target, which are compared only as the whole cell, since two
// machines of one target differ in their times as much as two targets do.
func hostCell(machine, target string) string { return machine + hostSeparator + target }

// readHostCell is the Host cell as the row has it: the whole cell for a row that names its machine, the coordinator's machine for a
// row with a target alone, and for one with no cell at all, the coordinator's x64-windows.
func readHostCell(cell string) string {
	switch {
	case cell == "":
		return legacyHost
	case !strings.Contains(cell, hostSeparator):
		return hostCell(legacyMachine, cell)
	}
	return cell
}

// selfTimeRow is a row of the table as it is read: what the union and the watch go by.
type selfTimeRow struct {
	text, date, commit string
	// host is the whole Host cell, machine and target (readHostCell).
	host  string
	lines int
	// c2 is C2's build time in milliseconds, 0 for a row of a build that did not happen.
	c2 float64
	// cached is C2's cached rebuild after a touch in milliseconds, 0 for a row without the column or without the rebuild.
	cached float64
}

// parseSelfTimeRow reads a line of the table. A row that was written before the Host column has no such cell, and a row of an
// earlier Host column has a target alone: both are the coordinator's (readHostCell); the first rows have no cell after the C2's
// either. It is false for a line that is no row.
func parseSelfTimeRow(line string) (selfTimeRow, bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, cellSeparator) {
		return selfTimeRow{}, false
	}
	cells := strings.Split(strings.TrimSuffix(strings.TrimPrefix(trimmed, cellSeparator), cellSeparator), cellSeparator)
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	if len(cells) <= cellC2 {
		return selfTimeRow{}, false
	}
	var hostText string
	if len(cells) > cellHost {
		hostText = cells[cellHost]
	}
	row := selfTimeRow{text: line, date: cells[cellDate], commit: cells[cellCommit], host: readHostCell(hostText)}
	row.lines, _ = strconv.Atoi(cells[cellLines])
	row.c2, _ = strconv.ParseFloat(cells[cellC2], 64)
	if len(cells) > cellCached {
		row.cached, _ = strconv.ParseFloat(cells[cellCached], 64)
	}
	return row, row.date != "" && row.commit != ""
}

// measures are the same commit when one's hash begins the other's: hosts abbreviate to different lengths, and the first rows give 7
// digits.
func sameCommit(a, b string) bool {
	return a != "" && b != "" && (strings.HasPrefix(a, b) || strings.HasPrefix(b, a))
}

// sameMeasurement is whether two rows are of one commit measured on one machine (the whole Host cell).
func (r selfTimeRow) sameMeasurement(other selfTimeRow) bool {
	return r.host == other.host && sameCommit(r.commit, other.commit)
}

// errNoSelfTimeTable is a file that has no table of the rows.
var errNoSelfTimeTable = errors.New("no table of self compile times (a line " + selfTimesHeader + ")")

// selfTimeTable finds the rows of the table in the lines of the file: lines[first:end].
func selfTimeTable(lines []string) (first, end int, err error) {
	header := slices.Index(lines, selfTimesHeader)
	if header < 0 {
		return 0, 0, errNoSelfTimeTable
	}
	first = header + 2
	if first > len(lines) {
		return 0, 0, errors.New("the table of self compile times has no separator row below its header")
	}
	end = first
	for end < len(lines) && strings.HasPrefix(lines[end], cellSeparator) {
		end++
	}
	return first, end, nil
}

// parseSelfTimeRows reads the lines of a table's rows.
func parseSelfTimeRows(lines []string) ([]selfTimeRow, error) {
	rows := make([]selfTimeRow, 0, len(lines))
	for _, line := range lines {
		row, ok := parseSelfTimeRow(line)
		if !ok {
			return nil, fmt.Errorf("the row %q of the table of self compile times cannot be read", line)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// readSelfTimeRows are the rows of the table in a file's text, in the order the file has them.
func readSelfTimeRows(text string) ([]selfTimeRow, error) {
	lines := splitRows(text)
	first, end, err := selfTimeTable(lines)
	if err != nil {
		return nil, err
	}
	return parseSelfTimeRows(lines[first:end])
}

// withSelfTimeRows is the text with the rows of its table put in the order of the commits' dates, the order they are in when the
// dates are equal, each commit measured on a host once, by the row that comes first: the text's lines but for the rows are as
// they are. replacing is the one row that is to take the place of an earlier row of its commit and machine.
func withSelfTimeRows(text string, replacing *selfTimeRow) (string, error) {
	lines := splitRows(text)
	first, end, err := selfTimeTable(lines)
	if err != nil {
		return "", err
	}
	rows, err := parseSelfTimeRows(lines[first:end])
	if err != nil {
		return "", err
	}
	var kept []selfTimeRow
	for _, row := range rows {
		if replacing != nil && row.sameMeasurement(*replacing) || slices.ContainsFunc(kept, row.sameMeasurement) {
			continue
		}
		kept = append(kept, row)
	}
	if replacing != nil {
		kept = append(kept, *replacing)
	}
	// The sort keeps the order of rows of one date, so that a new row follows the rows of its day.
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].date < kept[j].date })
	merged := slices.Clone(lines[:first])
	for _, row := range kept {
		merged = append(merged, row.text)
	}
	merged = append(merged, lines[end:]...)
	return joinRows(merged), nil
}

// insertSelfTimeRow is the text with the record's row in its table, replacing the row of the same commit and machine that is there.
func insertSelfTimeRow(text string, record selfTimeRecord) (string, error) {
	row, ok := parseSelfTimeRow(record.row())
	if !ok {
		return "", fmt.Errorf("the row %q cannot be read back", record.row())
	}
	return withSelfTimeRows(text, &row)
}

// unionSelfTimeRows merges the two sides of the file that both changed from base: the rows that either side added and none that a
// side deleted (unionRows), in the order of the dates of the commits, one for each commit and machine. A row of main's comes before
// a landing's of the same date.
func unionSelfTimeRows(base, ours, theirs string) (string, error) {
	return withSelfTimeRows(unionRows(base, ours, theirs), nil)
}

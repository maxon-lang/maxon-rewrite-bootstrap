package main

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// The watch of the self compile time. A landing that measures the build of self/ (selftime.go) compares C2's time, which is the
// compiler that the code generator of the landed code made, with the last rows of its own machine (the whole Host cell, never the target alone), and says so when it is slower: a
// landing's build is compared with its parent's to within 1.5% by `gate selfab`, which cannot see a slow drift over many landings,
// and this can. C2's cached rebuild after a touch in one module, the time an edit costs, is watched the same way.

const (
	// watchRows is how many of the machine's last rows the median is of.
	watchRows = 5
	// watchMinRows is how many of them a host needs before the watch says anything: a median of one or two builds is noise.
	watchMinRows = 3
	// watchPercent is how far over the median C2's time, or C2's time per thousand lines of self/, may be before the row is marked.
	watchPercent = 3.0
	// watchLinesPercent is how far from the row's line count another row's may be for the two to be compared per line: the time
	// of a build follows the size of self/, so a row of a much smaller or larger self/ says little of the time per line: 9ca14809
	// dropped 6% of the lines, and the median per line of the rows before it is of a self/ that is gone.
	watchLinesPercent = 3.0
	// watchMinLineRows is how many of the last watchRows rows must have a line count within watchLinesPercent of the row's for the
	// time per line to be compared; with fewer, only C2's time is, and the row says that the per-line watch was skipped.
	watchMinLineRows = 3
	// perLineSkipped is what the watch says of a row whose line count no longer matches the rows before it.
	perLineSkipped = "line count changed, per-line watch skipped"
	// linesPerThousand is what the lines of self/ are divided by for the time per thousand lines.
	linesPerThousand = 1000
)

// millis is C2's time in milliseconds.
func (r selfTimeRecord) millis() float64 { return float64(r.c2) / float64(time.Millisecond) }

// millisPerThousandLines is C2's time for each thousand lines of self/, 0 for a record without lines.
func (r selfTimeRecord) millisPerThousandLines() float64 {
	if r.lines == 0 {
		return 0
	}
	return r.millis() / (float64(r.lines) / linesPerThousand)
}

// selfTimeWatch is what the watch says of a new row.
type selfTimeWatch struct {
	// cell is the row's Watch cell, "" when nothing rose.
	cell string
	// words say the same in a sentence, which the landing's line carries.
	words string
	// note is what the watch did not do, said for a row that it did not mark too: the per-line watch skipped.
	note string
}

func (w selfTimeWatch) marked() bool { return w.cell != "" }

// text is what the landing's line and the output of `gate selftime` say of the watch: its words when the row is marked (which
// carry the note), the note alone when only that is to be said, and nothing otherwise.
func (w selfTimeWatch) text() string {
	if w.marked() {
		return w.words
	}
	return w.note
}

// median is the middle of the values, the mean of the two in the middle for an even count. It is 0 for none.
func median(values []float64) float64 {
	sorted := slices.Sorted(slices.Values(values))
	middle := len(sorted) / 2
	switch {
	case len(sorted) == 0:
		return 0
	case len(sorted)%2 == 1:
		return sorted[middle]
	}
	return (sorted[middle-1] + sorted[middle]) / 2
}

// percentOver is by how many percent the value is over the base.
func percentOver(value, base float64) float64 { return (value/base - 1) * 100 }

// watchSelfTime compares the record with the last watchRows rows of its machine that have a C2 time and lines, in the order the
// table has them, leaving out the row of the record's own commit, which the record replaces. C2's time is compared with the median
// of all of them. The time per thousand lines is compared only with the rows whose line count is within watchLinesPercent of the
// record's, and only when watchMinLineRows of them are: after a change of the size of self/ the rows before it are of another
// size, and the watch then says it skipped the per-line comparison, where C2's time is still held to its rule.
//
// The cached rebuild after a touch (the Cached column) is held to the same rule on its own: against the median of the last
// watchRows rows of the machine that have it, once watchMinRows do. The words say which of the two rose.
func watchSelfTime(rows []selfTimeRow, record selfTimeRecord) selfTimeWatch {
	var cells, words []string
	note, medianRows := watchC2(rows, record, &cells, &words)
	if cachedRows := watchCached(rows, record, &cells, &words); medianRows == 0 {
		medianRows = cachedRows
	}
	if len(cells) == 0 {
		return selfTimeWatch{note: note}
	}
	if note != "" {
		words = append(words, note)
	}
	return selfTimeWatch{
		cell:  strings.Join(cells, ", "),
		words: fmt.Sprintf("WATCH: %s (medians of the last %d rows of %s, over %.0f%% is marked)", strings.Join(words, "; "), medianRows, record.host, watchPercent),
		note:  note,
	}
}

// machineHistory is the last watchRows rows of the record's machine that have the value, leaving out the row of the record's own
// commit; none when fewer than watchMinRows do.
func machineHistory(rows []selfTimeRow, record selfTimeRecord, has func(selfTimeRow) bool) []selfTimeRow {
	var history []selfTimeRow
	for _, row := range rows {
		if row.host == record.host && has(row) && !sameCommit(row.commit, record.commit) {
			history = append(history, row)
		}
	}
	if len(history) < watchMinRows {
		return nil
	}
	return history[max(0, len(history)-watchRows):]
}

// watchCached adds the cell and words of a cached rebuild over the median of the machine's last rows that have one, and gives how
// many rows the median is of (0 when it was not compared).
func watchCached(rows []selfTimeRow, record selfTimeRecord, cells, words *[]string) int {
	if record.cached == 0 {
		return 0
	}
	history := machineHistory(rows, record, func(row selfTimeRow) bool { return row.cached > 0 })
	if history == nil {
		return 0
	}
	var times []float64
	for _, row := range history {
		times = append(times, row.cached)
	}
	cached := float64(record.cached) / float64(time.Millisecond)
	medianTime := median(times)
	if rise := percentOver(cached, medianTime); rise > watchPercent {
		*cells = append(*cells, fmt.Sprintf("Cached +%.1f%%", rise))
		*words = append(*words, fmt.Sprintf("the cached rebuild after a touch took %.0f ms, %.1f%% over the median %.0f ms", cached, rise, medianTime))
	}
	return len(history)
}

// watchC2 adds the cells and words of C2's time and time per thousand lines over the medians of the machine's last rows, and gives
// the note of a skipped per-line comparison and how many rows the median is of (0 when it was not compared).
func watchC2(rows []selfTimeRow, record selfTimeRecord, cells, words *[]string) (string, int) {
	if record.c2 == 0 || record.lines == 0 {
		return "", 0
	}
	history := machineHistory(rows, record, func(row selfTimeRow) bool { return row.c2 > 0 && row.lines > 0 })
	if history == nil {
		return "", 0
	}
	var times, perThousand []float64
	for _, row := range history {
		times = append(times, row.c2)
		if math.Abs(percentOver(float64(row.lines), float64(record.lines))) <= watchLinesPercent {
			perThousand = append(perThousand, row.c2/(float64(row.lines)/linesPerThousand))
		}
	}
	c2, perKiloline := record.millis(), record.millisPerThousandLines()
	medianTime := median(times)
	timeRise := percentOver(c2, medianTime)

	if timeRise > watchPercent {
		*cells = append(*cells, fmt.Sprintf("C2 +%.1f%%", timeRise))
		*words = append(*words, fmt.Sprintf("C2 took %.0f ms, %.1f%% over the median %.0f ms", c2, timeRise, medianTime))
	}
	note := ""
	if len(perThousand) < watchMinLineRows {
		note = perLineSkipped
	} else if medianPer := median(perThousand); percentOver(perKiloline, medianPer) > watchPercent {
		perRise := percentOver(perKiloline, medianPer)
		*cells = append(*cells, fmt.Sprintf("ms per 1000 lines +%.1f%%", perRise))
		*words = append(*words, fmt.Sprintf("C2 took %.1f ms per 1000 lines of self/, %.1f%% over the median %.1f of the %d rows of about this many lines", perKiloline, perRise, medianPer, len(perThousand)))
	}
	return note, len(history)
}

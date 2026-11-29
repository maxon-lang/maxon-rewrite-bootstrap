package main

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// The watch of the self compile time. A landing that measures the build of self/ (selftime.go) compares C2's time, which is the
// compiler that the code generator of the landed code made, with the last rows of its own machine (the whole Host cell, never the target alone), and says so when it is slower: a
// landing's build is compared with its parent's to within 1.5% by `cmd/selfab`, which cannot see a slow drift over many landings,
// and this can.

const (
	// watchRows is how many of the machine's last rows the median is of.
	watchRows = 5
	// watchMinRows is how many of them a host needs before the watch says anything: a median of one or two builds is noise.
	watchMinRows = 3
	// watchPercent is how far over the median C2's time, or C2's time per thousand lines of self/, may be before the row is marked.
	watchPercent = 3.0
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
}

func (w selfTimeWatch) marked() bool { return w.cell != "" }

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
// table has them, leaving out the row of the record's own commit, which the record replaces.
func watchSelfTime(rows []selfTimeRow, record selfTimeRecord) selfTimeWatch {
	if record.c2 == 0 || record.lines == 0 {
		return selfTimeWatch{}
	}
	var history []selfTimeRow
	for _, row := range rows {
		if row.host == record.host && row.c2 > 0 && row.lines > 0 && !sameCommit(row.commit, record.commit) {
			history = append(history, row)
		}
	}
	if len(history) < watchMinRows {
		return selfTimeWatch{}
	}
	history = history[max(0, len(history)-watchRows):]
	var times, perThousand []float64
	for _, row := range history {
		times = append(times, row.c2)
		perThousand = append(perThousand, row.c2/(float64(row.lines)/linesPerThousand))
	}
	c2, perKiloline := record.millis(), record.millisPerThousandLines()
	medianTime, medianPer := median(times), median(perThousand)
	timeRise, perRise := percentOver(c2, medianTime), percentOver(perKiloline, medianPer)

	var cells, words []string
	if timeRise > watchPercent {
		cells = append(cells, fmt.Sprintf("C2 +%.1f%%", timeRise))
		words = append(words, fmt.Sprintf("C2 took %.0f ms, %.1f%% over the median %.0f ms", c2, timeRise, medianTime))
	}
	if perRise > watchPercent {
		cells = append(cells, fmt.Sprintf("ms per 1000 lines +%.1f%%", perRise))
		words = append(words, fmt.Sprintf("C2 took %.1f ms per 1000 lines of self/, %.1f%% over the median %.1f", perKiloline, perRise, medianPer))
	}
	if len(cells) == 0 {
		return selfTimeWatch{}
	}
	return selfTimeWatch{
		cell:  strings.Join(cells, ", "),
		words: fmt.Sprintf("WATCH: %s (medians of the last %d rows of %s, over %.0f%% is marked)", strings.Join(words, "; "), len(history), record.host, watchPercent),
	}
}

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// A row of specs/passed.txt is `file.md: test`, which every target is held to, or has a scope, `file.md: test @x64-windows,x64-linux`,
// which only the targets it names are held to (README, "Tests"). The spec runner defines the grammar (self/driver/passedlist.maxon)
// and enforces it; this is the one place in Go that reads it, for the landing's merge of two lists and for the gate's count of the
// scoped rows. A test holds scopeMarker, scopeSeparator and recordingHosts to the runner's.
const (
	// scopeMarker stands between a row's test and its scope.
	scopeMarker = " @"
	// scopeSeparator stands between the targets of a scope.
	scopeSeparator = ","
)

// recordingHosts are the targets whose gates write the list, in the order that a scope names them. arm64-linux runs the spec tests
// in CI alone and never records, so it holds the unscoped rows only.
var recordingHosts = []string{"x64-windows", "x64-linux", "arm64-macos"}

// passedRow is a row of the list: the test, and the targets that hold it, none for a row that every target holds.
type passedRow struct {
	key   string
	scope []string
}

func (r passedRow) String() string {
	if len(r.scope) == 0 {
		return r.key
	}
	return r.key + scopeMarker + strings.Join(r.scope, scopeSeparator)
}

// parsePassedRow reads a row, and refuses one that is malformed: a scope that is empty or names a target that does not record, or
// names one twice or out of the order of recordingHosts.
func parsePassedRow(line string) (passedRow, error) {
	key, scope, scoped := strings.Cut(line, scopeMarker)
	if !scoped {
		return passedRow{key: line}, nil
	}
	if key == "" {
		return passedRow{}, fmt.Errorf("%s: the row has no test before its scope", line)
	}
	next := 0
	var names []string
	for name := range strings.SplitSeq(scope, scopeSeparator) {
		at := slices.Index(recordingHosts, name)
		switch {
		case at < 0:
			return passedRow{}, fmt.Errorf("%s: %q is no target that records (a scope is some of %s)", line, name, strings.Join(recordingHosts, scopeSeparator))
		case at < next:
			return passedRow{}, fmt.Errorf("%s: %q is repeated or out of order (a scope names its targets in the order %s)", line, name, strings.Join(recordingHosts, scopeSeparator))
		}
		next = at + 1
		names = append(names, name)
	}
	return passedRow{key: key, scope: names}, nil
}

// parsePassedRows reads a list, with a line number on the error of the first row that is malformed, and with one row to each
// test (withOneRowToATest).
func parsePassedRows(text string) ([]passedRow, error) {
	var rows []passedRow
	for n, line := range splitRows(text) {
		if line == "" {
			continue
		}
		row, err := parsePassedRow(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", n+1, err)
		}
		rows = append(rows, row)
	}
	return withOneRowToATest(rows), nil
}

// withOneRowToATest is the rows with one row for each test, in the order of each test's first row, and the scope of each the
// united scope of all its rows (mergeScopes). A list that holds a test twice is one that git merged line by line, where each side
// gave the test's row other hosts and the two lines did not meet: no host is then taken out of a scope by the row that is read
// last, and a row that every target holds stays so. The spec runner reads the list the same way (self/driver/passedlist.maxon).
func withOneRowToATest(rows []passedRow) []passedRow {
	at := make(map[string]int, len(rows))
	united := make([]passedRow, 0, len(rows))
	for _, r := range rows {
		i, seen := at[r.key]
		if !seen {
			at[r.key] = len(united)
			united = append(united, r)
			continue
		}
		united[i].scope = mergeScopes(united[i].scope, r.scope)
	}
	return united
}

// mergeScopes is the scope of a row that two lists both hold: every target that either names, in the order of recordingHosts, and
// none, every target, when either holds the row for every target.
func mergeScopes(a, b []string) []string {
	if len(a) == 0 || len(b) == 0 {
		return nil
	}
	var merged []string
	for _, host := range recordingHosts {
		if slices.Contains(a, host) || slices.Contains(b, host) {
			merged = append(merged, host)
		}
	}
	return merged
}

// unionPassedRows merges the two sides of the list that both changed from base: every test that either side added, and none that a
// side deleted, as unionRows does for any list of rows, and for a test both sides hold the union of their scopes (a side that
// holds it for every target wins). The rows are sorted by test, as the spec runner writes them. A side that is not a list is
// refused, naming it.
func unionPassedRows(base, ours, theirs string) (string, error) {
	baseRows, err := parsePassedRows(base)
	if err != nil {
		return "", fmt.Errorf("the common ancestor: %w", err)
	}
	ourRows, err := parsePassedRows(ours)
	if err != nil {
		return "", fmt.Errorf("main: %w", err)
	}
	theirRows, err := parsePassedRows(theirs)
	if err != nil {
		return "", fmt.Errorf("the landing: %w", err)
	}
	inBase, inOurs, inTheirs := keySet(baseRows), keySet(ourRows), keySet(theirRows)
	var kept []passedRow
	for _, r := range ourRows {
		if !inBase[r.key] || inTheirs[r.key] {
			kept = append(kept, r)
		}
	}
	for _, r := range theirRows {
		if !inBase[r.key] || inOurs[r.key] {
			kept = append(kept, r)
		}
	}
	united := withOneRowToATest(kept)
	slices.SortFunc(united, func(a, b passedRow) int { return strings.Compare(a.key, b.key) })
	rows := make([]string, 0, len(united))
	for _, r := range united {
		rows = append(rows, r.String())
	}
	return joinRows(rows), nil
}

func keySet(rows []passedRow) map[string]bool {
	set := make(map[string]bool, len(rows))
	for _, r := range rows {
		set[r.key] = true
	}
	return set
}

// scopedRows are the rows of the list that are scoped, in the list's order.
func scopedRows(rows []passedRow) []passedRow {
	return slices.DeleteFunc(slices.Clone(rows), func(r passedRow) bool { return len(r.scope) == 0 })
}

// scopedCount is how the spec step's line says how many of the listed rows are scoped.
func scopedCount(rows []passedRow) string {
	return fmt.Sprintf("%d of the %d listed rows are scoped", len(scopedRows(rows)), len(rows))
}

// scopedNames are the lines that name each scoped row with its scope, so that a pass that only some platforms have seen stays in
// view until the others record it.
func scopedNames(rows []passedRow) []string {
	var lines []string
	for _, r := range scopedRows(rows) {
		lines = append(lines, "  "+r.String())
	}
	return lines
}

// scopedHeading comes before the names of the scoped rows.
const scopedHeading = "scoped rows, held by the targets they name only (passes that the other recording hosts have not seen yet):"

// listedScopedCount is scopedReport's count for specs/passed.txt as it is, for the lines of the regeneration that count a run.
func listedScopedCount() (string, error) {
	count, _, err := scopedReport(abs(filepath.Join(specsDir, specsPassedFile)))
	return count, err
}

// readPassedList reads the list of the tests that pass at path.
func readPassedList(path string) ([]passedRow, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	rows, err := parsePassedRows(string(text))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return rows, nil
}

// scopedReport is the count of scoped rows in the list at path that the spec step's line ends with, and the lines that name each
// of them. A list with a malformed row is refused.
func scopedReport(path string) (string, []string, error) {
	rows, err := readPassedList(path)
	if err != nil {
		return "", nil, err
	}
	return scopedCount(rows), scopedNames(rows), nil
}

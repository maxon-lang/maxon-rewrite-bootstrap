package main

import (
	pathpkg "path"
	"slices"
	"strings"
)

// The files that every landing of the front end changes are the generated ones, the lists that the regeneration of specs/ writes
// and the skip table that rows are appended to. Two landings that both changed one did not break each other by that: git
// merges it, or a tool does (resolutionOf), and the landing writes the generated ones again from the merged inputs, so such a
// file is no common file for the choice of the tier (landtier.go).

// conflictResolution is how a landing resolves a file that a rebase could not merge, when a tool can.
type conflictResolution int

const (
	// resolveByHand is every file that no tool merges: the landing stops and names it.
	resolveByHand conflictResolution = iota
	// resolveRowsSorted is the list of passes, kept in the order the program that writes it sorts them in: the union of the two
	// sides' rows, a row both hold having the union of their scopes (passedRowsUnion, gate passedrows union).
	resolveRowsSorted
	// resolveRowsInFileOrder is a table of rows that people append to: the union of the two sides' rows, each side's rows where
	// they were.
	resolveRowsInFileOrder
	// resolveSelfTimes is the table of the self compile times: the union of the two sides' rows in the order of the dates of the
	// commits they measure, one row for each commit and machine (unionSelfTimeRows).
	resolveSelfTimes
	// resolveRegenerate is a file that a generator writes: main's copy stays and the landing writes it again from the merged
	// inputs.
	resolveRegenerate
)

// specsPassedPath is the list of the tests that pass, with slashes as git names it.
const specsPassedPath = specsDir + "/" + specsPassedFile

// specsOutput tells whether a path, with slashes, is a file that the regeneration of specs/ writes: the converted spec files
// (convertSpecs) and the list of passes (gate specs, with --record-passed).
func specsOutput(path string) bool {
	dir, name := pathpkg.Split(path)
	return dir == specsDir+"/" && (convertedSpec(name) || name == specsPassedFile)
}

// resolutionOf says how a conflict in the file is resolved. The files that a generator writes (isGeneratedFile, which the check
// of the generators goes by) and those that the regeneration of specs/ writes (specsOutput, which convertSpecs deletes and
// writes) are written again; the list of passes, which the spec runner writes sorted, and the skip table are the union of the
// rows of the two sides, and so is the table of the self compile times, which every landing that changes the compiler appends a row to.
func resolutionOf(path string) conflictResolution {
	switch {
	case path == specsPassedPath:
		return resolveRowsSorted
	case path == skipTable:
		return resolveRowsInFileOrder
	case path == selfTimesPath:
		return resolveSelfTimes
	case isGeneratedFile(path) || specsOutput(path):
		return resolveRegenerate
	}
	return resolveByHand
}

// regeneratedFile tells whether a file is one that a landing merges by tool or writes again, which is what stops it from being
// a common file.
func regeneratedFile(path string) bool { return resolutionOf(path) != resolveByHand }

// splitRows is the rows of a text, without the line end of the last one.
func splitRows(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

func joinRows(rows []string) string {
	if len(rows) == 0 {
		return ""
	}
	return strings.Join(rows, "\n") + "\n"
}

func rowSet(rows []string) map[string]bool {
	set := make(map[string]bool, len(rows))
	for _, r := range rows {
		set[r] = true
	}
	return set
}

// unionRows merges the two sides of a table of rows that both changed from base: every row that either side added, and no row
// that a side deleted, so that a row that one side removed does not come back for the other's not knowing of it. Ours keeps its
// rows where they are and a row that theirs added goes after the row it followed, and after the rows that ours added there, so
// that two sides that appended to the end have main's rows first. The list of passes is merged by passedRowsUnion.
func unionRows(base, ours, theirs string) string {
	baseRows, ourRows, theirRows := splitRows(base), splitRows(ours), splitRows(theirs)
	inBase, inOurs, inTheirs := rowSet(baseRows), rowSet(ourRows), rowSet(theirRows)
	var rows []string
	for _, r := range ourRows {
		if !inBase[r] || inTheirs[r] {
			rows = append(rows, r)
		}
	}
	// at is where the row of theirs that came before is in rows, -1 before the first.
	at := -1
	for _, r := range theirRows {
		switch {
		case inOurs[r]:
			if i := slices.Index(rows[at+1:], r); i >= 0 {
				at += 1 + i
			}
		case !inBase[r]:
			at++
			for at < len(rows) && !inBase[rows[at]] && !inTheirs[rows[at]] {
				at++
			}
			rows = slices.Insert(rows, at, r)
			inOurs[r] = true
		}
	}
	return joinRows(rows)
}

// porcelainPaths are the files that the lines of `git status --porcelain` name, the new name of a renamed one.
func porcelainPaths(porcelain string) []string {
	const statusColumns = 3
	const renameArrow = " -> "
	var paths []string
	for line := range strings.SplitSeq(porcelain, "\n") {
		if len(line) <= statusColumns {
			continue
		}
		path := line[statusColumns:]
		if _, renamed, ok := strings.Cut(path, renameArrow); ok {
			path = renamed
		}
		paths = append(paths, path)
	}
	return paths
}

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleSkipTable = `function codeSkipTable() returns CodeSkips
	skips.push(CodeSkip.make("E1", reported: "E2", line: "<!-- skip: a -->\n"))
	skips.push(CodeSkip.naming("a.md", "a.one", line: "<!-- skip: b -->\n"))
	skips.push(CodeSkip.nativeOnly("a.md", "*", line: "<!-- native: c -->\n"))
	skips.push(CodeSkip.byHand("b.md", "b.one", line: "<!-- manual: d -->\n"))
	skips.push(CodeSkip.slowTool("b.md", "*", line: "<!-- deadline: e -->\n"))
end 'codeSkipTable'
`

func skipRowsOf(t *testing.T, table string) skipRows {
	t.Helper()
	path := filepath.Join(t.TempDir(), "skips_gen.maxon")
	if err := os.WriteFile(path, []byte(table), 0o644); err != nil {
		t.Fatal(err)
	}
	rows, err := readSkipRows(path)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// A row that names a spec file changes the key of that file alone, and any other row changes every file's.
func TestFixKeyFollowsOnlyTheRowsThatCanReachTheFile(t *testing.T) {
	base := skipRowsOf(t, sampleSkipTable)
	if len(base.forFile) != 2 {
		t.Fatalf("the rows name %d files, not a.md and b.md", len(base.forFile))
	}
	key := func(rows skipRows, name string) string { return fixKey("sources", rows, name, "text") }

	named := skipRowsOf(t, strings.Replace(sampleSkipTable, `"a.one"`, `"a.two"`, 1))
	if key(named, "a.md") == key(base, "a.md") {
		t.Error("a row that names a.md left its key as it was")
	}
	if key(named, "b.md") != key(base, "b.md") || key(named, "c.md") != key(base, "c.md") {
		t.Error("a row that names a.md changed the key of another file")
	}

	global := skipRowsOf(t, strings.Replace(sampleSkipTable, `reported: "E2"`, `reported: "E3"`, 1))
	for _, name := range []string{"a.md", "b.md", "c.md"} {
		if key(global, name) == key(base, name) {
			t.Errorf("a row that names no file left the key of %s as it was", name)
		}
	}
	if fixKey("other", base, "a.md", "text") == key(base, "a.md") || fixKey("sources", base, "a.md", "other") == key(base, "a.md") {
		t.Error("the compiler's sources or the file's text left its key as it was")
	}
}

// Every row of the checked-in table that names a file is one that readSkipRows takes for it: the table is the one the
// compiler is built with, so a row it missed would be a change that no key follows.
func TestEverySkipRowThatNamesAFileIsKeyedByIt(t *testing.T) {
	rows, err := readSkipRows(filepath.Join("..", "..", skipTablePath))
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join("..", "..", skipTablePath))
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		named := strings.Contains(line, "CodeSkip.naming(") || strings.Contains(line, "CodeSkip.byHand(") || strings.Contains(line, "CodeSkip.nativeOnly(") || strings.Contains(line, "CodeSkip.slowTool(")
		if named && !fileRow.MatchString(line) {
			t.Errorf("a row that names a spec file is not read as one: %s", line)
		}
	}
	if len(rows.forFile) == 0 {
		t.Error("no row of the table names a spec file")
	}
}

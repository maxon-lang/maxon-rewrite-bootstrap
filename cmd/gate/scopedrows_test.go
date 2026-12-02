package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestParsePassedRow(t *testing.T) {
	for _, c := range []struct {
		line  string
		key   string
		scope []string
	}{
		{"a.md: one", "a.md: one", nil},
		{"a.md: one @x64-windows", "a.md: one", []string{"x64-windows"}},
		{"a.md: one @x64-windows,x64-linux", "a.md: one", []string{"x64-windows", "x64-linux"}},
		{"a.md: one @x64-windows,x64-linux,arm64-macos", "a.md: one", []string{"x64-windows", "x64-linux", "arm64-macos"}},
		{"a.md: one @arm64-macos", "a.md: one", []string{"arm64-macos"}},
	} {
		row, err := parsePassedRow(c.line)
		if err != nil || row.key != c.key || !slices.Equal(row.scope, c.scope) {
			t.Errorf("%q is read as %+v, %v, want %q scoped to %v", c.line, row, err, c.key, c.scope)
		}
		if row.String() != c.line {
			t.Errorf("%q is written as %q", c.line, row.String())
		}
	}
}

func TestParsePassedRowRefusesWhatIsMalformed(t *testing.T) {
	for line, mentions := range map[string]string{
		"a.md: one @":                        "no target that records",
		"a.md: one @x64-windows,":            "no target that records",
		"a.md: one @x64-windos":              "x64-windos",
		"a.md: one @arm64-linux":             "arm64-linux",
		"a.md: one @x64-linux,x64-windows":   "out of order",
		"a.md: one @x64-windows,x64-windows": "repeated",
		"a.md: one @ x64-windows":            "no target that records",
		" @x64-windows":                      "no test before",
	} {
		if _, err := parsePassedRow(line); err == nil || !strings.Contains(err.Error(), mentions) {
			t.Errorf("%q: the error is %v, want it to say %q", line, err, mentions)
		}
	}
	if _, err := parsePassedRows("a.md: ok\nb.md: bad @macos\n"); err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Errorf("a list with a bad second row: the error is %v, want it to name line 2", err)
	}
}

// A list that holds a test twice, as a line-by-line merge by git can leave it with no conflict, reads as one row to the test.
func TestADuplicateKeyUnitesTheScopesOfItsRows(t *testing.T) {
	for _, c := range []struct {
		name string
		list string
		want string
	}{
		{"the scopes are united in the order of the hosts",
			"a.md: one @x64-windows,arm64-macos\nb.md: two\na.md: one @x64-windows,x64-linux\n", "a.md: one @x64-windows,x64-linux,arm64-macos\nb.md: two\n"},
		{"three rows of a test", "a.md: one @arm64-macos\na.md: one @x64-windows\na.md: one @x64-linux\n", "a.md: one @x64-windows,x64-linux,arm64-macos\n"},
		{"the same scope twice is itself", "a.md: one @x64-linux\na.md: one @x64-linux\n", "a.md: one @x64-linux\n"},
		{"an unscoped row wins when it is last", "a.md: one @x64-windows\na.md: one\n", "a.md: one\n"},
		{"an unscoped row wins when it is first", "a.md: one\na.md: one @x64-windows\n", "a.md: one\n"},
		{"an unscoped row wins between two scoped ones", "a.md: one @x64-windows\na.md: one\na.md: one @arm64-macos\n", "a.md: one\n"},
	} {
		rows, err := parsePassedRows(c.list)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		var got []string
		for _, r := range rows {
			got = append(got, r.String())
		}
		if text := joinRows(got); text != c.want {
			t.Errorf("%s: the rows are %q, want %q", c.name, text, c.want)
		}
	}
}

// The count and the names of the scoped rows are of the tests, not of the lines.
func TestScopedReportCountsATestOnceWhateverItsLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), specsPassedFile)
	if err := os.WriteFile(path, []byte("a: t @x64-windows,arm64-macos\nb: u\na: t @x64-windows,x64-linux\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	count, names, err := scopedReport(path)
	if err != nil || count != "1 of the 2 listed rows are scoped" {
		t.Errorf("the count is %q, %v", count, err)
	}
	if want := []string{"  a: t @x64-windows,x64-linux,arm64-macos"}; !slices.Equal(names, want) {
		t.Errorf("the names are %q, want %q", names, want)
	}
}

// The list as it is committed is one that the parser accepts.
func TestTheCommittedListParses(t *testing.T) {
	text, err := os.ReadFile(filepath.Join("..", "..", specsDir, specsPassedFile))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parsePassedRows(string(text)); err != nil {
		t.Error(err)
	}
}

// The grammar is the spec runner's: the marker, the separator and the recording hosts of this file are those of
// self/driver/passedlist.maxon.
func TestScopeGrammarIsTheRunners(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "self", "driver", "passedlist.maxon"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	for name, want := range map[string]string{"scopeMarker": scopeMarker, "scopeSeparator": scopeSeparator} {
		if !strings.Contains(text, "let "+name+" = \""+want+"\"\n") {
			t.Errorf("passedlist.maxon does not define %s as %q", name, want)
		}
	}
	var hosts []string
	for _, m := range regexp.MustCompile(`hosts\.push\("([a-z0-9-]+)"\)`).FindAllStringSubmatch(text, -1) {
		hosts = append(hosts, m[1])
	}
	if !slices.Equal(hosts, recordingHosts) {
		t.Errorf("passedlist.maxon records on %v, the gate on %v", hosts, recordingHosts)
	}
	for _, host := range recordingHosts {
		if !slices.Contains(targets, host) {
			t.Errorf("%s is a recording host and no target of the gate", host)
		}
	}
	if slices.Contains(recordingHosts, "arm64-linux") {
		t.Error("arm64-linux runs in CI only and records nothing")
	}
}

// The step that records x64-linux under WSL asks the runner for the rows that a scope leaves x64-linux out of, by the runner's flag.
func TestTheLinuxStepUsesTheRunnersFlag(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "self", "commandline", "flags.maxon"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "export let onlyScopedElsewhereFlag = \"" + onlyScopedElsewhereFlag + "\"\n"; !strings.Contains(string(source), want) {
		t.Errorf("self/commandline/flags.maxon does not define %s", want)
	}
	if !slices.Contains(recordingHosts, linuxTarget) || !slices.Contains(targets, linuxTarget) {
		t.Errorf("%s is no recording host of the list", linuxTarget)
	}
}

func TestRowsScopedWithoutATargetAndTheOnesThatGainedIt(t *testing.T) {
	before, err := parsePassedRows("a: every\nb: one @x64-windows,arm64-macos\nc: two @x64-windows,x64-linux\nd: three @arm64-macos\ne: four @x64-windows\n")
	if err != nil {
		t.Fatal(err)
	}
	var lacking []string
	for _, r := range scopedWithout(before, linuxTarget) {
		lacking = append(lacking, r.key)
	}
	if want := []string{"b: one", "d: three", "e: four"}; !slices.Equal(lacking, want) {
		t.Errorf("the rows scoped without %s are %q, want %q: the unscoped and the ones that name it are held already", linuxTarget, lacking, want)
	}
	after, err := parsePassedRows("a: every\nb: one\nc: two @x64-windows,x64-linux\nd: three @arm64-macos\ne: four @x64-windows,x64-linux\n")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := gainedTarget(before, after, linuxTarget), []string{"b: one", "e: four"}; !slices.Equal(got, want) {
		t.Errorf("the rows that gained %s are %q, want %q: one that every target holds now and one that names it", linuxTarget, got, want)
	}
}

func TestUnionOfScopedRows(t *testing.T) {
	for _, c := range []struct {
		name               string
		base, ours, theirs string
		want               string
	}{
		{"the scopes of a row both sides changed are united, in the order of the hosts",
			"a: t @x64-windows\n", "a: t @x64-windows,arm64-macos\n", "a: t @x64-windows,x64-linux\n", "a: t @x64-windows,x64-linux,arm64-macos\n"},
		{"a row that one side scoped to more is that scope",
			"a: t @x64-windows\n", "a: t @x64-windows\n", "a: t @x64-windows,x64-linux\n", "a: t @x64-windows,x64-linux\n"},
		{"a row that is scoped and unscoped is unscoped",
			"a: t @x64-windows\n", "a: t\n", "a: t @x64-windows,x64-linux\n", "a: t\n"},
		{"a row that is unscoped on the other side is unscoped",
			"a: t @x64-windows\n", "a: t @x64-linux\n", "a: t\n", "a: t\n"},
		{"two new rows of one test are united",
			"", "a: t @x64-linux\n", "a: t @arm64-macos\n", "a: t @x64-linux,arm64-macos\n"},
		{"a side that holds a test twice gives it one row",
			"", "a: t @x64-linux\nb: u\na: t @arm64-macos\n", "b: u\n", "a: t @x64-linux,arm64-macos\nb: u\n"},
		{"the rows come out sorted by test with their scopes",
			"b: t\n", "b: t\na: new @x64-windows\n", "b: t\nc: new @arm64-macos\n", "a: new @x64-windows\nb: t\nc: new @arm64-macos\n"},
		{"a row that main deleted stays deleted, whatever the landing did to its scope",
			"a: t @x64-windows\nb: u\n", "b: u\n", "a: t @x64-windows,x64-linux\nb: u\n", "b: u\n"},
		{"a row that the landing deleted stays deleted",
			"a: t @x64-windows\nb: u\n", "a: t @x64-windows,x64-linux\nb: u\n", "b: u\n", "b: u\n"},
	} {
		got, err := unionPassedRows(c.base, c.ours, c.theirs)
		if err != nil || got != c.want {
			t.Errorf("%s: the union is %q, %v, want %q", c.name, got, err, c.want)
		}
	}
}

func TestUnionOfPassedRowsRefusesAMalformedSide(t *testing.T) {
	for _, side := range []struct{ name, base, ours, theirs string }{
		{"the common ancestor", "a: t @bad\n", "a: t\n", "a: t\n"},
		{"main", "a: t\n", "a: t @bad\n", "a: t\n"},
		{"the landing", "a: t\n", "a: t\n", "a: t @bad\n"},
	} {
		if _, err := unionPassedRows(side.base, side.ours, side.theirs); err == nil || !strings.Contains(err.Error(), side.name) {
			t.Errorf("a malformed row of %s: the error is %v, want it to name the side", side.name, err)
		}
	}
}

func TestScopedReportCountsAndNamesTheScopedRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), specsPassedFile)
	if err := os.WriteFile(path, []byte("a: t\nb: u @x64-windows\nc: v\nd: w @x64-windows,x64-linux\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	count, names, err := scopedReport(path)
	if err != nil || count != "2 of the 4 listed rows are scoped" {
		t.Errorf("the count is %q, %v", count, err)
	}
	if want := []string{"  b: u @x64-windows", "  d: w @x64-windows,x64-linux"}; !slices.Equal(names, want) {
		t.Errorf("the names are %q, want %q", names, want)
	}
	if err := os.WriteFile(path, []byte("a: t @nowhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := scopedReport(path); err == nil {
		t.Error("a list with a malformed row is reported on")
	}
}

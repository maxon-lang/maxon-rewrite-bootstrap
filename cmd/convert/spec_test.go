package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const specFile = "---\r\nfeature: demo\r\n---\r\n\r\n## Documentation\r\n\r\n```maxon\r\nlet docs = 1.5\r\n```\r\n\r\n" +
	"## Tests\r\n\r\n" +
	"<!-- test: clean -->\r\nWhat the test shows.\r\n```maxon\r\nfunction main() returns ExitCode\r\n\t\tlet x = 3\r\n\r\n\t\treturn x\r\nend 'main'\r\n```\r\n```exitcode\r\n3\r\n```\r\n\r\n" +
	"<!-- test: unsupported -->\r\n<!-- Args: 1 -->\r\n```maxon\r\nfunction main() returns ExitCode\r\n\tlet p = Name from x\r\n\treturn 0\r\nend 'main'\r\n```\r\n```exitcode\r\n0\r\n```\r\n\r\n" +
	"<!-- test: two-files -->\r\n```maxon\r\n// --- file: lib/a.maxon\r\nexport function a() returns ExitCode\r\n\t\treturn 1\r\nend 'a'\r\n\r\n// --- file: main.maxon\r\nfunction main() returns ExitCode\r\n\treturn a()\r\nend 'main'\r\n```\r\n```exitcode\r\n1\r\n```\r\n\r\n" +
	"<!-- test: syntax-error -->\r\n```maxon\r\nfunction main() returns ExitCode\r\n\treturn (\r\nend 'main'\r\n```\r\n```maxoncstderr\r\nerror E2001: <fragment>:3:1: oops\r\n```\r\n\r\n" +
	"<!-- test: quoted -->\r\n```text\r\n<!-- test: not a test -->\r\n```\r\n"

func TestConvertSpecConvertsEachTestsBlockAndMarksTheOnesThatWarned(t *testing.T) {
	res := ConvertSpec("demo.md", specFile)
	if len(res.Tests) != 5 {
		t.Fatalf("tests = %+v", res.Tests)
	}
	wantSkips := map[string]int{"unsupported": 1}
	for _, test := range res.Tests {
		if len(test.Skips) != wantSkips[test.Name] {
			t.Errorf("test %q has skips %q", test.Name, test.Skips)
		}
	}

	want := "---\nfeature: demo\n---\n\n## Documentation\n\n```maxon\nlet docs = 1.5\n```\n\n" +
		"## Tests\n\n" +
		"<!-- test: clean -->\nWhat the test shows.\n```maxon\nfunction main() returns ExitCode\n\tlet x = 3\n\treturn x\nend 'main'\n```\n```exitcode\n3\n```\n\n" +
		"<!-- test: unsupported -->\n<!-- skip: 'Type from value' takes an array literal or a string literal in minimaxon, not another value -->\n<!-- Args: 1 -->\n```maxon\nfunction main() returns ExitCode\n\t// TODO: 'Type from value' takes an array literal or a string literal in minimaxon, not another value\n\tlet p = Name from x\n\treturn 0\nend 'main'\n```\n```exitcode\n0\n```\n\n" +
		"<!-- test: two-files -->\n```maxon\n// --- file: lib/a.maxon\nexport function a() returns ExitCode\n\treturn 1\nend 'a'\n\n// --- file: main.maxon\nfunction main() returns ExitCode\n\treturn a()\nend 'main'\n```\n```exitcode\n1\n```\n\n" +
		"<!-- test: syntax-error -->\n```maxon\nfunction main() returns ExitCode\n\treturn (\nend 'main'\n```\n```maxoncstderr\nerror E2001: <fragment>:3:1: oops\n```\n\n" +
		"<!-- test: quoted -->\n```text\n<!-- test: not a test -->\n```\n"
	if res.Text != want {
		t.Fatalf("got:\n%q\nwant:\n%q", res.Text, want)
	}
	if len(res.Warnings) != 1 || res.Warnings[0].Line != 30 {
		t.Fatalf("warnings = %+v", res.Warnings)
	}
}

// A test that names SharedValue and a type of the Log library is skipped for the library, the temporary reason, alone.
func TestConvertSpecLogLibraryTakesTheReasonOfSharedValue(t *testing.T) {
	const cell = "typealias Flag = SharedValue with bool\n"
	const log = "function main() returns ExitCode\n\tLog.info(\"a\")\n\treturn 0\nend 'main'\n"
	src := "## Tests\n\n<!-- test: cell -->\n```maxon\n" + cell + "```\n\n<!-- test: both -->\n```maxon\n" + cell + "\n" + log + "```\n"
	res := ConvertSpec("demo.md", src)
	want := map[string][]string{"cell": {sharedValueWarning}, "both": {logWarning}}
	for _, test := range res.Tests {
		if !slices.Equal(test.Skips, want[test.Name]) {
			t.Errorf("test %q has skips %q, want %q", test.Name, test.Skips, want[test.Name])
		}
	}
}

// A test that names a type of TraceCapture's is left out whole, its prose, its blocks and its warnings, though it names the
// Log library and SharedValue too; the tests around it stay as they were.
func TestConvertSpecLeavesOutTraceCaptureTests(t *testing.T) {
	const cell = "typealias Flag = SharedValue with bool\n"
	const log = "function main() returns ExitCode\n\tLog.info(\"a\")\n\treturn 0\nend 'main'\n"
	const trace = "function f() returns ExitCode\n\tTraceCapture.startCapture()\n\treturn 0\nend 'f'\n"
	const kept = "<!-- test: kept -->\n```maxon\nfunction main() returns ExitCode\n\treturn 0\nend 'main'\n```\n"
	src := "## Tests\n\n" + kept + "\n<!-- test: trace -->\nIt traces.\n```maxon\n" + trace + "```\n\n<!-- test: all -->\n```maxon\n" + cell + "\n" + log + "\n" + trace + "```\n\n" + kept
	res := ConvertSpec("demo.md", src)
	if strings.Contains(res.Text, "TraceCapture") || strings.Contains(res.Text, "It traces.") {
		t.Errorf("the converted text holds a test of TraceCapture's:\n%s", res.Text)
	}
	if want := "## Tests\n\n" + kept + "\n" + kept; res.Text != want {
		t.Errorf("got:\n%q\nwant:\n%q", res.Text, want)
	}
	if len(res.Tests) != 2 || len(res.Warnings) != 0 {
		t.Errorf("tests = %+v, warnings = %+v", res.Tests, res.Warnings)
	}
}

func TestConvertSpecIsDeterministicAndReadsItsOwnOutput(t *testing.T) {
	first := ConvertSpec("demo.md", specFile)
	second := ConvertSpec("demo.md", specFile)
	if first.Text != second.Text {
		t.Fatal("converting twice differs")
	}
	again := ConvertSpec("demo.md", first.Text)
	if strings.Count(again.Text, "<!-- skip:") != 1 {
		t.Fatalf("converted text read again holds %d skip lines", strings.Count(again.Text, "<!-- skip:"))
	}
}

func TestConvertSpecBlocksThatNeedNoSkipAreNotMarked(t *testing.T) {
	res := ConvertSpec("demo.md", "## Tests\n\n<!-- test: unparsed -->\n```maxon\nfunction main() returns ExitCode\n\treturn 1 +\nend 'main'\n```\n```exitcode\n1\n```\n")
	if len(res.Tests) != 1 || len(res.Tests[0].Skips) != 1 || !strings.HasPrefix(res.Tests[0].Skips[0], rejectedKindPrefix) {
		t.Fatalf("a block minimaxon does not parse and no syntax error is expected should be skipped with the parser's message: %+v", res.Tests)
	}
}

func TestConvertSpecOfAFileWithoutTestsIsNotASpec(t *testing.T) {
	if res := ConvertSpec("AGENTS.md", "Work here is compiler work.\n"); len(res.Tests) != 0 {
		t.Fatalf("tests = %+v", res.Tests)
	}
}

func TestSpecsCheckCountsTestsPerKind(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "demo.md"), []byte(specFile), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := runMain([]string{"--specs", "--check", dir}, strings.NewReader(""), &stdout, &stderr)
	want := "     1    1 files  'Type from value' takes an array literal or a string literal in minimaxon, not another value\n5 tests: 4 converted cleanly, 1 skipped\n1 of 1 files would change\n"
	if code != 1 || stdout.String() != want {
		t.Fatalf("code=%d stdout=%q want %q", code, stdout.String(), want)
	}
}

func TestSpecsOutWritesLFFilesAndTheSummary(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in")
	out := filepath.Join(dir, "out")
	if err := os.MkdirAll(in, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(in, "demo.md"), []byte(specFile), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := runMain([]string{"--specs", "--out=" + out, in}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	got, err := os.ReadFile(filepath.Join(out, "demo.md"))
	if err != nil || bytes.Contains(got, []byte("\r")) || !bytes.Contains(got, []byte("<!-- skip: 'Type from value'")) {
		t.Fatalf("err=%v got=%q", err, got)
	}
	if !strings.HasSuffix(stdout.String(), "5 tests: 4 converted cleanly, 1 skipped\n") {
		t.Fatalf("stdout=%q", stdout.String())
	}
}

func TestConvertSpecMarksAnErrorTestWhoseBlockWasLaidOutDifferently(t *testing.T) {
	const kept = "<!-- test: kept -->\n```maxon\nfunction main() returns ExitCode\n\treturn 1\nend 'main'\n```\n```maxoncstderr\nerror E3005: <fragment>:3:9: oops\n```\n\n"
	const moved = "<!-- test: moved -->\n```maxon\nfunction main() returns ExitCode\n\t\tlet x = 1\n\n\t\treturn x\nend 'main'\n```\n```maxoncstderr\nerror E3005: <fragment>:5:10: oops\n```\n\n"
	const runs = "<!-- test: runs -->\n```maxon\nfunction main() returns ExitCode\n\t\tlet x = 1\n\n\t\treturn x\nend 'main'\n```\n```exitcode\n1\n```\n"
	res := ConvertSpec("demo.md", "## Tests\n\n"+kept+moved+runs)
	if got := strings.Count(res.Text, specPositionsMarker); got != 1 || !strings.Contains(res.Text, "<!-- test: moved -->\n"+specPositionsMarker+"\n```maxon") {
		t.Fatalf("only the error test whose layout changed is marked, got %d marks:\n%s", got, res.Text)
	}
	again := ConvertSpec("demo.md", res.Text)
	if again.Text != res.Text {
		t.Fatalf("converting the converted text changes it:\n%s", again.Text)
	}
}

// TestConvertSpecNamesTheLibrarysSubprocessWhereAProgramRunsAChild: a spec program that runs a child names the types that the
// library declares beside the built-ins, keeping a type it declares itself, and keeps the built-ins where it calls a built-in
// that takes the built-in type.
// TestConvertSpecKeepsTheDiscardThatAnErrorNames: a discard that reads a value goes, unless the expected error is at its
// line, where the read is the point of the test.
func TestConvertSpecKeepsTheDiscardThatAnErrorNames(t *testing.T) {
	const moved = "<!-- test: moved -->\n```maxon\nfunction main() returns ExitCode\n\tlet t = Tk.create(1)\n\tlet _ = t.n\n\tf(t)\n\tlet _ = t.n\n\treturn 0\nend 'main'\n```\n```maxoncstderr\nerror E3102: <fragment>:6:10: use of moved value 't'\n```\n"
	got := ConvertSpec("demo.md", "## Tests\n\n"+moved).Text
	if want := "\tlet t = Tk.create(1)\n\tf(t)\n\tlet ignored1 = t.n\n"; !strings.Contains(got, want) {
		t.Fatalf("the conversion lacks %q:\n%s", want, got)
	}
}

func TestConvertSpecNamesTheLibrarysSubprocessWhereAProgramRunsAChild(t *testing.T) {
	test := func(name, body string) string {
		return "<!-- test: " + name + " -->\n```maxon\n" + body + "```\n\n"
	}
	run := "function main() returns ExitCode\n\tlet out = try Subprocess.run(Executable.name(\"x\"), arguments: StringArray.create(0), deadline: WaitDeadline.within(5)) otherwise return 1\n\treturn out.exitCode()\nend 'main'\n"
	spec := "## Tests\n\n" +
		test("runs", run) +
		test("configures", "function f(c Configuration) returns Executable\n\treturn c.executable\nend 'f'\n") +
		test("debugs", "function main() returns ExitCode\n\tlet pid = try Debuggee.launch(Executable.name(\"x\"), arguments: StringArray.create(0), outputToError: false) otherwise return 1\n\t_ = Subprocess.run\n\treturn 0\nend 'main'\n") +
		test("removes", "function main() returns ExitCode\n\t_ = Subprocess.run\n\t_ = Directory.removeTree(Directory.currentPath(), waiting: WaitDeadline.none)\n\treturn 0\nend 'main'\n") +
		test("declares", "type Executable\n\tlet name as String\nend 'Executable'\n\nfunction main() returns ExitCode\n\tlet out = try Subprocess.run(Executable{name: \"x\"})\n\treturn 0\nend 'main'\n")
	got := ConvertSpec("demo.md", spec).Text
	for _, want := range []string{
		"try MxSubprocess.run(MxExecutable.name(\"x\")",
		"deadline: MxWaitDeadline.within(5)",
		"function f(c Configuration) returns MxExecutable",
		"Debuggee.launch(Executable.name(\"x\")",
		// The discard that names Subprocess goes, as a discard of a value that already exists does, after the names are read.
		"ExitCode\n\t_ = Directory.removeTree(Directory.currentPath(), waiting: WaitDeadline.none)",
		"type Executable\n\tlet name as String",
		"try MxSubprocess.run(Executable{name: \"x\"})",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the conversion lacks %q:\n%s", want, got)
		}
	}
	if strings.Count(got, "MxSubprocess") != 2 {
		t.Errorf("a program that reaches a built-in that takes the built-in's names the library's:\n%s", got)
	}
}

// TestConvertSpecNamesTheLibrarysErrorWhereAProgramBuildsOne: a spec program that makes a case of SubprocessError with a payload
// names the library's union, which the built-in enum, whose cases carry none, is not.
func TestConvertSpecNamesTheLibrarysErrorWhereAProgramBuildsOne(t *testing.T) {
	spec := "## Tests\n\n<!-- test: builds -->\n```maxon\nfunction main() returns ExitCode\n\tlet e = SubprocessError.detachRefused(5)\n\treturn 0\nend 'main'\n```\n\n" +
		"<!-- test: names -->\n```maxon\nfunction f(e SubprocessError) returns Bool\n\treturn e.timedOut()\nend 'f'\n```\n"
	got := ConvertSpec("demo.md", spec).Text
	if !strings.Contains(got, "let e = MxSubprocessError.detachRefused(5)") || !strings.Contains(got, "function f(e SubprocessError)") {
		t.Errorf("the case with a payload names the library's union and a name alone the built-in:\n%s", got)
	}
}

// A spec that lists maxon's stdlib directory for String.maxon lists the directory of the module that stdlib/files.txt puts
// that file in, so a move of the module is a change of the listing.
func TestMovedLibraryListingIsTheDirectoryOfStringMaxon(t *testing.T) {
	modules, err := readLibraryListing(filepath.Join("..", "..", "stdlib", "files.txt"))
	if err != nil {
		t.Fatal(err)
	}
	module, ok := modules["String.maxon"]
	if !ok {
		t.Fatal("stdlib/files.txt lists no String.maxon")
	}
	in := "let files = try " + maxonLibraryListing + " otherwise 'err'\nlet found = files.contains(" + libraryFileSought + ")\n"
	want := "let files = try Directory.list(FilePath from \"../stdlib/" + module + "\") otherwise 'err'\nlet found = files.contains(" + libraryFileSought + ")\n"
	if got := moveLibraryListing(in); got != want {
		t.Errorf("the listing became\n%s\nwant\n%s", got, want)
	}
	if got := moveLibraryListing("let files = try " + maxonLibraryListing + " otherwise 'err'\n"); strings.Contains(got, "../stdlib/"+module) {
		t.Errorf("a listing that looks for no String.maxon was moved:\n%s", got)
	}
}

// A TLS stream that a spec program discards is closed at once, as a TcpClient is: it holds a socket and is a linear value
// here, and so is a TLS listener.
func TestConvertSpecClosesATlsStreamTheProgramDiscards(t *testing.T) {
	in := "---\nfeature: demo\n---\n\n## Tests\n\n<!-- test: tls -->\n```maxon\nfunction main() returns ExitCode\n\t_ = try TlsClient.connect(\"127.0.0.1\", port: 443) otherwise return 2\n\treturn 0\nend 'main'\n```\n```exitcode\n0\n```\n"
	res := ConvertSpec("demo.md", in)
	if !strings.Contains(res.Text, "try discardedSocket.close() otherwise ignore") {
		t.Errorf("the discarded stream is not closed:\n%s", res.Text)
	}
}

func TestConvertSpecHoistsAGroupedTryWhoseFailureReturnsPastAStream(t *testing.T) {
	in := "---\nfeature: demo\n---\n\n## Tests\n\n<!-- test: tls -->\n```maxon\nfunction main() returns ExitCode\n\tvar stream = try TlsClient.connect(\"127.0.0.1\", port: 443) otherwise return 2\n\tlet version = (try stream.protocol() otherwise return 3).name\n\tprint(version)\n\tstream.close()\n\treturn 0\nend 'main'\n```\n```exitcode\n0\n```\n"
	res := ConvertSpec("demo.md", in)
	if !strings.Contains(res.Text, "let version = socketValue1.name") || strings.Contains(res.Text, "(try stream.protocol()") {
		t.Errorf("the grouped try is not hoisted:\n%s", res.Text)
	}
}

func TestConvertSpecHoistsTheExitsOfMatchArmsPastAStream(t *testing.T) {
	in := "---\nfeature: demo\n---\n\n## Tests\n\n<!-- test: tls -->\n```maxon\nfunction reads(n Count) returns String\n\tvar stream = try TlsClient.connect(\"127.0.0.1\", port: 443) otherwise return \"refused\"\n\tfor i in 0 upto n 'rounds'\n\t\tmatch i 'i'\n\t\t\t0 then continue 'rounds'\n\t\t\t1 then return \"one {i}\"\n\t\t\tdefault then print(\"{i}\")\n\t\tend 'i'\n\tend 'rounds'\n\tstream.close()\n\treturn \"done\"\nend 'reads'\n\nfunction main() returns ExitCode\n\tprint(reads(3))\n\treturn 0\nend 'main'\n```\n```exitcode\n0\n```\n"
	res := ConvertSpec("demo.md", in)
	for _, want := range []string{
		"\t\tvar armLeaves1 = false\n\t\tvar armLeaves2 = false\n\t\tvar armResult2 = \"\"\n\t\tmatch i 'i'\n",
		"\t\t\t0 then armLeaves1 = true\n",
		"\t\t\t1 then (armLeaves2, armResult2) = (true, \"one {i}\")\n",
		"\t\tend 'i'\n\t\tif armLeaves1 then continue 'rounds'\n\t\tif armLeaves2 then return armResult2\n",
	} {
		if !strings.Contains(res.Text, want) {
			t.Errorf("missing %q:\n%s", want, res.Text)
		}
	}
	if strings.Contains(res.Text, "default then armLeaves") {
		t.Errorf("an arm that does not leave was hoisted:\n%s", res.Text)
	}
}

func TestConvertSpecLeavesTheArmsOfAFunctionWithoutASocket(t *testing.T) {
	in := "---\nfeature: demo\n---\n\n## Tests\n\n<!-- test: tls -->\n```maxon\nfunction pick(n Count) returns String\n\tmatch n 'n'\n\t\t1 then return \"one\"\n\t\tdefault then return \"other\"\n\tend 'n'\nend 'pick'\n\nfunction main() returns ExitCode\n\t_ = try TlsClient.connect(\"127.0.0.1\", port: 443) otherwise return 2\n\tprint(pick(1))\n\treturn 0\nend 'main'\n```\n```exitcode\n0\n```\n"
	res := ConvertSpec("demo.md", in)
	if strings.Contains(res.Text, "armLeaves") {
		t.Errorf("a match of a function that holds no socket was hoisted:\n%s", res.Text)
	}
}

func TestConvertSpecLeavesTheArmsOfAnElseWhereTheIfLetsSocketIsNotHeld(t *testing.T) {
	in := "---\nfeature: demo\n---\n\n## Tests\n\n<!-- test: tls -->\n```maxon\nfunction main() returns ExitCode\n\tif let client = try TcpClient.connect(\"nowhere.invalid\", port: 1) 'ok'\n\t\tclient.close()\n\t\treturn 1\n\tend 'ok' else (e) 'err'\n\t\tmatch e 'check'\n\t\t\tresolveFailed then return 0\n\t\t\tdefault panic(\"other\")\n\t\tend 'check'\n\tend 'err'\nend 'main'\n```\n```exitcode\n0\n```\n"
	res := ConvertSpec("demo.md", in)
	if strings.Contains(res.Text, "armLeaves") {
		t.Errorf("the arms of an else where the if let's socket is not held were hoisted:\n%s", res.Text)
	}
}

// TestConvertSpecPinsMaxonsSuitesWhereAProgramReadsTheSuite covers a spec test that prints the cipher suite its handshake
// settled on: each TlsClientOptions and TlsServerOptions it makes is given maxon's order, ChaCha20 first, and a let becomes a
// var to take it. A program that reads no suite keeps the defaults.
func TestConvertSpecPinsMaxonsSuitesWhereAProgramReadsTheSuite(t *testing.T) {
	in := "function main() returns ExitCode\n\tlet options = TlsClientOptions.create()\n\tlet suite = try stream.cipherSuite() otherwise return 1\n\treturn 0\nend 'main'\n"
	res := Convert(filepath.Join(t.TempDir(), "spec.maxon"), in, specProgram)
	if !strings.Contains(res.Text, "var options = TlsClientOptions.create()\n\ttry options.setCipherSuites(TlsCipherSuiteArray from [TlsCipherSuite.tls13(Tls13CipherSuite.chaCha20Poly1305Sha256)") {
		t.Fatalf("maxon's suites were not pinned:\n%s", res.Text)
	}
	plain := "function main() returns ExitCode\n\tlet options = TlsClientOptions.create()\n\treturn 0\nend 'main'\n"
	if res := Convert(filepath.Join(t.TempDir(), "spec.maxon"), plain, specProgram); strings.Contains(res.Text, "setCipherSuites") {
		t.Fatalf("a program that reads no suite was pinned:\n%s", res.Text)
	}
}

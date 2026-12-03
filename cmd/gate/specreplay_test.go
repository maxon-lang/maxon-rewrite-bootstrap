package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeExit is the error of a runner that exited with a code, as *exec.ExitError is.
type fakeExit int

func (e fakeExit) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

func (e fakeExit) ExitCode() int { return int(e) }

const (
	specPasses       = "a.md: always passes"
	specListed       = "a.md: listed, fails once"
	specUnlisted     = "a.md: unlisted, fails"
	specPassedMarker = "P"
	specFailedMarker = "F"
	specFakeCrash    = 2
)

// fakeSpecRunner is the compiler's runner of the spec tests as the gate meets it: it takes the results from the file of
// --replay-results=, but for the tests of the list that did not pass, which it runs again, keeps the results of every test in
// --save-results=, and exits 1 with the line LOST when a test of the list does not pass. A test runs through fresh, which says
// whether it passes this time.
type fakeSpecRunner struct {
	tests []string
	ran   []string
	fresh func(test string) bool
	crash bool
}

func (f *fakeSpecRunner) run(_, _ string, args ...string) (string, error) {
	var replay, save string
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, specReplayFlag):
			replay = strings.TrimPrefix(a, specReplayFlag)
		case strings.HasPrefix(a, specSaveFlag):
			save = strings.TrimPrefix(a, specSaveFlag)
		}
	}
	f.ran = nil
	if f.crash {
		return "", fakeExit(specFakeCrash)
	}
	kept := map[string]string{}
	if replay != "" {
		text, err := os.ReadFile(replay)
		if err != nil {
			return "", fakeExit(replayRefusedCode)
		}
		for line := range strings.SplitSeq(strings.TrimSpace(string(text)), "\n") {
			marker, test, _ := strings.Cut(line, "\t")
			kept[test] = marker
		}
	}
	var results, out []string
	passed := 0
	for _, test := range f.tests {
		marker := kept[test]
		if marker == "" || marker != specPassedMarker && test == specListed {
			f.ran = append(f.ran, test)
			marker = specFailedMarker
			if f.fresh(test) {
				marker = specPassedMarker
			}
		}
		if marker == specPassedMarker {
			passed++
		} else if test == specListed {
			out = append(out, "LOST "+test)
		}
		results = append(results, marker+"\t"+test)
	}
	out = append(out, fmt.Sprintf("%d passed, %d failed, 0 skipped", passed, len(f.tests)-passed))
	if err := os.WriteFile(save, []byte(strings.Join(results, "\n")+"\n"), 0o644); err != nil {
		return "", err
	}
	text := strings.Join(out, "\n")
	if strings.Contains(text, "LOST") {
		return text, fakeExit(1)
	}
	return text, nil
}

// A listed test that a run loses is run again by the next run of the same inputs, whose pass ends the loss, while the tests that
// passed are replayed and a test that is not listed is not compiled again for failing.
func TestSpecRunRunsAgainAListedTestThatWasLost(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"bin/minimaxon.exe", "specs/a.md", "specs/passed.txt", "runtime/r", "stdlib/s", "self/driver/skips.tsv"} {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runner := &fakeSpecRunner{tests: []string{specPasses, specListed, specUnlisted}, fresh: func(test string) bool { return test == specPasses }}
	tools := specProcesses{buildEnvRunner: func(string) error { return nil }, run: runner.run, digest: contentDigest}
	specs := func() (string, string, error) {
		return specRunWith(tools, filepath.Join("bin", "minimaxon.exe"), false, "--require-passed")
	}

	if _, replayed, err := specs(); err == nil || replayed != "" || !isFile(specStamp) {
		t.Fatalf("the first run loses the listed test and keeps its results: replayed %q, error %v, stamp kept %v", replayed, err, isFile(specStamp))
	}
	if want := []string{specPasses, specListed, specUnlisted}; !slices.Equal(runner.ran, want) {
		t.Fatalf("the first run runs every test: ran %q", runner.ran)
	}

	// The same inputs, and the lost test passes this time: the step passes, and only that test ran again.
	runner.fresh = func(test string) bool { return test != specUnlisted }
	out, replayed, err := specs()
	if err != nil || !strings.Contains(out, "2 passed, 1 failed") || strings.Contains(out, "LOST") {
		t.Fatalf("a fresh pass ends the loss: error %v, output %q", err, out)
	}
	if want := []string{specListed}; !slices.Equal(runner.ran, want) || !strings.HasPrefix(replayed, "replayed:") {
		t.Fatalf("the retry replays the pass and runs the lost test again: ran %q, replayed %q", runner.ran, replayed)
	}

	// The pass that the run confirmed is kept for the run after, which runs nothing.
	if _, _, err := specs(); err != nil || len(runner.ran) != 0 || !isFile(specStamp) {
		t.Fatalf("the passes that were confirmed are replayed: error %v, ran %q", err, runner.ran)
	}

	// A lost test that fails again fails the step on its fresh result, and a crash keeps nothing to replay.
	runner.fresh = func(test string) bool { return test == specPasses }
	if err := os.WriteFile(specResults, []byte(strings.Join([]string{specPassedMarker + "\t" + specPasses, specFailedMarker + "\t" + specListed, specFailedMarker + "\t" + specUnlisted, ""}, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := specs(); err == nil || !slices.Equal(runner.ran, []string{specListed}) {
		t.Fatalf("a lost test that fails again fails the step: error %v, ran %q", err, runner.ran)
	}
	runner.crash = true
	if _, _, err := specs(); err == nil || isFile(specStamp) || isFile(specResults) {
		t.Fatalf("a crash keeps no results: error %v", err)
	}
}

// contentDigest stands for the stamp digest (gate/stamp) in a test that has no gate/ to ask: the SHA-256 of every file's path and
// content below the paths, without those excluded, so that it changes where the inputs do.
func contentDigest(paths, exclude []string) (string, error) {
	h := sha256.New()
	for _, path := range paths {
		err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || slices.Contains(exclude, abs(p)) {
				return err
			}
			data, err := os.ReadFile(p)
			fmt.Fprintf(h, "%s %d ", p, len(data))
			h.Write(data)
			return err
		})
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

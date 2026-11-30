package main

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// stageFiles are the files of a small batch, as the gate stages one: cmd/batchrun's binary, an executable and its row, the
// standard input of a row, and the stamp.
var stageFiles = map[string]string{
	"batchrun":        "#!/bin/sh\nrun\n",
	"bin/0123abcd":    "executable",
	"rows/0123-p1-0":  "0123abcd\t1\n",
	"stdin/0123-p1-0": "input",
}

const stageStamp = "0123-p1-0\n4567-p2-0"

// writeStage writes files under a new directory, and gives it.
func writeStage(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// archiveEntries reads the entries of an archive: name to mode and contents.
func archiveEntries(t *testing.T, archive []byte) (modes map[string]int64, texts map[string]string, order []string) {
	t.Helper()
	modes, texts = map[string]int64{}, map[string]string{}
	tr := tar.NewReader(bytes.NewReader(archive))
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return modes, texts, order
		}
		if err != nil {
			t.Fatal(err)
		}
		text, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		modes[header.Name], texts[header.Name] = header.Mode, string(text)
		order = append(order, header.Name)
	}
}

func TestTheBatchArchiveRoundTripsTheStageWithItsStampAndModes(t *testing.T) {
	stage := writeStage(t, stageFiles)
	archive := filepath.Join(t.TempDir(), macStageArchive)
	if err := packBatch("test", stage, stageStamp, archive); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	modes, texts, order := archiveEntries(t, data)
	for _, name := range order {
		if filepath.IsAbs(name) || strings.Contains(name, `\`) || !filepath.IsLocal(name) {
			t.Errorf("the entry %q is not a relative path of '/' separators", name)
		}
	}
	for name, want := range stageFiles {
		if texts[name] != want {
			t.Errorf("%s holds %q in the archive, want %q", name, texts[name], want)
		}
	}
	if texts[macStampFile] != stageStamp+"\n" {
		t.Errorf("the stamp is %q in the archive, want %q", texts[macStampFile], stageStamp+"\n")
	}
	for name, want := range map[string]int64{"batchrun": 0o755, "bin/0123abcd": 0o755, "rows/0123-p1-0": 0o644, "stdin/0123-p1-0": 0o644, macStampFile: 0o644} {
		if modes[name] != want {
			t.Errorf("%s has mode %o in the archive, want %o", name, modes[name], want)
		}
	}
	// Packing again gives the same bytes, whatever the host or the time.
	again := filepath.Join(t.TempDir(), macStageArchive)
	if err := packBatch("test", stage, stageStamp, again); err != nil {
		t.Fatal(err)
	}
	if more, err := os.ReadFile(again); err != nil || !bytes.Equal(more, data) {
		t.Errorf("the same batch gave other bytes (%v)", err)
	}

	unpacked := filepath.Join(t.TempDir(), "unpacked")
	if err := unpackArchive(bytes.NewReader(data), unpacked); err != nil {
		t.Fatal(err)
	}
	for name, want := range stageFiles {
		got, err := os.ReadFile(filepath.Join(unpacked, filepath.FromSlash(name)))
		if err != nil || string(got) != want {
			t.Errorf("%s unpacked as %q (%v), want %q", name, got, err, want)
		}
	}
	if runtime.GOOS == "windows" {
		return
	}
	for name, want := range map[string]os.FileMode{"batchrun": 0o755, "bin/0123abcd": 0o755, "rows/0123-p1-0": 0o644} {
		// Only the owner's executable bit is asked for: a umask may clear others.
		info, err := os.Stat(filepath.Join(unpacked, name))
		if err != nil || (info.Mode().Perm()&ownerExecutable != 0) != (want&ownerExecutable != 0) {
			t.Errorf("%s unpacked with mode %v (%v), want %v", name, info.Mode().Perm(), err, want)
		}
	}
}

const ownerExecutable os.FileMode = 0o100

// resultsOf writes the Mac's results as run.sh does: the stamp, then what each run printed.
func resultsOf(t *testing.T, stamp string) []byte {
	t.Helper()
	dir := writeStage(t, map[string]string{
		macStampFile:           stamp + "\n",
		"out/0123-p1-0.stdout": "hello\n",
		"out/0123-p1-0.stderr": "",
		"out/0123-p1-0.status": "exit 0\nseconds 0.010\n",
	})
	file := filepath.Join(t.TempDir(), macResultsFile)
	if _, err := writeArchiveTo(file, dir, macStampFile, macResultsDir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestResultsOfTheBatchAreUnpackedAndResultsOfAnotherAreRefused(t *testing.T) {
	results := resultsOf(t, stageStamp)
	dir := filepath.Join(t.TempDir(), "replay")
	if err := unpackResults(results, stageStamp, dir); err != nil {
		t.Fatalf("the results of this batch gave %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "out", "0123-p1-0.stdout")); err != nil || string(got) != "hello\n" {
		t.Errorf("the unpacked results hold %q (%v)", got, err)
	}

	other := filepath.Join(t.TempDir(), "other")
	err := unpackResults(results, stageStamp+"\n89ab-p1-0", other)
	if !errors.Is(err, errStaleResults) {
		t.Fatalf("results of another stamp gave %v, want %v", err, errStaleResults)
	}
	if _, statErr := os.Stat(other); !os.IsNotExist(statErr) {
		t.Errorf("results of another stamp were unpacked anyway (%v)", statErr)
	}
}

func TestResultsWithNoStampAreRefused(t *testing.T) {
	var buffer bytes.Buffer
	dir := writeStage(t, map[string]string{"out/0123-p1-0.status": "exit 0\n"})
	if _, err := writeArchive(&buffer, dir, macResultsDir); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "replay")
	if err := unpackResults(buffer.Bytes(), stageStamp, other); err == nil || errors.Is(err, errStaleResults) {
		t.Fatalf("results with no stamp gave %v, want an error that they hold none", err)
	}
	if _, statErr := os.Stat(other); !os.IsNotExist(statErr) {
		t.Errorf("results with no stamp were unpacked anyway (%v)", statErr)
	}
}

func TestAnArchiveEntryOutsideTheDirectoryIsRefused(t *testing.T) {
	for _, name := range []string{"../escaped", "/escaped", "out/../../escaped"} {
		var buffer bytes.Buffer
		tw := tar.NewWriter(&buffer)
		if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: 0o644, Size: 1}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		parent := t.TempDir()
		if err := unpackArchive(&buffer, filepath.Join(parent, "inside")); err == nil {
			t.Errorf("the entry %q was unpacked", name)
		}
		if _, err := os.Stat(filepath.Join(parent, "escaped")); !os.IsNotExist(err) {
			t.Errorf("the entry %q wrote a file outside the directory (%v)", name, err)
		}
	}
}

func runScript(t *testing.T) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("..", "batchrun", "run.sh"))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// The Mac unpacks into a directory of its own disk, not the share: what is unpacked on the share is what Spotlight and XProtect
// look at file by file, and what the archive was for.
func TestRunShUnpacksTheArchiveIntoALocalDirectoryOutsideTheShare(t *testing.T) {
	script := runScript(t)
	for _, want := range []string{`mktemp -d "${TMPDIR:-/tmp}/`, `tar -xf "$here/` + macStageArchive + `" -C "$work"`, `cd "$work"`, `rm -rf "$work"`} {
		if !strings.Contains(script, want) {
			t.Errorf("run.sh lacks %s", want)
		}
	}
	for line := range strings.SplitSeq(script, "\n") {
		if strings.HasPrefix(line, "cd ") && !strings.Contains(line, `"$work"`) {
			t.Errorf("run.sh goes to %q, which may be the share", line)
		}
	}
}

// bashOf is a bash that takes Unix paths and runs run.sh as the Mac does: on Windows, Git's, which sits beside git; the bash on
// the PATH there may be the one of WSL.
func bashOf(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "windows" {
		bash, err := exec.LookPath("bash")
		if err != nil {
			t.Skip("no bash")
		}
		return bash
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("no Git for Windows, and with it no bash")
	}
	bash := filepath.Join(filepath.Dir(git), "..", "bin", "bash.exe")
	if _, err := os.Stat(bash); err != nil {
		t.Skip("no bash of Git for Windows")
	}
	return bash
}

func TestRunShRunsTheBatchOutsideTheShareAndWritesOneResultsArchive(t *testing.T) {
	bash := bashOf(t)
	share := t.TempDir()
	batch := filepath.Join(share, "in", macBatch)
	if err := os.MkdirAll(batch, 0o755); err != nil {
		t.Fatal(err)
	}
	// A batchrun that says where it ran, in the one result that the results archive then holds.
	stage := writeStage(t, map[string]string{
		"batchrun":       "#!/bin/sh\nmkdir -p out\npwd > out/where.stdout\n: > out/where.stderr\necho 'exit 0' > out/where.status\n",
		"bin/0123abcd":   "executable",
		"rows/0123-p1-0": "0123abcd\t1\n",
		macStampFile:     stageStamp + "\n",
	})
	if _, err := writeArchiveTo(filepath.Join(batch, macStageArchive), stage, "."); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(filepath.Join("..", "batchrun", "run.sh"), filepath.Join(batch, "run.sh")); err != nil {
		t.Fatal(err)
	}
	local := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bash, filepath.ToSlash(filepath.Join(batch, "run.sh")))
	cmd.Env = append(os.Environ(), "TMPDIR="+filepath.ToSlash(local))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("run.sh: %v\n%s", err, out)
	}

	names, err := os.ReadDir(batch)
	if err != nil {
		t.Fatal(err)
	}
	var held []string
	for _, e := range names {
		held = append(held, e.Name())
	}
	if want := []string{"run.sh", macStageArchive}; !slices.Equal(held, want) {
		t.Errorf("the batch's directory on the share holds %v after the run, want %v: the batch is unpacked elsewhere", held, want)
	}
	if left, err := os.ReadDir(local); err != nil || len(left) != 0 {
		t.Errorf("the local directory holds %d entries after the run (%v), want the batch's directory removed", len(left), err)
	}
	results, err := os.ReadFile(filepath.Join(share, "out", macResultsFile))
	if err != nil {
		t.Fatal(err)
	}
	if stamp, err := resultsStamp(results); err != nil || stamp != stageStamp {
		t.Errorf("the results carry the stamp %q (%v), want %q", stamp, err, stageStamp)
	}
	_, texts, _ := archiveEntries(t, results)
	where := strings.TrimSpace(texts["out/where.stdout"])
	if !strings.Contains(where, "minimaxon-"+macBatch+".") {
		t.Errorf("the batch ran in %q, want a new directory named minimaxon-%s.*", where, macBatch)
	}
	if strings.HasPrefix(where, filepath.ToSlash(share)) {
		t.Errorf("the batch ran in %q, which is on the share %s", where, share)
	}
	if texts["out/where.status"] != "exit 0\n" {
		t.Errorf("the results hold the status %q", texts["out/where.status"])
	}
	if _, err := os.Stat(filepath.Join(share, "out", macBatch+".txt")); err != nil {
		t.Errorf("run.sh wrote no summary: %v", err)
	}
}

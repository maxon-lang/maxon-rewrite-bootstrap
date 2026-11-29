package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// stdlibListing is the file that names what is converted from maxon's standard library: a line is a file relative to
// maxon's stdlib directory, the library module it goes to, where two files of a module would share a name the name it
// takes, and, once the file is complete and edited by hand from then on, the word `graduated` (graduatedMarker). A module
// is written as its directory under stdlib/, in slashes, whole (`crypto/chacha`, `core`): the path of a module that a group
// directory holds, never a group directory or the root, which hold no file. The same is the module column of
// stdlib/split.txt (cmd/convert, --split) and of the listing that cmd/convert reads (--listing), which takes a graduated
// file as converted and present, as its rule for `export` needs.
var stdlibListing = filepath.Join("stdlib", "files.txt")

// graduatedMarker is the last word of a line of stdlibListing whose file has graduated: the regeneration neither converts
// it nor compares it, and nothing but a programmer's hand changes it.
const graduatedMarker = "graduated"

// stdlibSplits is the table beside the listing of the declarations that go to another module than their file's (cmd/convert,
// --split).
var stdlibSplits = filepath.Join("stdlib", "split.txt")

// libraryRootModule is the listing's name for the library's root, which holds no file: what a file of it would be is a
// module's. A group directory holds none either, so a line names a module and never a group.
const libraryRootModule = "."

// maxonStdlibVariable names maxon's stdlib directory for the gate's own check that the library regenerates as committed
// (checkStdlib); without it the check is skipped, as the gate cannot assume where maxon is checked out.
const maxonStdlibVariable = "MAXON_STDLIB"

// stdlibEntry is one line of stdlib/files.txt.
type stdlibEntry struct {
	source    string
	module    string
	name      string
	graduated bool
}

// target is the path of the converted file under stdlib/.
func (e stdlibEntry) target() string {
	return filepath.Join("stdlib", filepath.FromSlash(e.module), e.name)
}

func readStdlibListing() ([]stdlibEntry, error) {
	text, err := os.ReadFile(stdlibListing)
	if err != nil {
		return nil, err
	}
	return parseStdlibListing(string(text))
}

func parseStdlibListing(text string) ([]stdlibEntry, error) {
	var entries []stdlibEntry
	for line := range strings.SplitSeq(text, "\n") {
		words := strings.Fields(line)
		switch len(words) {
		case 0:
			continue
		case 1:
			return nil, fmt.Errorf("%s: '%s' names no module: write the module's directory after the file", stdlibListing, line)
		}
		if words[1] == libraryRootModule {
			return nil, fmt.Errorf("%s: '%s' is a file of the library's root, which holds none: name its module", stdlibListing, line)
		}
		e := stdlibEntry{source: filepath.FromSlash(words[0]), module: words[1], name: filepath.Base(words[0])}
		rest := words[2:]
		if n := len(rest); n > 0 && rest[n-1] == graduatedMarker {
			e.graduated = true
			rest = rest[:n-1]
		}
		switch len(rest) {
		case 0:
		case 1:
			e.name = rest[0]
		default:
			return nil, fmt.Errorf("%s: '%s' has more than a file, a module, a name and %s", stdlibListing, line, graduatedMarker)
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// regenerateStdlib writes stdlib/ again from maxon's standard library: cmd/convert converts each file that stdlib/files.txt
// names and has not graduated into its module, then the compiler's fix command applies the fixes of what minimaxon's language
// differences raise in it, as for the spec tests (a `let` that is changed becomes a `var`, a name of another library module is
// qualified). The files are never edited here, and a file of stdlib/ that no line names is minimaxon's own, as is a graduated
// one, which the run leaves alone, but for the curves' tables, which the run computes with the library, converted files and
// graduated ones (combtables.go).
// The compiler is bin/minimaxon, built first when it is not of the sources as they are (currentCompiler).
func regenerateStdlib(h host, maxonStdlib string) error {
	compiler, err := currentCompiler(h)
	if err != nil {
		return err
	}
	return convertStdlib(compiler, maxonStdlib, run)
}

// convertStdlib is the conversion and the fix; say runs a command and shows what it writes (run), or only when it fails
// (quiet).
func convertStdlib(compiler, maxonStdlib string, say func(env []string, name string, args ...string) error) error {
	entries, err := readStdlibListing()
	if err != nil {
		return err
	}
	scratch, err := scratchDir("minimaxon-stdlib-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	// The conversion lays out what it writes with the same compiler, whatever the environment names.
	env := []string{converterCompilerVariable + "=" + compiler}
	converter := filepath.Join(scratch, "convert"+filepath.Ext(compiler))
	if err := quiet(nil, "go", "build", "-o", converter, "./cmd/convert"); err != nil {
		return err
	}
	converted := filepath.Join(scratch, "converted")
	for _, e := range entries {
		if e.graduated {
			continue
		}
		if err := say(env, converter, "--out="+converted, "--split="+stdlibSplits, "--listing="+stdlibListing, filepath.Join(maxonStdlib, e.source)); err != nil {
			return err
		}
		if err := place(filepath.Join(converted, filepath.Base(e.source)), e.target()); err != nil {
			return err
		}
		// What the split table moved out of the file is under the directory of its module, with the file's name.
		moved, err := movedHalves(converted, filepath.Base(e.source))
		if err != nil {
			return err
		}
		for _, from := range moved {
			module, err := filepath.Rel(converted, filepath.Dir(from))
			if err != nil {
				return err
			}
			if err := place(from, filepath.Join("stdlib", module, e.name)); err != nil {
				return err
			}
			if err := os.RemoveAll(filepath.Dir(from)); err != nil {
				return err
			}
		}
	}
	if err := writeCombTablesStub(); err != nil {
		return err
	}
	graduated, err := readGraduated(entries)
	if err != nil {
		return err
	}
	if err := say(env, compiler, "fix", "stdlib"); err != nil {
		return err
	}
	// The fix compiles the whole library, graduated files among it, but a graduated file is a programmer's: what it would
	// change in one is put back.
	if err := restoreFiles(graduated); err != nil {
		return err
	}
	return generateCombTables(compiler)
}

// readGraduated is the text of each graduated file of entries, by its path.
func readGraduated(entries []stdlibEntry) (map[string][]byte, error) {
	files := map[string][]byte{}
	for _, e := range entries {
		if !e.graduated {
			continue
		}
		data, err := os.ReadFile(e.target())
		if err != nil {
			return nil, fmt.Errorf("%s names %s as graduated, which is not there: %w", stdlibListing, e.target(), err)
		}
		files[e.target()] = data
	}
	return files, nil
}

// restoreFiles writes each of files again where it differs from what is on disk.
func restoreFiles(files map[string][]byte) error {
	for path, data := range files {
		current, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(current, data) {
			if err := os.WriteFile(path, data, 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

// movedHalves are the files called name that the conversion wrote below a directory of converted, which is the module's
// that the split table sent them to, in the order of the paths.
func movedHalves(converted, name string) ([]string, error) {
	var found []string
	err := filepath.WalkDir(converted, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != name || filepath.Dir(path) == converted {
			return err
		}
		found = append(found, path)
		return nil
	})
	return found, err
}

// place copies the converted file from to the path to under stdlib/.
func place(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, data, 0o644)
}

// checkStdlib fails when regenerating the library from maxon's differs from what is committed: it regenerates in place,
// compares every file under stdlib/ but the graduated ones with how it was, and puts every file back as it was, whatever the
// outcome.
func checkStdlib(h host, maxonStdlib string) (err error) {
	compiler, err := currentCompiler(h)
	if err != nil {
		return err
	}
	entries, err := readStdlibListing()
	if err != nil {
		return err
	}
	before, err := readTree("stdlib")
	if err != nil {
		return err
	}
	defer func() {
		if restoreErr := restoreTree("stdlib", before); restoreErr != nil {
			err = errors.Join(err, restoreErr)
		}
	}()
	if err := convertStdlib(compiler, maxonStdlib, quiet); err != nil {
		return err
	}
	after, err := readTree("stdlib")
	if err != nil {
		return err
	}
	graduated := map[string]bool{}
	for _, e := range entries {
		graduated[e.target()] = e.graduated
	}
	var differs []string
	for path, data := range after {
		if old, ok := before[path]; !graduated[path] && (!ok || !bytes.Equal(old, data)) {
			differs = append(differs, path)
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok && !graduated[path] {
			differs = append(differs, path)
		}
	}
	if len(differs) > 0 {
		slices.Sort(differs)
		return fmt.Errorf("stdlib/ is not what regenerating it from %s gives, which differs in: %s\nrun go run ./cmd/gate stdlib %s and commit the result", maxonStdlib, strings.Join(differs, ", "), maxonStdlib)
	}
	return nil
}

// checkStdlibIfMaxon is checkStdlib for the directory MAXON_STDLIB names, and says it is skipped where none is named.
func checkStdlibIfMaxon(h host) error {
	dir := os.Getenv(maxonStdlibVariable)
	if dir == "" {
		skip("library regenerates", "maxon is not checked out here: set "+maxonStdlibVariable+" to maxon's stdlib directory to run it, or run gate stdlib --check <maxon stdlib dir>")
		return nil
	}
	return checkStdlib(h, dir)
}

// readTree is every file below dir, by its path.
func readTree(dir string) (map[string][]byte, error) {
	files := map[string][]byte{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		files[path] = data
		return err
	})
	return files, err
}

// restoreTree makes the files below dir what files says: files that were rewritten are written back, and files that were
// added are removed with the directories they leave empty.
func restoreTree(dir string, files map[string][]byte) error {
	now, err := readTree(dir)
	if err != nil {
		return err
	}
	for path, data := range files {
		if current, ok := now[path]; !ok || !bytes.Equal(current, data) {
			if err := os.WriteFile(path, data, 0o644); err != nil {
				return err
			}
		}
	}
	for path := range now {
		if _, ok := files[path]; ok {
			continue
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		for parent := filepath.Dir(path); parent != dir; parent = filepath.Dir(parent) {
			if os.Remove(parent) != nil {
				break
			}
		}
	}
	return nil
}

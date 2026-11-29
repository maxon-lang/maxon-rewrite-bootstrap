package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The compiler's fix command is most of what a regeneration of specs/ costs, and what it makes of a spec file is a function of
// the file's text, of the rows of the skip table that name the file, of the rows that name no file, and of the compiler. So
// a file that none of them changed since the last regeneration keeps what fix made of it then, and only the others go through
// fix again.
//
// What the compiler is, for fix, is every source it is built from: all of self/ but the skip table (skips_gen.maxon and skips.tsv, which
// the rows say instead) and the files of tests, the runtime, the library and the seed. A change to the checker, or to
// anything else that a program's diagnostics or fixes can follow, is in it, and so redoes every file: the diagnostics of a
// program are the checker's, whatever the program, and no narrower part of it is known to be unread by a program.

var (
	// fixedSpecsDir holds, for each spec file, what fix made of it and the key it was made under.
	fixedSpecsDir = filepath.Join(binDirName, "specs-fixed")
	// fixStageDir is where the files that go through fix are put together, since fix takes a directory.
	fixStageDir   = filepath.Join(binDirName, "specs-fix-stage")
	skipTablePath = filepath.Join("self", "driver", "skips_gen.maxon")
	// skipSourcePath is the table that the generated one is made from: the rows of the generated one stand for it.
	skipSourcePath = filepath.Join("self", "driver", "skips.tsv")
)

const (
	fixedKeyExt = ".key"
	// moduleTestsExt ends the file of tests of a module, which no compiler reads.
	moduleTestsExt = ".maxtest"
)

// fileRow is a row of the skip table that names the spec file it is for: the first argument of its constructor. A row that
// is not one of these names no file and is for any.
var fileRow = regexp.MustCompile(`^\s*skips\.push\(CodeSkip\.(?:naming|byHand|nativeOnly|slowTool)\("((?:[^"\\]|\\.)*)"`)

// skipRows is the skip table as the compiler has it, apart by what a row is for.
type skipRows struct {
	// forFile is the digest of the rows that name each spec file, in their order, which is the order they are looked up in.
	forFile map[string]string
	// anyFile is the digest of every other row, in their order.
	anyFile string
}

// readSkipRows reads the generated table the compiler is built with.
func readSkipRows(path string) (skipRows, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return skipRows{}, err
	}
	files := map[string]*strings.Builder{}
	var any strings.Builder
	for line := range strings.SplitSeq(string(data), "\n") {
		if m := fileRow.FindStringSubmatch(line); m != nil {
			if files[m[1]] == nil {
				files[m[1]] = &strings.Builder{}
			}
			files[m[1]].WriteString(line + "\n")
		} else {
			any.WriteString(line + "\n")
		}
	}
	rows := skipRows{forFile: map[string]string{}, anyFile: textDigest(any.String())}
	for name, lines := range files {
		rows.forFile[name] = textDigest(lines.String())
	}
	return rows, nil
}

func textDigest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// fixSources is the digest of what the compiler that runs fix is built from, but for the skip table (both its files), which
// readSkipRows takes.
func fixSources() (string, error) {
	skipTable, skipSource := abs(skipTablePath), abs(skipSourcePath)
	return pathsDigestExcept([]string{"self", "runtime", "stdlib", "seed"}, func(file string) bool {
		return file == skipTable || file == skipSource || strings.HasSuffix(file, moduleTestsExt)
	})
}

// fixKey is what a spec file's fixed text follows: its name and text, the rows that name it, the rows that name no file, and
// the compiler's sources.
func fixKey(sources string, rows skipRows, name, text string) string {
	return textDigest(strings.Join([]string{sources, rows.anyFile, rows.forFile[name], name, text}, "\x00"))
}

// fixSpecs applies the compiler's fix to the spec files of dir, taking what it made of a file from the last regeneration
// when the file's key is the one it was made under, and keeping what fix makes of the others.
func fixSpecs(env []string, compiler, dir string) error {
	sources, err := fixSources()
	if err != nil {
		return err
	}
	rows, err := readSkipRows(skipTablePath)
	if err != nil {
		return err
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(fixedSpecsDir, 0o755); err != nil {
		return err
	}
	keys := map[string]string{}
	var misses []string
	specs := 0
	for _, file := range files {
		name := filepath.Base(file)
		if strings.EqualFold(name, "README.md") {
			continue
		}
		specs++
		text, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		key := fixKey(sources, rows, name, string(text))
		kept, ok := keptFix(name, key)
		if !ok {
			keys[name] = key
			misses = append(misses, name)
			continue
		}
		if err := os.WriteFile(file, kept, 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("specs: fix kept for %d of %d files, run on %d\n", specs-len(misses), specs, len(misses))
	if len(misses) > 0 {
		if err := fixFiles(env, compiler, dir, misses); err != nil {
			return err
		}
		for _, name := range misses {
			if err := keepFix(filepath.Join(dir, name), name, keys[name]); err != nil {
				return err
			}
		}
	}
	return evictUnreachableFixes(files)
}

// keptFix is what fix made of the spec file name when the key was the one it was made under.
func keptFix(name, key string) ([]byte, bool) {
	kept, err := os.ReadFile(filepath.Join(fixedSpecsDir, name+fixedKeyExt))
	if err != nil || string(kept) != key {
		return nil, false
	}
	text, err := os.ReadFile(filepath.Join(fixedSpecsDir, name))
	if err != nil {
		return nil, false
	}
	return text, true
}

// keepFix keeps the fixed spec file at path under its key. The key is written last, so that a text a run ended in the middle
// of is never one that a key vouches for.
func keepFix(path, name, key string) error {
	keyPath := filepath.Join(fixedSpecsDir, name+fixedKeyExt)
	if err := os.Remove(keyPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	text, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(fixedSpecsDir, name), text, 0o644); err != nil {
		return err
	}
	return os.WriteFile(keyPath, []byte(key), 0o644)
}

// fixFiles runs fix over the spec files named in dir, as a directory of only those, and puts what it made in their place.
func fixFiles(env []string, compiler, dir string, names []string) error {
	stage := abs(fixStageDir)
	if err := os.RemoveAll(stage); err != nil {
		return err
	}
	if err := os.MkdirAll(stage, 0o755); err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	for _, name := range names {
		if err := copyText(filepath.Join(dir, name), filepath.Join(stage, name)); err != nil {
			return err
		}
	}
	if err := run(env, compiler, "fix", stage); err != nil {
		return err
	}
	for _, name := range names {
		if err := copyText(filepath.Join(stage, name), filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}

// evictUnreachableFixes leaves the cache as one generation that the next run can hit: the fixed text and key of each spec file
// that is there, which keepFix has just replaced for every file the run changed. What is kept for a spec file that is no more,
// and a text or a key without the other (a run that ended between keepFix's two writes), is reached by no key and removed.
func evictUnreachableFixes(files []string) error {
	present := map[string]bool{}
	for _, file := range files {
		present[filepath.Base(file)] = true
	}
	kept, err := os.ReadDir(fixedSpecsDir)
	if err != nil {
		return err
	}
	has := map[string]bool{}
	for _, entry := range kept {
		has[entry.Name()] = true
	}
	for _, entry := range kept {
		name := strings.TrimSuffix(entry.Name(), fixedKeyExt)
		if present[name] && has[name] && has[name+fixedKeyExt] {
			continue
		}
		if err := os.RemoveAll(filepath.Join(fixedSpecsDir, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

// copyText writes the file at src at dst as an ordinary file, which copyFile (for executables) does not.
func copyText(src, dst string) error {
	text, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, text, 0o644)
}

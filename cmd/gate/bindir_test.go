package main

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// writeTree makes the files of a directory tree under root: a name that ends in a slash is a directory, which holds a file.
func writeTree(t testing.TB, root string, names ...string) {
	t.Helper()
	for _, name := range names {
		p := filepath.Join(root, filepath.FromSlash(name))
		if strings.HasSuffix(name, "/") {
			p = filepath.Join(p, "inside")
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func entriesOf(t testing.TB, dir string) []string {
	t.Helper()
	list, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range list {
		names = append(names, e.Name())
	}
	slices.Sort(names)
	return names
}

func TestEveryOwnedPatternIsWellFormed(t *testing.T) {
	for _, o := range binOwners {
		for _, pattern := range o.names {
			if _, err := path.Match(pattern, ""); errors.Is(err, path.ErrBadPattern) {
				t.Errorf("the pattern %q of %s is malformed", pattern, o.writer)
			}
		}
		if o.writer == "" || len(o.names) == 0 {
			t.Errorf("a row of binOwners names no tool or no entry: %v", o)
		}
	}
}

// A name that two rows could both own would be owned by the first, and a row after it could never say otherwise.
func TestNoNameIsOwnedByTwoRowsOfDifferentLives(t *testing.T) {
	for i, a := range binOwners {
		for _, b := range binOwners[i+1:] {
			if a.life == b.life {
				continue
			}
			for _, pa := range a.names {
				for _, pb := range b.names {
					if strings.ContainsAny(pa, "*?[") {
						continue
					}
					if ok, _ := path.Match(pb, pa); ok {
						t.Errorf("%q (%s) is also matched by %q (%s) of the other life", pa, a.writer, pb, b.writer)
					}
				}
			}
		}
	}
}

// Every path the gate writes in bin/ is one binOwners names, with the life the gate gives it: a kept one is read by a later
// run, and a per-step one is removed when its step ends.
func TestEveryPathTheGateWritesIsOwned(t *testing.T) {
	h := host{target: "x64-windows", exe: ".exe"}
	kept := []string{
		h.compiler("minimaxon"), compilerStamp, envRunnerPath(), specResults, specStamp, layoutCachePath, fixedSpecsDir,
		filepath.Join(binDirName, "specs-conversion.stamp"), filepath.Join(binDirName, "minimaxon-arm64-linux"),
		filepath.Join(binDirName, "minimaxon"), filepath.Join(binDirName, "envrun"),
	}
	transient := []string{
		h.compiler("c0"), h.compiler("c1"), h.compiler("c2"), h.compiler("c3"), filepath.Join(binDirName, "c1-x64-linux"),
		filepath.Join(binDirName, "c3-x64-linux"), filepath.Join(binDirName, "seed-x64-linux"),
		filepath.Join(binDirName, "seed-arm64-macos"), seedStageDir, layoutScratchDir, layoutCachePath + ".tmp", fixStageDir,
		filepath.Join(binDirName, "selftest-x64-linux"), filepath.Join(binDirName, "selftest-arm64-macos"),
		filepath.Join(binDirName, "maxon-spec-app-dir-tool.exe"), filepath.Join(binDirName, "selftime-1234"),
	}
	for _, target := range targets {
		transient = append(transient, filepath.Join(binDirName, "selftest-"+target))
	}
	for life, paths := range map[binLife][]string{keptByOwner: kept, perStep: transient} {
		for _, p := range paths {
			owner, ok := ownerOf(filepath.Base(p))
			if !ok {
				t.Errorf("%s is written by the gate and owned by no row of binOwners", p)
			} else if owner.life != life {
				t.Errorf("%s has the life of %q, not the one the gate gives it", p, owner.writer)
			}
		}
	}
}

func TestCleanBinRemovesScratchAndLeftoversAndKeepsWhatIsOwned(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	outside := filepath.Join(root, "outside.exe")
	writeTree(t, root, "outside.exe")
	kept := []string{
		"minimaxon.exe", "minimaxon.stamp", "envrun.exe", "spec-results.txt", "spec-results.stamp", "specs-conversion.stamp",
		"specs-layout.cache", "specs-fixed/", "minimaxon-arm64-linux", "http-hello",
	}
	left := []string{"c1.exe", "c2.exe", "c3.exe/", "seed-x64-linux", "seed-stage/", "selftest-x64-linux/", "specs-layout/", "maxon-spec-app-dir-tool.exe"}
	scratch := []string{"t.exe", "c4.exe", "prof.exe.map", "main.exe", "chain/", "minimaxon-linux", "notes.txt"}
	writeTree(t, bin, slices.Concat(kept, left, scratch)...)

	cleanBin(bin)

	want := slices.Clone(kept)
	for i, name := range want {
		want[i] = strings.TrimSuffix(name, "/")
	}
	slices.Sort(want)
	if got := entriesOf(t, bin); !slices.Equal(got, want) {
		t.Errorf("bin/ holds %v after the clean, not what is owned and kept: %v", got, want)
	}
	if _, err := os.Stat(filepath.Join(bin, "specs-fixed", "inside")); err != nil {
		t.Errorf("the fix cache lost a file: %v", err)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Errorf("a file outside bin/ was touched: %v", err)
	}

	before := entriesOf(t, bin)
	cleanBin(bin)
	if after := entriesOf(t, bin); !slices.Equal(before, after) {
		t.Errorf("a second clean changed bin/: %v, then %v", before, after)
	}
}

// What `gate suites` is told to run, whatever its name and wherever in bin/, is a step's input.
func TestCleanBinKeepsWhatARunIsToldToUse(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	writeTree(t, bin, "gate-compiler-under-a-name-of-its-own", "tools/compiler", "scratch.exe")
	cleanBin(bin, filepath.Join(bin, "gate-compiler-under-a-name-of-its-own"), filepath.Join(bin, "tools", "compiler"), filepath.Join(root, "elsewhere"), bin)
	want := []string{"gate-compiler-under-a-name-of-its-own", "tools"}
	if got := entriesOf(t, bin); !slices.Equal(got, want) {
		t.Errorf("bin/ holds %v, not %v", got, want)
	}
}

func TestCleanBinGoesQuietlyWithNoBin(t *testing.T) {
	cleanBin(filepath.Join(t.TempDir(), "no-bin"))
}

func TestRemoveStepOutputsStaysInsideBin(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	writeTree(t, root, "outside.exe")
	writeTree(t, bin, "c1.exe", "c3.exe/", "keep.exe", "maxon-spec-a.exe", "maxon-spec-b.exe")
	removeStepOutputs(bin, filepath.Join(bin, "c1.exe"), filepath.Join(bin, "c3.exe"), filepath.Join(bin, "absent"), filepath.Join(root, "outside.exe"), bin)
	removeStepOutputsMatching(bin, specTestOutputs)
	if got, want := entriesOf(t, bin), []string{"keep.exe"}; !slices.Equal(got, want) {
		t.Errorf("bin/ holds %v, not %v", got, want)
	}
	if _, err := os.Stat(filepath.Join(root, "outside.exe")); err != nil {
		t.Errorf("a path outside bin/ was removed: %v", err)
	}
}

func TestOnlyALaneStartedByAnotherGateCleansNothing(t *testing.T) {
	if !isLane("suites", []string{"bin/minimaxon.exe", "--lane=specs"}) {
		t.Error("a suites command with a lane is a lane")
	}
	for _, c := range [][]string{{"check", "--lane=specs"}, {"suites", "bin/minimaxon.exe"}} {
		if isLane(c[0], c[1:]) {
			t.Errorf("%v is not a lane", c)
		}
	}
}

func TestTheCompilerOfSuitesIsKept(t *testing.T) {
	t.Setenv(converterCompilerVariable, "")
	t.Setenv(cacheVariable, "")
	if got := binKeeps("suites", []string{"bin/minimaxon-arm64-linux", "--lane=x"}); !slices.Equal(got, []string{"bin/minimaxon-arm64-linux"}) {
		t.Errorf("suites keeps %v", got)
	}
	if got := binKeeps("check", []string{"bin/something"}); len(got) != 0 {
		t.Errorf("check keeps %v", got)
	}
	t.Setenv(cacheVariable, "bin/cache")
	if got := binKeeps("build", nil); !slices.Equal(got, []string{"bin/cache"}) {
		t.Errorf("the build cache's directory is not kept: %v", got)
	}
}

// What a regeneration of the specs keeps is one generation: what is kept for a spec file that is gone, and a text or a key
// with no other half, are removed, and the pair of each spec file that is there is not.
func TestTheFixCacheKeepsOnlyWhatTheNextRunCanHit(t *testing.T) {
	saved := fixedSpecsDir
	fixedSpecsDir = filepath.Join(t.TempDir(), "specs-fixed")
	t.Cleanup(func() { fixedSpecsDir = saved })
	writeTree(t, fixedSpecsDir, "a.md", "a.md.key", "b.md", "b.md.key", "gone.md", "gone.md.key", "textonly.md", "keyonly.md.key", "stray/")
	files := []string{filepath.Join("specs", "a.md"), filepath.Join("specs", "b.md"), filepath.Join("specs", "textonly.md"), filepath.Join("specs", "keyonly.md")}
	if err := evictUnreachableFixes(files); err != nil {
		t.Fatal(err)
	}
	if got, want := entriesOf(t, fixedSpecsDir), []string{"a.md", "a.md.key", "b.md", "b.md.key"}; !slices.Equal(got, want) {
		t.Errorf("the cache holds %v, not %v", got, want)
	}
}

// keepFix replaces what it kept for the file in place, so a run that changes the compiler leaves one generation of each file.
func TestAFixKeptAgainReplacesTheOldOne(t *testing.T) {
	saved := fixedSpecsDir
	fixedSpecsDir = filepath.Join(t.TempDir(), "specs-fixed")
	t.Cleanup(func() { fixedSpecsDir = saved })
	if err := os.MkdirAll(fixedSpecsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	spec := filepath.Join(t.TempDir(), "a.md")
	for _, generation := range []string{"first", "second"} {
		if err := os.WriteFile(spec, []byte("text of the "+generation), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := keepFix(spec, "a.md", "key of the "+generation); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := entriesOf(t, fixedSpecsDir), []string{"a.md", "a.md.key"}; !slices.Equal(got, want) {
		t.Errorf("the cache holds %v, not %v", got, want)
	}
	if text, ok := keptFix("a.md", "key of the first"); ok {
		t.Errorf("the first generation is still reachable: %q", text)
	}
	if text, ok := keptFix("a.md", "key of the second"); !ok || string(text) != "text of the second" {
		t.Errorf("the second generation is not what is kept: %q, %v", text, ok)
	}
}

func BenchmarkCleanBinOfAGate(b *testing.B) {
	bin := filepath.Join(b.TempDir(), "bin")
	writeTree(b, bin, "minimaxon.exe", "minimaxon.stamp", "envrun.exe", "spec-results.txt", "spec-results.stamp", "specs-conversion.stamp", "specs-layout.cache", "specs-fixed/")
	for b.Loop() {
		cleanBin(bin, "bin/compiler")
	}
}

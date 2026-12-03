//go:build realgit

package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"minimaxon/internal/heavylock"
)

// The landing writes a generated file in conflict again from the merged tables, keeping main's copy until then (resolveRegenerate).
// Main's copy lacks what the branch added to a table, and the branch's own code names it, so no compiler of the sources builds
// until the generators ran: they are built by the seed. The test rebases, in a copy of the repository, a branch that adds a row
// to self/diag/codes.tsv and names it in self/ over a main that added another, keeps main's generated file, and has the landing's
// regeneration write it.

const (
	probeCodes     = "self/diag/codes.tsv"
	probeGenerated = "self/diag/codes_gen.maxon"
	probeUse       = "self/diag/landprobe.maxon"
	// probeAnchorMain and probeAnchorBranch are the rows that main's row and the branch's go after: two rows apart, so that git
	// merges the table.
	probeAnchorMain   = "ErrWideVectorTarget\tE5901"
	probeAnchorBranch = "ErrTypeCycle\tE4014"
	probeRowMain      = "ErrLandProbeMain\tE5902\t-\thalts\tA row that main of the test adds."
	probeRowBranch    = "ErrLandProbeBranch\tE4015\t-\thalts\tA row that the branch of the test adds."
	probeNameMain     = "errLandProbeMain"
	probeNameBranch   = "errLandProbeBranch"
)

func TestLandGitRegeneratesAConflictFromTheMergedTables(t *testing.T) {
	h, err := currentHost()
	must(t, "the host", err)
	if h.seed == "" {
		t.Skip("the host has no seed to build the generators with")
	}
	release, err := heavylock.Hold()
	must(t, "the machine's lock", err)
	defer release()
	tree := copyOfRepository(t)
	repo := landGit{dir: tree, env: gitTestEnv}
	git := func(args ...string) string {
		t.Helper()
		out, err := repo.run(testCtx, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	git("init", "--quiet", "--template=", "--initial-branch=main")
	git("add", "--all")
	git("commit", "--quiet", "--message=The base")
	seed := filepath.Join(tree, h.seed)
	generate := func() {
		t.Helper()
		gen := filepath.Join(t.TempDir(), generatorsSource+h.exe)
		must(t, "building gen/", quiet(nil, seed, "build", filepath.Join(tree, generatorsSource), "--output="+gen))
		if out, err := output(nil, tree, gen); err != nil {
			t.Fatalf("gen: %v: %s", err, out)
		}
	}
	addRow := func(anchor, row string) {
		t.Helper()
		path := filepath.Join(tree, probeCodes)
		text, err := os.ReadFile(path)
		must(t, "reading the table", err)
		var lines []string
		for line := range strings.SplitSeq(string(text), "\n") {
			lines = append(lines, line)
			if strings.HasPrefix(line, anchor) {
				lines = append(lines, row)
			}
		}
		must(t, "writing the table", os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644))
	}
	git("checkout", "--quiet", "-b", "feature")
	addRow(probeAnchorBranch, probeRowBranch)
	must(t, "writing the use", os.WriteFile(filepath.Join(tree, probeUse), []byte("export let landProbe = "+probeNameBranch+"\n"), 0o644))
	generate()
	git("add", "--all")
	git("commit", "--quiet", "--message=The branch adds a code and names it")
	git("checkout", "--quiet", "main")
	addRow(probeAnchorMain, probeRowMain)
	generate()
	git("add", "--all")
	git("commit", "--quiet", "--message=Main adds a code")
	git("checkout", "--quiet", "feature")
	// A conflict stops the rebase; whether or not git merged the generated file, the landing keeps main's copy of it.
	_, _ = repo.run(testCtx, "rebase", "main")
	for _, path := range strings.Fields(git("diff", "--name-only", "--diff-filter=U")) {
		if resolutionOf(path) != resolveRegenerate {
			t.Fatalf("the rebase conflicted in %s, which the landing does not write again", path)
		}
	}
	git("checkout", "main", "--", probeGenerated)
	if text := readText(t, filepath.Join(tree, probeGenerated)); strings.Contains(text, probeNameBranch) {
		t.Fatalf("main's %s already names %s", probeGenerated, probeNameBranch)
	}
	t.Chdir(tree)
	t.Setenv(gateProgramVariable, "")
	saved := gateBuilder
	gateBuilder = seed
	defer func() { gateBuilder = saved }()
	must(t, "writing the generated files again", regenerateGenerated(h))
	text := readText(t, filepath.Join(tree, probeGenerated))
	for _, name := range []string{probeNameMain, probeNameBranch} {
		if !strings.Contains(text, name) {
			t.Errorf("%s written again lacks %s", probeGenerated, name)
		}
	}
}

// copyOfRepository copies the files of the repository that git tracks or would add, as they are in the working tree, to a new
// directory.
func copyOfRepository(t *testing.T) string {
	t.Helper()
	top, err := landGit{dir: ".", env: gitTestEnv}.run(testCtx, "rev-parse", "--show-toplevel")
	must(t, "the repository's root", err)
	root := strings.TrimSpace(top)
	listed, err := landGit{dir: root, env: gitTestEnv}.run(testCtx, "ls-files", "--cached", "--others", "--exclude-standard")
	must(t, "the repository's files", err)
	tree := filepath.Join(t.TempDir(), "tree")
	for _, name := range strings.Split(strings.TrimSpace(listed), "\n") {
		from := filepath.Join(root, filepath.FromSlash(name))
		info, err := os.Lstat(from)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		to := filepath.Join(tree, filepath.FromSlash(name))
		must(t, "copying "+name, os.MkdirAll(filepath.Dir(to), 0o755))
		must(t, "copying "+name, copyFile(from, to))
	}
	return tree
}

func readText(t *testing.T, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	must(t, "reading "+path, err)
	return string(text)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

//go:build realgit

package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// This file runs git, which costs a process per command (a push or a fetch costs two) and a lookup of git on PATH that `go test`
// logs and checks at each run, so it is built only with the tag that the gate gives the Go tests when a change calls for it
// (realGitTag, gate/check/focused.maxon's rule of the step real git tests) and in every full gate.

// gitTestEnv is what keeps the user's and the system's git configuration out of a test repository, and gives it an author.
var gitTestEnv = []string{
	"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
	"GIT_AUTHOR_NAME=tester", "GIT_AUTHOR_EMAIL=tester@example.invalid",
	"GIT_COMMITTER_NAME=tester", "GIT_COMMITTER_EMAIL=tester@example.invalid",
}

// gitRefusal is what git writes of a push that the server or the lease refuses, the way a push that fails otherwise (a bad
// argument, a repository that is gone) does not.
const gitRefusal = "[rejected]"

const (
	baseFile    = "base.txt"
	landingText = "the landing's text\n"
)

// fastImport commits a file to a branch of a repository in one command, on the commit that parent names ("" for none).
func fastImport(repo, branch, message, name, text, parent string) error {
	return fastImportFiles(repo, "refs/heads/"+branch, message, map[string]string{name: text}, parent)
}

// fastImportFiles commits files to a ref of a repository in one command, on the commit that parent names ("" for none).
func fastImportFiles(repo, ref, message string, files map[string]string, parent string) error {
	stream := fmt.Sprintf("commit %s\ncommitter tester <tester@example.invalid> %d +0000\ndata %d\n%s\n", ref, time.Now().Unix(), len(message), message)
	if parent != "" {
		stream += "from " + parent + "\n"
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		stream += fmt.Sprintf("M 100644 inline %s\ndata %d\n%s\n", name, len(files[name]), files[name])
	}
	cmd := exec.Command(gitProgram(), "fast-import", "--quiet")
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), gitTestEnv...)
	cmd.Stdin = strings.NewReader(stream)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git fast-import: %w: %s", err, out)
	}
	return nil
}

// realRepos makes a bare origin whose main has one commit (it adds base.txt) and a clone of it, with the fewest commands: no
// template directory keeps the sample hooks out of both.
func realRepos(t *testing.T) (origin string, repo landGit) {
	t.Helper()
	root := t.TempDir()
	origin, clone := filepath.Join(root, "origin.git"), filepath.Join(root, "clone")
	setup := landGit{dir: root, env: gitTestEnv}
	if _, err := setup.run(testCtx, "init", "--quiet", "--bare", "--template=", "--initial-branch=main", origin); err != nil {
		t.Fatal(err)
	}
	if err := fastImport(origin, "main", "The base", baseFile, "base\n", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := setup.run(testCtx, "clone", "--quiet", "--template=", origin, clone); err != nil {
		t.Fatal(err)
	}
	return origin, landGit{dir: clone, env: gitTestEnv}
}

func must(t *testing.T, what string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
}

func refused(t *testing.T, what string, err error) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), gitRefusal) {
		t.Fatalf("%s: git did not refuse it (%v)", what, err)
	}
}

// commitFile writes the text to a file of the checkout and commits the change, in one git command.
func commitFile(t *testing.T, repo landGit, name, text, message string) {
	t.Helper()
	must(t, "writing "+name, os.WriteFile(filepath.Join(repo.dir, name), []byte(text), 0o644))
	if _, err := repo.run(testCtx, "commit", "--quiet", "--all", "--message="+message); err != nil {
		t.Fatal(err)
	}
}

// The tests that run git: they hold the real commands of landGit to what the fake of the landing's logic assumes of them.
// The unions of specs/passed.txt and of the self compile times are gate/'s (gate passedrows union, gate selftime union): the build that the gate which runs these tests made
// (testGate).
func init() {
	passedRowsUnion = func(base, ours, theirs string) (string, error) {
		gate, err := testGate()
		if err != nil {
			return "", err
		}
		return unionBy(gate, []string{passedRowsCommand, "union"}, base, ours, theirs)
	}
	unionSelfTimeRows = func(base, ours, theirs string) (string, error) {
		gate, err := testGate()
		if err != nil {
			return "", err
		}
		return unionBy(gate, []string{selfTimeCommand, "union"}, base, ours, theirs)
	}
}

// lock's and the checkout's commands are tried on a repository of their own each, at the same time.
func TestLandGitDoesWhatTheFakeAssumes(t *testing.T) {
	t.Run("the lock", func(t *testing.T) {
		t.Parallel()
		_, repo := realRepos(t)
		// The empty lease creates the ref only when it is absent, and a delete by a lease that is not the ref's is refused.
		message := "machine-1 feature " + clockStart.Format(time.RFC3339)
		first, err := repo.newLockCommit(testCtx, "machine-1", clockStart, message)
		must(t, "a lock's commit", err)
		second, err := repo.newLockCommit(testCtx, "machine-2", clockStart.Add(time.Minute), "machine-2 feature")
		must(t, "a second lock's commit", err)
		must(t, "creating the lock", repo.pushLock(testCtx, "", first))
		refused(t, "creating a lock that exists", repo.pushLock(testCtx, "", second))
		holder, err := repo.fetchLock(testCtx)
		must(t, "reading the lock", err)
		if holder.sha != first || holder.text != message || !holder.at.Equal(clockStart) {
			t.Errorf("the holder is %+v, want the commit %s with %q at %s", holder, first, message, clockStart)
		}
		refused(t, "releasing the lock by a lease that is stale", repo.deleteLock(testCtx, second))
		must(t, "releasing the lock", repo.deleteLock(testCtx, first))
		if held, err := repo.lockRef(testCtx); err != nil || held != "" {
			t.Errorf("the lock's ref is %q (%v) after its release", held, err)
		}
	})

	t.Run("the checkout", func(t *testing.T) {
		t.Parallel()
		origin, repo := realRepos(t)
		if branch, err := repo.currentBranch(testCtx); err != nil || branch != "main" {
			t.Fatalf("the branch is %q (%v), want main", branch, err)
		}
		baseTip, _, err := repo.tip(testCtx)
		must(t, "the base's abbreviation", err)
		const secondSubject = "The landing changes base.txt again"
		commitFile(t, repo, baseFile, landingText, "The landing changes base.txt")
		commitFile(t, repo, baseFile, "the landing's second text\n", secondSubject)
		must(t, "main's move", fastImport(origin, "main", "Main changes base.txt", baseFile, "main's text\n", "refs/heads/main^0"))

		// A push is refused when main has commits that the tip lacks, and a fetch then shows it.
		refused(t, "pushing to a main that moved", repo.pushMain(testCtx))
		must(t, "fetching main", repo.fetchMain(testCtx))
		if contained, err := repo.mainInHead(testCtx); err != nil || contained {
			t.Errorf("main, which moved, is in the tip: %v, %v", contained, err)
		}

		// The reads that choose the tier and the squash.
		if ahead, err := repo.commitsAheadOfMain(testCtx); err != nil || ahead != 2 {
			t.Errorf("the branch is %d commits ahead of main (%v), want 2", ahead, err)
		}
		base, err := repo.mergeBase(testCtx)
		must(t, "the merge base", err)
		if !strings.HasPrefix(base, baseTip) {
			t.Errorf("the merge base is %s, want the base commit %s", base, baseTip)
		}
		for _, to := range []string{landHead, landMain} {
			if paths, err := repo.changedPaths(testCtx, base, to); err != nil || !slices.Equal(paths, []string{baseFile}) {
				t.Errorf("the files that differ between the base and %s are %q (%v), want %s", to, paths, err, baseFile)
			}
		}
		head, subject, err := repo.tip(testCtx)
		must(t, "the tip", err)
		if subject != secondSubject || len(head) != len(baseTip) {
			t.Errorf("the tip is %q %q, want the subject %q and an abbreviation of %d digits", head, subject, secondSubject, len(baseTip))
		}

		// A rebase over a file that both sides changed is aborted, names the file and leaves the checkout as it was.
		var conflict *rebaseConflict
		if _, err := repo.rebase(testCtx); !errors.As(err, &conflict) || !slices.Equal(conflict.files, []string{baseFile}) {
			t.Fatalf("the rebase gave %v, want a conflict in %s", err, baseFile)
		}
		if after, _, err := repo.tip(testCtx); err != nil || after != head {
			t.Errorf("the aborted rebase left the tip at %s (%v), not %s", after, err, head)
		}
		if changed, err := repo.trackedChanges(testCtx); err != nil || changed != "" {
			t.Errorf("the aborted rebase left %q (%v)", changed, err)
		}

		// The squash makes the two commits one with the message of the file.
		message := filepath.Join(t.TempDir(), "message.txt")
		must(t, "writing the message", os.WriteFile(message, []byte("One commit for both\n\nA body line\n"), 0o644))
		must(t, "squashing", repo.squash(testCtx, base, message))
		if _, subject, err := repo.tip(testCtx); err != nil || subject != "One commit for both" {
			t.Errorf("the squashed commit's subject is %q (%v)", subject, err)
		}
		if ahead, err := repo.commitsAheadOfMain(testCtx); err != nil || ahead != 1 {
			t.Errorf("the squashed branch is %d commits ahead of main (%v), want 1", ahead, err)
		}
	})

	// Each of the subtests below is one small repository, so that each costs well under two seconds.
	t.Run("the rows", func(t *testing.T) {
		t.Parallel()
		const header = "# header\n"
		// The landing adds a pass and a skip row, and then one more pass; main adds others in the same places.
		repo, resolved := conflictingRepo(t, map[string]string{specsPassedPath: "a.md: t1\nc.md: t3\n", skipTable: header + "row1\n"},
			[]map[string]string{
				{specsPassedPath: "a.md: t1\nb.md: t2\nc.md: t3\n", skipTable: header + "row1\nmine\n"},
				{specsPassedPath: "a.md: t1\nb.md: t2\nb.md: t2b\nc.md: t3\n"},
			},
			map[string]string{specsPassedPath: "a.md: t1\ne.md: t5\nc.md: t3\n", skipTable: header + "row1\nmain\n"})
		if want := []string{skipTable, specsPassedPath}; !slices.Equal(resolved, want) {
			t.Errorf("the resolved files are %v, want %v", resolved, want)
		}
		for name, want := range map[string]string{
			specsPassedPath: "a.md: t1\nb.md: t2\nb.md: t2b\nc.md: t3\ne.md: t5\n",
			skipTable:       header + "row1\nmain\nmine\n",
		} {
			if got, err := os.ReadFile(filepath.Join(repo.dir, filepath.FromSlash(name))); err != nil || string(got) != want {
				t.Errorf("%s is %q (%v) after the rebase, want %q", name, got, err, want)
			}
		}
		if contained, err := repo.mainInHead(testCtx); err != nil || !contained {
			t.Errorf("main is not in the rebased tip: %v, %v", contained, err)
		}
		// The second commit was replayed over the resolved first (its pass is in the list), and nothing is left to commit.
		if changed, err := repo.trackedChanges(testCtx); err != nil || changed != "" {
			t.Errorf("the rebase left %q (%v)", changed, err)
		}
	})

	// The rows that two machines appended to the table of the self compile times are united in the order of the dates, and the row's
	// own commit changes that file alone.
	t.Run("the self compile times", func(t *testing.T) {
		t.Parallel()
		ours := selfTimeRow("eric-pc x64-windows", "2026-11-29", "aaaaaaaa", 2200)
		theirs := selfTimeRow("mac arm64-macos", "2026-11-29", "bbbbbbbb", 1900)
		legacyRow := selfTimeRow("x64-windows", "2026-11-28", "1234567", 2000)
		repo, resolved := conflictingRepo(t, map[string]string{selfTimesPath: tableOf(legacyRow), baseFile: "base\n"},
			[]map[string]string{{selfTimesPath: tableOf(legacyRow, ours)}},
			map[string]string{selfTimesPath: tableOf(legacyRow, theirs)})
		if want := []string{selfTimesPath}; !slices.Equal(resolved, want) {
			t.Fatalf("the resolved files are %v, want %v", resolved, want)
		}
		if got, err := os.ReadFile(filepath.Join(repo.dir, filepath.FromSlash(selfTimesPath))); err != nil || string(got) != tableOf(legacyRow, theirs, ours) {
			t.Errorf("the table is %q (%v) after the rebase, want the rows of both sides, main's first", got, err)
		}
		must(t, "writing the base", os.WriteFile(filepath.Join(repo.dir, baseFile), []byte("changed\n"), 0o644))
		table := filepath.Join(repo.dir, filepath.FromSlash(selfTimesPath))
		text, err := os.ReadFile(table)
		must(t, "reading the table", err)
		added := strings.Replace(string(text), theirs+"\n"+ours+"\n", theirs+"\n"+ours+"\n"+selfTimeRow("cloud x64-linux", "2026-11-30", "cccccccc", 2100)+"\n", 1)
		must(t, "writing the table", os.WriteFile(table, []byte(added), 0o644))
		must(t, "committing the row", repo.commitSelfTimes(testCtx, "Self compile time of cccccccc"))
		files, err := repo.run(testCtx, "show", "--name-only", "--format=%s", landHead)
		if want := "Self compile time of cccccccc\n\n" + selfTimesPath; err != nil || files != want {
			t.Errorf("the row's commit is %q (%v), want %q", files, err, want)
		}
		if changed, err := repo.trackedChanges(testCtx); err != nil || changed != " M "+baseFile {
			t.Errorf("the status is %q (%v): the other file's change was not left alone", changed, err)
		}
	})

	// A row that main scoped to one more host and the landing to another is one row with both, whether git conflicts on its line or
	// merges two lines of one test with no conflict (the readers then unite them, gate/passedrows).
	t.Run("a row that both sides scoped", func(t *testing.T) {
		t.Parallel()
		repo, resolved := conflictingRepo(t, map[string]string{specsPassedPath: "a.md: t1 @x64-windows\n"},
			[]map[string]string{{specsPassedPath: "a.md: t1 @x64-windows,x64-linux\n"}},
			map[string]string{specsPassedPath: "a.md: t1 @x64-windows,arm64-macos\n"})
		if want := []string{specsPassedPath}; !slices.Equal(resolved, want) {
			t.Errorf("the resolved files are %v, want %v: the two scopes of one row conflict", resolved, want)
		}
		if got, err := os.ReadFile(filepath.Join(repo.dir, specsPassedPath)); err != nil || string(got) != "a.md: t1 @x64-windows,x64-linux,arm64-macos\n" {
			t.Errorf("the list is %q (%v) after the rebase, want one row with the scopes of both sides", got, err)
		}
	})

	t.Run("a test that both sides listed in other places", func(t *testing.T) {
		t.Parallel()
		const rows = "a.md: t1\nb.md: t2\nc.md: t3\nd.md: t4\ne.md: t5\nf.md: t6\ng.md: t7\nh.md: t8\n"
		repo, resolved := conflictingRepo(t, map[string]string{specsPassedPath: rows},
			[]map[string]string{{specsPassedPath: rows + "z.md: dup @x64-linux\n"}},
			map[string]string{specsPassedPath: "z.md: dup @arm64-macos\n" + rows})
		if len(resolved) != 0 {
			t.Errorf("the rebase resolved %v, want a merge with no conflict", resolved)
		}
		text, err := os.ReadFile(filepath.Join(repo.dir, specsPassedPath))
		if err != nil || strings.Count(string(text), "z.md: dup") != 2 {
			t.Fatalf("the list is %q (%v) after the rebase, want git to have merged both lines of the test", text, err)
		}
		for _, line := range []string{"z.md: dup @x64-linux", "z.md: dup @arm64-macos"} {
			if !strings.Contains(string(text), line) {
				t.Errorf("the list %q lacks %q: the readers unite the two lines of the test (gate/passedrows, self/driver/passedlist.maxon)", text, line)
			}
		}
	})

	t.Run("a generated file and the amend", func(t *testing.T) {
		t.Parallel()
		const generated = "self/x/x_gen.maxon"
		repo, resolved := conflictingRepo(t, map[string]string{generated: "generated at the base\n"},
			[]map[string]string{{generated: "generated by the landing\n"}}, map[string]string{generated: "generated by main\n"})
		if want := []string{generated}; !slices.Equal(resolved, want) {
			t.Errorf("the resolved files are %v, want %v", resolved, want)
		}
		if got, err := os.ReadFile(filepath.Join(repo.dir, filepath.FromSlash(generated))); err != nil || string(got) != "generated by main\n" {
			t.Errorf("the generated file is %q (%v), want main's for the regeneration to overwrite", got, err)
		}

		// What the regeneration writes is put into the tip's commit, with the tracked files and the new ones of specs/.
		must(t, "writing a regenerated file", os.WriteFile(filepath.Join(repo.dir, filepath.FromSlash(generated)), []byte("regenerated\n"), 0o644))
		must(t, "making specs/", os.MkdirAll(filepath.Join(repo.dir, specsDir), 0o755))
		must(t, "writing a new spec", os.WriteFile(filepath.Join(repo.dir, specsDir, "new.md"), []byte("new\n"), 0o644))
		must(t, "committing the regenerated files", repo.commitRegenerated(testCtx))
		if ahead, err := repo.commitsAheadOfMain(testCtx); err != nil || ahead != 1 {
			t.Errorf("the commit of the regenerated files made %d commits ahead of main (%v), want the tip amended", ahead, err)
		}
		if paths, err := repo.changedPaths(testCtx, landMain, landHead); err != nil || !slices.Contains(paths, "specs/new.md") || !slices.Contains(paths, generated) {
			t.Errorf("the tip differs from main in %v (%v), want it to carry the regenerated and the new file", paths, err)
		}
		if changed, err := repo.trackedChanges(testCtx); err != nil || changed != "" {
			t.Errorf("the commit of the regenerated files left %q (%v)", changed, err)
		}
		must(t, "committing again with nothing changed", repo.commitRegenerated(testCtx))
	})

	t.Run("a status of one changed file", func(t *testing.T) {
		t.Parallel()
		const passed = "specs/passed.txt"
		repo := landGit{dir: t.TempDir(), env: gitTestEnv}
		path := filepath.Join(repo.dir, filepath.FromSlash(passed))
		_, err := repo.run(testCtx, "init", "--quiet", "--template=", "--initial-branch=main")
		must(t, "making the repository", err)
		must(t, "making specs/", os.MkdirAll(filepath.Dir(path), 0o755))
		must(t, "writing the list of passes", os.WriteFile(path, []byte("a\n"), 0o644))
		_, err = repo.run(testCtx, "add", "--all")
		must(t, "adding the list of passes", err)
		_, err = repo.run(testCtx, "commit", "--quiet", "--message=The list of passes")
		must(t, "committing the list of passes", err)
		must(t, "changing the list of passes", os.WriteFile(path, []byte("b\n"), 0o644))
		changed, err := repo.trackedChanges(testCtx)
		if err != nil || changed != " M "+passed {
			t.Errorf("the status is %q (%v), want the line as git wrote it, with its leading space", changed, err)
		}
		if paths := porcelainPaths(changed); !slices.Equal(paths, []string{passed}) {
			t.Errorf("the paths are %v, want %s", paths, passed)
		}
	})
}

// conflictingRepo is a clone of a new origin whose main has the base's files, with a commit for each of the landing's file sets on
// the branch and a move of main that changes the same files differently, rebased by the real git of the landing. It gives the
// checkout and the files that the rebase resolved, sorted.
func conflictingRepo(t *testing.T, base map[string]string, landing []map[string]string, main map[string]string) (landGit, []string) {
	t.Helper()
	// No origin: main of origin is a ref of the repository itself, which costs no clone, push or fetch.
	repo := landGit{dir: t.TempDir(), env: gitTestEnv}
	if _, err := repo.run(testCtx, "init", "--quiet", "--template=", "--initial-branch=main"); err != nil {
		t.Fatal(err)
	}
	// commit writes the files and commits them, adding the files that git does not know yet only when asked to, which costs a
	// command that the files of a commit that changes tracked ones do not need.
	commit := func(message string, files map[string]string, add bool) {
		for name, text := range files {
			path := filepath.Join(repo.dir, filepath.FromSlash(name))
			must(t, "making the directory of "+name, os.MkdirAll(filepath.Dir(path), 0o755))
			must(t, "writing "+name, os.WriteFile(path, []byte(text), 0o644))
		}
		if add {
			if _, err := repo.run(testCtx, "add", "--all"); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := repo.run(testCtx, "commit", "--quiet", "--all", "--message="+message); err != nil {
			t.Fatal(err)
		}
	}
	commit("The base's files", base, true)
	_, err := repo.run(testCtx, "update-ref", "refs/remotes/"+landMain, landHead)
	must(t, "naming the base main", err)
	for i, files := range landing {
		commit(fmt.Sprintf("The landing's files %d", i+1), files, false)
	}
	must(t, "main's move", fastImportFiles(repo.dir, "refs/remotes/"+landMain, "Main changes the files", main, "refs/remotes/"+landMain+"^0"))
	resolved, err := repo.rebase(testCtx)
	must(t, "the rebase over the files", err)
	slices.Sort(resolved)
	return repo, resolved
}

// selfTimeRow is a row of the table of the self compile times, as gate selftime writes it.
func selfTimeRow(host, date, commit string, c2 int) string {
	return fmt.Sprintf("| %s | %s | note %s | 190000 | 1000 | 1500 | %d | 4000000 | 500.0 | — | %s |  | — |", date, commit, commit, c2, host)
}

// tableOf is the file of the self compile times with the rows in its table.
func tableOf(rows ...string) string {
	return "# Self compile times\n\n| Date | Commit | Stage | `self/` lines | Seed ms | C1 ms | C2 ms | `.text` bytes | Peak MB | Commit MB | Host | Watch | Cached ms |\n|---|---|---|---:|---:|---:|---:|---:|---:|---:|---|---|---:|\n" +
		strings.Join(rows, "\n") + "\n\nNotes.\n"
}

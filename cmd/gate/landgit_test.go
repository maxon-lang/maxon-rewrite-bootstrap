//go:build realgit

package main

import (
	"errors"
	"fmt"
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
// (realGitTag, focused.go's realGitChange) and in every full gate.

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
	stream := fmt.Sprintf("commit refs/heads/%s\ncommitter tester <tester@example.invalid> %d +0000\ndata %d\n%s\n", branch, time.Now().Unix(), len(message), message)
	if parent != "" {
		stream += "from " + parent + "\n"
	}
	stream += fmt.Sprintf("M 100644 inline %s\ndata %d\n%s\n", name, len(text), text)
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

// The tests that run git: they hold the real commands of landGit to what the fake of the landing's logic assumes of them. The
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
		if err := repo.rebase(testCtx); !errors.As(err, &conflict) || !slices.Equal(conflict.files, []string{baseFile}) {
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
}

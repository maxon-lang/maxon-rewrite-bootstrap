package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// gitTestEnv is what keeps the user's and the system's git configuration out of a test repository, and gives it an author.
var gitTestEnv = []string{
	"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
	"GIT_AUTHOR_NAME=tester", "GIT_AUTHOR_EMAIL=tester@example.invalid",
	"GIT_COMMITTER_NAME=tester", "GIT_COMMITTER_EMAIL=tester@example.invalid",
}

// gitRefusal is what git writes of a push that the server or the lease refuses, the way a push that fails otherwise (a bad
// argument, a repository that is gone) does not.
const gitRefusal = "[rejected]"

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

// The one test that runs git: it holds the real commands of landGit to what the fake of the landing's logic assumes of them,
// on a bare repository and one clone made with the fewest commands, since `go test` logs every file that the test touches
// and checks the log again at each run.
func TestLandGitDoesWhatTheFakeAssumes(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	origin, clone := filepath.Join(root, "origin.git"), filepath.Join(root, "clone")
	setup := landGit{dir: root, env: gitTestEnv}
	// No template directory keeps the sample hooks out of the repository.
	if _, err := setup.run(testCtx, "init", "--quiet", "--bare", "--template=", "--initial-branch=main", origin); err != nil {
		t.Fatal(err)
	}
	if err := fastImport(origin, "main", "The base", "base.txt", "base\n", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := setup.run(testCtx, "clone", "--quiet", "--template=", origin, clone); err != nil {
		t.Fatal(err)
	}
	repo := landGit{dir: clone, env: gitTestEnv}
	must := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	refused := func(what string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), gitRefusal) {
			t.Fatalf("%s: git did not refuse it (%v)", what, err)
		}
	}

	// The lock: the empty lease creates the ref only when it is absent, and a delete by a lease that is not the ref's is refused.
	// Each push is a process that reaches the repository by a second one, so the test makes the few that say it.
	first, err := repo.newLockCommit(testCtx, "machine-1", clockStart, "machine-1 feature")
	must("a lock's commit", err)
	second, err := repo.newLockCommit(testCtx, "machine-2", clockStart.Add(time.Minute), "machine-2 feature")
	must("a second lock's commit", err)
	must("creating the lock", repo.pushLock(testCtx, "", first))
	refused("creating a lock that exists", repo.pushLock(testCtx, "", second))
	if held, err := repo.lockRef(testCtx); err != nil || held != first {
		t.Fatalf("the lock's ref is %q (%v) after the refused create, want %q", held, err, first)
	}
	refused("releasing the lock by a lease that is stale", repo.deleteLock(testCtx, second))
	must("releasing the lock", repo.deleteLock(testCtx, first))

	// Main: a push is refused when main has commits that the tip lacks, as when another landing pushed meanwhile.
	if err := fastImport(origin, "main", "Main gains a file", "other.txt", "other\n", "refs/heads/main^0"); err != nil {
		t.Fatal(err)
	}
	refused("pushing to a main that moved", repo.pushMain(testCtx))
}

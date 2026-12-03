package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// landRepo is the git that a landing and its lock use, at the level their logic needs and no further: landGit is the real one,
// which runs git in a checkout, and the tests of the logic give a fake in memory, so that they start no process. The one test
// that runs git (landgit_test.go) holds the real commands to what the fake assumes of them.
type landRepo interface {
	// currentBranch is the checked out branch, "" when HEAD is detached.
	currentBranch(ctx context.Context) (string, error)
	// trackedChanges lists the tracked files that differ from their commit, "" when there are none.
	trackedChanges(ctx context.Context) (string, error)
	// tip is the abbreviated hash and the subject of HEAD.
	tip(ctx context.Context) (abbrev, subject string, err error)
	// commitsAheadOfMain counts the commits of HEAD that origin/main lacks.
	commitsAheadOfMain(ctx context.Context) (int, error)
	// mergeBase is the commit that HEAD and origin/main share last.
	mergeBase(ctx context.Context) (string, error)
	// mainInHead tells whether origin/main is part of the history of HEAD.
	mainInHead(ctx context.Context) (bool, error)
	// changedPaths lists the files that differ between the commit base and landHead or landMain, which descend from it.
	changedPaths(ctx context.Context, base, to string) ([]string, error)
	// squash makes the commits since base one commit, whose message is the file's.
	squash(ctx context.Context, base, messageFile string) error
	// rebase rebases HEAD onto origin/main, and lists the files whose conflicts it resolved by tool (resolutionOf). A rebase that
	// conflicts in any other file is aborted, leaves HEAD as it was and gives a *rebaseConflict.
	rebase(ctx context.Context) (resolved []string, err error)
	// commitRegenerated adds what the regeneration wrote to the tip's own commit: the tracked files that differ from it, and the
	// files that the regeneration of specs/ made new. It makes no commit when nothing differs.
	commitRegenerated(ctx context.Context) error
	// commitSelfTimes commits the table of the self compile times, which differs from the tip, as a commit of its own with the message.
	commitSelfTimes(ctx context.Context, message string) error

	// fetchMain updates origin/main from origin.
	fetchMain(ctx context.Context) error
	// pushMain pushes HEAD to main of origin, which only a fast-forward changes.
	pushMain(ctx context.Context) error

	// lockRef is the commit that the lock's ref on origin points at, "" when there is none.
	lockRef(ctx context.Context) (string, error)
	// fetchLock reads the commit that the lock's ref points at now.
	fetchLock(ctx context.Context) (lockHolder, error)
	// newLockCommit makes a commit on main's tree with the message, dated at, without touching the checkout.
	newLockCommit(ctx context.Context, who string, at time.Time, message string) (string, error)
	// pushLock sets the lock's ref on origin to sha if it points at lease, and when lease is "" only if the ref is absent.
	pushLock(ctx context.Context, lease, sha string) error
	// deleteLock deletes the lock's ref on origin if it points at lease.
	deleteLock(ctx context.Context, lease string) error
}

const (
	// landHead is the checkout's tip, as a revision.
	landHead = "HEAD"
	// lockTrackingRef is where the lock's commit is fetched to.
	lockTrackingRef = "refs/remotes/" + landRemote + "/land-lock"
)

const (
	// realGitTag builds the test that runs git (landgit_test.go), which realGitStep of the gate runs, and realGitTests selects it.
	realGitTag   = "realgit"
	realGitTests = "^TestLandGit"
	realGitStep  = "real git tests"
)

// rebaseConflict is a rebase that stopped on files that the two sides changed, and was aborted.
type rebaseConflict struct{ files []string }

func (c *rebaseConflict) Error() string {
	return "the rebase conflicts in " + strings.Join(c.files, ", ")
}

// gitProgram is where git is, found once. A command named by its bare name is looked up on every start: on Windows that is a
// stat of each directory of PATH for each extension of PATHEXT, and `go test` writes each of them to the test's log and
// resolves its path again when it checks the log against the cache, which made the Go tests' step wait a minute for the
// hundreds of git commands of the landing's tests.
var gitProgram = sync.OnceValue(func() string {
	if path, err := exec.LookPath(gitCommand); err == nil {
		return path
	}
	return gitCommand
})

// gitCommand is git's name, which every command of the gate that runs git is given by (run, output and quiet resolve it once).
const gitCommand = "git"

// resolved is the program to start for a command named name: git is found once for the whole process, and any other name is
// left to the start.
func resolved(name string) string {
	if name == gitCommand {
		return gitProgram()
	}
	return name
}

// landGit runs git in a checkout, from which the landing's commands read their answers.
type landGit struct {
	dir string
	env []string
}

// with is the same checkout with more variables in the environment of its commands.
func (g landGit) with(env ...string) landGit {
	return landGit{g.dir, append(append([]string(nil), g.env...), env...)}
}

// run runs git and gives what it wrote to its standard output, without the line ends around it. A failure says what git
// wrote to its standard error.
func (g landGit) run(ctx context.Context, args ...string) (string, error) {
	out, err := g.runRaw(ctx, args...)
	return strings.TrimSpace(out), err
}

// runRaw is run with what git wrote to its standard output as it is, which a file's text needs.
func (g landGit) runRaw(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, landGitTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, gitProgram(), args...)
	cmd.Dir = g.dir
	// A credential prompt would wait on a terminal that no agent has.
	cmd.Env = append(append(os.Environ(), "GIT_TERMINAL_PROMPT=0"), g.env...)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

func (g landGit) currentBranch(ctx context.Context) (string, error) {
	return g.run(ctx, "branch", "--show-current")
}

// trackedChanges is git's porcelain status as it is but for the last line end: the first line starts with the status column
// that a worktree-only change leaves a space in, which porcelainPaths counts.
func (g landGit) trackedChanges(ctx context.Context) (string, error) {
	out, err := g.runRaw(ctx, "status", "--porcelain", "--untracked-files=no")
	return strings.TrimRight(out, "\r\n"), err
}

func (g landGit) tip(ctx context.Context) (abbrev, subject string, err error) {
	out, err := g.run(ctx, "log", "-1", "--abbrev="+tipAbbrev, "--format=%h%n%s")
	abbrev, subject, _ = strings.Cut(out, "\n")
	return abbrev, subject, err
}

func (g landGit) commitsAheadOfMain(ctx context.Context) (int, error) {
	count, err := g.run(ctx, "rev-list", "--count", landMain+".."+landHead)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(count)
}

func (g landGit) mergeBase(ctx context.Context) (string, error) {
	return g.run(ctx, "merge-base", landMain, landHead)
}

func (g landGit) mainInHead(ctx context.Context) (bool, error) {
	_, err := g.run(ctx, "merge-base", "--is-ancestor", landMain, landHead)
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	return err == nil, err
}

func (g landGit) changedPaths(ctx context.Context, base, to string) ([]string, error) {
	out, err := g.run(ctx, "diff", "--name-only", "--no-renames", base, to)
	return strings.Fields(out), err
}

func (g landGit) squash(ctx context.Context, base, messageFile string) error {
	if _, err := g.run(ctx, "reset", "--soft", base); err != nil {
		return err
	}
	if _, err := g.run(ctx, "commit", "--quiet", "--file="+messageFile); err != nil {
		return fmt.Errorf("the branch's commits are still ORIG_HEAD: %w", err)
	}
	return nil
}

// The stages of a file that a rebase could not merge, in the index: the common ancestor's, main's (the side the rebase is onto)
// and the replayed commit's.
const (
	baseStage    = 1
	mainStage    = 2
	landingStage = 3
)

// rebase rebases onto main. Where it stops on files that a tool merges (resolutionOf) it resolves them, continues, and lists
// them; where it stops on any other file it is aborted and names every file that conflicted.
func (g landGit) rebase(ctx context.Context) ([]string, error) {
	_, err := g.run(ctx, "rebase", "--quiet", landMain)
	var resolved []string
	for err != nil {
		cleanup := context.WithoutCancel(ctx)
		conflicts, _ := g.run(cleanup, "diff", "--name-only", "--diff-filter=U")
		files := strings.Fields(conflicts)
		mechanical := len(files) > 0 && !slices.ContainsFunc(files, func(p string) bool { return resolutionOf(p) == resolveByHand })
		if mechanical {
			var resolveErr error
			if mechanical, resolveErr = g.resolveConflicts(ctx, files); resolveErr != nil {
				g.run(cleanup, "rebase", "--abort")
				return nil, fmt.Errorf("the conflicts in %s could not be resolved: %w", strings.Join(files, ", "), resolveErr)
			}
		}
		if !mechanical {
			g.run(cleanup, "rebase", "--abort")
			if len(files) == 0 {
				return nil, err
			}
			return nil, &rebaseConflict{files}
		}
		resolved = append(resolved, files...)
		// The commit's message is kept as it is.
		_, err = g.with("GIT_EDITOR=true").run(ctx, "rebase", "--continue")
	}
	return resolved, nil
}

// resolveConflicts resolves each file and stages it, and tells whether it could: a file that one side deleted has no rows to
// unite.
func (g landGit) resolveConflicts(ctx context.Context, files []string) (bool, error) {
	for _, path := range files {
		if ok, err := g.resolveConflict(ctx, path); !ok || err != nil {
			return false, err
		}
	}
	return true, nil
}

func (g landGit) resolveConflict(ctx context.Context, path string) (bool, error) {
	resolution := resolutionOf(path)
	if resolution == resolveRegenerate {
		// Main's copy stays for the regeneration to overwrite, and a file that main deleted goes, to be made again if it is to exist.
		if _, err := g.run(ctx, "checkout", "--ours", "--", path); err != nil {
			_, err = g.run(ctx, "rm", "--quiet", "--force", "--", path)
			return err == nil, err
		}
		_, err := g.run(ctx, "add", "--", path)
		return err == nil, err
	}
	listed, err := g.run(ctx, "ls-files", "--unmerged", "--", path)
	if err != nil {
		return false, err
	}
	present := map[int]bool{}
	for line := range strings.SplitSeq(listed, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		stage, err := strconv.Atoi(fields[2])
		if err != nil {
			return false, err
		}
		present[stage] = true
	}
	if !present[mainStage] || !present[landingStage] {
		return false, nil
	}
	var texts [landingStage + 1]string
	for _, stage := range []int{baseStage, mainStage, landingStage} {
		// A file that both sides added has no common ancestor.
		if !present[stage] {
			continue
		}
		if texts[stage], err = g.runRaw(ctx, "show", ":"+strconv.Itoa(stage)+":"+path); err != nil {
			return false, err
		}
	}
	merged := ""
	switch resolution {
	case resolveRowsSorted:
		merged, err = passedRowsUnion(texts[baseStage], texts[mainStage], texts[landingStage])
	case resolveSelfTimes:
		merged, err = unionSelfTimeRows(texts[baseStage], texts[mainStage], texts[landingStage])
	default:
		merged = unionRows(texts[baseStage], texts[mainStage], texts[landingStage])
	}
	if err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	if err := os.WriteFile(filepath.Join(g.dir, filepath.FromSlash(path)), []byte(merged), resolvedFileMode); err != nil {
		return false, err
	}
	_, err = g.run(ctx, "add", "--", path)
	return err == nil, err
}

// resolvedFileMode is the mode of a file that a resolved conflict is written to, which git keeps as the index has it.
const resolvedFileMode = 0o644

func (g landGit) commitRegenerated(ctx context.Context) error {
	// specs/ is the regeneration's whole, so the files it made new belong to the landing too.
	if _, err := g.run(ctx, "add", "--all", "--", specsDir); err != nil {
		return err
	}
	changed, err := g.trackedChanges(ctx)
	if err != nil || changed == "" {
		return err
	}
	_, err = g.run(ctx, "commit", "--quiet", "--all", "--amend", "--no-edit")
	return err
}

func (g landGit) commitSelfTimes(ctx context.Context, message string) error {
	if _, err := g.run(ctx, "add", "--", selfTimesPath); err != nil {
		return err
	}
	_, err := g.run(ctx, "commit", "--quiet", "--message="+message, "--", selfTimesPath)
	return err
}

func (g landGit) fetchMain(ctx context.Context) error {
	_, err := g.run(ctx, "fetch", "--quiet", landRemote, "main")
	return err
}

func (g landGit) pushMain(ctx context.Context) error {
	_, err := g.run(ctx, "push", "--quiet", landRemote, landHead+":main")
	return err
}

func (g landGit) lockRef(ctx context.Context) (string, error) {
	listed, err := g.run(ctx, "ls-remote", landRemote, landLockRef)
	sha, _, _ := strings.Cut(listed, "\t")
	return sha, err
}

func (g landGit) fetchLock(ctx context.Context) (lockHolder, error) {
	if _, err := g.run(ctx, "fetch", "--quiet", landRemote, "+"+landLockRef+":"+lockTrackingRef); err != nil {
		return lockHolder{}, err
	}
	sha, err := g.run(ctx, "rev-parse", lockTrackingRef)
	if err != nil {
		return lockHolder{}, err
	}
	fields, err := g.run(ctx, "log", "-1", "--format=%ct%n%s", sha)
	if err != nil {
		return lockHolder{}, err
	}
	seconds, text, _ := strings.Cut(fields, "\n")
	unix, err := strconv.ParseInt(seconds, 10, 64)
	if err != nil {
		return lockHolder{}, fmt.Errorf("the lock's commit %s has no time: %w", sha, err)
	}
	return lockHolder{sha, text, time.Unix(unix, 0)}, nil
}

func (g landGit) newLockCommit(ctx context.Context, who string, at time.Time, message string) (string, error) {
	stamp := at.UTC().Format(time.RFC3339)
	g = g.with("GIT_AUTHOR_NAME="+who, "GIT_AUTHOR_EMAIL="+lockCommitEmail, "GIT_AUTHOR_DATE="+stamp,
		"GIT_COMMITTER_NAME="+who, "GIT_COMMITTER_EMAIL="+lockCommitEmail, "GIT_COMMITTER_DATE="+stamp)
	return g.run(ctx, "commit-tree", landMain+"^{tree}", "-p", landMain, "-m", message)
}

// pushLock and deleteLock push with a lease, which the server decides, so that two landings never both succeed.
func (g landGit) pushLock(ctx context.Context, lease, sha string) error {
	return g.pushLockRef(ctx, lease, sha+":"+landLockRef)
}

func (g landGit) deleteLock(ctx context.Context, lease string) error {
	return g.pushLockRef(ctx, lease, ":"+landLockRef)
}

// pushLockRef pushes to the lock's ref with a lease: an empty one is "only if the ref is absent", a sha is "only if it still is
// that".
func (g landGit) pushLockRef(ctx context.Context, lease, refspec string) error {
	_, err := g.run(ctx, "push", "--quiet", "--force-with-lease="+landLockRef+":"+lease, landRemote, refspec)
	return err
}

// passedRowsUnion merges the two sides of specs/passed.txt that both changed from base: every test that either side added, none
// that a side deleted, and for a test both sides hold the union of their scopes, sorted by test (gate passedrows union,
// gate/passedrows), by gate/ as this run built it. The real git tests give it the gate/ they built.
var passedRowsUnion = func(base, ours, theirs string) (string, error) {
	gate, err := gateProgram()
	if err != nil {
		return "", err
	}
	return unionBy(gate, []string{passedRowsCommand, "union"}, base, ours, theirs)
}

// unionBy merges the three sides with the command of the build of gate/ at gate, which reads them from files and writes the merge to
// the last.
func unionBy(gate string, command []string, base, ours, theirs string) (string, error) {
	dir, err := os.MkdirTemp("", "minimaxon-passed-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	args := slices.Clone(command)
	for i, text := range []string{base, ours, theirs} {
		path := filepath.Join(dir, strconv.Itoa(i))
		if err := os.WriteFile(path, []byte(text), resolvedFileMode); err != nil {
			return "", err
		}
		args = append(args, path)
	}
	merged := filepath.Join(dir, "merged")
	if out, err := output(nil, "", gate, append(args, merged)...); err != nil {
		return "", fmt.Errorf("%s%w", out, err)
	}
	text, err := os.ReadFile(merged)
	return string(text), err
}

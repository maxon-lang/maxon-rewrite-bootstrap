package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"minimaxon/internal/heavylock"
)

// `gate land` (README "Tests", .claude/skills/land) is the landing of a branch on main for agents on several machines that push
// there: the focused gate on the branch as it is, then the landing lock (landlock.go), a rebase onto origin/main, as much of
// the gate again as what main gained meanwhile calls for (landtier.go), and a fast-forward push. A failing step releases the
// lock and ends the command with the step named, and nothing is pushed after it.

const landCommand = "land"

// tipAbbrev is how many digits of a commit the landing's lines give.
const tipAbbrev = "8"

// landOptions are the arguments of `gate land`.
type landOptions struct {
	// who is the name the lock carries: the machine's, unless --who says otherwise.
	who string
	// wait is how long the landing waits for the lock.
	wait time.Duration
	// gated says that the focused gate has just run on this tip, so that the landing does not run it before the lock.
	gated bool
	// squash makes the branch's commits since its merge base with origin/main one commit, with the message of messageFile.
	squash      bool
	messageFile string
	// dryRun does everything but the push to main, the lock included.
	dryRun                  bool
	maxonSpecs, maxonStdlib string
}

const (
	whoFlag         = "--who="
	waitFlag        = "--wait="
	gatedFlag       = "--gated"
	squashFlag      = "--squash"
	messageFileFlag = "--message-file="
	dryRunFlag      = "--dry-run"
)

// landUsage is the line that a refused argument names the arguments by.
const landUsage = whoFlag + "<name> " + waitFlag + "<duration> " + gatedFlag + " " + squashFlag + " " + messageFileFlag + "<path> " + dryRunFlag + " " +
	maxonSpecsFlag + "<dir> " + maxonStdlibFlag + "<dir>"

// launchDir is the directory the gate was started in, which a path in its arguments is relative to: the gate itself runs in the
// repository's root.
var launchDir string

// fromLaunchDir is a path of the arguments as an absolute one.
func fromLaunchDir(path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(launchDir, path)
}

// parseLand reads the arguments of `gate land`.
func parseLand(args []string) (landOptions, error) {
	host, err := os.Hostname()
	if err != nil {
		return landOptions{}, fmt.Errorf("land: the machine has no name (%w): name the one that the lock carries with %s<name>", err, whoFlag)
	}
	o := landOptions{who: host, wait: landLockWait, maxonSpecs: os.Getenv(maxonSpecsEnv), maxonStdlib: os.Getenv(maxonStdlibVariable)}
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, whoFlag):
			o.who = strings.TrimPrefix(a, whoFlag)
		case strings.HasPrefix(a, waitFlag):
			if o.wait, err = time.ParseDuration(strings.TrimPrefix(a, waitFlag)); err != nil {
				return o, fmt.Errorf("land: %s: %w", a, err)
			}
		case a == gatedFlag:
			o.gated = true
		case a == squashFlag:
			o.squash = true
		case strings.HasPrefix(a, messageFileFlag):
			o.messageFile = fromLaunchDir(strings.TrimPrefix(a, messageFileFlag))
		case a == dryRunFlag:
			o.dryRun = true
		case strings.HasPrefix(a, maxonSpecsFlag):
			o.maxonSpecs = fromLaunchDir(strings.TrimPrefix(a, maxonSpecsFlag))
		case strings.HasPrefix(a, maxonStdlibFlag):
			o.maxonStdlib = fromLaunchDir(strings.TrimPrefix(a, maxonStdlibFlag))
		default:
			return o, fmt.Errorf("land: no argument %q: it takes %s", a, landUsage)
		}
	}
	switch {
	case o.who == "" || strings.ContainsAny(o.who, " \t\r\n"):
		return o, fmt.Errorf("land: %q is no name for the lock, which reads its message by the spaces in it: name it with %s<name>", o.who, whoFlag)
	case o.squash != (o.messageFile != ""):
		return o, fmt.Errorf("land: %s and %s go together: the one commit that the branch is squashed to needs its message", squashFlag, messageFileFlag)
	}
	return o, nil
}

// landLocker is the lock as a landing uses it.
type landLocker interface {
	acquire(ctx context.Context) error
	stillHeld(ctx context.Context) error
	release(ctx context.Context) error
}

// landing is one landing, with the steps of the gate it runs given by the caller so that a test runs no compiler.
type landing struct {
	git  landGit
	out  io.Writer
	opts landOptions
	now  func() time.Time
	// timing is the lock's.
	timing lockTiming
	// focused runs the full focused gate on the checkout, and tiered what a tier below it runs.
	focused func() error
	tiered  func(landTier) error
	// gateTimes says how long the steps run so far took, for the line that reports the landing.
	gateTimes func() string
	// pushTip is nil for a landing, which pushes to origin; a test gives the push that origin refuses because main moved, to
	// try the retry without a second session.
	pushTip func(ctx context.Context) error

	branch string
	// tier is the highest tier that a rebase called for.
	tier landTier
}

func (l *landing) say(format string, args ...any) { fmt.Fprintf(l.out, format+"\n", args...) }

// land is `gate land`.
func land(h host, args []string) error {
	o, err := parseLand(args)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	focusedArgs := []string{focusedFlag}
	if o.maxonSpecs != "" {
		focusedArgs = append(focusedArgs, maxonSpecsFlag+o.maxonSpecs)
	}
	if o.maxonStdlib != "" {
		focusedArgs = append(focusedArgs, maxonStdlibFlag+o.maxonStdlib)
	}
	l := &landing{
		git:       landGit{},
		out:       os.Stdout,
		opts:      o,
		now:       time.Now,
		timing:    landTiming,
		focused:   func() error { return withMachine(func() error { return focusedGate(h, focusedArgs) }) },
		gateTimes: gateTimesSummary,
	}
	l.tiered = func(t landTier) error {
		return withMachine(func() error {
			return runLandTier(h, t, focusedOptions{maxonSpecs: o.maxonSpecs, maxonStdlib: o.maxonStdlib})
		})
	}
	return l.run(ctx)
}

// withMachine runs a step of the gate under the machine's lock of the heavy commands, which a landing holds only while it
// runs one: waiting for the landing lock takes no core.
func withMachine(run func() error) error {
	release, err := heavylock.Hold()
	if err != nil {
		return err
	}
	defer release()
	cleanBin(binDirName, binKeeps(landCommand, nil)...)
	return run()
}

// runLandTier runs the steps of a tier below the full gate.
func runLandTier(h host, tier landTier, o focusedOptions) error {
	h = h.ownTargetOnly()
	pinHashSeed()
	if o.maxonStdlib != "" {
		// The step is the full gate's, which reads the directory from the environment.
		if err := os.Setenv(maxonStdlibVariable, o.maxonStdlib); err != nil {
			return err
		}
	}
	steps, err := tierSteps(focusedCandidates(h, o), tier)
	if err != nil {
		return err
	}
	return runSteps(steps)
}

// gateTimesSummary is the total of the steps run and the two slowest, as the line of a landing gives them.
func gateTimesSummary() string {
	if len(stepTimes) == 0 {
		return "run before the landing, not repeated"
	}
	var total time.Duration
	for _, s := range stepTimes {
		total += s.elapsed
	}
	return fmt.Sprintf("%.1f min, slowest %s", total.Minutes(), strings.Join(slowestSteps(2), " and "))
}

// run lands the branch, and gives why it did not.
func (l *landing) run(ctx context.Context) error {
	if err := l.requireClean(ctx, "the checkout"); err != nil {
		return err
	}
	branch, err := l.git.run(ctx, "branch", "--show-current")
	if err != nil {
		return err
	}
	if l.branch = branch; l.branch == "" {
		l.branch = "detached"
	}
	if err := l.fetchMain(ctx); err != nil {
		return err
	}
	if l.opts.squash {
		if err := l.squash(ctx); err != nil {
			return err
		}
	}
	tip, err := l.git.run(ctx, "log", "-1", "--abbrev="+tipAbbrev, "--format=%h%n%s")
	if err != nil {
		return err
	}
	gatedTip, subject, _ := strings.Cut(tip, "\n")
	if err := l.requireAhead(ctx); err != nil {
		return err
	}
	if l.opts.gated {
		l.say("The focused gate is not run again: %s, the tip, was gated by the caller", gatedTip)
	} else {
		l.say("Running the focused gate on %s, as it is, without the lock", gatedTip)
		if err := l.focused(); err != nil {
			return fmt.Errorf("landing stopped at the focused gate on the branch: %w", err)
		}
		if err := l.requireClean(ctx, "the focused gate"); err != nil {
			return err
		}
	}
	k := &landLock{git: l.git, who: l.opts.who, branch: l.branch, timing: l.timing, now: l.now, out: l.out}
	k.timing.wait = l.opts.wait
	switch err := k.acquire(ctx); {
	case err == nil:
		l.say("Landing: %s (%s) holds %s on %s as %s", subject, l.branch, landLockRef, landRemote, l.opts.who)
	case errors.Is(err, errLockRefused):
		l.say("Landing WITHOUT the lock: %v\nanother landing may push meanwhile: a push that main refuses is rebased and tried once more", err)
	default:
		return fmt.Errorf("landing stopped at taking the lock: %w", err)
	}
	// An interrupted landing lets the lock go too.
	defer func() {
		letGo, cancel := context.WithTimeout(context.WithoutCancel(ctx), landGitTimeout)
		defer cancel()
		if err := k.release(letGo); err != nil {
			l.say("%v", err)
		}
	}()
	return l.rebaseAndPush(ctx, k, subject)
}

// rebaseAndPush is the part of a landing that holds the lock: the rebase onto main, the checks that what main gained calls for,
// and the push, once more when main moved.
func (l *landing) rebaseAndPush(ctx context.Context, k landLocker, subject string) error {
	// The push that main refuses fetches it, which the next round does not do again.
	fetched := false
	for attempt := 1; ; attempt++ {
		tier, err := l.rebaseAndCheck(ctx, fetched)
		if err != nil {
			return err
		}
		l.tier = max(l.tier, tier)
		if err := k.stillHeld(ctx); err != nil {
			return fmt.Errorf("landing stopped before the push: %w", err)
		}
		if l.opts.dryRun {
			l.say("Dry run: %s would be pushed to main now; nothing was pushed", subject)
			return nil
		}
		moved, err := l.pushMain(ctx)
		switch {
		case err == nil:
			sha, err := l.git.run(ctx, "rev-parse", "--short="+tipAbbrev, "HEAD")
			if err != nil {
				return err
			}
			l.say("Landed: %s at %s (gate %s; tier %s)", subject, sha, l.gateTimes(), l.tier)
			return nil
		case moved && attempt == 1:
			l.say("Main moved before the push (%v): rebasing once more", err)
			fetched = true
		case moved:
			return fmt.Errorf("landing stopped at the push: main moved again after the retry: %w", err)
		default:
			return fmt.Errorf("landing stopped at the push: %w", err)
		}
	}
}

// requireClean fails when the checkout has a tracked file that differs from its commit, which a rebase would refuse and a
// landing would leave out: a step of the gate that writes a file (the regeneration of specs/) leaves it for the landing to commit.
func (l *landing) requireClean(ctx context.Context, after string) error {
	changed, err := l.git.run(ctx, "status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return err
	}
	if changed != "" {
		return fmt.Errorf("landing stopped: %s left tracked files that differ from the commit: commit them if they belong to the landing, or restore them, and land again:\n%s", after, changed)
	}
	return nil
}

func (l *landing) fetchMain(ctx context.Context) error {
	_, err := l.git.run(ctx, "fetch", "--quiet", landRemote, "main")
	return err
}

// requireAhead fails when the branch has nothing that main lacks.
func (l *landing) requireAhead(ctx context.Context) error {
	ahead, err := l.git.run(ctx, "rev-list", "--count", landMain+"..HEAD")
	if err != nil {
		return err
	}
	if ahead == "0" {
		return fmt.Errorf("landing stopped: the branch has no commit that %s lacks", landMain)
	}
	return nil
}

// squash makes the commits of the branch since its merge base with main one commit with the message of the file.
func (l *landing) squash(ctx context.Context) error {
	if err := l.requireAhead(ctx); err != nil {
		return err
	}
	base, err := l.git.run(ctx, "merge-base", landMain, "HEAD")
	if err != nil {
		return err
	}
	if _, err := l.git.run(ctx, "reset", "--soft", base); err != nil {
		return err
	}
	if _, err := l.git.run(ctx, "commit", "--quiet", "--file="+l.opts.messageFile); err != nil {
		return fmt.Errorf("landing stopped at squashing the branch, whose commits are still ORIG_HEAD: %w", err)
	}
	l.say("Squashed the branch's commits since %s into one", shortRev(base))
	return nil
}

// paths are the files that differ between two revisions.
func (l *landing) paths(ctx context.Context, from, to string) ([]string, error) {
	out, err := l.git.run(ctx, "diff", "--name-only", "--no-renames", from, to)
	return strings.Fields(out), err
}

// rebaseAndCheck rebases the branch onto main as it is now and repeats the part of the gate that what main gained calls for,
// and says which tier that was.
func (l *landing) rebaseAndCheck(ctx context.Context, fetched bool) (landTier, error) {
	if !fetched {
		if err := l.fetchMain(ctx); err != nil {
			return tierNone, fmt.Errorf("landing stopped at fetching main: %w", err)
		}
	}
	upToDate, err := l.isAncestor(ctx, landMain, "HEAD")
	if err != nil {
		return tierNone, err
	}
	if upToDate {
		l.say("Main has not moved since the tip was gated: no rebase, tier %s", tierNone)
		return tierNone, nil
	}
	base, err := l.git.run(ctx, "merge-base", landMain, "HEAD")
	if err != nil {
		return tierNone, err
	}
	own, err := l.paths(ctx, base, "HEAD")
	if err != nil {
		return tierNone, err
	}
	over, err := l.paths(ctx, base, landMain)
	if err != nil {
		return tierNone, err
	}
	if err := l.rebase(ctx); err != nil {
		return tierNone, err
	}
	tier, why := classifyLanding(own, over)
	l.say("Rebased onto %s, over %d changed files of main; tier %s: %s", landMain, len(over), tier, why)
	if tier == tierFull {
		err = l.focused()
	} else {
		err = l.tiered(tier)
	}
	if err != nil {
		return tier, fmt.Errorf("landing stopped at the tier %s checks of the rebased tip: %w", tier, err)
	}
	return tier, l.requireClean(ctx, "the tier "+tier.String()+" checks")
}

// rebase rebases the branch onto main, and leaves it as it was when that conflicts.
func (l *landing) rebase(ctx context.Context) error {
	_, err := l.git.run(ctx, "rebase", "--quiet", landMain)
	if err == nil {
		return nil
	}
	cleanup := context.WithoutCancel(ctx)
	conflicts, _ := l.git.run(cleanup, "diff", "--name-only", "--diff-filter=U")
	l.git.run(cleanup, "rebase", "--abort")
	if conflicts == "" {
		return fmt.Errorf("landing stopped at the rebase onto %s, which is aborted: %w", landMain, err)
	}
	return fmt.Errorf("landing stopped at the rebase onto %s, which conflicts in %s and is aborted: rebase the branch yourself, resolve them, gate it and land again", landMain, strings.Join(strings.Fields(conflicts), ", "))
}

// pushMain pushes the tip to main, which only a fast-forward can change. It tells whether a refusal is for main having moved.
func (l *landing) pushMain(ctx context.Context) (moved bool, err error) {
	if l.pushTip != nil {
		err = l.pushTip(ctx)
	} else {
		_, err = l.git.run(ctx, "push", "--quiet", landRemote, "HEAD:main")
	}
	if err == nil {
		return false, nil
	}
	if fetchErr := l.fetchMain(ctx); fetchErr != nil {
		return false, errors.Join(err, fetchErr)
	}
	contains, ancestorErr := l.isAncestor(ctx, landMain, "HEAD")
	return ancestorErr == nil && !contains, err
}

// isAncestor is whether the revision a is part of the history of b.
func (l *landing) isAncestor(ctx context.Context, a, b string) (bool, error) {
	_, err := l.git.run(ctx, "merge-base", "--is-ancestor", a, b)
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	return err == nil, err
}

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"minimaxon/internal/heavylock"
)

// `gate land` (README "Tests", .claude/skills/land) is the landing of a branch on main for agents on several machines that push
// there: the focused gate on the branch as it is, then rounds. A round rebases onto origin/main and repeats as much of the gate
// as what main gained meanwhile calls for (landtier.go) without the landing lock (landlock.go), then takes the lock, and pushes
// fast-forward when main is where the round rebased onto. Where main moved meanwhile, a change that calls for no more than tier i
// is checked under the lock and pushed, and a bigger one ends the round, which the next one repeats against the new main; the
// last round takes the lock first and holds it through its checks, so that a landing always finishes. A failing step releases
// the lock and ends the command with the step named, and nothing is pushed after it.

const landCommand = "land"

// tipAbbrev is how many digits of a commit the landing's lines give.
const tipAbbrev = "8"

// landRounds is how many rounds a landing makes unless --rounds says otherwise: two that check without the lock, and the last,
// which holds it. A round after a passed recheck classifies only what main gained since (landing.checked), so that the last one
// rarely has more than a tier below the full gate to run under the lock.
const landRounds = 3

// lockedTier is the highest tier that a round which does not hold the lock through its checks runs under the lock, after main
// moved again: the Go tests are about all that it may cost the landings that wait.
const lockedTier = tierLibrary

// landOptions are the arguments of `gate land`.
type landOptions struct {
	// who is the name the lock carries: the machine's, unless --who says otherwise.
	who string
	// wait is how long the landing waits for the lock.
	wait time.Duration
	// rounds is how many rounds the landing makes at most; the last holds the lock through its checks.
	rounds int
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
	roundsFlag      = "--rounds="
	gatedFlag       = "--gated"
	squashFlag      = "--squash"
	messageFileFlag = "--message-file="
	dryRunFlag      = "--dry-run"
)

// landUsage is the line that a refused argument names the arguments by.
const landUsage = whoFlag + "<name> " + waitFlag + "<duration> " + roundsFlag + "<n> " + gatedFlag + " " + squashFlag + " " + messageFileFlag + "<path> " + dryRunFlag + " " +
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
	o := landOptions{who: host, wait: landLockWait, rounds: landRounds, maxonSpecs: os.Getenv(maxonSpecsEnv), maxonStdlib: os.Getenv(maxonStdlibVariable)}
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, whoFlag):
			o.who = strings.TrimPrefix(a, whoFlag)
		case strings.HasPrefix(a, waitFlag):
			if o.wait, err = time.ParseDuration(strings.TrimPrefix(a, waitFlag)); err != nil {
				return o, fmt.Errorf("land: %s: %w", a, err)
			}
		case strings.HasPrefix(a, roundsFlag):
			if o.rounds, err = strconv.Atoi(strings.TrimPrefix(a, roundsFlag)); err != nil || o.rounds < 1 {
				return o, fmt.Errorf("land: %s: the rounds are a whole number, 1 or more, of which the last holds the lock through its checks (%v)", a, err)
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
	git  landRepo
	out  io.Writer
	opts landOptions
	now  func() time.Time
	// timing is the lock's.
	timing lockTiming
	// newLock makes the lock of a round, a landLock of the landing's own when nil.
	newLock func() landLocker
	// focused runs the full focused gate on the checkout, tiered what a tier below it runs, and regenerate writes the generated
	// files again, which the tiers that regenerate (and a rebase whose conflicts a tool resolved) do first.
	focused    func() error
	tiered     func(landCheck) error
	regenerate func() error
	// gateTimes says how long the steps run so far took, for the line that reports the landing.
	gateTimes func() string
	// selfTime times the build of self/ after a push that changes the compiler (selftimeland.go), nil to leave it out.
	selfTime *selfTimer

	branch string
	// landed are the files that the commits about to be pushed change, which say whether the push calls for a timing.
	landed []string
	// tier is the highest tier that a rebase called for.
	tier landTier
	// checked is whether a recheck has passed: the checks of its tier ran on the landing's commits rebased onto a main, which is
	// where the merge base of the next one is, so that a round after it classifies the commits that main gained since, not
	// those since the branch's own base (classifyLanding).
	checked bool
	// clock counts the landing's working time and its waits (workclock.go), which every time the landing prints is read from; began
	// is where the landing's work began. A landing that is given no clock reads the time from now.
	clock *workClock
	began workMark
	// holdMachine takes the machine's lock of the heavy commands, heavylock.HoldObserved when nil.
	holdMachine func(waiting func() (ended func())) (release func(), err error)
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
	focusedArgs := append([]string{focusedFlag}, maxonFlags(o.maxonSpecs, o.maxonStdlib)...)

	l := &landing{
		git:       landGit{},
		out:       os.Stdout,
		opts:      o,
		now:       time.Now,
		timing:    landTiming,
		clock:     gateClock,
		gateTimes: gateTimesSummary,
	}
	l.focused = func() error { return l.withMachine(func() error { return focusedGate(focusedArgs) }) }
	l.regenerate = func() error { return l.withMachine(func() error { return regenerateGenerated(h) }) }
	l.tiered = func(check landCheck) error {
		return l.withMachine(func() error {
			return runLandTier(check, o.maxonSpecs, o.maxonStdlib)
		})
	}
	l.selfTime = &selfTimer{
		measure: func(ctx context.Context) (record selfTimeRecord, err error) {
			err = l.withMachine(func() (err error) {
				record, err = measureSelfTime(ctx, h, selfTimeOptions{tree: ".", commit: landHead}, l.out)
				return err
			})
			return record, err
		},
		record: func(record *selfTimeRecord) (selfTimeWatch, error) { return recordSelfTime(selfTimesPath, record) },
	}
	return l.run(ctx)
}

// withMachine runs a step of the gate under the machine's lock of the heavy commands, which a landing holds only while it
// runs one: waiting for the landing lock takes no core.
func (l *landing) withMachine(run func() error) error {
	return l.underMachineLock(func() error {
		cleanBin(binDirName, binKeeps(landCommand, nil)...)
		return run()
	})
}

// underMachineLock holds the machine's lock while it runs, and counts the time spent waiting for it as a wait of the clock.
func (l *landing) underMachineLock(run func() error) error {
	hold := l.holdMachine
	if hold == nil {
		hold = heavylock.HoldObserved
	}
	release, err := hold(l.clock.waiter(waitMachine))
	if err != nil {
		return err
	}
	defer release()
	return run()
}

// runLandTier runs the steps of a tier below the full gate: gate/'s focused gate runs the steps of the tier's names, and the
// regeneration of specs/ among them only when what changed calls for it.
func runLandTier(check landCheck, maxonSpecs, maxonStdlib string) error {
	names, ok := tierStepNames[check.tier]
	if !ok {
		return fmt.Errorf("landing tier %s has no steps of its own", check.tier)
	}
	dir, err := os.MkdirTemp("", "minimaxon-tier-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	changed := filepath.Join(dir, "changed")
	if err := os.WriteFile(changed, []byte(strings.Join(check.changed, "\n")), 0o644); err != nil {
		return err
	}
	return focusedRun(append([]string{focusedFlag, focusedStepsFlag + strings.Join(names, ","), focusedChangedFlag + changed}, maxonFlags(maxonSpecs, maxonStdlib)...))
}

// maxonFlags are the flags that name maxon's specs and stdlib directories to the focused gate, where they are named.
func maxonFlags(maxonSpecs, maxonStdlib string) []string {
	var flags []string
	if maxonSpecs != "" {
		flags = append(flags, maxonSpecsFlag+maxonSpecs)
	}
	if maxonStdlib != "" {
		flags = append(flags, maxonStdlibFlag+maxonStdlib)
	}
	return flags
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
	if l.clock == nil {
		l.clock = newWorkClock(l.now)
	}
	l.began = l.clock.mark()
	if err := l.requireClean(ctx, "the checkout"); err != nil {
		return err
	}
	branch, err := l.git.currentBranch(ctx)
	if err != nil {
		return err
	}
	if l.branch = branch; l.branch == "" {
		l.branch = "detached"
	}
	if err := l.git.fetchMain(ctx); err != nil {
		return err
	}
	if l.opts.squash {
		if err := l.squash(ctx); err != nil {
			return err
		}
	}
	gatedTip, subject, err := l.git.tip(ctx)
	if err != nil {
		return err
	}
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
		// The gate writes the generated files and the regeneration of specs/ again, which go into the tip's commit as they do after a
		// rebase; a tracked file that no generator writes stops the landing.
		if err := l.commitRegenerated(ctx, "the focused gate"); err != nil {
			return err
		}
	}
	return l.inRounds(ctx, subject)
}

// roundResult is how a round ended when it did not fail.
type roundResult int

const (
	// roundAgain: main moved by more than the round could check under the lock, or a push was refused, and the lock is let go.
	roundAgain roundResult = iota
	// roundLanded: the tip is pushed to main.
	roundLanded
	// roundDryRun: everything but the push is done.
	roundDryRun
)

// inRounds is the part of a landing after the gate of the branch: the rounds, at most --rounds of them.
func (l *landing) inRounds(ctx context.Context, subject string) error {
	for n := 1; ; n++ {
		result, err := l.round(ctx, n, subject)
		switch {
		case err != nil:
			return err
		case result == roundLanded:
			// The commits are on main: whatever fails from here on is said on the Landed line, which a landing that is pushed always
			// prints, and never ends the command before it, as a caller would take the landing for one that did not happen.
			sha, _, err := l.git.tip(ctx)
			if err != nil {
				sha = "an unknown commit (" + firstLine(err) + ")"
			}
			l.say("%s", l.landingTime())
			// The timing comes after the push, so that it holds up no landing, and is told on the landing's line.
			selfTime := l.timeSelfBuild(ctx, subject)
			l.say("Landed: %s at %s (gate %s; tier %s%s)", subject, sha, l.gateTimes(), l.tier, selfTime)
			return nil
		case result == roundDryRun:
			return nil
		}
	}
}

// landingTime is the line that says how long the landing took: the time it worked, the waits that were left out of it, and the
// wall time from the start to the push.
func (l *landing) landingTime() string {
	span := l.clock.read(l.began)
	return fmt.Sprintf("Landing time: %s working, %s waiting for this machine's lock, %s waiting for the landing lock, from start to push %s",
		span.working().Round(elapsedResolution), span.waited[waitMachine].Round(elapsedResolution),
		span.waited[waitOrigin].Round(elapsedResolution), span.wall.Round(elapsedResolution))
}

// landRound is what one round did, for the line that reports it.
type landRound struct {
	number, total int
	// tier is the highest tier that a recheck of the round ran.
	tier landTier
	// outside and inside are how long its rechecks took without the lock and under it.
	outside, inside time.Duration
	// held is how long it held the lock. lockless is a round that could not take one (origin refuses it).
	held     time.Duration
	lockless bool
	// ended says how the round ended.
	ended string
}

// elapsedResolution is what the times of a round's line are rounded to.
const elapsedResolution = 100 * time.Millisecond

func (r *landRound) line() string {
	lock := "held " + r.held.Round(elapsedResolution).String()
	if r.lockless {
		lock = "not taken, origin refuses it"
	}
	return fmt.Sprintf("Round %d of %d: tier %s; recheck %s without the lock and %s under it; lock %s; %s", r.number, r.total, r.tier,
		r.outside.Round(elapsedResolution), r.inside.Round(elapsedResolution), lock, r.ended)
}

// round is one round: the checks without the lock, the lock, and the push when main is where the checks left it. The last round
// takes the lock first and holds it through its checks.
func (l *landing) round(ctx context.Context, n int, subject string) (result roundResult, err error) {
	last := n >= l.opts.rounds
	r := &landRound{number: n, total: l.opts.rounds}
	defer func() {
		if err != nil {
			r.ended = "stopped"
		}
		l.say("%s", r.line())
	}()
	if !last {
		if err := l.recheck(ctx, r, false, false, tierFull); err != nil {
			return roundAgain, err
		}
	}
	hold, err := l.takeLock(ctx, subject)
	if err != nil {
		return roundAgain, err
	}
	// An interrupted landing lets the lock go too.
	defer func() { l.release(ctx, hold, r) }()
	if last {
		return l.rebaseAndPush(ctx, hold.k, r, subject)
	}
	return l.pushUnderLock(ctx, hold.k, r, subject)
}

// lockHold is the lock of a round.
type lockHold struct {
	k     landLocker
	since time.Time
	// taken is false when origin refuses to create it.
	taken bool
}

// takeLock takes the landing lock, waiting for its holder.
func (l *landing) takeLock(ctx context.Context, subject string) (*lockHold, error) {
	k := l.lock()
	hold := &lockHold{k: k, since: l.now()}
	err := k.acquire(ctx)
	switch {
	case err == nil:
		hold.taken = true
		hold.since = l.now()
		l.say("Landing: %s (%s) holds %s on %s as %s", subject, l.branch, landLockRef, landRemote, l.opts.who)
	case errors.Is(err, errLockRefused):
		l.say("Landing WITHOUT the lock: %v\nanother landing may push meanwhile: a push that main refuses is rebased and tried once more", err)
	default:
		return nil, fmt.Errorf("landing stopped at taking the lock: %w", err)
	}
	return hold, nil
}

// lock is the lock of a round.
func (l *landing) lock() landLocker {
	if l.newLock != nil {
		return l.newLock()
	}
	return l.ownLock()
}

// ownLock is the landing's own lock, whose wait is counted by the clock as the wait for the landing lock.
func (l *landing) ownLock() *landLock {
	k := &landLock{git: l.git, who: l.opts.who, branch: l.branch, timing: l.timing, now: l.now, out: l.out, waiting: l.clock.waiter(waitOrigin)}
	k.timing.wait = l.opts.wait
	return k
}

// release lets the lock go and notes in the round how long it was held.
func (l *landing) release(ctx context.Context, hold *lockHold, r *landRound) {
	letGo, cancel := context.WithTimeout(context.WithoutCancel(ctx), landGitTimeout)
	defer cancel()
	if err := hold.k.release(letGo); err != nil {
		l.say("%v", err)
	}
	r.lockless = !hold.taken
	if hold.taken {
		r.held = l.now().Sub(hold.since)
	}
}

// recheck rebases onto main and repeats what that calls for, as rebaseAndCheck does, and notes in the round how long it worked,
// under the lock or without it, and the tier.
func (l *landing) recheck(ctx context.Context, r *landRound, underLock, fetched bool, limit landTier) error {
	start := l.clock.mark()
	tier, err := l.rebaseAndCheck(ctx, fetched, limit)
	if took := l.clock.working(start); underLock {
		r.inside += took
	} else {
		r.outside += took
	}
	r.tier = max(r.tier, tier)
	l.tier = max(l.tier, tier)
	return err
}

// pushUnderLock is the part of a round that holds the lock when its checks ran without it: the push when main is where they
// left it. When main moved again, a change that calls for no more than lockedTier is checked under the lock and pushed, and a
// bigger one ends the round. A push that main refuses ends it too.
func (l *landing) pushUnderLock(ctx context.Context, k landLocker, r *landRound, subject string) (roundResult, error) {
	if err := l.git.fetchMain(ctx); err != nil {
		return roundAgain, fmt.Errorf("landing stopped at fetching main: %w", err)
	}
	upToDate, err := l.git.mainInHead(ctx)
	if err != nil {
		return roundAgain, err
	}
	if !upToDate {
		l.say("Main moved while the checks ran without the lock")
		err := l.recheck(ctx, r, true, true, lockedTier)
		var beyond *tierBeyondLimit
		switch {
		case errors.As(err, &beyond):
			l.say("What main gained calls for tier %s (%s), more than the lock is held for: the lock is let go, and the next round checks it without", beyond.tier, beyond.why)
			r.ended = "main moved by a change of tier " + beyond.tier.String() + ", another round"
			return roundAgain, nil
		case err != nil:
			return roundAgain, err
		}
	}
	dry, err := l.readyToPush(ctx, k, subject)
	if err != nil || dry {
		r.ended = "dry run"
		return roundDryRun, err
	}
	moved, err := l.pushMain(ctx)
	switch {
	case err == nil:
		r.ended = "pushed"
		return roundLanded, nil
	case moved:
		l.say("Main moved before the push (%v): the lock is let go, and the next round rebases over it", err)
		r.ended = "main moved before the push, another round"
		return roundAgain, nil
	}
	return roundAgain, fmt.Errorf("landing stopped at the push: %w", err)
}

// rebaseAndPush is the last round's part that holds the lock: the rebase onto main, the checks that what main gained calls for,
// and the push, once more when main moved.
func (l *landing) rebaseAndPush(ctx context.Context, k landLocker, r *landRound, subject string) (roundResult, error) {
	// The push that main refuses fetches it, which the next attempt does not do again.
	fetched := false
	for attempt := 1; ; attempt++ {
		if err := l.recheck(ctx, r, true, fetched, tierFull); err != nil {
			return roundAgain, err
		}
		dry, err := l.readyToPush(ctx, k, subject)
		if err != nil || dry {
			r.ended = "dry run"
			return roundDryRun, err
		}
		moved, err := l.pushMain(ctx)
		switch {
		case err == nil:
			r.ended = "pushed"
			return roundLanded, nil
		case moved && attempt == 1:
			l.say("Main moved before the push (%v): rebasing once more", err)
			fetched = true
		case moved:
			return roundAgain, fmt.Errorf("landing stopped at the push: main moved again after the retry: %w", err)
		default:
			return roundAgain, fmt.Errorf("landing stopped at the push: %w", err)
		}
	}
}

// readyToPush checks that the lock is still the landing's, and tells whether this is a dry run, which ends here.
func (l *landing) readyToPush(ctx context.Context, k landLocker, subject string) (dryRun bool, err error) {
	if err := k.stillHeld(ctx); err != nil {
		return false, fmt.Errorf("landing stopped before the push: %w", err)
	}
	if l.opts.dryRun {
		l.say("Dry run: %s would be pushed to main now; nothing was pushed", subject)
		return true, nil
	}
	base, err := l.git.mergeBase(ctx)
	if err != nil {
		return false, err
	}
	if l.landed, err = l.git.changedPaths(ctx, base, landHead); err != nil {
		return false, err
	}
	return false, nil
}

// requireClean fails when the checkout has a tracked file that differs from its commit, which a rebase would refuse and a
// landing would leave out: a step of the gate that writes a file (the regeneration of specs/) leaves it for the landing to commit.
func (l *landing) requireClean(ctx context.Context, after string) error {
	changed, err := l.git.trackedChanges(ctx)
	if err != nil {
		return err
	}
	if changed != "" {
		return fmt.Errorf("landing stopped: %s left tracked files that differ from the commit: commit them if they belong to the landing, or restore them, and land again:\n%s", after, changed)
	}
	return nil
}

// commitRegenerated puts what the regeneration wrote into the tip's commit: a landing that regenerates changes the files that
// are written again, and any other file that differs is not the landing's to commit.
func (l *landing) commitRegenerated(ctx context.Context, after string) error {
	changed, err := l.git.trackedChanges(ctx)
	if err != nil {
		return err
	}
	paths := porcelainPaths(changed)
	if foreign := slices.DeleteFunc(slices.Clone(paths), regeneratedFile); len(foreign) > 0 {
		return fmt.Errorf("landing stopped: %s left tracked files that differ from the commit and that no generator or regeneration of specs/ writes: commit them if they belong to the landing, or restore them, and land again:\n%s", after, changed)
	}
	if len(paths) > 0 {
		l.say("The files written again that differ from the commit are put into the tip's commit (%d): %s", len(paths), strings.Join(paths, ", "))
	}
	return l.git.commitRegenerated(ctx)
}

// requireAhead fails when the branch has nothing that main lacks.
func (l *landing) requireAhead(ctx context.Context) error {
	ahead, err := l.git.commitsAheadOfMain(ctx)
	if err != nil {
		return err
	}
	if ahead == 0 {
		return fmt.Errorf("landing stopped: the branch has no commit that %s lacks", landMain)
	}
	return nil
}

// squash makes the commits of the branch since its merge base with main one commit with the message of the file.
func (l *landing) squash(ctx context.Context) error {
	if err := l.requireAhead(ctx); err != nil {
		return err
	}
	base, err := l.git.mergeBase(ctx)
	if err != nil {
		return err
	}
	if err := l.git.squash(ctx, base, l.opts.messageFile); err != nil {
		return fmt.Errorf("landing stopped at squashing the branch: %w", err)
	}
	l.say("Squashed the branch's commits since %s into one", shortRev(base))
	return nil
}

// tierBeyondLimit is a rebase that calls for a tier above the one the caller may run, and is left undone.
type tierBeyondLimit struct {
	tier landTier
	why  string
}

func (e *tierBeyondLimit) Error() string {
	return fmt.Sprintf("what main gained calls for tier %s, above the limit: %s", e.tier, e.why)
}

// rebaseAndCheck rebases the branch onto main as it is now and repeats the part of the gate that what main gained calls for,
// and says which tier that was. A tier above the limit is left undone, with a *tierBeyondLimit. The commits that main gained
// are the ones since the branch's merge base with it, which the last rebase made main's tip as it was: after a recheck that
// passed they are the ones since that recheck's main, and classified as such (checked).
func (l *landing) rebaseAndCheck(ctx context.Context, fetched bool, limit landTier) (landTier, error) {
	if !fetched {
		if err := l.git.fetchMain(ctx); err != nil {
			return tierNone, fmt.Errorf("landing stopped at fetching main: %w", err)
		}
	}
	upToDate, err := l.git.mainInHead(ctx)
	if err != nil {
		return tierNone, err
	}
	if upToDate {
		l.say("Main has not moved since the tip was gated: no rebase, tier %s", tierNone)
		return tierNone, nil
	}
	base, err := l.git.mergeBase(ctx)
	if err != nil {
		return tierNone, err
	}
	own, err := l.git.changedPaths(ctx, base, landHead)
	if err != nil {
		return tierNone, err
	}
	over, err := l.git.changedPaths(ctx, base, landMain)
	if err != nil {
		return tierNone, err
	}
	tier, why := classifyLanding(own, over, l.checked)
	if tier > limit {
		return tierNone, &tierBeyondLimit{tier, why}
	}
	resolved, err := l.rebase(ctx)
	if err != nil {
		return tierNone, err
	}
	l.say("Rebased onto %s, over %d changed files of main; tier %s: %s", landMain, len(over), tier, why)
	for _, path := range resolved {
		l.say("The rebase conflicted in %s, resolved by tool: %s", path, resolutionText(path))
	}
	if tier == tierNone {
		// What main gained is no change to anything a gate checks (the rows of the self compile times): what was checked still holds.
		return tier, l.requireClean(ctx, "the rebase")
	}
	regenerates := tier == tierRegenerated || len(resolved) > 0
	if regenerates {
		if err := l.regenerate(); err != nil {
			return tier, fmt.Errorf("landing stopped at writing the generated files again after the rebase: %w", err)
		}
	}
	if tier == tierFull {
		err = l.focused()
	} else {
		err = l.tiered(landCheck{tier: tier, changed: slices.Concat(own, over)})
	}
	if err != nil {
		return tier, fmt.Errorf("landing stopped at the tier %s checks of the rebased tip: %w", tier, err)
	}
	l.checked = true
	// Whatever tier ran, the files that a step wrote again (the full gate's generators and regeneration of specs/ among them) go into
	// the tip, and any other tracked file that differs stops the landing.
	return tier, l.commitRegenerated(ctx, "the tier "+tier.String()+" checks")
}

// resolutionText says how a conflict in the file was resolved.
func resolutionText(path string) string {
	switch resolutionOf(path) {
	case resolveRowsSorted:
		return "the rows of both sides, sorted, with the scopes of a row both hold united"
	case resolveRowsInFileOrder:
		return "the rows of both sides, each where it was"
	case resolveSelfTimes:
		return "the rows of both sides, in the order of the dates of their commits, one for each commit and machine"
	case resolveRegenerate:
		return "written again from the merged inputs"
	case resolveByHand:
		return "by hand"
	}
	panic(fmt.Sprintf("gate: no text for the resolution of %s", path))
}

// rebase rebases the branch onto main, and leaves it as it was when that conflicts in a file that no tool merges. It lists the
// files whose conflicts a tool resolved.
func (l *landing) rebase(ctx context.Context) ([]string, error) {
	resolved, err := l.git.rebase(ctx)
	var conflict *rebaseConflict
	switch {
	case err == nil:
		return resolved, nil
	case errors.As(err, &conflict):
		return nil, fmt.Errorf("landing stopped at the rebase onto %s, which conflicts in %s and is aborted: rebase the branch yourself, resolve them, gate it and land again", landMain, strings.Join(conflict.files, ", "))
	}
	return nil, fmt.Errorf("landing stopped at the rebase onto %s, which is aborted: %w", landMain, err)
}

// pushMain pushes the tip to main, which only a fast-forward can change. It tells whether a refusal is for main having moved.
func (l *landing) pushMain(ctx context.Context) (moved bool, err error) {
	if err = l.git.pushMain(ctx); err == nil {
		return false, nil
	}
	if fetchErr := l.git.fetchMain(ctx); fetchErr != nil {
		return false, errors.Join(err, fetchErr)
	}
	contains, ancestorErr := l.git.mainInHead(ctx)
	return ancestorErr == nil && !contains, err
}

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

// The landing lock (`gate land`, README "Tests", .claude/skills/land) lets one landing at a time rebase onto main, repeat the
// gate on the result and push, so that a tip is never pushed on a main it was not checked against. It is a branch of origin
// that exists while a landing holds it, and git makes taking it atomic: a push that is to create the ref, and that the server
// refuses when the ref exists. The branch points at a commit on main's tree whose message names who holds it and since when.

const (
	// landRemote and landMain are what a landing rebases onto and pushes to.
	landRemote = "origin"
	landMain   = landRemote + "/main"
	// landLockRef is the one name of the lock. A name outside the branches that CI runs on (.github/workflows/ci.yml) keeps
	// every take and release from starting a run.
	landLockRef = "refs/heads/land-lock"
	// landLockStale is how old a lock is when anyone may break it: a landing refreshes its lock every landLockRefresh, so
	// only a landing that died leaves one that old.
	landLockStale   = 15 * time.Minute
	landLockRefresh = 5 * time.Minute
	// landLockPoll is how often a landing that waits for the lock looks at it again, and landLockWait is how long it waits.
	landLockPoll = 15 * time.Second
	landLockWait = 20 * time.Minute
	// landGitTimeout bounds every git command a landing runs, the pushes and fetches that reach origin among them.
	landGitTimeout = 2 * time.Minute
	// lockCommitEmail is the address of the lock's commit, which nobody reads.
	lockCommitEmail = "land-lock@minimaxon.invalid"
)

// errLockRefused is a lock that origin refuses to create, as it refuses an agent whose credentials reach its own branches
// alone: the landing goes on without one.
var errLockRefused = errors.New("origin refuses to create the lock")

// lockTiming holds the times of the lock, which tests shorten.
type lockTiming struct {
	stale, refresh, poll, wait time.Duration
}

var landTiming = lockTiming{landLockStale, landLockRefresh, landLockPoll, landLockWait}

// lockHolder is who holds the lock, as its commit says.
type lockHolder struct {
	// sha is the commit that the lock's ref pointed at when it was read, the lease for breaking it.
	sha string
	// text is its message, "<machine> <branch> <UTC time>".
	text string
	// at is its time, which says when the holder last refreshed it.
	at time.Time
}

// landLock is the lock of one landing.
type landLock struct {
	git    landRepo
	who    string
	branch string
	timing lockTiming
	now    func() time.Time
	out    io.Writer
	// after gives a channel that receives when a wait is over (the refresh's, and the poll's for a lock that another holds),
	// time.After when nil. refreshed, when not nil, is called each time a refresh has ended. Tests set both, to wait and to
	// refresh when they say, not for a time.
	after     func(time.Duration) <-chan time.Time
	refreshed func()
	// waiting, when not nil, is called when the lock is found to be held by another, and the function it gives when acquire ends,
	// which is how a landing counts the time it waits for the lock apart from the time it works.
	waiting func() (ended func())

	mu sync.Mutex
	// sha is the commit of the lock this landing holds, "" when it holds none.
	sha string
	// fresh is when the lock was taken or last refreshed.
	fresh time.Time
	// lost is why the lock stopped being ours, set when a refresh finds another's.
	lost    error
	stop    chan struct{}
	stopped sync.WaitGroup
}

// message is the text of a lock's commit.
func (k *landLock) message(at time.Time) string {
	return k.who + " " + k.branch + " " + at.UTC().Format(time.RFC3339)
}

// newCommit makes the commit that a lock points at, on main's tree, without touching the checkout.
func (k *landLock) newCommit(ctx context.Context, at time.Time) (string, error) {
	return k.git.newLockCommit(ctx, k.who, at, k.message(at))
}

// read is who holds the lock on origin, nil when nobody does.
func (k *landLock) read(ctx context.Context) (*lockHolder, error) {
	listed, err := k.git.lockRef(ctx)
	if err != nil || listed == "" {
		return nil, err
	}
	holder, err := k.git.fetchLock(ctx)
	if err != nil {
		// Released between the two commands.
		if again, listErr := k.git.lockRef(ctx); listErr == nil && again == "" {
			return nil, nil
		}
		return nil, err
	}
	return &holder, nil
}

// timer gives a channel that receives when d is over.
func (k *landLock) timer(d time.Duration) <-chan time.Time {
	if k.after != nil {
		return k.after(d)
	}
	return time.After(d)
}

// acquire takes the lock, waiting for the one who holds it, at most the wait, and breaking one that is stale. It gives
// errLockRefused when origin does not let this checkout create the ref.
func (k *landLock) acquire(ctx context.Context) error {
	deadline := k.now().Add(k.timing.wait)
	refusedBefore := false
	var endWait func()
	defer func() {
		if endWait != nil {
			endWait()
		}
	}()
	for {
		sha, err := k.newCommit(ctx, k.now())
		if err != nil {
			return err
		}
		pushErr := k.git.pushLock(ctx, "", sha)
		if pushErr == nil {
			k.hold(sha)
			return nil
		}
		holder, err := k.read(ctx)
		if err != nil {
			return fmt.Errorf("the lock cannot be looked at (%w) after it could not be taken (%v)", err, pushErr)
		}
		if holder == nil {
			// Nobody holds it, so the push was refused for what it is, or the holder let go in between: once more tells which.
			if refusedBefore {
				return fmt.Errorf("%w: %v", errLockRefused, pushErr)
			}
			refusedBefore = true
			continue
		}
		refusedBefore = false
		age := k.now().Sub(holder.at).Round(time.Second)
		if age >= k.timing.stale {
			if err := k.git.deleteLock(ctx, holder.sha); err == nil {
				fmt.Fprintf(k.out, "Broke the lock of %q: it is %s old, and a lock is stale after %s\n", holder.text, age, k.timing.stale)
			}
			continue
		}
		if !k.now().Before(deadline) {
			return fmt.Errorf("the lock is held by %q (%s old) after waiting %s: land again later, or break it by hand if its holder is gone (git push %s --delete %s)", holder.text, age, k.timing.wait, landRemote, landLockRef)
		}
		if endWait == nil && k.waiting != nil {
			endWait = k.waiting()
		}
		fmt.Fprintf(k.out, "Waiting for the lock held by %q (%s old); looking again in %s\n", holder.text, age, k.timing.poll)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-k.timer(k.timing.poll):
		}
	}
}

// hold records the lock as taken and starts refreshing it, so that a landing whose gate runs longer than the staleness is
// not broken.
func (k *landLock) hold(sha string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.sha, k.fresh = sha, k.now()
	k.stop = make(chan struct{})
	k.stopped.Add(1)
	go k.refreshEvery(k.stop)
}

func (k *landLock) refreshEvery(stop <-chan struct{}) {
	defer k.stopped.Done()
	for {
		select {
		case <-stop:
			return
		case <-k.timer(k.timing.refresh):
			k.refresh()
			if k.refreshed != nil {
				k.refreshed()
			}
		}
	}
}

// refresh gives the lock a new time. A lease on the commit it holds fails when another has broken the lock, which the
// landing learns before it pushes (stillHeld).
func (k *landLock) refresh() {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.sha == "" || k.lost != nil {
		return
	}
	ctx := context.Background()
	sha, err := k.newCommit(ctx, k.now())
	if err == nil {
		err = k.git.pushLock(ctx, k.sha, sha)
	}
	if err != nil {
		k.lost = err
		fmt.Fprintf(k.out, "The lock could not be refreshed: %v\n", err)
		return
	}
	k.sha, k.fresh = sha, k.now()
}

// stillHeld fails when the lock is no longer this landing's: another broke it as stale, which a landing that was stopped for
// longer than the staleness can see. A landing that holds none (origin refused one) has nothing to lose.
func (k *landLock) stillHeld(ctx context.Context) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.sha == "" {
		return nil
	}
	if k.lost != nil {
		return fmt.Errorf("the lock was lost: %w", k.lost)
	}
	// Another may break the lock only once it is stale, which the refreshing prevents: asking origin is for a landing that was
	// stopped for longer than that.
	if k.now().Sub(k.fresh) < k.timing.stale {
		return nil
	}
	sha, err := k.git.lockRef(ctx)
	if err != nil {
		return err
	}
	if sha != k.sha {
		return errors.New("the lock was lost: another landing broke it as stale")
	}
	return nil
}

// release lets the lock go, with a lease on its own commit so that it never deletes one that another took after breaking
// this one. It runs when the landing is interrupted too, and does nothing for a landing that holds none.
func (k *landLock) release(ctx context.Context) error {
	if k.stop != nil {
		close(k.stop)
		k.stopped.Wait()
		k.stop = nil
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.sha == "" {
		return nil
	}
	sha := k.sha
	k.sha = ""
	if err := k.git.deleteLock(ctx, sha); err != nil {
		return fmt.Errorf("the lock could not be released (it goes stale after %s): %w", k.timing.stale, err)
	}
	return nil
}

package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// fakeRepo is landRepo in memory, so that the tests of a landing's logic start no process and open no file. It is a history of
// commits in a line (each has one parent and the files it changes), the checkout's HEAD and its copy of origin/main, and the
// refs of origin. What a test scripts is what git decides in the real world: the commits that another machine pushes to main
// (advanceMain), the files that a rebase cannot merge (conflicts), and the refusals of origin (lockRefused, pushMainErr). That
// the fake behaves as git does is what the one test of landgit_test.go holds the real commands to.
type fakeRepo struct {
	mu      sync.Mutex
	commits map[string]fakeCommit
	nextID  int
	// origin holds the refs of origin: main and the lock.
	origin map[string]string
	locks  map[string]lockHolder
	// tracking is the checkout's origin/main, which only a fetch (or its own push) changes.
	tracking string
	head     string
	branch   string

	// dirty is what trackedChanges tells, as a step of the gate that wrote a tracked file leaves it.
	dirty string
	// conflicts are the files that a rebase cannot merge when both sides changed them.
	conflicts []string
	// messages are the contents of the message files that a squash is given, by path.
	messages map[string]string
	// lockRefused is why origin refuses every push of the lock's ref, as it does an agent that may push only its own branches.
	lockRefused error
	// pushMainErr is a refusal of the push to main that is not for main having moved.
	pushMainErr error
	// onPushMain runs when a push to main starts, with the number of that push: a test moves main in it, as another machine that
	// pushes meanwhile does.
	onPushMain func(n int)

	pushes     atomic.Int32
	lockPushes atomic.Int32
	// amended counts the tips that commitRegenerated amended.
	amended int
}

type fakeCommit struct {
	parent  string
	subject string
	// paths are the files the commit changes.
	paths []string
}

const (
	fakeMainRef = "refs/heads/main"
	// fakeBranch is the checkout's branch before a test starts another.
	fakeBranch = "main"
	// fakeIDDigits make the id of a commit as long as the abbreviation that a landing prints.
	fakeIDDigits = 7
)

// newFakeRepo is a repository whose main has one commit, "The base", which changes base.txt, checked out on both sides.
func newFakeRepo() *fakeRepo {
	f := &fakeRepo{commits: map[string]fakeCommit{}, origin: map[string]string{}, locks: map[string]lockHolder{}, messages: map[string]string{}, branch: fakeBranch}
	base := f.add("", "The base", "base.txt")
	f.origin[fakeMainRef], f.tracking, f.head = base, base, base
	return f
}

// add makes a commit on parent and gives its id.
func (f *fakeRepo) add(parent, subject string, paths ...string) string {
	f.nextID++
	id := fmt.Sprintf("c%0*d", fakeIDDigits, f.nextID)
	f.commits[id] = fakeCommit{parent, subject, paths}
	return id
}

// chain is the commits from id back to the first, newest first.
func (f *fakeRepo) chain(id string) []string {
	var ids []string
	for ; id != ""; id = f.commits[id].parent {
		ids = append(ids, id)
	}
	return ids
}

func (f *fakeRepo) resolve(rev string) string {
	switch rev {
	case landHead:
		return f.head
	case landMain:
		return f.tracking
	}
	return rev
}

// pathsSince lists the files that the commits after base, up to the revision to, change.
func (f *fakeRepo) pathsSince(base, to string) []string {
	var paths []string
	for _, id := range f.chain(f.resolve(to)) {
		if id == base {
			break
		}
		paths = append(paths, f.commits[id].paths...)
	}
	slices.Sort(paths)
	return slices.Compact(paths)
}

func (f *fakeRepo) mergeBaseLocked() string {
	onMain := f.chain(f.tracking)
	for _, id := range f.chain(f.head) {
		if slices.Contains(onMain, id) {
			return id
		}
	}
	panic("fakeRepo: the checkout and origin/main share no commit")
}

// commit adds a commit to the checkout's branch.
func (f *fakeRepo) commit(subject string, paths ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.head = f.add(f.head, subject, paths...)
}

// branchWith starts the branch of a landing: a branch with one commit.
func (f *fakeRepo) branchWith(name, subject string, paths ...string) {
	f.commit(subject, paths...)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.branch = name
}

// advanceMain is another machine pushing a commit to main of origin, which the checkout does not know until it fetches.
func (f *fakeRepo) advanceMain(subject string, paths ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.origin[fakeMainRef] = f.add(f.origin[fakeMainRef], subject, paths...)
}

// mainSubjects are the subjects of the commits of main on origin, newest first.
func (f *fakeRepo) mainSubjects() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var subjects []string
	for _, id := range f.chain(f.origin[fakeMainRef]) {
		subjects = append(subjects, f.commits[id].subject)
	}
	return subjects
}

// mainTip is the newest commit of main on origin.
func (f *fakeRepo) mainTip() fakeCommit {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.commits[f.origin[fakeMainRef]]
}

// lockText is the message of the lock on origin, "" when there is none.
func (f *fakeRepo) lockText() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.locks[f.origin[landLockRef]].text
}

func (f *fakeRepo) headID() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.head
}

func (f *fakeRepo) currentBranch(context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.branch, nil
}

func (f *fakeRepo) trackedChanges(context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.dirty, nil
}

func (f *fakeRepo) tip(context.Context) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.head, f.commits[f.head].subject, nil
}

func (f *fakeRepo) commitsAheadOfMain(context.Context) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Index(f.chain(f.head), f.mergeBaseLocked()), nil
}

func (f *fakeRepo) mergeBase(context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.mergeBaseLocked(), nil
}

func (f *fakeRepo) mainInHead(context.Context) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Contains(f.chain(f.head), f.tracking), nil
}

func (f *fakeRepo) changedPaths(_ context.Context, base, to string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pathsSince(base, to), nil
}

func (f *fakeRepo) squash(_ context.Context, base, messageFile string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	text, ok := f.messages[messageFile]
	if !ok {
		return fmt.Errorf("fakeRepo: no message file %q", messageFile)
	}
	subject, _, _ := strings.Cut(text, "\n")
	f.head = f.add(base, subject, f.pathsSince(base, landHead)...)
	return nil
}

// rebase merges as git does, and resolves by tool the conflicts that resolutionOf names a resolution for: the scripted conflicts
// are resolved, and listed, unless one of them is in a file that no tool merges, which aborts the rebase naming them all.
func (f *fakeRepo) rebase(context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	base := f.mergeBaseLocked()
	own, over := f.pathsSince(base, landHead), f.pathsSince(base, landMain)
	var clash, resolved []string
	for _, path := range f.conflicts {
		if slices.Contains(own, path) && slices.Contains(over, path) {
			clash = append(clash, path)
			if resolutionOf(path) != resolveByHand {
				resolved = append(resolved, path)
			}
		}
	}
	if len(resolved) < len(clash) {
		return nil, &rebaseConflict{clash}
	}
	if base == f.tracking {
		return nil, nil
	}
	ids := f.chain(f.head)
	parent := f.tracking
	for i := slices.Index(ids, base) - 1; i >= 0; i-- {
		c := f.commits[ids[i]]
		parent = f.add(parent, c.subject, c.paths...)
	}
	f.head = parent
	return resolved, nil
}

// commitRegenerated amends the tip with the files that the regeneration left differing, as the real one does.
func (f *fakeRepo) commitRegenerated(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.dirty == "" {
		return nil
	}
	tip := f.commits[f.head]
	f.head = f.add(tip.parent, tip.subject, slices.Concat(tip.paths, porcelainPaths(f.dirty))...)
	f.dirty = ""
	f.amended++
	return nil
}

// commitSelfTimes commits the table of the rows as a commit of its own.
func (f *fakeRepo) commitSelfTimes(_ context.Context, message string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.head = f.add(f.head, message, selfTimesPath)
	return nil
}

func (f *fakeRepo) fetchMain(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tracking = f.origin[fakeMainRef]
	return nil
}

var errPushRefused = errors.New("! [rejected] HEAD -> main (fetch first)")

func (f *fakeRepo) pushMain(context.Context) error {
	n := f.pushes.Add(1)
	if f.onPushMain != nil {
		f.onPushMain(int(n))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pushMainErr != nil {
		return f.pushMainErr
	}
	if !slices.Contains(f.chain(f.head), f.origin[fakeMainRef]) {
		return errPushRefused
	}
	f.origin[fakeMainRef], f.tracking = f.head, f.head
	return nil
}

func (f *fakeRepo) lockRef(context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.origin[landLockRef], nil
}

func (f *fakeRepo) fetchLock(context.Context) (lockHolder, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sha := f.origin[landLockRef]
	if sha == "" {
		return lockHolder{}, errors.New("fatal: couldn't find remote ref " + landLockRef)
	}
	return f.locks[sha], nil
}

func (f *fakeRepo) newLockCommit(_ context.Context, _ string, at time.Time, message string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	sha := fmt.Sprintf("L%0*d", fakeIDDigits, f.nextID)
	// A commit's time is in whole seconds.
	f.locks[sha] = lockHolder{sha: sha, text: message, at: at.Truncate(time.Second)}
	return sha, nil
}

var errLeaseRefused = errors.New("! [rejected] land-lock (stale info)")

// pushLock and deleteLock refuse when the ref is not what the lease says, as the server does.
func (f *fakeRepo) pushLock(_ context.Context, lease, sha string) error {
	f.lockPushes.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case f.lockRefused != nil:
		return f.lockRefused
	case f.origin[landLockRef] != lease:
		return errLeaseRefused
	}
	f.origin[landLockRef] = sha
	return nil
}

func (f *fakeRepo) deleteLock(_ context.Context, lease string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case f.lockRefused != nil:
		return f.lockRefused
	case f.origin[landLockRef] != lease:
		return errLeaseRefused
	}
	delete(f.origin, landLockRef)
	return nil
}

// fakeClock is the clock of a test: it stands still, or moves by step at each reading so that a wait ends after a few polls, and
// moves by advance when the test says.
type fakeClock struct {
	mu   sync.Mutex
	at   time.Time
	step time.Duration
}

// clockStart is when the tests' clocks begin.
var clockStart = time.Date(2026, time.November, 28, 12, 0, 0, 0, time.UTC)

func newClock(step time.Duration) *fakeClock { return &fakeClock{at: clockStart, step: step} }

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(c.step)
	return c.at
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
}

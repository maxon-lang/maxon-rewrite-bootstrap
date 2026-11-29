package main

import (
	"sync"
	"time"
)

// The working-time clock. Every duration a gate or a landing prints that says how long its work took (a step's time, the total of
// a gate, a round's recheck, the landing's time) is read from one workClock, which counts the time between two readings less the
// time the process spent waiting for something it does not run: this machine's lock of the heavy commands, and origin's landing
// lock. A figure is a mark taken where the work begins and the clock's reading of it where it ends, so a wait that falls inside is
// left out of it wherever it fell, and no line subtracts waits by itself. A process waits for one thing at a time, so the waits of
// different kinds never overlap.

// waitKind is what a wait is for.
type waitKind int

const (
	// waitMachine is the wait for this machine's lock of the heavy commands (internal/heavylock).
	waitMachine waitKind = iota
	// waitOrigin is the wait for the landing lock on origin (landlock.go).
	waitOrigin
	waitKinds
)

// workClock reads time from now and keeps the waits.
type workClock struct {
	now func() time.Time

	mu sync.Mutex
	// waited is what the waits that have ended took; open counts those that have not, from since the first of them began.
	waited [waitKinds]time.Duration
	open   [waitKinds]int
	since  [waitKinds]time.Time
}

func newWorkClock(now func() time.Time) *workClock { return &workClock{now: now} }

// workMark is where a stretch of work began.
type workMark struct {
	at     time.Time
	waited [waitKinds]time.Duration
}

// workSpan is what the clock read for a stretch: its wall time and the waits inside it.
type workSpan struct {
	wall   time.Duration
	waited [waitKinds]time.Duration
}

// working is the wall time less every wait.
func (s workSpan) working() time.Duration {
	working := s.wall
	for _, w := range s.waited {
		working -= w
	}
	return working
}

// waitedTotals are the waits so far at the time, those still going on included.
func (c *workClock) waitedTotals(at time.Time) [waitKinds]time.Duration {
	totals := c.waited
	for k := range totals {
		if c.open[k] > 0 {
			totals[k] += at.Sub(c.since[k])
		}
	}
	return totals
}

// mark is the beginning of a stretch of work.
func (c *workClock) mark() workMark {
	at := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	return workMark{at, c.waitedTotals(at)}
}

// read is what the clock has counted since the mark.
func (c *workClock) read(m workMark) workSpan {
	at := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	s := workSpan{wall: at.Sub(m.at)}
	for k, total := range c.waitedTotals(at) {
		s.waited[k] = total - m.waited[k]
	}
	return s
}

// working is the time of work since the mark, the one figure that a step's time and a round's recheck are.
func (c *workClock) working(m workMark) time.Duration { return c.read(m).working() }

// wait begins a wait for what the kind says, and gives the function that ends it.
func (c *workClock) wait(kind waitKind) (ended func()) {
	at := c.now()
	c.mu.Lock()
	if c.open[kind] == 0 {
		c.since[kind] = at
	}
	c.open[kind]++
	c.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			end := c.now()
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.open[kind]--; c.open[kind] == 0 {
				c.waited[kind] += end.Sub(c.since[kind])
			}
		})
	}
}

// waiter is wait as a function of the kind alone, which is what the lock of the machine and the lock of origin are given.
func (c *workClock) waiter(kind waitKind) func() (ended func()) {
	return func() func() { return c.wait(kind) }
}

// gateClock is the clock of this process's gate, which timed, sinceRun and the machine's lock read; a landing reads the same one.
var gateClock = newWorkClock(time.Now)

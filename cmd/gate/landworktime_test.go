package main

import (
	"strings"
	"testing"
	"time"
)

// Every figure of time that a landing prints is read from its one working-time clock (workclock.go), so that the minutes it sat
// behind another gate on the machine's lock, and behind another landing's lock on origin, are in none of them. One landing on the
// fake of git and a fake clock: its gate waits 7 minutes for the machine and works 4, a recheck waits 2 for the machine and works
// 3, the landing lock is waited for 5 and the push takes 2 s.
func TestEveryTimeOfALandingCountsOnlyItsWorkingTime(t *testing.T) {
	repo := newFeatureRepo()
	repo.advanceMain("Main gains "+otherFile, otherFile)
	clock := newClock(0)
	l, _, out := scripted(repo, landOptions{}, nil)
	l.now = clock.now
	l.clock = newWorkClock(clock.now)
	l.gateTimes = gateTimesSummary
	savedClock, savedSteps := gateClock, stepTimes
	gateClock, stepTimes = l.clock, nil
	t.Cleanup(func() { gateClock, stepTimes = savedClock, savedSteps })

	machineWait := 7 * time.Minute
	l.holdMachine = func(waiting func() (ended func())) (func(), error) {
		ended := waiting()
		clock.advance(machineWait)
		ended()
		return func() {}, nil
	}
	step := func(name string, work time.Duration) error {
		return l.underMachineLock(func() error {
			clock.advance(work)
			stepTimes = append(stepTimes, stepTime{name, work})
			return nil
		})
	}
	l.focused = func() error {
		defer func() { machineWait = 2 * time.Minute }()
		return step("branch gate", 4*time.Minute)
	}
	l.tiered = func(landCheck) error { return step("tier i checks", 3*time.Minute) }
	repo.onPushMain = func(int) { clock.advance(2 * time.Second) }

	holder := newTestLock(repo, "machine-2", clock, out)
	polls := 0
	l.newLock = func() landLocker {
		if err := holder.acquire(testCtx); err != nil {
			t.Fatal(err)
		}
		k := l.ownLock()
		k.after = func(d time.Duration) <-chan time.Time {
			if d != testTiming.poll {
				return make(chan time.Time)
			}
			if polls++; polls == 5 {
				holder.release(testCtx)
			}
			clock.advance(time.Minute)
			return elapsed(d)
		}
		k.timing.wait = time.Hour
		return k
	}
	if err := l.run(testCtx); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{
		"Round 1 of 3: tier i; recheck 3m0s without the lock and 0s under it; lock held 2s; pushed",
		"Landing time: 7m2s working, 9m0s waiting for this machine's lock, 5m0s waiting for the landing lock, from start to push 21m2s\nLanded: ",
		"(gate 7.0 min, slowest branch gate 4.0 min and tier i checks 3.0 min; tier i)",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the output lacks %q:\n%s", want, out)
		}
	}
}

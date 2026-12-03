package main

import (
	"fmt"
	"time"
)

// stepTime is how long a step took.
type stepTime struct {
	name    string
	elapsed time.Duration
}

// stepTimes are the times of the steps run so far, which every step prints when it ends and the run ends with. Every time in it
// is working time (workclock.go).
var (
	stepTimes []stepTime
	runStart  = gateClock.mark()
)

// sinceRun is the time the run has worked since it began.
func sinceRun() time.Duration { return gateClock.working(runStart) }

func formatSeconds(d time.Duration) string {
	return fmt.Sprintf("%7.1f s", d.Seconds())
}

// timed runs a step, records its time and prints it.
func timed(name string, run func() error) error {
	start := gateClock.mark()
	err := run()
	elapsed := gateClock.working(start)
	stepTimes = append(stepTimes, stepTime{name, elapsed})
	fmt.Printf("[%s] %s\n", formatSeconds(elapsed), name)
	return err
}

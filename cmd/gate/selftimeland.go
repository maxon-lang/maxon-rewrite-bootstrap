package main

import (
	"context"
	"fmt"
	"strings"
)

// The timing of the build of self/ at a landing. A landing whose commits change the compiler or its runtime (callsForSelfTime) builds
// self/ on the commit it has pushed, with `gate selftime`'s measurement, and puts the row on main by a commit of its own that
// changes only the table (selftime.go, selftimerows.go). Both come after the push: the build runs under the machine's lock of the heavy
// commands and not under the landing lock, so no other machine waits for it, and the row's commit takes the landing lock for a
// fetch, a rebase over what main gained since, and a push, and needs no gate, since it changes no file that a gate reads.
//
// The row is pushed at once and not carried by the next landing's tip. A row carried by the next landing waits for a landing
// that may come from another machine, whose checkout has none of this one's rows to carry, and it joins that landing's tip so that
// the table changes in every landing and conflicts in each. Pushed at once, the row is on main when the landing ends, and the next
// landings see main move by a change of the table alone, which calls for no check (classifyLanding).

// selfTimer is what a landing times the build of self/ with, which a test replaces.
type selfTimer struct {
	// measure builds self/ on the checkout's tip under the machine's lock of the heavy commands, and times it.
	measure func(ctx context.Context) (selfTimeRecord, error)
	// record writes the record's row into the table of the checkout, marks the record by the watch and tells it.
	record func(record *selfTimeRecord) (selfTimeWatch, error)
}

// selfTimePushAttempts is how many times the row's commit is pushed: a second time after main moved between the fetch and the push.
const selfTimePushAttempts = 2

// timeSelfBuild times the build of self/ on the commit that was pushed, if the push calls for it, and puts the row on main. It gives
// the words that the landing's line adds, which are empty when nothing was timed. A failure is said in those words and fails
// nothing: the landing has happened.
func (l *landing) timeSelfBuild(ctx context.Context, subject string) string {
	if l.selfTime == nil || !callsForSelfTime(l.landed) {
		return ""
	}
	// The timing waits for the machine's lock of the heavy commands and builds five times, which is minutes after the push; a reader
	// of the output that stops at the push is told that the line it wants follows.
	l.say("Timing the build of self/ on the pushed commit: the Landed line follows, with the row or why there is none")
	record, err := l.measure(ctx)
	if err != nil {
		return "; self compile time NOT recorded: " + firstLine(err)
	}
	watch, err := l.selfTime.record(&record)
	if err != nil {
		return "; self compile time NOT recorded, the table is not written: " + firstLine(err)
	}
	words := fmt.Sprintf("; self compile C2 %d ms on %s (%.1f ms per 1000 lines of self/)", record.c2.Milliseconds(), record.host, record.millisPerThousandLines())
	if text := watch.text(); text != "" {
		words += "; " + text
	}
	message := fmt.Sprintf("Self compile time of %s: C2 %d ms on %s", record.commit, record.c2.Milliseconds(), record.host)
	if err := l.git.commitSelfTimes(ctx, message); err != nil {
		return words + "; its row is NOT committed: " + firstLine(err)
	}
	if err := l.pushSelfTimeRow(ctx, subject); err != nil {
		return words + "; its row is committed here and NOT on main: " + firstLine(err)
	}
	return words + "; its row is on main"
}

// measure is the timer's measurement, which ends when the landing is interrupted and when it panics, so that the Landed line is
// printed with the reason. Waiting for the machine's lock does not stop for an interrupt (a Windows mutex has no wait that does),
// and a measurement that was given up on is left to the end of the command.
func (l *landing) measure(ctx context.Context) (selfTimeRecord, error) {
	if err := ctx.Err(); err != nil {
		return selfTimeRecord{}, fmt.Errorf("the landing was interrupted before the timing started: %w", err)
	}
	type measured struct {
		record selfTimeRecord
		err    error
	}
	done := make(chan measured, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- measured{err: fmt.Errorf("the timing panicked: %v", p)}
			}
		}()
		record, err := l.selfTime.measure(ctx)
		done <- measured{record, err}
	}()
	select {
	case m := <-done:
		return m.record, m.err
	case <-ctx.Done():
		return selfTimeRecord{}, fmt.Errorf("the landing was interrupted during the timing: %w", ctx.Err())
	}
}

// firstLine is the first line of an error, which is what a line of a landing can say of one that holds a compiler's output.
func firstLine(err error) string {
	line, _, _ := strings.Cut(err.Error(), "\n")
	return line
}

// pushSelfTimeRow pushes the row's commit, under the landing lock for the fetch, the rebase and the push alone. A conflict in the
// table is resolved by tool (resolveSelfTimes), so only a lock that cannot be had or a push that main refuses twice stops it.
func (l *landing) pushSelfTimeRow(ctx context.Context, subject string) error {
	hold, err := l.takeLock(ctx, subject)
	if err != nil {
		return err
	}
	var round landRound
	defer l.release(ctx, hold, &round)
	for attempt := 1; ; attempt++ {
		if err := l.git.fetchMain(ctx); err != nil {
			return fmt.Errorf("fetching main: %w", err)
		}
		upToDate, err := l.git.mainInHead(ctx)
		if err != nil {
			return err
		}
		if !upToDate {
			resolved, err := l.rebase(ctx)
			if err != nil {
				return err
			}
			for _, path := range resolved {
				l.say("The rebase of the row conflicted in %s, resolved by tool: %s", path, resolutionText(path))
			}
		}
		moved, err := l.pushMain(ctx)
		switch {
		case err == nil:
			return nil
		case moved && attempt < selfTimePushAttempts:
			l.say("Main moved before the push of the row (%v): rebasing once more", err)
		case moved:
			return fmt.Errorf("main moved again after the retry: %w", err)
		default:
			return fmt.Errorf("the push of the row: %w", err)
		}
	}
}

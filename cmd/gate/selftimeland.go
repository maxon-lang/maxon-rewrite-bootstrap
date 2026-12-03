package main

import (
	"context"
	"fmt"
	"strings"
)

// The timing of the build of self/ at a landing. A landing whose commits change the compiler or its runtime (callsForSelfTime) builds
// self/ on the commit it has pushed, with `gate selftime` (gate/selftime), which writes the row into the table, and puts the row on
// main by a commit of its own that changes only the table. Both come after the push: the build runs under the machine's lock of the
// heavy commands and not under the landing lock, so no other machine waits for it, and the row's commit takes the landing lock for a
// fetch, a rebase over what main gained since, and a push, and needs no gate, since it changes no file that a gate reads.

const (
	// selfTimesPath is the file of the rows, with slashes as git names it.
	selfTimesPath = "docs/self-compile-times.md"
	treeFlag      = "--tree="
	tableFlag     = "--table="
	// landingFlag has gate selftime end with the words the landing's line adds and the message of the row's commit.
	landingFlag          = "--landing"
	landingWordsPrefix   = "landing words: "
	landingMessagePrefix = "landing message: "
)

// isSelfTimes is whether the path (with slashes) is the table of the rows.
func isSelfTimes(path string) bool { return path == selfTimesPath }

// selfTimeTrigger is what a landing changes to have the build of self/ on its commit timed: the compiler and its runtime, but not the
// skip table, whose rows say which spec tests run and change no code of the compiler.
var selfTimeTrigger = except(under("self/", "runtime/"), "a row of the skip table changes no code of the compiler", skipTable)

// callsForSelfTime is whether the files that a landing changes call for a timing of the build.
func callsForSelfTime(changed []string) bool { return len(matching(changed, selfTimeTrigger)) > 0 }

// fromLaunchDirFlags is the arguments with the paths of the flags made absolute from where the gate was started, since gate/ runs
// in the repository's root.
func fromLaunchDirFlags(args []string, flags ...string) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		for _, f := range flags {
			if strings.HasPrefix(a, f) {
				a = f + fromLaunchDir(strings.TrimPrefix(a, f))
			}
		}
		out = append(out, a)
	}
	return out
}

// selfTimeResult is what a timing gives the landing: the words its line adds, and the message of the row's commit.
type selfTimeResult struct{ words, message string }

// selfTimer is what a landing times the build of self/ with, which a test replaces: it builds self/ on the checkout's tip under the
// machine's lock of the heavy commands, times it and writes the row into the table.
type selfTimer struct {
	measure func(ctx context.Context) (selfTimeResult, error)
}

// selfTimeByGate is the timer of gate/: `gate selftime --landing`, whose last lines are the words and the message.
func selfTimeByGate() (selfTimeResult, error) {
	gate, err := gateProgram()
	if err != nil {
		return selfTimeResult{}, err
	}
	said, err := output(nil, "", gate, selfTimeCommand, landingFlag)
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(said, "\r\n", "\n"), "\n"), "\n")
	if err != nil {
		return selfTimeResult{}, fmt.Errorf("%s (%w)", lines[len(lines)-1], err)
	}
	var result selfTimeResult
	for _, line := range lines {
		if words, ok := strings.CutPrefix(line, landingWordsPrefix); ok {
			result.words = words
		} else if message, ok := strings.CutPrefix(line, landingMessagePrefix); ok {
			result.message = message
		} else {
			fmt.Println(line)
		}
	}
	if result.message == "" {
		return result, fmt.Errorf("gate %s %s: no line %q", selfTimeCommand, landingFlag, landingMessagePrefix)
	}
	return result, nil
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
	result, err := l.measure(ctx)
	if err != nil {
		return "; self compile time NOT recorded: " + firstLine(err)
	}
	if err := l.git.commitSelfTimes(ctx, result.message); err != nil {
		return result.words + "; its row is NOT committed: " + firstLine(err)
	}
	if err := l.pushSelfTimeRow(ctx, subject); err != nil {
		return result.words + "; its row is committed here and NOT on main: " + firstLine(err)
	}
	return result.words + "; its row is on main"
}

// measure is the timer's measurement, which ends when the landing is interrupted and when it panics, so that the Landed line is
// printed with the reason.
func (l *landing) measure(ctx context.Context) (selfTimeResult, error) {
	if err := ctx.Err(); err != nil {
		return selfTimeResult{}, fmt.Errorf("the landing was interrupted before the timing started: %w", err)
	}
	type measured struct {
		result selfTimeResult
		err    error
	}
	done := make(chan measured, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- measured{err: fmt.Errorf("the timing panicked: %v", p)}
			}
		}()
		result, err := l.selfTime.measure(ctx)
		done <- measured{result, err}
	}()
	select {
	case m := <-done:
		return m.result, m.err
	case <-ctx.Done():
		return selfTimeResult{}, fmt.Errorf("the landing was interrupted during the timing: %w", ctx.Err())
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

// unionSelfTimeRows merges the two sides of the table that both changed from base: the rows that either side added and none that a
// side deleted, in the order of the dates of the commits, one for each commit and machine (gate selftime union, gate/selftime).
var unionSelfTimeRows = func(base, ours, theirs string) (string, error) {
	gate, err := gateProgram()
	if err != nil {
		return "", err
	}
	return unionBy(gate, []string{selfTimeCommand, "union"}, base, ours, theirs)
}

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// A timing of the build of self/ is a figure of a quiet machine. The machine's lock of the heavy commands keeps every gate, selftime
// and selfab run apart, but a build started by hand or by a tool that does not take the lock (an agent's stress loop) takes cores from
// the timed builds, and its row would read as a slower compiler. So the timing looks at the machine's processes before and after its
// builds, and records nothing when a minimaxon build that is not its own ran beside it.

// compilerProcessPrefix begins the name of every executable of the compiler: minimaxon.exe, the seeds minimaxon-x64-linux and
// minimaxon-arm64-macos, and bin/minimaxon.
const compilerProcessPrefix = "minimaxon"

// processEntry is a process of the machine: its id, its parent's and the name of its executable, which may be a path.
type processEntry struct {
	pid, parent int
	name        string
}

// isCompilerProcess is whether the process runs an executable of the compiler, by the name of its file.
func isCompilerProcess(p processEntry) bool {
	base := filepath.Base(strings.ReplaceAll(p.name, `\`, "/"))
	return strings.HasPrefix(strings.ToLower(base), compilerProcessPrefix)
}

// foreignBuilds are the processes of the compiler among procs that the process self did not start, by its children or theirs.
func foreignBuilds(procs []processEntry, self int) []processEntry {
	parents := make(map[int]int, len(procs))
	for _, p := range procs {
		parents[p.pid] = p.parent
	}
	var found []processEntry
	for _, p := range procs {
		if p.pid != self && isCompilerProcess(p) && !descendsFrom(p.pid, self, parents) {
			found = append(found, p)
		}
	}
	return found
}

// descendsFrom is whether the process pid has ancestor among its parents. A parent's id may have been reused by a process started
// later, which can make a cycle, so the walk stops at a process it has seen.
func descendsFrom(pid, ancestor int, parents map[int]int) bool {
	seen := map[int]bool{pid: true}
	for {
		parent, known := parents[pid]
		if !known || parent == 0 || seen[parent] {
			return false
		}
		if parent == ancestor {
			return true
		}
		seen[parent] = true
		pid = parent
	}
}

// checkQuietMachine is an error naming the minimaxon builds running on the machine that this process did not start, or nil when
// there are none.
func checkQuietMachine() error {
	procs, err := listProcesses()
	if err != nil {
		return fmt.Errorf("cannot list the machine's processes to see that no other minimaxon build runs: %w", err)
	}
	return quietMachineError(foreignBuilds(procs, os.Getpid()))
}

// quietMachineError is the error of the foreign builds found, nil when there are none.
func quietMachineError(found []processEntry) error {
	if len(found) == 0 {
		return nil
	}
	var names []string
	for _, p := range found {
		names = append(names, fmt.Sprintf("%s (pid %d)", filepath.Base(strings.ReplaceAll(p.name, `\`, "/")), p.pid))
	}
	return fmt.Errorf("another minimaxon build ran on this machine beside the timing, so no figure is written: %s", strings.Join(names, ", "))
}

// quietWatchInterval is how often the machine's processes are looked at while the timed builds run: a build of self/ takes
// seconds, so one beside it is seen.
const quietWatchInterval = 500 * time.Millisecond

// quietWatch looks at the machine's processes until it is stopped, and keeps the first foreign build it found.
type quietWatch struct {
	done  chan struct{}
	found chan error
}

// watchQuietMachine starts looking at the machine's processes.
func watchQuietMachine() quietWatch {
	w := quietWatch{done: make(chan struct{}), found: make(chan error, 1)}
	go func() {
		ticker := time.NewTicker(quietWatchInterval)
		defer ticker.Stop()
		for {
			select {
			case <-w.done:
				w.found <- checkQuietMachine()
				return
			case <-ticker.C:
				if err := checkQuietMachine(); err != nil {
					w.found <- err
					<-w.done
					return
				}
			}
		}
	}()
	return w
}

// stop ends the watch, with a last look, and gives the error of the first foreign build it found, nil when it found none.
func (w quietWatch) stop() error {
	close(w.done)
	return <-w.found
}

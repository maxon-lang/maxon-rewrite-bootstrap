//go:build unix

package main

import (
	"errors"
	"os/exec"
	"runtime"
	"syscall"
)

// errNoMemoryCounters is a system that tells nothing of a process's memory.
var errNoMemoryCounters = errors.New("the system gives no resource usage of a process")

// kilobyte is the unit of a process's maximum resident set on Linux; macOS gives bytes.
const kilobyte = 1024

// maxResidentUnit is how many bytes one unit of the maximum resident set is.
var maxResidentUnit = func() uint64 {
	if runtime.GOOS == "darwin" {
		return 1
	}
	return kilobyte
}()

// runMeasured runs the command to its end and gives the peak of its memory that the system tells: the maximum resident set of the
// process, which has no peak commit to go with it.
func runMeasured(cmd *exec.Cmd) (memoryPeaks, error) {
	if err := cmd.Run(); err != nil {
		return memoryPeaks{}, err
	}
	usage, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		return memoryPeaks{}, errNoMemoryCounters
	}
	return memoryPeaks{resident: uint64(usage.Maxrss) * maxResidentUnit}, nil
}

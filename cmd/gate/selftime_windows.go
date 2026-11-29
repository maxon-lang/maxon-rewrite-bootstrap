package main

import (
	"fmt"
	"os/exec"
	"syscall"
	"unsafe"
)

// processQueryLimitedInformation is the access to a process that reads its memory counters.
const processQueryLimitedInformation = 0x1000

var getProcessMemoryInfo = syscall.NewLazyDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

// processMemoryCounters is PROCESS_MEMORY_COUNTERS.
type processMemoryCounters struct {
	size, pageFaults               uint32
	peakWorkingSet, workingSet     uintptr
	peakPagedPool, pagedPool       uintptr
	peakNonPagedPool, nonPagedPool uintptr
	pagefile, peakPagefile         uintptr
}

// runMeasured runs the command to its end and gives the peaks of its memory: the peak working set and the peak commit (the
// peak of the page file's use). A handle to the process is held from its start, which still answers once the process has exited.
func runMeasured(cmd *exec.Cmd) (memoryPeaks, error) {
	if err := cmd.Start(); err != nil {
		return memoryPeaks{}, err
	}
	handle, openErr := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(cmd.Process.Pid))
	if openErr == nil {
		defer syscall.CloseHandle(handle)
	}
	if err := cmd.Wait(); err != nil {
		return memoryPeaks{}, err
	}
	if openErr != nil {
		return memoryPeaks{}, fmt.Errorf("cannot open the process to read its memory counters: %w", openErr)
	}
	var counters processMemoryCounters
	counters.size = uint32(unsafe.Sizeof(counters))
	ok, _, callErr := getProcessMemoryInfo.Call(uintptr(handle), uintptr(unsafe.Pointer(&counters)), uintptr(counters.size))
	if ok == 0 {
		return memoryPeaks{}, fmt.Errorf("cannot read the memory counters of the process: %w", callErr)
	}
	return memoryPeaks{resident: uint64(counters.peakWorkingSet), commit: uint64(counters.peakPagefile)}, nil
}

package main

import (
	"errors"
	"syscall"
	"unsafe"
)

// listProcesses lists the machine's processes from a snapshot of them (CreateToolhelp32Snapshot).
func listProcesses() ([]processEntry, error) {
	snapshot, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(snapshot)
	var entry syscall.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	var procs []processEntry
	for err = syscall.Process32First(snapshot, &entry); err == nil; err = syscall.Process32Next(snapshot, &entry) {
		procs = append(procs, processEntry{pid: int(entry.ProcessID), parent: int(entry.ParentProcessID), name: syscall.UTF16ToString(entry.ExeFile[:])})
	}
	if !errors.Is(err, syscall.ERROR_NO_MORE_FILES) {
		return nil, err
	}
	return procs, nil
}

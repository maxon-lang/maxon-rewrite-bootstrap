package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// listProcesses lists the machine's processes from /proc: each one's comm and the parent that its stat names. A process that ends
// while it is read is left out.
func listProcesses() ([]processEntry, error) {
	dirs, err := filepath.Glob("/proc/[0-9]*")
	if err != nil {
		return nil, err
	}
	var procs []processEntry
	for _, dir := range dirs {
		pid, err := strconv.Atoi(filepath.Base(dir))
		if err != nil {
			continue
		}
		comm, err := os.ReadFile(filepath.Join(dir, "comm"))
		if err != nil {
			continue
		}
		stat, err := os.ReadFile(filepath.Join(dir, "stat"))
		if err != nil {
			continue
		}
		procs = append(procs, processEntry{pid: pid, parent: statParent(string(stat)), name: strings.TrimSpace(string(comm))})
	}
	return procs, nil
}

// statParent is the parent's id in the text of /proc/<pid>/stat, the field after the state that follows the name in parentheses,
// which may hold spaces and parentheses of its own; 0 when the text is not one.
func statParent(stat string) int {
	end := strings.LastIndexByte(stat, ')')
	if end < 0 {
		return 0
	}
	fields := strings.Fields(stat[end+1:])
	if len(fields) < 2 {
		return 0
	}
	parent, err := strconv.Atoi(fields[1])
	if err != nil {
		return 0
	}
	return parent
}

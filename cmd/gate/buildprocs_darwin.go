package main

import (
	"os/exec"
	"strconv"
	"strings"
)

// listProcesses lists the machine's processes as ps tells them: each one's id, its parent's and its command's path.
func listProcesses() ([]processEntry, error) {
	out, err := exec.Command("ps", "-A", "-o", "pid=,ppid=,comm=").Output()
	if err != nil {
		return nil, err
	}
	var procs []processEntry
	for line := range strings.SplitSeq(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		pid, pidErr := strconv.Atoi(fields[0])
		parent, parentErr := strconv.Atoi(fields[1])
		if pidErr != nil || parentErr != nil {
			continue
		}
		procs = append(procs, processEntry{pid: pid, parent: parent, name: strings.Join(fields[2:], " ")})
	}
	return procs, nil
}

package main

import (
	"slices"
	"strings"
	"testing"
)

func TestForeignBuildsAreTheCompilersThatTheTimingDidNotStart(t *testing.T) {
	const self = 100
	procs := []processEntry{
		{pid: 1, parent: 0, name: "init"},
		{pid: self, parent: 1, name: "gate.exe"},
		{pid: 101, parent: self, name: `C:\tree\seed\minimaxon.exe`},
		{pid: 102, parent: 101, name: "minimaxon.exe"},
		{pid: 200, parent: 1, name: "bash.exe"},
		{pid: 201, parent: 200, name: "MINIMAXON.EXE"},
		{pid: 202, parent: 1, name: "/Users/x/tree/seed/minimaxon-arm64-macos"},
		{pid: 203, parent: 1, name: "minimaxon-x64-l"},
		{pid: 204, parent: 1, name: "c2.exe"},
		{pid: 205, parent: 205, name: "minimaxon"},
	}
	var pids []int
	for _, p := range foreignBuilds(procs, self) {
		pids = append(pids, p.pid)
	}
	if want := []int{201, 202, 203, 205}; !slices.Equal(pids, want) {
		t.Fatalf("foreign builds %v, want %v", pids, want)
	}
}

func TestAQuietMachineGivesNoError(t *testing.T) {
	if err := quietMachineError(foreignBuilds([]processEntry{{pid: 7, parent: 1, name: "minimaxon.exe"}}, 1)); err != nil {
		t.Fatalf("the timing's own child is foreign: %v", err)
	}
	err := quietMachineError([]processEntry{{pid: 9, parent: 1, name: `C:\x\minimaxon.exe`}})
	if err == nil || !strings.Contains(err.Error(), "minimaxon.exe (pid 9)") {
		t.Fatalf("got %v, want the build named", err)
	}
}

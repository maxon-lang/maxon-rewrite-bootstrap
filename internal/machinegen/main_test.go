package main

import (
	"bytes"
	"os"
	"slices"
	"testing"

	"minimaxon/internal/machines"
	"minimaxon/internal/target"
)

func TestGeneratedFileIsCurrent(t *testing.T) {
	want, err := generate()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(machinePath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), []byte(want)) {
		t.Errorf("%s is not what the target table and the instruction sets generate; run `go generate ./internal/machinegen`", machinePath)
	}
}

// The instruction sets of the pending targets fit the machine IR's tables beside the others', which is what selecting
// their code will ask of them.
func TestPendingMachinesFitTheMachineIR(t *testing.T) {
	targets := append(slices.Clone(target.Targets), target.Pending...)
	all := append(slices.Clone(machines.All), machines.Pending...)
	if _, err := generateMachine(targets, all); err != nil {
		t.Fatal(err)
	}
}

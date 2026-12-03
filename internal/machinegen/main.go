// Command machinegen writes what the target-neutral machine IR asks of every target (self/backend/machine_gen.maxon) from
// the instruction sets of internal/machines and the register files of the target table (internal/target, which reads
// self/backend/targets.tsv). It is the part of the target generator that stays in Go until the instruction sets are ported
// to gen/; gen/target writes the rest from the same table. `go generate ./internal/machinegen` runs it.
package main

//go:generate go run .

import (
	"fmt"
	"os"

	"minimaxon/internal/lineif"
	"minimaxon/internal/machines"
	"minimaxon/internal/target"
)

func main() {
	code, err := generate()
	if err != nil {
		fmt.Fprintln(os.Stderr, "machinegen:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(machinePath, []byte(code), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "machinegen:", err)
		os.Exit(1)
	}
}

// generate is the machine IR's tables, with their ifs in the single-line form where that says the same (lineif).
func generate() (string, error) {
	code, err := generateMachine(target.Targets, machines.All)
	return string(lineif.Code(machinePath, []byte(code))), err
}

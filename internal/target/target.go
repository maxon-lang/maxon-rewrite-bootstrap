// Package target reads the target table, self/backend/targets.tsv, for the Go generators that take their registers from it
// until their ports to gen/: internal/x64gen and internal/arm64gen (their register enums and allocation), and
// internal/machinegen (the machine IR's register files). gen/target checks the table and writes the Maxon declarations of
// the targets from it, so this reader takes only what those generators read, and panics on a row it cannot read.
package target

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// tablePath is the target table's path from the repository's root.
const tablePath = "self/backend/targets.tsv"

// Class is the register file a register belongs to.
type Class int

const (
	General Class = iota // integer and address registers
	Vector               // floating-point and vector registers
)

// Register is one register of a target's register file.
type Register struct {
	Name  string
	Class Class
}

// Convention is where a target's internal convention passes its results and its error flag: a register's name, or "" for
// none.
type Convention struct {
	Result, SecondResult, FloatResult, Error string
}

// Target is one processor's register file, its reserved registers and its internal convention.
type Target struct {
	Name      string
	Registers []Register
	Reserved  []string
	Internal  Convention
}

var (
	// Targets are the targets the backend compiles for, in the order of the table, and Pending the ones whose instruction
	// selection is not written.
	Targets, Pending = load()
	// X64 and Arm64 are the targets of the instruction tables written in Go.
	X64   = named("x64")
	Arm64 = named("arm64")
)

// named is the target of the table named name.
func named(name string) Target {
	for _, t := range append(append([]Target{}, Targets...), Pending...) {
		if t.Name == name {
			return t
		}
	}
	panic(fmt.Sprintf("target: %s has no target row", name))
}

// load reads the table from the repository's root, which holds go.mod, above the working directory.
func load() (compiled, pending []Target) {
	root, err := repositoryRoot()
	if err != nil {
		panic(err)
	}
	text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(tablePath)))
	if err != nil {
		panic(err)
	}
	targets, compiledRows, err := parse(string(text))
	if err != nil {
		panic(err)
	}
	for i, t := range targets {
		if compiledRows[i] {
			compiled = append(compiled, t)
		} else {
			pending = append(pending, t)
		}
	}
	return compiled, pending
}

// repositoryRoot is the nearest directory at or above the working directory that holds go.mod.
func repositoryRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		up := filepath.Dir(dir)
		if up == dir {
			return "", errors.New("target: no go.mod at or above the working directory")
		}
		dir = up
	}
}

// parse reads the table's targets, their registers and their internal conventions, and whether each target is compiled;
// the rows of the other kinds are gen/target's.
func parse(text string) ([]Target, []bool, error) {
	var targets []Target
	var compiled []bool
	at := func(name string) (*Target, error) {
		for i := range targets {
			if targets[i].Name == name {
				return &targets[i], nil
			}
		}
		return nil, fmt.Errorf("%s: %s has no target row above", tablePath, name)
	}
	for n, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.Split(line, "\t")
		need := map[string]int{"target": 5, "registers": 4, "convention": 16}[cols[0]]
		if need == 0 {
			continue
		}
		if len(cols) != need {
			return nil, nil, fmt.Errorf("%s:%d: a %s row has %d columns, found %d", tablePath, n+1, cols[0], need, len(cols))
		}
		if cols[0] == "target" {
			targets = append(targets, Target{Name: cols[1], Reserved: words(cols[4])})
			compiled = append(compiled, cols[2] == "yes")
			continue
		}
		t, err := at(cols[1])
		if err != nil {
			return nil, nil, err
		}
		switch cols[0] {
		case "registers":
			class := General
			if cols[2] == "vector" {
				class = Vector
			}
			for _, name := range words(cols[3]) {
				t.Registers = append(t.Registers, Register{name, class})
			}
		case "convention":
			if cols[3] == "internal" {
				t.Internal = Convention{Result: cell(cols[6]), FloatResult: cell(cols[7]), SecondResult: cell(cols[8]), Error: cell(cols[9])}
			}
		}
	}
	return targets, compiled, nil
}

// cell is a cell of the table, "" where it is -.
func cell(text string) string {
	if text == "-" {
		return ""
	}
	return text
}

// words are the words of a cell.
func words(text string) []string {
	return strings.Fields(cell(text))
}

// Names are the names of a target's registers of a class, in the order of the register file.
func (t Target) Names(c Class) []string {
	var names []string
	for _, r := range t.Registers {
		if r.Class == c {
			names = append(names, r.Name)
		}
	}
	return names
}

// Number is a register's number in the register file.
func (t Target) Number(name string) (int, error) {
	for i, r := range t.Registers {
		if r.Name == name {
			return i, nil
		}
	}
	return 0, fmt.Errorf("%s: %s is no register", t.Name, name)
}

// Mask is the set of the named registers, a bit per number in the register file.
func (t Target) Mask(names []string) (uint64, error) {
	var m uint64
	for _, n := range names {
		i, err := t.Number(n)
		if err != nil {
			return 0, err
		}
		m |= 1 << i
	}
	return m, nil
}

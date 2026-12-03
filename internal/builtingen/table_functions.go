package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// functionPaths are the tables of the built-in functions, from the repository's root, in the order of their rows.
var functionPaths = []string{"self/ast/builtins_functions.tsv", "self/ast/builtins_library.tsv", "self/ast/builtins_raw.tsv"}

// functions are the rows of the tables of the built-in functions, which gen/builtin reads too.
var functions = loadFunctionTables()

// functionColumns is how many columns a row of each kind has.
var functionColumns = map[string]int{"function": 10, "raw": 4}

// loadFunctionTables reads the tables of the built-in functions, and stops the generator with the reader's message where it
// cannot.
func loadFunctionTables() []function {
	var fs []function
	for _, path := range functionPaths {
		text, err := os.ReadFile("../../" + path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "builtingen: %s cannot be read\n", path)
			os.Exit(1)
		}
		for n, line := range strings.Split(string(text), "\n") {
			line = strings.TrimSuffix(line, "\r")
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if err := functionRow(&fs, strings.Split(line, "\t")); err != nil {
				fmt.Fprintf(os.Stderr, "builtingen: %s:%d: %v\n", path, n+1, err)
				os.Exit(1)
			}
		}
	}
	return fs
}

func functionRow(fs *[]function, cols []string) error {
	need, ok := functionColumns[cols[0]]
	if !ok {
		return fmt.Errorf("%q is no kind of row", cols[0])
	}
	if len(cols) != need {
		return fmt.Errorf("a %s row has %d tab-separated columns, found %d", cols[0], need, len(cols))
	}
	if cols[0] == "raw" {
		if len(*fs) == 0 || (*fs)[len(*fs)-1].Raw != nil {
			return fmt.Errorf("a raw row with no function row above it")
		}
		hidden, err := flagCell(cols[3], "hidden")
		if err != nil {
			return err
		}
		(*fs)[len(*fs)-1].Raw = &rawSurface{What: cols[1], Instead: cols[2], Hidden: hidden}
		return nil
	}
	f := function{Owner: cellText(cols[1]), Name: cols[2], Params: paramList(cols[4]), Result: cellText(cols[5]), Throws: cellText(cols[6]),
		Intrinsic: cols[7], Instead: cellText(cols[9])}
	switch cols[3] {
	case "static":
		f.Static = true
	case "mutates", "consumes":
		f.Self = cols[3]
	case "-":
	default:
		return fmt.Errorf("%q is neither static, mutates, consumes nor -", cols[3])
	}
	for _, w := range strings.Fields(cellText(cols[8])) {
		key, value, _ := strings.Cut(w, "=")
		switch key {
		case "checked":
			f.Checked = true
		case "ownsOperands":
			f.OwnsOperands = true
		case "mayOverlap":
			f.MayOverlap = true
		case "runtimeOnly":
			f.RuntimeOnly = true
		case "needsAvx2":
			f.NeedsAvx2 = true
		case "lends":
			f.Lends = true
		case "place":
			f.Place = true
		case "generic":
			f.Generic = strings.ReplaceAll(value, ":", " ")
		case "bound":
			f.Bounds = append(f.Bounds, strings.ReplaceAll(value, ":", " "))
		case "field":
			f.Field = value
		case "requires":
			f.Requires = value
		case "count":
			f.Count = value
		case "measure":
			f.Measure = value
		case "proven":
			f.Proven = value
		case "spans":
			f.Spans = value
		case "width", "whole":
			n, err := strconv.Atoi(value)
			if err != nil {
				return fmt.Errorf("%q is not a number", value)
			}
			if key == "width" {
				f.Width = n
			} else {
				f.Whole = append(f.Whole, n)
			}
		default:
			return fmt.Errorf("%q is no fact of a function row", w)
		}
	}
	*fs = append(*fs, f)
	return nil
}

// paramList is a cell of parameters apart by ", ", a type's arguments in parentheses among them, none for -.
func paramList(text string) []string {
	if text == "-" {
		return nil
	}
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(text); i++ {
		switch {
		case text[i] == '(':
			depth++
		case text[i] == ')':
			depth--
		case depth == 0 && strings.HasPrefix(text[i:], ", "):
			out = append(out, text[start:i])
			start = i + 2
		}
	}
	return append(out, text[start:])
}

// cellText is a cell, "" where it is -.
func cellText(text string) string {
	if text == "-" {
		return ""
	}
	return text
}

// flagCell is whether a cell is its word rather than -.
func flagCell(text, word string) (bool, error) {
	switch text {
	case word:
		return true, nil
	case "-":
		return false, nil
	}
	return false, fmt.Errorf("%q is neither %s nor -", text, word)
}

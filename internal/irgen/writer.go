package main

import (
	"fmt"
	"strings"
)

// writer collects generated source.
type writer struct{ b strings.Builder }

func (w *writer) p(format string, args ...any) { fmt.Fprintf(&w.b, format, args...) }

// dispatchGroup is the most arms of a dispatch on an operation that are tried one after another: a dispatch of more is split
// by the ordinal of the operation, so that it takes about log2(n) tests and a group's, not half of n's. An instruction pass
// asks it of every instruction, and the opcodes are a hundred.
const dispatchGroup = 8

// opsOf is the terminators when term is set, and the instructions otherwise.
func opsOf(term bool) []op {
	if term {
		return termOps()
	}
	return instrOps()
}

// ordinalOf is the place of an operation among the cases of its enum (Opcode or TermKind), whose first case, the one of no
// operation, is 0.
func ordinalOf(o op) int {
	list := instrOps()
	if o.Term {
		list = termOps()
	}
	for i, x := range list {
		if x.Name == o.Name {
			return i + 1
		}
	}
	panic("irgen: an operation is in no list: " + o.Name)
}

// emitDispatch writes the arms of the operations of list, each of which ends in a return, as the arms of one dispatch on sel,
// the operation of the record: an `if` chain where there are few, and else two halves behind a test of sel's ordinal.
func emitDispatch(w *writer, sel string, list []op, arm func(w *writer, o op)) {
	if len(list) <= dispatchGroup {
		for _, o := range list {
			arm(w, o)
		}
		return
	}
	half := len(list) / 2
	at := ordinalOf(list[half])
	w.p("\tif %s.ordinal < %d 'below%d'\n", sel, at, at)
	w.indented(func(sub *writer) { emitDispatch(sub, sel, list[:half], arm) })
	w.p("\tend 'below%d' else 'from%d'\n", at, at)
	w.indented(func(sub *writer) { emitDispatch(sub, sel, list[half:], arm) })
	w.p("\tend 'from%d'\n", at)
}

// indented writes what body writes one level deeper.
func (w *writer) indented(body func(sub *writer)) {
	var sub writer
	body(&sub)
	for _, line := range strings.SplitAfter(sub.b.String(), "\n") {
		if line != "" && line != "\n" {
			w.b.WriteString("\t")
		}
		w.b.WriteString(line)
	}
}

func failOperand(o op) (operand, bool) {
	for _, x := range o.Operands {
		if x.Kind == kFail {
			return x, true
		}
	}
	return operand{}, false
}

func article(name string) string {
	if strings.ContainsRune("AEIOU", rune(name[0])) {
		return "n"
	}
	return ""
}

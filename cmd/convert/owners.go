package main

import (
	"strconv"
	"strings"
)

// A spawn gives the owner of the service it starts, `T.owner`, which is never copied and which its ends consume (README,
// "Services"), where maxon's gives a counted handle. So a spawn written where its value is not bound to a local, an
// argument, an element, a field's value or a return, is bound to a `let` on the line before its statement and its handle
// written in its place, as E3919's fix writes it; a `let` or a `var` that a program declares `T.handle` and binds to a spawn
// of T is declared `T.owner`; a `clone()` of a local bound to a spawn is its `.handle`, as E3918's fix writes it; and a
// `shutdown()` or a `stopNow()` of such a local goes through a handle of it, `x.handle.shutdown()`, where its block names
// the local again after it, as maxon's handle stays usable after its stop. The conversion writes them, not `fix specs`,
// so that a test that expects an error gets them too.

const (
	handleMember = "handle"
	ownerMember  = "owner"
	cloneWord    = "clone"
)

// writeOwners rewrites the spawns, the bindings of spawns and what goes through them in lines.
func writeOwners(lines []sourceLine) []sourceLine {
	lines = bindSpawns(lines)
	writeOwnerArrays(lines)
	for i := range lines {
		l := &lines[i]
		if l.removed {
			continue
		}
		name, at, ok := spawnBinding(l.code)
		if !ok {
			continue
		}
		declareOwner(l.code, at)
		clonesAsHandles(lines, i, name)
		stopsThroughHandle(lines, i, name)
	}
	return lines
}

// bindSpawns binds each spawn that a line writes where no local is bound to it to a new `let` on the line before, named after
// the type it spawns and apart from every name the program writes, and writes the local's handle in its place. A spawn on a
// line whose words before it run it on some runs of the line only, or in a closure, is left as it is.
func bindSpawns(lines []sourceLine) []sourceLine {
	taken := map[string]bool{}
	for _, l := range lines {
		for _, t := range l.code {
			if t.kind == tokIdent {
				taken[t.text] = true
			}
		}
	}
	var out []sourceLine
	for _, l := range lines {
		if l.removed {
			out = append(out, l)
			continue
		}
		var before []sourceLine
		for {
			at, end, ok := unboundSpawn(l.code)
			if !ok {
				break
			}
			word := at
			if l.code[word].text != spawnKeyword {
				word++
			}
			name := freshName(lowerFirstWord(spawnedTypeAfter(l.code, word+1)), taken)
			binding := sourceLine{indent: l.indent, origLine: l.origLine, code: append([]token{{kind: tokIdent, text: "let"}, {kind: tokIdent, text: name}, {kind: tokPunct, text: "="}}, l.code[at:end]...)}
			before = append(before, binding)
			rest := append([]token{{kind: tokIdent, text: name}, {kind: tokPunct, text: "."}, {kind: tokIdent, text: handleMember}}, l.code[end:]...)
			l.code = append(l.code[:at:at], rest...)
		}
		// A spawn inside a binding's value is bound before it, so the inner ones come first.
		out = append(out, bindSpawns(before)...)
		out = append(out, l)
	}
	return out
}

// unboundSpawn is the first spawn of a line, from its word (or the try before it) to the end of its call, that is not bound
// to a local or discarded: `let x = spawn ...`, `var x = try spawn ...`, `x = spawn ...`, `_ = spawn ...` and a spawn
// statement are bound or ended where they are.
func unboundSpawn(code []token) (int, int, bool) {
	for i, t := range code {
		if t.kind != tokIdent || t.text != spawnKeyword || (i > 0 && code[i-1].text == ".") {
			continue
		}
		at := i
		if at > 0 && code[at-1].text == "try" {
			at--
		}
		if at == 0 || code[at-1].text == "=" {
			continue
		}
		for _, w := range code[:at] {
			if w.kind == tokIdent && (w.text == "gives" || w.text == "function" || w.text == "and" || w.text == "or" || w.text == "else" || w.text == "otherwise" || w.text == "then") {
				return 0, 0, false
			}
		}
		end := spawnEnd(code, i+1)
		if end < 0 {
			return 0, 0, false
		}
		return at, end, true
	}
	return 0, 0, false
}

// spawnEnd is the index after the call that the spawn whose target starts at from makes, or -1 where it has none.
func spawnEnd(code []token, from int) int {
	k := from
	for k+1 < len(code) && code[k].kind == tokIdent && code[k+1].text == "." {
		k += 2
	}
	if k+1 >= len(code) || code[k].kind != tokIdent || code[k+1].text != "(" {
		return -1
	}
	closing := findMatchingParen(code, k+1)
	if closing < 0 {
		return -1
	}
	return closing + 1
}

// freshName is base, or base followed by the least number from 2 that makes it a name the program does not write, which it
// takes.
func freshName(base string, taken map[string]bool) string {
	name := base
	for n := 2; taken[name]; n++ {
		name = base + strconv.Itoa(n)
	}
	taken[name] = true
	return name
}

// lowerFirstWord is a type's name as a local's: its first letter lower case.
func lowerFirstWord(name string) string {
	if name == "" {
		return "spawned"
	}
	return strings.ToLower(name[:1]) + name[1:]
}

// spawnBinding is the local that a line binds to a spawn, `let x = spawn T.f()` or `var x as T.handle = spawn T.f()`, and
// the index of the spawn's word.
func spawnBinding(code []token) (string, int, bool) {
	if len(code) < 4 || (code[0].text != "let" && code[0].text != "var") || code[1].kind != tokIdent {
		return "", 0, false
	}
	for k := 2; k+1 < len(code); k++ {
		if code[k].text == "=" {
			if code[k+1].kind == tokIdent && code[k+1].text == spawnKeyword {
				return code[1].text, k + 1, true
			}
			return "", 0, false
		}
	}
	return "", 0, false
}

// declareOwner writes `T.owner` for the `T.handle` that a binding declares, where the spawn at at is of T.
func declareOwner(code []token, at int) {
	if code[2].text != "as" || at < 6 {
		return
	}
	eq := at - 1
	if code[eq-1].text != handleMember || code[eq-2].text != "." || code[eq-3].kind != tokIdent {
		return
	}
	if code[eq-3].text == spawnedTypeAfter(code, at+1) {
		code[eq-1].text = ownerMember
	}
}

// stopsThroughHandle rewrites each `name.shutdown()` and `name.stopNow()` of the block that the binding at line from is in,
// after which the block names name again, to go through a handle of the owner.
func stopsThroughHandle(lines []sourceLine, from int, name string) {
	depth := len(lines[from].indent)
	end := scopeEnd(lines, from, depth)
	for j := from + 1; j < end; j++ {
		code := lines[j].code
		for k := 0; k+4 < len(code); k++ {
			if code[k].text != name || code[k+1].text != "." || (code[k+2].text != "shutdown" && code[k+2].text != "stopNow") || code[k+3].text != "(" || code[k+4].text != ")" {
				continue
			}
			if k > 0 && code[k-1].text == "." {
				continue
			}
			if !namedAfter(lines, j, k+5, end, name) {
				continue
			}
			via := []token{{kind: tokPunct, text: "."}, {kind: tokIdent, text: handleMember}}
			lines[j].code = append(code[:k+1:k+1], append(via, code[k+1:]...)...)
			code = lines[j].code
		}
	}
}

// scopeEnd is the line after the last one of the block that the line from opens or is in, at the indent depth: the first line
// after it indented less, which ends the block.
func scopeEnd(lines []sourceLine, from int, depth int) int {
	for j := from + 1; j < len(lines); j++ {
		if lines[j].removed || len(lines[j].code) == 0 {
			continue
		}
		if len(lines[j].indent) < depth {
			return j
		}
	}
	return len(lines)
}

// namedAfter is whether name is written as a name after the token at of the line line, before the line end.
func namedAfter(lines []sourceLine, line int, at int, end int, name string) bool {
	for j := line; j < end; j++ {
		if lines[j].removed {
			continue
		}
		code := lines[j].code
		start := 0
		if j == line {
			start = at
		}
		for k := start; k < len(code); k++ {
			if code[k].kind == tokIdent && code[k].text == name && (k == 0 || code[k-1].text != ".") {
				return true
			}
		}
	}
	return false
}

// clonesAsHandles writes `name.handle` for each `name.clone()` of the block that the binding at line from is in.
func clonesAsHandles(lines []sourceLine, from int, name string) {
	end := scopeEnd(lines, from, len(lines[from].indent))
	for j := from + 1; j < end; j++ {
		code := lines[j].code
		for k := 0; k+4 < len(code); k++ {
			if code[k].text != name || (k > 0 && code[k-1].text == ".") || code[k+1].text != "." || code[k+2].text != cloneWord || code[k+3].text != "(" || code[k+4].text != ")" {
				continue
			}
			code[k+2].text = handleMember
			lines[j].code = append(code[:k+3:k+3], code[k+5:]...)
			code = lines[j].code
		}
	}
}

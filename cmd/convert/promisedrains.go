package main

import (
	"regexp"
	"slices"
)

// maxon's `for p in ps` over an array of promises names each element's slot, and an await of p takes the promise out of
// it at run time, leaving the slot empty (a second take aborts with 118). minimaxon has no run-time take: a promise
// leaves an array only by a door that removes it (README, "Where it differs from Maxon"), and a loop that awaits every
// element walks the array's drain. The converter has no types, so the await of the loop variable is what says the array
// holds promises, and the rule rewrites `for p in ps 'label'` to `for p in ps.drain() 'label'` only where draining
// changes nothing else the program can see:
//   - the loop's body, nested blocks and interpolations included, awaits p;
//   - ps is a local of the function, bound once in it by `let ps` or `var ps` before the loop and outside every loop
//     around it, and no parameter of it; a `let` becomes a `var`, which a drain walks;
//   - nothing in the body names ps, and nothing after the loop's end in the function does, since the drain empties it.
// Any other loop is left as it is, and its test skips by the recorded difference.

// loopWords are the words that open a loop, whose body a drained array would be empty in the second time round.
var loopWords = map[string]bool{"for": true, "while": true, "loop": true, "repeat": true}

// drainPromiseLoops applies the rule to every for loop of the source.
func drainPromiseLoops(lines []sourceLine) {
	for i := range lines {
		if lines[i].removed {
			continue
		}
		code := lines[i].code
		if !plainArrayLoop(code) {
			continue
		}
		if decl, ok := drainableLoop(lines, i, code[1].text, code[3].text); ok {
			drained := append(code[:4:4], token{kind: tokPunct, text: "."}, token{kind: tokIdent, text: "drain"}, token{kind: tokPunct, text: "("}, token{kind: tokPunct, text: ")"})
			lines[i].code = append(drained, code[4:]...)
			lines[decl].code[0].text = "var"
		}
	}
}

// plainArrayLoop is whether a line is `for p in ps`, with or without its label: one name bound, over a plain name.
func plainArrayLoop(code []token) bool {
	if len(code) != 4 && !(len(code) == 5 && code[4].kind == tokLabel) {
		return false
	}
	return code[0].text == "for" && code[1].kind == tokIdent && code[2].text == "in" && code[3].kind == tokIdent
}

// drainableLoop is the line that binds the array of the loop at line at, where the rule may drain it.
func drainableLoop(lines []sourceLine, at int, variable string, array string) (int, bool) {
	depth := len(lines[at].indent)
	bodyEnd := scopeEnd(lines, at, depth+1)
	if !awaitsName(lines, at+1, bodyEnd, variable) || namedBetween(lines, at+1, bodyEnd, array) {
		return 0, false
	}
	fn := enclosingFunction(lines, at)
	if fn < 0 || namedBetween(lines, fn, fn+1, array) {
		return 0, false
	}
	fnEnd := scopeEnd(lines, fn, len(lines[fn].indent)+1)
	// The loop's own end line is the first after its body; what follows it to the function's end must not name the array.
	if namedBetween(lines, bodyEnd+1, fnEnd, array) {
		return 0, false
	}
	decl := -1
	for j := fn + 1; j < fnEnd; j++ {
		if lines[j].removed || !bindsName(lines[j].code, array) {
			continue
		}
		if decl >= 0 || j > at || len(lines[j].indent) > depth {
			return 0, false
		}
		decl = j
	}
	if decl < 0 {
		return 0, false
	}
	// A loop between the binding and this one that holds this one would walk the drained array again.
	for j := decl + 1; j < at; j++ {
		code := lines[j].code
		if lines[j].removed || len(code) == 0 || !loopWords[code[0].text] || len(lines[j].indent) >= depth {
			continue
		}
		if scopeEnd(lines, j, len(lines[j].indent)+1) > at {
			return 0, false
		}
	}
	return decl, true
}

// awaitsName is whether a line in [from, to) awaits the name itself.
func awaitsName(lines []sourceLine, from int, to int, name string) bool {
	for j := from; j < to && j < len(lines); j++ {
		if lines[j].removed {
			continue
		}
		code := lines[j].code
		for k := 0; k+1 < len(code); k++ {
			if code[k].text == "await" && code[k+1].kind == tokIdent && code[k+1].text == name && (k+2 >= len(code) || code[k+2].text != ".") {
				return true
			}
		}
		for _, t := range code {
			if t.kind == tokString && interpolatesAwait(t.text, name) {
				return true
			}
		}
	}
	return false
}

// namedBetween is whether a line in [from, to) names name, other than as a member after a dot.
func namedBetween(lines []sourceLine, from int, to int, name string) bool {
	for j := from; j < to && j < len(lines); j++ {
		if lines[j].removed {
			continue
		}
		code := lines[j].code
		for k, t := range code {
			if t.kind == tokIdent && t.text == name && (k == 0 || code[k-1].text != ".") {
				return true
			}
			if t.kind == tokString && interpolatesName(t.text, name) {
				return true
			}
		}
	}
	return false
}

// interpolatesAwait is whether a string's interpolation awaits the name itself, as `"{await p}"` does.
func interpolatesAwait(text string, name string) bool {
	awaits := regexp.MustCompile(`(^|[^A-Za-z0-9_])await\s+` + regexp.QuoteMeta(name) + `($|[^A-Za-z0-9_.])`)
	return slices.ContainsFunc(interpolationPart.FindAllString(text, -1), awaits.MatchString)
}

// interpolatesName is whether a string's interpolation names name as a word.
func interpolatesName(text string, name string) bool {
	word := regexp.MustCompile(`(^|[^A-Za-z0-9_.])` + regexp.QuoteMeta(name) + `($|[^A-Za-z0-9_])`)
	return slices.ContainsFunc(interpolationPart.FindAllString(text, -1), word.MatchString)
}

// bindsName is whether a line is `let name ...` or `var name ...`.
func bindsName(code []token, name string) bool {
	return len(code) >= 2 && (code[0].text == "let" || code[0].text == "var") && code[1].text == name
}

// enclosingFunction is the line of the function whose body holds the line at, or -1.
func enclosingFunction(lines []sourceLine, at int) int {
	depth := len(lines[at].indent)
	for j := at - 1; j >= 0; j-- {
		code := lines[j].code
		if lines[j].removed || len(code) == 0 || len(lines[j].indent) >= depth {
			continue
		}
		for k := 0; k < len(code) && k < 3; k++ {
			if code[k].text == "function" {
				return j
			}
		}
		depth = len(lines[j].indent)
	}
	return -1
}

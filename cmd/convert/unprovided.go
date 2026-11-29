package main

import "slices"

// The helpers of the rules that leave a declaration out together with what only it named (dropTlsSessions, tls.go).

// declaredName is the name that a top-level declaration's header writes after its word, or "".
func declaredName(code []token) string {
	declIdx := skipModifiers(code)
	if declIdx+1 >= len(code) {
		return ""
	}
	return code[declIdx+1].text
}

// dropLines leaves out the lines from first to last, and notes the names they write.
func dropLines(lines []sourceLine, first, last int, named map[string]bool) {
	for j := first; j <= last; j++ {
		noteNames(lines[j].code, named)
		lines[j].removed = true
	}
}

// reachedOnlyByDropped says, for the declaration that line i opens, which lines it spans (comments above included) and its
// name when that name was written by a dropped line and no kept line writes it: a top-level declaration, or a private member
// of a type, which only a dropped method reached. It gives "" for any other line.
func reachedOnlyByDropped(lines []sourceLine, i int, named map[string]bool) (first, last int, name string) {
	l := lines[i]
	var end int
	switch l.indent {
	case "":
		name = topLevelName(l.code)
		if name == "" || !named[name] {
			return 0, 0, ""
		}
		var ok bool
		if end, ok = declarationEnd(lines, i); !ok {
			return 0, 0, ""
		}
	case "\t":
		declIdx := skipModifiers(l.code)
		if declIdx+1 >= len(l.code) || l.code[declIdx].text != "function" || hasModifier(l.code[:declIdx], "public") {
			return 0, 0, ""
		}
		name = l.code[declIdx+1].text
		if !named[name] {
			return 0, 0, ""
		}
		end = memberEnd(lines, i)
	default:
		return 0, 0, ""
	}
	if namedOutside(lines, name, i, end) {
		return 0, 0, ""
	}
	return commentsAbove(lines, i), end, name
}

// noteNames adds the names a line's code writes to named, those inside the braces of its strings included.
func noteNames(toks []token, named map[string]bool) {
	for _, t := range toks {
		for _, word := range tokenWords(t) {
			named[word] = true
		}
	}
}

// tokenWords are the identifiers a token writes: itself when it is one, those of an interpolation when it is a string.
func tokenWords(t token) []string {
	switch t.kind {
	case tokIdent:
		return []string{t.text}
	case tokString:
		return interpolatedWords(t.text)
	}
	return nil
}

// topLevelName is the name a top-level type, enum, union, typealias, constant or function that is not public declares, or "".
// A public function is an entry point of the library, which a call from a dropped method does not make a helper of it.
func topLevelName(toks []token) string {
	i := skipModifiers(toks)
	if i+1 >= len(toks) {
		return ""
	}
	switch toks[i].text {
	case "type", "enum", "union", "typealias", "let", "var":
		return toks[i+1].text
	case "function":
		if !hasModifier(toks[:i], "public") {
			return toks[i+1].text
		}
	}
	return ""
}

// namedOutside reports whether a line that is kept, outside the lines from first to last, names name.
func namedOutside(lines []sourceLine, name string, first, last int) bool {
	for k, l := range lines {
		if l.removed || (k >= first && k <= last) {
			continue
		}
		for _, t := range l.code {
			if slices.Contains(tokenWords(t), name) {
				return true
			}
		}
	}
	return false
}

// hasModifier says whether the modifiers of a declaration (the tokens before its word) include the word.
func hasModifier(modifiers []token, word string) bool {
	return slices.ContainsFunc(modifiers, func(t token) bool { return t.kind == tokIdent && t.text == word })
}

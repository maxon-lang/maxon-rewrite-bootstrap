package main

// A local array of handles that a program fills with the services it spawns holds the owners of those services instead,
// since a service has one owner, which the scope that holds it ends (README, "Services"), and the scope that holds the
// array ends each element by a walk of its drain, which `fix` writes as it writes the ends of an owner bound to a local.
// So where every use of a typealias `A = Array with T.handle` is a local `let xs = A.create(...)`, and every push into
// such a local is of the owner of a spawn of T bound to a local that its block names no more, the alias is declared
// `Array with T.owner`, the local a `var` (a drain walks a variable), each push gives the owner itself, and each
// `try xs.get(i) otherwise f` takes a handle of the element in place, `(try xs[i] otherwise f).handle`, since an owner is
// not copied out of the array. An owner sends as a handle does, so the sends through the elements stay as they are.

const (
	typealiasWord = "typealias"
	arrayWord     = "Array"
	withWord      = "with"
	createWord    = "create"
	pushWord      = "push"
	getWord       = "get"
	countWord     = "Count"
	asWord        = "as"
	elementIndex  = "ElementIndex"
)

// ownerArray is a local array of handles that the rule may make an array of owners: its declaration's line and the
// lines of its block.
type ownerArray struct {
	name string
	decl int
	end  int
}

// writeOwnerArrays applies the rule to every alias of an array of handles whose uses all qualify.
func writeOwnerArrays(lines []sourceLine) {
	for i := range lines {
		service, ok := handleArrayAlias(lines[i].code)
		if !ok {
			continue
		}
		alias := lines[i].code[1].text
		arrays, ok := ownerArraysOf(lines, i, alias, service)
		if !ok || len(arrays) == 0 {
			continue
		}
		code := lines[i].code
		code[len(code)-1].text = ownerMember
		for _, a := range arrays {
			lines[a.decl].code[0].text = "var"
			for j := a.decl + 1; j < a.end; j++ {
				lines[j].code = ownerArrayUses(lines[j].code, a.name)
			}
		}
	}
}

// handleArrayAlias is the service T of a line `typealias A = Array with T.handle`.
func handleArrayAlias(code []token) (string, bool) {
	if len(code) != 8 || code[0].text != typealiasWord || code[2].text != "=" || code[3].text != arrayWord || code[4].text != withWord || code[6].text != "." || code[7].text != handleMember {
		return "", false
	}
	return code[5].text, true
}

// ownerArraysOf are the locals that the alias declared at line decl is the type of, where every use of the alias is the
// create of one and every use of each one qualifies.
func ownerArraysOf(lines []sourceLine, decl int, alias string, service string) ([]ownerArray, bool) {
	var out []ownerArray
	for j := range lines {
		if j == decl || lines[j].removed {
			continue
		}
		code := lines[j].code
		for k, t := range code {
			if t.kind != tokIdent || t.text != alias || (k > 0 && code[k-1].text == ".") {
				continue
			}
			if k != 3 || len(code) < 7 || (code[0].text != "let" && code[0].text != "var") || code[2].text != "=" || code[4].text != "." || code[5].text != createWord || code[6].text != "(" {
				return nil, false
			}
			a := ownerArray{name: code[1].text, decl: j, end: scopeEnd(lines, j, len(lines[j].indent))}
			if !ownerArrayQualifies(lines, a, service) {
				return nil, false
			}
			out = append(out, a)
		}
	}
	return out, true
}

// ownerArrayQualifies is whether every use of the array in its block is a push of an owner, a get under a try, an index,
// a count or a walk, and it is pushed to at least once.
func ownerArrayQualifies(lines []sourceLine, a ownerArray, service string) bool {
	pushes := 0
	for j := a.decl + 1; j < a.end; j++ {
		code := lines[j].code
		for k, t := range code {
			if t.kind != tokIdent || t.text != a.name || (k > 0 && code[k-1].text == ".") {
				continue
			}
			if k > 0 && code[k-1].text == "in" {
				continue
			}
			if k+1 < len(code) && code[k+1].text == "[" {
				continue
			}
			if k+3 >= len(code) || code[k+1].text != "." || code[k+3].text != "(" {
				return false
			}
			switch code[k+2].text {
			case "count", "isEmpty", "enumerated":
			case getWord:
				if k == 0 || code[k-1].text != "try" || getFallbackEnd(code, k) < 0 {
					return false
				}
			case pushWord:
				owner, ok := pushedOwner(code, k)
				if !ok || !spawnedBefore(lines, a.decl, j, owner, service) || namedAfter(lines, j, len(code), scopeEnd(lines, j, len(lines[j].indent)), owner) {
					return false
				}
				pushes++
			default:
				return false
			}
		}
	}
	return pushes > 0
}

// pushedOwner is the local whose owner the push at k gives, `xs.push(x)` or `xs.push(x.handle)`.
func pushedOwner(code []token, k int) (string, bool) {
	closing := findMatchingParen(code, k+3)
	arg := code[k+4 : max(closing, k+4)]
	if closing != len(code)-1 {
		return "", false
	}
	if len(arg) == 1 && arg[0].kind == tokIdent {
		return arg[0].text, true
	}
	if len(arg) == 3 && arg[0].kind == tokIdent && arg[1].text == "." && arg[2].text == handleMember {
		return arg[0].text, true
	}
	return "", false
}

// spawnedBefore is whether a line between from and at binds name to a spawn of the service.
func spawnedBefore(lines []sourceLine, from int, at int, name string, service string) bool {
	for j := from + 1; j < at; j++ {
		bound, word, ok := spawnBinding(lines[j].code)
		if ok && bound == name && spawnedTypeAfter(lines[j].code, word+1) == service {
			return true
		}
	}
	return false
}

// getFallbackEnd is the index after the fallback of the `try xs.get(i) otherwise f` whose array's name is at k: where its
// line ends or an unmatched closing bracket or a comma closes it; -1 where the get has no otherwise.
func getFallbackEnd(code []token, k int) int {
	closing := findMatchingParen(code, k+3)
	if closing < 0 || closing+1 >= len(code) || code[closing+1].text != "otherwise" {
		return -1
	}
	depth := 0
	for m := closing + 2; m < len(code); m++ {
		switch code[m].text {
		case "(", "[":
			depth++
		case ")", "]":
			if depth == 0 {
				return m
			}
			depth--
		case ",":
			if depth == 0 {
				return m
			}
		}
	}
	return len(code)
}

// ownerArrayUses rewrites the pushes and gets of the array name in a line.
func ownerArrayUses(code []token, name string) []token {
	for k := 0; k+3 < len(code); k++ {
		if code[k].kind != tokIdent || code[k].text != name || (k > 0 && code[k-1].text == ".") || code[k+1].text != "." || code[k+3].text != "(" {
			continue
		}
		switch code[k+2].text {
		case pushWord:
			if owner, ok := pushedOwner(code, k); ok {
				code = append(code[:k+4:k+4], token{kind: tokIdent, text: owner}, token{kind: tokPunct, text: ")"})
			}
		case getWord:
			code = elementHandle(code, k)
		}
	}
	return code
}

// elementHandle writes `(try xs[i as Count] otherwise f).handle` for the `try xs.get(i) otherwise f` whose array's name is
// at k: an index i written `n as ElementIndex` is `n as Count`.
func elementHandle(code []token, k int) []token {
	closing := findMatchingParen(code, k+3)
	end := getFallbackEnd(code, k)
	index := append([]token{}, code[k+4:closing]...)
	if n := len(index); n >= 3 && index[n-2].text == asWord && index[n-1].text == elementIndex {
		index[n-1].text = countWord
	} else {
		index = append(index, token{kind: tokIdent, text: asWord}, token{kind: tokIdent, text: countWord})
	}
	var out []token
	out = append(out, code[:k-1]...)
	out = append(out, token{kind: tokPunct, text: "("}, token{kind: tokIdent, text: "try"}, token{kind: tokIdent, text: code[k].text}, token{kind: tokPunct, text: "["})
	out = append(out, index...)
	out = append(out, token{kind: tokPunct, text: "]"})
	out = append(out, code[closing+1:end]...)
	out = append(out, token{kind: tokPunct, text: ")"}, token{kind: tokPunct, text: "."}, token{kind: tokIdent, text: handleMember})
	return append(out, code[end:]...)
}

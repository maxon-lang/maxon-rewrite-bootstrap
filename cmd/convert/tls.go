package main

import "slices"

// The trust store is not brought over yet (README, "Where it differs from Maxon"): maxon's library loads the system's roots
// (SystemRoots, TrustSource, TrustStore), which will come from a service of their own here, and a program gives a client
// or a listener its roots (RootCertificates, stdlib/net/tls/RootCertificates.maxon). So a converted library file leaves out
// what names the trust store: a union's case that holds one, each arm of a match of `self` on that case in the union's
// methods, and each function and method that names it, and a declaration that only what was left out reached goes with it.

// tlsCases are the cases of a type of another library file that hold what is left out, which minimaxon's declaration lacks:
// an arm of a match of a parameter of the type on one is left out. None is left now.
var tlsCases = map[string][]string{}

// tlsSessionTypes are the types of maxon's trust store, which nothing here declares.
var tlsSessionTypes = []string{"TrustStore", "TrustStoreError", "SystemRoots", "TrustSource"}

// namesTlsSession reports whether the code names a type of the trust store.
func namesTlsSession(code []token) bool {
	return slices.ContainsFunc(code, func(t token) bool { return t.kind == tokIdent && slices.Contains(tlsSessionTypes, t.text) })
}

// dropTlsSessions leaves out what names the trust store in a library file (see above).
func dropTlsSessions(lines []sourceLine) {
	named := map[string]bool{}
	droppedCases := map[string][]string{}
	owner, ownerWord := "", ""
	for i := 0; i < len(lines); i++ {
		l := &lines[i]
		if l.removed || len(l.code) == 0 {
			continue
		}
		if l.indent == "" {
			declIdx := skipModifiers(l.code)
			owner, ownerWord = declaredName(l.code), ""
			if declIdx < len(l.code) {
				ownerWord = l.code[declIdx].text
			}
		}
		declIdx := skipModifiers(l.code)
		isFunction := declIdx+1 < len(l.code) && l.code[declIdx].text == "function"
		switch {
		case isFunction && ownerWord != "interface" && (l.indent == "" || l.indent == "\t"):
			end := memberEnd(lines, i)
			if slices.ContainsFunc(lines[i:end+1], func(m sourceLine) bool { return !m.removed && namesTlsSession(m.code) }) {
				dropLines(lines, commentsAbove(lines, i), end, named)
			}
			i = end
		case l.indent == "\t" && ownerWord == "union" && namesTlsSession(l.code) && l.code[0].kind == tokIdent:
			droppedCases[owner] = append(droppedCases[owner], l.code[0].text)
			dropLines(lines, commentsAbove(lines, i), i, named)
		}
	}
	owner = ""
	var matchedCases []string
	params := map[string]string{}
	for i := range lines {
		l := &lines[i]
		if l.removed || len(l.code) == 0 {
			continue
		}
		if l.indent == "" {
			owner = declaredName(l.code)
		}
		if fn, ok := parameterTypes(l.code); ok {
			params = fn
		}
		if m := findToken(l.code, 0, "match"); m >= 0 && m+1 < len(l.code) && (m == 0 || l.code[0].text == "return") {
			matchedCases = nil
			if subject := l.code[m+1].text; subject == "self" {
				matchedCases = droppedCases[owner]
			} else {
				matchedCases = tlsCases[params[subject]]
			}
			continue
		}
		if slices.Contains(matchedCases, l.code[0].text) && len(l.code) > 1 && (l.code[1].text == "(" || l.code[1].text == "then" || l.code[1].text == "gives") {
			dropLines(lines, i, i, named)
		}
	}
	for dropped := true; dropped; {
		dropped = false
		for i := range lines {
			// Only a top-level declaration goes: a method's name is written by the dropped arms of other types' matches too.
			if lines[i].removed || len(lines[i].code) == 0 || lines[i].indent != "" {
				continue
			}
			first, end, name := reachedOnlyByDropped(lines, i, named)
			if name == "" {
				continue
			}
			dropLines(lines, first, end, named)
			dropped = true
		}
	}
}

// parameterTypes are the names of a function header's parameters with the first word of each one's type, and whether the
// line is a function header.
func parameterTypes(code []token) (map[string]string, bool) {
	fn := skipModifiers(code)
	if fn+1 >= len(code) || code[fn].text != "function" {
		return nil, false
	}
	params := map[string]string{}
	for k := fn + 3; k+1 < len(code); k++ {
		if code[k].kind == tokIdent && code[k+1].kind == tokIdent && (code[k-1].text == "(" || code[k-1].text == ",") {
			params[code[k].text] = code[k+1].text
		}
	}
	return params, true
}

// serviceInterfaces are the interfaces of maxon's TLS that a converted library file declares and that a message reaches
// through HttpClient.send, by their name: each is declared `requires service` here, which maxon's are not, so that a message
// may make an https request (README, "Where it differs from Maxon"). The other interfaces on that path are hand-written.
var serviceInterfaces = []string{"TlsPeerAuthenticator", "TlsClientHelloSource"}

// requireServiceOfTlsInterfaces writes `requires service` after the header of each interface of serviceInterfaces.
func requireServiceOfTlsInterfaces(lines []sourceLine) {
	for i := range lines {
		l := &lines[i]
		if l.removed || l.indent != "" {
			continue
		}
		at := skipModifiers(l.code)
		if at+1 >= len(l.code) || l.code[at].text != "interface" || !slices.Contains(serviceInterfaces, l.code[at+1].text) {
			continue
		}
		if slices.ContainsFunc(l.code, func(t token) bool { return t.text == "requires" }) {
			continue
		}
		l.code = append(l.code, token{kind: tokIdent, text: "requires"}, token{kind: tokIdent, text: "service"})
	}
}

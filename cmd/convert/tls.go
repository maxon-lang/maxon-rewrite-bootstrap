package main

import (
	"path/filepath"
	"slices"
	"strings"
)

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

// hardwareSuiteOrder is the list of default cipher suites of maxon's TLS, which a converted file declares as a constant and
// which minimaxon's library gives as a function of the processor instead (stdlib/net/tls/tlsSuiteOrder.maxon): AES-GCM
// first where the processor has the AES instructions and the carry-less product, ChaCha20 first otherwise, as Go and
// BoringSSL order them (README, "Where it differs from Maxon").
const hardwareSuiteOrder = "tlsDefaultCipherSuites"

// orderSuitesByHardware leaves out the converted declaration of hardwareSuiteOrder, with the comments above it, and makes
// each `tlsDefaultCipherSuites.clone()` a call of the function that takes its place.
func orderSuitesByHardware(lines []sourceLine) {
	for i := range lines {
		l := &lines[i]
		if l.removed {
			continue
		}
		if l.indent == "" && len(l.code) > 0 && topLevelName(l.code) == hardwareSuiteOrder {
			if last, ok := declarationEnd(lines, i); ok {
				for k := commentsAbove(lines, i); k <= last; k++ {
					lines[k].removed = true
				}
			}
			continue
		}
		for at := 0; at+4 < len(l.code); at++ {
			c := l.code
			if c[at].text == hardwareSuiteOrder && c[at+1].text == "." && c[at+2].text == "clone" && c[at+3].text == "(" && c[at+4].text == ")" {
				l.code = append(c[:at+1:at+1], c[at+3:]...)
			}
		}
	}
}

// maxonSuiteOrder is maxon's default order of the cipher suites, ChaCha20 first, as a program sets it with setCipherSuites.
const maxonSuiteOrder = "TlsCipherSuiteArray from [TlsCipherSuite.tls13(Tls13CipherSuite.chaCha20Poly1305Sha256), " +
	"TlsCipherSuite.tls13(Tls13CipherSuite.aes128GcmSha256), TlsCipherSuite.tls13(Tls13CipherSuite.aes256GcmSha384), " +
	"TlsCipherSuite.tls12(Tls12CipherSuite.ecdheEcdsaChaCha20Poly1305Sha256), TlsCipherSuite.tls12(Tls12CipherSuite.ecdheRsaChaCha20Poly1305Sha256), " +
	"TlsCipherSuite.tls12(Tls12CipherSuite.ecdheEcdsaAes128GcmSha256), TlsCipherSuite.tls12(Tls12CipherSuite.ecdheRsaAes128GcmSha256), " +
	"TlsCipherSuite.tls12(Tls12CipherSuite.ecdheEcdsaAes256GcmSha384), TlsCipherSuite.tls12(Tls12CipherSuite.ecdheRsaAes256GcmSha384)]"

// pinMaxonSuites gives maxon's order of the cipher suites to each TlsClientOptions and TlsServerOptions a spec test's
// program makes, where the program reads the suite a handshake settled on (a call of cipherSuite): minimaxon's defaults
// follow the processor, AES-GCM first where it has the AES instructions, where maxon's put ChaCha20 first, and maxon's
// test prints the suite its order gives. A program that reads no suite keeps the defaults.
func pinMaxonSuites(lines []sourceLine) []sourceLine {
	if !slices.ContainsFunc(lines, func(l sourceLine) bool {
		for at := 0; at+1 < len(l.code); at++ {
			if l.code[at].text == "cipherSuite" && l.code[at+1].text == "(" {
				return true
			}
		}
		return false
	}) {
		return lines
	}
	var out []sourceLine
	for _, l := range lines {
		out = append(out, l)
		c := l.code
		if l.removed || len(c) < 6 || (c[0].text != "let" && c[0].text != "var") || c[1].kind != tokIdent || c[2].text != "=" {
			continue
		}
		if (c[3].text != "TlsClientOptions" && c[3].text != "TlsServerOptions") || c[4].text != "." || c[5].text != "create" {
			continue
		}
		c[0].text = "var"
		pin := written(l.indent+"try "+c[1].text+".setCipherSuites("+maxonSuiteOrder+") otherwise panic(\"maxon's order of the cipher suites is refused\")", l.origLine)
		out = append(out, pin...)
	}
	return out
}

// handshakeEntropyGroups are what each converted entropy's forHandshake draws a key pair for, by the file that declares the
// entropy: the client its key shares' groups, which it sends, and the server none, since it uses the one group it chooses.
var handshakeEntropyGroups = map[string]string{
	"TlsClientConfig.maxon": "config . keyShareGroups",
	"TlsServerConfig.maxon": "TlsGroupCodeArray . create ( 0 )",
}

// addHandshakeEntropy puts beside maxon's TlsClientEntropy.fresh and TlsServerEntropy.fresh, which draw a key pair for
// every configured group (tlsFreshSecrets(config.groups)) as maxon's do, a copy of each for the library alone,
// forHandshake, which draws only the pairs a handshake sends at once (handshakeEntropyGroups): the client and the listener
// make their entropy with it, and a pair another group needs, a group a HelloRetryRequest asks for, the server's choice or
// a TLS 1.2 peer's, is drawn where it is needed (tlsSecretDrawn, TlsSession.maxon). A handshake so makes no key pair it
// does not send, and fresh is maxon's.
func addHandshakeEntropy(file string, lines []sourceLine) []sourceLine {
	groups, ok := handshakeEntropyGroups[filepath.Base(file)]
	if !ok {
		return lines
	}
	var out []sourceLine
	for i := 0; i < len(lines); i++ {
		out = append(out, lines[i])
		c := lines[i].code
		if lines[i].removed || len(c) < 4 || c[0].text != "public" || c[1].text != "static" || c[2].text != "function" || c[3].text != "fresh" {
			continue
		}
		last := i
		for last < len(lines) && !(len(lines[last].code) >= 2 && lines[last].code[0].text == "end" && lines[last].code[1].text == "'fresh'") {
			last++
		}
		if last == len(lines) {
			return lines
		}
		out = append(out, lines[i+1:last+1]...)
		blank := sourceLine{blank: true, origLine: lines[last].origLine}
		out = append(out, blank)
		out = append(out, written(lines[i].indent+"// forHandshake is fresh with only the key pairs a handshake sends at once (cmd/convert, addHandshakeEntropy).", lines[i].origLine)...)
		for k := i; k <= last; k++ {
			copied := lines[k]
			copied.code = append([]token{}, lines[k].code...)
			cc := copied.code
			for at := range cc {
				switch {
				case k == i && at == 0:
					cc[at].text = "export"
				case cc[at].text == "fresh":
					cc[at].text = "forHandshake"
				case cc[at].text == "'fresh'":
					cc[at].text = "'forHandshake'"
				}
			}
			copied.code = withHandshakeGroups(cc, groups)
			out = append(out, copied)
		}
		i = last
	}
	return out
}

// withHandshakeGroups is the tokens of a line of fresh with its `tlsFreshSecrets(config.groups)` drawing the groups given.
func withHandshakeGroups(c []token, groups string) []token {
	for at := 0; at+5 < len(c); at++ {
		if c[at].text != "tlsFreshSecrets" || c[at+1].text != "(" || c[at+2].text != "config" || c[at+3].text != "." || c[at+4].text != "groups" || c[at+5].text != ")" {
			continue
		}
		var made []token
		for text := range strings.FieldsSeq(groups) {
			kind := tokIdent
			switch {
			case text == "0":
				kind = tokInt
			case text == "." || text == "(" || text == ")":
				kind = c[at+3].kind
			}
			made = append(made, token{kind: kind, text: text, line: c[at].line})
		}
		return append(append(append([]token{}, c[:at+2]...), made...), c[at+5:]...)
	}
	return c
}

// addLibraryVerifyErrors puts the case of X509VerifyError that minimaxon adds to maxon's, platformRefused (README, "Where it
// differs from Maxon"), into a library file's match that names each of maxon's: before the arm of invalidArgument that
// follows signatureCheckLimitExceeded's, as TlsHandshakeError's tlsVerifyFailure has it, so it maps as that does.
func addLibraryVerifyErrors(file string, lines []sourceLine) []sourceLine {
	if libraryRoot(file) == "" {
		return lines
	}
	var out []sourceLine
	for i, l := range lines {
		c := l.code
		if !l.removed && i > 0 && len(c) >= 2 && c[0].text == "invalidArgument" && (c[1].text == "gives" || c[1].text == "then") {
			p := lines[i-1].code
			if len(p) == 2 && p[0].text == "signatureCheckLimitExceeded" && p[1].text == "or" {
				out = append(out, written(l.indent+"platformRefused or", l.origLine)...)
			}
		}
		out = append(out, l)
	}
	return out
}

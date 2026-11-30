package main

import "slices"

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

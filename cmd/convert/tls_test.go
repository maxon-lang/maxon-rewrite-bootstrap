package main

import (
	"path/filepath"
	"testing"
)

// TestConvertLibraryTrustStore covers what names a trust store in a library file: it is left out, with what only it reached.
func TestConvertLibraryTrustStore(t *testing.T) {
	cases := []struct{ name, file, in, want string }{
		{
			name: "a trust store's case, its arms and the functions that name it go",
			file: "T.maxon",
			in:   "public union T\n\tplain(c Conn)\n\tloaded(s TrustStore)\n\n\tpublic function n() returns Count\n\t\tmatch self 'm'\n\t\t\tplain(c) then return 1\n\t\t\tloaded(s) then return helper(s)\n\t\tend 'm'\n\tend 'n'\nend 'T'\n\nfunction helper(s TrustStore) returns Count\n\treturn inner()\nend 'helper'\n\nfunction inner() returns Count\n\treturn 2\nend 'inner'\n",
			want: "public union T\n\tplain(c Conn)\n\n\tpublic function n() returns Count\n\t\tmatch self 'm'\n\t\t\tplain(c) then return 1\n\t\tend 'm'\n\tend 'n'\nend 'T'\n",
		},
		{
			name: "a function that names the trust store goes",
			file: "P.maxon",
			in:   "public function certificates(installed TrustStore) returns Count\n\treturn 0\nend 'certificates'\n\npublic function kept() returns Count\n\treturn 1\nend 'kept'\n",
			want: "public function kept() returns Count\n\treturn 1\nend 'kept'\n",
		},
	}
	root := filepath.Join(t.TempDir(), "stdlib")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := Convert(filepath.Join(root, tc.file), tc.in, sourceFile)
			if len(res.Warnings) > 0 {
				t.Fatalf("warnings %v:\n%s", res.Warnings, res.Text)
			}
			if res.Text != tc.want {
				t.Fatalf("mismatch:\ngot:\n%q\nwant:\n%q", res.Text, tc.want)
			}
		})
	}
}

// TestConvertLibraryTlsInterfacesRequireService covers the interfaces of maxon's TLS that a message reaches: each is declared
// `requires service`, and another interface is left as it is.
func TestConvertLibraryTlsInterfacesRequireService(t *testing.T) {
	in := "public interface TlsPeerAuthenticator\n\tfunction authenticates() returns bool\nend 'TlsPeerAuthenticator'\n\npublic interface Other\n\tfunction n() returns Count\nend 'Other'\n"
	want := "public interface TlsPeerAuthenticator requires service\n\tfunction authenticates() returns bool\nend 'TlsPeerAuthenticator'\n\npublic interface Other\n\tfunction n() returns Count\nend 'Other'\n"
	res := Convert(filepath.Join(t.TempDir(), "stdlib", "P.maxon"), in, sourceFile)
	if res.Text != want {
		t.Fatalf("mismatch:\ngot:\n%q\nwant:\n%q", res.Text, want)
	}
}

// TestConvertLibraryDefaultSuitesFollowTheProcessor covers the default cipher suites of maxon's TLS: the converted constant
// is left out, with its comment, and each clone of it becomes a call of the library's function that orders them.
func TestConvertLibraryDefaultSuitesFollowTheProcessor(t *testing.T) {
	in := "// The suites.\nlet tlsDefaultCipherSuites = TlsCipherSuiteCodeArray from [0x1303, 0x1301]\n\nfunction make() returns TlsCipherSuiteCodeArray\n\treturn tlsDefaultCipherSuites.clone()\nend 'make'\n"
	want := "function make() returns TlsCipherSuiteCodeArray\n\treturn tlsDefaultCipherSuites()\nend 'make'\n"
	res := Convert(filepath.Join(t.TempDir(), "stdlib", "P.maxon"), in, sourceFile)
	if res.Text != want {
		t.Fatalf("mismatch:\ngot:\n%q\nwant:\n%q", res.Text, want)
	}
}

// TestConvertLibraryEntropyForHandshake covers the entropy of each side: maxon's fresh stays, and a copy for the library,
// forHandshake, draws the client's key shares' pairs and the server's none; another file is left as it is.
func TestConvertLibraryEntropyForHandshake(t *testing.T) {
	fresh := "public type E\n\tpublic static function fresh(config C) returns E throws X\n\t\treturn Self{k: try tlsFreshSecrets(config.groups)}\n\tend 'fresh'\nend 'E'\n"
	copy := func(groups string) string {
		return "public type E\n\tpublic static function fresh(config C) returns E throws X\n\t\treturn Self{k: try tlsFreshSecrets(config.groups)}\n\tend 'fresh'\n\n" +
			"\t// forHandshake is fresh with only the key pairs a handshake sends at once (cmd/convert, addHandshakeEntropy).\n" +
			"\texport static function forHandshake(config C) returns E throws X\n\t\treturn Self{k: try tlsFreshSecrets(" + groups + ")}\n\tend 'forHandshake'\nend 'E'\n"
	}
	cases := []struct{ file, want string }{
		{file: "TlsClientConfig.maxon", want: copy("config.keyShareGroups")},
		{file: "TlsServerConfig.maxon", want: copy("TlsGroupCodeArray.create(0)")},
		{file: "Other.maxon", want: fresh},
	}
	root := filepath.Join(t.TempDir(), "stdlib", "helpers", "tls")
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			res := Convert(filepath.Join(root, tc.file), fresh, sourceFile)
			if res.Text != tc.want {
				t.Fatalf("mismatch:\ngot:\n%q\nwant:\n%q", res.Text, tc.want)
			}
		})
	}
}

// TestConvertLibraryVerifyErrors covers the case minimaxon adds to X509VerifyError: a library file's arm of invalidArgument
// after signatureCheckLimitExceeded's takes platformRefused too, and a program's is left as it is.
func TestConvertLibraryVerifyErrors(t *testing.T) {
	in := "function f(e X509VerifyError) returns Count\n\treturn match e 'm'\n\t\tbadSignature or\n\t\tsignatureCheckLimitExceeded or\n\t\tinvalidArgument gives 1\n\tend 'm'\nend 'f'\n"
	want := "function f(e X509VerifyError) returns Count\n\treturn match e 'm'\n\t\tbadSignature or\n\t\tsignatureCheckLimitExceeded or\n\t\tplatformRefused or\n\t\tinvalidArgument gives 1\n\tend 'm'\nend 'f'\n"
	res := Convert(filepath.Join(t.TempDir(), "stdlib", "helpers", "tls", "TlsHandshakeError.maxon"), in, sourceFile)
	if res.Text != want {
		t.Fatalf("library: mismatch:\ngot:\n%q\nwant:\n%q", res.Text, want)
	}
	if res := Convert(filepath.Join(t.TempDir(), "p.maxon"), in, sourceFile); res.Text != in {
		t.Fatalf("program: mismatch:\ngot:\n%q\nwant:\n%q", res.Text, in)
	}
}

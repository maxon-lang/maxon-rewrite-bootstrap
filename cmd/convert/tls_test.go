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

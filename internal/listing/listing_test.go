package listing

import "testing"

// A directory whose listed files all go to one module maps to it; one whose files go to several maps to none.
func TestDirectoryModules(t *testing.T) {
	entries, err := Parse("files.txt", "helpers/tls/A.maxon net/tls\nhelpers/tls/B.maxon net/tls graduated\nhelpers/crypto/Aes.maxon crypto/aes\nhelpers/crypto/Der.maxon crypto/der\nURL.maxon net/url\n")
	if err != nil {
		t.Fatal(err)
	}
	dirs, modules := DirectoryModules(entries)
	if len(dirs) != 2 || dirs[0] != "." || dirs[1] != "helpers/tls" || modules["helpers/tls"] != "net/tls" || modules["."] != "net/url" {
		t.Fatalf("got %v %v", dirs, modules)
	}
	if _, ok := modules["helpers/crypto"]; ok {
		t.Fatalf("a directory of two modules is mapped: %v", modules)
	}
}

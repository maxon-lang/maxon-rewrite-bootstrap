package main

import (
	"path/filepath"
	"testing"
)

func TestListingMarksAGraduatedFileByItsLastWord(t *testing.T) {
	entries, err := parseStdlibListing("Aes.maxon crypto/aes\nSlot.maxon collections/cell Cell.maxon graduated\nDer.maxon crypto/der graduated\n")
	if err != nil {
		t.Fatal(err)
	}
	want := []stdlibEntry{
		{source: "Aes.maxon", module: "crypto/aes", name: "Aes.maxon"},
		{source: "Slot.maxon", module: "collections/cell", name: "Cell.maxon", graduated: true},
		{source: "Der.maxon", module: "crypto/der", name: "Der.maxon", graduated: true},
	}
	if len(entries) != len(want) {
		t.Fatalf("got %d entries, want %d", len(entries), len(want))
	}
	for i, e := range want {
		if entries[i] != e {
			t.Errorf("line %d: got %+v, want %+v", i+1, entries[i], e)
		}
	}
	if got, want := entries[1].target(), filepath.Join("stdlib", "collections", "cell", "Cell.maxon"); got != want {
		t.Errorf("target: got %s, want %s", got, want)
	}
	if _, err := parseStdlibListing("Aes.maxon crypto/aes Aes.maxon extra graduated\n"); err == nil {
		t.Error("a line of more than a file, a module, a name and the marker was read")
	}
}

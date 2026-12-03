package main

import (
	"bytes"
	"os"
	"testing"
)

func TestGeneratedFilesAreCurrent(t *testing.T) {
	if err := readTable(); err != nil {
		t.Fatal(err)
	}
	want, err := generate()
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range outputs {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), []byte(want)) {
			t.Errorf("%s is not what the Unicode data generates; run `go generate ./internal/textgen`", path)
		}
	}
	ucd, err := generateUcdTables()
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range ucdOutputs {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), []byte("// "+header+"\n"+ucd)) {
			t.Errorf("%s is not what the Unicode data generates; run `go generate ./internal/textgen`", path)
		}
	}
}

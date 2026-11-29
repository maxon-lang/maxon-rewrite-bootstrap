package main

import (
	"bytes"
	"os"
	"testing"
)

func TestGeneratedTableIsCurrent(t *testing.T) {
	want, err := generate()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), []byte(want)) {
		t.Errorf("%s is not what stdlib/files.txt generates; run `go generate ./internal/librarygen`", outputPath)
	}
}

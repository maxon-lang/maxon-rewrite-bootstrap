package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConvertFileBuffersAreBytes(t *testing.T) {
	in := "function read(file __ManagedFile, most Count, managed __ManagedMemory) returns Count\n\tlet buffer = try __ManagedMemory.create(most, 1) otherwise 'made'\n\t\treturn 0\n\tend 'made'\n\treturn try file.readAppending(buffer, most) otherwise 0\nend 'read'\n"
	got := Convert("test.maxon", in, sourceFile).Text
	for _, want := range []string{"managed __ManagedMemory with Byte)", "try ByteMemory.create(most, 1)", "file.readAppending(buffer, most: most)"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}

func TestConvertBareBufferOutsideAFileIsLeft(t *testing.T) {
	in := "function length(managed __ManagedMemory) returns Count\n\treturn 0\nend 'length'\n"
	if got := Convert("test.maxon", in, sourceFile).Text; strings.Contains(got, "with Byte") {
		t.Errorf("a buffer of no file became one of bytes:\n%s", got)
	}
}

// The alias that rewriteFileBuffers writes a create through is the one the library declares beside __ManagedFile.
func TestFileBuffersAliasIsTheLibrarys(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "stdlib", "system", "file", "managedFile.maxon"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "typealias "+fileBuffersAlias+" = __ManagedMemory with Byte") {
		t.Errorf("stdlib/system/file/managedFile.maxon declares no typealias %s of a buffer of bytes", fileBuffersAlias)
	}
}

// A status number is a final status's: the alias starts at 200, and the arm of the informational numbers is dropped.
func TestConvertStatusNumbersAreFinal(t *testing.T) {
	in := "public typealias HttpStatusNumber = int(100 to 999)\n\nfunction of(number HttpStatusNumber) returns Count\n\treturn match number 'which'\n\t\t200 gives 1\n\t\t100 upto 200 or\n\t\t201 to 999 gives 2\n\tend 'which'\nend 'of'\n"
	got := Convert("test.maxon", in, sourceFile).Text
	if !strings.Contains(got, "int(200 to 999)") || strings.Contains(got, "100 upto 200") {
		t.Errorf("the statuses were not narrowed:\n%s", got)
	}
}

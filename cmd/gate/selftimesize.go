package main

import (
	"bytes"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
)

// codeSize is the size in bytes of the code of an executable that the compiler wrote, which the rows of the self compile times
// record. Of a Windows executable it is the virtual size of its .text section, so it is the code and not the padding that the file
// aligns it to; of a macOS one the size of its __text section. A Linux executable of the compiler has no section headers: its code
// is its first executable segment after the file's headers, read from the program headers, with the few bytes that align the
// code's start. Another linker's executable (Go's, which the tests run as) puts other entries before it, a PT_PHDR for one.
func codeSize(path string) (uint64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	switch {
	case bytes.HasPrefix(data, elfMagic):
		return elfCodeSize(data)
	case bytes.HasPrefix(data, peMagic):
		return peCodeSize(data)
	}
	return machoCodeSize(data)
}

var (
	elfMagic = []byte("\x7fELF")
	peMagic  = []byte("MZ")
)

// The places in the header of an ELF file of 64 bits, little endian, that the end of the program headers is read from.
const (
	elfProgramHeadersAt     = 0x20
	elfProgramHeaderSizeAt  = 0x36
	elfProgramHeaderCountAt = 0x38
	elfHeaderBytes          = 0x40
)

func elfCodeSize(data []byte) (uint64, error) {
	if len(data) < elfHeaderBytes {
		return 0, errors.New("an ELF file shorter than its header")
	}
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	headers := binary.LittleEndian.Uint64(data[elfProgramHeadersAt:])
	headersEnd := headers + uint64(binary.LittleEndian.Uint16(data[elfProgramHeaderSizeAt:]))*uint64(binary.LittleEndian.Uint16(data[elfProgramHeaderCountAt:]))
	for _, segment := range f.Progs {
		if segment.Type != elf.PT_LOAD || segment.Flags&elf.PF_X == 0 {
			continue
		}
		// The code's segment starts at the file's first byte, so the headers are in it.
		if segment.Off != 0 {
			return segment.Filesz, nil
		}
		if segment.Filesz < headersEnd {
			return 0, fmt.Errorf("an ELF file whose executable segment (%d bytes) ends inside its headers (%d)", segment.Filesz, headersEnd)
		}
		return segment.Filesz - headersEnd, nil
	}
	return 0, errors.New("an ELF file with no executable segment")
}

func peCodeSize(data []byte) (uint64, error) {
	f, err := pe.NewFile(bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	section := f.Section(".text")
	if section == nil {
		return 0, errors.New("a Windows executable with no .text section")
	}
	return uint64(section.VirtualSize), nil
}

func machoCodeSize(data []byte) (uint64, error) {
	f, err := macho.NewFile(bytes.NewReader(data))
	if err != nil {
		return 0, fmt.Errorf("an executable that is neither ELF, PE nor Mach-O: %w", err)
	}
	section := f.Section("__text")
	if section == nil {
		return 0, errors.New("a Mach-O executable with no __text section")
	}
	return section.Size, nil
}

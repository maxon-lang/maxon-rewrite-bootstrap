package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"strings"

	"minimaxon/internal/lineif"
)

// generalCategoryFile is the file the General_Category table is made from: Unicode 16.0.0.
const generalCategoryFile = "ucd/DerivedGeneralCategory.txt"

const (
	// unassignedCategory is Cn, the category of every code point the data file does not name.
	unassignedCategory = 0
)

// categories are maxon's numbers of the General_Category values (maxon's scripts/unicode/generate_unicode_category.py):
// Cn is 0, and the others follow in the order of their names within each major class.
var categories = []string{
	"Cn",
	"Lu", "Ll", "Lt", "Lm", "Lo",
	"Mn", "Mc", "Me",
	"Nd", "Nl", "No",
	"Pc", "Pd", "Pe", "Pf", "Pi", "Po", "Ps",
	"Sc", "Sk", "Sm", "So",
	"Zs", "Zl", "Zp",
	"Cc", "Cf", "Co", "Cs",
}

// categoryNumber is the number of a General_Category value.
func categoryNumber(name string) (int, bool) {
	for i, c := range categories {
		if c == name {
			return i, true
		}
	}
	return 0, false
}

// readCategories is the category of every code point, from the data file.
func readCategories() ([]byte, error) {
	data, err := os.ReadFile(generalCategoryFile)
	if err != nil {
		return nil, err
	}
	category := make([]byte, codePointCount)
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line, _, _ := strings.Cut(sc.Text(), "#")
		fields := strings.Split(line, ";")
		if len(fields) != 2 {
			continue
		}
		name := strings.TrimSpace(fields[1])
		n, ok := categoryNumber(name)
		if !ok {
			return nil, fmt.Errorf("%s: unknown category %q", generalCategoryFile, name)
		}
		first, last, err := parseRange(strings.TrimSpace(fields[0]))
		if err != nil {
			return nil, fmt.Errorf("%s: %v", generalCategoryFile, err)
		}
		for cp := first; cp <= last; cp++ {
			category[cp] = byte(n)
		}
	}
	return category, sc.Err()
}

const (
	// bmpSize is the number of code points of the Basic Multilingual Plane, which the BMP table has a character for each of.
	bmpSize = 0x10000
	// A supplementary entry packs a range of code points of one category above the BMP into one word, as maxon's
	// ucd_supp.bin does: the first code point in bits 0 to 20, the last in bits 21 to 41 and the category in bits 42 to 46.
	suppEndShift      = 21
	suppCategoryShift = 42
	// suppDigits is the number of characters of a supplementary entry, of tableDigitBits bits each.
	suppDigits = 8
)

// generateUcdTables is the text of the two tables that __Builtins.ucdByteAt and __Builtins.ucdI64At read in the runtime
// (runtime/ucd.maxon), maxon's ucd_bmp.bin and ucd_supp.bin as strings: the General_Category of each code point of the
// BMP, one character a code point, and the sorted ranges of one assigned category above it, one entry a range.
// generateUcdTables is the generated Maxon with its ifs in the single-line form where that says the same (lineif).
func generateUcdTables() (string, error) {
	text, err := generateUcdText()
	return lineif.Write(text), err
}

func generateUcdText() (string, error) {
	category, err := readCategories()
	if err != nil {
		return "", err
	}
	if digit(len(categories)-1) >= digitEscape {
		return "", fmt.Errorf("a category is not one character of the BMP table")
	}
	var bmp strings.Builder
	for cp := range bmpSize {
		bmp.WriteByte(digit(int(category[cp])))
	}
	// maxon's ranges are the lines of the data file that name a category other than Cn, which are the runs of one
	// category: the file gives one line to each run.
	var supp strings.Builder
	entries := 0
	for cp := bmpSize; cp < codePointCount; {
		end := cp
		for end+1 < codePointCount && category[end+1] == category[cp] {
			end++
		}
		if category[cp] != unassignedCategory {
			value := cp | end<<suppEndShift | int(category[cp])<<suppCategoryShift
			if value >= 1<<(suppDigits*tableDigitBits) {
				return "", fmt.Errorf("a supplementary entry does not fit %d digits", suppDigits)
			}
			for d := suppDigits - 1; d >= 0; d-- {
				supp.WriteByte(digit(value >> (d * tableDigitBits) & (1<<tableDigitBits - 1)))
			}
			entries++
		}
		cp = end + 1
	}

	var b strings.Builder
	b.WriteString("\n// strUcdBmpTable is the General_Category of each code point of the Basic Multilingual Plane, maxon's ucd_bmp.bin: the\n" +
		"// character at a code point is the digit of its category, maxon's number of it (Cn 0).\n")
	fmt.Fprintf(&b, "let strUcdBmpTable = \"%s\"\n\n", bmp.String())
	b.WriteString("// strUcdSuppDigits is the number of characters of an entry of strUcdSuppTable, in strTableDigitBits bits a character, the\n" +
		"// first first: the first code point of a range of one category in bits 0 to 20, its last in bits 21 to 41 and the category in\n" +
		"// bits 42 to 46.\n")
	fmt.Fprintf(&b, "let strUcdSuppDigits = %d as Count\n\n", suppDigits)
	fmt.Fprintf(&b, "let strUcdSuppEntryCount = %d as Count\n\n", entries)
	b.WriteString("// strUcdSuppTable is maxon's ucd_supp.bin: the ranges of code points of one assigned category above the BMP, in order.\n")
	fmt.Fprintf(&b, "let strUcdSuppTable = \"%s\"\n", supp.String())
	return b.String(), nil
}

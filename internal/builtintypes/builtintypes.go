// Package builtintypes reads the table of the built-in types, self/ast/builtins_types.tsv, for internal/builtingen, which
// writes self's declarations from it and from its own function rows until its port to gen/. gen/builtin checks the table;
// this reader refuses only a row it cannot read, with the message gen/builtin gives for it.
package builtintypes

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// TablePath is the table's path from the repository's root.
const TablePath = "self/ast/builtins_types.tsv"

// RawSurface is how a door of maxon's raw surface is refused outside the library tiers (E3185), in maxon's words: what it
// is or reaches, and what a program uses instead.
type RawSurface struct {
	What, Instead string
	// Hidden is a method that maxon's library declares without `public`: a call of it from outside the library tiers is
	// maxon's E3008, "function 'Owner.name' is not exported", where any other door is E3185. Only a function row has it.
	Hidden bool
}

// RawType is a type of the raw surface: naming it is one door, and calling a method on a value of it is another.
type RawType struct {
	Named, Methods RawSurface
}

// Prim is a prim row.
type Prim struct {
	Key   string
	Maxon string
}

// RawPrim is a rawPrim row.
type RawPrim struct {
	Key   string
	Named RawSurface
}

// LibraryType is a library row.
type LibraryType struct {
	Name     string
	File     string
	Members  []string
	Named    RawSurface
	OsHandle bool
}

// ThreadBound is a threadBound row.
type ThreadBound struct {
	Name string
	File string
	Tie  string
}

// NativeDrop is a nativeDrop row.
type NativeDrop struct {
	Name  string
	Entry string
}

// AbsentType is an absent row.
type AbsentType struct {
	Name  string
	Named RawSurface
}

// RangedAlias is a ranged row.
type RangedAlias struct {
	Name, Field, Lo, Hi string
	Float               bool
	Bits                int
	Parent              string
}

// ExtraField is an extraField row.
type ExtraField struct {
	Name, Type, Zero string
}

// BuiltinType is a builtin row; Raw is nil for a type every program may name.
type BuiltinType struct {
	Key                            string
	Name                           string
	Params                         []string
	Kind                           string
	Managed, Subscriptable, Shared bool
	Raw                            *RawType
	Keyed                          string
}

// TypeAlias is a typealias row.
type TypeAlias struct {
	Name  string
	Type  string
	Brand string
}

// RecordType is a record row with its field rows.
type RecordType struct {
	Key        string
	Name       string
	Params     []string
	Fields     []string
	Implements []string
	RawCalls   bool
}

// View is a view row.
type View struct {
	Owner, Name, Type string
	Raw               RawSurface
}

// UnionCase is a case row of a union with its payload rows.
type UnionCase struct {
	Name    string
	Const   string
	Payload []string
}

// UnionType is a union row with its cases.
type UnionType struct {
	Key    string
	Name   string
	Params []string
	Cases  []UnionCase
}

// EnumCase is a case row of an enum.
type EnumCase struct {
	Name  string
	Const string
}

// EnumType is an enum row with its cases.
type EnumType struct {
	Key   string
	Name  string
	Cases []EnumCase
}

// Table is every row of the table, each kind in the order of its rows.
type Table struct {
	Prims        []Prim
	RawPrims     []RawPrim
	Libraries    []LibraryType
	ThreadBounds []ThreadBound
	NativeDrops  []NativeDrop
	Absents      []AbsentType
	Ranged       []RangedAlias
	ExtraFields  []ExtraField
	Builtins     []BuiltinType
	Aliases      []TypeAlias
	Records      []RecordType
	Views        []View
	Unions       []UnionType
	Enums        []EnumType
	Capabilities []string
	Markers      []string
}

// Load reads the table from the repository's root, which holds go.mod, above the working directory.
func Load() (Table, error) {
	root, err := repositoryRoot()
	if err != nil {
		return Table{}, err
	}
	text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(TablePath)))
	if err != nil {
		return Table{}, err
	}
	return Parse(string(text))
}

// repositoryRoot is the nearest directory at or above the working directory that holds go.mod.
func repositoryRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		up := filepath.Dir(dir)
		if up == dir {
			return "", errors.New("builtintypes: no go.mod at or above the working directory")
		}
		dir = up
	}
}

// columns is how many columns a row of each kind has.
var columns = map[string]int{"prim": 3, "rawPrim": 4, "library": 7, "threadBound": 4, "nativeDrop": 3, "absent": 4, "ranged": 8,
	"extraField": 4, "builtin": 11, "typealias": 4, "record": 6, "field": 3, "view": 6, "union": 4, "enum": 3, "case": 4,
	"payload": 4, "capability": 2, "marker": 2}

// Parse reads the table's text.
func Parse(text string) (Table, error) {
	var t Table
	// cases is where a case row goes: the union or enum row read last, of either kind.
	cases := ""
	for n, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if err := t.row(strings.Split(line, "\t"), &cases); err != nil {
			return Table{}, fmt.Errorf("%s:%d: %w", TablePath, n+1, err)
		}
	}
	return t, nil
}

func (t *Table) row(cols []string, cases *string) error {
	need, ok := columns[cols[0]]
	if !ok {
		return fmt.Errorf("%q is no kind of row", cols[0])
	}
	if len(cols) != need {
		return fmt.Errorf("a %s row has %d tab-separated columns, found %d", cols[0], need, len(cols))
	}
	switch cols[0] {
	case "prim":
		t.Prims = append(t.Prims, Prim{Key: cols[1], Maxon: cols[2]})
	case "rawPrim":
		t.RawPrims = append(t.RawPrims, RawPrim{Key: cols[1], Named: surface(cols[2], cols[3])})
	case "library":
		osHandle, err := flag(cols[4], "osHandle")
		if err != nil {
			return err
		}
		t.Libraries = append(t.Libraries, LibraryType{Name: cols[1], File: cols[2], Members: words(cols[3]), OsHandle: osHandle, Named: surface(cols[5], cols[6])})
	case "threadBound":
		t.ThreadBounds = append(t.ThreadBounds, ThreadBound{Name: cols[1], File: cols[2], Tie: cols[3]})
	case "nativeDrop":
		t.NativeDrops = append(t.NativeDrops, NativeDrop{Name: cols[1], Entry: cols[2]})
	case "absent":
		t.Absents = append(t.Absents, AbsentType{Name: cols[1], Named: surface(cols[2], cols[3])})
	case "ranged":
		float, err := flag(cols[5], "float")
		if err != nil {
			return err
		}
		bits := 0
		if cols[6] != "-" {
			if bits, err = strconv.Atoi(cols[6]); err != nil || bits <= 0 {
				return fmt.Errorf("%q is not a number", cols[6])
			}
		}
		t.Ranged = append(t.Ranged, RangedAlias{Name: cols[1], Field: cols[2], Lo: cell(cols[3]), Hi: cell(cols[4]), Float: float, Bits: bits, Parent: cell(cols[7])})
	case "extraField":
		t.ExtraFields = append(t.ExtraFields, ExtraField{Name: cols[1], Type: cols[2], Zero: cols[3]})
	case "builtin":
		b := BuiltinType{Key: cols[1], Name: cols[2], Params: words(cols[3]), Kind: cell(cols[4]), Keyed: cell(cols[6])}
		for _, w := range words(cols[5]) {
			switch w {
			case "managed":
				b.Managed = true
			case "subscriptable":
				b.Subscriptable = true
			case "shared":
				b.Shared = true
			default:
				return fmt.Errorf("%q is neither managed, subscriptable nor shared", w)
			}
		}
		if cols[7] != "-" {
			b.Raw = &RawType{Named: surface(cols[7], cols[8]), Methods: surface(cols[9], cols[10])}
		}
		t.Builtins = append(t.Builtins, b)
	case "typealias":
		t.Aliases = append(t.Aliases, TypeAlias{Name: cols[1], Type: cols[2], Brand: cell(cols[3])})
	case "record":
		rawCalls, err := flag(cols[5], "rawCalls")
		if err != nil {
			return err
		}
		t.Records = append(t.Records, RecordType{Key: cols[1], Name: cols[2], Params: words(cols[3]), Implements: words(cols[4]), RawCalls: rawCalls})
	case "field":
		if len(t.Records) == 0 || t.Records[len(t.Records)-1].Key != cols[1] {
			return fmt.Errorf("a field of %s, which is not the record above it", cols[1])
		}
		r := &t.Records[len(t.Records)-1]
		r.Fields = append(r.Fields, cols[2])
	case "view":
		t.Views = append(t.Views, View{Owner: cols[1], Name: cols[2], Type: cols[3], Raw: surface(cols[4], cols[5])})
	case "union":
		t.Unions = append(t.Unions, UnionType{Key: cols[1], Name: cols[2], Params: words(cols[3])})
		*cases = "union"
	case "enum":
		t.Enums = append(t.Enums, EnumType{Key: cols[1], Name: cols[2]})
		*cases = "enum"
	case "case":
		switch {
		case *cases == "union" && t.Unions[len(t.Unions)-1].Key == cols[1]:
			u := &t.Unions[len(t.Unions)-1]
			u.Cases = append(u.Cases, UnionCase{Name: cols[2], Const: cols[3]})
		case *cases == "enum" && t.Enums[len(t.Enums)-1].Key == cols[1]:
			e := &t.Enums[len(t.Enums)-1]
			e.Cases = append(e.Cases, EnumCase{Name: cols[2], Const: cols[3]})
		default:
			return fmt.Errorf("a case of %s, which is not the union or enum above it", cols[1])
		}
	case "payload":
		if *cases != "union" || t.Unions[len(t.Unions)-1].Key != cols[1] || len(t.Unions[len(t.Unions)-1].Cases) == 0 ||
			t.Unions[len(t.Unions)-1].Cases[len(t.Unions[len(t.Unions)-1].Cases)-1].Name != cols[2] {
			return fmt.Errorf("a payload of %s.%s, which is not the union case above it", cols[1], cols[2])
		}
		u := &t.Unions[len(t.Unions)-1]
		c := &u.Cases[len(u.Cases)-1]
		c.Payload = append(c.Payload, cols[3])
	case "capability":
		t.Capabilities = append(t.Capabilities, cols[1])
	case "marker":
		t.Markers = append(t.Markers, cols[1])
	default:
		panic("builtintypes: a kind of row that row does not handle: " + cols[0])
	}
	return nil
}

// surface is the door of two cells, empty where they are -.
func surface(what, instead string) RawSurface {
	return RawSurface{What: cell(what), Instead: cell(instead)}
}

// flag is whether a cell is its word rather than -.
func flag(text, word string) (bool, error) {
	switch text {
	case word:
		return true, nil
	case "-":
		return false, nil
	}
	return false, fmt.Errorf("%q is neither %s nor -", text, word)
}

// cell is a cell of the table, "" where it is -.
func cell(text string) string {
	if text == "-" {
		return ""
	}
	return text
}

// words are the words of a list cell, none where it is -.
func words(text string) []string {
	if text == "-" {
		return nil
	}
	return slices.Clip(strings.Fields(text))
}

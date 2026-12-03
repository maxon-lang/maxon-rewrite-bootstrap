package main

import (
	"fmt"
	"os"

	"minimaxon/internal/builtintypes"
)

// This file is the source of truth for minimaxon's built-in functions: the functions and methods on the built-in types and
// the intrinsic each lowers to. The types themselves are the rows of self/ast/builtins_types.tsv (builtintypes), and the
// runtime entries those intrinsics call the rows of self/ir/runtime_entries.tsv (table_entries.go), which gen/builtin checks. `go generate ./internal/builtingen` writes from
// both the declarations, the enums and the dispatch in self/.
//
// A type in a signature is written as a program spells an instance, with the table's keys as names: a key of
// primTypes, a type row's Key, the parameters of the owner or of the function, Self for the owner's own instance,
// and 'X with Y' for an instance of a generic type of one parameter.

type (
	primType    = builtintypes.Prim
	stdAlias    = builtintypes.RangedAlias
	extraField  = builtintypes.ExtraField
	builtinType = builtintypes.BuiltinType
	rawSurface  = builtintypes.RawSurface
	rawType     = builtintypes.RawType
	typeAlias   = builtintypes.TypeAlias
	recordType  = builtintypes.RecordType
	view        = builtintypes.View
	unionCase   = builtintypes.UnionCase
	unionType   = builtintypes.UnionType
	enumCase    = builtintypes.EnumCase
	enumType    = builtintypes.EnumType
)

// types are the rows of the table of the built-in types.
var types = loadTypes()

// loadTypes reads the table of the built-in types, and stops the generator with the reader's message where it cannot.
func loadTypes() builtintypes.Table {
	t, err := builtintypes.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "builtingen:", err)
		os.Exit(1)
	}
	return t
}

var (
	primTypes          = types.Prims
	rawPrimTypes       = types.RawPrims
	rawLibraryTypes    = types.Libraries
	threadBoundTypes   = types.ThreadBounds
	libraryNativeDrops = types.NativeDrops
	rawAbsentTypes     = types.Absents
	stdAliases         = types.Ranged
	extraFields        = types.ExtraFields
	builtinTypes       = types.Builtins
	typeAliases        = types.Aliases
	recordTypes        = types.Records
	views              = types.Views
	unionTypes         = types.Unions
	enumTypes          = types.Enums
	capabilities       = types.Capabilities
	markers            = types.Markers
)

// function is a built-in function or method.
type function struct {
	// Owner is the Key of the type it is a method of, "String" for a method of String, or "" for a free function.
	Owner  string
	Name   string
	Static bool
	// Self is how a method takes its receiver: "", "mutates" or "consumes".
	Self string
	// Params are "convention name Type", the convention left out when it is let, and "name:" for one that a call labels
	// even where it is the first argument, "name?" for one after the first that a call may also give by its place. A let parameter of an enum row may end in " = case", the case a call that leaves the
	// argument out gives.
	Params []string
	// Result is the type it returns; "" is Void.
	Result string
	// Generic is the type parameter of a free function, "T" or "T Bound".
	Generic string
	// Bounds are bounds on the owner's parameters, "T Bound".
	Bounds []string
	// Throws is the Key of the enum row it throws, which its lowering fails with as a compiled function's code does.
	Throws string
	// Intrinsic is what it lowers to: ast.Intrinsic+Intrinsic, ir's lower+Intrinsic.
	Intrinsic string
	// Lends is whether the method gives a place in its receiver, or a view of a String's bytes, rather than a value, as a
	// function that returns borrowed does.
	Lends bool
	// Place is, for a method that Lends, whether what it lends is a place in its receiver with a word of its own, which it
	// lends with the access its caller has to the receiver, at its address (ast.lendsByAddress), rather than a view.
	Place bool
	// Field is the ast.Builtins field that holds a free function which is not declared by its name, or a method that the
	// checker chooses for a call of the name in place of the one declared by it: an overload by the arguments' form.
	Field string
	// Checked is whether the checker refuses arguments that the signature alone cannot, in check+Intrinsic+Args.
	Checked bool
	// OwnsOperands is whether the lowering evaluates the receiver and arguments itself rather than being given them.
	OwnsOperands bool
	// MayOverlap is whether an argument of a call may name the receiver's place (E3186 otherwise): the lowering takes the
	// arguments' values before it writes the place.
	MayOverlap bool
	// RuntimeOnly is whether only the runtime module may call it (E3152): a raw operation with no runtime between it and
	// the machine.
	RuntimeOnly bool
	// NeedsAvx2 is whether a call needs the function it stands in to be at level avx2 (E3982): the 256-bit vector operations,
	// whose instructions fault on a processor without AVX2.
	NeedsAvx2 bool
	// Instead is what a program calls in place of a static function of a record whose calls are raw (RawCalls), which
	// E3185 names.
	Instead string
	// Raw makes a method a door of maxon's raw surface, which only the library tiers may call (E3185).
	Raw *rawSurface
	// Requires is what a call must have proved for it to leave through no failure exit: one of requirements, argument 0
	// below the receiver's count, the receiver not empty, or a run of its arguments inside the count. Like Count and Measure it is a fact about the intrinsic, so the
	// rows of one intrinsic that say it say the same, and a row that leaves it out takes what another row of the intrinsic
	// says, or none.
	Requires string
	// Count is what the call does to the receiver's count, one of countEffects. Left out, a method that mutates or consumes
	// its receiver changes the count in a way nothing is known of, and any other row keeps it; so an omission costs a
	// proof and never soundness. A row that does not mutate its receiver may not say it changes the count.
	Count string
	// Measure is what the call reads of the receiver's count, one of measures: its value, whether it is 0, or a length of
	// the receiver that the analysis does not follow as a place but knows lies below the count any buffer reaches.
	Measure string
	// Width is how many elements the access covers from its argument 0 on, which requiresRoom needs inside the count: a word
	// read of 8 bytes needs argument 0 + 8 at most the count. Left out it is 1, the one element that the other requirements
	// are about; only a requiresRoom row may say it. Like Requires it is a fact about the intrinsic.
	Width int
	// Proven is the Field of the row that does what this row does where the call has proved Requires: the same method of
	// the same type, with no Throws.
	Proven string
	// Spans names the entry (an entry's Name) that every call of the row goes to, which takes each argument of a let array
	// parameter as a span: the lowering gives a view (ArrayView with the array's element) as its array, start and count, and
	// an array as its box, 0 and its count. spansInline is a row lowered in line, which reads a view's run where it lies.
	Spans string
	// Whole are the let array parameters of a row with Spans that its span entry takes whole, as an array's
	// box, and so that take no view: AES-GCM's key block, which aesGcmInit makes and whose length gives the round count.
	Whole []int
}

// noPublicReplacement is the Instead of a static function of a record whose calls are raw that no program calls anything in
// place of, which E3185 says in maxon's words (check.rawCallReplacement).
const noPublicReplacement = "it has no public replacement"

// spansInline is the Spans of a row whose lowering reads a view argument in line, with no entry of its own.
const spansInline = "inline"

// The values of the columns of a function row that say what a call needs and does to a count. Each is the lowerCamelCase
// spelling of a case of the enum the generator writes for it, with the column's prefix.
const (
	requiresNone       = "none"
	requiresIndexBelow = "indexBelow"
	requiresNonEmpty   = "nonEmpty"
	// requiresRoom is argument 0 plus the row's Width at most the receiver's count: the elements that the access covers
	// are all inside it.
	requiresRoom = "room"
	// requiresRange is a run from argument 0 up to argument 1 inside the receiver's count: argument 0 at least 0, argument 0
	// at most argument 1, and argument 1 at most the count.
	requiresRange = "range"

	countKeep      = "keep"
	countGrow      = "grow"
	countGrowOne   = "growOne"
	countShrink    = "shrink"
	countShrinkOne = "shrinkOne"
	countChange    = "change"

	measureNone    = "none"
	measureCount   = "count"
	measureIsEmpty = "isEmpty"
	measureLength  = "length"
)

// requirements, countEffects and measures are the values of the columns, in the order of their enums.
var (
	requirements = []string{requiresNone, requiresIndexBelow, requiresNonEmpty, requiresRoom, requiresRange}
	countEffects = []string{countKeep, countGrow, countGrowOne, countShrink, countShrinkOne, countChange}
	measures     = []string{measureNone, measureCount, measureIsEmpty, measureLength}
)

// synthesizedIntrinsics are what the methods that the checker gives a declaration of the program lower to, which no row
// declares: a payload-free enum's hash() and equals(other), on its ordinal (check/enums.maxon), and the static
// fromRawValue(raw) of an enum whose cases write raw values or none, and the static fromName(name) of an enum or a union
// (check/enumlookup.maxon).
var synthesizedIntrinsics = []string{"EnumHash", "EnumEquals", "EnumFromRawValue", "EnumFromName"}

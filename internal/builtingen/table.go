package main

import (
	"fmt"
	"os"
	"slices"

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

// maxImportArgs is the most words a DLL import of the runtime takes: CreateProcessA's ten.
const maxImportArgs = 10

// maxHostArgs is the most words a DLL function that the runtime found by its name takes: NtCreateFile's eleven.
const maxHostArgs = 11

var functions = append(slices.Clone(tableFunctions), rawFunctions()...)

// rawFunctions are the __Raw intrinsics (runtime/README.md). An address and a word are a Count, the unsigned 64-bit
// word; a load gives the bytes zero-extended and a store keeps the low bytes of its value. A DLL import is called by its
// name, a string literal, with one row for each number of word arguments, since a row has a fixed signature.
func rawFunctions() []function {
	raw := func(name string, params []string, result, intrinsic string) function {
		return function{Owner: "Raw", Name: name, Static: true, Params: params, Result: result, Intrinsic: intrinsic, RuntimeOnly: true}
	}
	// raw256 is a 256-bit vector operation, which only a function at level avx2 may use (E3982).
	raw256 := func(name string, params []string, result, intrinsic string) function {
		f := raw(name, params, result, intrinsic)
		f.NeedsAvx2 = true
		return f
	}
	// An operand that is a place, or a literal that the lowering reads as text, is not a value the caller evaluates.
	own := func(f function) function {
		f.OwnsOperands = true
		return f
	}
	checked := func(f function) function {
		f.Checked = true
		return f
	}
	at := []string{"address Count", "offset Count"}
	fs := []function{
		raw("loadByte", at, "Byte", "RawLoad8"),
		raw("loadWord16", at, "Count", "RawLoad16"),
		raw("loadWord32", at, "Count", "RawLoad32"),
		raw("loadWord", at, "Count", "RawLoad64"),
		raw("storeByte", append(slices.Clone(at), "value Byte"), "", "RawStore8"),
		raw("storeWord16", append(slices.Clone(at), "value Count"), "", "RawStore16"),
		raw("storeWord32", append(slices.Clone(at), "value Count"), "", "RawStore32"),
		raw("storeWord", append(slices.Clone(at), "value Count"), "", "RawStore64"),
		// The ordered word accesses are how a word that another thread reads or writes without a lock is handed over: an
		// acquire load is done before every access after it, and a release store after every access before it.
		raw("loadAcquire", at, "Count", "RawLoadAcquire"),
		raw("storeRelease", append(slices.Clone(at), "value Count"), "", "RawStoreRelease"),
		raw("wrappingAdd", []string{"left Count", "right Count"}, "Count", "RawWrappingAdd"),
		raw("wrappingSub", []string{"left Count", "right Count"}, "Count", "RawWrappingSub"),
		// mulHigh is the high word of the 128-bit product of two words of no sign, which the hash's fold is made of.
		raw("mulHigh", []string{"left Count", "right Count"}, "Count", "RawMulHigh"),
		own(raw("addressOf", []string{"mutates word Count"}, "Count", "RawAddressOf")),
		// The String operations that say nothing of its layout, which the compiler compiling the runtime lays out as it
		// lays out a String, so one runtime source serves the compiler of either layout (the seed's among them): the
		// address of a borrowed string's first byte, its length in bytes and whether each byte is known to be below
		// 0x80 (false where nothing says so); room for a number of bytes that a String will own, which no String
		// took until stringOf, and its free when none does; the String that owns the room, of its first bytes, ascii saying
		// that each is below 0x80; the bytes a String takes in memory, an element of an array of strings; that String
		// stored in memory; and the first byte and the length of a String held in memory, which stays there.
		raw("stringBytes", []string{"text String"}, "Count", "RawStringBytes"),
		raw("stringLength", []string{"text String"}, "Count", "RawStringLength"),
		raw("stringAscii", []string{"text String"}, "Bool", "RawStringAscii"),
		raw("stringRoom", []string{"capacity Count"}, "Count", "RawStringRoom"),
		raw("freeStringRoom", []string{"bytes Count"}, "", "RawFreeStringRoom"),
		raw("stringOf", []string{"bytes Count", "length Count", "ascii Bool"}, "String", "RawStringOf"),
		raw("stringSize", nil, "Count", "RawStringSize"),
		raw("storeString", append(slices.Clone(at), "bytes Count", "length Count", "ascii Bool"), "", "RawStoreString"),
		raw("stringBytesAt", at, "Count", "RawStringBytesAt"),
		raw("stringLengthAt", at, "Count", "RawStringLengthAt"),
		// The two words of a String as they are, and the String of two words, which only the runtime's source that knows
		// a String that holds its bytes in its words (runtime/inline.maxon) and a Character's (runtime/characters.maxon) say.
		raw("stringFirstWord", []string{"text String"}, "Count", "RawStringFirstWord"),
		raw("stringSecondWord", []string{"text String"}, "Count", "RawStringSecondWord"),
		raw("stringOfWords", []string{"first Count", "second Count"}, "String", "RawStringOfWords"),
		// The 128-bit vectors (the IR's vector operations): 16 bytes loaded from and stored at an address, which need no
		// alignment, made of zeros or of two words (low, high), and a word taken out by its lane, 0 or 1. The bitwise
		// operations, the sum of each 32-bit lane and of each 64-bit lane, and the bytes of left picked by those of right (a byte below 16 picks,
		// one of 128 or more gives 0, and right holds no other). The shifts of the whole vector by bytes, 1 to 15, toward its
		// high end (up) or its low end (down), of each 64-bit lane by bits, 1 to 63, and of each 32-bit lane by bits, 1 to 31. A lane
		// and a shift are constants.
		raw("vectorLoad", at, "Vector128", "RawVectorLoad"),
		raw("vectorStore", append(slices.Clone(at), "value Vector128"), "", "RawVectorStore"),
		raw("vectorZero", nil, "Vector128", "RawVectorZero"),
		raw("vectorOfWords", []string{"low Count", "high Count"}, "Vector128", "RawVectorOfWords"),
		raw("vectorWord", []string{"value Vector128", "lane Count"}, "Count", "RawVectorWord"),
		raw("vectorXor", []string{"left Vector128", "right Vector128"}, "Vector128", "RawVectorXor"),
		raw("vectorAnd", []string{"left Vector128", "right Vector128"}, "Vector128", "RawVectorAnd"),
		raw("vectorOr", []string{"left Vector128", "right Vector128"}, "Vector128", "RawVectorOr"),
		raw("vectorAddLanes32", []string{"left Vector128", "right Vector128"}, "Vector128", "RawVectorAddLanes32"),
		raw("vectorAddLanes64", []string{"left Vector128", "right Vector128"}, "Vector128", "RawVectorAddLanes64"),
		// The search of bytes: compareBytesEqual gives a vector whose byte is 255 where the bytes of left and right at its
		// place are equal and 0 where they are not (pcmpeqb, cmeq .16b), and matchMask a word of the bytes it made 255: a run
		// of matchStride() bits for each, the low bits for byte 0 (x64 pmovmskb: 1 bit; arm64 shrn by 4 of the 16-bit lanes
		// and fmov: 4 bits), all set for a byte of 255 and all clear for one of 0. It is defined for the result of
		// compareBytesEqual alone, whose bytes are each 0 or 255. The lowest match is trailingZeros(mask) / stride, and one
		// match is cleared by mask and not (unit shl bit), unit being (1 shl stride) - 1.
		raw("vectorCompareBytesEqual", []string{"left Vector128", "right Vector128"}, "Vector128", "RawVectorCompareBytesEqual"),
		raw("vectorMatchMask", []string{"value Vector128"}, "Count", "RawVectorMatchMask"),
		raw("vectorMatchStride", nil, "MatchStride", "RawVectorMatchStride"),
		raw("vectorShuffleBytes", []string{"value Vector128", "picks Vector128"}, "Vector128", "RawVectorShuffleBytes"),
		raw("vectorShiftBytesUp", []string{"value Vector128", "bytes Count"}, "Vector128", "RawVectorShiftBytesUp"),
		raw("vectorShiftBytesDown", []string{"value Vector128", "bytes Count"}, "Vector128", "RawVectorShiftBytesDown"),
		raw("vectorShiftLanesLeft", []string{"value Vector128", "bits Count"}, "Vector128", "RawVectorShiftLanesLeft"),
		raw("vectorShiftLanesRight", []string{"value Vector128", "bits Count"}, "Vector128", "RawVectorShiftLanesRight"),
		raw("vectorShiftLanes32Left", []string{"value Vector128", "bits Count"}, "Vector128", "RawVectorShiftLanes32Left"),
		raw("vectorShiftLanes32Right", []string{"value Vector128", "bits Count"}, "Vector128", "RawVectorShiftLanes32Right"),
		// The shuffles by a constant: of the 32-bit lanes of one vector, lane i the one that bits 2i and 2i + 1 of order
		// name (x64's pshufd); the 16 bytes from byte `bytes` on, 1 to 15, of low and then high (palignr, ext); and the 16-bit
		// lanes of right where bit i of mask is set and of left where it is clear (pblendw).
		raw("vectorShuffleDwords", []string{"value Vector128", "order Count"}, "Vector128", "RawVectorShuffleDwords"),
		raw("vectorAlignBytes", []string{"high Vector128", "low Vector128", "bytes Count"}, "Vector128", "RawVectorAlignBytes"),
		raw("vectorBlendWords", []string{"left Vector128", "right Vector128", "mask Count"}, "Vector128", "RawVectorBlendWords"),
		// The 256-bit vectors of AVX2 (the same IR operations on registers of kind kindVector256), which a function at level avx2
		// alone may use (the checker holds each to the marker __Raw.avx2Level()) and only x64 has. The rows are those that the SHA-256
		// and SHA-512 routines of AVX2 are written with (Go's crypto/internal/fips140/sha256 and sha512 for amd64) and the search of bytes;
		// a row is added with its first user. A 256-bit operation acts on each 128-bit half of its operands by itself, as the instructions do: so the
		// per-lane operations (the bitwise ones, the sums, the shifts of lanes) are the 128-bit operation of the same name on both
		// halves, and the shuffles of bytes and of 32-bit lanes and the alignment of bytes take the same constant for each half and
		// move bytes within it. vector256Load and Store move 32 bytes at any address; OfWords is lane 0 to 3 from the low end; Broadcast128
		// is a 128-bit vector in both halves (vinserti128, or vbroadcasti128 of a constant). BlendDwords is the 32-bit lanes of right
		// where a bit of mask (below 256) is set and of left where it is clear (vpblendd), and Permute128 crosses the halves: each of
		// its halves is one of the four of left and right that select names as vperm2i128's immediate does (bits 0 and 1 for the low
		// half and 4 and 5 for the high, 0 left's low half, 1 left's high, 2 right's low, 3 right's high, and bit 3 or bit 7 zeroing
		// the half).
		raw256("vector256Load", at, "Vector256", "RawVector256Load"),
		raw256("vector256Store", append(slices.Clone(at), "value Vector256"), "", "RawVector256Store"),
		raw256("vector256OfWords", []string{"w0 Count", "w1 Count", "w2 Count", "w3 Count"}, "Vector256", "RawVector256OfWords"),
		raw256("vector256Xor", []string{"left Vector256", "right Vector256"}, "Vector256", "RawVector256Xor"),
		raw256("vector256And", []string{"left Vector256", "right Vector256"}, "Vector256", "RawVector256And"),
		raw256("vector256Or", []string{"left Vector256", "right Vector256"}, "Vector256", "RawVector256Or"),
		// The search of bytes on 32 bytes at a time, as vectorCompareBytesEqual and vectorMatchMask are on 16 (vpcmpeqb ymm; vpmovmskb
		// ymm, whose mask holds one bit a byte, the stride that vectorMatchStride() gives x64, in its low 32 bits). The byte that a
		// search looks for is spread over the 32 bytes by vector256OfWords, four equal words.
		raw256("vector256CompareBytesEqual", []string{"left Vector256", "right Vector256"}, "Vector256", "RawVector256CompareBytesEqual"),
		raw256("vector256MatchMask", []string{"value Vector256"}, "Count", "RawVector256MatchMask"),
		raw256("vector256AddLanes32", []string{"left Vector256", "right Vector256"}, "Vector256", "RawVector256AddLanes32"),
		raw256("vector256AddLanes64", []string{"left Vector256", "right Vector256"}, "Vector256", "RawVector256AddLanes64"),
		raw256("vector256ShiftLanes32Left", []string{"value Vector256", "bits Count"}, "Vector256", "RawVector256ShiftLanes32Left"),
		raw256("vector256ShiftLanes32Right", []string{"value Vector256", "bits Count"}, "Vector256", "RawVector256ShiftLanes32Right"),
		raw256("vector256ShiftLanesLeft", []string{"value Vector256", "bits Count"}, "Vector256", "RawVector256ShiftLanesLeft"),
		raw256("vector256ShiftLanesRight", []string{"value Vector256", "bits Count"}, "Vector256", "RawVector256ShiftLanesRight"),
		raw256("vector256ShuffleBytes", []string{"value Vector256", "picks Vector256"}, "Vector256", "RawVector256ShuffleBytes"),
		raw256("vector256ShuffleDwords", []string{"value Vector256", "order Count"}, "Vector256", "RawVector256ShuffleDwords"),
		raw256("vector256AlignBytes", []string{"high Vector256", "low Vector256", "bytes Count"}, "Vector256", "RawVector256AlignBytes"),
		raw256("vector256BlendDwords", []string{"left Vector256", "right Vector256", "mask Count"}, "Vector256", "RawVector256BlendDwords"),
		raw256("vector256Permute128", []string{"left Vector256", "right Vector256", "select Count"}, "Vector256", "RawVector256Permute128"),
		raw256("vector256Broadcast128", []string{"value Vector128"}, "Vector256", "RawVector256Broadcast128"),
		// The AES rounds as x64's instructions do them, on both targets: a round (ShiftRows, SubBytes, MixColumns, then the
		// key), the last one (with no MixColumns), their inverses, and InvMixColumns, which makes a decryption key of an
		// encryption one. The carry-less product of a 64-bit lane of left and one of right, select 0x00, 0x01, 0x10 or 0x11
		// as pclmulqdq's immediate picks them.
		raw("vectorAesEncrypt", []string{"state Vector128", "key Vector128"}, "Vector128", "RawVectorAesEncrypt"),
		raw("vectorAesEncryptLast", []string{"state Vector128", "key Vector128"}, "Vector128", "RawVectorAesEncryptLast"),
		raw("vectorAesDecrypt", []string{"state Vector128", "key Vector128"}, "Vector128", "RawVectorAesDecrypt"),
		raw("vectorAesDecryptLast", []string{"state Vector128", "key Vector128"}, "Vector128", "RawVectorAesDecryptLast"),
		raw("vectorAesInverseMix", []string{"value Vector128"}, "Vector128", "RawVectorAesInverseMix"),
		raw("vectorClmul", []string{"left Vector128", "right Vector128", "select Count"}, "Vector128", "RawVectorClmul"),
		// arm64's own AES instructions, which only its back end has: aese and aesd (the key first, then ShiftRows and
		// SubBytes or their inverses) and aesmc (MixColumns).
		raw("vectorAese", []string{"state Vector128", "key Vector128"}, "Vector128", "RawVectorAese"),
		raw("vectorAesd", []string{"state Vector128", "key Vector128"}, "Vector128", "RawVectorAesd"),
		raw("vectorAesmc", []string{"value Vector128"}, "Vector128", "RawVectorAesmc"),
		// The SHA-256 instructions of each target, which only its back end has: x64's sha256rnds2 (two rounds of the state's
		// C, D, G, H with its A, B, E, F and two message words with their constants in the low half of words), sha256msg1 and
		// sha256msg2; arm64's sha256h, sha256h2, sha256su0 and sha256su1.
		raw("vectorSha256Rounds2", []string{"state Vector128", "other Vector128", "words Vector128"}, "Vector128", "RawVectorSha256Rounds2"),
		raw("vectorSha256Message1", []string{"left Vector128", "right Vector128"}, "Vector128", "RawVectorSha256Message1"),
		raw("vectorSha256Message2", []string{"left Vector128", "right Vector128"}, "Vector128", "RawVectorSha256Message2"),
		raw("vectorSha256H", []string{"abcd Vector128", "efgh Vector128", "words Vector128"}, "Vector128", "RawVectorSha256H"),
		raw("vectorSha256H2", []string{"efgh Vector128", "abcd Vector128", "words Vector128"}, "Vector128", "RawVectorSha256H2"),
		raw("vectorSha256Su0", []string{"first Vector128", "second Vector128"}, "Vector128", "RawVectorSha256Su0"),
		raw("vectorSha256Su1", []string{"first Vector128", "third Vector128", "fourth Vector128"}, "Vector128", "RawVectorSha256Su1"),
		// The SHA-1 instructions of each target, which only its back end has. x64's sha1rnds4 (four rounds of the state's A to D,
		// A in the highest 32-bit lane, with the four words of `words`, whose highest lane has E added, by the round function
		// `logic` names: 0 choose, 1 parity, 2 majority, 3 parity), sha1nexte (the vector right with its highest lane
		// increased by left's rotated left by 30: the E of the next four rounds), sha1msg1 and sha1msg2. arm64's sha1c, sha1p and
		// sha1m (four rounds by choose, parity and majority of the state's A to D, A in the lowest lane, with E in the lowest
		// lane of a vector and four words), sha1h (lane 0 rotated left by 30, the other lanes zero: the E of the next four
		// rounds), sha1su0 and sha1su1.
		raw("vectorSha1Rounds4", []string{"state Vector128", "words Vector128", "logic Count"}, "Vector128", "RawVectorSha1Rounds4"),
		raw("vectorSha1NextE", []string{"left Vector128", "right Vector128"}, "Vector128", "RawVectorSha1NextE"),
		raw("vectorSha1Message1", []string{"left Vector128", "right Vector128"}, "Vector128", "RawVectorSha1Message1"),
		raw("vectorSha1Message2", []string{"left Vector128", "right Vector128"}, "Vector128", "RawVectorSha1Message2"),
		raw("vectorSha1C", []string{"abcd Vector128", "e Vector128", "words Vector128"}, "Vector128", "RawVectorSha1C"),
		raw("vectorSha1P", []string{"abcd Vector128", "e Vector128", "words Vector128"}, "Vector128", "RawVectorSha1P"),
		raw("vectorSha1M", []string{"abcd Vector128", "e Vector128", "words Vector128"}, "Vector128", "RawVectorSha1M"),
		raw("vectorSha1H", []string{"value Vector128"}, "Vector128", "RawVectorSha1H"),
		raw("vectorSha1Su0", []string{"first Vector128", "second Vector128", "third Vector128"}, "Vector128", "RawVectorSha1Su0"),
		raw("vectorSha1Su1", []string{"first Vector128", "second Vector128"}, "Vector128", "RawVectorSha1Su1"),
		// arm64's SHA-512 instructions (FEAT_SHA512), which only its back end has, in their operands' order: sha512h (Qd, the
		// state's g and h with the round's words and constants added, Qn its f and g, Vm its d and e), sha512h2 (Qd that
		// result, Qn the state's c and d, Vm its a and b), sha512su0 (Vd the schedule's two words it extends, Vn the next two)
		// and sha512su1 (Vd sha512su0's result, Vn the schedule's words 14 and 15, Vm its words 9 and 10).
		raw("vectorSha512H", []string{"gh Vector128", "fg Vector128", "de Vector128"}, "Vector128", "RawVectorSha512H"),
		raw("vectorSha512H2", []string{"sum Vector128", "cd Vector128", "ab Vector128"}, "Vector128", "RawVectorSha512H2"),
		raw("vectorSha512Su0", []string{"first Vector128", "second Vector128"}, "Vector128", "RawVectorSha512Su0"),
		raw("vectorSha512Su1", []string{"first Vector128", "last Vector128", "middle Vector128"}, "Vector128", "RawVectorSha512Su1"),
		// x64's cpuid of a leaf and a subleaf, the word of the register a constant names (0 eax, 1 ebx, 2 ecx, 3 edx), and
		// the word of the data that the runtime keeps what it found of the processor's features in, 0 until it looks.
		raw("cpuid", []string{"leaf Count", "subleaf Count", "register Count"}, "Count", "RawCpuid"),
		raw("cpuFeaturesAddress", nil, "Count", "RawCpuFeaturesAddress"),
		// x64's xgetbv of the extended control register a Count names (the operating system's saved state, which cpuid's
		// OSXSAVE bit must say it keeps first), the word of eax; and the marker of a function at level avx2, a call that
		// makes no code and stands first in a function's body (README, "CPU levels"), whose instruction selection may then use
		// BMI1, BMI2 and AVX2.
		raw("xgetbv", []string{"index Count"}, "Count", "RawXgetbv"),
		raw("avx2Level", nil, "", "RawAvx2Level"),
		// frameBuffer is the address of bytes bytes (a constant, 1 to 4096) of the calling function's own frame, which lives
		// until the function returns, with no allocation or free: the same area at every run of the call, and an area of its
		// own for each call of the function, a recursion's among them. Its bytes are not zeroed at the start. frameBufferWiped
		// is the same area, overwritten with zeros before the function returns by any way out, a throw among them, which no
		// optimization removes: the place of key material.
		raw("frameBuffer", []string{"bytes Count"}, "Count", "RawFrameBuffer"),
		raw("frameBufferWiped", []string{"bytes Count"}, "Count", "RawFrameBufferWiped"),
		raw("heapAddress", nil, "Count", "RawHeapAddress"),
		raw("stdoutAddress", nil, "Count", "RawStdoutAddress"),
		raw("stderrAddress", nil, "Count", "RawStderrAddress"),
		// The atomic operations are full fences and give the word they found at the address.
		raw("atomicAdd", append(slices.Clone(at), "value Count"), "Count", "RawAtomicAdd"),
		raw("atomicExchange", append(slices.Clone(at), "value Count"), "Count", "RawAtomicExchange"),
		raw("compareExchange", append(slices.Clone(at), "expected Count", "desired Count"), "Count", "RawCompareExchange"),
		raw("spinPause", nil, "", "RawSpinPause"),
		// copyBytes copies count bytes from source to target with the copy routines' copy (rCopyBytes): count is above 0
		// (a caller with nothing to copy does not call), and the two do not overlap, so a move within one buffer, as an
		// array's gaps are moved, is not one.
		raw("copyBytes", []string{"source Count", "target Count", "count Count"}, "", "RawCopyBytes"),
		raw("threadContext", nil, "Count", "RawThreadContext"),
		// callCode1 calls the code at an address with one word, as a behaviour's thunk is called with its record.
		raw("callCode1", []string{"code Count", "arg1 Count"}, "Count", "RawCallCode"),
		raw("threadStartAddress", nil, "Count", "RawThreadStartAddress"),
		// The addresses of the code of the entry stub that green threads switch and are stopped through, which only a
		// callCode1 or the registers of a stack the runtime seeds reach, and of the link's table of preemptible code.
		raw("stackSwitchAddress", nil, "Count", "RawStackSwitchAddress"),
		raw("greenStartAddress", nil, "Count", "RawGreenStartAddress"),
		raw("asyncPreemptAddress", nil, "Count", "RawAsyncPreemptAddress"),
		raw("preemptibleCodeAddress", nil, "Count", "RawPreemptibleCodeAddress"),
		// calleeStackDepth is the most of the stack that the calls of the function it is written in may take below its stack
		// pointer, which the link finds from the frames of the functions they reach; wipeStack zeroes the vector registers the
		// internal convention lets a call change and then that many bytes below the caller's stack pointer, but none below
		// floor (rt.stackWipe), which leaves nothing of the calls' scratch behind.
		raw("calleeStackDepth", nil, "Count", "RawCalleeStackDepth"),
		raw("wipeStack", []string{"bytes Count", "floor Count"}, "", "RawWipeStack"),
		// storeVectorRegisters stores the vector registers the internal convention lets a call change at an address, sixteen
		// bytes each, and gives how many (rt.vectorRegistersStore): a test reads through it that a wipe zeroed them.
		raw("storeVectorRegisters", []string{"at Count"}, "Count", "RawStoreVectorRegisters"),
		// codeAddress is the address of the code of the function of the runtime that a string literal names, which takes
		// one word: the run of a behaviour's record that a test of the scheduler builds by hand.
		checked(own(raw("codeAddress", []string{"name String"}, "Count", "RawCodeAddress"))),
	}
	// callHostN calls the code at an address with N words by the host convention, Win64, as an import is called: a DLL
	// function the import table does not name, which the runtime found by its name.
	for n := 0; n <= maxHostArgs; n++ {
		params := []string{"code Count"}
		for i := 1; i <= n; i++ {
			params = append(params, fmt.Sprintf("arg%d Count", i))
		}
		fs = append(fs, raw(fmt.Sprintf("callHost%d", n), params, "Count", "RawCallHost"))
	}
	for n := 0; n <= maxImportArgs; n++ {
		params := []string{"name String"}
		for i := 1; i <= n; i++ {
			params = append(params, fmt.Sprintf("arg%d Count", i))
		}
		f := raw(fmt.Sprintf("callImport%d", n), params, "Count", "RawCallImport")
		f.Checked = true
		fs = append(fs, own(f))
	}
	// A system call of a target whose programs call the kernel themselves takes its number and up to maxSyscallArgs
	// words, and gives what the kernel returns: a negative errno, as a word, when it failed.
	for n := 0; n <= maxSyscallArgs; n++ {
		params := []string{"number Count"}
		for i := 1; i <= n; i++ {
			params = append(params, fmt.Sprintf("arg%d Count", i))
		}
		fs = append(fs, raw(fmt.Sprintf("syscall%d", n), params, "Count", "RawSyscall"))
	}
	// processStartAddress is the address of the global where the entry of a Linux executable keeps the stack pointer the
	// kernel started the process with, which points at the argument count, the arguments and the environment.
	fs = append(fs, raw("processStartAddress", nil, "Count", "RawProcessStartAddress"))
	// preemptHandlerAddress and signalReturnAddress are the handler of the Linux preemption signal and the restorer it
	// returns through, which the runtime's rt_sigaction names.
	fs = append(fs, raw("preemptHandlerAddress", nil, "Count", "RawPreemptHandlerAddress"))
	fs = append(fs, raw("signalReturnAddress", nil, "Count", "RawSignalReturnAddress"))
	return fs
}

// maxSyscallArgs is the most words a system call takes, as many as the kernel's convention passes in registers.
const maxSyscallArgs = 6

var tableFunctions = []function{
	{Owner: "Array", Name: "create", Static: true, Params: []string{"count ElementIndex"}, Result: "Self", Intrinsic: "ArrayCreate", Checked: true},
	// create(n, zeroed:) is maxon's one allocation with a stated capacity: zeroed: true is create(n), and zeroed: false an empty
	// array with room for n, which is legal for every element. The flag is a literal.
	{Owner: "Array", Name: "create", Static: true, Params: []string{"count ElementIndex", "zeroed Bool"}, Result: "Self", Intrinsic: "ArrayCreateZeroed", Field: "ArrayCreateZeroed", Checked: true},
	// init makes the array of a raw buffer, which is an array's box. As in maxon the call is no door of its own: the buffer's
	// type is, which only the library tiers name.
	{Owner: "Array", Name: "init", Static: true, Params: []string{"consumes managed ManagedMemory with Element"}, Result: "Self", Intrinsic: "ArrayFromMemory"},
	{Owner: "Array", Name: "filled", Static: true, Params: []string{"count ElementIndex", "consumes value Element"}, Result: "Self", Bounds: []string{"Element Copyable"}, Intrinsic: "ArrayFilled"},
	{Owner: "Array", Name: "count", Result: "Count", Intrinsic: "ArrayCount", Measure: measureCount},
	{Owner: "Array", Name: "isEmpty", Result: "Bool", Intrinsic: "ArrayIsEmpty", Measure: measureIsEmpty},
	{Owner: "Array", Name: "capacity", Result: "ReportedCapacity", Intrinsic: "ArrayCapacity"},
	// get and set have a twin that cannot fail, for the call whose index the checker proved below the count. get, first and last
	// lend the element where it is, which the array still owns: a copy is the caller's, written .clone().
	{Owner: "Array", Name: "get", Params: []string{"index ElementIndex"}, Result: "Element", Lends: true, Place: true, Throws: "ArrayError", Intrinsic: "ArrayGet", Requires: requiresIndexBelow, Proven: "ArrayGetProven"},
	{Owner: "Array", Name: "get", Params: []string{"index ElementIndex"}, Result: "Element", Lends: true, Place: true, Intrinsic: "ArrayGetProven", Field: "ArrayGetProven", Requires: requiresIndexBelow},
	{Owner: "Array", Name: "set", Self: "mutates", Params: []string{"index ElementIndex", "consumes value Element"}, Bounds: []string{"Element Droppable"}, Throws: "ArrayError", Intrinsic: "ArraySet", Requires: requiresIndexBelow, Count: countKeep, Proven: "ArraySetProven"},
	{Owner: "Array", Name: "set", Self: "mutates", Params: []string{"index ElementIndex", "consumes value Element"}, Bounds: []string{"Element Droppable"}, Intrinsic: "ArraySetProven", Field: "ArraySetProven", Requires: requiresIndexBelow, Count: countKeep},
	{Owner: "Array", Name: "push", Self: "mutates", Params: []string{"consumes value Element"}, Intrinsic: "ArrayPush", Count: countGrowOne},
	// append moves other's elements in after the last, in one copy of their bytes, and frees other's buffer: nothing is copied
	// or dropped, so no element needs a bound.
	{Owner: "Array", Name: "append", Self: "mutates", Params: []string{"consumes other Self"}, Intrinsic: "ArrayAppend", Count: countGrow},
	{Owner: "Array", Name: "insert", Self: "mutates", Params: []string{"at ElementIndex", "consumes value Element"}, Intrinsic: "ArrayInsert", Count: countGrowOne},
	// remove and pop shrink the count where they succeed and change nothing where they fail, so shrink is true of both exits;
	// their twins, which only succeed, shrink it by exactly one.
	{Owner: "Array", Name: "remove", Self: "mutates", Params: []string{"at ElementIndex"}, Result: "Element", Throws: "ArrayError", Intrinsic: "ArrayRemove", Requires: requiresIndexBelow, Count: countShrink, Proven: "ArrayRemoveProven"},
	{Owner: "Array", Name: "remove", Self: "mutates", Params: []string{"at ElementIndex"}, Result: "Element", Intrinsic: "ArrayRemoveProven", Field: "ArrayRemoveProven", Requires: requiresIndexBelow, Count: countShrinkOne},
	// swapRemove moves out the element at the index in constant time: the last element takes its place (Rust's Vec::swap_remove).
	{Owner: "Array", Name: "swapRemove", Self: "mutates", Params: []string{"at ElementIndex"}, Result: "Element", Throws: "ArrayError", Intrinsic: "ArraySwapRemove", Requires: requiresIndexBelow, Count: countShrink, Proven: "ArraySwapRemoveProven"},
	{Owner: "Array", Name: "swapRemove", Self: "mutates", Params: []string{"at ElementIndex"}, Result: "Element", Intrinsic: "ArraySwapRemoveProven", Field: "ArraySwapRemoveProven", Requires: requiresIndexBelow, Count: countShrinkOne},
	{Owner: "Array", Name: "pop", Self: "mutates", Result: "Element", Throws: "ArrayError", Intrinsic: "ArrayPop", Requires: requiresNonEmpty, Count: countShrink, Proven: "ArrayPopProven"},
	{Owner: "Array", Name: "pop", Self: "mutates", Result: "Element", Intrinsic: "ArrayPopProven", Field: "ArrayPopProven", Requires: requiresNonEmpty, Count: countShrinkOne},
	// dropEmpty ends an array of count 0, the one whose every slot below its count is empty, and traps otherwise.
	{Owner: "Array", Name: "dropEmpty", Self: "consumes", Intrinsic: "ArrayDropEmpty"},
	// clear and truncate drop the elements they remove; reserve makes the buffer hold a count, which no part of the array's value
	// shows; resize grows with zero elements, which the checker holds to an element that has one.
	{Owner: "Array", Name: "clear", Self: "mutates", Bounds: []string{"Element Droppable"}, Intrinsic: "ArrayClear", Count: countShrink},
	{Owner: "Array", Name: "truncate", Self: "mutates", Params: []string{"newLength ElementIndex"}, Bounds: []string{"Element Droppable"}, Intrinsic: "ArrayTruncate", Count: countShrink},
	{Owner: "Array", Name: "reserve", Self: "mutates", Params: []string{"minCapacity ElementIndex"}, Intrinsic: "ArrayReserve", Count: countKeep},
	{Owner: "Array", Name: "resize", Self: "mutates", Params: []string{"newLength ElementIndex"}, Bounds: []string{"Element Droppable"}, Intrinsic: "ArrayResize", Checked: true},
	// slice is a view of the elements from start up to endIndex, which fails with indexOutOfBounds where they are not a run of
	// the array; it copies nothing, so it has no Copyable bound, where maxon's slice copies: toArray() is the copy.
	{Owner: "Array", Name: "slice", Params: []string{"start ElementIndex", "endIndex ElementIndex"}, Result: "ArrayView with Element", Throws: "ArrayError", Intrinsic: "ArrayMakeView", Requires: requiresRange, Proven: "ArrayMakeViewProven"},
	{Owner: "Array", Name: "slice", Params: []string{"start ElementIndex", "endIndex ElementIndex"}, Result: "ArrayView with Element", Intrinsic: "ArrayMakeViewProven", Field: "ArrayMakeViewProven", Requires: requiresRange},
	{Owner: "Array", Name: "growFilled", Self: "mutates", Params: []string{"newLength ElementIndex", "consumes value Element"}, Bounds: []string{"Element Copyable"}, Intrinsic: "ArrayGrowFilled"},
	{Owner: "Array", Name: "refill", Self: "mutates", Params: []string{"newLength ElementIndex", "consumes value Element"}, Bounds: []string{"Element Copyable"}, Intrinsic: "ArrayRefill"},
	// contains, containsSequence and equals are maxon's for an element that is Equatable; the checker holds them to the
	// elements this compiler compares itself (checkElementsComparable), and the library's equalsByElements is an array's
	// equals of any other element (ast.runsBuiltin).
	{Owner: "Array", Name: "contains", Params: []string{"element Element"}, Result: "Bool", Intrinsic: "ArrayContains", Checked: true},
	{Owner: "Array", Name: "containsSequence", Params: []string{"sequence Self"}, Result: "Bool", Intrinsic: "ArrayContainsSequence", Checked: true},
	{Owner: "Array", Name: "equals", Params: []string{"other Self"}, Result: "Bool", Intrinsic: "ArrayEquals", Checked: true},
	{Owner: "Array", Name: "first", Result: "Element", Lends: true, Place: true, Throws: "ArrayError", Intrinsic: "ArrayFirst", Requires: requiresNonEmpty, Proven: "ArrayFirstProven"},
	{Owner: "Array", Name: "first", Result: "Element", Lends: true, Place: true, Intrinsic: "ArrayFirstProven", Field: "ArrayFirstProven", Requires: requiresNonEmpty},
	{Owner: "Array", Name: "last", Result: "Element", Lends: true, Place: true, Throws: "ArrayError", Intrinsic: "ArrayLast", Requires: requiresNonEmpty, Proven: "ArrayLastProven"},
	{Owner: "Array", Name: "last", Result: "Element", Lends: true, Place: true, Intrinsic: "ArrayLastProven", Field: "ArrayLastProven", Requires: requiresNonEmpty},
	// readWord64, readWord32 and readWord16 of a ByteArray are String's (the word of the bytes from the argument on, byte at
	// the argument least significant on every target) and fail with indexOutOfBounds where the room is not inside count(); the
	// checker holds them to an array of bytes (checkArrayReadWordArgs), as it does byteAt.
	{Owner: "Array", Name: "readWord64", Params: []string{"at Count"}, Result: "Word64", Throws: "ArrayError", Intrinsic: "ArrayReadWord64", Checked: true, Requires: requiresRoom, Width: 8, Proven: "ArrayReadWord64Proven"},
	{Owner: "Array", Name: "readWord64", Params: []string{"at Count"}, Result: "Word64", Intrinsic: "ArrayReadWord64Proven", Field: "ArrayReadWord64Proven", Requires: requiresRoom, Width: 8},
	{Owner: "Array", Name: "readWord32", Params: []string{"at Count"}, Result: "Word32", Throws: "ArrayError", Intrinsic: "ArrayReadWord32", Checked: true, Requires: requiresRoom, Width: 4, Proven: "ArrayReadWord32Proven"},
	{Owner: "Array", Name: "readWord32", Params: []string{"at Count"}, Result: "Word32", Intrinsic: "ArrayReadWord32Proven", Field: "ArrayReadWord32Proven", Requires: requiresRoom, Width: 4},
	{Owner: "Array", Name: "readWord16", Params: []string{"at Count"}, Result: "Word16", Throws: "ArrayError", Intrinsic: "ArrayReadWord16", Checked: true, Requires: requiresRoom, Width: 2, Proven: "ArrayReadWord16Proven"},
	{Owner: "Array", Name: "readWord16", Params: []string{"at Count"}, Result: "Word16", Intrinsic: "ArrayReadWord16Proven", Field: "ArrayReadWord16Proven", Requires: requiresRoom, Width: 2},
	// writeWord64, writeWord32 and writeWord16 of a ByteArray write a word over the bytes from the argument on, the word's least
	// significant byte at the argument on every target, as readWord reads it, and fail with indexOutOfBounds where the room is
	// not inside count(); appendWord64, appendWord32 and appendWord16 add the word's bytes in that order after the last, so
	// the count only grows. The checker holds both to an array of bytes (checkArrayWriteWordArgs), as it does readWord.
	{Owner: "Array", Name: "writeWord64", Self: "mutates", Params: []string{"at Count", "value Word64"}, Throws: "ArrayError", Intrinsic: "ArrayWriteWord64", Checked: true, Requires: requiresRoom, Width: 8, Count: countKeep, Proven: "ArrayWriteWord64Proven"},
	{Owner: "Array", Name: "writeWord64", Self: "mutates", Params: []string{"at Count", "value Word64"}, Intrinsic: "ArrayWriteWord64Proven", Field: "ArrayWriteWord64Proven", Requires: requiresRoom, Width: 8, Count: countKeep},
	{Owner: "Array", Name: "writeWord32", Self: "mutates", Params: []string{"at Count", "value Word32"}, Throws: "ArrayError", Intrinsic: "ArrayWriteWord32", Checked: true, Requires: requiresRoom, Width: 4, Count: countKeep, Proven: "ArrayWriteWord32Proven"},
	{Owner: "Array", Name: "writeWord32", Self: "mutates", Params: []string{"at Count", "value Word32"}, Intrinsic: "ArrayWriteWord32Proven", Field: "ArrayWriteWord32Proven", Requires: requiresRoom, Width: 4, Count: countKeep},
	{Owner: "Array", Name: "writeWord16", Self: "mutates", Params: []string{"at Count", "value Word16"}, Throws: "ArrayError", Intrinsic: "ArrayWriteWord16", Checked: true, Requires: requiresRoom, Width: 2, Count: countKeep, Proven: "ArrayWriteWord16Proven"},
	{Owner: "Array", Name: "writeWord16", Self: "mutates", Params: []string{"at Count", "value Word16"}, Intrinsic: "ArrayWriteWord16Proven", Field: "ArrayWriteWord16Proven", Requires: requiresRoom, Width: 2, Count: countKeep},
	{Owner: "Array", Name: "appendWord64", Self: "mutates", Params: []string{"value Word64"}, Intrinsic: "ArrayAppendWord64", Checked: true, Count: countGrow},
	{Owner: "Array", Name: "appendWord32", Self: "mutates", Params: []string{"value Word32"}, Intrinsic: "ArrayAppendWord32", Checked: true, Count: countGrow},
	{Owner: "Array", Name: "appendWord16", Self: "mutates", Params: []string{"value Word16"}, Intrinsic: "ArrayAppendWord16", Checked: true, Count: countGrow},

	// A view's operations read the run of the array it sees, as the array's of the same name read the whole array: count,
	// isEmpty, and get, first and last, which lend an element where it stands, read-only, failing with indexOutOfBounds outside
	// the run; toArray copies the run out into an array of its own.
	{Owner: "ArrayView", Name: "count", Result: "Count", Intrinsic: "ArrayViewCount", Measure: measureCount},
	{Owner: "ArrayView", Name: "isEmpty", Result: "Bool", Intrinsic: "ArrayViewIsEmpty", Measure: measureIsEmpty},
	{Owner: "ArrayView", Name: "get", Params: []string{"index ElementIndex"}, Result: "Element", Lends: true, Throws: "ArrayError", Intrinsic: "ArrayViewGet", Requires: requiresIndexBelow, Proven: "ArrayViewGetProven"},
	{Owner: "ArrayView", Name: "get", Params: []string{"index ElementIndex"}, Result: "Element", Lends: true, Intrinsic: "ArrayViewGetProven", Field: "ArrayViewGetProven", Requires: requiresIndexBelow},
	{Owner: "ArrayView", Name: "first", Result: "Element", Lends: true, Throws: "ArrayError", Intrinsic: "ArrayViewFirst", Requires: requiresNonEmpty, Proven: "ArrayViewFirstProven"},
	{Owner: "ArrayView", Name: "first", Result: "Element", Lends: true, Intrinsic: "ArrayViewFirstProven", Field: "ArrayViewFirstProven", Requires: requiresNonEmpty},
	{Owner: "ArrayView", Name: "last", Result: "Element", Lends: true, Throws: "ArrayError", Intrinsic: "ArrayViewLast", Requires: requiresNonEmpty, Proven: "ArrayViewLastProven"},
	{Owner: "ArrayView", Name: "last", Result: "Element", Lends: true, Intrinsic: "ArrayViewLastProven", Field: "ArrayViewLastProven", Requires: requiresNonEmpty},
	{Owner: "ArrayView", Name: "toArray", Result: "Array with Element", Bounds: []string{"Element Copyable"}, Intrinsic: "ArrayViewToArray"},
	// slice is a view of the view's elements from start up to endIndex, which fails with indexOutOfBounds where they are not a
	// run of the view, and borrows the array the view does.
	{Owner: "ArrayView", Name: "slice", Params: []string{"start ElementIndex", "endIndex ElementIndex"}, Result: "Self", Throws: "ArrayError", Intrinsic: "ArrayViewSlice"},
	// source and start are a view's raw doors, which only the library tiers go through (E3185): the array the view sees, lent
	// under the view's own borrow and read-only, and the index of the view's first element in it, so that library code hands a
	// built-in that takes an array's buffer and an offset (a ByteBuffer parameter) the run a view sees. A view of a fixed array
	// lends the fixed array's box as an array, which it is.
	{Owner: "ArrayView", Name: "source", Result: "Array with Element", Lends: true, Intrinsic: "ArrayViewSource", Raw: &rawSurface{What: "the array a view sees is reachable", Instead: "read the view"}},
	{Owner: "ArrayView", Name: "start", Result: "ElementIndex", Intrinsic: "ArrayViewStart", Raw: &rawSurface{What: "the index of a view's run in its array is reachable", Instead: "read the view from its index 0"}},
	// equals and contains compare elements as an array's built-in equals and contains do, which the checker holds to the
	// elements this compiler compares in place (checkArrayViewEqualsArgs). findFirst is the library's, an array's and a view's
	// alike (stdlib/collections/array).
	{Owner: "ArrayView", Name: "equals", Params: []string{"other Self"}, Result: "Bool", Intrinsic: "ArrayViewEquals", Checked: true},
	{Owner: "ArrayView", Name: "contains", Params: []string{"element Element"}, Result: "Bool", Intrinsic: "ArrayViewContains", Checked: true},
	// readWord64, readWord32 and readWord16 of a view of bytes are a ByteArray's over the view's run, from its index 0.
	{Owner: "ArrayView", Name: "readWord64", Params: []string{"at Count"}, Result: "Word64", Throws: "ArrayError", Intrinsic: "ArrayViewReadWord64", Checked: true, Requires: requiresRoom, Width: 8, Proven: "ArrayViewReadWord64Proven"},
	{Owner: "ArrayView", Name: "readWord64", Params: []string{"at Count"}, Result: "Word64", Intrinsic: "ArrayViewReadWord64Proven", Field: "ArrayViewReadWord64Proven", Requires: requiresRoom, Width: 8},
	{Owner: "ArrayView", Name: "readWord32", Params: []string{"at Count"}, Result: "Word32", Throws: "ArrayError", Intrinsic: "ArrayViewReadWord32", Checked: true, Requires: requiresRoom, Width: 4, Proven: "ArrayViewReadWord32Proven"},
	{Owner: "ArrayView", Name: "readWord32", Params: []string{"at Count"}, Result: "Word32", Intrinsic: "ArrayViewReadWord32Proven", Field: "ArrayViewReadWord32Proven", Requires: requiresRoom, Width: 4},
	{Owner: "ArrayView", Name: "readWord16", Params: []string{"at Count"}, Result: "Word16", Throws: "ArrayError", Intrinsic: "ArrayViewReadWord16", Checked: true, Requires: requiresRoom, Width: 2, Proven: "ArrayViewReadWord16Proven"},
	{Owner: "ArrayView", Name: "readWord16", Params: []string{"at Count"}, Result: "Word16", Intrinsic: "ArrayViewReadWord16Proven", Field: "ArrayViewReadWord16Proven", Requires: requiresRoom, Width: 2},

	// A slot array's count, get, push and clear are the array's, at the same intrinsics. Its own are the operations that leave
	// or meet an empty slot, which an array, whose every slot below its count is filled, does not have: create(n), whose n
	// slots are empty where the array's are zero elements, so it is legal for every element; isFilled(at), which traps past
	// the end; clearSlot, maxon's tombstone of a slot table, which drops the element at an index and
	// leaves its slot empty; fillSlot and takeSlot, its other halves for an element that has no Droppable, which move a
	// value into an empty slot (trapping past the end or where the slot holds an element) and out of a filled one (failing
	// with indexOutOfBounds past the end and emptySlot at an empty slot), dropping nothing; lendSlot, which lends the element
	// at an index, trapping past the end and at an empty slot; createCursor, a cursor of the slot array's own type, whose
	// reads meet an empty slot as lendSlot's do; and dropEmpty. Over a scalar an empty slot is the element 0.
	{Owner: "SlotArray", Name: "create", Static: true, Params: []string{"count ElementIndex"}, Result: "Self", Intrinsic: "ArrayEmptySlots"},
	// adopt makes the slot array of an array's box, every slot filled: the same value under the slot array's type, as an
	// array is made of a raw buffer, so a library collection takes an array literal as its slots with no copy.
	{Owner: "SlotArray", Name: "adopt", Static: true, Params: []string{"consumes array Array with T"}, Result: "Self", Intrinsic: "ArrayFromMemory"},
	{Owner: "SlotArray", Name: "count", Result: "Count", Intrinsic: "ArrayCount"},
	{Owner: "SlotArray", Name: "get", Params: []string{"index ElementIndex"}, Result: "T", Lends: true, Place: true, Throws: "ArrayError", Intrinsic: "ArrayGet"},
	{Owner: "SlotArray", Name: "push", Self: "mutates", Params: []string{"consumes value T"}, Intrinsic: "ArrayPush"},
	{Owner: "SlotArray", Name: "isFilled", Params: []string{"at ElementIndex"}, Result: "Bool", Intrinsic: "ArrayIsFilled"},
	{Owner: "SlotArray", Name: "clearSlot", Self: "mutates", Params: []string{"at ElementIndex"}, Bounds: []string{"T Droppable"}, Throws: "ArrayError", Intrinsic: "ArrayClearSlot"},
	{Owner: "SlotArray", Name: "fillSlot", Self: "mutates", Params: []string{"at ElementIndex", "consumes value T"}, Intrinsic: "ArrayFillSlot"},
	{Owner: "SlotArray", Name: "takeSlot", Self: "mutates", Params: []string{"at ElementIndex"}, Result: "T", Throws: "ArrayError", Intrinsic: "ArrayTakeSlot"},
	// A Table's operations are an array's at the same intrinsics, but for push, which gives the key of the element it added,
	// and check, which gives a key of another table's as one of this one's, or fails. Its get and set have no checked form:
	// a key that the range analysis does not prove one of the table's is refused (E3057), and check converts it. It only
	// grows: nothing removes an element or shrinks it, so a key it gave stays one of its keys while the table lives.
	// create makes an empty table: an element it held from the start would have a key that nobody was given.
	{Owner: "Table", Name: "create", Static: true, Result: "Self", Intrinsic: "TableCreate"},
	{Owner: "Table", Name: "count", Result: "Count", Intrinsic: "ArrayCount", Measure: measureCount},
	{Owner: "Table", Name: "isEmpty", Result: "Bool", Intrinsic: "ArrayIsEmpty", Measure: measureIsEmpty},
	{Owner: "Table", Name: "get", Params: []string{"key K"}, Result: "Element", Lends: true, Place: true, Intrinsic: "ArrayGetProven", Requires: requiresIndexBelow},
	{Owner: "Table", Name: "set", Self: "mutates", Params: []string{"key K", "consumes value Element"}, Bounds: []string{"Element Droppable"}, Intrinsic: "ArraySetProven", Requires: requiresIndexBelow, Count: countKeep},
	{Owner: "Table", Name: "push", Self: "mutates", Params: []string{"consumes value Element"}, Result: "K", Intrinsic: "TablePush", Count: countGrowOne},
	{Owner: "Table", Name: "check", Params: []string{"key K"}, Result: "K", Throws: "ArrayError", Intrinsic: "TableCheck"},
	// A SideTable's get and set take a key below its count, as a table's do, which make and extend relate to its table's count.
	{Owner: "SideTable", Name: "count", Result: "Count", Intrinsic: "SideTableCount", Measure: measureCount},
	{Owner: "SideTable", Name: "get", Params: []string{"key K"}, Result: "Element", Lends: true, Place: true, Intrinsic: "SideTableGet", Requires: requiresIndexBelow},
	{Owner: "SideTable", Name: "set", Self: "mutates", Params: []string{"key K", "consumes value Element"}, Bounds: []string{"Element Droppable"}, Intrinsic: "SideTableSet", Requires: requiresIndexBelow, Count: countKeep},
	// extend grows the side table to the count of a table of its key, each new element a copy of the value it was made with.
	{Owner: "SideTable", Name: "extend", Self: "mutates", Generic: "T", Params: []string{"to: Table with (K, T)"}, Intrinsic: "SideTableExtend", Count: countGrow},
	// keys gives the run of the table's keys from 0 up to its count, keys(from: a) from a, and keys(from: a, to: b) from a up
	// to b, which needs a <= b <= count: a value that names only keys the table gave while the table lives, since it only
	// grows. A `for` over one counts its keys and holds no borrow of the table, so the body may push to it.
	{Owner: "Table", Name: "keys", Result: "KeyRange with K", Intrinsic: "TableKeys"},
	{Owner: "Table", Name: "keys", Params: []string{"from: K"}, Result: "KeyRange with K", Intrinsic: "TableKeysFrom", Field: "TableKeysFrom"},
	{Owner: "Table", Name: "keys", Params: []string{"from: K", "to K"}, Result: "KeyRange with K", Intrinsic: "TableKeysBetween", Field: "TableKeysBetween", Requires: requiresRange},
	// side makes the side table of the table: an element for each of its keys, each a copy of value, which extend copies too.
	{Owner: "Table", Name: "side", Generic: "V Copyable", Params: []string{"consumes value V"}, Result: "SideTable with (K, V)", Intrinsic: "TableSide"},
	{Owner: "Table", Name: "reserve", Self: "mutates", Params: []string{"minCapacity ElementIndex"}, Intrinsic: "ArrayReserve", Count: countKeep},
	// awaitAny of a slot array of promises is an array's (Array's awaitAny): the same box, a slot that holds none skipped.
	{Owner: "SlotArray", Name: "awaitAny", Result: "ElementIndex", Intrinsic: "ArrayAwaitAny", Checked: true},
	{Owner: "SlotArray", Name: "lendSlot", Params: []string{"at ElementIndex"}, Result: "T", Lends: true, Place: true, Intrinsic: "ArrayLendSlot"},
	{Owner: "SlotArray", Name: "createCursor", Result: "SlotArrayCursor with T", Throws: "ManagedMemoryError", Intrinsic: "CursorCreate"},
	// clear drops the element of every filled slot, skipping the empty ones as an array's drop does, and keeps the buffer.
	{Owner: "SlotArray", Name: "clear", Self: "mutates", Bounds: []string{"T Droppable"}, Intrinsic: "ArrayClear"},
	// dropEmpty ends a slot array whose every slot is empty, with no test of its own: the slot table that calls it knows
	// how many elements it holds, as an array knows its count, and tests that.
	{Owner: "SlotArray", Name: "dropEmpty", Self: "consumes", Intrinsic: "SlotArrayDropEmpty"},

	// A FixedArray is an array's box of its count of elements, which never grows. create() makes the count its type states,
	// zeroed, and create(value:) copies of the value; a runtime-sized one takes the count, create(n) and create(n, value:),
	// which the checker chooses for a call of create by its arguments. get and set at an index the checker proves inside
	// the count are the rows that cannot fail, which an array's get and set share.
	{Owner: "FixedArray", Name: "create", Static: true, Result: "Self", Intrinsic: "FixedArrayCreate", Checked: true},
	{Owner: "FixedArray", Name: "create", Static: true, Params: []string{"consumes value: Element"}, Result: "Self", Bounds: []string{"Element Copyable"}, Intrinsic: "FixedArrayFilled", Field: "FixedArrayCreateFilled"},
	{Owner: "FixedArray", Name: "create", Static: true, Params: []string{"count ElementIndex"}, Result: "Self", Intrinsic: "FixedArrayCreateCounted", Field: "FixedArrayCreateCounted", Checked: true},
	{Owner: "FixedArray", Name: "create", Static: true, Params: []string{"count ElementIndex", "consumes value Element"}, Result: "Self", Bounds: []string{"Element Copyable"}, Intrinsic: "ArrayFilled", Field: "FixedArrayCreateCountedFilled"},
	{Owner: "FixedArray", Name: "count", Result: "Count", Intrinsic: "FixedArrayCount", Measure: measureCount},
	{Owner: "FixedArray", Name: "get", Params: []string{"index ElementIndex"}, Result: "Element", Lends: true, Place: true, Throws: "ArrayError", Intrinsic: "ArrayGet", Requires: requiresIndexBelow, Proven: "FixedArrayGetProven"},
	{Owner: "FixedArray", Name: "get", Params: []string{"index ElementIndex"}, Result: "Element", Lends: true, Place: true, Intrinsic: "ArrayGetProven", Field: "FixedArrayGetProven", Requires: requiresIndexBelow},
	{Owner: "FixedArray", Name: "set", Self: "mutates", Params: []string{"index ElementIndex", "consumes value Element"}, Bounds: []string{"Element Droppable"}, Throws: "ArrayError", Intrinsic: "ArraySet", Requires: requiresIndexBelow, Count: countKeep, Proven: "FixedArraySetProven"},
	{Owner: "FixedArray", Name: "set", Self: "mutates", Params: []string{"index ElementIndex", "consumes value Element"}, Bounds: []string{"Element Droppable"}, Intrinsic: "ArraySetProven", Field: "FixedArraySetProven", Requires: requiresIndexBelow, Count: countKeep},
	{Owner: "FixedArray", Name: "refill", Self: "mutates", Params: []string{"consumes value Element"}, Bounds: []string{"Element Copyable"}, Intrinsic: "FixedArrayRefill", Count: countKeep},

	// A buffer's length is the count of its elements, and get lends the one at an index below it, as an array's does.
	{Owner: "ManagedMemory", Name: "length", Result: "Count", Intrinsic: "ArrayCount"},
	{Owner: "ManagedMemory", Name: "get", Params: []string{"index ElementIndex"}, Result: "T", Lends: true, Throws: "ManagedMemoryError", Intrinsic: "ArrayGet"},
	// byteAt is maxon's name for get of a buffer of bytes, which the library reads an answer of the runtime by. maxon's reads the
	// bytes of any element that holds no address; here only a buffer of bytes has it, since every other element is read by get.
	{Owner: "ManagedMemory", Name: "byteAt", Params: []string{"index ElementIndex"}, Result: "Byte", Throws: "ManagedMemoryError", Intrinsic: "ManagedByteAt", Checked: true},
	// The buffer operations of maxon that an array operation does the same as, each of which throws where maxon's does. A
	// buffer is the array here, so set is bounded by the length where maxon's is by the capacity, slice copies where maxon's is
	// a view of the parent, and grow is reserve, which changes nothing a program sees. What has no counterpart is not
	// provided: setByte, which writes a buffer under another type than its element's, a buffer of no element type, a view that
	// shares a buffer, and a write that detaches a shared buffer.
	{Owner: "ManagedMemory", Name: "capacity", Result: "ReportedCapacity", Intrinsic: "ArrayCapacity"},
	// elementSize is the bytes an element takes, what sizeof gives for it: a constant of the instance, which maxon's driftsort
	// sizes its scratch by. No element is bit-packed here, so it is never maxon's negative bit width.
	{Owner: "ManagedMemory", Name: "elementSize", Result: "FullRangeInt", Intrinsic: "ArrayElementSize"},
	// create is maxon's buffer of a stated capacity: empty, with room for capacity elements, as Array.create(n, zeroed: false) is.
	// maxon's buffer takes its element's layout from elementSize; here the instance has it, so the call names the instance
	// (a typealias of it, or where the result goes), and an elementSize that is not the bytes an element of it takes in the
	// buffer (1 for a byte, a word for a word) fails invalidAllocation.
	{Owner: "ManagedMemory", Name: "create", Static: true, Params: []string{"capacity ElementIndex", "elementSize? Count"}, Result: "Self", Throws: "ManagedMemoryError", Intrinsic: "ManagedMemoryCreate"},
	{Owner: "ManagedMemory", Name: "set", Self: "mutates", Params: []string{"index ElementIndex", "consumes value? T"}, Bounds: []string{"T Droppable"}, Throws: "ManagedMemoryError", Intrinsic: "ArraySet"},
	// swap exchanges two elements where they are: neither is copied or dropped, so no element needs a bound. It is the buffer's
	// row, and maxon's Array.swap, which its sorts call, is library code over it.
	{Owner: "ManagedMemory", Name: "swap", Self: "mutates", Params: []string{"i ElementIndex", "j? ElementIndex"}, Throws: "ManagedMemoryError", Intrinsic: "ArraySwap"},
	{Owner: "ManagedMemory", Name: "append", Self: "mutates", Params: []string{"consumes other Self"}, Intrinsic: "ArrayAppend"},
	{Owner: "ManagedMemory", Name: "remove", Self: "mutates", Params: []string{"at ElementIndex"}, Result: "T", Throws: "ManagedMemoryError", Intrinsic: "ArrayRemove"},
	{Owner: "ManagedMemory", Name: "swapRemove", Self: "mutates", Params: []string{"at ElementIndex"}, Result: "T", Throws: "ManagedMemoryError", Intrinsic: "ArraySwapRemove"},
	{Owner: "ManagedMemory", Name: "clear", Self: "mutates", Bounds: []string{"T Droppable"}, Intrinsic: "ArrayClear"},
	{Owner: "ManagedMemory", Name: "slice", Params: []string{"start ElementIndex", "endIndex? ElementIndex"}, Result: "Self", Bounds: []string{"T Copyable"}, Throws: "ManagedMemoryError", Intrinsic: "ArraySlice"},
	{Owner: "ManagedMemory", Name: "grow", Self: "mutates", Params: []string{"newCapacity ElementIndex"}, Intrinsic: "ArrayReserve"},
	{Owner: "ManagedMemory", Name: "setLength", Self: "mutates", Params: []string{"newLength ElementIndex"}, Bounds: []string{"T Droppable"}, Intrinsic: "ArrayResize", Checked: true},
	// A cursor starts at the first element, so an empty buffer has none; a move that would leave the elements fails and
	// leaves it where it was, so a cursor always names an element, which current() lends.
	{Owner: "ManagedMemory", Name: "createCursor", Result: "ManagedMemoryCursor with T", Throws: "ManagedMemoryError", Intrinsic: "CursorCreate"},
	{Owner: "ManagedMemoryCursor", Name: "current", Result: "T", Lends: true, Intrinsic: "CursorCurrent"},
	{Owner: "ManagedMemoryCursor", Name: "index", Result: "Natural", Intrinsic: "CursorIndex"},
	{Owner: "ManagedMemoryCursor", Name: "advance", Self: "mutates", Throws: "ManagedMemoryError", Intrinsic: "CursorAdvance"},
	{Owner: "ManagedMemoryCursor", Name: "retreat", Self: "mutates", Throws: "ManagedMemoryError", Intrinsic: "CursorRetreat"},
	{Owner: "ManagedMemoryCursor", Name: "seek", Self: "mutates", Params: []string{"index ElementIndex"}, Throws: "ManagedMemoryError", Intrinsic: "CursorSeek"},
	{Owner: "ManagedMemoryCursor", Name: "peek", Params: []string{"ahead ElementIndex"}, Result: "T", Lends: true, Throws: "ManagedMemoryError", Intrinsic: "CursorPeek"},
	{Owner: "SlotArrayCursor", Name: "current", Result: "T", Lends: true, Intrinsic: "CursorCurrent"},
	{Owner: "SlotArrayCursor", Name: "index", Result: "ElementIndex", Intrinsic: "CursorIndex"},
	{Owner: "SlotArrayCursor", Name: "advance", Self: "mutates", Throws: "ManagedMemoryError", Intrinsic: "CursorAdvance"},
	{Owner: "SlotArrayCursor", Name: "retreat", Self: "mutates", Throws: "ManagedMemoryError", Intrinsic: "CursorRetreat"},
	{Owner: "SlotArrayCursor", Name: "seek", Self: "mutates", Params: []string{"index ElementIndex"}, Throws: "ManagedMemoryError", Intrinsic: "CursorSeek"},
	{Owner: "SlotArrayCursor", Name: "peek", Params: []string{"ahead ElementIndex"}, Result: "T", Lends: true, Throws: "ManagedMemoryError", Intrinsic: "CursorPeek"},
	{Owner: "StringCursor", Name: "create", Static: true, Params: []string{"text String"}, Result: "Self", Throws: "ManagedMemoryError", Intrinsic: "StringCursorCreate"},
	{Owner: "StringCursor", Name: "current", Result: "String", Lends: true, Intrinsic: "StringCursorCurrent"},
	{Owner: "StringCursor", Name: "advance", Self: "mutates", Throws: "ManagedMemoryError", Intrinsic: "StringCursorAdvance"},

	// A buffer of groups is made of empty pairs, each group's control word the one given, and keeps its count of groups. A
	// pair is named by its index over every group, eight to a group. Each half of a pair is lent, written and taken on its
	// own; a write drops what the half held, a take leaves it empty, and an index past the groups traps.
	{Owner: "GroupMemory", Name: "create", Static: true, Params: []string{"groups ElementIndex", "control Count"}, Result: "Self", Intrinsic: "GroupsCreate"},
	{Owner: "GroupMemory", Name: "groups", Result: "Count", Intrinsic: "GroupsCount"},
	{Owner: "GroupMemory", Name: "control", Params: []string{"group ElementIndex"}, Result: "Count", Intrinsic: "GroupsControl"},
	{Owner: "GroupMemory", Name: "setControl", Self: "mutates", Params: []string{"group ElementIndex", "value Count"}, Intrinsic: "GroupsSetControl"},
	{Owner: "GroupMemory", Name: "first", Params: []string{"at ElementIndex"}, Result: "A", Lends: true, Place: true, Intrinsic: "GroupsFirst"},
	{Owner: "GroupMemory", Name: "second", Params: []string{"at ElementIndex"}, Result: "B", Lends: true, Place: true, Intrinsic: "GroupsSecond"},
	{Owner: "GroupMemory", Name: "put", Self: "mutates", Params: []string{"at ElementIndex", "consumes first A", "consumes second B"}, Bounds: []string{"A Droppable", "B Droppable"}, Intrinsic: "GroupsPut"},
	{Owner: "GroupMemory", Name: "setSecond", Self: "mutates", Params: []string{"at ElementIndex", "consumes value B"}, Bounds: []string{"B Droppable"}, Intrinsic: "GroupsSetSecond"},
	{Owner: "GroupMemory", Name: "takeFirst", Self: "mutates", Params: []string{"at ElementIndex"}, Result: "A", Intrinsic: "GroupsTakeFirst"},
	{Owner: "GroupMemory", Name: "takeSecond", Self: "mutates", Params: []string{"at ElementIndex"}, Result: "B", Intrinsic: "GroupsTakeSecond"},
	{Owner: "GroupMemory", Name: "clear", Self: "mutates", Params: []string{"at ElementIndex"}, Bounds: []string{"A Droppable", "B Droppable"}, Intrinsic: "GroupsClear"},

	// fromWord and word are the library's door to a slot key's word, which a slot map of the library packs its slot and the
	// slot's generation into; each is the word itself.
	{Owner: "SlotKey", Name: "fromWord", Static: true, Params: []string{"word Count"}, Result: "Self", Intrinsic: "SlotKeyFromWord", Raw: &rawSurface{What: "a slot key is made of a word", Instead: "use the slot key a slot map's 'insert' gives"}},
	{Owner: "SlotKey", Name: "word", Result: "Count", Intrinsic: "SlotKeyWord", Raw: &rawSurface{What: "a slot key's word is read", Instead: "compare slot keys with '=='"}},

	// byteLength is the count that the range analysis follows of a String, as count() is of an array: a requires line and a
	// loop's invariant may state it, and the reads of a word below prove against it.
	{Owner: "String", Name: "byteLength", Result: "Count", Intrinsic: "StringByteLength", Measure: measureCount},
	{Owner: "String", Name: "byteAt", Params: []string{"index Count"}, Result: "Byte", Intrinsic: "StringByteAt"},
	// readWord64, readWord32 and readWord16 are the 8, 4 and 2 bytes from the byte at the argument on, read as one word whose
	// least significant byte is the byte at the argument, on every target (little-endian: a target of the other order reads
	// the bytes and swaps them, and byteSwapped of the result is then the plain load). Each fails with invalidIndex unless
	// the argument plus the width is at most byteLength(); its twin, which the checker chooses for a call it proved the room
	// of, does not fail.
	{Owner: "String", Name: "readWord64", Params: []string{"at Count"}, Result: "Word64", Throws: "StringError", Intrinsic: "StringReadWord64", Requires: requiresRoom, Width: 8, Proven: "StringReadWord64Proven"},
	{Owner: "String", Name: "readWord64", Params: []string{"at Count"}, Result: "Word64", Intrinsic: "StringReadWord64Proven", Field: "StringReadWord64Proven", Requires: requiresRoom, Width: 8},
	{Owner: "String", Name: "readWord32", Params: []string{"at Count"}, Result: "Word32", Throws: "StringError", Intrinsic: "StringReadWord32", Requires: requiresRoom, Width: 4, Proven: "StringReadWord32Proven"},
	{Owner: "String", Name: "readWord32", Params: []string{"at Count"}, Result: "Word32", Intrinsic: "StringReadWord32Proven", Field: "StringReadWord32Proven", Requires: requiresRoom, Width: 4},
	{Owner: "String", Name: "readWord16", Params: []string{"at Count"}, Result: "Word16", Throws: "StringError", Intrinsic: "StringReadWord16", Requires: requiresRoom, Width: 2, Proven: "StringReadWord16Proven"},
	{Owner: "String", Name: "readWord16", Params: []string{"at Count"}, Result: "Word16", Intrinsic: "StringReadWord16Proven", Field: "StringReadWord16Proven", Requires: requiresRoom, Width: 2},
	// byteSwapped is the bytes of a word in the other order: x64's bswap of a register (rol r16, 8 for 16 bits) and arm64's
	// rev (rev16 for 16 bits). It is how a big-endian word is read, as the load of it and a swap, which a target of the
	// other byte order makes the plain load.
	{Owner: "Word64", Name: "byteSwapped", Result: "Word64", Intrinsic: "Word64ByteSwapped"},
	{Owner: "Word32", Name: "byteSwapped", Result: "Word32", Intrinsic: "Word32ByteSwapped"},
	{Owner: "Word16", Name: "byteSwapped", Result: "Word16", Intrinsic: "Word16ByteSwapped"},
	// sliceBytes is maxon's name for the byte range, which keeps slice for a range of graphemes. It and the other slicing
	// methods (slice, sliceLength and the trims) lend a view of the receiver's bytes, which the caller copies to keep.
	{Owner: "String", Name: "sliceBytes", Params: []string{"start Count", "endPos Count"}, Result: "String", Lends: true, Intrinsic: "StringSliceBytes"},
	{Owner: "String", Name: "toByteArray", Result: "ByteArray", Intrinsic: "StringToByteArray"},
	{Owner: "String", Name: "from", Static: true, Params: []string{"bytes ByteArray"}, Result: "String", Intrinsic: "StringFrom", Spans: "BytesToStringSpan"},
	// byteAtOrPanic is byteAt for a caller that checked the index, as maxon's library names it; byteAt here traps past the
	// end already.
	{Owner: "String", Name: "byteAtOrPanic", Params: []string{"index Count"}, Result: "Byte", Intrinsic: "StringByteAt"},
	// The library's doors to a String's bytes as a buffer: maxon's addressableBytes() lends the String's own buffer, and
	// init(managed) wraps a buffer as a String. A String here owns its bytes, which the String itself may hold where they
	// are few, so each is a copy, read through the String's bytes as every member reads them.
	{Owner: "String", Name: "addressableBytes", Result: "ManagedMemory with Byte", Intrinsic: "StringToByteArray", Raw: &rawSurface{What: "a String's bytes are taken as a raw '__ManagedMemory' buffer", Instead: "use 'toByteArray()' or 'bytes()'", Hidden: true}},
	{Owner: "String", Name: "init", Static: true, Params: []string{"managed ManagedMemory with Byte"}, Result: "String", Intrinsic: "StringFrom", Raw: &rawSurface{What: "a String is made of a raw '__ManagedMemory' buffer", Instead: "use 'String.from(bytes)'"}},
	// A cstring is the two words of the String it was made of, a distinct type that only the library tiers name: cstr() hands
	// them over as they are and costs nothing, and a runtime row that takes one makes the zero-terminated copy it needs
	// itself and frees it before it returns. fromCString is its inverse, a copy of the bytes before the first NUL.
	{Owner: "String", Name: "cstr", Result: "CString", Intrinsic: "StringCStr", Raw: &rawSurface{What: "a String's bytes are taken as a NUL-terminated 'cstring'", Instead: "pass the String itself"}},
	{Owner: "String", Name: "fromCString", Static: true, Params: []string{"cs CString"}, Result: "String", Intrinsic: "StringFromCString", Raw: &rawSurface{What: "a String is made of a NUL-terminated 'cstring'", Instead: "use 'String.from(bytes)'", Hidden: true}},
	{Owner: "String", Name: "bytes", Result: "ByteView", Intrinsic: "StringBytes"},
	{Owner: "String", Name: "codepoints", Result: "CodepointView", Intrinsic: "StringCodepoints"},
	{Owner: "String", Name: "utf16", Result: "Utf16View", Intrinsic: "StringUtf16"},
	{Owner: "ByteView", Name: "createIterator", Result: "ByteIterator", Throws: "IterationError", Intrinsic: "ByteViewCreateIterator"},
	{Owner: "ByteView", Name: "count", Result: "Count", Intrinsic: "ByteViewCount", Measure: measureLength},
	{Owner: "ByteIterator", Name: "current", Result: "Byte", Intrinsic: "ByteIteratorCurrent"},
	{Owner: "ByteIterator", Name: "advance", Self: "mutates", Throws: "IterationError", Intrinsic: "ByteIteratorAdvance"},
	{Owner: "CodepointView", Name: "createIterator", Result: "CodepointIterator", Throws: "IterationError", Intrinsic: "CodepointViewCreateIterator"},
	{Owner: "CodepointView", Name: "count", Result: "Count", Intrinsic: "CodepointViewCount", Measure: measureLength},
	{Owner: "CodepointIterator", Name: "current", Result: "Codepoint", Intrinsic: "CodepointIteratorCurrent"},
	{Owner: "CodepointIterator", Name: "advance", Self: "mutates", Throws: "IterationError", Intrinsic: "CodepointIteratorAdvance"},
	{Owner: "Utf16View", Name: "createIterator", Result: "Utf16Iterator", Throws: "IterationError", Intrinsic: "Utf16ViewCreateIterator"},
	{Owner: "Utf16View", Name: "count", Result: "Count", Intrinsic: "Utf16ViewCount", Measure: measureLength},
	{Owner: "Utf16Iterator", Name: "current", Result: "CodeUnit16", Intrinsic: "Utf16IteratorCurrent"},
	{Owner: "Utf16Iterator", Name: "advance", Self: "mutates", Throws: "IterationError", Intrinsic: "Utf16IteratorAdvance"},
	{Owner: "String", Name: "isEmpty", Result: "Bool", Intrinsic: "StringIsEmpty"},
	// isAscii is maxon's: whether every byte is below 0x80. hasSingleByteGraphemes is the library's question of maxon's
	// String, whether every grapheme cluster is one byte (every byte below 0x80 and none a carriage return), which the
	// grapheme walks of helpers/string/grapheme.maxon ask before they walk. maxon keeps it in a field of the String; here
	// it is the String's ASCII bit where that is set and a scan of the bytes where it is not (rt.str.singleByteGraphemes).
	{Owner: "String", Name: "isAscii", Result: "Bool", Intrinsic: "StringIsAscii"},
	{Owner: "String", Name: "hasSingleByteGraphemes", Result: "Bool", Intrinsic: "StringHasSingleByteGraphemes", Raw: &rawSurface{What: "a String is asked whether each grapheme cluster is one byte", Instead: "use 'count()' and 'byteLength()'", Hidden: true}},
	{Owner: "String", Name: "equals", Params: []string{"other String"}, Result: "Bool", Intrinsic: "StringEquals"},
	// append moves the string to a new one, joined, and stores that in the receiver's place.
	// count and every position in a string are of grapheme clusters; startIndex, endIndex and the searches give a StringIndex.
	{Owner: "String", Name: "count", Result: "Count", Intrinsic: "StringCount", Measure: measureLength},
	{Owner: "String", Name: "contains", Params: []string{"needle String"}, Result: "Bool", Intrinsic: "StringContains"},
	{Owner: "String", Name: "startsWith", Params: []string{"prefix String"}, Result: "Bool", Intrinsic: "StringStartsWith"},
	{Owner: "String", Name: "endsWith", Params: []string{"suffix String"}, Result: "Bool", Intrinsic: "StringEndsWith"},
	{Owner: "String", Name: "findFirst", Params: []string{"needle String"}, Result: "StringIndex", Throws: "StringError", Intrinsic: "StringFindFirst"},
	{Owner: "String", Name: "findLast", Params: []string{"needle String"}, Result: "StringIndex", Throws: "StringError", Intrinsic: "StringFindLast"},
	// indexAfter is the index of the grapheme cluster after the one at an index, which fails with invalidIndex at the end.
	{Owner: "String", Name: "indexAfter", Params: []string{"idx StringIndex"}, Result: "StringIndex", Throws: "StringError", Intrinsic: "StringIndexAfter"},
	{Owner: "String", Name: "startIndex", Result: "StringIndex", Intrinsic: "StringStartIndex"},
	{Owner: "String", Name: "endIndex", Result: "StringIndex", Intrinsic: "StringEndIndex"},
	{Owner: "String", Name: "slice", Params: []string{"start StringIndex", "endIndex StringIndex"}, Result: "String", Lends: true, Intrinsic: "StringSlice"},
	{Owner: "String", Name: "sliceLength", Params: []string{"start StringIndex", "length Count"}, Result: "String", Lends: true, Intrinsic: "StringSliceLength"},
	{Owner: "String", Name: "replace", Params: []string{"old String", "with String"}, Result: "String", Intrinsic: "StringReplace"},
	{Owner: "String", Name: "replaceFirst", Params: []string{"old String", "with String"}, Result: "String", Intrinsic: "StringReplaceFirst"},
	// trim takes no CharacterSet: it removes whitespace and newlines, maxon's default.
	{Owner: "String", Name: "toLower", Result: "String", Intrinsic: "StringToLower"},
	{Owner: "String", Name: "toUpper", Result: "String", Intrinsic: "StringToUpper"},
	// A Character's members that read its bytes, which are maxon's: equality and order are of the bytes, and codepoint decodes the
	// first code point of the cluster.
	{Owner: "Character", Name: "byteLength", Result: "Count", Intrinsic: "CharacterByteLength", Measure: measureLength},
	// bytes and codepoints are views of a String of the character's bytes, as maxon's are of its toString(), which the
	// interpolation "{c}" is here.
	{Owner: "Character", Name: "bytes", Result: "ByteView", Intrinsic: "CharacterBytes"},
	{Owner: "Character", Name: "codepoints", Result: "CodepointView", Intrinsic: "CharacterCodepoints"},
	{Owner: "Character", Name: "codepoint", Result: "Codepoint", Intrinsic: "CharacterCodepoint"},
	{Owner: "Character", Name: "asciiValue", Result: "AsciiValue", Throws: "CharacterError", Intrinsic: "CharacterAsciiValue"},
	{Owner: "Character", Name: "equals", Params: []string{"other Character"}, Result: "Bool", Intrinsic: "CharacterEquals"},
	// advanceBy steps over the scalar values, so the surrogate block is no step, and fromCodepoint encodes one; each panics, as
	// maxon's does, on a surrogate, which a Codepoint holds, and advanceBy past the first or the last scalar value.
	{Owner: "Character", Name: "advanceBy", Params: []string{"n CodepointDelta"}, Result: "Character", Intrinsic: "CharacterAdvanceBy"},
	{Owner: "Character", Name: "fromCodepoint", Static: true, Params: []string{"cp Codepoint"}, Result: "Character", Intrinsic: "CharacterFromCodepoint"},
	// charAt is the cluster that starts at an index, and containsCharacter whether the string holds the character's bytes.
	{Owner: "String", Name: "charAt", Params: []string{"idx StringIndex"}, Result: "Character", Intrinsic: "StringCharAt"},
	{Owner: "String", Name: "containsCharacter", Params: []string{"character Character"}, Result: "Bool", Intrinsic: "StringContainsCharacter"},
	{Owner: "StringIndex", Name: "charIndex", Result: "Count", Intrinsic: "StringIndexCharIndex"},
	{Owner: "StringIndex", Name: "bytePos", Result: "Count", Intrinsic: "StringIndexBytePos"},

	// freeze takes a value and gives an immutable frozen value, which the last owner drops; share gives another owner
	// of the same frozen value, and is declared over any type, which the checker narrows; thaw gives an owned copy of what
	// a frozen value holds.
	{Name: "freeze", Generic: "T Droppable", Params: []string{"consumes x T"}, Result: "Frozen with T", Intrinsic: "Freeze", Checked: true},
	{Name: "share", Generic: "T", Params: []string{"x T"}, Result: "T", Intrinsic: "Share", Checked: true},
	{Name: "thaw", Generic: "T Copyable", Params: []string{"x Frozen with T"}, Result: "T", Intrinsic: "Thaw", Checked: true},
	// The float functions of maxon: trunc gives the integer toward zero and the others a float. Each takes a float of any
	// range, and an integer constant, which converts. A parameter named _ is positional, as a maxon builtin's are.
	{Name: "trunc", Params: []string{"_ Float"}, Result: "FullRangeInt", Intrinsic: "FloatTrunc"},
	{Name: "round", Params: []string{"_ Float"}, Result: "Float", Intrinsic: "FloatRound"},
	{Name: "floor", Params: []string{"_ Float"}, Result: "Float", Intrinsic: "FloatFloor"},
	{Name: "ceil", Params: []string{"_ Float"}, Result: "Float", Intrinsic: "FloatCeil"},
	{Name: "sqrt", Params: []string{"_ Float"}, Result: "Float", Intrinsic: "FloatSqrt"},
	{Name: "abs", Params: []string{"_ Float"}, Result: "Float", Intrinsic: "FloatAbs"},
	{Name: "min", Params: []string{"_ Float", "_ Float"}, Result: "Float", Intrinsic: "FloatMin"},
	{Name: "max", Params: []string{"_ Float", "_ Float"}, Result: "Float", Intrinsic: "FloatMax"},
	// exchange moves a value into a place and gives back the one that was there, so the place is never dropped.
	{Name: "exchange", Generic: "T", Params: []string{"mutates place T", "consumes value T"}, Result: "T", Intrinsic: "Exchange", OwnsOperands: true},

	// The OS functions are maxon's stdlib, names, labels, results and errors.
	{Owner: "CommandLine", Name: "args", Static: true, Result: "StringArray", Intrinsic: "CommandLineArgs"},
	{Owner: "Process", Name: "environmentVariable", Static: true, Params: []string{"name String"}, Result: "String", Throws: "ProcessIntrospectionError", Intrinsic: "ProcessEnvironmentVariable"},
	{Owner: "Process", Name: "executablePath", Static: true, Result: "FilePath", Throws: "ProcessIntrospectionError", Intrinsic: "ProcessExecutablePath"},
	// id is maxon's Process.id, a Pid.
	{Owner: "Process", Name: "id", Static: true, Result: "Pid", Intrinsic: "ProcessId"},
	// setExitCode is how a behaviour, which runs after main has returned, decides the code the process ends with.
	{Owner: "Process", Name: "setExitCode", Static: true, Params: []string{"code ExitCode"}, Intrinsic: "ProcessSetExitCode"},
	// exit ends the process at once with the code, as Rust's process::exit and Go's os.Exit do: nothing is dropped, no
	// other green thread or service finishes, and an executable that counts its boxes reports no leak. What was written
	// to standard output and error is out, since every write reaches them unbuffered. The checker takes a statement that
	// calls it for one that never completes, as a panic (check.exitsProcess). The ordinary way to end a program is to
	// return from main, with setExitCode for the code when behaviours run after it; maxon's library has no exit.
	{Owner: "Process", Name: "exit", Static: true, Params: []string{"code ExitCode"}, Intrinsic: "ProcessExitAtOnce"},
	// enterBackgroundPriority is maxon's Process.enterBackgroundPriority: this process, and the processes and threads it starts after it,
	// run at background scheduling priority, and the answer is the priority the system reports then, a second reading: Windows' priority
	// class (16384, BELOW_NORMAL_PRIORITY_CLASS) or a POSIX nice value (10). maxon's BackgroundPriority is a FullRangeInt.
	{Owner: "Process", Name: "enterBackgroundPriority", Static: true, Result: "FullRangeInt", Intrinsic: "ProcessEnterBackgroundPriority"},
	// nowNanos is maxon's Clock.nowNanos.
	{Owner: "Clock", Name: "nowNanos", Static: true, Result: "InstantNanos", Intrinsic: "ClockNowNanos"},
	// processorCount is maxon's Scheduler.processorCount, whose SchedulerProcessorCount is an unsigned 64-bit integer; here it is a
	// WorkerCount, at least 1, which a parallel loop's @workers setting takes as it is.
	{Owner: "Scheduler", Name: "processorCount", Static: true, Result: "WorkerCount", Intrinsic: "SchedulerProcessorCount"},
	// yield is maxon's Scheduler.yield: the coroutines of the caller's strand that wait to run, else the green threads that
	// are runnable, run before the caller goes on.
	{Owner: "Scheduler", Name: "yield", Static: true, Intrinsic: "SchedulerYield"},
	// pinToMachine and unpinFromMachine are maxon's, Go's LockOSThread and UnlockOSThread: the calling green thread runs only
	// on the thread running it now, and that thread runs no other green thread, until as many unpins as pins. A pin gives
	// whether there is a machine to pin to, which off a green thread is the thread itself.
	{Owner: "Scheduler", Name: "pinToMachine", Static: true, Result: "Bool", Intrinsic: "SchedulerPinToMachine"},
	{Owner: "Scheduler", Name: "unpinFromMachine", Static: true, Intrinsic: "SchedulerUnpinFromMachine"},
	// pinDepth is how many pins the calling green thread holds, and currentMachine the machine (thread) running it, numbered
	// from 1 in the order the threads started; 0 is no machine.
	{Owner: "Scheduler", Name: "pinDepth", Static: true, Result: "Count", Intrinsic: "SchedulerPinDepth"},
	{Owner: "Scheduler", Name: "currentMachine", Static: true, Result: "Count", Intrinsic: "SchedulerCurrentMachine"},
	// machineCpuCount is maxon's: the machine's logical processors, at least 1, whatever MAXON_MAX_PROCS asks.
	{Owner: "Scheduler", Name: "machineCpuCount", Static: true, Result: "Count", Intrinsic: "SchedulerMachineCpuCount"},
	// counters is maxon's: the scheduler's counts of its events, each read on its own as maxon's fourteen __Builtins.sched*
	// reads are (rt.schedCounter). Asking installs the scheduler, as maxon's does.
	{Owner: "Scheduler", Name: "counters", Static: true, Result: "SchedulerCounters", Intrinsic: "SchedulerCounters"},
	// quiesce is maxon's: the calling green thread waits until nothing else can run, every other processor idle with no timer,
	// event or blocking call pending, and answers how many green threads and behaviours are left live. One green thread waits
	// at a time: a second ends the program with maxon's runtime abort 123.
	{Owner: "Scheduler", Name: "quiesce", Static: true, Result: "Count", Intrinsic: "SchedulerQuiesce"},
	// shutdown is maxon's: the service's mailbox closes, so every later send fails with serviceStopped, and the messages
	// queued already run. It always succeeds.
	{Owner: "Service", Name: "shutdown", Intrinsic: "ServiceShutdown"},
	// stopNow ends a service whose type implements StopsNow at once: its mailbox closes as at shutdown, and the messages
	// queued are not handled: each drops what it holds, and the await of its reply fails with serviceStopped.
	{Owner: "Service", Name: "stopNow", Intrinsic: "ServiceStopNow"},
	// stopped is a promise of no value that the end of the service completes: once its mailbox is closed and its last message
	// has ended, or once it is freed. The checker gives the call its promise's type, which no row can name.
	{Owner: "Service", Name: "stopped", Intrinsic: "ServiceStopped"},
	// post makes a message to post to the service later, `h.post(T.Message.kind(...))`, a value of the service's own message
	// union whose kind gives no reply: the library's PostedMessage, whose record holds a hold on the service, which every
	// source of a posted message takes (notifyStopped, a socket's readiness). The checker types its argument and its result,
	// which no row can name.
	{Owner: "Service", Name: "post", Intrinsic: "ServicePost"},
	// notifyStopped tells a service by a message once the service ends: `h.notifyStopped(watcher.post(m))` posts m to the
	// service it was made for, as the runtime posts a message (README, "Stops"). The checker types its argument, the library's
	// PostedMessage, which no row can name.
	{Owner: "Service", Name: "notifyStopped", Intrinsic: "ServiceNotifyStopped"},
	// mostQueued is the most messages the service has had queued at once, as its slowed sends counted them: exact once that
	// passed a turn's worth, so a test holds backpressure to its bound without timing it.
	{Owner: "Service", Name: "mostQueued", Result: "Count", Intrinsic: "ServiceMostQueued", Raw: &rawSurface{What: "a service's queue length is read", Instead: "let the runtime's backpressure bound it"}},
	// wait, shutdown and stopNow end an owner, which each consumes: wait waits until the service has ended, however it ends,
	// shutdown closes its mailbox as a handle's does, so the messages queued still run, and stopNow ends it at once.
	{Owner: "ServiceOwner", Name: "wait", Self: "consumes", Intrinsic: "ServiceOwnerWait"},
	{Owner: "ServiceOwner", Name: "shutdown", Self: "consumes", Intrinsic: "ServiceOwnerShutdown"},
	{Owner: "ServiceOwner", Name: "stopNow", Self: "consumes", Intrinsic: "ServiceOwnerStopNow"},
	// cancel is maxon's: it consumes the promise; a coroutine that has not started never runs, and one that has runs on with
	// each sleep it is in or makes ending at once, and the cancel waits for it to finish and drops what it gave.
	{Owner: "Promise", Name: "cancel", Self: "consumes", Intrinsic: "PromiseCancel"},
	// answer is maxon's: it consumes the Reply and completes its sender's await with the value, which never waits.
	{Owner: "Reply", Name: "answer", Self: "consumes", Params: []string{"consumes value T"}, Intrinsic: "ReplyAnswer"},
	// replyLater is what `reply.later()` in a message calls, at the message's reply type: the message's own reply, taken
	// out of the behaviour that runs it, as a Reply.
	{Name: "replyLater", Generic: "T", Result: "Reply with T", Intrinsic: "ReplyLater", Field: "ReplyLater"},
	// awaitAny is maxon's: it waits until a promise of an array of them has finished and gives the index of the first that has,
	// consuming none; a slot a take left empty is skipped.
	{Owner: "Array", Name: "awaitAny", Result: "ElementIndex", Intrinsic: "ArrayAwaitAny", Checked: true},
	// isComplete is maxon's: whether the coroutine or the reply has finished, which neither waits nor consumes the promise.
	{Owner: "Promise", Name: "isComplete", Result: "Bool", Intrinsic: "PromiseIsComplete"},
	{Owner: "FilePath", Name: "from", Static: true, Params: []string{"path String"}, Result: "Self", Throws: "FilePathError", Intrinsic: "FilePathFrom"},
	{Owner: "FilePath", Name: "init", Static: true, Params: []string{"value String"}, Result: "Self", Intrinsic: "FilePathInit"},
	{Owner: "FilePath", Name: "toString", Result: "String", Intrinsic: "FilePathToString"},
	{Owner: "File", Name: "readText", Static: true, Params: []string{"path FilePath"}, Result: "String", Throws: "FileReadError", Intrinsic: "FileReadText"},
	// readBinary is maxon's: the whole content of a file as bytes, read as readText reads it.
	{Owner: "File", Name: "readBinary", Static: true, Params: []string{"path FilePath"}, Result: "ByteArray", Throws: "FileReadError", Intrinsic: "FileReadBinary"},
	{Owner: "File", Name: "writeText", Static: true, Params: []string{"path FilePath", "content String", "mode FilePermission = normal"}, Throws: "FileWriteError", Intrinsic: "FileWriteText"},
	{Owner: "File", Name: "writeBinary", Static: true, Params: []string{"path FilePath", "content ByteArray", "mode FilePermission = normal"}, Throws: "FileWriteError", Intrinsic: "FileWriteBinary", Spans: "OsWriteBinaryModeSpan"},
	{Owner: "File", Name: "rename", Static: true, Params: []string{"from FilePath", "to FilePath"}, Throws: "FileRenameError", Intrinsic: "FileRename"},
	// renameNew is maxon's: a rename onto a destination that must not be there, the check and the move one step, so that of two
	// renames onto one path exactly one wins and the other throws alreadyExists.
	{Owner: "File", Name: "renameNew", Static: true, Params: []string{"from FilePath", "to FilePath"}, Throws: "FileRenameError", Intrinsic: "FileRenameNew"},
	{Owner: "File", Name: "delete", Static: true, Params: []string{"path FilePath"}, Throws: "FileDeleteError", Intrinsic: "FileDelete"},
	// exists is maxon's File.exists: whether a file or a directory is at the path.
	{Owner: "File", Name: "exists", Static: true, Params: []string{"path FilePath"}, Result: "Bool", Intrinsic: "FileExists"},
	{Owner: "File", Name: "info", Static: true, Params: []string{"path FilePath"}, Result: "FileInfo", Throws: "FileInfoError", Intrinsic: "FileInfo"},
	// modeWord is the word of a file's kind and permission bits that the library's File.mode and File.linkMode read
	// (stdlib/system/file), of the link itself where followLinks is false; readLink is the text a symbolic link holds.
	{Owner: "File", Name: "modeWord", Static: true, Params: []string{"path FilePath", "followLinks Bool"}, Result: "Count", Throws: "FileInfoError", Intrinsic: "FileModeWord", Raw: &rawSurface{What: "a file's mode is read as a word", Instead: "use 'File.mode(path)' or 'File.linkMode(path)'"}},
	{Owner: "File", Name: "readLink", Static: true, Params: []string{"path FilePath"}, Result: "String", Throws: "FileLinkError", Intrinsic: "FileReadLink"},
	{Owner: "Directory", Name: "isDirectory", Static: true, Params: []string{"path FilePath"}, Result: "Bool", Intrinsic: "DirectoryIsDirectory"},
	// exists is maxon's name for the same question: a path that names an entry that is not a directory is not one.
	{Owner: "Directory", Name: "exists", Static: true, Params: []string{"path FilePath"}, Result: "Bool", Intrinsic: "DirectoryIsDirectory"},
	// create makes the missing parents too, and gives whether the directory is there after it.
	{Owner: "Directory", Name: "create", Static: true, Params: []string{"path FilePath"}, Result: "Bool", Intrinsic: "DirectoryCreate"},
	// list gives the path of each entry, the directory's path joined to its name.
	{Owner: "Directory", Name: "currentPath", Static: true, Result: "FilePath", Intrinsic: "DirectoryCurrentPath"},
	// systemTemporaryPath is the directory of temporary files as Go's os.TempDir names it (GetTempPathW on Windows, TMPDIR or
	// /tmp elsewhere), which the library's Directory.temporary gives.
	{Owner: "Directory", Name: "systemTemporaryPath", Static: true, Result: "FilePath", Throws: "ProcessIntrospectionError", Intrinsic: "DirectorySystemTemporaryPath", Raw: &rawSurface{What: "the system's directory of temporary files is asked of the runtime", Instead: "use 'Directory.temporary()'"}},
	// delete removes an empty directory: one that still holds an entry is refused (notEmpty), and a file or a link there is deleteFailed.
	{Owner: "Directory", Name: "delete", Static: true, Params: []string{"path FilePath"}, Throws: "DirectoryDeleteError", Intrinsic: "DirectoryDelete"},
	{Owner: "Directory", Name: "list", Static: true, Params: []string{"path FilePath"}, Result: "FilePathArray", Throws: "DirectoryListError", Intrinsic: "DirectoryList"},
	{Owner: "Subprocess", Name: "run", Static: true, Params: []string{"executable Executable", "arguments StringArray"}, Result: "CollectedOutput", Throws: "SubprocessError", Intrinsic: "SubprocessRun"},
	// A built-in's only default argument is the case of an enum ("= case"), so maxon's run with a deadline is a function of its own. A child
	// still running when the deadline passes is terminated, and the run throws timeout.
	{Owner: "Subprocess", Name: "runWithDeadline", Static: true, Params: []string{"executable Executable", "arguments StringArray", "deadline WaitDeadline"}, Result: "CollectedOutput", Throws: "SubprocessError", Intrinsic: "SubprocessRunWithDeadline"},
	// maxon's run with workingDirectory: WorkingDirectory.at(directory), a function of its own for the same reason: the child
	// starts in directory, relative to the caller's working directory, and the run has the deadline's.
	{Owner: "Subprocess", Name: "runInDirectory", Static: true, Params: []string{"executable Executable", "arguments StringArray", "directory FilePath", "deadline WaitDeadline"}, Result: "CollectedOutput", Throws: "SubprocessError", Intrinsic: "SubprocessRunInDirectory"},
	{Owner: "CollectedOutput", Name: "exitCode", Result: "ExitCode", Intrinsic: "CollectedOutputExitCode"},
	// The debug port, maxon's DebugPort over the Win32 debug API, as Debuggee's static functions; Windows only, so a call of
	// one on another system panics, as maxon's windowsDebugCall does. launch starts the program as the caller's debuggee
	// (DEBUG_ONLY_THIS_PROCESS), its output and error the caller's own or both the caller's error, and gives its process id;
	// the thread that launched it is the one that may wait for its events, so the caller pins itself to its machine first.
	// waitEvent gives the DEBUG_EVENT that came within the milliseconds, its bytes as the system wrote them, or none when
	// none did. A process or thread is named by the handle its event gave.
	{Owner: "Debuggee", Name: "launch", Static: true, Params: []string{"executable Executable", "arguments Array with String", "outputToError Bool"}, Result: "Count", Throws: "SubprocessError", Intrinsic: "DebuggeeLaunch"},
	{Owner: "Debuggee", Name: "waitEvent", Static: true, Params: []string{"budgetMs Count"}, Result: "Array with Byte", Intrinsic: "DebuggeeWaitEvent"},
	{Owner: "Debuggee", Name: "continueEvent", Static: true, Params: []string{"processId Count", "thread Count", "disposition DebugDisposition"}, Result: "Bool", Intrinsic: "DebuggeeContinueEvent"},
	{Owner: "Debuggee", Name: "readMemory", Static: true, Params: []string{"process Count", "address Count", "count Count"}, Result: "ByteArray", Throws: "DebuggeeError", Intrinsic: "DebuggeeReadMemory"},
	// writeCode lifts the protection of the code it writes and puts it back, and flushes the instruction cache over it.
	{Owner: "Debuggee", Name: "writeCode", Static: true, Params: []string{"process Count", "address Count", "content ByteArray"}, Throws: "DebuggeeError", Intrinsic: "DebuggeeWriteCode"},
	// readContext gives a thread's CONTEXT, its control, integer and floating-point registers, and writeContext writes one back.
	{Owner: "Debuggee", Name: "readContext", Static: true, Params: []string{"thread Count"}, Result: "Array with Byte", Throws: "DebuggeeError", Intrinsic: "DebuggeeReadContext"},
	{Owner: "Debuggee", Name: "writeContext", Static: true, Params: []string{"thread Count", "context Array with Byte"}, Throws: "DebuggeeError", Intrinsic: "DebuggeeWriteContext"},
	{Owner: "Debuggee", Name: "suspend", Static: true, Params: []string{"thread Count"}, Result: "Bool", Intrinsic: "DebuggeeSuspend"},
	{Owner: "Debuggee", Name: "resume", Static: true, Params: []string{"thread Count"}, Result: "Bool", Intrinsic: "DebuggeeResume"},
	{Owner: "Debuggee", Name: "breakIn", Static: true, Params: []string{"process Count"}, Result: "Bool", Intrinsic: "DebuggeeBreakIn"},
	{Owner: "Debuggee", Name: "detach", Static: true, Params: []string{"processId Count"}, Result: "Bool", Intrinsic: "DebuggeeDetach"},
	{Owner: "Debuggee", Name: "closeHandle", Static: true, Params: []string{"handle Count"}, Intrinsic: "DebuggeeCloseHandle"},
	{Owner: "Debuggee", Name: "terminate", Static: true, Params: []string{"process Count", "exitCode Count"}, Result: "Bool", Intrinsic: "DebuggeeTerminate"},
	{Owner: "CollectedOutput", Name: "succeeded", Result: "Bool", Intrinsic: "CollectedOutputSucceeded"},

	// The floors of maxon's Sleep and Scheduler, which the library tiers call. sleep is maxon's: the running green thread
	// parks for at least the milliseconds, and its strand's other coroutines run meanwhile; the library's sleep calls it.
	{Owner: "Builtins", Name: "sleep", Static: true, Params: []string{"_ Natural"}, Intrinsic: "Sleep", Instead: "sleep(milliseconds)"},
	// serviceUnderLoad is the floor of the library's underLoad(): whether the service whose message runs is behind.
	{Owner: "Builtins", Name: "serviceUnderLoad", Static: true, Result: "Bool", Intrinsic: "ServiceUnderLoad", Instead: "underLoad()"},
	// serviceStop and serviceStopNow are what `self.stop()` and `self.stopNow()` in a message call: the stops of the service
	// whose message runs, shutdown's and stopNow's.
	{Owner: "Builtins", Name: "serviceStop", Static: true, Intrinsic: "ServiceStopSelf", Instead: "self.stop()"},
	{Owner: "Builtins", Name: "serviceStopNow", Static: true, Intrinsic: "ServiceStopNowSelf", Instead: "self.stopNow()"},
	// The floors of the library's PendingView, the view a shedding policy's shed is given of the messages of its kinds that
	// are queued: the kind of one, and its mark, which sheds it or keeps it.
	{Owner: "Builtins", Name: "serviceViewMark", Static: true, Params: []string{"view Count", "index Count", "shed Bool"}, Intrinsic: "ServiceViewMark", Instead: "pending.shed(i) or pending.keep(i)"},
	{Owner: "Builtins", Name: "serviceViewMarked", Static: true, Params: []string{"view Count", "index Count"}, Result: "Bool", Intrinsic: "ServiceViewMarked", Instead: "pending.isShed(i)"},
	{Owner: "Builtins", Name: "cpuCount", Static: true, Result: "Count", Intrinsic: "SchedulerMachineCpuCount", Instead: "Scheduler.machineCpuCount()"},
	// The floors of MachinePin. pinToMachine pins the running green thread as Scheduler.pinToMachine does and gives the token of
	// the green thread that took the pin, 0 where there is no machine to pin to; unpinFromMachineOf undoes one pin of the green
	// thread the token names, and is a fatal error when the running green thread is not that one, as maxon's release is.
	{Owner: "Builtins", Name: "pinToMachine", Static: true, Result: "Count", Intrinsic: "SchedulerPinToken", Instead: "MachinePin.acquire()"},
	{Owner: "Builtins", Name: "unpinFromMachineOf", Static: true, Params: []string{"_ Count"}, Intrinsic: "SchedulerUnpinToken", Instead: "MachinePin.release()"},
	// The floors of the scheduler's waits and its question about itself. gtQuiesce is the floor of Scheduler.quiesce, gtIsComplete
	// of a promise's isComplete (its operand is the green-thread handle, a promise's `inner`), awaitAny of an array of promises'
	// awaitAny, and schedMaxActiveWorkers the high-water mark of the threads that run green threads, never below 1.
	{Owner: "Builtins", Name: "gtQuiesce", Static: true, Result: "Count", Intrinsic: "SchedulerQuiesce", Instead: "Scheduler.quiesce()"},
	{Owner: "Builtins", Name: "gtIsComplete", Static: true, Params: []string{"_ Count"}, Result: "Count", Intrinsic: "GtIsComplete", Instead: "promise.isComplete()"},
	{Owner: "Builtins", Name: "awaitAny", Static: true, Params: []string{"_ AnyArray"}, Result: "ElementIndex", Intrinsic: "BuiltinsAwaitAny", Instead: "promises.awaitAny()", Checked: true},
	{Owner: "Builtins", Name: "schedMaxActiveWorkers", Static: true, Result: "Count", Intrinsic: "SchedulerMaxActiveWorkers", Instead: "Scheduler.counters()"},
	// schedIdleProcessorCount, schedGtRecordsCarved and schedProcessorCount are maxon's: the processors on the idle list (Go's
	// sched.npidle), the green-thread records the scheduler's arena has carved (main's own is the first), and the processors
	// the scheduler resolved. The first two are fields of Scheduler.counters(), read by the same rt.schedCounter code; the third
	// is Scheduler.processorCount's WorkerCount, at least 1, where maxon's is a Count, so `schedProcessorCount() - 1` needs no try.
	{Owner: "Builtins", Name: "schedIdleProcessorCount", Static: true, Result: "Count", Intrinsic: "SchedulerIdleProcessorCount", Instead: "Scheduler.counters()"},
	{Owner: "Builtins", Name: "schedGtRecordsCarved", Static: true, Result: "Count", Intrinsic: "SchedulerGtRecordsCarved", Instead: "Scheduler.counters()"},
	{Owner: "Builtins", Name: "schedProcessorCount", Static: true, Result: "WorkerCount", Intrinsic: "SchedulerProcessorCount", Instead: "Scheduler.processorCount()"},
	{Owner: "Builtins", Name: "currentProcessId", Static: true, Result: "Count", Intrinsic: "ProcessId", Instead: "Process.id()"},
	{Owner: "Builtins", Name: "currentTimeNanos", Static: true, Result: "Count", Intrinsic: "ClockNowNanos", Instead: "Clock.nowNanos()"},
	// The other readings of the clocks maxon's Clock and WallClock are written on. A wall-clock reading is signed: it is
	// before 1970 for a time that is.
	{Owner: "Builtins", Name: "currentTimeMs", Static: true, Result: "InstantMs", Intrinsic: "ClockNowMillis", Instead: "Clock.nowMs()"},
	{Owner: "Builtins", Name: "tickCountMs", Static: true, Result: "InstantMs", Intrinsic: "ClockTickMillis", Instead: "Clock.osTickMs()"},
	{Owner: "Builtins", Name: "threadCpuTicks", Static: true, Result: "ThreadCpuTicks", Intrinsic: "ClockThreadCpuTicks", Instead: "Clock.threadCpuTicks()"},
	{Owner: "Builtins", Name: "currentUnixTimeSeconds", Static: true, Result: "UnixSeconds", Intrinsic: "ClockUnixSeconds", Instead: "WallClock.nowUnixSeconds()"},
	{Owner: "Builtins", Name: "currentUnixTimeNanos", Static: true, Result: "UnixNanos", Intrinsic: "ClockUnixNanos", Instead: "WallClock.nowUnixNanos()"},
	// The Date field of a server's answer (RFC 9110 §6.6.1): the wall clock's second as an IMF-fixdate, which each processor
	// formats once a second and keeps, so an answer copies it.
	{Owner: "Builtins", Name: "httpDateInto", Static: true, Params: []string{"mutates _ ManagedMemory with Byte", "_ Count"}, Intrinsic: "ClockHttpDateInto", Instead: "the Date field HttpServer states"},
	// readStdin is maxon's: up to the count of bytes of standard input, of any integer type that is not negative, in a fresh buffer, empty only at the end.
	// stdoutWantsAnsiColor is whether standard output is a character device, NO_COLOR is unset and TERM is not dumb, as maxon's
	// runtime asks. runWithInput is Subprocess.runWithDeadline with the child's standard input a pipe that holds the input and
	// then ends: what maxon's Configuration.standardInput of InputSource.bytes gives, which the compiler's test runner and
	// interpreter run children with until maxon's Subprocess converts.
	{Owner: "Builtins", Name: "readStdin", Static: true, Params: []string{"_ Natural"}, Result: "ManagedMemory with Byte", Intrinsic: "ReadStdin", Instead: "Console.stdin().readBytes(n)"},
	// osEnvironmentEntry is maxon's: the NAME=VALUE entry of this process's environment at an index, in the order the system
	// reports them, in a fresh buffer of bytes: empty past the last entry, and one NUL byte where the system handed over no
	// environment, neither of which an entry can be.
	{Owner: "Builtins", Name: "osEnvironmentEntry", Static: true, Params: []string{"_ ElementIndex"}, Result: "ManagedMemory with Byte", Intrinsic: "OsEnvironmentEntry", Instead: "Process.currentEnvironmentEntries()"},
	// commandLineArg is maxon's: the program's argument at an index, the program's own name first, in a fresh buffer of bytes,
	// empty past the last, which the library's String.init reads.
	{Owner: "Builtins", Name: "commandLineArg", Static: true, Params: []string{"_ ElementIndex"}, Result: "ManagedMemory with Byte", Intrinsic: "OsCommandLineArg", Instead: "CommandLine.args()"},
	// managedIsNull is maxon's test of a buffer that a producer may answer with no record: 1 for none, 0 for a buffer. Every
	// producer here answers a buffer, empty where maxon's answers none, so it is 0.
	{Owner: "Builtins", Name: "managedIsNull", Static: true, Params: []string{"_ ManagedMemory with Byte"}, Result: "FullRangeInt", Intrinsic: "ManagedIsNull", Instead: "Subprocess"},
	// forceSegfault is maxon's deliberate fault, a store through address 0 in the runtime (rt.forceSegfault), which the fault
	// handler turns into maxon's panic line and exit 1; the interpreter stops the program with the same line.
	{Owner: "Builtins", Name: "forceSegfault", Static: true, Intrinsic: "ForceSegfault", Instead: noPublicReplacement},
	// The floors of maxon's Process.isAlive, namespace and endDescendants, and of its executablePath, which the library's
	// stdlib/system/process writes over them. processIsAlive takes the id as a word of no sign, where maxon's takes a signed one: a Pid
	// goes into it whole, and an id past what a host hands out answers false either way. processNamespace and executablePath give a
	// fresh buffer of bytes, empty where the host cannot say. processEndDescendants ends every live descendant of this process,
	// writes them into the buffer as `<pid> <name>` lines, as many bytes as fit of as many as the capacity says, and gives the bytes
	// the whole report needs, or a negative number where the host could not list every descendant or one did not end.
	// runProcess is maxon's: it runs a whole command line, which Windows hands to CreateProcessW as it stands with no shell and
	// the other systems to /bin/sh -c, with this process's standard streams, parks until the child exits and gives its exit code.
	{Owner: "Builtins", Name: "runProcess", Static: true, Params: []string{"_ String"}, Result: "FullRangeInt", Throws: "RunProcessError", Intrinsic: "BuiltinsRunProcess", Instead: "Subprocess.run(executable, arguments: arguments)"},
	// processSetPriority and processPriority are the floors of the library's Process.setPriority and Process.priority: the
	// first sets the process's scheduling priority to a raw level of the host (a Windows priority class, or a nice value on Linux
	// and macOS, which on Linux is set on every thread of the process) and gives 0, or 1 where the host refuses it for want of
	// privilege, 2 where it refuses it otherwise, or 3 where threads kept starting while every thread was set; the second gives the
	// raw level the host reports now.
	{Owner: "Builtins", Name: "processSetPriority", Static: true, Params: []string{"_ FullRangeInt"}, Result: "FullRangeInt", Intrinsic: "ProcessSetPriority", Instead: "Process.setPriority(level)"},
	{Owner: "Builtins", Name: "processPriority", Static: true, Result: "FullRangeInt", Intrinsic: "ProcessPriority", Instead: "Process.priority()"},
	{Owner: "Builtins", Name: "processIsAlive", Static: true, Params: []string{"_ Natural"}, Result: "Bool", Intrinsic: "ProcessIsAlive", Instead: "Process.isAlive(pid)"},
	{Owner: "Builtins", Name: "processNamespace", Static: true, Result: "ManagedMemory with Byte", Intrinsic: "ProcessNamespace", Instead: "Process.namespace()"},
	{Owner: "Builtins", Name: "processEndDescendants", Static: true, Params: []string{"mutates _ ManagedMemory with Byte", "_ Natural"}, Result: "FullRangeInt", Intrinsic: "ProcessEndDescendants", Instead: "Process.endDescendants()"},
	{Owner: "Builtins", Name: "executablePath", Static: true, Result: "ManagedMemory with Byte", Intrinsic: "ProcessExecutablePathBytes", Instead: "Process.executablePath()"},
	// The floors of maxon's debugger and sampler surface, stdlib/system/debuggee (maxon's stdlib/Debuggee.maxon and
	// Sampler.maxon over its Compiler/Runtime/ProfileRuntime.maxon and DebugHostRuntime.maxon): words in and a word out, as
	// maxon's machine-word intrinsics are, each argument a MachineWord, which any integer goes into as its bits, and each result a
	// signed word. pagesReserve reserves and commits pages of their own for a number of bytes and gives their base, 0 where the
	// system refuses; pagesRelease gives them back, so a read of them afterwards faults. handleClose closes a handle of the
	// sampler (CloseHandle on Windows, a Mach port's right on macOS, the seized table on Linux). profileReadWord and profileWriteWord read and write the
	// word at an address and a byte offset, which the caller has bounded. debugProcessSignal sends a POSIX signal to a process
	// and gives 1 where the system took it, else 0. The debug* rows of the debug port are the Win32 debug API's calls over
	// words, the addresses of the caller's scratch region among them, each giving what its call returns, and the trace rows
	// ptrace's, wait4's, process_vm_readv's and tgkill's on Linux; each panics on the systems that have no such call, where
	// maxon's library calls none.
	{Owner: "Builtins", Name: "pagesReserve", Static: true, Params: []string{"_ Natural"}, Result: "Natural", Intrinsic: "PagesReserve", Instead: "DebugPort.create()"},
	{Owner: "Builtins", Name: "pagesRelease", Static: true, Params: []string{"_ Natural", "_ Natural"}, Intrinsic: "PagesRelease", Instead: "DebugPort.close()"},
	{Owner: "Builtins", Name: "handleClose", Static: true, Params: []string{"_ MachineWord"}, Intrinsic: "HandleClose", Instead: "SampledProcess.close()"},
	{Owner: "Builtins", Name: "profileTimerCreate", Static: true, Result: "FullRangeInt", Intrinsic: "ProfileTimerCreate", Instead: "SampleTimer.create(interval)"},
	{Owner: "Builtins", Name: "profileReadWord", Static: true, Params: []string{"_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "ProfileReadWord", Instead: noPublicReplacement},
	{Owner: "Builtins", Name: "profileWriteWord", Static: true, Params: []string{"_ MachineWord", "_ MachineWord", "_ MachineWord"}, Intrinsic: "ProfileWriteWord", Instead: noPublicReplacement},
	{Owner: "Builtins", Name: "debugProcessSignal", Static: true, Params: []string{"_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "DebugProcessSignal", Instead: "signalProcess(process, signal: s)"},
	{Owner: "Builtins", Name: "debugReadMemory", Static: true, Params: []string{"_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "PortReadMemory", Instead: "DebugPort"},
	{Owner: "Builtins", Name: "debugWriteMemory", Static: true, Params: []string{"_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "PortWriteMemory", Instead: "DebugPort"},
	{Owner: "Builtins", Name: "debugReadContext", Static: true, Params: []string{"_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "PortReadContext", Instead: "DebugPort"},
	{Owner: "Builtins", Name: "debugWriteContext", Static: true, Params: []string{"_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "PortWriteContext", Instead: "DebugPort"},
	{Owner: "Builtins", Name: "debugWaitEvent", Static: true, Params: []string{"_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "PortWaitEvent", Instead: "DebugPort"},
	{Owner: "Builtins", Name: "debugContinueEvent", Static: true, Params: []string{"_ MachineWord", "_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "PortContinueEvent", Instead: "DebugPort"},
	{Owner: "Builtins", Name: "debugBreakProcess", Static: true, Params: []string{"_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "PortBreakProcess", Instead: "DebugPort"},
	{Owner: "Builtins", Name: "debugDetachProcess", Static: true, Params: []string{"_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "PortDetachProcess", Instead: "DebugPort"},
	{Owner: "Builtins", Name: "debugProtectRegion", Static: true, Params: []string{"_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "PortProtectRegion", Instead: "DebugPort"},
	{Owner: "Builtins", Name: "debugFlushCode", Static: true, Params: []string{"_ MachineWord", "_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "PortFlushCode", Instead: "DebugPort"},
	{Owner: "Builtins", Name: "debugCloseHandle", Static: true, Params: []string{"_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "PortCloseHandle", Instead: "DebugPort"},
	{Owner: "Builtins", Name: "debugSuspendThread", Static: true, Params: []string{"_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "PortSuspendThread", Instead: "DebugPort"},
	{Owner: "Builtins", Name: "debugResumeThread", Static: true, Params: []string{"_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "PortResumeThread", Instead: "DebugPort"},
	// The floors of maxon's sampler (stdlib/Sampler.maxon over Compiler/Runtime/ProfileRuntime.maxon and MachHostRuntime.maxon):
	// the Mach calls of macOS's (profileMach*, the sample routine profileMachSample that suspends a thread, reads its state and
	// copies its stack, and resumes it on every path), Windows' process and thread walk, cycle counter, sample routine,
	// waitable timer and module list, Linux's seized table (profileSeizedOpen, which holds the token of the MachinePin its caller
	// surrendered, and profileSeizedKill; handleClose of a table detaches its threads and lifts the pin), and the microsecond
	// sleep of macOS and Linux; each panics on a system that has no such call, where maxon's library calls none.
	{Owner: "Builtins", Name: "profileMachSelfTask", Static: true, Result: "FullRangeInt", Intrinsic: "ProfileMachSelfTask", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileMachTaskForPid", Static: true, Params: []string{"_ MachineWord", "_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "ProfileMachTaskForPid", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileMachTaskThreads", Static: true, Params: []string{"_ MachineWord", "_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "ProfileMachTaskThreads", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileMachThreadInfo", Static: true, Params: []string{"_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "ProfileMachThreadInfo", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileMachReadMemory", Static: true, Params: []string{"_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "ProfileMachReadMemory", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileMachTaskInfo", Static: true, Params: []string{"_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "ProfileMachTaskInfo", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileMachReleasePort", Static: true, Params: []string{"_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "ProfileMachReleasePort", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileMachReleaseMemory", Static: true, Params: []string{"_ MachineWord", "_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "ProfileMachReleaseMemory", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileMachSample", Static: true, Params: []string{"_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "ProfileMachSample", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileSleepMicros", Static: true, Params: []string{"_ MachineWord"}, Intrinsic: "ProfileSleepMicros", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileOpenTarget", Static: true, Params: []string{"_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "ProfileOpenTarget", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileNextThread", Static: true, Params: []string{"_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "ProfileNextThread", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileThreadId", Static: true, Params: []string{"_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "ProfileThreadId", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileThreadCycles", Static: true, Params: []string{"_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "ProfileThreadCycles", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileSample", Static: true, Params: []string{"_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "ProfileSample", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileTimerWait", Static: true, Params: []string{"_ MachineWord", "_ MachineWord"}, Intrinsic: "ProfileTimerWait", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileNowFileTime", Static: true, Result: "FullRangeInt", Intrinsic: "ProfileNowFileTime", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileModuleSnapshot", Static: true, Params: []string{"_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "ProfileModuleSnapshot", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileModuleFirst", Static: true, Params: []string{"_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "ProfileModuleFirst", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileModuleNext", Static: true, Params: []string{"_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "ProfileModuleNext", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileQueryProcess", Static: true, Params: []string{"_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "ProfileQueryProcess", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileReadRemote", Static: true, Params: []string{"_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "ProfileReadRemote", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileClose", Static: true, Params: []string{"_ MachineWord"}, Intrinsic: "ProfileClose", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileSeizedOpen", Static: true, Params: []string{"_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "ProfileSeizedOpen", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "profileSeizedKill", Static: true, Params: []string{"_ MachineWord", "_ MachineWord"}, Intrinsic: "ProfileSeizedKill", Instead: "SampledProcess"},
	{Owner: "Builtins", Name: "debugTraceRequest", Static: true, Params: []string{"_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "TraceRequest", Instead: "ProcessTrace"},
	{Owner: "Builtins", Name: "debugTraceeRead", Static: true, Params: []string{"_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "TraceeRead", Instead: "ProcessTrace"},
	{Owner: "Builtins", Name: "debugAwaitTracee", Static: true, Params: []string{"_ MachineWord", "_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "TraceAwait", Instead: "ProcessTrace"},
	{Owner: "Builtins", Name: "debugThreadSignal", Static: true, Params: []string{"_ MachineWord", "_ MachineWord", "_ MachineWord"}, Result: "FullRangeInt", Intrinsic: "TraceThreadSignal", Instead: "ProcessTrace"},
	// The floors of maxon's named shared section, stdlib/system/sharedmemory (maxon's stdlib/SharedMemory.maxon over its
	// Compiler/Runtime/SharedMemoryRuntime.maxon): words in and a word out, the name a cstring. sharedMemoryCreate publishes a
	// section of a number of bytes under a name and gives its handle, -1 where the name is published already and 0 where the
	// system refuses; sharedMemoryAdopt opens the section published under a name, no smaller than the bytes, and gives its
	// handle, -2 where nothing is published there yet and 0 where it is smaller or the system refuses; sharedMemoryMap maps a
	// number of bytes of a section into the process and gives the base, 0 where the system refuses. sharedMemoryReadWord and
	// sharedMemoryWriteWord read the word at a base and a byte offset with an acquire load and write it with a release store,
	// and sharedMemoryCopyOut copies a number of bytes from there into a fresh byte array; the caller has bounded each.
	// sharedMemoryClose, the publisher's teardown, unmaps the view, closes the handle and withdraws the name;
	// sharedMemoryRelease, an adopter's, leaves the name.
	{Owner: "Builtins", Name: "sharedMemoryCreate", Static: true, Params: []string{"_ CString", "_ Natural"}, Result: "FullRangeInt", Intrinsic: "SharedMemoryCreate", Instead: "SharedSegment.create(name, bytes: n)"},
	{Owner: "Builtins", Name: "sharedMemoryAdopt", Static: true, Params: []string{"_ CString", "_ Natural"}, Result: "FullRangeInt", Intrinsic: "SharedMemoryAdopt", Instead: "SharedSegment.create(name, bytes: n)"},
	{Owner: "Builtins", Name: "sharedMemoryMap", Static: true, Params: []string{"_ Natural", "_ Natural"}, Result: "Natural", Intrinsic: "SharedMemoryMap", Instead: "SharedSegment.create(name, bytes: n)"},
	{Owner: "Builtins", Name: "sharedMemoryReadWord", Static: true, Params: []string{"_ Natural", "_ Natural"}, Result: "FullRangeInt", Intrinsic: "SharedMemoryReadWord", Instead: "SharedSegment.readWord(offset)"},
	{Owner: "Builtins", Name: "sharedMemoryWriteWord", Static: true, Params: []string{"_ Natural", "_ Natural", "_ FullRangeInt"}, Intrinsic: "SharedMemoryWriteWord", Instead: "SharedSegment.writeWord(offset, value: v)"},
	{Owner: "Builtins", Name: "sharedMemoryCopyOut", Static: true, Params: []string{"_ Natural", "_ Natural", "_ Natural"}, Result: "ManagedMemory with Byte", Intrinsic: "SharedMemoryCopyOut", Instead: "SharedSegment.copyOut(offset, byteCount: n)"},
	{Owner: "Builtins", Name: "sharedMemoryClose", Static: true, Params: []string{"_ Natural", "_ Natural", "_ Natural", "_ CString"}, Intrinsic: "SharedMemoryClose", Instead: "the drop of a SharedSegment"},
	{Owner: "Builtins", Name: "sharedMemoryRelease", Static: true, Params: []string{"_ Natural", "_ Natural", "_ Natural"}, Intrinsic: "SharedMemoryRelease", Instead: "the drop of a SharedSegment"},
	// sharedMemoryHoldName is minimaxon's: a new copy of what withdraws a published name (the path of shm_unlink or of the file
	// of /dev/shm; 0 on Windows, where the section takes its name with it), which the drop of the segment that published it
	// withdraws and frees.
	{Owner: "Builtins", Name: "sharedMemoryHoldName", Static: true, Params: []string{"_ CString"}, Result: "Natural", Intrinsic: "SharedMemoryHoldName", Instead: "SharedSegment.create(name, bytes: n)"},
	// The subprocess rows are maxon's `__Builtins.subprocess*` (specs/subprocess-builtins.md), the floor of its Subprocess.maxon, but
	// for the kill and the signal that no corpus file calls: a spawn that gives a handle (or -1), or the id of a detached child, a wait
	// that collects the output of the child it names into a result, the readers of that result, the streaming child (a spawn whose
	// input is written and whose output is read by calls, its waits and polls) and the helpers. A handle and a result are each a word that names a slot of the
	// runtime's table and the generation the slot is in, so a word that names nothing live (a released one, one that was
	// never given, -1) is a failure and never a fault. A cstring is the two words of a String, which the row copies where it
	// hands the bytes to the system and frees on every way out. The results that are words are signed where maxon's are, and
	// subprocessResultDurationMs is a natural number, which maxon's library passes on as a DurationMs.
	{Owner: "Builtins", Name: "subprocessSpawn", Static: true, Params: []string{"_ ManagedMemory with Byte", "_ ElementIndex", "_ CString", "_ ManagedMemory with Byte", "_ Natural", "_ Natural", "_ CString", "_ Natural", "_ CString", "_ Natural", "_ Natural", "_ CString", "_ Natural", "_ Natural", "_ Natural"}, Result: "FullRangeInt", Intrinsic: "SubprocessSpawn", Instead: "Subprocess.run or a Configuration's run()"},
	{Owner: "Builtins", Name: "subprocessDetach", Static: true, Params: []string{"_ ManagedMemory with Byte", "_ ElementIndex", "_ CString", "_ ManagedMemory with Byte", "_ Natural", "_ Natural", "_ CString", "_ Natural", "_ CString", "_ Natural", "_ Natural", "_ CString", "_ Natural", "_ Natural", "_ Natural"}, Result: "FullRangeInt", Intrinsic: "SubprocessSpawn", Instead: "Subprocess.run or a Configuration's run()"},
	{Owner: "Builtins", Name: "subprocessGetPid", Static: true, Params: []string{"_ FullRangeInt"}, Result: "FullRangeInt", Intrinsic: "SubprocessGetPid", Instead: "Subprocess.run or a Configuration's run()"},
	{Owner: "Builtins", Name: "subprocessWaitCollect", Static: true, Params: []string{"_ FullRangeInt", "_ Natural"}, Result: "FullRangeInt", Intrinsic: "SubprocessWaitCollect", Instead: "Subprocess.run or a Configuration's run()"},
	{Owner: "Builtins", Name: "subprocessResultStatusKind", Static: true, Params: []string{"_ FullRangeInt"}, Result: "FullRangeInt", Intrinsic: "SubprocessResultStatusKind", Instead: "Subprocess.run or a Configuration's run()"},
	{Owner: "Builtins", Name: "subprocessResultStatusCode", Static: true, Params: []string{"_ FullRangeInt"}, Result: "FullRangeInt", Intrinsic: "SubprocessResultStatusCode", Instead: "Subprocess.run or a Configuration's run()"},
	{Owner: "Builtins", Name: "subprocessResultStdout", Static: true, Params: []string{"_ FullRangeInt"}, Result: "ManagedMemory with Byte", Intrinsic: "SubprocessResultStdout", Instead: "Subprocess.run or a Configuration's run()"},
	{Owner: "Builtins", Name: "subprocessResultStderr", Static: true, Params: []string{"_ FullRangeInt"}, Result: "ManagedMemory with Byte", Intrinsic: "SubprocessResultStderr", Instead: "Subprocess.run or a Configuration's run()"},
	{Owner: "Builtins", Name: "subprocessResultDurationMs", Static: true, Params: []string{"_ FullRangeInt"}, Result: "Natural", Intrinsic: "SubprocessResultDurationMs", Instead: "Subprocess.run or a Configuration's run()"},
	{Owner: "Builtins", Name: "subprocessResultRelease", Static: true, Params: []string{"_ FullRangeInt"}, Intrinsic: "SubprocessResultRelease", Instead: "Subprocess.run or a Configuration's run()"},
	{Owner: "Builtins", Name: "subprocessReleaseHandle", Static: true, Params: []string{"_ FullRangeInt"}, Intrinsic: "SubprocessReleaseHandle", Instead: "Subprocess.run or a Configuration's run()"},
	{Owner: "Builtins", Name: "subprocessEndTree", Static: true, Params: []string{"_ FullRangeInt"}, Result: "FullRangeInt", Intrinsic: "SubprocessEndTree", Instead: "Subprocess.run or a Configuration's run()"},
	{Owner: "Builtins", Name: "subprocessSpawnStreaming", Static: true, Params: []string{"_ ManagedMemory with Byte", "_ ElementIndex", "_ CString", "_ Natural", "_ ManagedMemory with Byte", "_ Natural"}, Result: "FullRangeInt", Intrinsic: "SubprocessSpawnStreaming", Instead: "StreamingSubprocess"},
	{Owner: "Builtins", Name: "subprocessReadAvailable", Static: true, Params: []string{"_ FullRangeInt", "_ FullRangeInt", "_ FullRangeInt"}, Result: "ManagedMemory with Byte", Intrinsic: "SubprocessReadAvailable", Instead: "StreamingSubprocess"},
	{Owner: "Builtins", Name: "subprocessStdoutState", Static: true, Params: []string{"_ FullRangeInt"}, Result: "SubprocessStreamState", Intrinsic: "SubprocessStdoutState", Instead: "StreamingSubprocess"},
	{Owner: "Builtins", Name: "subprocessStderrState", Static: true, Params: []string{"_ FullRangeInt"}, Result: "SubprocessStreamState", Intrinsic: "SubprocessStderrState", Instead: "StreamingSubprocess"},
	{Owner: "Builtins", Name: "subprocessWriteStdinAll", Static: true, Params: []string{"_ FullRangeInt", "_ CString"}, Result: "FullRangeInt", Intrinsic: "SubprocessWriteStdinAll", Instead: "StreamingSubprocess"},
	{Owner: "Builtins", Name: "subprocessWriteStdinBytes", Static: true, Params: []string{"_ FullRangeInt", "_ CString", "_ Natural"}, Result: "FullRangeInt", Intrinsic: "SubprocessWriteStdinBytes", Instead: "StreamingSubprocess"},
	{Owner: "Builtins", Name: "subprocessQueueStdin", Static: true, Params: []string{"_ FullRangeInt", "_ CString", "_ Natural"}, Result: "FullRangeInt", Intrinsic: "SubprocessQueueStdin", Instead: "StreamingSubprocess"},
	{Owner: "Builtins", Name: "subprocessPushStdin", Static: true, Params: []string{"_ FullRangeInt"}, Result: "FullRangeInt", Intrinsic: "SubprocessPushStdin", Instead: "StreamingSubprocess"},
	{Owner: "Builtins", Name: "subprocessAwaitStdinWritable", Static: true, Params: []string{"_ FullRangeInt", "_ Natural"}, Result: "FullRangeInt", Intrinsic: "SubprocessAwaitStdinWritable", Instead: "StreamingSubprocess"},
	{Owner: "Builtins", Name: "subprocessCloseStdin", Static: true, Params: []string{"_ FullRangeInt"}, Intrinsic: "SubprocessCloseStdin", Instead: "StreamingSubprocess"},
	{Owner: "Builtins", Name: "subprocessWaitExit", Static: true, Params: []string{"_ FullRangeInt", "_ Natural"}, Result: "FullRangeInt", Intrinsic: "SubprocessWaitExit", Instead: "StreamingSubprocess"},
	{Owner: "Builtins", Name: "subprocessPollExit", Static: true, Params: []string{"_ FullRangeInt"}, Result: "FullRangeInt", Intrinsic: "SubprocessPollExit", Instead: "StreamingSubprocess"},
	{Owner: "Builtins", Name: "subprocessExitSignal", Static: true, Params: []string{"_ FullRangeInt"}, Result: "FullRangeInt", Intrinsic: "SubprocessExitSignal", Instead: "StreamingSubprocess"},
	{Owner: "Builtins", Name: "subprocessLastErrorCode", Static: true, Result: "FullRangeInt", Intrinsic: "SubprocessLastErrorCode", Instead: "Subprocess.run or a Configuration's run()"},
	{Owner: "Builtins", Name: "subprocessLastErrorMessage", Static: true, Result: "ManagedMemory with Byte", Intrinsic: "SubprocessLastErrorMessage", Instead: "Subprocess.run or a Configuration's run()"},
	{Owner: "Builtins", Name: "subprocessResolveOnPath", Static: true, Params: []string{"_ CString"}, Result: "ManagedMemory with Byte", Intrinsic: "SubprocessResolveOnPath", Instead: "Subprocess.run or a Configuration's run()"},
	{Owner: "Builtins", Name: "runWithInput", Static: true, Params: []string{"executable Executable", "arguments Array with String", "input String", "deadline WaitDeadline"}, Result: "CollectedOutput", Throws: "SubprocessError", Intrinsic: "SubprocessRunWithInput", Instead: "a Configuration whose standardInput is InputSource.bytes(text)"},
	{Owner: "Builtins", Name: "stdoutWantsAnsiColor", Static: true, Result: "Bool", Intrinsic: "StdoutWantsColor", Instead: "Console.stdoutWantsColor()"},
	// endChildrenWithProcess is minimaxon's, for a runner that starts many programs: every process this one starts that does not leave
	// it (a detached child does) ends when this process does, however it dies, so that a runner killed between the start of a child
	// and the end of its wait leaves nothing behind. It answers whether the system holds them to that: Windows does, by a job that
	// kills what it holds when its handle closes (a refusal, as where this process is in a job that cannot nest, leaves it as it was);
	// Linux and macOS have no such hold and answer false.
	{Owner: "Builtins", Name: "endChildrenWithProcess", Static: true, Result: "Bool", Intrinsic: "EndChildrenWithProcess", Instead: "a deadline on the child's Subprocess.run"},
	// floatToBits is the 64 bits of a double read as an integer, as maxon's is: a reinterpretation, which the library's
	// float hash folds.
	{Owner: "Builtins", Name: "floatToBits", Static: true, Params: []string{"_ Float"}, Result: "FullRangeInt", Intrinsic: "FloatToBits", Instead: "the float's own operations", Checked: true},
	// fillRandom overwrites every byte of a buffer of bytes with the system's entropy, which Random.bytes asks for. It gives 0 where
	// maxon's gives a non-zero answer for a refusal, which here is a panic.
	{Owner: "Builtins", Name: "fillRandom", Static: true, Params: []string{"mutates _ ManagedMemory with Byte"}, Result: "Count", Intrinsic: "RandomFill", Instead: "Random.bytes(count)"},
	// bitsToFloat is its inverse: the double whose 64 bits are the integer, the only way to make an infinity or a NaN.
	{Owner: "Builtins", Name: "bitsToFloat", Static: true, Params: []string{"_ FullRangeInt"}, Result: "Float", Intrinsic: "BitsToFloat", Instead: "the float's own operations"},
	// The members of __DebugStream, maxon's (specs/debugstream-name-id.md, debugstream-log-events.md). nameId is the id of
	// the name a string literal writes: the program's names are numbered from 1 in the order of the modules and of the calls
	// in each, a name written twice has one id, and the empty name is 0. A build without --debugstream, the only build here,
	// writes no event: enabled is false and the four that emit are no code. Every argument is positional, a word but the
	// message of text, which is borrowed.
	{Owner: "DebugStream", Name: "nameId", Static: true, Params: []string{"_ String"}, Result: "Count", Intrinsic: "DebugStreamNameId"},
	{Owner: "DebugStream", Name: "enabled", Static: true, Result: "Bool", Intrinsic: "DebugStreamEnabled"},
	{Owner: "DebugStream", Name: "phaseBegin", Static: true, Params: []string{"_ FullRangeInt", "_ FullRangeInt"}, Intrinsic: "DebugStreamPhaseBegin"},
	{Owner: "DebugStream", Name: "phaseEnd", Static: true, Params: []string{"_ FullRangeInt", "_ FullRangeInt"}, Intrinsic: "DebugStreamPhaseEnd"},
	{Owner: "DebugStream", Name: "event", Static: true, Params: []string{"_ FullRangeInt", "_ FullRangeInt", "_ FullRangeInt", "_ FullRangeInt", "_ FullRangeInt", "_ FullRangeInt"}, Intrinsic: "DebugStreamEvent"},
	{Owner: "DebugStream", Name: "text", Static: true, Params: []string{"_ FullRangeInt", "_ FullRangeInt", "_ FullRangeInt", "_ String"}, Intrinsic: "DebugStreamText"},
	// The seeded hash of maxon's runtime, its software fold: hashSeed is the fold of no bytes under the process's secret,
	// which a Hasher starts from; hashWord and hashBytes fold a word or the bytes of a span of an array under a seed;
	// drawHashSeed draws a fresh secret from the system, or the next of the pinned process's sequence.
	// ucdByteAt and ucdI64At are maxon's raw reads of its checked-in Unicode tables (specs/builtins-ucd.md), which its
	// stdlib/helpers/string/unicodeCategory.maxon is written on: the General_Category byte of a BMP code point, indexed
	// directly, and entry i of the sorted supplementary ranges, a range's first code point in bits 0 to 20, its last in bits
	// 21 to 41 and its category in bits 42 to 46. The label is a string literal that names the table its intrinsic reads
	// (checkUcdByteAtArgs); the tables are internal/textgen's, in runtime/unicode_gen.maxon.
	{Owner: "Builtins", Name: "ucdByteAt", Static: true, Params: []string{"label String", "offset Natural"}, Result: "Byte", Intrinsic: "UcdByteAt", Instead: "unicodeGeneralCategory(cp)", Checked: true, OwnsOperands: true},
	{Owner: "Builtins", Name: "ucdI64At", Static: true, Params: []string{"label String", "index FullRangeInt"}, Result: "FullRangeInt", Intrinsic: "UcdI64At", Instead: "unicodeGeneralCategory(cp)", Checked: true, OwnsOperands: true},
	// trailingZeros is the number of 0 bits of a word below its lowest 1 bit, and 64 for 0: the place of the first match
	// in a word of matches, one instruction where the machine has one.
	{Owner: "Builtins", Name: "trailingZeros", Static: true, Params: []string{"_ Count"}, Result: "Count", Intrinsic: "TrailingZeros", Instead: "a loop over the word's bits"},
	// mulHigh is the high word of the 128-bit product of two words of no sign, one instruction on every target, of which
	// the library's Poly1305 makes its products of 64-bit limbs.
	{Owner: "Builtins", Name: "mulHigh", Static: true, Params: []string{"_ Count", "_ Count"}, Result: "Count", Intrinsic: "MulHigh", Instead: "a product of the words' 32-bit halves"}, // addWithCarry is the word of left + right + carry for a carry of 0 or 1, and addCarryOut the carry out of it, 0 or 1;
	// subtractWithBorrow and subtractBorrowOut the same of left - right - borrow: the library's arithmetic of numbers of
	// several words. A sum and its carry of the same operands are one add, and a chain of them one add and adds with carry.
	{Owner: "Builtins", Name: "addWithCarry", Static: true, Params: []string{"_ Count", "_ Count", "_ Count"}, Result: "Count", Intrinsic: "AddWithCarry", Instead: "a sum of the words and its carry by the bits of the operands"},
	{Owner: "Builtins", Name: "addCarryOut", Static: true, Params: []string{"_ Count", "_ Count", "_ Count"}, Result: "Count", Intrinsic: "AddCarryOut", Instead: "the carry of a sum by the bits of the operands"},
	{Owner: "Builtins", Name: "subtractWithBorrow", Static: true, Params: []string{"_ Count", "_ Count", "_ Count"}, Result: "Count", Intrinsic: "SubtractWithBorrow", Instead: "a difference of the words and its borrow by the bits of the operands"},
	{Owner: "Builtins", Name: "subtractBorrowOut", Static: true, Params: []string{"_ Count", "_ Count", "_ Count"}, Result: "Count", Intrinsic: "SubtractBorrowOut", Instead: "the borrow of a difference by the bits of the operands"},

	// The AES block cipher and AES-GCM on the processor's instructions (AES-NI and PCLMULQDQ on x64, the cryptographic
	// extension on arm64), maxon's eight library-tier calls over buffers of bytes, runtime/aes.maxon: whether the processor has
	// them, the schedule of a key (the encryption round keys, then the decryption ones), a block each way, a group of 1, 2, 4
	// or 8 counter-mode blocks in place, the key block of GCM (the powers of the hash subkey, then the round keys), and a seal
	// and an open of a whole message, or of a range of a buffer in place, whose open writes nothing unless the tag is right. A
	// buffer or a schedule of the wrong size, or a range outside its buffer, ends the program.
	{Owner: "Builtins", Name: "cpuHasAes", Static: true, Result: "Bool", Intrinsic: "CpuHasAes", Instead: "Aes.create(key)"},
	{Owner: "Builtins", Name: "aesExpandKey", Static: true, Params: []string{"mutates _ ByteBuffer", "_ ByteBuffer"}, Intrinsic: "AesExpandKey", Instead: "Aes.create(key)"},
	{Owner: "Builtins", Name: "aesEncryptBlock", Static: true, Params: []string{"mutates _ ByteBuffer", "_ ElementIndex", "_ ByteBuffer", "_ ByteBuffer", "_ ElementIndex"}, Intrinsic: "AesEncryptBlock", Instead: "an Aes's encryptBlock(block)"},
	{Owner: "Builtins", Name: "aesDecryptBlock", Static: true, Params: []string{"mutates _ ByteBuffer", "_ ElementIndex", "_ ByteBuffer", "_ ByteBuffer", "_ ElementIndex"}, Intrinsic: "AesDecryptBlock", Instead: "an Aes's decryptBlock(block)"},
	{Owner: "Builtins", Name: "aesCtrXor", Static: true, Params: []string{"mutates _ ByteBuffer", "_ ElementIndex", "_ ByteBuffer", "_ ByteBuffer", "_ Count", "_ Count"}, Intrinsic: "AesCtrXor", Instead: "an Aes's xorKeyStream(nonce, counter, data)"},
	{Owner: "Builtins", Name: "aesGcmInit", Static: true, Params: []string{"mutates _ ByteBuffer", "_ ByteBuffer"}, Intrinsic: "AesGcmInit", Spans: "AesGcmInitSpans", Instead: "AesGcm.create(key)"},
	{Owner: "Builtins", Name: "aesGcmSeal", Static: true, Params: []string{"mutates _ ByteBuffer", "_ ElementIndex", "_ ByteBuffer", "_ ByteBuffer", "_ ByteBuffer", "_ ByteBuffer"}, Intrinsic: "AesGcmSeal", Spans: "AesGcmSealSpans", Whole: []int{2}, Instead: "an AesGcm's seal(nonce, plaintext, additionalData)"},
	{Owner: "Builtins", Name: "aesGcmOpen", Static: true, Params: []string{"mutates _ ByteBuffer", "_ ElementIndex", "_ ByteBuffer", "_ ByteBuffer", "_ ByteBuffer", "_ ByteBuffer"}, Result: "Bool", Intrinsic: "AesGcmOpen", Spans: "AesGcmOpenSpans", Whole: []int{2}, Instead: "an AesGcm's open(nonce, sealed, additionalData)"},
	{Owner: "Builtins", Name: "aesGcmSealRange", Static: true, Params: []string{"mutates _ ByteBuffer", "_ ElementIndex", "_ ElementIndex", "_ ByteBuffer", "_ ByteBuffer", "_ ByteBuffer"}, Intrinsic: "AesGcmSealRange", Spans: "AesGcmSealRangeSpans", Whole: []int{3}, Instead: "an AesGcm's sealInPlace(buffer, from:, until:, nonce:, additionalData:)"},
	{Owner: "Builtins", Name: "aesGcmOpenRange", Static: true, Params: []string{"mutates _ ByteBuffer", "_ ElementIndex", "_ ElementIndex", "_ ByteBuffer", "_ ByteBuffer", "_ ByteBuffer"}, Result: "Bool", Intrinsic: "AesGcmOpenRange", Spans: "AesGcmOpenRangeSpans", Whole: []int{3}, Instead: "an AesGcm's openInPlace(buffer, from:, until:, nonce:, additionalData:)"},
	// SHA-256 on the processor's instructions (SHA-NI on x64, the SHA2 extension on arm64), runtime/sha.maxon: whether the
	// processor has them, and a count of 64-byte blocks of a buffer from an index compressed into a 32-byte state of eight
	// little-endian words. A state of another size, or blocks past the end, ends the program.
	{Owner: "Builtins", Name: "cpuHasSha", Static: true, Result: "Bool", Intrinsic: "CpuHasSha", Instead: "Digest.create(algorithm)"},
	// cpuHasSha256 is cpuHasSha's name beside cpuHasSha512; the old name goes once the seed knows this one.
	{Owner: "Builtins", Name: "cpuHasSha256", Static: true, Result: "Bool", Intrinsic: "CpuHasSha256", Instead: "Digest.create(algorithm)"},
	{Owner: "Builtins", Name: "sha256Blocks", Static: true, Params: []string{"mutates _ ByteBuffer", "_ ByteBuffer", "_ ElementIndex", "_ Count"}, Intrinsic: "Sha256Blocks", Instead: "a Digest's update(bytes)"},
	// SHA-512 on arm64's SHA-512 instructions (FEAT_SHA512), runtime/sha512.maxon, which SHA-384 shares: whether the processor
	// has them (never on x64), and a count of 128-byte blocks of a buffer from an index compressed into a 64-byte state of
	// eight little-endian words. A state of another size, or blocks past the end, ends the program.
	{Owner: "Builtins", Name: "cpuHasSha512", Static: true, Result: "Bool", Intrinsic: "CpuHasSha512", Instead: "Digest.create(algorithm)"},
	{Owner: "Builtins", Name: "sha512Blocks", Static: true, Params: []string{"mutates _ ByteBuffer", "_ ByteBuffer", "_ ElementIndex", "_ Count"}, Intrinsic: "Sha512Blocks", Instead: "a Digest's update(bytes)"},
	// SHA-1 on the processor's SHA instructions (SHA-NI on x64, the SHA1 extension on arm64), runtime/sha1.maxon, minimaxon's
	// own: whether the processor has them, and a count of 64-byte blocks of a buffer from an index compressed into a 20-byte
	// state of five little-endian words. A state of another size, or blocks past the end, ends the program.
	{Owner: "Builtins", Name: "cpuHasSha1", Static: true, Result: "Bool", Intrinsic: "CpuHasSha1", Instead: "Digest.createSha1()"},
	{Owner: "Builtins", Name: "sha1Blocks", Static: true, Params: []string{"mutates _ ByteBuffer", "_ ByteBuffer", "_ ElementIndex", "_ Count"}, Intrinsic: "Sha1Blocks", Instead: "a Digest's update(bytes)"},
	// ChaCha20 on the processor's vectors (runtime/chacha.maxon), minimaxon's own: whether the processor has the vector
	// instructions it takes, and the data XORed with the key stream of a 32-byte key and a 12-byte nonce from a block counter,
	// written into an output from an index, which may be the data itself, or XORed into a range of a buffer in place. A key,
	// a nonce or an output of the wrong size, a range outside its buffer, or a counter the data would wrap, ends the program.
	{Owner: "Builtins", Name: "cpuHasChaCha", Static: true, Result: "Bool", Intrinsic: "CpuHasChaCha", Instead: "ChaCha20.xorKeyStream(key, nonce:, counter:, data:)"},
	// Whether the processor and the operating system run what a function at level avx2 uses (README, "CPU levels"): AVX2,
	// BMI1 and BMI2, and the operating system saves the vector registers (XGETBV). The condition of an `if` that guards a call
	// of such a function, which is a compile error anywhere else.
	{Owner: "Builtins", Name: "cpuHasAvx2", Static: true, Result: "Bool", Intrinsic: "CpuHasAvx2", Instead: "a library routine, which picks its own tier"},
	{Owner: "Builtins", Name: "chacha20Xor", Static: true, Params: []string{"mutates _ ByteBuffer", "_ ElementIndex", "_ ByteBuffer", "_ ByteBuffer", "_ Count", "_ ByteBuffer"}, Intrinsic: "ChaCha20Xor", Spans: "ChaCha20XorSpans", Instead: "ChaCha20.xorKeyStream(key, nonce:, counter:, data:)"},
	// The platform's verification of a certificate chain (runtime/trust.maxon): on macOS, Security.framework's trust
	// evaluation of the chain under the SSL policy, as Go's systemVerify asks it, which writes the chain the platform built
	// into the output and answers 0 for a chain it trusts; elsewhere, and where the platform cannot be asked, trustCannotAsk.
	// The system's roots on disk (runtime/trust_roots.maxon), as Go's lazy CertPool keeps them: one block for the process,
	// set once, of the bundle's DER, the index of its certificates by their raw subjects, and the load's status.
	{Owner: "Builtins", Name: "systemRootsStatus", Static: true, Result: "Count", Intrinsic: "SystemRootsStatus", Instead: "TlsClientOptions with the system's trust"},
	{Owner: "Builtins", Name: "systemRootsLoad", Static: true, Params: []string{"_ ByteBuffer", "_ Count"}, Result: "Count", Intrinsic: "SystemRootsLoad", Instead: "TlsClientOptions with the system's trust"},
	{Owner: "Builtins", Name: "systemRootsFind", Static: true, Params: []string{"mutates _ ByteBuffer", "_ ByteBuffer"}, Result: "Count", Intrinsic: "SystemRootsFind", Instead: "TlsClientOptions with the system's trust"},
	{Owner: "Builtins", Name: "platformVerifyChain", Static: true, Params: []string{"mutates _ ByteBuffer", "_ ByteBuffer", "_ ByteBuffer", "_ Count"}, Result: "Count", Intrinsic: "PlatformVerifyChain", Instead: "TlsClientOptions with the system's trust"},
	{Owner: "Builtins", Name: "chacha20XorRange", Static: true, Params: []string{"mutates _ ByteBuffer", "_ ElementIndex", "_ ElementIndex", "_ ByteBuffer", "_ ByteBuffer", "_ Count"}, Intrinsic: "ChaCha20XorRange", Spans: "ChaCha20XorRangeSpans", Instead: "ChaCha20.xorKeyStreamInPlace(key, nonce:, counter:, buffer:, from:, until:)"},
	// The counters of the heap (runtime/heap.maxon) that maxon's HeapStats reads: the allocations, frees and bytes of the
	// running thread's heap and of every thread's; mm* are the process's, since every allocation here is a managed box.
	// The counts by tag answer 0, as maxon's do outside a --debugstream build, and scavengeMemory runs a release pass of the
	// page heap and answers the bytes it gave back.
	{Owner: "Builtins", Name: "mmAllocTotal", Static: true, Result: "Count", Intrinsic: "HeapProcessAllocs", Instead: "HeapStats.allocationsMade()"},
	{Owner: "Builtins", Name: "mmAllocLive", Static: true, Result: "Count", Intrinsic: "HeapProcessLive", Instead: "HeapStats.allocationsLive()"},
	{Owner: "Builtins", Name: "mmAllocBytes", Static: true, Result: "Count", Intrinsic: "HeapProcessBytes", Instead: "HeapStats.bytesAllocated()"},
	{Owner: "Builtins", Name: "mmAllocTotalByTag", Static: true, Params: []string{"_ Count"}, Result: "Count", Intrinsic: "HeapByTag", Instead: "HeapStats.allocationsTagged(tag)"},
	{Owner: "Builtins", Name: "mmAllocBytesByTag", Static: true, Params: []string{"_ Count"}, Result: "Count", Intrinsic: "HeapByTag", Instead: "HeapStats.bytesTagged(tag)"},
	{Owner: "Builtins", Name: "threadAllocTotal", Static: true, Result: "Count", Intrinsic: "HeapThreadAllocs", Instead: "HeapStats.threadAllocations()"},
	{Owner: "Builtins", Name: "threadFreeTotal", Static: true, Result: "Count", Intrinsic: "HeapThreadFrees", Instead: "HeapStats.threadFrees()"},
	{Owner: "Builtins", Name: "threadAllocBytes", Static: true, Result: "Count", Intrinsic: "HeapThreadBytes", Instead: "HeapStats.threadBytes()"},
	{Owner: "Builtins", Name: "processAllocTotal", Static: true, Result: "Count", Intrinsic: "HeapProcessAllocs", Instead: "HeapStats.processAllocations()"},
	{Owner: "Builtins", Name: "processFreeTotal", Static: true, Result: "Count", Intrinsic: "HeapProcessFrees", Instead: "HeapStats.processFrees()"},
	{Owner: "Builtins", Name: "processAllocBytes", Static: true, Result: "Count", Intrinsic: "HeapProcessBytes", Instead: "HeapStats.processBytes()"},
	{Owner: "Builtins", Name: "scavengeMemory", Static: true, Result: "Count", Intrinsic: "HeapScavenge", Instead: "HeapStats.scavenge()"},
	{Owner: "Builtins", Name: "hashSeed", Static: true, Result: "HashDigest", Intrinsic: "HashSeed", Instead: "Hasher.create()"},
	{Owner: "Builtins", Name: "drawHashSeed", Static: true, Result: "HashDigest", Intrinsic: "HashSeedDraw", Instead: "HashSeed.random()"},
	{Owner: "Builtins", Name: "hashWord", Static: true, Params: []string{"_ HashDigest", "_ HashDigest"}, Result: "HashDigest", Intrinsic: "HashWord", Instead: "a Hasher's combine(value)"},
	{Owner: "Builtins", Name: "hashBytes", Static: true, Params: []string{"_ ByteBuffer", "_ ElementIndex", "_ ElementIndex", "_ HashDigest"}, Result: "HashDigest", Intrinsic: "HashBytes", Instead: "a Hasher's combineBytes(bytes)"},
	// hashBytes of a String, whose box holds its bytes inline: the call of hashBytes whose first argument is a String.
	{Owner: "Builtins", Name: "hashBytes", Static: true, Params: []string{"_ String", "_ ElementIndex", "_ ElementIndex", "_ HashDigest"}, Result: "HashDigest", Intrinsic: "HashStringBytes", Field: "HashStringBytes", Instead: "a Hasher's combineBytes(bytes)"},
	// elementsHashAsStorage and hashArrayStorage are maxon's, what stdlib/core/Array.maxon's hash() is written on: whether the
	// one type parameter of the enclosing type or extension that a bound holds to Hashable hashes as the bytes of its storage in
	// an array (ast.storageHashes), which the checker finds (checkElementsHashAsStorageArgs, E2015 where there is none or more
	// than one) and the instance being lowered answers; and the fold of the bytes of an array's storage under the process's seed,
	// which takes an array of any element (AnyArray, E3005 for anything else), a HashDigest whose HashValue the library takes,
	// since HashValue is the library's own typealias.
	{Owner: "Builtins", Name: "elementsHashAsStorage", Static: true, Result: "Bool", Intrinsic: "ElementsHashAsStorage", Instead: noPublicReplacement, Checked: true},
	{Owner: "Builtins", Name: "hashArrayStorage", Static: true, Params: []string{"_ AnyArray"}, Result: "HashDigest", Intrinsic: "HashArrayStorage", Instead: noPublicReplacement, Checked: true},
	// hashCharacter is the fold of a Character's bytes under a seed, which the library's Character.hash is: minimaxon's, as a
	// Character here holds its bytes in its words where maxon's hashBytes reads its buffer.
	{Owner: "Builtins", Name: "hashCharacter", Static: true, Params: []string{"_ Character", "_ HashDigest"}, Result: "HashDigest", Intrinsic: "HashCharacter", Instead: "the character's hash()"},
	// The ordered words of maxon's library: a read of the 2, 4 or 8 bytes at an index of an array, the first the most
	// significant or the least, and an append of a word's low bytes in that order.
	{Owner: "Builtins", Name: "readBigEndian", Static: true, Params: []string{"_ ByteArray", "_ ElementIndex", "_ Count"}, Result: "Word64", Throws: "ArrayError", Intrinsic: "ReadBigEndian", Instead: "readOrderedWord", Checked: true, Spans: spansInline},
	{Owner: "Builtins", Name: "readLittleEndian", Static: true, Params: []string{"_ ByteArray", "_ ElementIndex", "_ Count"}, Result: "Word64", Throws: "ArrayError", Intrinsic: "ReadLittleEndian", Instead: "readOrderedWord", Checked: true, Spans: spansInline},
	{Owner: "Builtins", Name: "appendBigEndian", Static: true, Params: []string{"mutates _ ByteArray", "_ Word64", "_ Count"}, Intrinsic: "AppendBigEndian", Instead: "appendOrderedWord", Checked: true},
	{Owner: "Builtins", Name: "appendLittleEndian", Static: true, Params: []string{"mutates _ ByteArray", "_ Word64", "_ Count"}, Intrinsic: "AppendLittleEndian", Instead: "appendOrderedWord", Checked: true},
	// The rows of an open file under the library's __ManagedFile (stdlib/system/file/managedFile.maxon), whose word they give and take:
	// the opens of the bytes of a path, to read, to write (made or emptied, with the executable mode for a file it makes, or made
	// where nothing is), to append (made where nothing is, every write at the end, as Go's O_APPEND|O_CREATE opens), and the close, which ends the handle whether or not it throws and throws writeFailed with what the
	// system's close reports, as Go's Close does. A handle's word is one that exactly one __ManagedFile holds.
	{Owner: "Builtins", Name: "fileOpenRead", Static: true, Params: []string{"_ ManagedMemory with Byte"}, Result: "Count", Throws: "ManagedFileError", Intrinsic: "ManagedFileOpenRead", Instead: "File"},
	{Owner: "Builtins", Name: "fileOpenWrite", Static: true, Params: []string{"_ ManagedMemory with Byte"}, Result: "Count", Throws: "ManagedFileError", Intrinsic: "ManagedFileOpenWrite", Instead: "File"},
	{Owner: "Builtins", Name: "fileOpenWriteExecutable", Static: true, Params: []string{"_ ManagedMemory with Byte"}, Result: "Count", Throws: "ManagedFileError", Intrinsic: "ManagedFileOpenWriteExecutable", Instead: "File"},
	{Owner: "Builtins", Name: "fileOpenCreateNew", Static: true, Params: []string{"_ ManagedMemory with Byte"}, Result: "Count", Throws: "ManagedFileError", Intrinsic: "ManagedFileOpenCreateNew", Instead: "File"},
	{Owner: "Builtins", Name: "fileOpenAppend", Static: true, Params: []string{"_ ManagedMemory with Byte"}, Result: "Count", Throws: "ManagedFileError", Intrinsic: "ManagedFileOpenAppend", Instead: "File"},
	// The read appends to the buffer after its length, up to most bytes, within its capacity (readFailed past it), and gives the
	// count, 0 at the end of the file; the write writes the whole buffer. Either parks the green thread on a handle that waits on
	// the event queue and is a plain call in the blocking bracket on any other.
	{Owner: "Builtins", Name: "fileReadAppending", Static: true, Params: []string{"_ Count", "mutates _ ManagedMemory with Byte", "_ Count"}, Result: "FileSize", Throws: "ManagedFileError", Intrinsic: "ManagedFileReadAppending", Instead: "File"},
	{Owner: "Builtins", Name: "fileWrite", Static: true, Params: []string{"_ Count", "_ ManagedMemory with Byte"}, Result: "FileSize", Throws: "ManagedFileError", Intrinsic: "ManagedFileWrite", Instead: "File"},
	// The sync forces the file's data to its device and throws writeFailed with what the system reports, as Go's Sync does: the
	// handle stays open whether or not it throws.
	{Owner: "Builtins", Name: "fileSync", Static: true, Params: []string{"_ Count"}, Throws: "ManagedFileError", Intrinsic: "ManagedFileSync", Instead: "File"},
	// The size of an open file and its position, which a server reads to state the length of what it sends of the file.
	{Owner: "Builtins", Name: "fileSize", Static: true, Params: []string{"_ Count"}, Result: "FileSize", Throws: "ManagedFileError", Intrinsic: "ManagedFileSize", Instead: "File"},
	{Owner: "Builtins", Name: "filePosition", Static: true, Params: []string{"_ Count"}, Result: "Count", Throws: "ManagedFileError", Intrinsic: "ManagedFilePosition", Instead: "File"},
	{Owner: "Builtins", Name: "fileClose", Static: true, Params: []string{"_ Count"}, Throws: "ManagedFileError", Intrinsic: "ManagedFileClose", Instead: "File"},
	// writeStandard writes the bytes to standard output (stream 0) or standard error (stream 1) as they are, unbuffered as print
	// writes a String, with no String made of them; a failed write is dropped, as print's is.
	{Owner: "Builtins", Name: "writeStandard", Static: true, Params: []string{"_ Count", "_ ManagedMemory with Byte"}, Intrinsic: "WriteStandard", Instead: "print"},
	// The runtime's log sinks (runtime/logsinks.maxon), which the library's log is written over: a sink is a record of the
	// runtime's with a green threads' mutex, named by an id, its index and its generation, so an id whose sink has ended is
	// refused, and its record is never freed. logStream gives the record of standard output (0) or standard error (1), which is
	// there from the start and never ends, and from then on print and writeStandard take that record's lock. logOpenFile opens
	// a file to append, made where it is not there, as Logger.file's record, which one file shares whatever path names it and
	// which never ends; logOpenRootFile opens it as a record of its own, which logEnd closes. logWrite writes the bytes whole
	// under the sink's lock; a write to an ended sink, one made by the writer of the sink itself, and one the system refuses
	// are dropped and counted, which logDropped reads.
	{Owner: "Builtins", Name: "logStream", Static: true, Params: []string{"_ Count"}, Result: "Count", Intrinsic: "LogStream", Instead: "Logger"},
	{Owner: "Builtins", Name: "logOpenFile", Static: true, Params: []string{"_ ManagedMemory with Byte"}, Result: "Count", Throws: "ManagedFileError", Intrinsic: "LogOpenFile", Instead: "Logger"},
	{Owner: "Builtins", Name: "logOpenRootFile", Static: true, Params: []string{"_ ManagedMemory with Byte"}, Result: "Count", Throws: "ManagedFileError", Intrinsic: "LogOpenRootFile", Instead: "Logger"},
	{Owner: "Builtins", Name: "logWrite", Static: true, Params: []string{"_ Count", "_ ManagedMemory with Byte"}, Intrinsic: "LogWrite", Instead: "Logger"},
	{Owner: "Builtins", Name: "logDropped", Static: true, Params: []string{"_ Count"}, Result: "Count", Intrinsic: "LogDropped", Instead: "Logger"},
	{Owner: "Builtins", Name: "logEnd", Static: true, Params: []string{"_ Count"}, Throws: "ManagedFileError", Intrinsic: "LogEnd", Instead: "Logger"},
	// The log sink of a custom writer of the type W: open moves the writer into a new sink and gives its id; take ends the sink
	// under its lock and gives the writer back, as it was left; write calls W's own write(mutates self, bytes ByteArray) on the
	// writer under the sink's lock, by a direct call that the lowering makes between rt.log.enter and rt.log.leave, or drops and
	// counts the bytes as logWrite does. W must declare write exactly so, not throwing (E3989): a requirement by name, which
	// the table cannot state as a bound yet and which a table-declared interface may become without changing a caller. That
	// open, write and take of one sink name the same W is the library tier's duty.
	// The scratch bytes of the running OS thread (runtime/scratch.maxon), which the log formats a record into with no allocation:
	// scratchBytes moves the thread's kept byte array out of a word of its heap's record, empty, or makes one with room for
	// scratchRoomBytes (1024) where none is kept, as when a write that formats a record logs again before it gives its own
	// back; returnScratchBytes gives one back, kept where the word is empty and its room is still at most scratchRoomBytes, and
	// freed otherwise. The array is an owned value from the take to the give, so a green thread that parks between them on one
	// OS thread and goes on on another holds it throughout, and one given back on another thread is kept or freed there.
	{Owner: "Builtins", Name: "scratchBytes", Static: true, Result: "Array with Byte", Intrinsic: "ScratchBytes", Instead: "ByteArray.create"},
	{Owner: "Builtins", Name: "returnScratchBytes", Static: true, Params: []string{"consumes bytes Array with Byte"}, Intrinsic: "ReturnScratchBytes", Instead: "ByteArray.create"},
	{Owner: "LogSink", Name: "open", Static: true, Params: []string{"consumes writer W"}, Result: "Count", Intrinsic: "LogSinkOpen"},
	{Owner: "LogSink", Name: "take", Static: true, Params: []string{"id Count"}, Result: "W", Intrinsic: "LogSinkTake"},
	{Owner: "LogSink", Name: "write", Static: true, Params: []string{"id Count", "bytes Array with Byte"}, Intrinsic: "LogSinkWrite", Checked: true},
	// The row under the library's __ManagedDirectory (stdlib/system/filepath/managedDirectory.maxon): the physical path of the bytes
	// of a path, every link followed, as the bytes of a new buffer, which FilePath.resolvedPhysically makes a String of.
	{Owner: "Builtins", Name: "directoryResolve", Static: true, Params: []string{"_ ManagedMemory with Byte"}, Result: "ManagedMemory with Byte", Throws: "ManagedDirectoryError", Intrinsic: "ManagedDirectoryResolve", Instead: "FilePath"},
	// The rows of a TCP socket under the library's __ManagedSocket, whose word they give and take (runtime/socket.maxon): a socket
	// of the runtime's, an fd that does not wait, registered with the event queue for good, whose calls are made first and park
	// the green thread only while they would wait (EAGAIN), as Go's internal/poll does. An address is the 4 bytes of an IPv4
	// one or the 16 of an IPv6 one, most significant first, and a port 0 to 65535 (0 for one the system picks, of a listen). A
	// deadline is milliseconds from the call that sets it, 0 for none; a call that its deadline ends throws timedOut, or an
	// accept acceptFailed, and timedOut says so after it, as maxon's does. A read appends to the buffer after its length, up
	// to most bytes, within its capacity, and gives the count, 0 once the peer has ended its sending; a send sends up to count
	// bytes of the buffer from an index, once, and gives what the system took. The close ends the socket whether or not it
	// throws. A socket's word is one that exactly one __ManagedSocket holds.
	{Owner: "Builtins", Name: "socketListen", Static: true, Params: []string{"_ ManagedMemory with Byte", "_ NetworkPort"}, Result: "Count", Throws: "ManagedListenerError", Intrinsic: "ManagedSocketListen", Instead: "TcpListener.bind(host, port)"},
	{Owner: "Builtins", Name: "socketBoundPort", Static: true, Params: []string{"_ Count"}, Result: "NetworkPort", Throws: "ManagedListenerError", Intrinsic: "ManagedSocketBoundPort", Instead: "a TcpListener's port()"},
	{Owner: "Builtins", Name: "socketAccept", Static: true, Params: []string{"_ Count"}, Result: "Count", Throws: "ManagedListenerError", Intrinsic: "ManagedSocketAccept", Instead: "a TcpListener's accept()"},
	{Owner: "Builtins", Name: "socketConnect", Static: true, Params: []string{"_ ManagedMemory with Byte", "_ NetworkPort", "_ Count"}, Result: "Count", Throws: "ManagedSocketError", Intrinsic: "ManagedSocketConnect", Instead: "TcpClient.connect(host, port)"},
	{Owner: "Builtins", Name: "socketReadAppending", Static: true, Params: []string{"_ Count", "mutates _ ManagedMemory with Byte", "_ Count"}, Result: "Count", Throws: "ManagedSocketError", Intrinsic: "ManagedSocketReadAppending", Instead: "a TcpClient's readSome(most)"},
	{Owner: "Builtins", Name: "socketSendFrom", Static: true, Params: []string{"_ Count", "_ ManagedMemory with Byte", "_ Count", "_ Count"}, Result: "Count", Throws: "ManagedSocketError", Intrinsic: "ManagedSocketSendFrom", Instead: "a TcpClient's send(data)"},
	// socketSendPair sends the bytes of a first buffer from an index and then a second buffer, in one vectored send of the
	// system's, so a response's head and body leave together with neither copied behind the other; socketSendFile sends up to
	// count bytes of an open file from its position, which it moves on, by the system's sendfile, with no copy into the process,
	// and gives 0 at the end of the file. Each parks only while the socket takes none, until the write deadline, as socketSendFrom does.
	{Owner: "Builtins", Name: "socketSendPair", Static: true, Params: []string{"_ Count", "_ ManagedMemory with Byte", "_ Count", "_ ManagedMemory with Byte"}, Result: "Count", Throws: "ManagedSocketError", Intrinsic: "ManagedSocketSendPair", Instead: "a TcpClient's sendPair(head, body)"},
	{Owner: "Builtins", Name: "socketSendFile", Static: true, Params: []string{"_ Count", "_ Count", "_ Count"}, Result: "Count", Throws: "ManagedSocketError", Intrinsic: "ManagedSocketSendFile", Instead: "a TcpClient's sendFile(file)"},
	{Owner: "Builtins", Name: "socketSetReadDeadline", Static: true, Params: []string{"_ Count", "_ Count"}, Intrinsic: "ManagedSocketSetReadDeadline", Instead: "a TcpClient's setReadDeadline(milliseconds)"},
	{Owner: "Builtins", Name: "socketSetWriteDeadline", Static: true, Params: []string{"_ Count", "_ Count"}, Intrinsic: "ManagedSocketSetWriteDeadline", Instead: "a TcpClient's setWriteDeadline(milliseconds)"},
	// socketSetKeepAlive sets the idle time before a connected socket's first keepalive probe, in milliseconds rounded up to a
	// second, or turns keepalive off for 0 (stdlib/net/net/TcpClient.maxon).
	{Owner: "Builtins", Name: "socketSetKeepAlive", Static: true, Params: []string{"_ Count", "_ Count"}, Throws: "ManagedSocketError", Intrinsic: "ManagedSocketSetKeepAlive", Instead: "a TcpClient's setKeepAlivePeriod(milliseconds)"},
	{Owner: "Builtins", Name: "socketTimedOut", Static: true, Params: []string{"_ Count"}, Result: "Bool", Intrinsic: "ManagedSocketTimedOut", Instead: "the NetworkError a TcpClient throws"},
	{Owner: "Builtins", Name: "socketShutdownWrite", Static: true, Params: []string{"_ Count"}, Throws: "ManagedSocketError", Intrinsic: "ManagedSocketShutdownWrite", Instead: "a TcpClient's shutdownWrite()"},
	{Owner: "Builtins", Name: "socketClose", Static: true, Params: []string{"_ Count"}, Throws: "ManagedSocketError", Intrinsic: "ManagedSocketClose", Instead: "a TcpClient's close()"},
	// postedCancel queues the record of a posted message that no registration took as cancelled, so it drops what it holds.
	{Owner: "Builtins", Name: "postedCancel", Static: true, Params: []string{"_ Count"}, Intrinsic: "ServicePostedCancel", Instead: "a PostedMessage's cancel()"},
	// The rows of a timer that posts a message (stdlib/services/Timer.maxon): timerNew is a timer armed to post a message's record
	// in a number of milliseconds, with a period in milliseconds, 0 for one fire (a Timer) and the ticks of a Ticker else;
	// timerRearm arms it anew with another record and a period, dropping the message it held (a Timer's rearm, a Ticker's
	// reset); timerNext arms a Ticker with another record for its next tick on its grid, unless it holds one; timerReset moves
	// the fire of an armed timer and says whether it did; timerCancel ends and frees it.
	{Owner: "Builtins", Name: "timerNew", Static: true, Params: []string{"_ Count", "_ Count", "_ Count"}, Result: "Count", Intrinsic: "ServiceTimerNew", Instead: "services.Timer.notifyAfter(ms, message: m)"},
	{Owner: "Builtins", Name: "timerRearm", Static: true, Params: []string{"_ Count", "_ Count", "_ Count", "_ Count"}, Intrinsic: "ServiceTimerRearm", Instead: "a Timer's rearm(ms, message: m) or a Ticker's reset(period, message: m)"},
	{Owner: "Builtins", Name: "timerNext", Static: true, Params: []string{"_ Count", "_ Count"}, Intrinsic: "ServiceTimerNext", Instead: "a Ticker's next(message: m)"},
	{Owner: "Builtins", Name: "timerReset", Static: true, Params: []string{"_ Count", "_ Count"}, Result: "Bool", Intrinsic: "ServiceTimerReset", Instead: "a Timer's reset(ms)"},
	{Owner: "Builtins", Name: "timerCancel", Static: true, Params: []string{"_ Count"}, Intrinsic: "ServiceTimerCancel", Instead: "a Timer's or a Ticker's cancel()"},
	// The rows of a socket's readiness (stdlib/net/net/TcpClient.maxon and TcpListener.maxon): socketNotify arms a mode, 0
	// reading or accepting and 1 sending, with the record of a posted message; the try rows make their call once and never
	// wait, giving 2^62 for a read that would wait, 0 for a send that would and 0 for an accept that would.
	{Owner: "Builtins", Name: "socketNotify", Static: true, Params: []string{"_ Count", "_ Count", "_ Count"}, Intrinsic: "ManagedSocketNotify", Instead: "a TcpClient's notifyReadable(message) or a TcpListener's notifyAcceptable(message)"},
	{Owner: "Builtins", Name: "socketTryRead", Static: true, Params: []string{"_ Count", "mutates _ ManagedMemory with Byte", "_ Count"}, Result: "Count", Throws: "ManagedSocketError", Intrinsic: "ManagedSocketTryRead", Instead: "a TcpClient's readAvailable(most)"},
	{Owner: "Builtins", Name: "socketTrySend", Static: true, Params: []string{"_ Count", "_ ManagedMemory with Byte", "_ Count", "_ Count"}, Result: "Count", Throws: "ManagedSocketError", Intrinsic: "ManagedSocketTrySend", Instead: "a TcpClient's trySend(data)"},
	{Owner: "Builtins", Name: "socketTryAccept", Static: true, Params: []string{"_ Count"}, Result: "Count", Throws: "ManagedListenerError", Intrinsic: "ManagedSocketTryAccept", Instead: "a TcpListener's tryAccept()"},
	// The resolve of a host's name to an IPv4 address, the system's resolver's on macOS (getaddrinfo, in the blocking bracket, as
	// Go's darwin resolver asks libSystem); the library resolves names itself on Linux, and has no sockets on Windows yet.
	{Owner: "Builtins", Name: "socketResolve", Static: true, Params: []string{"_ ManagedMemory with Byte"}, Result: "Count", Throws: "ManagedSocketError", Intrinsic: "ManagedSocketResolve", Instead: "TcpClient.connect(host, port)"},
}

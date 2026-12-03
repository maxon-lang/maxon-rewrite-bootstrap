package main

import (
	"fmt"
	"slices"
)

// This file is the source of truth for minimaxon's built-ins: the types every project has before it declares
// anything, the functions and methods on them, the intrinsic each lowers to, and the runtime entries those intrinsics
// call. `go generate ./internal/builtingen` writes from it the declarations, the enums and the dispatch in self/.
//
// A type in a signature is written as a program spells an instance, with the table's keys as names: a key of
// primTypes, a type row's Key, the parameters of the owner or of the function, Self for the owner's own instance,
// and 'X with Y' for an instance of a generic type of one parameter.

// primType is a type the table names but other code declares.
type primType struct {
	Key   string
	Maxon string // the Maxon expression of it inside self's declaration code
}

var primTypes = []primType{
	{"Bool", "b.boolTy"},
	{"String", "b.stringTy"},
	{"Character", "b.characterTy"},
	{"CString", "b.cStringTy"},
	{"Void", "b.voidTy"},
	{"Count", "b.countTy"},
	{"ElementIndex", "b.elementIndexTy"},
	{"TableKey", "b.tableKeyTy"},
	{"BytePos", "b.bytePosTy"},
	{"Byte", "b.byteTy"},
	{"FullRangeInt", "b.fullRangeIntTy"},
	{"Codepoint", "b.codepointTy"},
	{"AsciiValue", "b.asciiValueTy"},
	{"WorkerCount", "b.workerCountTy"},
	{"MatchStride", "b.matchStrideTy"},
	{"CodepointDelta", "b.codepointDeltaTy"},
	{"NetworkPort", "b.networkPortTy"},
	{"CodeUnit16", "b.codeUnit16Ty"},
	{"ExitCode", "b.exitCodeTy"},
	{"InstantNanos", "b.instantNanosTy"},
	{"InstantMs", "b.instantMsTy"},
	{"ThreadCpuTicks", "b.threadCpuTicksTy"},
	{"UnixSeconds", "b.unixSecondsTy"},
	{"UnixNanos", "b.unixNanosTy"},
	{"FileSize", "b.fileSizeTy"},
	{"Pid", "b.pidTy"},
	{"Timestamp", "b.timestampTy"},
	{"SchedulerEventCount", "b.schedulerEventCountTy"},
	{"SourceLineNumber", "b.sourceLineNumberTy"},
	{"ReportedCapacity", "b.reportedCapacityTy"},
	{"FullRangeInt", "b.fullRangeIntTy"},
	// Float is the type of a float whose range is not known, which maxon names FullRangeFloat.
	{"Float", "b.anonFloatTy"},
	// Natural is the type of an integer whose alias is not known and that is not negative, the unsigned word, which any integer
	// alias whose range it holds goes into, Count among them.
	{"Natural", "b.anonU64Ty"},
	// MachineWord is the type of a word that maxon's machine-word intrinsics take whatever its integer type: every value from
	// i64.min to u64.max, so that any integer alias goes into it, signed or not, as its 64 bits (the debugger's and sampler's
	// rows, whose callers pass addresses, offsets and registers of their own aliases).
	{"MachineWord", "b.machineWordTy"},
	{"Word64", "b.word64Ty"},
	{"Word32", "b.word32Ty"},
	{"Word16", "b.word16Ty"},
	{"HashDigest", "b.hashDigestTy"},
}

// rawPrimTypes are the primitives of maxon's raw surface, whose name only the library tiers may write (E3185).
var rawPrimTypes = []struct {
	Key   string
	Named rawSurface
}{
	{"CString", rawSurface{What: "the NUL-terminated pointer type is nameable", Instead: "use 'String'"}},
}

// rawLibraryTypes are the types of maxon's raw surface that the library declares, where maxon's compiler does: a type of the
// name that a module of the library declares is named only in the library tiers (E3185), as a type of the table is. File is
// the library's file that declares it, whose functions are its Members, which builtingen holds to the file; the converter (convert/) keeps
// a declaration of maxon's library over the type where it calls only those.
var rawLibraryTypes = []struct {
	Name    string
	File    string
	Members []string
	Named   rawSurface
	// OsHandle is whether a value that reaches the type cannot cross to another green thread (E3217 at a service, E3171 where
	// frozen, and where it is put in an interface value): the handle belongs to the thread that took it or to the one
	// owner that closes it. maxon's walk refuses every compiler-owned handle but its socket, whose box counts its owners.
	// The rule is ast.unsendable's alone, which reads this column; a handle is marked here when its refusal is wanted.
	OsHandle bool
}{
	// __ManagedFile is maxon's owned handle of an open file, which FileSource and FileWriter hold.
	{"__ManagedFile", "stdlib/system/file/managedFile.maxon", []string{"openRead", "openWrite", "openWriteExecutable", "openCreateNew", "openAppend", "readAppending", "write", "sync", "size", "position", "sendOn", "close"}, rawSurface{What: "the raw OS file handle type is nameable", Instead: "use 'File'"}, false},
	// __ManagedSocket is maxon's owned TCP socket, which TcpClient and TcpListener hold.
	{"__ManagedSocket", "stdlib/net/net/managedSocket.maxon", []string{"tcpConnect", "bindListener", "boundPort", "accept", "sendFrom", "recv", "timedOut", "setReadDeadline", "setWriteDeadline", "shutdownWrite", "ofAccepted", "close"}, rawSurface{What: "the raw OS socket type is nameable", Instead: "use 'TcpClient' or 'TcpListener'"}, false},
	// __ManagedDirectory is maxon's directory surface, of which the library declares the one call FilePath.resolvedPhysically makes.
	{"__ManagedDirectory", "stdlib/system/filepath/managedDirectory.maxon", []string{"resolve"}, rawSurface{What: "the raw OS directory type is nameable", Instead: "use 'Directory' or 'FilePath'"}, false},
	// __ManagedPages is maxon's reservation of pages of their own, which the debugger's and the sampler's scratch regions hold.
	{"__ManagedPages", "stdlib/system/debuggee/managedPages.maxon", []string{"reserve", "base", "bytes", "lend", "release"}, rawSurface{What: "the raw page-reservation handle type is nameable", Instead: "it has no public replacement"}, true},
	// __ManagedHandle is maxon's owned OS handle of the sampler: a process, a thread or a timer.
	{"__ManagedHandle", "stdlib/system/debuggee/managedHandle.maxon", []string{"adopting", "timer", "handle", "release"}, rawSurface{What: "the raw OS handle type is nameable", Instead: "it has no public replacement"}, true},
	// __ManagedPin is maxon's pin of a green thread to its machine, which MachinePin holds: a thread's own, so it never crosses.
	{"__ManagedPin", "stdlib/system/machinepin/managedPin.maxon", []string{"acquire", "token", "surrender", "release"}, rawSurface{What: "the raw machine-pin handle type is nameable", Instead: "use 'MachinePin'"}, true},
}

// threadBoundTypes are the types the library declares whose value is bound to the green thread that made it: that green thread
// alone may end it, so a value that is or holds one is refused wherever it would reach another green thread, a service, a
// coroutine and a closure among them (E3217, ast.threadBoundWithin). maxon refuses the first and ends in a fatal error at run
// time for the others. Every one of them is an OS handle too (OsHandle), which the sends refuse already. File is the library's
// file that declares the type, and Tie says what binds a value of it, for the refusal to name: a type declared for one system
// alone says that system, since a type that holds it there (a SampledProcess on Linux) is bound only where it holds it.
var threadBoundTypes = []struct {
	Name string
	File string
	Tie  string
}{
	{"__ManagedPin", "stdlib/system/machinepin/managedPin.maxon", "a machine pin is lifted only by the green thread that took it"},
	{"SeizedThreads", "stdlib/system/sampler/Sampler.maxon", "on Linux the sampler's table of seized threads, which ptrace answers only on the OS thread that seized them and whose close unpins the green thread that opened the sampled process"},
}

// libraryNativeDrops are the types of rawLibraryTypes whose drop the compiler emits as maxon's does: their last owner's drop
// releases what they hold, as an array's drop frees its buffer, where every other type of the library that holds an OS
// resource has a destructor and no drop. Each is a record whose first word is 0 once it holds nothing (its release writes the
// 0, so a drop after a release does nothing more) and whose release cannot fail. Entry is the runtime's entry (an entry's Name) that the drop routine calls with the record's box before it frees
// the box, which reads the record's words; the interpreter runs the same release over its model of the resource.
var libraryNativeDrops = []struct {
	Name  string
	Entry string
}{
	{"__ManagedPages", "PagesDrop"},
	{"__ManagedHandle", "HandleDrop"},
}

// rawAbsentTypes are the handle types of maxon's raw surface that nothing here declares: a module outside the library tiers that
// names one is refused for naming it (E3185), as maxon refuses it, rather than for a type or an intrinsic nothing declares.
var rawAbsentTypes = []struct {
	Name  string
	Named rawSurface
}{}

// stdAlias is a built-in ranged alias of maxon's stdlib (`Count`, `ExitCode`...), which the rows of the table name and
// so is declared before them: its name, the Builtins field that holds it, and the Maxon expressions of its bounds.
type stdAlias struct {
	Name, Field, Lo, Hi string
	// Float is an alias of a range of floats rather than of integers.
	Float bool
	// Bits is the width of an alias of a bit pattern, bits(Bits), whose range is that of the width; 0 for a range.
	Bits int
	// Parent is the alias of the table that a ranged alias implements, as `int(lo to hi) implements Parent` does in source: its
	// values go into the parent's places with no cast. Empty for none.
	Parent string
}

var stdAliases = []stdAlias{
	{Name: "ExitCode", Field: "exitCodeTy", Lo: "I128.zero()", Hi: "I128.fromCount(4294967295 as Count)"},
	{Name: "Count", Field: "countTy", Lo: "I128.zero()", Hi: "I128.u64Max()"},
	{Name: "ElementIndex", Field: "elementIndexTy", Lo: "I128.zero()", Hi: "I128.u64Max()"},
	// TableKey is the parent of every key type of a Table: a ranged alias of its whole range that implements it is a key, which
	// only the table that made it indexes (README, "Tables"). A key is a word up to the largest length, so every count a push
	// gives is one.
	{Name: "TableKey", Field: "tableKeyTy", Lo: "I128.zero()", Hi: "I128.i64Max()"},
	// BytePos is maxon's (stdlib/String.maxon): a position in the bytes of a string or a buffer of them.
	{Name: "BytePos", Field: "bytePosTy", Lo: "I128.zero()", Hi: "I128.u64Max()"},
	{Name: "FullRangeInt", Field: "fullRangeIntTy", Lo: "I128.i64Min()", Hi: "I128.i64Max()"},
	// ReportedCapacity is maxon's (stdlib/Array.maxon): what an array's capacity() gives, signed since maxon's view of a buffer it
	// does not own answers with a negative flag, which an array here never is.
	{Name: "ReportedCapacity", Field: "reportedCapacityTy", Lo: "I128.i64Min()", Hi: "I128.i64Max()"},
	{Name: "Byte", Field: "byteTy", Lo: "I128.zero()", Hi: "I128.fromCount(255 as Count)"},
	{Name: "FullRangeFloat", Field: "fullRangeFloatTy", Lo: "floatNegate(floatMaxBits)", Hi: "floatMaxBits", Float: true},
	{Name: "Codepoint", Field: "codepointTy", Lo: "I128.zero()", Hi: "I128.fromCount(1114111 as Count)"},
	// AsciiValue is maxon's (stdlib/Character.maxon): what Character.asciiValue gives.
	// WorkerCount is how many workers a parallel loop's @workers setting allows it and Scheduler.processorCount gives: at least 1,
	// so that a cap of 0 is a value the type refuses and nothing aborts at run time.
	{Name: "WorkerCount", Field: "workerCountTy", Lo: "I128.one()", Hi: "I128.u64Max()", Parent: "countTy"},
	// MatchStride is the bits that vectorMatchMask gives each byte of a vector: 1 where one bit gathers a byte (x64), 4 where a
	// nibble does (arm64). A quotient by it needs no try, since it is never 0.
	{Name: "MatchStride", Field: "matchStrideTy", Lo: "I128.one()", Hi: "I128.fromCount(4 as Count)", Parent: "countTy"},
	{Name: "AsciiValue", Field: "asciiValueTy", Lo: "I128.zero()", Hi: "I128.fromCount(127 as Count)"},
	// CodepointDelta is maxon's (stdlib/Character.maxon): a step of Character.advanceBy along the scalar values, either way.
	{Name: "CodepointDelta", Field: "codepointDeltaTy", Lo: "I128.fromCount(1114111 as Count).neg()", Hi: "I128.fromCount(1114111 as Count)"},
	// NetworkPort is maxon's (stdlib/TcpClient.maxon): a TCP or UDP port, which URL's port() gives.
	{Name: "NetworkPort", Field: "networkPortTy", Lo: "I128.zero()", Hi: "I128.fromCount(65535 as Count)"},
	{Name: "CodeUnit16", Field: "codeUnit16Ty", Lo: "I128.zero()", Hi: "I128.fromCount(65535 as Count)"},
	// InstantNanos is maxon's (stdlib/Clock.maxon): a reading of the monotonic clock in nanoseconds.
	{Name: "InstantNanos", Field: "instantNanosTy", Lo: "I128.zero()", Hi: "I128.u64Max()"},
	{Name: "InstantMs", Field: "instantMsTy", Lo: "I128.zero()", Hi: "I128.u64Max()"},
	{Name: "ThreadCpuTicks", Field: "threadCpuTicksTy", Lo: "I128.zero()", Hi: "I128.u64Max()"},
	{Name: "UnixSeconds", Field: "unixSecondsTy", Lo: "I128.i64Min()", Hi: "I128.i64Max()"},
	{Name: "UnixNanos", Field: "unixNanosTy", Lo: "I128.i64Min()", Hi: "I128.i64Max()"},
	// Word64, Word32 and Word16 are minimaxon's names of the bit patterns that a word of that many bits read from bytes is, whose
	// arithmetic wraps (OrderedWord, maxon's name of the 64-bit one, is the same type under the typealias below), and HashDigest
	// a seeded 64-bit digest (maxon's stdlib/Hasher.maxon), which the hash intrinsics give and take.
	{Name: "Word64", Field: "word64Ty", Bits: 64},
	{Name: "Word32", Field: "word32Ty", Bits: 32},
	{Name: "Word16", Field: "word16Ty", Bits: 16},
	{Name: "HashDigest", Field: "hashDigestTy", Bits: 64},
	// FileSize and Timestamp are maxon's (stdlib/File.maxon): a size in bytes, and a moment in whole Unix seconds, which
	// FileInfo's fields are.
	// SourceLineNumber is maxon's (stdlib/Builtins.maxon): what a parameter that defaults to `__line__` is declared as, from line
	// 1 to the largest of the 32 bits that count lines.
	{Name: "SourceLineNumber", Field: "sourceLineNumberTy", Lo: "I128.one()", Hi: "I128.fromCount(2147483647 as Count)"},
	{Name: "FileSize", Field: "fileSizeTy", Lo: "I128.zero()", Hi: "I128.u64Max()"},
	{Name: "Timestamp", Field: "timestampTy", Lo: "I128.zero()", Hi: "I128.u64Max()"},
	// Pid is maxon's (stdlib/Subprocess.maxon): a process id, which Process.id gives, an unsigned 64-bit integer.
	{Name: "Pid", Field: "pidTy", Lo: "I128.zero()", Hi: "I128.u64Max()"},
	// SchedulerEventCount is maxon's (stdlib/Scheduler.maxon): a count of the scheduler's events, which SchedulerCounters'
	// fields are.
	{Name: "SchedulerEventCount", Field: "schedulerEventCountTy", Lo: "I128.zero()", Hi: "I128.u64Max()"},
}

// extraField is a field of self's Builtins record that no row of the table gives it: a type that initBuiltins registers
// by hand because it is no row of the table (the types of an unsuffixed literal, never, FullRangeFloat), and the maps of
// the stdlib's declarations that it fills last. Zero is the value Builtins.empty() holds until it does.
type extraField struct {
	Name, Type, Zero string
}

var extraFields = []extraField{
	{"neverTy", "TypeID", "noType"},
	{"erasedTy", "TypeID", "noType"},
	{"anon64Ty", "TypeID", "noType"},
	{"fullRangeFloatTy", "TypeID", "noType"},
	{"stringMethods", "FuncIDMap", "FuncIDMap.new()"},
	{"characterMethods", "FuncIDMap", "FuncIDMap.new()"},
	{"word64Methods", "FuncIDMap", "FuncIDMap.new()"},
	{"word32Methods", "FuncIDMap", "FuncIDMap.new()"},
	{"word16Methods", "FuncIDMap", "FuncIDMap.new()"},
	{"stdlibTypeMap", "TypeIDMap", "TypeIDMap.new()"},
	{"stdlibFuncMap", "FuncIDMap", "FuncIDMap.new()"},
}

// builtinType is a runtime primitive: an ast.BuiltinTy of its own BuiltinKind.
type builtinType struct {
	Key    string // the ast.Builtins field Key
	Name   string // the name a program writes
	Params []string
	// Kind is the TypeKind's builtin+Kind, Key when it is empty: a FixedArray is an array, whose instance may state its
	// count as a type argument after Params, which the checker reads.
	Kind string
	// Managed is whether a value of it owns a box; Subscriptable whether t[i] names an element; Shared whether it is
	// counted and has many owners.
	Managed, Subscriptable, Shared bool
	// Raw makes it a type of maxon's raw surface, which only the library tiers may name.
	Raw *rawType
	// Keyed is the parameter whose values index it, in place of an ElementIndex: a Table's key.
	Keyed string
}

// rawSurface is how a door of maxon's raw surface is refused outside the library tiers (E3185), in maxon's words: what it
// is or reaches, and what a program uses instead.
type rawSurface struct {
	What, Instead string
	// Hidden is a method that maxon's library declares without `public`: a call of it from outside the library tiers is
	// maxon's E3008, "function 'Owner.name' is not exported", where any other door is E3185.
	Hidden bool
}

// rawType is a type of the raw surface: naming it is one door, and calling a method on a value of it is another.
type rawType struct {
	Named, Methods rawSurface
}

var builtinTypes = []builtinType{
	{Key: "Array", Name: "Array", Params: []string{"Element"}, Managed: true, Subscriptable: true},
	{Key: "FixedArray", Name: "FixedArray", Params: []string{"Element"}, Kind: "Array", Managed: true, Subscriptable: true},
	// ManagedMemory is maxon's raw buffer: the box of an array, seen through maxon's buffer operations, each of which is
	// the array operation that does the same.
	{Key: "ManagedMemory", Name: "__ManagedMemory", Params: []string{"T"}, Kind: "Array", Managed: true, Raw: &rawType{
		Named:   rawSurface{What: "the raw buffer type is nameable", Instead: "use 'Array'"},
		Methods: rawSurface{What: "a raw '__ManagedMemory' buffer is reachable", Instead: "use the 'Array' methods"},
	}},
	// SlotArray is the slot array of the library's slot tables: an array, the same box under another name, whose slots below
	// its count may be empty. Each of its operations is the array operation that does the same, so moving a slot table onto
	// it changes the type its slots are named by and nothing else.
	{Key: "SlotArray", Name: "__SlotArray", Params: []string{"T"}, Kind: "Array", Managed: true, Raw: &rawType{
		Named:   rawSurface{What: "the slot array of the library's slot tables is nameable", Instead: "use 'Array', or a 'SlotMap' to keep elements by key"},
		Methods: rawSurface{What: "a raw '__SlotArray' is reachable", Instead: "use the 'Array' methods"},
	}},
	// ManagedMemoryCursor is maxon's position in a raw buffer: the buffer it borrows and the index of an element of it.
	// It holds a borrow, so a value of it and of any type that holds one may not outlive the buffer (README, "Borrowing
	// values").
	{Key: "ManagedMemoryCursor", Name: "__ManagedMemoryCursor", Params: []string{"T"}, Kind: "Cursor", Managed: true, Raw: &rawType{
		Named:   rawSurface{What: "the raw buffer cursor type is nameable", Instead: "walk an 'Array' with 'for'"},
		Methods: rawSurface{What: "a raw '__ManagedMemoryCursor' is reachable", Instead: "walk an 'Array' with 'for'"},
	}},
	// SlotArrayCursor is a position in a slot array, a buffer's cursor under the slot array's name, so that its reads are
	// held to the slot array's empty slots where a buffer's, an array's, has none.
	{Key: "SlotArrayCursor", Name: "__SlotArrayCursor", Params: []string{"T"}, Kind: "Cursor", Managed: true, Raw: &rawType{
		Named:   rawSurface{What: "the cursor of the library's slot arrays is nameable", Instead: "walk an 'Array' with 'for'"},
		Methods: rawSurface{What: "a raw '__SlotArrayCursor' is reachable", Instead: "walk an 'Array' with 'for'"},
	}},
	// StringCursor is a position in a String's grapheme clusters: a view of the String, which it borrows, and the byte
	// positions where the cluster it is at starts and ends. It holds a borrow, as a buffer's cursor does.
	{Key: "StringCursor", Name: "__StringCursor", Kind: "Cursor", Managed: true, Raw: &rawType{
		Named:   rawSurface{What: "the raw string cursor type is nameable", Instead: "walk a 'String' with 'for'"},
		Methods: rawSurface{What: "a raw '__StringCursor' is reachable", Instead: "walk a 'String' with 'for'"},
	}},
	// GroupMemory is a raw buffer of the groups of a swiss table, laid out inline: each group is a control word, which the
	// buffer gives and takes as it is, then eight pairs, two words to a pair. A half holds a value of its type or is empty,
	// 0 for a managed half, so a table keeps a key and its value side by side, next to the word that says which of the
	// group's pairs hold one. Its drop and its copy go through every half by its type.
	{Key: "GroupMemory", Name: "__GroupMemory", Params: []string{"A", "B"}, Kind: "Groups", Managed: true, Raw: &rawType{
		Named:   rawSurface{What: "the raw buffer of a table's groups is nameable", Instead: "use 'Map'"},
		Methods: rawSurface{What: "a raw '__GroupMemory' buffer is reachable", Instead: "use 'Map'"},
	}},
	// ArrayView is a view of a run of an array's elements: a lent value that owns nothing and holds a borrow of the array
	// (README, "Borrowing values"), so nothing drops or copies what it sees, and the array cannot change while it lives. An
	// `Array with T` given to a let parameter of `ArrayView with T` is a view of the whole array.
	{Key: "ArrayView", Name: "ArrayView", Params: []string{"Element"}, Kind: "View"},
	{Key: "SlotKey", Name: "SlotKey", Params: []string{"T"}},
	// Table is a grow-only array whose elements are named by keys of their own type, which a program writes `Table with (K,
	// T)`: an array underneath, the same box, whose push gives the key of the element it added and whose get of a key that
	// table made lends the element with no test (README, "Tables"). Its parameters are held element first, as every array's
	// are, and a program writes the key first (check.instantiateGeneric).
	{Key: "Table", Name: "Table", Params: []string{"Element", "K"}, Kind: "Array", Managed: true, Keyed: "K"},
	// SideTable is a table of values beside a Table of the same key, which a program writes `SideTable with (K, V)`: made from
	// the table it shadows by t.side(value), an element for each of its keys, and grown after it with extend(to: t), so its count
	// is at least the table's and a key of the table gets its element with no test (README, "Tables"). An array underneath, whose
	// first element is the value new elements copy and the element of key k at k + 1, so its count is one less than the array's.
	{Key: "SideTable", Name: "SideTable", Params: []string{"Element", "K"}, Kind: "Array", Managed: true, Keyed: "K"},
	// Vector128 is 16 bytes in one register, which the runtime's source computes on with the __Raw vector intrinsics, which
	// only the runtime module calls (E3152); a program may not name it (E3185), and only a local holds one.
	{Key: "Vector128", Name: "__Vector128", Raw: &rawType{
		Named: rawSurface{What: "the runtime's 128-bit vector type is nameable", Instead: "use the library's operations on byte arrays"},
	}},
	// Vector256 is 32 bytes in one ymm register of x64's AVX2, which a function at level avx2 computes on with the __Raw
	// vector256 intrinsics (README, "CPU levels"); like Vector128 it is nameable only by the runtime, and only a local holds
	// one. arm64 has no such register: its back end refuses it.
	{Key: "Vector256", Name: "__Vector256", Raw: &rawType{
		Named: rawSurface{What: "the runtime's 256-bit vector type is nameable", Instead: "use the library's operations on byte arrays"},
	}},
	// LogSink is the runtime's log sink of a custom writer of the type W (runtime/logsinks.maxon): a type of static functions
	// over the sink's id, of which no value is made, which only the library tiers name.
	{Key: "LogSink", Name: "__LogSink", Params: []string{"W"}, Raw: &rawType{
		Named: rawSurface{What: "the runtime's log sink of a custom writer is nameable", Instead: "use 'Logger'"},
	}},
	{Key: "Frozen", Name: "frozen", Params: []string{"T"}, Managed: true, Shared: true},
	// Promise is maxon's: what an async call gives, the coroutine it started, which an await consumes. `Promise with T` is of
	// a function that throws nothing, and `Promise with (T, E)` of one that throws E, whose E is then void.
	{Key: "Promise", Name: "Promise", Params: []string{"T", "E"}, Managed: true},
	// Reply is maxon's: the reply of a message that `reply.later()` deferred, which some service answers later with
	// `answer(value)`. It is the cell its sender awaits, or none where the sender dropped the reply; it is never copied, and
	// its drop, unanswered, fails the sender's await with ReplyStopped.serviceStopped.
	{Key: "Reply", Name: "Reply", Params: []string{"T"}, Managed: true},
	// Service is the handle of a service of the type T, which a program writes `T.handle`: a counted reference to the
	// service's record, whose value is the service's state.
	{Key: "Service", Name: "__ServiceHandle", Params: []string{"T"}, Managed: true, Shared: true, Raw: &rawType{
		Named: rawSurface{What: "the handle type of a service is nameable by its built-in name", Instead: "write 'T.handle'"},
	}},
	// ServiceOwner is the owner of a service of the type T, which `spawn` gives and a program writes `T.owner`: the one value
	// that ends the service, by wait, shutdown or stopNow. It is never copied and never crosses to another thread; `o.handle`
	// gives handles. Underneath it is a handle, counted as one.
	{Key: "ServiceOwner", Name: "__ServiceOwner", Params: []string{"T"}, Kind: "Owner", Managed: true, Raw: &rawType{
		Named: rawSurface{What: "the owner type of a service is nameable by its built-in name", Instead: "write 'T.owner'"},
	}},
}

// typeAlias is a built-in typealias of an instance: the name and the type it is, one type and not two. Brand is the field of
// Builtins that holds its brand (ast.Brand), for a typealias that maxon's library declares and the rows write: a parameter or
// a result a row writes with its name wears that brand, as the library's declaration does; "" for one no row writes.
type typeAlias struct {
	Name  string
	Type  string
	Brand string
}

var typeAliases = []typeAlias{
	// ByteArray is maxon's name for an array of bytes, whose box holds one byte to an element (ast.BuiltinTy.PacksBytes).
	{Name: "ByteArray", Type: "Array with Byte", Brand: "byteArrayBrand"},
	// ByteArrays is maxon's name for an array of byte arrays (stdlib/X509.maxon declares it; the hash functions take a list of messages).
	{Name: "ByteArrays", Type: "Array with Array with Byte"},
	// StringArray is maxon's name for an array of strings (stdlib/Json.maxon declares it, but programs use it everywhere).
	{Name: "StringArray", Type: "Array with String", Brand: "stringArrayBrand"},
	// FullRangeIntArray and FilePathArray are the stdlib's names for arrays of those elements.
	{Name: "FullRangeIntArray", Type: "Array with FullRangeInt"},
	{Name: "FilePathArray", Type: "Array with FilePath", Brand: "filePathArrayBrand"},
	// OrderedWord is maxon's name (stdlib/Builtins.maxon) of the word its library splits into bytes and assembles from them,
	// which is Word64 here: the seed knows only this name, so it stays until the uses of it move.
	{Name: "OrderedWord", Type: "Word64"},
}

// recordType is a built-in record: a type whose fields a program reads as it reads its own record's, with the methods
// and static functions the table gives it. One with no fields is maxon's stdlib type of only static functions.
type recordType struct {
	Key  string // the ast.Builtins field
	Name string
	// Params are its type parameters, which its fields may name: a generic record, made by an instance as a program's is.
	Params []string
	// Fields are "var name Type" or "let name Type", public as maxon's are, or "private let name Type" for a field
	// only the lowering reads, each with the Go constant of its index Key+upper(name)+"Field".
	Fields []string
	// Implements are the marker interfaces the record conforms to.
	Implements []string
	// RawCalls makes its static functions maxon's raw intrinsics, which only the library tiers may call (E3185); each
	// row of it names what a program calls instead.
	RawCalls bool
}

var recordTypes = []recordType{
	{Key: "CommandLine", Name: "CommandLine"},
	{Key: "Process", Name: "Process"},
	{Key: "Clock", Name: "Clock"},
	{Key: "Scheduler", Name: "Scheduler"},
	// SchedulerCounters is maxon's: what Scheduler.counters() reads of the scheduler, each count read on its own.
	{Key: "SchedulerCounters", Name: "SchedulerCounters", Fields: []string{"let steals SchedulerEventCount", "let retakes SchedulerEventCount", "let maxActiveWorkers SchedulerEventCount", "let recycledThreads SchedulerEventCount", "let timerStarts SchedulerEventCount", "let syscalls SchedulerEventCount", "let slices SchedulerEventCount", "let preempts SchedulerEventCount", "let parkWakes SchedulerEventCount", "let netpollBlocks SchedulerEventCount", "let idleProcessors SchedulerEventCount", "let threadRecordsCarved SchedulerEventCount", "let timerScanSteps SchedulerEventCount", "let globalPushes SchedulerEventCount"}},
	{Key: "FilePath", Name: "FilePath", Fields: []string{"let path String"}, Implements: []string{"InitableFromStringLiteral"}},
	{Key: "File", Name: "File"},
	{Key: "Directory", Name: "Directory"},
	// StringIndex is where a position in a string is: the grapheme cluster it is the start of and the byte it is at.
	{Key: "StringIndex", Name: "StringIndex", Fields: []string{"private let charIdx Count", "private let bytePosition Count"}},
	// The views of a string's bytes, code points and UTF-16 code units are maxon's: each holds the string it reads, and
	// walks with the iteration protocol through an iterator that holds it and the position of the unit it is at (for
	// UTF-16, twice the byte position of the code point, plus 1 at the second unit of a pair).
	{Key: "ByteView", Name: "ByteView", Fields: []string{"private let text String"}},
	{Key: "ByteIterator", Name: "ByteIterator", Fields: []string{"private let text String", "private var position Count"}},
	{Key: "CodepointView", Name: "CodepointView", Fields: []string{"private let text String"}},
	{Key: "CodepointIterator", Name: "CodepointIterator", Fields: []string{"private let text String", "private var position Count"}},
	{Key: "Utf16View", Name: "UTF16View", Fields: []string{"private let text String"}},
	{Key: "Utf16Iterator", Name: "UTF16Iterator", Fields: []string{"private let text String", "private var position Count"}},
	// KeyRange is a run of the keys of a Table, from start up to endExclusive, as maxon's OpenRange is from start up to its
	// endExclusive: what a table's keys() gives, a value of two words that a program stores and walks with `for`, whose keys
	// the range analysis knows are the table's (README, "Tables"). Its fields are the lowering's, so no program makes one
	// that names keys a table did not give.
	{Key: "KeyRange", Name: "KeyRange", Params: []string{"K"}, Fields: []string{"private let start K", "private let endExclusive K"}},
	{Key: "CollectedOutput", Name: "CollectedOutput", Fields: []string{"var stdout String", "var stderr String", "private let code ExitCode"}},
	// FileInfo is maxon's: the size and the times of a file, in Unix seconds on the file system's clock, and its attributes.
	{Key: "FileInfo", Name: "FileInfo", Fields: []string{"let size FileSize", "let modifiedTime Timestamp", "let createdTime FileCreatedTime", "let accessedTime Timestamp", "let isDirectory Bool", "let isReadOnly Bool"}},
	{Key: "Subprocess", Name: "Subprocess"},
	// Debuggee is the host's debug interface that the compiler's debugger drives a program through from outside it, maxon's
	// stdlib Debuggee.maxon: its DebugPort's Win32 verbs (maxon's __Builtins.debug* under it) as static functions over
	// handles, ids and byte arrays, since the compiler, which is no library tier, calls them.
	{Key: "Debuggee", Name: "Debuggee"},
	// Raw is maxon's __Raw: the closed set of raw machine and OS operations the runtime's source is written on, which
	// only the runtime module may call (runtimeOnly).
	{Key: "Raw", Name: "__Raw"},
	// Builtins is maxon's __Builtins: the runtime's operations that maxon's library is written on, each the built-in that
	// does the same.
	{Key: "Builtins", Name: "__Builtins", RawCalls: true},
	// DebugStream is maxon's __DebugStream: a type of static functions alone, which any program may call, that interns the
	// name of a trace event and writes events to the debug stream a monitor reads.
	{Key: "DebugStream", Name: "__DebugStream"},
}

// view is a member of a built-in generic type, read without parentheses, that is the same value seen as an instance of
// another type of the table at the same type arguments: maxon's `.managed`, the buffer of an array. A slot array has no
// buffer view: a buffer is an array's, whose every slot below its count is filled, and an array is made of a buffer.
type view struct {
	Owner, Name, Type string
	Raw               rawSurface
}

var views = []view{
	{Owner: "Array", Name: "managed", Type: "ManagedMemory", Raw: rawSurface{What: "a value's raw '__ManagedMemory' buffer is reachable", Instead: "use the 'Array' methods"}},
}

// unionCase is a case of a built-in union; Payload are its fields as "name Type".
type unionCase struct {
	Name    string
	Const   string // the Go constant of its index; self's is the same name in lowerCamelCase
	Payload []string
}

type unionType struct {
	Key    string // the ast.Builtins field
	Name   string
	Params []string
	Cases  []unionCase
}

var unionTypes = []unionType{
	// Executable is maxon's: a name the host searches for when the child is spawned, or a path.
	{Key: "Executable", Name: "Executable", Cases: []unionCase{
		{Name: "name", Const: "ExecutableName", Payload: []string{"value String"}},
		{Name: "path", Const: "ExecutablePath", Payload: []string{"value FilePath"}},
	}},
	// WaitDeadline is maxon's: no deadline, or the milliseconds after which a child is terminated.
	{Key: "WaitDeadline", Name: "WaitDeadline", Cases: []unionCase{
		{Name: "none", Const: "WaitDeadlineNone"},
		{Name: "within", Const: "WaitDeadlineWithin", Payload: []string{"timeoutMs Count"}},
	}},
	// FileCreatedTime is when a file was made: the Unix seconds on its file system's clock, or notReported where the system gives no
	// birth time (a Linux file system that records none, or a kernel without statx). maxon's FileInfo gives a Timestamp there.
	{Key: "FileCreatedTime", Name: "FileCreatedTime", Cases: []unionCase{
		{Name: "time", Const: "FileCreatedTimeTime", Payload: []string{"value Timestamp"}},
		{Name: "notReported", Const: "FileCreatedTimeNotReported"},
	}},
}

type enumCase struct {
	Name  string
	Const string // the Go constant of its index; self's is the same name in lowerCamelCase
}

type enumType struct {
	Key   string // the ast.Builtins field
	Name  string
	Cases []enumCase
}

var enumTypes = []enumType{
	{Key: "ArithmeticError", Name: "ArithmeticError", Cases: []enumCase{
		{"overflow", "ErrorOverflow"},
		{"divisionByZero", "ErrorDivisionByZero"},
		{"negativeShift", "ErrorNegativeShift"},
	}},
	// The rest are maxon's stdlib errors, cases and all, so a match on one is the one maxon's needs, though no operation
	// here fails with some of the cases.
	{Key: "ArrayError", Name: "ArrayError", Cases: []enumCase{
		{"indexOutOfBounds", "ErrorIndexOutOfBounds"},
		{"emptySlot", "ErrorEmptySlot"},
	}},
	// ManagedMemoryError is what maxon's buffer operations throw; its first cases are an array's, so an array operation
	// that a buffer's row lowers to fails with the same case of either.
	{Key: "ManagedMemoryError", Name: "__ManagedMemoryError", Cases: []enumCase{
		{"indexOutOfBounds", "ErrorBufferIndexOutOfBounds"},
		{"emptySlot", "ErrorBufferEmptySlot"},
		{"sliceOutOfBounds", "ErrorBufferSliceOutOfBounds"},
		{"invalidLength", "ErrorBufferInvalidLength"},
		{"invalidCapacity", "ErrorBufferInvalidCapacity"},
		{"shiftOutOfBounds", "ErrorBufferShiftOutOfBounds"},
		{"invalidByteRange", "ErrorBufferInvalidByteRange"},
		{"invalidAllocation", "ErrorBufferInvalidAllocation"},
	}},
	{Key: "FilePathError", Name: "FilePathError", Cases: []enumCase{
		{"invalidCharacter", "ErrorPathInvalidCharacter"},
		{"notFileURL", "ErrorPathNotFileURL"},
		{"malformedURL", "ErrorPathMalformedURL"},
		{"noParent", "ErrorPathNoParent"},
	}},
	{Key: "FileReadError", Name: "FileReadError", Cases: []enumCase{
		{"notFound", "ErrorReadNotFound"},
		{"accessDenied", "ErrorReadAccessDenied"},
		{"busy", "ErrorReadBusy"},
		{"failed", "ErrorReadFailed"},
	}},
	{Key: "FileWriteError", Name: "FileWriteError", Cases: []enumCase{
		{"failed", "ErrorWriteFailed"},
		{"notFound", "ErrorWriteNotFound"},
		{"accessDenied", "ErrorWriteAccessDenied"},
		{"alreadyExists", "ErrorWriteAlreadyExists"},
		{"busy", "ErrorWriteBusy"},
		{"partialFileLeft", "ErrorWritePartialFileLeft"},
	}},
	// ManagedFileError is what maxon's __ManagedFile rows throw, its cases maxon's (stdlib/Builtins.maxon), of which the open of
	// a file throws notFound, accessDenied, alreadyExists, busy and openFailed, and its close writeFailed.
	{Key: "ManagedFileError", Name: "__ManagedFileError", Cases: []enumCase{
		{"notFound", "ErrorFileNotFound"},
		{"accessDenied", "ErrorFileAccessDenied"},
		{"openFailed", "ErrorFileOpenFailed"},
		{"readFailed", "ErrorFileReadFailed"},
		{"writeFailed", "ErrorFileWriteFailed"},
		{"sizeFailed", "ErrorFileSizeFailed"},
		{"deleteFailed", "ErrorFileDeleteFailed"},
		{"statFailed", "ErrorFileStatFailed"},
		{"invalidStatBuffer", "ErrorFileInvalidStatBuffer"},
		{"invalidStatIndex", "ErrorFileInvalidStatIndex"},
		{"closed", "ErrorFileClosed"},
		{"alreadyExists", "ErrorFileAlreadyExists"},
		{"busy", "ErrorFileBusy"},
	}},
	// ManagedSocketError and ManagedListenerError are what maxon's __ManagedSocket rows throw, their cases maxon's
	// (stdlib/Builtins.maxon): the rows of a connection throw the first, of which a connect throws connectFailed and timedOut, a
	// read recvFailed, timedOut and bufferOutOfBounds, a send sendFailed, timedOut and bufferOutOfBounds, a shutdown and the close
	// sendFailed; the rows of a listener throw the second, of which a listen throws bindFailed, the port addressFailed and an
	// accept acceptFailed and acceptRetriable.
	{Key: "ManagedSocketError", Name: "__ManagedSocketError", Cases: []enumCase{
		{"bufferOutOfBounds", "ErrorSocketBufferOutOfBounds"},
		{"resolveFailed", "ErrorSocketResolveFailed"},
		{"connectFailed", "ErrorSocketConnectFailed"},
		{"sendFailed", "ErrorSocketSendFailed"},
		{"recvFailed", "ErrorSocketRecvFailed"},
		{"connectionClosed", "ErrorSocketConnectionClosed"},
		{"closed", "ErrorSocketClosed"},
		{"timedOut", "ErrorSocketTimedOut"},
	}},
	{Key: "ManagedListenerError", Name: "__ManagedListenerError", Cases: []enumCase{
		{"resolveFailed", "ErrorListenerResolveFailed"},
		{"bindFailed", "ErrorListenerBindFailed"},
		{"acceptFailed", "ErrorListenerAcceptFailed"},
		{"addressFailed", "ErrorListenerAddressFailed"},
		{"closed", "ErrorListenerClosed"},
		{"acceptRetriable", "ErrorListenerAcceptRetriable"},
	}},
	// ManagedDirectoryError is what maxon's __ManagedDirectory rows throw, its cases maxon's (stdlib/Builtins.maxon), of which the
	// resolve of a path throws notFound, accessDenied and resolveFailed.
	{Key: "ManagedDirectoryError", Name: "__ManagedDirectoryError", Cases: []enumCase{
		{"notFound", "ErrorManagedDirectoryNotFound"},
		{"accessDenied", "ErrorManagedDirectoryAccessDenied"},
		{"openSearchFailed", "ErrorManagedDirectoryOpenSearchFailed"},
		{"nextFailed", "ErrorManagedDirectoryNextFailed"},
		{"iteratorInvalid", "ErrorManagedDirectoryIteratorInvalid"},
		{"createFailed", "ErrorManagedDirectoryCreateFailed"},
		{"currentPathFailed", "ErrorManagedDirectoryCurrentPathFailed"},
		{"closed", "ErrorManagedDirectoryClosed"},
		{"deleteFailed", "ErrorManagedDirectoryDeleteFailed"},
		{"deleteNotEmpty", "ErrorManagedDirectoryDeleteNotEmpty"},
		{"resolveFailed", "ErrorManagedDirectoryResolveFailed"},
	}},
	// FilePermission is maxon's: the mode of a file that a write creates, 0666 or 0755 on a system that has modes.
	{Key: "FilePermission", Name: "FilePermission", Cases: []enumCase{
		{"normal", "FilePermissionNormal"},
		{"executable", "FilePermissionExecutable"},
	}},
	// SendError is what a send to a service fails with: maxon's cases of `<Service>.<message>.sendError` but mailboxFull, since a
	// mailbox has no capacity, whose index plus 1 is the word rt.service.reserve gives for each.
	{Key: "SendError", Name: "SendError", Cases: []enumCase{
		{"serviceStopped", "SendServiceStopped"},
	}},
	// SendBusyError is what a send of a message with a reply fails with where its kind names a policy other than Keep: the
	// policy may refuse it while the service is behind, with busy, whose index plus 1 is the word the send fails with.
	{Key: "SendBusyError", Name: "SendBusyError", Cases: []enumCase{
		{"serviceStopped", "SendBusyStopped"},
		{"busy", "SendBusy"},
	}},
	{Key: "FileDeleteError", Name: "FileDeleteError", Cases: []enumCase{
		{"notFound", "ErrorDeleteNotFound"},
		{"accessDenied", "ErrorDeleteAccessDenied"},
		{"busy", "ErrorDeleteBusy"},
		{"failed", "ErrorDeleteFailed"},
	}},
	{Key: "FileRenameError", Name: "FileRenameError", Cases: []enumCase{
		{"failed", "ErrorRenameFailed"},
		{"notFound", "ErrorRenameNotFound"},
		{"accessDenied", "ErrorRenameAccessDenied"},
		{"busy", "ErrorRenameBusy"},
		{"alreadyExists", "ErrorRenameAlreadyExists"},
	}},
	{Key: "FileInfoError", Name: "FileInfoError", Cases: []enumCase{
		{"notFound", "ErrorInfoNotFound"},
		{"accessDenied", "ErrorInfoAccessDenied"},
		{"busy", "ErrorInfoBusy"},
		{"failed", "ErrorInfoFailed"},
	}},
	// FileLinkError is what File.readLink throws: notALink where the path names something that is no symbolic link (EINVAL,
	// ERROR_NOT_A_REPARSE_POINT), as Go's os.Readlink fails there.
	{Key: "FileLinkError", Name: "FileLinkError", Cases: []enumCase{
		{"notFound", "ErrorLinkNotFound"},
		{"accessDenied", "ErrorLinkAccessDenied"},
		{"notALink", "ErrorLinkNotALink"},
		{"failed", "ErrorLinkFailed"},
	}},
	{Key: "DirectoryListError", Name: "DirectoryListError", Cases: []enumCase{
		{"notFound", "ErrorListNotFound"},
		{"accessDenied", "ErrorListAccessDenied"},
		{"listFailed", "ErrorListFailed"},
	}},
	{Key: "DirectoryDeleteError", Name: "DirectoryDeleteError", Cases: []enumCase{
		{"notFound", "ErrorDirectoryDeleteNotFound"},
		{"notEmpty", "ErrorDirectoryDeleteNotEmpty"},
		{"deleteFailed", "ErrorDirectoryDeleteFailed"},
	}},
	{Key: "ProcessIntrospectionError", Name: "ProcessIntrospectionError", Cases: []enumCase{
		{"pathUnavailable", "ErrorPathUnavailable"},
		{"variableUnset", "ErrorVariableUnset"},
		{"environmentUnreadable", "ErrorEnvironmentUnreadable"},
	}},
	// SubprocessError is maxon's union without its payloads, since an error here is an enum.
	{Key: "SubprocessError", Name: "SubprocessError", Cases: []enumCase{
		{"executableNotFound", "ErrorExecutableNotFound"},
		{"spawnFailed", "ErrorSpawnFailed"},
		{"busy", "ErrorSpawnBusy"},
		{"ioFailed", "ErrorIoFailed"},
		{"timeout", "ErrorTimeout"},
		{"treeNotEnded", "ErrorTreeNotEnded"},
		{"detachRefused", "ErrorDetachRefused"},
		{"inputTooLarge", "ErrorInputTooLarge"},
		{"statusLost", "ErrorStatusLost"},
	}},
	// RunProcessError is maxon's (stdlib/Subprocess.maxon), which __Builtins.runProcess throws: the child could not be started, or
	// its status could not be read.
	{Key: "RunProcessError", Name: "RunProcessError", Cases: []enumCase{
		{"spawnFailed", "ErrorRunProcessSpawnFailed"},
		{"statusLost", "ErrorRunProcessStatusLost"},
	}},
	// SubprocessStreamState is maxon's (stdlib/Builtins.maxon): what a read of a streaming child's output or error answers next.
	{Key: "SubprocessStreamState", Name: "__SubprocessStreamState", Cases: []enumCase{
		{"open", "StreamStateOpen"},
		{"atEof", "StreamStateAtEof"},
		{"readFailed", "StreamStateReadFailed"},
		{"noSuchChild", "StreamStateNoSuchChild"},
	}},
	// DebuggeeError is maxon's: what a read or a write of a debuggee's memory or registers fails with.
	{Key: "DebuggeeError", Name: "DebuggeeError", Cases: []enumCase{
		{"unreadable", "ErrorDebuggeeUnreadable"},
		{"unwritable", "ErrorDebuggeeUnwritable"},
		{"outOfBounds", "ErrorDebuggeeOutOfBounds"},
	}},
	// DebugDisposition is maxon's: whether the debugger handled the event it continues past, or hands an exception on to
	// the program.
	{Key: "DebugDisposition", Name: "DebugDisposition", Cases: []enumCase{
		{"handled", "DispositionHandled"},
		{"unhandled", "DispositionUnhandled"},
	}},
	// CharacterError is maxon's (stdlib/Character.maxon): what Character.asciiValue throws for a character that is no ASCII byte.
	{Key: "CharacterError", Name: "CharacterError", Cases: []enumCase{
		{"notAscii", "ErrorCharacterNotAscii"},
	}},
	{Key: "StringError", Name: "StringError", Cases: []enumCase{
		{"notFound", "ErrorStringNotFound"},
		{"invalidIndex", "ErrorStringInvalidIndex"},
	}},
	// IterationError is what a type's iteration protocol throws (`createIterator()` on an empty collection, `advance()`
	// past the last element), which a for loop takes as its end.
	{Key: "IterationError", Name: "IterationError", Cases: []enumCase{
		{"exhausted", "ErrorIterationExhausted"},
		{"atStart", "ErrorIterationAtStart"},
	}},
	// CastError is minimaxon's own: what a cast of an interface value to a type fails with when the value holds one of
	// another type, where maxon has no such cast.
	{Key: "CastError", Name: "CastError", Cases: []enumCase{
		{"otherType", "ErrorCastOtherType"},
	}},
	// EnumLookupError is maxon's, declared by no library file: what an enum's fromRawValue throws, in maxon's order.
	{Key: "EnumLookupError", Name: "__EnumLookupError", Cases: []enumCase{
		{"noSuchRawValue", "ErrorNoSuchRawValue"},
		{"noSuchCaseName", "ErrorNoSuchCaseName"},
	}},
}

// capabilities are the interfaces a bound can name and no declaration implements: a type has one by its parts, and
// Awaitable, minimaxon's own, by being a promise, which nothing else is (check.requireConforms).
var capabilities = []string{"Copyable", "Droppable", "Awaitable"}

// markers are the interfaces with no methods that a declaration says it implements: Error, which an error enum does, and
// InitableFromStringLiteral, which a type with a static `init(value String)` does to be written `Type from "text"`.
var markers = []string{"Error", "InitableFromStringLiteral"}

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
	// the end, as a subscript does; clearSlot, maxon's tombstone of a slot table, which drops the element at an index and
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
	// own; a write drops what the half held, a take leaves it empty, and an index past the groups traps, as a subscript of an
	// array does.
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
	{Owner: "Builtins", Name: "sharedMemoryClose", Static: true, Params: []string{"_ Natural", "_ Natural", "_ Natural", "_ CString"}, Intrinsic: "SharedMemoryClose", Instead: "SharedSegment.close()"},
	{Owner: "Builtins", Name: "sharedMemoryRelease", Static: true, Params: []string{"_ Natural", "_ Natural", "_ Natural"}, Intrinsic: "SharedMemoryRelease", Instead: "SharedSegment.close()"},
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

// unit is a code unit of the backend's runtime, or a place an entry lives that has no code of its own.
type unit struct {
	Key string // ir.RtUnit+Key
	Doc string
}

var units = []unit{
	{Key: "Runtime", Doc: "the runtime unit every executable links"},
	{Key: "Arrays", Doc: "the array unit, linked into a program that calls an array entry"},
	{Key: "Bytes", Doc: "the byte array unit, linked into a program that calls a byte array entry"},
	{Key: "Os", Doc: "the OS unit, linked into a program that calls an OS entry"},
	{Key: "Linker", Doc: "the linker, which defines the symbol itself"},
	{Key: "Shared", Doc: "the frozen values, in the runtime's source (runtime/frozen.maxon)"},
	{Key: "Source", Doc: "the runtime's Maxon source (runtime/), which the compiler compiles with every program"},
}

// The roles of a runtime symbol.
const (
	// roleCall is an entry the IR calls with a CallRuntimeInstr, which the interpreter runs in entry+Name.
	roleCall = "call"
	// roleInternal is code that only the backend's own code calls.
	roleInternal = "internal"
	// roleGlobal is a global the code reads, which no unit defines through the table.
	roleGlobal = "global"
)

// entry is a symbol the runtime defines (README, "The IR").
type entry struct {
	Name   string // ir.Rt+Name
	Symbol string
	Unit   string // a unit's Key
	Role   string
	Doc    string
	// Arrays is what a call of the entry does to an array or a byte array it is given, one of arrayEffects: only reads it,
	// writes its elements where they lie, or may grow, free, keep or replace it. The frame areas take an array that only
	// entries of the first two kinds are given (ir.onlyReads, ir.writesInPlace, opt.leavesAlone).
	Arrays string
}

// The values of an entry's Arrays column.
const (
	arraysRead   = "read"
	arraysWrite  = "write"
	arraysChange = "change"
)

var arrayEffects = []string{arraysRead, arraysWrite, arraysChange}

// The entries of the primitives own their elements: an entry that takes one moves it in, an entry that returns one
// moves it out, and an entry that returns an address lends it, valid until the next call that changes the primitive.
// An entry given an index, a key or a slot key that names nothing traps. A slot key is a word and never 0, so an entry
// that returns one returns 0 for none. A frozen value and a cown have a count of owners: an entry that makes another owner
// raises it, dropping an owner lowers it, and the box is freed when it reaches 0.
var entries = []entry{
	{"Entry", "rt.entry", "Runtime", roleInternal, "the executable's entry point, which calls main", arraysChange},
	{"Alloc", "rt.alloc", "Runtime", roleInternal, "(ByteArray) -> a zeroed box", arraysChange},
	{"Free", "rt.free", "Runtime", roleInternal, "(box): 0 is skipped", arraysChange},
	{"Write", "rt.write", "Runtime", roleCall, "(handle, text String)", arraysChange},
	{"Panic", "rt.panic", "Runtime", roleCall, "(message String): exits", arraysChange},
	{"PanicAt", "rt.panicAt", "Runtime", roleCall, "(location String, message String): exits, saying where the program's panic is", arraysChange},
	{"CheckSimpleBytes", "rt.checkSimpleBytes", "Runtime", roleInternal, "(bytes, length): panics unless every byte is below 0x80 and none is a carriage return, the check of an owned String's ASCII bit that a build counting its allocations makes", arraysChange},
	{"PanicEmptySlot", "rt.panicEmptySlot", "Runtime", roleCall, "(location String, index): exits as panicAt does, with maxon's message of a lent read of an empty slot at the index", arraysChange},
	{"Concat", "rt.concat", "Runtime", roleCall, "(String, String) -> String", arraysRead},
	{"Itoa", "rt.itoa", "Runtime", roleCall, "(n, unsigned) -> String", arraysRead},
	// An interpolation is measured, given one buffer and has each part put into it (README, "Strings"); one that is assigned
	// back to the String it starts with appends the rest to that String's own buffer where it has room.
	{"DecimalLength", "rt.decimalLength", "Runtime", roleCall, "(n, unsigned) -> how many bytes the decimal text of n takes, its '-' among them, read as signed unless unsigned says otherwise", arraysRead},
	{"StrJoinRoom", "rt.str.joinRoom", "Runtime", roleCall, "(length) -> String: an empty String that owns room for length bytes, which an interpolation puts its parts into", arraysRead},
	{"StrJoinPut", "rt.str.joinPut", "Runtime", roleCall, "(String, part String) -> String: the String with the part's bytes after its own, in the room it has for them, its ASCII bit kept where both have it", arraysChange},
	{"StrJoinDigits", "rt.str.joinDigits", "Runtime", roleCall, "(String, n, unsigned, length) -> String: the String with the length bytes of the decimal text of n after its own, in the room it has for them", arraysChange},
	{"StrOwned", "rt.str.owned", "Runtime", roleCall, "(String) -> whether it owns its bytes, its owned bit, which the backend reads in place", arraysRead},
	{"StrAscii", "rt.str.ascii", "Runtime", roleCall, "(String) -> whether each of its grapheme clusters is one byte, its ASCII bit, which the backend reads in place", arraysRead},
	{"StrExtend", "rt.str.extend", "Runtime", roleCall, "(String, owned, extra) -> String: the String's bytes with room for extra more after them, in its own buffer where it owns one with the room and else in one the growth policy sizes, the old buffer kept for rt.str.release", arraysChange},
	{"StrRelease", "rt.str.release", "Runtime", roleCall, "(old String, owned, grown String): frees the old String's buffer where it owned one and grown's bytes are elsewhere", arraysChange},
	{"StrAppend", "rt.str.append", "Runtime", roleCall, "(String, owned, part String) -> String: rt.str.extend, rt.str.joinPut and rt.str.release of one part", arraysChange},
	{"Ftoa", "rt.ftoa", "Runtime", roleCall, "(bits) -> String: the text of the double of the bits", arraysRead},
	{"FtoaExact", "rt.ftoaExact", "Runtime", roleCall, "(bits) -> String: the exact decimal of the magnitude of the double of the bits, or inf or nan", arraysRead},
	{"FmtInt", "rt.fmt.int", "Runtime", roleCall, "(n, radix, flags, width) -> String: the word in the base, in a field", arraysRead},
	{"FmtPad", "rt.fmt.pad", "Runtime", roleCall, "(text String, width, zeroFill) -> String: the text of a number in a field", arraysRead},
	{"FmtQuoted", "rt.fmt.quoted", "Runtime", roleCall, "(text String, single, width) -> String: the text as a literal, in a field", arraysRead},
	{"FmtFixed", "rt.fmt.fixed", "Runtime", roleCall, "(magnitude String, negative, precision) -> String: the exact decimal rounded to the places", arraysRead},
	{"Streq", "rt.streq", "Runtime", roleCall, "(String, String) -> bool", arraysRead},
	{"StrLen", "rt.str.len", "Runtime", roleCall, "(String) -> count of bytes", arraysRead},
	// A Character is two words laid out as a String is (runtime/characters.maxon); these are the entries that read its bytes.
	{"CharEquals", "rt.char.equals", "Runtime", roleCall, "(Character, Character) -> whether they have the same bytes", arraysChange},
	{"CharCompare", "rt.char.compare", "Runtime", roleCall, "(Character, Character) -> 0, 1 or 2 where the first's bytes are before, the same as or after the second's", arraysChange},
	{"CharLength", "rt.char.length", "Runtime", roleCall, "(Character) -> count of its bytes", arraysChange},
	{"CharToString", "rt.char.toString", "Runtime", roleCall, "(Character) -> a new String of its bytes", arraysChange},
	{"CharCodepoint", "rt.char.codepoint", "Runtime", roleCall, "(Character) -> its first code point", arraysChange},
	{"CharHash", "rt.char.hash", "Runtime", roleCall, "(Character, seed) -> the fold of its bytes under the seed: of its two words where it holds them, which a cluster of so few bytes always does", arraysChange},
	{"CharFromCodepoint", "rt.char.fromCodepoint", "Runtime", roleCall, "(code point) -> the Character of its UTF-8 bytes; a surrogate panics", arraysChange},
	{"CharAdvanceBy", "rt.char.advanceBy", "Runtime", roleCall, "(Character, signed step) -> the Character of the scalar value that many after its first code point's; a surrogate or a step past the scalar values panics", arraysChange},
	{"CharNextScalar", "rt.char.nextScalar", "Runtime", roleCall, "(code point) -> the scalar value after a scalar value, past the surrogates, which a character range steps through", arraysChange},
	{"CharOfBytes", "rt.char.ofBytes", "Runtime", roleCall, "(String, from, length) -> a Character of the length bytes from from, held in its two words when they are few enough", arraysChange},
	{"StrByteAt", "rt.str.byteAt", "Runtime", roleCall, "(String, index) -> byte", arraysRead},
	{"StrView", "rt.str.view", "Runtime", roleCall, "(String, from, length) -> String: a view of the length bytes from from, which owns none and has the String's ASCII bit, the bounds checked before; the backend writes it in place where the String holds no bytes in its words and the view is too long to", arraysRead},
	{"StrCount", "rt.str.count", "Runtime", roleCall, "(String) -> count of its grapheme clusters", arraysRead},
	{"StrIsAscii", "rt.str.isAscii", "Runtime", roleCall, "(String) -> whether every byte is below 0x80", arraysRead},
	{"StrSingleByteGraphemes", "rt.str.singleByteGraphemes", "Runtime", roleCall, "(String) -> whether every grapheme cluster is one byte: its ASCII bit, or a scan where that is clear", arraysRead},
	{"StrGraphemeIndex", "rt.str.graphemeIndex", "Runtime", roleCall, "(String, byte position) -> count of the clusters that start before it", arraysRead},
	{"StrGraphemeBytePos", "rt.str.graphemeBytePos", "Runtime", roleCall, "(String, from, count) -> the byte position that count clusters after from end at, or the end", arraysRead},
	{"StrCStr", "rt.str.cstr", "Runtime", roleCall, "(String) -> cstring: the String's own two words, which own nothing as a cstring (the drop and the copy of the type are the routines of a view), so the String must outlive it; the interpreter, which tracks each object's owner, gives a copy of the text", arraysChange},
	{"StrFromCString", "rt.str.fromCString", "Runtime", roleCall, "(cs String) -> String: a new String of the bytes of a cstring before its first NUL, which its length bounds, the cstring's two words taken as a String's", arraysChange},
	{"StrFind", "rt.str.find", "Runtime", roleCall, "(String, needle String, from) -> the position of the first match at or after from, plus 1, or 0", arraysRead},
	{"StrFindLast", "rt.str.findLast", "Runtime", roleCall, "(String, needle String) -> the position of the last match, plus 1, or 0", arraysRead},
	{"StrHasAffix", "rt.str.hasAffix", "Runtime", roleCall, "(String, affix String, atEnd) -> whether it starts with the affix, or ends with it where atEnd", arraysRead},
	{"StrReplace", "rt.str.replace", "Runtime", roleCall, "(String, old String, replacement String, all) -> String with the first match, or each, replaced", arraysRead},
	// StrTrimFirst and StrTrimLast are the seed's String.trim, which builds C1 with them: trim is the library's
	// (stdlib/text/characterset/CharacterSet.maxon), and the two go with the next seed.
	{"StrTrimFirst", "rt.str.trimFirst", "Runtime", roleCall, "(String) -> the byte position of the first cluster that is not whitespace, or the length", arraysRead},
	{"StrTrimLast", "rt.str.trimLast", "Runtime", roleCall, "(String, from) -> the byte position after the last cluster at or after from that is not whitespace, or from", arraysRead},
	{"StrMapCase", "rt.str.mapCase", "Runtime", roleCall, "(String, upper) -> String with its ASCII letters in that case", arraysRead},
	{"StrCodePointAt", "rt.str.codePointAt", "Runtime", roleCall, "(String, byte position) -> the code point that starts there", arraysRead},
	{"StrCodePointNext", "rt.str.codePointNext", "Runtime", roleCall, "(String, byte position) -> the byte position of the next code point, plus 1, or 0 at the last", arraysRead},
	{"StrCodePointCount", "rt.str.codePointCount", "Runtime", roleCall, "(String) -> count of its code points", arraysRead},
	{"StrUtf16Unit", "rt.str.utf16Unit", "Runtime", roleCall, "(String, state) -> the UTF-16 code unit at a state: twice the byte position of a code point, plus 1 at the second unit of a pair", arraysRead},
	{"StrUtf16Next", "rt.str.utf16Next", "Runtime", roleCall, "(String, state) -> the state of the next code unit, plus 1, or 0 at the last", arraysRead},
	{"StrUtf16Count", "rt.str.utf16Count", "Runtime", roleCall, "(String) -> count of its UTF-16 code units", arraysRead},
	{"PanicIndex", "rt.panicIndex", "Arrays", roleInternal, "panics with an index out of range", arraysChange},
	{"Heap", "g.heap", "Runtime", roleGlobal, "the process heap", arraysChange},
	{"Stdout", "g.stdout", "Runtime", roleGlobal, "the handle of standard output", arraysChange},
	{"Stderr", "g.stderr", "Runtime", roleGlobal, "the handle of standard error", arraysChange},
	{"ReportBoundsTests", "rt.reportBoundsTests", "Source", roleInternal, "(exit code, count) -> exit code: what main's green thread of a build given --count-bounds-tests calls after main with the word of g.boundsTests, which writes the count to standard error", arraysChange},
	{"BoundsTestsAtExit", "rt.boundsTestsAtExit", "Source", roleInternal, "(exit code) -> exit code: what Process.exit calls before it ends the process, which does nothing; a build given --count-bounds-tests settles it as the stub's rt.reportBoundsAtExit, which writes the count of g.boundsTests as rt.reportBoundsTests does", arraysChange},
	{"CheckLeaks", "rt.checkLeaks", "Source", roleInternal, "(exit code) -> exit code: what the entry of an executable built to count its allocations calls after main, which exits with a leak report when a box is still live", arraysChange},
	{"TlsSlot", "g.tlsSlot", "Runtime", roleGlobal, "the thread-local slot that each thread keeps its context in, which on Windows the entry takes with TlsAlloc and a thread sets with TlsSetValue, and on Linux is the main thread's word that fs points at", arraysChange},
	{"TlsOffset", "g.tlsOffset", "Runtime", roleGlobal, "where the thread-local slot is in a thread's TEB, which a read of the thread's context loads at", arraysChange},
	{"MainContext", "g.mainContext", "Runtime", roleGlobal, "the context of the main thread, which the entry stores in the thread-local slot", arraysChange},
	{"ProcessStart", "g.processStart", "Runtime", roleGlobal, "the stack pointer a Linux process starts with, at the argument count, then the arguments and the environment, which the entry keeps", arraysChange},
	{"BoundsTests", "g.boundsTests", "Runtime", roleGlobal, "the word a build given --count-bounds-tests adds one to at each bounds test it runs, which the stub defines only in such a build and passes to rt.reportBoundsTests", arraysChange},
	{"CpuFeatures", "g.cpuFeatures", "Runtime", roleGlobal, "the word the runtime keeps what it found of the processor's features in, which the entry's rt.cpuAtStart stores before main runs (__Raw.cpuFeaturesAddress)", arraysChange},
	{"ThreadStart", "rt.threadStart", "Runtime", roleInternal, "(context) by Win64: the start of a thread the runtime makes, which keeps stack for the fault handler, stores the context in the thread-local slot and calls workerMain", arraysChange},
	{"StackSwitch", "rt.stackSwitch", "Runtime", roleInternal, "(pair) -> the record it left: saves the registers of the running stack into the switch record at the pair's first word and goes on the stack of the record at its second, by the internal convention (README, \"Green threads\")", arraysChange},
	{"CopyBytes", "rt.copyBytes", "Runtime", roleInternal, "(source, target, count) by the internal convention: copies count bytes, count above 0, between places that do not overlap, with the copy routines' copy (__Raw.copyBytes)", arraysChange},
	{"StackWipe", "rt.stackWipe", "Runtime", roleInternal, "(bytes, floor): zeroes the vector registers the internal convention lets a call change, then the bytes below the caller's stack pointer down to the higher of floor and that pointer less bytes, from the top down", arraysChange},
	{"VectorRegistersStore", "rt.vectorRegistersStore", "Runtime", roleInternal, "(at) -> count: stores the vector registers the internal convention lets a call change at the address, sixteen bytes each in the order of their numbers", arraysChange},
	{"GreenStart", "rt.greenStart", "Runtime", roleInternal, "the code a green thread's stack starts at, which a switch onto a stack that has not run returns to: it calls the code in r12 with the word in rbx", arraysChange},
	{"AsyncPreempt", "rt.asyncPreempt", "Runtime", roleInternal, "the code the monitor makes a green thread it stops return into, at the address it stopped at: it saves every register and the flags, calls the code at contextPreemptCodeOffset of the thread's context with the context, and gives them back", arraysChange},
	{"PreemptHandler", "rt.preemptHandler", "Runtime", roleInternal, "(signal, siginfo, context) by System V: the handler of the Linux preemption signal, which calls the code at contextSignalCodeOffset of the thread's context with the signal's context", arraysChange},
	{"Sigreturn", "rt.sigreturn", "Runtime", roleInternal, "the restorer that a Linux signal's handler returns through, which calls rt_sigreturn", arraysChange},
	{"PreemptibleCode", "g.preemptibleCode", "Linker", roleGlobal, "the table of the code that the monitor may stop a green thread in: how many ranges, then each range's start and end as how far below the table they are, in the order of the code (README, \"Green threads\")", arraysChange},
	{"SchedDrain", "rt.schedDrain", "Source", roleInternal, "(exit code) -> exit code: what the entry calls after main, which runs behaviours until none is left", arraysChange},
	{"WorkerMain", "rt.workerMain", "Source", roleInternal, "(context): what a thread the runtime makes runs", arraysChange},
	{"EnterBlocking", "rt.enterBlocking", "Source", roleInternal, "(): the start of a blocking call's bracket, which the monitor may take the processor from meanwhile; the link puts a routine that does nothing in its place in a program without the scheduler", arraysChange},
	{"ExitBlocking", "rt.exitBlocking", "Source", roleInternal, "(): the end of a blocking call's bracket, which may wait for a processor; the link puts a routine that does nothing in its place in a program without the scheduler", arraysChange},
	{"ExitClaim", "rt.exitClaim", "Source", roleInternal, "(context): what a thread that ends the process takes first, so that the monitor stops no thread again; the link puts a routine that does nothing in its place in a program without the scheduler", arraysChange},
	{"ServiceAcquire", "rt.service.acquire", "Source", roleInternal, "(behaviour record): what a message's when calls with the record it made, which queues the behaviour on its service and makes it runnable once it holds it", arraysChange},
	{"BehaviourRelease", "rt.behaviour.release", "Source", roleInternal, "(behaviour record, finish) -> kept: what a behaviour's thunk calls after its body, which hands each cown to the behaviour queued after it, or gives 1 and keeps them while the behaviour is muted, the thunk's finish to run once it is unmuted", arraysChange},
	{"ServicePostedTake", "rt.service.postedTake", "Source", roleInternal, "(handle, bytes) -> record: the zeroed room of a posted message's record to the service, the record of the service's last delivery that has finished where it kept one of the size, and else a new box", arraysChange},
	{"ServiceRecord", "rt.service.record", "Source", roleCall, "(handle) -> record: the service table's record of a handle, found by its index whatever its generation: what a when on a service names as its cown, and what a handle's copy and drop step the count of", arraysChange},
	{"ServicePostedPark", "rt.service.postedPark", "Source", roleInternal, "(record, bytes): what the thunk of a posted message's behaviour calls in place of the free of its record, before it drops the record's hold on the service: the service keeps the record for its next post, or the record is freed where it keeps one already", arraysChange},
	{"BehaviourResumed", "rt.behaviour.resumed", "Source", roleInternal, "(behaviour record): what the finish of a behaviour's thunk calls once the behaviour is unmuted, which hands each cown it kept to the behaviour queued after it", arraysChange},
	{"PinUnheld", "rt.pinUnheld", "Source", roleInternal, "(): the fatal error of an unpin by a thread that holds no pin, which the single-thread form of rt.unpin jumps to", arraysChange},
	{"MainRun", "rt.mainRun", "Source", roleInternal, "(code) -> exit code: what the entry calls in place of main, with the address of rt.mainGreen: main runs as a green thread, and the process ends when it returns", arraysChange},
	{"MainRunCounted", "rt.mainRunCounted", "Source", roleInternal, "(code) -> exit code: rt.mainRun in an executable that counts its allocations, which comes back once main has returned and nothing new starts, for the entry to count the boxes left", arraysChange},
	{"MainGreen", "rt.mainGreen", "Runtime", roleInternal, "(green thread) -> exit code: the stub's code that main's green thread runs, which calls main, or each test of an executable of tests", arraysChange},
	{"AsyncNew", "rt.async.new", "Source", roleInternal, "(thunk) -> coroutine: what an async call makes, a green thread of the caller's strand that runs the thunk of the function it starts, before its arguments are written", arraysChange},
	{"AsyncStart", "rt.async.start", "Source", roleInternal, "(coroutine): what an async call calls once it has written the coroutine's arguments, which queues it to run in its strand", arraysChange},
	{"AsyncAwait", "rt.async.await", "Source", roleCall, "(promise) -> value: await of a promise whose function throws nothing, which waits for the coroutine, gives what its function returned and frees it", arraysChange},
	{"AsyncWait", "rt.async.wait", "Source", roleCall, "(promise): the wait of an await of a promise whose function throws", arraysChange},
	{"AsyncError", "rt.async.error", "Source", roleCall, "(promise) -> error: what the function of a coroutine that rt.async.wait waited for failed with, 0 when it returned", arraysChange},
	{"AsyncTake", "rt.async.take", "Source", roleCall, "(promise) -> value: what the function of a coroutine that rt.async.wait waited for returned, which frees the coroutine", arraysChange},
	{"AsyncCancel", "rt.async.cancel", "Source", roleCall, "(promise): marks the coroutine of a promise cancelled, which ends the sleep it is in at once, before the cancel awaits it", arraysChange},
	{"AsyncAwaitAny", "rt.async.awaitAny", "Source", roleCall, "(array) -> index: waits until a promise of an array of them has finished, a slot that holds none skipped, and gives the index of the first that has", arraysChange},
	{"AsyncComplete", "rt.async.complete", "Source", roleCall, "(promise) -> bool: whether the coroutine or the reply of a promise has finished", arraysChange},
	{"AsyncHandle", "rt.async.handle", "Source", roleCall, "(promise) -> Count: the promise's green thread, its own word, never 0, which a library-tier read of `.inner` gives", arraysRead},
	{"ForceSegfault", "rt.forceSegfault", "Source", roleCall, "(): a store through address 0, maxon's deliberate fault, which the fault handler reports and ends the process with", arraysRead},
	{"Sleep", "rt.sleep", "Source", roleCall, "(milliseconds): parks the running green thread for at least that long", arraysChange},
	{"Yield", "rt.yield", "Source", roleCall, "(): lets the members of the strand that wait, else the runnable green threads, run first", arraysChange},
	{"ParallelRun", "rt.parallelRun", "Source", roleCall, "(chunk code, environment, count, drop code, part area) -> 0 or the error's word of the lowest index that failed: a parallel loop's fork-join, which runs the chunk code over the indices below the count, in the caller's part area alone where one chunk is all there is", arraysChange},
	{"ParallelRunCapped", "rt.parallelRunCapped", "Source", roleCall, "(chunk code, environment, count, drop code, part area, cap) -> rt.parallelRun with at most cap of the loop's parts running at once, the caller's among them", arraysChange},
	{"SchedPin", "rt.pin", "Source", roleCall, "() -> bool: pins the running green thread to its thread, Go's LockOSThread, one level deeper", arraysChange},
	{"SchedPinToken", "rt.pinToken", "Source", roleCall, "() -> token: rt.pin giving the token of the green thread that took the pin, 0 where there is no machine to pin to", arraysChange},
	{"SchedUnpin", "rt.unpin", "Source", roleCall, "(): undoes one pin of the running green thread, Go's UnlockOSThread", arraysChange},
	{"SchedUnpinToken", "rt.unpinToken", "Source", roleCall, "(token): undoes one pin of the green thread that a token of rt.pin names, which must be the running one", arraysChange},
	{"SchedPinDepth", "rt.pinDepth", "Source", roleCall, "() -> Count: how many pins the running green thread holds", arraysChange},
	{"SchedCurrentMachine", "rt.currentMachine", "Source", roleCall, "() -> Count: the number of the thread running the green thread, from 1", arraysChange},
	{"SchedCounter", "rt.schedCounter", "Source", roleCall, "(which) -> Count: the scheduler's count that a schedCounter code names (Scheduler.counters()), which a program that asks runs the scheduler for", arraysChange},
	{"SchedQuiesce", "rt.quiesce", "Source", roleCall, "() -> Count: parks the running green thread until every other processor is idle with nothing pending, and gives how many green threads and behaviours are left live (Scheduler.quiesce())", arraysChange},
	{"HashSeed", "rt.hash.seed", "Source", roleCall, "() -> the fold of no bytes under the process's secret, which the first hash of the process draws or reads from MAXON_HASH_SEED", arraysChange},
	{"HashSeedDraw", "rt.hash.draw", "Source", roleCall, "() -> a fresh secret from the system, or the next of the sequence a pinned process draws", arraysChange},
	{"HeapThreadAllocs", "rt.heap.threadAllocs", "Source", roleCall, "() -> how many boxes the running thread allocated", arraysChange},
	{"HeapThreadFrees", "rt.heap.threadFrees", "Source", roleCall, "() -> how many boxes the running thread freed", arraysChange},
	{"HeapThreadBytes", "rt.heap.threadBytes", "Source", roleCall, "() -> how many bytes the boxes the running thread allocated asked for", arraysChange},
	{"HeapProcessAllocs", "rt.heap.processAllocs", "Source", roleCall, "() -> how many boxes every thread allocated", arraysChange},
	{"HeapProcessFrees", "rt.heap.processFrees", "Source", roleCall, "() -> how many boxes every thread freed", arraysChange},
	{"HeapProcessLive", "rt.heap.processLive", "Source", roleCall, "() -> how many boxes every thread allocated less those freed", arraysChange},
	{"HeapProcessBytes", "rt.heap.processBytes", "Source", roleCall, "() -> how many bytes the boxes every thread allocated asked for", arraysChange},
	{"HeapScavenge", "rt.heap.scavenge", "Source", roleCall, "() -> the bytes a release pass of the page heap gave back to the system", arraysChange},
	{"RandomFill", "rt.random.fill", "Source", roleCall, "(ByteArray) -> 0: overwrites every byte of the array with the system's entropy", arraysChange},
	{"HashWord", "rt.hash.word", "Source", roleCall, "(word, seed) -> the fold of the word's 8 bytes under the seed", arraysRead},
	{"HashBytes", "rt.hash.bytes", "Source", roleCall, "(ByteArray, at, count, seed) -> the fold of the count bytes from at under the seed; a span past the end panics", arraysRead},
	{"HashWords", "rt.hash.words", "Source", roleCall, "(Array of words, seed) -> the fold of the bytes of all the array's words, each least significant first, under the seed", arraysRead},
	{"HashWidenedBytes", "rt.hash.widenedBytes", "Source", roleCall, "(ByteArray, seed) -> the fold of the array's bytes each widened to a word, least significant byte first, under the seed: the hash of the array of words that holds the same values", arraysRead},
	{"HashStringBytes", "rt.hash.string", "Source", roleCall, "(String, at, count, seed) -> the fold of the count bytes of the string from at under the seed; a span past the end panics", arraysRead},
	{"CpuHasAes", "rt.aes.cpuHas", "Source", roleCall, "() -> bool: whether the processor has the AES instructions and the carry-less product, which the process's start probed", arraysChange},
	{"AesExpandKey", "rt.aes.expandKey", "Source", roleCall, "(schedule ByteArray, key ByteArray): the encryption and then the decryption round keys of a 16-, 24- or 32-byte key", arraysChange},
	{"AesEncryptBlock", "rt.aes.encryptBlock", "Source", roleCall, "(output ByteArray, at, schedule, input ByteArray, at): one block encrypted", arraysChange},
	{"AesDecryptBlock", "rt.aes.decryptBlock", "Source", roleCall, "(output ByteArray, at, schedule, input ByteArray, at): one block decrypted", arraysChange},
	{"AesCtrXor", "rt.aes.ctrXor", "Source", roleCall, "(buffer ByteArray, at, schedule, counter block, counter offset, blocks): a group of counter-mode blocks XORed in place", arraysChange},
	{"AesGcmInitSpans", "rt.aes.gcmInitSpans", "Source", roleCall, "(key block ByteArray, schedule span): the powers of the hash subkey and the round keys", arraysWrite},
	{"AesGcmSealSpans", "rt.aes.gcmSealSpans", "Source", roleCall, "(output ByteArray, at, key block, nonce span, additional data span, plain text span): the cipher text and its tag", arraysChange},
	{"AesGcmOpenSpans", "rt.aes.gcmOpenSpans", "Source", roleCall, "(output ByteArray, at, key block, nonce span, additional data span, sealed span) -> bool: the plain text, and whether the tag is right", arraysChange},
	{"AesGcmSealRangeSpans", "rt.aes.gcmSealRangeSpans", "Source", roleCall, "(buffer ByteArray, from, until, key block, nonce span, additional data span): the bytes from from to until sealed in place, the tag written from until", arraysWrite},
	{"AesGcmOpenRangeSpans", "rt.aes.gcmOpenRangeSpans", "Source", roleCall, "(buffer ByteArray, from, until, key block, nonce span, additional data span) -> bool: whether the tag is right, and only then the cipher text opened in place", arraysWrite},
	{"CpuHasSha", "rt.sha.cpuHas", "Source", roleCall, "() -> bool: whether the processor has the SHA-256 instructions, which the process's start probed", arraysChange},
	{"CpuHasSha256", "rt.sha.cpuHas256", "Source", roleCall, "() -> bool: whether the processor has the SHA-256 instructions, which the process's start probed", arraysChange},
	{"Sha256Blocks", "rt.sha.blocks256", "Source", roleCall, "(state ByteArray, data ByteArray, at, blocks): the blocks of the data from at compressed into the state", arraysWrite},
	{"CpuHasSha512", "rt.sha.cpuHas512", "Source", roleCall, "() -> bool: whether the processor has the SHA-512 instructions, which the process's start probed", arraysChange},
	{"Sha512Blocks", "rt.sha.blocks512", "Source", roleCall, "(state ByteArray, data ByteArray, at, blocks): the 128-byte blocks of the data from at compressed into the 64-byte state", arraysWrite},
	{"CpuHasSha1", "rt.sha.cpuHas1", "Source", roleCall, "() -> bool: whether the processor has the SHA-1 instructions, which the process's start probed", arraysChange},
	{"Sha1Blocks", "rt.sha.blocks1", "Source", roleCall, "(state ByteArray, data ByteArray, at, blocks): the 64-byte blocks of the data from at compressed into the 20-byte state", arraysWrite},
	{"CpuHasChaCha", "rt.chacha.cpuHas", "Source", roleCall, "() -> bool: whether the processor has the vector instructions of the ChaCha20 routine, which the process's start probed", arraysChange},
	{"CpuHasAvx2", "rt.aes.cpuHasAvx2", "Source", roleCall, "() -> bool: whether the processor and the operating system run AVX2, BMI1 and BMI2, which the process's start probed; false on arm64", arraysChange},
	{"ChaCha20XorSpans", "rt.chacha.xorSpans", "Source", roleCall, "(output ByteArray, at, key span, nonce span, counter, data span): the data XORed with the key stream, written from at", arraysWrite},
	{"SystemRootsStatus", "rt.trust.rootsStatus", "Source", roleCall, "() -> status: the system roots' load's status, rootsUnloaded until a load", arraysChange},
	{"SystemRootsLoad", "rt.trust.rootsLoad", "Source", roleCall, "(der ByteArray, failure) -> status: the roots of the chain of DER, each an 8-byte length and its DER, indexed and kept once for the process, or the failure where none is; the status of whichever load was kept", arraysChange},
	{"SystemRootsFind", "rt.trust.rootsFind", "Source", roleCall, "(output ByteArray, subject ByteArray) -> count: the DER of every root whose raw subject is the bytes, each an 8-byte length and its DER, appended to the output", arraysChange},
	{"PlatformVerifyChain", "rt.trust.verifyChain", "Source", roleCall, "(output ByteArray, chain ByteArray, host ByteArray, at) -> status: the platform's verification of the chain, each certificate an 8-byte length and its DER, the leaf first, for the host (none when empty) at the Unix time at (the clock when 0), the chain it built written to the output the same way; 0 trusted, the platform's code negated otherwise, trustCannotAsk where it cannot be asked", arraysChange},
	{"ChaCha20XorRangeSpans", "rt.chacha.xorRangeSpans", "Source", roleCall, "(buffer ByteArray, from, until, key span, nonce span, counter): the bytes from from to until XORed in place with the key stream", arraysWrite},
	{"BytesReadWord", "rt.bytes.readWord", "Source", roleCall, "(ByteArray, at, width, bigEndian, error) -> the width bytes from at as a word, the first the most significant where bigEndian; past the end sets the error to indexOutOfBounds", arraysRead},
	{"BytesAppendWord", "rt.bytes.appendWord", "Source", roleCall, "(ByteArray, word, width, bigEndian): appends the word's low width bytes, the most significant first where bigEndian", arraysChange},
	{"BytesWriteWord", "rt.bytes.writeWord", "Source", roleCall, "(ByteArray, at, word, width): writes the word's low width bytes over those from at on, the least significant first, which the caller checked are inside the array", arraysWrite},
	{"ServiceNew", "rt.service.new", "Source", roleCall, "(state) -> handle: a service, a cown that holds its state and its mailbox's gate, whose state the factory's behaviour stores when it is 0", arraysChange},
	{"ServiceReserve", "rt.service.reserve", "Source", roleCall, "(handle) -> the service's record, or the SendError case plus 1, below the least record (sendRecordFloor): takes a place in the service's mailbox for a message, unless the service is shut down, and slows the sender when the service is behind", arraysChange},
	{"ServiceStart", "rt.service.start", "Source", roleCall, "(state address): what the behaviour of a message calls as it starts, which gives its place in the mailbox back and makes the service the one its green thread runs a message of", arraysChange},
	{"ServiceShutdown", "rt.service.shutdown", "Source", roleCall, "(handle) -> bool: closes the service's mailbox, so every later send fails with serviceStopped; the messages queued still run. True where this call closed it, with a place in the gate for the behaviour that ends the state, which the compiled code then queues", arraysChange},
	{"ServiceStopNow", "rt.service.stopNow", "Source", roleCall, "(handle) -> bool: closes the service's mailbox and ends it at once: the messages queued are not handled, the awaits of their replies fail with serviceStopped, and the senders it slows are let go; true where this call closed it, as rt.service.shutdown", arraysChange},
	{"ServiceStopSelf", "rt.service.stopSelf", "Source", roleCall, "() -> bool: rt.service.shutdown of the service whose message runs, which self.stop() calls; false off a message", arraysChange},
	{"ServiceStopNowSelf", "rt.service.stopNowSelf", "Source", roleCall, "() -> bool: rt.service.stopNow of the service whose message runs, which self.stopNow() calls; false off a message", arraysChange},
	{"ServiceSelfHandle", "rt.service.selfHandle", "Source", roleCall, "() -> handle: the handle of the service whose message runs, which self.handle gives; off a message it panics, which the checker refuses (E3953)", arraysChange},
	{"ServicePostedCancel", "rt.service.postedCancel", "Source", roleCall, "(record): queues the record of a posted message that no registration took as cancelled, so its thunk drops what it holds", arraysChange},
	{"TimerNew", "rt.timer.new", "Source", roleCall, "(ms, period, record) -> timer: a timer armed to queue a posted message's record on its service in ms milliseconds, at most about 146 years; period is 0 for one fire, or a Ticker's period in milliseconds", arraysChange},
	{"TimerRearm", "rt.timer.rearm", "Source", roleCall, "(timer, ms, period, record): arms the timer anew with a posted message's record, in any state; the record it was armed with, and one whose fire is queued and has not started, are dropped", arraysChange},
	{"TimerNext", "rt.timer.next", "Source", roleCall, "(timer, record): arms a periodic timer with a posted message's record for its next tick on its grid, the first of its last tick plus a whole number of periods that is past now, unless it holds a record, armed or fired and queued, which it keeps, and this record is dropped", arraysChange},
	{"TimerReset", "rt.timer.reset", "Source", roleCall, "(timer, ms) -> whether the armed timer's fire moved to ms milliseconds from now: false where it is spent, and a fire queued and not started is then dropped", arraysChange},
	{"TimerCancel", "rt.timer.cancel", "Source", roleCall, "(timer): the end of the timer's handle: its armed record and a fire queued and not started are dropped, and the timer is freed once no record names it", arraysChange},
	{"ServiceNotifyStopped", "rt.service.notifyStopped", "Source", roleCall, "(handle, record): registers a posted message's record, which the service's end queues on the service it names, as rt.service.stopped registers a watch", arraysChange},
	{"ServicePostedHold", "rt.service.postedHold", "Source", roleCall, "(record, handle) -> record: gives the record of a posted message, which the compiled code made with no acquire, its hold on the handle's service, or on the table's ended record where that service has ended", arraysChange},
	{"ServicePostedStart", "rt.service.postedStart", "Source", roleCall, "(state address, horizon) -> 0 to run the message, 1 to drop what it holds: what the behaviour of a posted message calls as it starts, in place of rt.service.start, which takes no place in the gate; horizon is the shedding horizon's word plus 1, or 0", arraysChange},
	{"ServiceStopped", "rt.service.stopped", "Source", roleCall, "(handle) -> promise: a watch of the service's end, which its completion gives: its last behaviour has run and every service it ended as their owner has completed; at once for a stale handle", arraysChange},
	{"ServiceFreed", "rt.service.freed", "Source", roleCall, "(record): what the drop routine of a service's handle type, which a behaviour's thunk calls with the record's last hold, calls before it ends the state: it frees the record's words and gives the record back to the table once the service has completed", arraysChange},
	{"ServiceAdopt", "rt.service.adopt", "Source", roleCall, "(handle): what an owner's shutdown and stopNow and a one-shot call first: the service whose message, factory or finish runs, if any, waits for the owner's service to complete before it completes itself", arraysChange},
	{"ServiceStopStart", "rt.service.stopStart", "Source", roleCall, "(state address) -> 0 to run the message, 1 where its service was stopped at once: rt.service.start of a message of a type that implements StopsNow", arraysChange},
	{"ServiceMostQueued", "rt.service.mostQueued", "Source", roleCall, "(handle) -> count: the most messages a slowed send to the service found queued with its own", arraysChange},
	{"ServiceNewPending", "rt.service.newPending", "Source", roleCall, "(state, words) -> handle: rt.service.new of a service whose type has message kinds of a CoalescingPolicy, with a pending word for each after the service's own", arraysChange},
	{"ServiceTryReserve", "rt.service.tryReserve", "Source", roleCall, "(handle) -> 0, the SendError case plus 1, or 3 for behind: the send of a kind with a policy, which takes a place as rt.service.reserve does only while the service is not behind, and else takes none, so the policy is asked", arraysChange},
	{"ServiceQueued", "rt.service.queued", "Source", roleCall, "(handle) -> count: the messages the service holds, which a policy's Arrival is given", arraysChange},
	{"ServiceTurn", "rt.service.turn", "Source", roleCall, "() -> count: the runtime's turn, a policy's turnSize", arraysChange},
	{"ServicePutPending", "rt.service.putPending", "Source", roleCall, "(handle, slot, box) -> the box the sender drops: the one the pending word of the slot held, which the box replaced, or the box itself where the service is shut down; 0 where the word was empty and now holds the box, with a place taken for the behaviour the sender queues, which never slows it", arraysChange},
	{"ServicePendingHeld", "rt.service.pendingHeld", "Source", roleCall, "(handle, slot) -> bool: whether the pending word of the slot holds a message, which a message of its kind then replaces, behind or not", arraysChange},
	{"ServiceTakePending", "rt.service.takePending", "Source", roleCall, "(state address, slot) -> the box the pending word of the slot held, leaving 0: what the behaviour of a pending message runs", arraysChange},
	{"ServiceUnderLoad", "rt.service.underLoad", "Source", roleCall, "() -> bool: whether the service whose message runs is behind; false off a message", arraysChange},
	{"ServiceShedStart", "rt.service.shedStart", "Source", roleCall, "(state address, horizon slot) -> 0 to run the message, 1 where it is shed, 2 where the policies' shed is due first, 3 where its service was stopped at once: rt.service.start of a message of a type with shedding kinds", arraysChange},
	{"ServiceShedMarked", "rt.service.shedMarked", "Source", roleCall, "(state address) -> bool: whether the message that starts is shed, once the policies' shed has run", arraysChange},
	{"ServiceViewOpen", "rt.service.viewOpen", "Source", roleCall, "(state address, horizon slot, policy) -> view: the queued messages of the kinds of a shedding policy, from the one that starts up to the newest its first view saw", arraysChange},
	{"ServiceViewCount", "rt.service.viewCount", "Source", roleCall, "(view) -> count: the messages of a view", arraysChange},
	{"ServiceViewClose", "rt.service.viewClose", "Source", roleCall, "(view): gives up the messages a view lent once its policy's shed has run, before the view's array is dropped", arraysChange},
	{"ServiceViewMessages", "rt.service.viewMessages", "Source", roleCall, "(view) -> array: the messages of a view, each a value of its service's message union lent where it waits in the queue", arraysChange},
	{"ServiceViewMark", "rt.service.viewMark", "Source", roleCall, "(view, index, shed bool): marks a message of a view shed, or kept", arraysChange},
	{"ServiceViewMarked", "rt.service.viewMarked", "Source", roleCall, "(view, index) -> bool: whether a message of a view is marked shed", arraysChange},
	{"ReplyNew", "rt.reply.new", "Source", roleCall, "() -> promise: the cell a message's reply comes back in, which an await of a promise waits for as it waits for a coroutine", arraysChange},
	{"ReplyGive", "rt.reply.give", "Source", roleCall, "(promise, value, error): what the behaviour of a message calls with what its handler returned and failed with, which readies the green thread that awaits the reply", arraysChange},
	{"ServiceStateHeld", "rt.service.stateHeld", "Source", roleCall, "(state address) -> bool: whether a service still holds its state, which the behaviour a stop queues drops where it can hold a Reply", arraysChange},
	{"ServiceCurrent", "rt.service.current", "Source", roleCall, "() -> handle: the service whose message runs, on which its stop queues the behaviour that drops its state", arraysChange},
	{"ServiceBehaviourStart", "rt.service.behaviourStart", "Source", roleCall, "(state address): what a behaviour of the service that is no message calls as it starts, its factory's and the one a stop queues to drop the state, which makes the service the one its green thread runs a message of, as rt.service.start does, with no place in the mailbox to give back, so that its release is the service's as a message's is", arraysChange},
	{"ServiceStateEnds", "rt.service.stateEnds", "Source", roleCall, "(state address) -> bool: whether the behaviour that runs is the last of a service whose state can hold a Reply, which drops the state then: the service is closed, no message its gate counts is still to start, and it holds its state", arraysChange},
	{"ReplyDefer", "rt.reply.defer", "Source", roleCall, "(promise) -> reply: the Reply of a message whose handler deferred its reply, of its cell, or 0 where the sender dropped the reply", arraysChange},
	{"ReplyHeld", "rt.reply.held", "Source", roleCall, "(reply) -> bool: whether a Reply holds the cell of a reply its sender awaits, which it does unless the sender dropped the reply", arraysChange},
	{"ReplyAnswer", "rt.reply.answer", "Source", roleCall, "(reply, value): gives a deferred reply that a sender awaits its value, which readies the green thread that awaits it", arraysChange},
	{"ReplyDrop", "rt.reply.drop", "Source", roleCall, "(reply): the drop of a deferred reply that no answer took, which fails its sender's await with ReplyStopped.serviceStopped", arraysChange},
	{"ReplyDropString", "rt.reply.dropString", "Source", roleCall, "(reply): rt.reply.drop of a Reply with String, whose failed value is a box of the empty String, which the await of a String takes its words out of as it does a value's", arraysChange},
	{"ServiceEnding", "rt.service.ending", "Source", roleCall, "(handle): gives a service whose state type implements Ends the code of its finish, the instruction's Routine, whose address the backend passes as a second word, which ends the state in place of its drop where the last owner of the service lets go of it with the state still in it", arraysChange},

	{"ArrayNew", "rt.array.new", "Arrays", roleCall, "() -> Array", arraysRead},
	{"ArrayNewWith", "rt.array.newWith", "Arrays", roleCall, "(count, elementBytes) -> Array: an empty array with room for count elements of elementBytes each, its box and its buffer one allocation where the elements take at most arrayInlineBytes", arraysRead},
	{"ArrayLen", "rt.array.len", "Arrays", roleCall, "(array) -> count", arraysRead},
	{"ArrayElem", "rt.array.elem", "Arrays", roleCall, "(array, index) -> address of the element", arraysRead},
	{"ArrayInsert", "rt.array.insert", "Arrays", roleCall, "(array, index, element): moves it in at index, which may be the length", arraysChange},
	{"ArrayRemove", "rt.array.remove", "Arrays", roleCall, "(array, index) -> element: moves it out", arraysChange},
	{"ArrayPop", "rt.array.pop", "Arrays", roleCall, "(array of at least one element) -> element: moves the last out, with nothing after it to move", arraysChange},
	{"ArrayFill", "rt.array.fill", "Arrays", roleCall, "(array, count, word): appends count copies of a word that needs no copy of its own, a scalar or the 0 of an empty slot, as as many inserts at the end would", arraysChange},
	{"ArrayCapacity", "rt.array.capacity", "Arrays", roleCall, "(array or byte array) -> count: how many elements its buffer holds", arraysRead},
	{"BytesReserve", "rt.bytes.reserve", "Bytes", roleCall, "(ByteArray, count): makes the buffer hold count bytes, so as many inserts after it never grow it; the length and the bytes stay", arraysChange},
	{"ArrayReserve", "rt.array.reserve", "Arrays", roleCall, "(array, count): makes the buffer hold count elements, so as many inserts after it never grow it; the length and the elements stay", arraysChange},
	// An array of strings holds two words to an element, a String's, which the code moves in and out with stores and loads of
	// the addresses these give: the runtime moves only bytes.
	{"StrsElem", "rt.strs.elem", "Arrays", roleCall, "(array of strings, index) -> address of the element", arraysRead},
	{"StrsOpen", "rt.strs.open", "Arrays", roleCall, "(array of strings, index) -> address of a new empty element at index, which may be the length, after what follows moves up by one", arraysChange},
	{"StrsClose", "rt.strs.close", "Arrays", roleCall, "(array of strings, index): takes the element at index, which the code moved out, out of the buffer", arraysChange},
	{"StrsFill", "rt.strs.fill", "Arrays", roleCall, "(array of strings, count): appends count empty elements", arraysChange},
	{"StrsReserve", "rt.strs.reserve", "Arrays", roleCall, "(array of strings, count): makes the buffer hold count elements", arraysChange},
	{"RecsElem", "rt.recs.elem", "Arrays", roleCall, "(array of records held in place, index, bytes) -> address of the element, of bytes bytes", arraysRead},
	{"RecsOpen", "rt.recs.open", "Arrays", roleCall, "(array of records held in place, index, bytes) -> address of a new zeroed element at index, which may be the length, after what follows moves up by one", arraysChange},
	{"RecsClose", "rt.recs.close", "Arrays", roleCall, "(array of records held in place, index, bytes): takes the element at index, whose words the code copied out, out of the buffer", arraysChange},
	{"RecsReserve", "rt.recs.reserve", "Arrays", roleCall, "(array of records held in place, count, bytes): makes the buffer hold count elements", arraysChange},
	{"RecsFill", "rt.recs.fill", "Arrays", roleCall, "(array of records held in place, count, bytes): appends count zeroed elements of bytes bytes, making the room once and zeroing it in one pass, as as many rt.recs.open at the end would", arraysChange},
	{"RecsShrink", "rt.recs.shrink", "Arrays", roleCall, "(array of records held in place, length, bytes): sets the length to one that is not above it, keeping the buffer", arraysChange},
	{"ArrayShrink", "rt.array.shrink", "Arrays", roleCall, "(array or byte array, length): sets the length to one that is not above it, keeping the buffer; what was above it was moved out or needs no drop", arraysChange},
	{"ArrayAppendMoved", "rt.array.appendMoved", "Arrays", roleCall, "(array or byte array, other of the same type, bytes): moves every element of other in after the last by one copy of their bytes, bytes an element, and makes other's length 0, so that its drop frees its buffer and drops no element; other is never the array", arraysChange},
	{"ArrayAppendSpan", "rt.array.appendSpan", "Arrays", roleCall, "(array or byte array, other of the same type, start, count, bytes): appends the count elements of other from start, which the code checked lie in it, by copying their bytes, bytes an element: for an element whose copy is its bytes (ir.plainElementBytes); other may be the array", arraysChange},

	{"FrozenFreeze", "rt.frozen.freeze", "Shared", roleCall, "(value) -> frozen: moves the value into a new box with a count of 1; the backend stores a String's word after it", arraysChange},
	{"FrozenGet", "rt.frozen.get", "Shared", roleCall, "(frozen) -> what it holds, lent: an immutable borrow, valid while the frozen value is; the backend writes it in place, a load that leaves the count alone", arraysChange},
	{"Share", "rt.share", "Shared", roleCall, "(frozen or cown) -> the same box: another owner, with the count raised by 1 in one locked step", arraysChange},

	{"BytesNew", "rt.bytes.new", "Bytes", roleCall, "() -> ByteArray", arraysRead},
	{"BytesNewWith", "rt.bytes.newWith", "Bytes", roleCall, "(count) -> ByteArray: an empty byte array with room for count bytes, as rt.array.newWith with an element of a byte", arraysRead},
	{"BytesLen", "rt.bytes.len", "Bytes", roleCall, "(ByteArray) -> count", arraysRead},
	{"BytesGet", "rt.bytes.get", "Bytes", roleCall, "(ByteArray, index) -> byte", arraysRead},
	{"BytesElem", "rt.bytes.elem", "Bytes", roleCall, "(ByteArray, index) -> address of the byte, which a place of a byte-sized type lent by address is (ir.lentWidth)", arraysChange},
	{"BytesSet", "rt.bytes.set", "Bytes", roleCall, "(ByteArray, index, byte)", arraysWrite},
	{"BytesInsert", "rt.bytes.insert", "Bytes", roleCall, "(ByteArray, index, byte): at index, which may be the length", arraysChange},
	{"BytesRemove", "rt.bytes.remove", "Bytes", roleCall, "(ByteArray, index) -> byte", arraysChange},
	{"BytesAppend", "rt.bytes.append", "Bytes", roleCall, "(ByteArray, other ByteArray)", arraysChange},
	{"BytesAppendStr", "rt.bytes.appendStr", "Bytes", roleCall, "(ByteArray, text String)", arraysChange},
	{"BytesToStringSpan", "rt.bytes.toStringSpan", "Bytes", roleCall, "(span of a ByteArray: array, at, count) -> String", arraysChange},
	{"BytesFill", "rt.bytes.fill", "Bytes", roleCall, "(ByteArray, count, byte): appends count copies of a byte, making the room once and writing them in one pass, as as many inserts at the end would: what create(n), resize and filled of a byte array are", arraysChange},

	// An OS entry that can fail takes last the address of a word, its error, which it sets to the case plus 1 of the
	// error its operation throws when it fails and to 0 when it does not; what it returns on a failure is nothing to read.
	// A path is a String, which lowering takes out of a FilePath and makes one of, so no entry knows a record's layout.
	{"OsArgs", "rt.os.args", "Os", roleCall, "() -> Array with String", arraysChange},
	{"OsEnvironmentVariable", "rt.os.environmentVariable", "Os", roleCall, "(name String, error) -> String", arraysChange},
	{"OsExecutablePath", "rt.os.executablePath", "Os", roleCall, "(error) -> String: the full path of the running executable", arraysChange},
	{"OsCurrentPath", "rt.os.currentPath", "Os", roleCall, "() -> String: the working directory, panicking when Windows cannot give it", arraysChange},
	{"OsTemporaryPath", "rt.os.temporaryPath", "Os", roleCall, "(error) -> String: the directory of temporary files as Go's os.TempDir names it, which only Windows may fail to give", arraysChange},
	{"OsProcessId", "rt.os.processId", "Os", roleCall, "() -> Count: the id of the running process", arraysChange},
	{"OsSetExitCode", "rt.os.setExitCode", "Os", roleCall, "(code): the code the process ends with when main returns, in place of main's", arraysChange},
	{"OsExitAtOnce", "rt.os.exitAtOnce", "Os", roleCall, "(code): ends the process with the code at once, freeing nothing", arraysChange},
	{"OsCommandLineArg", "rt.os.commandLineArg", "Os", roleCall, "(index) -> ByteArray: the program's argument at the index, its own name first; empty past the last", arraysChange},
	{"OsEnvironmentEntry", "rt.os.environmentEntry", "Os", roleCall, "(index) -> ByteArray: the NAME=VALUE entry of the process's environment at the index, in the order the system reports them; empty past the last entry, and one NUL byte where the system handed over no environment", arraysChange},
	{"OsEnterBackgroundPriority", "rt.os.enterBackgroundPriority", "Os", roleCall, "() -> Count: puts the process at background priority (Windows' below-normal class, a POSIX nice of 10) and answers the priority the system reports afterwards", arraysChange},
	{"OsEndChildrenWithProcess", "rt.os.endChildrenWithProcess", "Os", roleCall, "() -> bool: puts the process in a job that ends every process in it when the process ends, on Windows, and says whether it took; false elsewhere", arraysChange},
	{"OsSetPriority", "rt.os.setPriority", "Os", roleCall, "(level) -> Count: sets the process's scheduling priority to a raw level of the host, a Windows priority class or a nice value (on Linux on every thread), and gives 0, 1 for a refusal for want of privilege, 2 for another refusal, or 3 where threads kept starting", arraysChange},
	{"OsPriority", "rt.os.priority", "Os", roleCall, "() -> Count: the process's scheduling priority as the host reports it, a Windows priority class or a nice value", arraysChange},
	{"OsProcessIsAlive", "rt.os.processIsAlive", "Os", roleCall, "(pid) -> bool: whether a process of the id is running, false once it has ended, reaped or not, and for an id no host hands out", arraysChange},
	{"OsProcessNamespace", "rt.os.processNamespace", "Os", roleCall, "() -> ByteArray: the name of the pid space the process belongs to (Linux's /proc/self/ns/pid link, macOS's kern.bootsessionuuid, Windows' MachineGuid), empty where the host cannot say", arraysChange},
	{"OsEndDescendants", "rt.os.endDescendants", "Os", roleCall, "(buffer ByteArray, capacity) -> Count: ends every live descendant of the process and writes `<pid> <name>` lines of them into the buffer, giving the bytes the whole report needs, or the word of -1 where the host could not list every descendant or one did not end", arraysChange},
	{"OsExecutablePathBytes", "rt.os.executablePathBytes", "Os", roleCall, "() -> ByteArray: the full path of the running executable, empty where the host cannot give it", arraysChange},
	{"PagesReserve", "rt.pages.reserve", "Os", roleCall, "(bytes) -> base: pages of their own, committed, or 0 where the system refuses", arraysChange},
	{"PagesRelease", "rt.pages.release", "Os", roleCall, "(base, bytes): gives the pages back to the system", arraysChange},
	{"PagesDrop", "rt.pages.drop", "Os", roleInternal, "(box): the drop of a __ManagedPages, which gives back the pages its box still holds (its first word, of the size its second holds); the drop routine frees the box after", arraysChange},
	{"HandleClose", "rt.handle.close", "Os", roleCall, "(handle): closes a handle of the sampler, nothing for 0", arraysChange},
	{"HandleDrop", "rt.handle.drop", "Os", roleInternal, "(box): the drop of a __ManagedHandle, which closes the handle its box still holds (its first word); the drop routine frees the box after", arraysChange},
	{"ProfileTimerCreate", "rt.profile.timerCreate", "Os", roleCall, "() -> handle: a high-resolution waitable timer of its own on Windows (CreateWaitableTimerExW), 0 where the system refuses one", arraysChange},
	{"ProfileReadWord", "rt.profile.readWord", "Os", roleCall, "(base, offset) -> word: the word at the address", arraysChange},
	{"ProfileWriteWord", "rt.profile.writeWord", "Os", roleCall, "(base, offset, value): writes the word at the address", arraysChange},
	{"OsProcessSignal", "rt.os.processSignal", "Os", roleCall, "(pid, signal) -> 1 where the system took the signal, else 0", arraysChange},
	{"ProfileMachSelfTask", "rt.profile.machSelfTask", "Os", roleCall, "maxon's __Builtins.profileMachSelfTask, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileMachTaskForPid", "rt.profile.machTaskForPid", "Os", roleCall, "maxon's __Builtins.profileMachTaskForPid, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileMachTaskThreads", "rt.profile.machTaskThreads", "Os", roleCall, "maxon's __Builtins.profileMachTaskThreads, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileMachThreadInfo", "rt.profile.machThreadInfo", "Os", roleCall, "maxon's __Builtins.profileMachThreadInfo, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileMachReadMemory", "rt.profile.machReadMemory", "Os", roleCall, "maxon's __Builtins.profileMachReadMemory, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileMachTaskInfo", "rt.profile.machTaskInfo", "Os", roleCall, "maxon's __Builtins.profileMachTaskInfo, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileMachReleasePort", "rt.profile.machReleasePort", "Os", roleCall, "maxon's __Builtins.profileMachReleasePort, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileMachReleaseMemory", "rt.profile.machReleaseMemory", "Os", roleCall, "maxon's __Builtins.profileMachReleaseMemory, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileMachSample", "rt.profile.machSample", "Os", roleCall, "maxon's __Builtins.profileMachSample, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileSleepMicros", "rt.profile.sleepMicros", "Os", roleCall, "maxon's __Builtins.profileSleepMicros, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileOpenTarget", "rt.profile.openTarget", "Os", roleCall, "maxon's __Builtins.profileOpenTarget, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileNextThread", "rt.profile.nextThread", "Os", roleCall, "maxon's __Builtins.profileNextThread, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileThreadId", "rt.profile.threadId", "Os", roleCall, "maxon's __Builtins.profileThreadId, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileThreadCycles", "rt.profile.threadCycles", "Os", roleCall, "maxon's __Builtins.profileThreadCycles, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileSample", "rt.profile.sample", "Os", roleCall, "maxon's __Builtins.profileSample, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileTimerWait", "rt.profile.timerWait", "Os", roleCall, "maxon's __Builtins.profileTimerWait, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileNowFileTime", "rt.profile.nowFileTime", "Os", roleCall, "maxon's __Builtins.profileNowFileTime, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileModuleSnapshot", "rt.profile.moduleSnapshot", "Os", roleCall, "maxon's __Builtins.profileModuleSnapshot, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileModuleFirst", "rt.profile.moduleFirst", "Os", roleCall, "maxon's __Builtins.profileModuleFirst, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileModuleNext", "rt.profile.moduleNext", "Os", roleCall, "maxon's __Builtins.profileModuleNext, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileQueryProcess", "rt.profile.queryProcess", "Os", roleCall, "maxon's __Builtins.profileQueryProcess, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileReadRemote", "rt.profile.readRemote", "Os", roleCall, "maxon's __Builtins.profileReadRemote, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileClose", "rt.profile.close", "Os", roleCall, "maxon's __Builtins.profileClose, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileSeizedOpen", "rt.profile.seizedOpen", "Os", roleCall, "maxon's __Builtins.profileSeizedOpen, over words (runtime/profile.maxon)", arraysChange},
	{"ProfileSeizedKill", "rt.profile.seizedKill", "Os", roleCall, "maxon's __Builtins.profileSeizedKill, over words (runtime/profile.maxon)", arraysChange},
	{"PortReadMemory", "rt.port.readMemory", "Os", roleCall, "the Win32 debug API's call of maxon's __Builtins.debugReadMemory, over words", arraysChange},
	{"PortWriteMemory", "rt.port.writeMemory", "Os", roleCall, "the Win32 debug API's call of maxon's __Builtins.debugWriteMemory, over words", arraysChange},
	{"PortReadContext", "rt.port.readContext", "Os", roleCall, "the Win32 debug API's call of maxon's __Builtins.debugReadContext, over words", arraysChange},
	{"PortWriteContext", "rt.port.writeContext", "Os", roleCall, "the Win32 debug API's call of maxon's __Builtins.debugWriteContext, over words", arraysChange},
	{"PortWaitEvent", "rt.port.waitEvent", "Os", roleCall, "the Win32 debug API's call of maxon's __Builtins.debugWaitEvent, over words", arraysChange},
	{"PortContinueEvent", "rt.port.continueEvent", "Os", roleCall, "the Win32 debug API's call of maxon's __Builtins.debugContinueEvent, over words", arraysChange},
	{"PortBreakProcess", "rt.port.breakProcess", "Os", roleCall, "the Win32 debug API's call of maxon's __Builtins.debugBreakProcess, over words", arraysChange},
	{"PortDetachProcess", "rt.port.detachProcess", "Os", roleCall, "the Win32 debug API's call of maxon's __Builtins.debugDetachProcess, over words", arraysChange},
	{"PortProtectRegion", "rt.port.protectRegion", "Os", roleCall, "the Win32 debug API's call of maxon's __Builtins.debugProtectRegion, over words", arraysChange},
	{"PortFlushCode", "rt.port.flushCode", "Os", roleCall, "the Win32 debug API's call of maxon's __Builtins.debugFlushCode, over words", arraysChange},
	{"PortCloseHandle", "rt.port.closeHandle", "Os", roleCall, "the Win32 debug API's call of maxon's __Builtins.debugCloseHandle, over words", arraysChange},
	{"PortSuspendThread", "rt.port.suspendThread", "Os", roleCall, "the Win32 debug API's call of maxon's __Builtins.debugSuspendThread, over words", arraysChange},
	{"PortResumeThread", "rt.port.resumeThread", "Os", roleCall, "the Win32 debug API's call of maxon's __Builtins.debugResumeThread, over words", arraysChange},
	{"TraceRequest", "rt.trace.request", "Os", roleCall, "Linux's call of maxon's __Builtins.debugTraceRequest, over words", arraysChange},
	{"TraceeRead", "rt.trace.read", "Os", roleCall, "Linux's call of maxon's __Builtins.debugTraceeRead, over words", arraysChange},
	{"TraceAwait", "rt.trace.await", "Os", roleCall, "Linux's call of maxon's __Builtins.debugAwaitTracee, over words", arraysChange},
	{"TraceThreadSignal", "rt.trace.threadSignal", "Os", roleCall, "Linux's call of maxon's __Builtins.debugThreadSignal, over words", arraysChange},
	{"ShmCreate", "rt.shm.create", "Os", roleCall, "(name cstring, bytes) -> handle: a section of the bytes published under the name (CreateFileMappingW; shm_open with O_CREAT|O_EXCL and ftruncate, or the file of /dev/shm on Linux), -1 where the name is published already, 0 where the system refuses", arraysChange},
	{"ShmAdopt", "rt.shm.adopt", "Os", roleCall, "(name cstring, bytes) -> handle: the section published under the name, opened where it holds the bytes (OpenFileMappingW and a trial view; shm_open and fstat), -2 where nothing is published there yet or a publisher has not sized it, 0 where it is smaller or the system refuses", arraysChange},
	{"ShmMap", "rt.shm.map", "Os", roleCall, "(handle, bytes) -> base: the bytes of the section mapped shared into the process, read and write (MapViewOfFile; mmap with MAP_SHARED), 0 for the handle 0 or where the system refuses", arraysChange},
	{"ShmReadWord", "rt.shm.readWord", "Os", roleCall, "(base, offset) -> word: the word at the base and the byte offset, unscaled, an acquire load", arraysChange},
	{"ShmWriteWord", "rt.shm.writeWord", "Os", roleCall, "(base, offset, value): writes the word at the base and the byte offset, unscaled, a release store", arraysChange},
	{"ShmCopyOut", "rt.shm.copyOut", "Os", roleCall, "(base, offset, count) -> ByteArray: a fresh byte array of the count bytes at the base and the byte offset", arraysChange},
	{"ShmClose", "rt.shm.close", "Os", roleCall, "(handle, base, bytes, name cstring): the publisher's teardown: the view unmapped (nothing for the base 0), the handle closed and the name withdrawn (shm_unlink, or the unlink of the file of /dev/shm; nothing on Windows, whose section goes with its last handle)", arraysChange},
	{"ShmRelease", "rt.shm.release", "Os", roleCall, "(handle, base, bytes): an adopter's teardown: the view unmapped (nothing for the base 0) and the handle closed, the name left to its publisher", arraysChange},
	{"DescendantsTrackedAlways", "rt.descendantsTrackedAlways", "Source", roleInternal, "() -> bool: true, whether the program tracks its descendants whatever its environment says, which the link puts rt.descendantsTrackedOnToken in place of where nothing reaches rt.os.endDescendants (self/backend/start.maxon)", arraysChange},
	{"DescendantsTrackedOnToken", "rt.descendantsTrackedOnToken", "Source", roleInternal, "() -> bool: false, the form of rt.descendantsTrackedAlways of a program that does not end its descendants, which tracks them only where a token of its environment asks", arraysChange},
	{"DescendantsAtStart", "rt.descendantsAtStart", "Source", roleInternal, "(): decides the tracking of the process's descendants before main runs, which the link puts rt.unbracketed in place of where nothing reaches rt.descendantTracking (self/backend/start.maxon)", arraysChange},
	{"DescendantTracking", "rt.descendantTracking", "Source", roleInternal, "(scheduler Count) -> Count: the tracking's record, or 0 where the process does not track its descendants: what a child's start and an end of the descendants read, whose reach links the decision at start", arraysChange},
	{"HashEnvironmentHonoured", "rt.hashEnvironmentHonoured", "Source", roleInternal, "() -> bool: true, whether the process reads MAXON_HASH_SEED and MAXON_HASH_TIER, which the link puts rt.hashEnvironmentIgnored in place of where the build was not given --hash-env (self/backend/start.maxon)", arraysChange},
	{"HashEnvironmentIgnored", "rt.hashEnvironmentIgnored", "Source", roleInternal, "() -> bool: false, the form of rt.hashEnvironmentHonoured of a program built without --hash-env, which reads neither variable", arraysChange},
	{"PreemptSlice", "rt.preemptSlice", "Source", roleInternal, "() -> nanoseconds: how long a green thread runs before the monitor stops it, which the lowering of a build given --fast-preemption calls rt.preemptSliceFast in place of", arraysChange},
	{"PreemptSliceFast", "rt.preemptSliceFast", "Source", roleInternal, "() -> nanoseconds: the form of rt.preemptSlice of a program built with --fast-preemption, a debugging aid that stops green threads a hundred times as often", arraysChange},
	{"HashAtStart", "rt.hashAtStart", "Source", roleInternal, "(): makes the process's hash state before main runs, so that a malformed MAXON_HASH_SEED or an unknown MAXON_HASH_TIER is refused at bring-up as maxon refuses it; the link makes it nothing (rt.unbracketed) where the build was not given --hash-env, or where the live code reaches no hash (rt.processHashState)", arraysChange},
	{"CpuAtStart", "rt.cpuAtStart", "Source", roleInternal, "(): probes the processor's features and stores them in the word every cpuHas reads (g.cpuFeatures), as the process starts, before main, the scheduler, a hash or a thread can read it; the entry's rt.runMain and rt.mainAlone call it first, on every target", arraysChange},
	{"ProcessHashState", "rt.processHashState", "Source", roleInternal, "() -> the address of the process's hash state, which its first call makes; the witness that a program hashes, which takes rt.hashAtStart in a build given --hash-env", arraysChange},
	{"OsClockNanos", "rt.os.clockNanos", "Os", roleCall, "() -> Count: the monotonic clock in nanoseconds, from QueryPerformanceCounter", arraysChange},
	{"OsClockMillis", "rt.os.clockMillis", "Os", roleCall, "() -> Count: the monotonic clock in whole milliseconds, which is OsClockNanos divided by a million", arraysChange},
	{"OsTickMillis", "rt.os.tickMillis", "Os", roleCall, "() -> Count: the milliseconds since the machine booted, from GetTickCount64 and the POSIX boot clock", arraysChange},
	{"OsThreadCpuTicks", "rt.os.threadCpuTicks", "Os", roleCall, "() -> Count: the CPU time the calling green thread has used, on whichever threads it ran, in the cycles QueryThreadCycleTime counts on Windows and in nanoseconds under POSIX", arraysChange},
	{"OsHttpDateInto", "rt.os.httpDateInto", "Os", roleCall, "(buffer ByteArray, at): writes the wall clock's second as an IMF-fixdate, Sun, 06 Nov 1994 08:49:37 GMT (RFC 9110 §5.6.7), over the 29 bytes of the buffer from the index, which must lie in its length, copied out of the running processor's Date field, which is formatted again only when the second has changed since its last; with no processor, formatted there", arraysChange},
	{"OsUnixNanos", "rt.os.unixNanos", "Os", roleCall, "() -> Count: the nanoseconds since 1970-01-01 UTC, in steps of the host calendar's own tick, the word of a signed 64-bit count", arraysChange},
	{"OsUnixSeconds", "rt.os.unixSeconds", "Os", roleCall, "() -> Count: the whole seconds since 1970-01-01 UTC, which is OsUnixNanos divided by a billion, the word of a signed 64-bit count", arraysChange},
	{"OsMachineCpuCount", "rt.os.machineCpuCount", "Os", roleCall, "() -> Count: the machine's logical processors, at least 1, whatever MAXON_MAX_PROCS asks", arraysChange},
	{"OsProcessorCount", "rt.os.processorCount", "Os", roleCall, "() -> Count: how many workers the runtime runs behaviours on, as the scheduler counts them: the processors the process may use, or what MAXON_MAX_PROCS asks", arraysChange},
	{"OsPathFrom", "rt.os.pathFrom", "Os", roleCall, "(path String, error) -> String: the path with the native separator for the other one", arraysChange},
	{"OsReadText", "rt.os.readText", "Os", roleCall, "(path String, error) -> String", arraysChange},
	{"OsReadBinary", "rt.os.readBinary", "Os", roleCall, "(path String, error) -> ByteArray: the whole content of a file, which osReadText reads as a String", arraysChange},
	{"OsWriteTextMode", "rt.os.writeTextMode", "Os", roleCall, "(path String, content String, executable, error): executable is whether a file that the write creates gets the executable mode", arraysChange},
	{"OsWriteBinaryModeSpan", "rt.os.writeBinaryModeSpan", "Os", roleCall, "(path String, content span, executable, error): the bytes of the span written as osWriteBinaryMode writes", arraysChange},
	{"OsRename", "rt.os.rename", "Os", roleCall, "(from String, to String, error): replaces what is at to", arraysChange},
	{"OsRenameNew", "rt.os.renameNew", "Os", roleCall, "(from String, to String, error): fails alreadyExists where something is at to, the check and the move one step", arraysChange},
	{"OsDelete", "rt.os.delete", "Os", roleCall, "(path String, error)", arraysChange},
	{"OsFileInfo", "rt.os.fileInfo", "Os", roleCall, "(path String, size, created, accessed, attributes, error) -> modified: the times in Unix seconds, and the attributes as a word whose bit 0 is whether the path is a directory, bit 1 whether it is read-only and bit 2 whether the system does not report when the file was made, which leaves `created` 0", arraysChange},
	{"OsFileMode", "rt.os.fileMode", "Os", roleCall, "(path String, followLinks bool, error) -> word: bits 0 to 11 the permission bits, bits 12 to 15 the kind (0 regular, 1 directory, 2 symbolic link, 3 named pipe, 4 socket, 5 device, 6 character device, 7 irregular) and bit 16 whether the system has no permission bits, which leaves bits 0 to 11 0", arraysChange},
	{"OsReadLink", "rt.os.readLink", "Os", roleCall, "(path String, error) -> String: the text a symbolic link holds, which the error's notALink case is where the path is no link", arraysChange},
	{"OsIsDirectory", "rt.os.isDirectory", "Os", roleCall, "(path String) -> bool", arraysChange},
	{"OsExists", "rt.os.exists", "Os", roleCall, "(path String) -> bool: whether a file or a directory is at the path", arraysChange},
	{"OsCreateDirectory", "rt.os.createDirectory", "Os", roleCall, "(path String) -> bool: makes the missing parents too, and is whether the directory is there after it", arraysChange},
	{"OsDeleteDirectory", "rt.os.deleteDirectory", "Os", roleCall, "(path String, error): removes an empty directory", arraysChange},
	{"OsList", "rt.os.list", "Os", roleCall, "(path String, error) -> Array with String: the path joined to the name of each entry", arraysChange},
	// The entries of an owned file handle (runtime/file.maxon): an open gives the handle, a box of the runtime's that is never 0, or
	// sets the error word with a __ManagedFileError's case; the close is the one call that ends a handle.
	{"FileOpenRead", "rt.file.openRead", "Os", roleCall, "(path ByteArray, error) -> handle: the file the bytes of the path name, opened to read", arraysChange},
	{"FileOpenWrite", "rt.file.openWrite", "Os", roleCall, "(path ByteArray, error) -> handle: the file opened to write, made where it is not there and emptied where it is", arraysChange},
	{"FileOpenWriteExecutable", "rt.file.openWriteExecutable", "Os", roleCall, "(path ByteArray, error) -> handle: rt.file.openWrite, a file it makes getting the executable mode where the system has modes", arraysChange},
	{"FileOpenCreateNew", "rt.file.openCreateNew", "Os", roleCall, "(path ByteArray, error) -> handle: a file that must not be there (alreadyExists), made and opened to write in one step", arraysChange},
	{"FileOpenAppend", "rt.file.openAppend", "Os", roleCall, "(path ByteArray, error) -> handle: the file opened to append, made where it is not there, each write at its end (Go's O_WRONLY|O_CREATE|O_APPEND)", arraysChange},
	{"DirectoryResolve", "rt.directory.resolve", "Os", roleCall, "(path ByteArray, error) -> ByteArray: the physical path of the file the bytes of the path name, every link followed and taken against the working directory, opened for naming alone and asked of its handle (macOS F_GETPATH, Linux /proc/self/fd, Windows GetFinalPathNameByHandleW, in its extended spelling); the error word a __ManagedDirectoryError's case", arraysChange},
	{"FileReadAppending", "rt.file.readAppending", "Os", roleCall, "(handle, buffer ByteArray, most, error) -> count: reads up to most bytes after the buffer's length, which grows by them, within its capacity; 0 at the end of the file", arraysChange},
	{"FileWrite", "rt.file.write", "Os", roleCall, "(handle, buffer ByteArray, error) -> count: writes the whole buffer", arraysChange},
	{"FileSync", "rt.file.sync", "Os", roleCall, "(handle, error): forces the handle's data to its device in one bracketed call into the kernel, as Go's File.Sync does (macOS F_FULLFSYNC, fsync where the file system has none; Linux fsync; Windows FlushFileBuffers); what the system reports sets the error word with writeFailed, the handle open all the same", arraysChange},
	{"FileSize", "rt.file.size", "Os", roleCall, "(handle, error) -> size: the open file's size in bytes, in one bracketed call into the kernel (Linux and macOS fstat, Windows GetFileSizeEx); what the system reports sets the error word with readFailed", arraysChange},
	{"FilePosition", "rt.file.position", "Os", roleCall, "(handle, error) -> position: the open file's position, where its next read or send starts, in one bracketed call into the kernel (Linux and macOS lseek, Windows SetFilePointerEx); what the system reports sets the error word with readFailed", arraysChange},
	{"FileClose", "rt.file.close", "Os", roleCall, "(handle, error): closes the handle and frees its box, in one bracketed call into the kernel, which never parks the green thread or yields; what the system's close reports sets the error word with writeFailed, the handle closed all the same", arraysChange},
	// The socket's entries (runtime/socket.maxon); one that fails sets the error word with a __ManagedSocketError's case, or a
	// __ManagedListenerError's of a listener's entry.
	{"SocketListen", "rt.socket.listen", "Os", roleCall, "(address ByteArray, port, error) -> socket: a TCP socket of the address's family (4 bytes IPv4, 16 IPv6) bound to the address and the port (0 for one the system picks) and listening, a backlog of 128 and no SO_REUSEADDR, as maxon's; bindFailed when the system refuses the socket, the bind or the listen", arraysChange},
	{"SocketBoundPort", "rt.socket.boundPort", "Os", roleCall, "(socket, error) -> the port the socket is bound to; addressFailed when the system cannot say", arraysChange},
	{"SocketAccept", "rt.socket.accept", "Os", roleCall, "(socket, error) -> socket: the next connection to the listening socket, parking while there is none, until the socket's read deadline (acceptFailed, timedOut set); a connection that ended before it was taken is passed over, acceptFailed when the listener cannot accept (ENOTSOCK, EBADF, EINVAL, EFAULT) and acceptRetriable for any other refusal, after which it can take the next", arraysChange},
	{"SocketConnect", "rt.socket.connect", "Os", roleCall, "(address ByteArray, port, ms, error) -> socket: a TCP socket connected to the address and the port, parking while the connection is made, until ms milliseconds (0 for none) have passed (timedOut); connectFailed for a refusal or any other failure", arraysChange},
	{"SocketReadAppending", "rt.socket.readAppending", "Os", roleCall, "(socket, buffer ByteArray, most, error) -> count: reads up to most bytes after the buffer's length, which grows by them, within its capacity (bufferOutOfBounds past it), 0 once the peer has ended its sending, parking only while none have come, until the read deadline (timedOut); recvFailed for a read the system refused", arraysChange},
	{"SocketSendFrom", "rt.socket.sendFrom", "Os", roleCall, "(socket, buffer ByteArray, at, count, error) -> count: sends up to count bytes of the buffer from the index, which must lie in its length (bufferOutOfBounds), in one call that may take fewer, parking only while the socket takes none, until the write deadline (timedOut); sendFailed for a send the system refused, a peer that has gone among them, which raises no signal", arraysChange},
	{"SocketSendPair", "rt.socket.sendPair", "Os", roleCall, "(socket, first ByteArray, at, second ByteArray, error) -> count: sends the first buffer from the index, which must lie in its length (bufferOutOfBounds), and then the second, in one vectored call that may take fewer, parking only while the socket takes none, until the write deadline (timedOut); sendFailed as sendFrom's", arraysChange},
	{"SocketSendFile", "rt.socket.sendFile", "Os", roleCall, "(socket, file, count, error) -> count: sends up to count bytes of the open file from its position, which it moves on, by the system's sendfile, in one call that may take fewer, 0 at the end of the file, parking only while the socket takes none, until the write deadline (timedOut); sendFailed as sendFrom's, and for a file the system cannot send from", arraysChange},
	{"SocketSetReadDeadline", "rt.socket.setReadDeadline", "Os", roleCall, "(socket, ms): the deadline of the socket's reads and accepts, ms milliseconds from now, or none for 0", arraysChange},
	{"SocketSetWriteDeadline", "rt.socket.setWriteDeadline", "Os", roleCall, "(socket, ms): the deadline of the socket's sends, ms milliseconds from now, or none for 0", arraysChange},
	{"SocketSetKeepAlive", "rt.socket.setKeepAlive", "Os", roleCall, "(socket, ms, error): the socket probes its peer once it has been idle for ms milliseconds, rounded up to a second, or never for 0; sendFailed when the system refuses it", arraysChange},
	{"SocketTimedOut", "rt.socket.timedOut", "Os", roleCall, "(socket) -> bool: whether the socket's last read, send or accept was ended by its deadline", arraysChange},
	{"SocketShutdownWrite", "rt.socket.shutdownWrite", "Os", roleCall, "(socket, error): ends the socket's sending, which the peer reads as the end, while it can still read; sendFailed when the system refuses it", arraysChange},
	{"SocketClose", "rt.socket.close", "Os", roleCall, "(socket, error): takes the socket off the event queue, closes it and frees its record, in one bracketed call into the kernel; what the system's close reports sets the error word with sendFailed, the socket closed all the same", arraysChange},
	{"SocketNotify", "rt.socket.notify", "Os", roleCall, "(socket, mode, record): arms the socket's mode, 0 reading or accepting and 1 sending, with a posted message's record, which the mode's next event queues on its service; an event that came before the arm queues it at once, and a record armed there before is cancelled", arraysChange},
	{"SocketTryRead", "rt.socket.tryRead", "Os", roleCall, "(socket, buffer ByteArray, most, error) -> count: reads up to most bytes after the buffer's length in one call that never waits: 0 once the peer has ended its sending, 2^62 where none have come", arraysChange},
	{"SocketTrySend", "rt.socket.trySend", "Os", roleCall, "(socket, buffer ByteArray, at, count, error) -> count: sends up to count bytes of the buffer from the index in one call that never waits, 0 where the socket takes none", arraysChange},
	{"SocketTryAccept", "rt.socket.tryAccept", "Os", roleCall, "(socket, error) -> socket: the next connection to the listening socket, registered with the event queue, in one call that never waits: 0 where none is waiting", arraysChange},
	{"SocketResolve", "rt.socket.resolve", "Os", roleCall, "(host ByteArray, error) -> the IPv4 address the host's name resolves to, its first byte the most significant of the low 32 bits; resolveFailed when it resolves to none. macOS's getaddrinfo, in the blocking bracket; the library resolves names on Linux itself", arraysChange},
	// The debug port's entries, on Windows; a read or a write that fails sets its error word as an OS entry's does.
	{"DebugLaunch", "rt.debug.launch", "Os", roleCall, "(executable String, arguments Array with String, outputToError, error) -> process id: starts the executable as the calling thread's debuggee", arraysChange},
	{"DebugWaitEvent", "rt.debug.waitEvent", "Os", roleCall, "(budgetMs) -> ByteArray: the debug event that came within the milliseconds, empty for none", arraysChange},
	{"DebugContinueEvent", "rt.debug.continueEvent", "Os", roleCall, "(processId, thread, unhandled) -> bool: unhandled hands the exception of the event on to the program", arraysChange},
	{"DebugReadMemory", "rt.debug.readMemory", "Os", roleCall, "(process, address, count, error) -> ByteArray", arraysChange},
	{"DebugWriteCode", "rt.debug.writeCode", "Os", roleCall, "(process, address, content ByteArray, error)", arraysChange},
	{"DebugReadContext", "rt.debug.readContext", "Os", roleCall, "(thread, error) -> ByteArray: the thread's CONTEXT", arraysChange},
	{"DebugWriteContext", "rt.debug.writeContext", "Os", roleCall, "(thread, context ByteArray, error)", arraysChange},
	{"DebugSuspend", "rt.debug.suspend", "Os", roleCall, "(thread) -> bool", arraysChange},
	{"DebugResume", "rt.debug.resume", "Os", roleCall, "(thread) -> bool", arraysChange},
	{"DebugBreakIn", "rt.debug.breakIn", "Os", roleCall, "(process) -> bool", arraysChange},
	{"DebugDetach", "rt.debug.detach", "Os", roleCall, "(processId) -> bool", arraysChange},
	{"DebugCloseHandle", "rt.debug.closeHandle", "Os", roleCall, "(handle)", arraysChange},
	{"DebugTerminate", "rt.debug.terminate", "Os", roleCall, "(process, exitCode) -> bool", arraysChange},
	{"OsRun", "rt.os.run", "Os", roleCall, "(executable String, arguments Array with String, deadlineMs, stdout, stderr, error) -> exit code: runs the executable with the arguments quoted as the C runtime splits them, and stores what the child wrote to each stream as a String at the address given for it; a child still running deadlineMs milliseconds after it started, when that is not 0, is terminated and the run fails with the timeout case", arraysChange},
	{"OsRunIn", "rt.os.runIn", "Os", roleCall, "(executable String, arguments Array with String, directory String, deadlineMs, stdout, stderr, error) -> exit code: rt.os.run with the child started in directory, relative to the caller's working directory", arraysChange},
	{"OsRunCommandLine", "rt.os.runCommandLine", "Os", roleCall, "(line String, error) -> exit code: runs a command line (Windows's own, the others' through /bin/sh -c) with this process's standard streams, and fails with RunProcessError's cases", arraysChange},
	{"OsRunInput", "rt.os.runInput", "Os", roleCall, "(executable String, arguments Array with String, input String, deadlineMs, stdout, stderr, error) -> exit code: rt.os.run with the child's standard input a pipe that holds the input and then ends", arraysChange},
	{"SubprocessSpawn", "rt.subprocess.spawn", "Os", roleCall, "(argv ByteArray, argc, cwd cstring, env ByteArray, envInherit, stdinKind, stdinData cstring, stdoutKind, stdoutData cstring, stdoutLimit, stderrKind, stderrData cstring, stderrLimit, flags, stdinLength) -> handle or -1: starts the child that argc NUL-ended tokens of the argv blob name, the first the program, in the directory cwd names ('' for the caller's own) with the caller's environment or an env block that is all of it (envInherit 0), its standard input none, inherited, held open, the stdinLength bytes of stdinData or a file, and its standard output and error discarded, inherited, collected up to a limit (0 for none) or a file; a kind, a flag or a block that this step does not serve is refused, as a spawn that fails; the handle names a slot of the runtime's table and its generation; with the flag detach (subprocessDetach is the same entry) the child's streams are none, discarded, inherited or files, it leads a session of its own and, on Windows, leaves the jobs this process is in, and the answer is its process id, -1 for a spawn that failed, or -2 where the job this process is in does not allow the breakaway", arraysChange},
	{"SubprocessGetPid", "rt.subprocess.getPid", "Os", roleCall, "(handle) -> the process id the spawn recorded, or -1 for a word that names no live child", arraysChange},
	{"SubprocessWaitCollect", "rt.subprocess.waitCollect", "Os", roleCall, "(handle, ms) -> result or -1: parks until the child has exited and its output has ended, or until ms milliseconds (0 for none) have passed, which ends the child and keeps the output it had written; the result names what became of it, a word of the same kind as a handle, or is -1 for a word that names no child that no wait has taken", arraysChange},
	{"SubprocessResultStatusKind", "rt.subprocess.resultStatusKind", "Os", roleCall, "(result) -> how the child ended: exited 0, signalled 1, timedOut 2, treeNotEnded 3, reapedElsewhere 4; 0 for a word that names no result", arraysChange},
	{"SubprocessResultStatusCode", "rt.subprocess.resultStatusCode", "Os", roleCall, "(result) -> the exit code (a POSIX wait status gives 128 plus its signal), or the signal's number for a signalled child; 0 for a word that names no result", arraysChange},
	{"SubprocessResultStdout", "rt.subprocess.resultStdout", "Os", roleCall, "(result) -> ByteArray: a fresh copy of what the child wrote to its standard output, empty for a stream that was not collected or a word that names no result", arraysChange},
	{"SubprocessResultStderr", "rt.subprocess.resultStderr", "Os", roleCall, "(result) -> ByteArray: a fresh copy of what the child wrote to its standard error, empty for a stream that was not collected or a word that names no result", arraysChange},
	{"SubprocessResultDurationMs", "rt.subprocess.resultDurationMs", "Os", roleCall, "(result) -> milliseconds from the spawn to the end of the wait; 0 for a word that names no result", arraysChange},
	{"SubprocessResultRelease", "rt.subprocess.resultRelease", "Os", roleCall, "(result): gives back the result and the output it holds; a word that names no result is skipped", arraysChange},
	{"SubprocessReleaseHandle", "rt.subprocess.releaseHandle", "Os", roleCall, "(handle): gives back the child's slot and what it still holds; a word that names no live child is skipped", arraysChange},
	{"SubprocessEndTree", "rt.subprocess.endTree", "Os", roleCall, "(handle) -> 0 when the child and every process it started are gone, -3 when part of the tree is still running after the kill, -1 for a word that names no child that no wait has taken or a kill the system refused", arraysChange},
	{"SubprocessSpawnStreaming", "rt.subprocess.spawnStreaming", "Os", roleCall, "(argv ByteArray, argc, cwd cstring, flags, env ByteArray, envInherit) -> handle or -1: starts the child as the attached spawn does, its standard input a pipe that the caller writes and holds open and its standard output and error pipes that the caller reads on demand, with no cap; a traced or a detached child is refused, as a spawn that fails; the handle names a slot of the runtime's table and its generation, as the attached spawn's does", arraysChange},
	{"SubprocessReadAvailable", "rt.subprocess.readAvailable", "Os", roleCall, "(handle, stream, most) -> ByteArray: at most most bytes of the child's output (stream 0) or error (1) that were read from its pipe and not given yet, a fresh copy, and where there are none parks until there are some or the stream ends; empty at the end, for a stream that is neither, for most of 0 or less, for a failed read and for a word that names no live streaming child", arraysChange},
	{"SubprocessStdoutState", "rt.subprocess.stdoutState", "Os", roleCall, "(handle) -> __SubprocessStreamState: what a read of the child's output answers next: open, atEof once a read found the end, readFailed once a read failed, noSuchChild for a word that names no live streaming child", arraysChange},
	{"SubprocessStderrState", "rt.subprocess.stderrState", "Os", roleCall, "(handle) -> __SubprocessStreamState: stdoutState of the child's error", arraysChange},
	{"SubprocessWriteStdinAll", "rt.subprocess.writeStdinAll", "Os", roleCall, "(handle, data cstring) -> 0 when every byte of the text up to its NUL was written to the child's input, parking while the pipe is full, 1 when the input is closed or the child no longer reads it, 2 while a payload queued for it is not written out, -1 for a word that names no live streaming child", arraysChange},
	{"SubprocessWriteStdinBytes", "rt.subprocess.writeStdinBytes", "Os", roleCall, "(handle, data cstring, length) -> writeStdinAll of the length bytes of data, the NUL bytes among them", arraysChange},
	{"SubprocessQueueStdin", "rt.subprocess.queueStdin", "Os", roleCall, "(handle, data cstring, length) -> 0 when a copy of the length bytes is queued, which the pushes write to the child's input and the last of them closes (nothing is written before a push), 2 while a payload is queued already, -1 for an input that is closed or a word that names no live streaming child", arraysChange},
	{"SubprocessPushStdin", "rt.subprocess.pushStdin", "Os", roleCall, "(handle) -> how many bytes of the queued payload are not written yet (0 for none or once it is written out and the input closed), after one write that never waits; -1 for a word that names no live streaming child", arraysChange},
	{"SubprocessAwaitStdinWritable", "rt.subprocess.awaitStdinWritable", "Os", roleCall, "(handle, passes) -> 0 once the input may take more (the event queue reported it writable, or the write in flight completed) or is closed, at once where the last push was not blocked; -1 for a word that names no live streaming child", arraysChange},
	{"SubprocessCloseStdin", "rt.subprocess.closeStdin", "Os", roleCall, "(handle): closes the caller's end of the child's input, which ends a payload that is queued, and does nothing for an input that is closed or a word that names no live streaming child", arraysChange},
	{"SubprocessWaitExit", "rt.subprocess.waitExit", "Os", roleCall, "(handle, ms) -> the child's exit code (a POSIX child that a signal ended gives 128 plus the signal), parking until it has exited or until ms milliseconds (0 for none) have passed, which ends the child's tree: -2 for a deadline that ended it, -3 for one after which part of the tree still ran, -1 for a word that names no live streaming child or a wait that another is parked in", arraysChange},
	{"SubprocessPollExit", "rt.subprocess.pollExit", "Os", roleCall, "(handle) -> the child's exit code once it has exited, -1 while it runs, -5 for a word that names no live streaming child; never waits and never ends the child", arraysChange},
	{"SubprocessExitSignal", "rt.subprocess.exitSignal", "Os", roleCall, "(handle) -> the number of the signal that ended the child (0 for one that exited, always on Windows) once it has exited, -1 while it runs, -5 for a word that names no live streaming child", arraysChange},
	{"SubprocessLastErrorCode", "rt.subprocess.lastErrorCode", "Os", roleCall, "() -> the failed step of the last spawn above 32 bits and the Win32 code of its failure in them (a POSIX errno mapped to 2, 3, 5 or 31), 0 when nothing has failed", arraysChange},
	{"SubprocessLastErrorMessage", "rt.subprocess.lastErrorMessage", "Os", roleCall, "() -> ByteArray: 'os error N' for the code of the last failure, empty when nothing has failed", arraysChange},
	{"SubprocessResolveOnPath", "rt.subprocess.resolveOnPath", "Os", roleCall, "(name cstring) -> ByteArray: the path of the program that the name asks for, searched for as the system's own lookup does (PATH and PATHEXT on Windows, PATH on POSIX), or the name itself where none is found", arraysChange},
	{"OsReadStdin", "rt.os.readStdin", "Os", roleCall, "(most) -> ByteArray: up to most bytes of standard input, parking until one arrives; empty only at its end or a failure", arraysChange},
	{"OsWriteStandard", "rt.os.writeStandard", "Os", roleCall, "(stream, bytes ByteArray): the bytes written whole to standard output (0) or standard error (1), in the blocking bracket; a failure is dropped", arraysChange},
	{"LogStream", "rt.log.stream", "Os", roleCall, "(stream) -> id: the log sink of standard output (0) or standard error (1), whose lock print and writeStandard take from then on", arraysChange},
	{"LogOpenFile", "rt.log.openFile", "Os", roleCall, "(path ByteArray, error) -> id: the log sink of the file opened to append, shared by every open of the same file (device and inode, or volume and file index), never ended", arraysChange},
	{"LogOpenRootFile", "rt.log.openRootFile", "Os", roleCall, "(path ByteArray, error) -> id: the log sink of the file opened to append, a record of its own, which rt.log.end closes", arraysChange},
	{"LogWrite", "rt.log.write", "Os", roleCall, "(id, bytes ByteArray): the bytes written whole under the sink's lock; dropped and counted where the sink has ended, its holder writes again, or the system refuses", arraysRead},
	{"LogDropped", "rt.log.dropped", "Os", roleCall, "(id) -> how many writes the sink has dropped", arraysChange},
	{"LogEnd", "rt.log.end", "Os", roleCall, "(id, error): ends a sink that rt.log.openRootFile opened, its generation stepped under its lock, and closes its file; an ended sink is left as it is", arraysChange},
	{"LogOpen", "rt.log.open", "Os", roleCall, "(writer) -> id: a new log sink of a custom writer, which keeps the writer's box", arraysChange},
	{"LogTake", "rt.log.take", "Os", roleCall, "(id) -> writer: ends the sink of a custom writer under its lock and gives the writer's box back", arraysChange},
	{"LogEnter", "rt.log.enter", "Os", roleCall, "(id) -> writer: the sink's lock taken and the box of its custom writer lent, or 0 where the write is dropped and counted (the sink has ended, or its holder writes again); called only by the lowering of __LogSink.write, before its direct call of the writer's write", arraysChange},
	{"LogLeave", "rt.log.leave", "Os", roleCall, "(id): the lock that rt.log.enter took given back, after the writer's write", arraysChange},
	{"LogStandardWrite", "rt.log.standardWrite", "Source", roleInternal, "(stream, data, length): a write to a standard stream under its log sink's lock, which print and writeStandard call once a logger has joined them to it; the link puts rt.unbracketed in its place in a program without the scheduler, which has no log sink", arraysChange},
	{"ScratchBytes", "rt.bytes.scratch", "Bytes", roleCall, "() -> ByteArray: the running OS thread's kept scratch bytes, empty, or a new byte array with room for scratchRoomBytes where it keeps none", arraysRead},
	{"ReturnScratchBytes", "rt.bytes.returnScratch", "Bytes", roleCall, "(ByteArray): the scratch bytes given back, kept by the running OS thread where it keeps none and their room is at most scratchRoomBytes, freed otherwise", arraysChange},
	{"OsStdoutWantsColor", "rt.os.stdoutWantsColor", "Os", roleCall, "() -> bool: whether standard output is a character device, NO_COLOR is unset and TERM is not dumb", arraysChange},
	{"UcdByteAt", "rt.ucd.byteAt", "Runtime", roleCall, "(offset) -> the General_Category byte of the BMP code point at offset", arraysRead},
	{"UcdI64At", "rt.ucd.i64At", "Runtime", roleCall, "(index) -> the packed supplementary General_Category range at index", arraysRead},
}

// runtimeFunction is the function of the runtime's source (runtime/) that defines an entry, so that self links a call of
// the entry to it: Sig is its signature as the runtime declares it, "name(param Type, ...) Result", with a parameter's
// convention before its name when it is not let. Code calls it as it calls any function of the program, so the entry is
// called the same way whichever compiler emits the call; `minimaxon check runtime` holds the runtime to these signatures.
type runtimeFunction struct {
	Entry string // an entry's Name
	Sig   string
}

var runtimeFunctions = []runtimeFunction{
	{"Alloc", "alloc(bytes Count) Count"},
	{"Free", "free(box Count)"},
	{"Write", "write(handle Count, text String)"},
	{"Panic", "panicWith(message String)"},
	{"PanicAt", "panicAt(location String, message String)"},
	{"PanicEmptySlot", "panicEmptySlot(location String, index Count)"},
	{"CheckSimpleBytes", "checkSimpleBytes(bytes Count, length Count)"},
	{"Concat", "concat(left String, right String) String"},
	{"Itoa", "itoa(n Count, unsigned Bool) String"},
	{"DecimalLength", "decimalLength(n Count, unsigned Bool) Count"},
	{"StrJoinRoom", "stringJoinRoom(length Count) String"},
	{"StrJoinPut", "stringJoinPut(text String, part String) String"},
	{"StrJoinDigits", "stringJoinDigits(text String, n Count, unsigned Bool, length Count) String"},
	{"StrExtend", "stringExtend(text String, owned Bool, extra Count) String"},
	{"StrRelease", "stringRelease(text String, owned Bool, grown String)"},
	{"StrAppend", "stringAppend(text String, owned Bool, part String) String"},
	{"Ftoa", "ftoa(bits Count) String"},
	{"FtoaExact", "ftoaExact(bits Count) String"},
	{"FmtInt", "formatInteger(n Count, radix Count, flags Count, width Count) String"},
	{"FmtPad", "formatPadded(text String, width Count, zeroFill Bool) String"},
	{"FmtQuoted", "formatQuoted(text String, single Bool, width Count) String"},
	{"FmtFixed", "formatFixed(magnitude String, negative Bool, precision Count) String"},
	{"Streq", "streq(left String, right String) Bool"},
	{"StrLen", "stringLength(text String) Count"},
	// The runtime's source names no Character, so its entries take one as the String of its two words.
	{"CharEquals", "charEquals(left String, right String) Bool"},
	{"CharCompare", "charCompare(left String, right String) Count"},
	{"CharLength", "charLength(c String) Count"},
	{"CharToString", "charToString(c String) String"},
	{"CharCodepoint", "charCodepoint(c String) Count"},
	{"CharHash", "charHash(c String, seed Count) Count"},
	{"CharFromCodepoint", "charFromCodepoint(cp Count) String"},
	{"CharAdvanceBy", "charAdvanceBy(c String, step Count) String"},
	{"CharNextScalar", "charNextScalar(cp Count) Count"},
	{"CharOfBytes", "charOfBytes(text String, from Count, length Count) String"},
	{"StrByteAt", "stringByteAt(text String, index Count) Byte"},
	{"StrView", "stringView(text String, from Count, length Count) String"},
	{"UcdByteAt", "ucdBmpCategory(offset Count) Byte"},
	{"UcdI64At", "ucdSuppEntry(index Count) Count"},
	{"StrCount", "stringCount(text String) Count"},
	{"StrIsAscii", "stringIsAscii(text String) Bool"},
	{"StrSingleByteGraphemes", "stringSingleByteGraphemes(text String) Bool"},
	{"StrGraphemeIndex", "stringGraphemeIndex(text String, bytePos Count) Count"},
	{"StrGraphemeBytePos", "stringGraphemeBytePos(text String, from Count, count Count) Count"},
	{"StrCStr", "stringCStr(text String) String"},
	{"StrFromCString", "stringFromCString(cs String) String"},
	{"StrFind", "stringFind(text String, needle String, from Count) Count"},
	{"StrFindLast", "stringFindLast(text String, needle String) Count"},
	{"StrHasAffix", "stringHasAffix(text String, affix String, atEnd Bool) Bool"},
	{"StrReplace", "stringReplace(text String, old String, replacement String, all Bool) String"},
	{"StrTrimFirst", "stringTrimFirst(text String) Count"},
	{"StrTrimLast", "stringTrimLast(text String, from Count) Count"},
	{"StrMapCase", "stringMapCase(text String, upper Bool) String"},
	{"StrCodePointAt", "stringCodePointAt(text String, bytePos Count) Count"},
	{"StrCodePointNext", "stringCodePointNext(text String, bytePos Count) Count"},
	{"StrCodePointCount", "stringCodePointCount(text String) Count"},
	{"StrUtf16Unit", "stringUtf16Unit(text String, state Count) Count"},
	{"StrUtf16Next", "stringUtf16Next(text String, state Count) Count"},
	{"StrUtf16Count", "stringUtf16Count(text String) Count"},
	{"PanicIndex", "panicIndex()"},
	{"ReportBoundsTests", "reportBoundsTests(code Count, count Count) Count"},
	{"BoundsTestsAtExit", "boundsTestsAtExit(code Count) Count"},
	{"CheckLeaks", "checkLeaks(code Count) Count"},
	{"SchedDrain", "schedDrain(code Count) Count"},
	{"WorkerMain", "workerMain(context Count)"},
	{"EnterBlocking", "enterBlocking()"},
	{"ExitBlocking", "exitBlocking()"},
	{"ExitClaim", "takeExitClaim(context Count)"},
	{"ServiceAcquire", "serviceAcquire(record Count)"},
	{"BehaviourRelease", "behaviourRelease(record Count, finish Count) Count"},
	{"BehaviourResumed", "behaviourResumed(record Count)"},
	{"ServicePostedTake", "servicePostedTake(handle Count, bytes Count) Count"},
	{"ServiceRecord", "serviceRecord(handle Count) Count"},
	{"ServicePostedPark", "servicePostedPark(record Count, bytes Count)"},
	{"PinUnheld", "pinUnheld()"},
	{"MainRun", "mainRun(code Count) Count"},
	{"MainRunCounted", "mainRunCounted(code Count) Count"},
	{"AsyncNew", "asyncNew(code Count) Count"},
	{"AsyncStart", "asyncStart(g Count)"},
	{"AsyncAwait", "asyncAwait(promise Count) Count"},
	{"AsyncWait", "asyncWait(promise Count)"},
	{"AsyncError", "asyncError(promise Count) Count"},
	{"AsyncTake", "asyncTake(promise Count) Count"},
	{"AsyncCancel", "asyncCancel(promise Count)"},
	{"AsyncAwaitAny", "asyncAwaitAny(array Count) Count"},
	{"AsyncComplete", "asyncComplete(promise Count) Bool"},
	{"AsyncHandle", "asyncHandle(promise Count) Count"},
	{"ForceSegfault", "forceSegfault()"},
	{"Sleep", "sleepMs(milliseconds Count)"},
	{"Yield", "schedYield()"},
	{"ParallelRun", "parallelRun(chunk Count, env Count, count Count, drop Count, part Count) Count"},
	{"ParallelRunCapped", "parallelRunCapped(chunk Count, env Count, count Count, drop Count, part Count, cap Count) Count"},
	{"SchedPin", "schedPin() Bool"},
	{"SchedPinToken", "schedPinToken() Count"},
	{"SchedUnpin", "schedUnpin()"},
	{"SchedUnpinToken", "schedUnpinToken(token Count)"},
	{"SchedPinDepth", "schedPinDepth() Count"},
	{"SchedCurrentMachine", "schedCurrentMachine() Count"},
	{"SchedCounter", "schedCounter(which Count) Count"},
	{"SchedQuiesce", "schedQuiesce() Count"},
	{"HashSeed", "hashSeed() Count"},
	{"HashSeedDraw", "drawHashSeed() Count"},
	{"HeapThreadAllocs", "heapThreadAllocs() Count"},
	{"HeapThreadFrees", "heapThreadFrees() Count"},
	{"HeapThreadBytes", "heapThreadBytes() Count"},
	{"HeapProcessAllocs", "heapProcessAllocs() Count"},
	{"HeapProcessFrees", "heapProcessFrees() Count"},
	{"HeapProcessLive", "heapProcessLive() Count"},
	{"HeapProcessBytes", "heapProcessBytes() Count"},
	{"HeapScavenge", "heapScavenge() Count"},
	{"RandomFill", "randomFill(array Count) Count"},
	{"HashWord", "hashWord(word Count, seed Count) Count"},
	{"HashBytes", "hashBytes(array Count, at Count, count Count, seed Count) Count"},
	{"HashWords", "hashWords(array Count, seed Count) Count"},
	{"HashWidenedBytes", "hashWidenedBytes(array Count, seed Count) Count"},
	{"HashStringBytes", "hashStringBytes(text String, at Count, count Count, seed Count) Count"},
	{"CpuHasAes", "cpuHasAes() Bool"},
	{"AesExpandKey", "aesExpandKey(schedule Count, key Count)"},
	{"AesEncryptBlock", "aesEncryptBlock(output Count, outputAt Count, schedule Count, input Count, inputAt Count)"},
	{"AesDecryptBlock", "aesDecryptBlock(output Count, outputAt Count, schedule Count, input Count, inputAt Count)"},
	{"AesCtrXor", "aesCtrXor(buffer Count, bufferAt Count, schedule Count, counterBlock Count, counterOffset Count, blocks Count)"},
	{"AesGcmInitSpans", "aesGcmInitSpans(keyBlock Count, schedule Count, scheduleAt Count, scheduleCount Count)"},
	{"AesGcmSealSpans", "aesGcmSealSpans(output Count, outputAt Count, keyBlock Count, nonce Count, nonceAt Count, nonceCount Count, additionalData Count, additionalAt Count, additionalCount Count, plaintext Count, plaintextAt Count, plaintextCount Count)"},
	{"AesGcmOpenSpans", "aesGcmOpenSpans(output Count, outputAt Count, keyBlock Count, nonce Count, nonceAt Count, nonceCount Count, additionalData Count, additionalAt Count, additionalCount Count, sealed Count, sealedAt Count, sealedCount Count) Bool"},
	{"AesGcmSealRangeSpans", "aesGcmSealRangeSpans(buffer Count, from Count, until Count, keyBlock Count, nonce Count, nonceAt Count, nonceCount Count, additionalData Count, additionalAt Count, additionalCount Count)"},
	{"AesGcmOpenRangeSpans", "aesGcmOpenRangeSpans(buffer Count, from Count, until Count, keyBlock Count, nonce Count, nonceAt Count, nonceCount Count, additionalData Count, additionalAt Count, additionalCount Count) Bool"},
	{"CpuHasSha", "cpuHasSha() Bool"},
	{"CpuHasSha256", "cpuHasSha256() Bool"},
	{"Sha256Blocks", "sha256Blocks(state Count, data Count, dataAt Count, blocks Count)"},
	{"CpuHasSha512", "cpuHasSha512() Bool"},
	{"Sha512Blocks", "sha512Blocks(state Count, data Count, dataAt Count, blocks Count)"},
	{"CpuHasSha1", "cpuHasSha1() Bool"},
	{"Sha1Blocks", "sha1Blocks(state Count, data Count, dataAt Count, blocks Count)"},
	{"CpuHasChaCha", "cpuHasChaCha() Bool"},
	{"CpuHasAvx2", "cpuHasAvx2() Bool"},
	{"ChaCha20XorSpans", "chacha20XorSpans(output Count, outputAt Count, key Count, keyAt Count, keyCount Count, nonce Count, nonceAt Count, nonceCount Count, counter Count, data Count, dataAt Count, dataCount Count)"},
	{"SystemRootsStatus", "systemRootsStatus() Count"},
	{"SystemRootsLoad", "systemRootsLoad(der Count, failure Count) Count"},
	{"SystemRootsFind", "systemRootsFind(output Count, subject Count) Count"},
	{"PlatformVerifyChain", "platformVerifyChain(output Count, chain Count, host Count, at Count) Count"},
	{"ChaCha20XorRangeSpans", "chacha20XorRangeSpans(buffer Count, from Count, until Count, key Count, keyAt Count, keyCount Count, nonce Count, nonceAt Count, nonceCount Count, counter Count)"},
	{"BytesReadWord", "bytesReadWord(array Count, at Count, width Count, bigEndian Bool, errorAddress Count) Count"},
	{"BytesAppendWord", "bytesAppendWord(array Count, word Count, width Count, bigEndian Bool)"},
	{"BytesWriteWord", "bytesWriteWord(array Count, at Count, word Count, width Count)"},
	{"ServiceNew", "serviceCreate(state Count) Count"},
	{"ServiceReserve", "serviceReserve(handle Count) Count"},
	{"ServiceStart", "serviceStart(state Count)"},
	{"ServiceShutdown", "shutdownCloses(handle Count) Bool"},
	{"ServiceStopNow", "stopNowCloses(handle Count) Bool"},
	{"ServiceStopSelf", "stopSelfCloses() Bool"},
	{"ServiceStopNowSelf", "stopNowSelfCloses() Bool"},
	{"ServiceSelfHandle", "serviceSelfHandle() Count"},
	{"ServiceStopStart", "serviceStopStart(state Count) Count"},
	{"ServiceStopped", "serviceStopped(handle Count) Count"},
	{"ServiceNotifyStopped", "serviceNotifyStopped(handle Count, record Count)"},
	{"ServicePostedCancel", "servicePostedCancel(record Count)"},
	{"TimerNew", "timerNew(ms Count, period Count, record Count) Count"},
	{"TimerRearm", "timerRearm(timer Count, ms Count, period Count, record Count)"},
	{"TimerNext", "timerNext(timer Count, record Count)"},
	{"TimerReset", "timerReset(timer Count, ms Count) Bool"},
	{"TimerCancel", "timerCancel(timer Count)"},
	{"ServicePostedHold", "servicePostedHold(record Count, handle Count) Count"},
	{"ServicePostedStart", "servicePostedStart(state Count, horizon Count) Count"},
	{"ServiceFreed", "serviceFreed(record Count)"},
	{"ServiceAdopt", "serviceAdopt(handle Count)"},
	{"ServiceMostQueued", "serviceMostQueued(handle Count) Count"},
	{"ServiceNewPending", "serviceCreatePending(state Count, words Count) Count"},
	{"ServiceTryReserve", "serviceTryReserve(handle Count) Count"},
	{"ServiceQueued", "serviceQueuedCount(handle Count) Count"},
	{"ServiceTurn", "serviceTurn() Count"},
	{"ServicePutPending", "servicePutPending(handle Count, slot Count, box Count) Count"},
	{"ServicePendingHeld", "servicePendingHeld(handle Count, slot Count) Bool"},
	{"ServiceTakePending", "serviceTakePending(state Count, slot Count) Count"},
	{"ServiceUnderLoad", "serviceUnderLoad() Bool"},
	{"ServiceShedStart", "serviceShedStart(state Count, slot Count) Count"},
	{"ServiceShedMarked", "serviceShedMarked(state Count) Bool"},
	{"ServiceViewOpen", "serviceViewOpen(state Count, slot Count, policy Count) Count"},
	{"ServiceViewCount", "serviceViewCount(view Count) Count"},
	{"ServiceViewClose", "serviceViewClose(view Count)"},
	{"ServiceViewMessages", "serviceViewMessages(view Count) Count"},
	{"ServiceViewMark", "serviceViewMark(view Count, index Count, shed Bool)"},
	{"ServiceViewMarked", "serviceViewMarked(view Count, index Count) Bool"},
	{"ReplyNew", "replyNew() Count"},
	{"ReplyGive", "replyGive(promise Count, value Count, error Count)"},
	{"ServiceStateHeld", "serviceStateHeld(state Count) Bool"},
	{"ServiceCurrent", "serviceCurrent() Count"},
	{"ServiceBehaviourStart", "serviceBehaviourStart(state Count)"},
	{"ServiceStateEnds", "serviceStateEnds(state Count) Bool"},
	{"ReplyDefer", "replyDefer(promise Count) Count"},
	{"ReplyHeld", "replyHeld(reply Count) Bool"},
	{"ReplyAnswer", "replyAnswer(reply Count, value Count)"},
	{"ReplyDrop", "replyDrop(reply Count)"},
	{"ReplyDropString", "replyDropString(reply Count)"},
	{"ServiceEnding", "serviceEnding(handle Count, ending Count)"},
	{"FrozenFreeze", "frozenFreeze(value Count) Count"},
	{"FrozenGet", "frozenGet(frozen Count) Count"},
	{"Share", "share(box Count) Count"},
	{"ArrayNew", "arrayNew() Count"},
	{"ArrayNewWith", "arrayNewWith(count Count, elementBytes Count) Count"},
	{"ArrayLen", "arrayLength(array Count) Count"},
	{"ArrayElem", "arrayElem(array Count, index Count) Count"},
	{"ArrayInsert", "arrayInsert(array Count, index Count, element Count)"},
	{"ArrayRemove", "arrayRemove(array Count, index Count) Count"},
	{"ArrayPop", "arrayPop(array Count) Count"},
	{"ArrayFill", "arrayFill(array Count, count Count, word Count)"},
	{"ArrayCapacity", "arrayCapacity(array Count) Count"},
	{"BytesReserve", "bytesReserve(array Count, count Count)"},
	{"ArrayReserve", "arrayReserve(array Count, count Count)"},
	{"StrsElem", "stringsElem(array Count, index Count) Count"},
	{"StrsOpen", "stringsOpen(array Count, index Count) Count"},
	{"StrsClose", "stringsClose(array Count, index Count)"},
	{"StrsFill", "stringsFill(array Count, count Count)"},
	{"StrsReserve", "stringsReserve(array Count, count Count)"},
	{"RecsElem", "recordsElem(array Count, index Count, bytes Count) Count"},
	{"RecsOpen", "recordsOpen(array Count, index Count, bytes Count) Count"},
	{"RecsClose", "recordsClose(array Count, index Count, bytes Count)"},
	{"RecsReserve", "recordsReserve(array Count, count Count, bytes Count)"},
	{"RecsFill", "recordsFill(array Count, count Count, bytes Count)"},
	{"RecsShrink", "recordsShrink(array Count, length Count, bytes Count)"},
	{"ArrayShrink", "arrayShrink(array Count, length Count)"},
	{"ArrayAppendMoved", "arrayAppendMoved(array Count, other Count, elementBytes Count)"},
	{"ArrayAppendSpan", "arrayAppendSpan(array Count, other Count, start Count, count Count, elementBytes Count)"},
	{"BytesNew", "bytesNew() Count"},
	{"BytesNewWith", "bytesNewWith(count Count) Count"},
	{"BytesLen", "bytesLength(array Count) Count"},
	{"BytesGet", "bytesGet(array Count, index Count) Byte"},
	{"BytesElem", "bytesElem(array Count, index Count) Count"},
	{"BytesSet", "bytesSet(array Count, index Count, value Byte)"},
	{"BytesInsert", "bytesInsert(array Count, index Count, value Byte)"},
	{"BytesRemove", "bytesRemove(array Count, index Count) Byte"},
	{"BytesAppend", "bytesAppend(array Count, other Count)"},
	{"BytesAppendStr", "bytesAppendStr(array Count, text String)"},
	{"BytesToStringSpan", "bytesToStringSpan(array Count, at Count, count Count) String"},
	{"BytesFill", "bytesFill(array Count, count Count, value Byte)"},
	{"OsArgs", "osArgs() Count"},
	{"OsEnvironmentVariable", "osEnvironmentVariable(name String, errorAddress Count) String"},
	{"OsExecutablePath", "osExecutablePath(errorAddress Count) String"},
	{"OsCurrentPath", "osCurrentPath() String"},
	{"OsTemporaryPath", "osTemporaryPath(errorAddress Count) String"},
	{"OsProcessId", "osProcessId() Count"},
	{"OsSetExitCode", "osSetExitCode(code Count)"},
	{"OsExitAtOnce", "osExitAtOnce(code Count)"},
	{"OsCommandLineArg", "osCommandLineArg(index Count) Count"},
	{"OsEnvironmentEntry", "osEnvironmentEntry(index Count) Count"},
	{"OsEnterBackgroundPriority", "osEnterBackgroundPriority() Count"},
	{"OsEndChildrenWithProcess", "osEndChildrenWithProcess() Bool"},
	{"OsSetPriority", "osSetPriority(level Count) Count"},
	{"OsPriority", "osPriority() Count"},
	{"OsProcessIsAlive", "osProcessIsAlive(pid Count) Bool"},
	{"OsProcessNamespace", "osProcessNamespace() Count"},
	{"OsEndDescendants", "osEndDescendants(buffer Count, capacity Count) Count"},
	{"OsExecutablePathBytes", "osExecutablePathBytes() Count"},
	{"PagesReserve", "pagesReserve(bytes Count) Count"},
	{"PagesRelease", "pagesRelease(base Count, bytes Count)"},
	{"PagesDrop", "pagesDrop(box Count)"},
	{"HandleClose", "handleClose(handle Count)"},
	{"HandleDrop", "handleDrop(box Count)"},
	{"ProfileTimerCreate", "profileTimerCreate() Count"},
	{"ProfileReadWord", "profileReadWord(base Count, offset Count) Count"},
	{"ProfileWriteWord", "profileWriteWord(base Count, offset Count, value Count)"},
	{"OsProcessSignal", "osProcessSignal(pid Count, signal Count) Count"},
	{"ProfileMachSelfTask", "profileMachSelfTask() Count"},
	{"ProfileMachTaskForPid", "profileMachTaskForPid(a0 Count, a1 Count, a2 Count) Count"},
	{"ProfileMachTaskThreads", "profileMachTaskThreads(a0 Count, a1 Count, a2 Count) Count"},
	{"ProfileMachThreadInfo", "profileMachThreadInfo(a0 Count, a1 Count, a2 Count, a3 Count) Count"},
	{"ProfileMachReadMemory", "profileMachReadMemory(a0 Count, a1 Count, a2 Count, a3 Count, a4 Count) Count"},
	{"ProfileMachTaskInfo", "profileMachTaskInfo(a0 Count, a1 Count, a2 Count, a3 Count) Count"},
	{"ProfileMachReleasePort", "profileMachReleasePort(a0 Count, a1 Count) Count"},
	{"ProfileMachReleaseMemory", "profileMachReleaseMemory(a0 Count, a1 Count, a2 Count) Count"},
	{"ProfileMachSample", "profileMachSample(a0 Count, a1 Count, a2 Count, a3 Count, a4 Count, a5 Count) Count"},
	{"ProfileSleepMicros", "profileSleepMicros(a0 Count)"},
	{"ProfileOpenTarget", "profileOpenTarget(a0 Count) Count"},
	{"ProfileNextThread", "profileNextThread(a0 Count, a1 Count) Count"},
	{"ProfileThreadId", "profileThreadId(a0 Count) Count"},
	{"ProfileThreadCycles", "profileThreadCycles(a0 Count) Count"},
	{"ProfileSample", "profileSample(a0 Count, a1 Count, a2 Count, a3 Count, a4 Count, a5 Count) Count"},
	{"ProfileTimerWait", "profileTimerWait(a0 Count, a1 Count)"},
	{"ProfileNowFileTime", "profileNowFileTime() Count"},
	{"ProfileModuleSnapshot", "profileModuleSnapshot(a0 Count) Count"},
	{"ProfileModuleFirst", "profileModuleFirst(a0 Count, a1 Count) Count"},
	{"ProfileModuleNext", "profileModuleNext(a0 Count, a1 Count) Count"},
	{"ProfileQueryProcess", "profileQueryProcess(a0 Count, a1 Count, a2 Count, a3 Count) Count"},
	{"ProfileReadRemote", "profileReadRemote(a0 Count, a1 Count, a2 Count, a3 Count) Count"},
	{"ProfileClose", "profileClose(a0 Count)"},
	{"ProfileSeizedOpen", "profileSeizedOpen(a0 Count, a1 Count) Count"},
	{"ProfileSeizedKill", "profileSeizedKill(a0 Count, a1 Count)"},
	{"PortReadMemory", "portReadMemory(a0 Count, a1 Count, a2 Count, a3 Count, a4 Count) Count"},
	{"PortWriteMemory", "portWriteMemory(a0 Count, a1 Count, a2 Count, a3 Count, a4 Count) Count"},
	{"PortReadContext", "portReadContext(a0 Count, a1 Count) Count"},
	{"PortWriteContext", "portWriteContext(a0 Count, a1 Count) Count"},
	{"PortWaitEvent", "portWaitEvent(a0 Count, a1 Count) Count"},
	{"PortContinueEvent", "portContinueEvent(a0 Count, a1 Count, a2 Count) Count"},
	{"PortBreakProcess", "portBreakProcess(a0 Count) Count"},
	{"PortDetachProcess", "portDetachProcess(a0 Count) Count"},
	{"PortProtectRegion", "portProtectRegion(a0 Count, a1 Count, a2 Count, a3 Count, a4 Count) Count"},
	{"PortFlushCode", "portFlushCode(a0 Count, a1 Count, a2 Count) Count"},
	{"PortCloseHandle", "portCloseHandle(a0 Count) Count"},
	{"PortSuspendThread", "portSuspendThread(a0 Count) Count"},
	{"PortResumeThread", "portResumeThread(a0 Count) Count"},
	{"TraceRequest", "traceRequest(a0 Count, a1 Count, a2 Count, a3 Count) Count"},
	{"TraceeRead", "traceeRead(a0 Count, a1 Count, a2 Count, a3 Count, a4 Count) Count"},
	{"TraceAwait", "traceAwait(a0 Count, a1 Count, a2 Count) Count"},
	{"TraceThreadSignal", "traceThreadSignal(a0 Count, a1 Count, a2 Count) Count"},
	{"ShmCreate", "shmCreate(name String, bytes Count) Count"},
	{"ShmAdopt", "shmAdopt(name String, bytes Count) Count"},
	{"ShmMap", "shmMap(handle Count, bytes Count) Count"},
	{"ShmReadWord", "shmReadWord(base Count, offset Count) Count"},
	{"ShmWriteWord", "shmWriteWord(base Count, offset Count, value Count)"},
	{"ShmCopyOut", "shmCopyOut(base Count, offset Count, count Count) Count"},
	{"ShmClose", "shmClose(handle Count, base Count, bytes Count, name String)"},
	{"ShmRelease", "shmRelease(handle Count, base Count, bytes Count)"},
	{"DescendantsTrackedAlways", "descendantsTrackedAlways() Bool"},
	{"DescendantsTrackedOnToken", "descendantsTrackedOnToken() Bool"},
	{"DescendantsAtStart", "descendantsAtStart()"},
	{"DescendantTracking", "descendantTracking(scheduler Count) Count"},
	{"HashEnvironmentHonoured", "hashEnvironmentHonoured() Bool"},
	{"HashEnvironmentIgnored", "hashEnvironmentIgnored() Bool"},
	{"PreemptSlice", "preemptSlice() Count"},
	{"PreemptSliceFast", "preemptSliceFast() Count"},
	{"HashAtStart", "hashAtStart()"},
	{"CpuAtStart", "cpuAtStart()"},
	{"ProcessHashState", "processHashState() Count"},
	{"OsClockNanos", "osClockNanos() Count"},
	{"OsClockMillis", "osClockMillis() Count"},
	{"OsTickMillis", "osTickMillis() Count"},
	{"OsThreadCpuTicks", "osThreadCpuTicks() Count"},
	{"OsUnixNanos", "osUnixNanos() Count"},
	{"OsHttpDateInto", "osHttpDateInto(buffer Count, at Count)"},
	{"OsUnixSeconds", "osUnixSeconds() Count"},
	{"OsMachineCpuCount", "machineCpuCount() Count"},
	{"OsProcessorCount", "osProcessorCount() Count"},
	{"OsPathFrom", "osPathFrom(path String, errorAddress Count) String"},
	{"OsReadText", "osReadText(path String, errorAddress Count) String"},
	{"OsReadBinary", "osReadBinary(path String, errorAddress Count) Count"},
	{"OsWriteTextMode", "osWriteTextMode(path String, content String, executable Bool, errorAddress Count)"},
	{"OsWriteBinaryModeSpan", "osWriteBinaryModeSpan(path String, content Count, at Count, count Count, executable Bool, errorAddress Count)"},
	{"OsRename", "osRename(source String, destination String, errorAddress Count)"},
	{"OsRenameNew", "osRenameNew(source String, destination String, errorAddress Count)"},
	{"OsDelete", "osDelete(path String, errorAddress Count)"},
	{"OsFileInfo", "osFileInfo(path String, size Count, created Count, accessed Count, attributes Count, errorAddress Count) Count"},
	{"OsFileMode", "osFileMode(path String, followLinks Bool, errorAddress Count) Count"},
	{"OsReadLink", "osReadLink(path String, errorAddress Count) String"},
	{"OsIsDirectory", "osIsDirectory(path String) Bool"},
	{"OsExists", "osExists(path String) Bool"},
	{"OsCreateDirectory", "osCreateDirectory(path String) Bool"},
	{"OsDeleteDirectory", "osDeleteDirectory(path String, errorAddress Count)"},
	{"OsList", "osList(path String, errorAddress Count) Count"},
	{"FileOpenRead", "fileOpenRead(path Count, errorAddress Count) Count"},
	{"FileOpenWrite", "fileOpenWrite(path Count, errorAddress Count) Count"},
	{"FileOpenWriteExecutable", "fileOpenWriteExecutable(path Count, errorAddress Count) Count"},
	{"FileOpenCreateNew", "fileOpenCreateNew(path Count, errorAddress Count) Count"},
	{"FileOpenAppend", "fileOpenAppend(path Count, errorAddress Count) Count"},
	{"DirectoryResolve", "directoryResolve(path Count, errorAddress Count) Count"},
	{"FileReadAppending", "fileReadAppending(handle Count, buffer Count, most Count, errorAddress Count) Count"},
	{"FileWrite", "fileWrite(handle Count, buffer Count, errorAddress Count) Count"},
	{"FileSync", "fileSync(handle Count, errorAddress Count)"},
	{"FileSize", "fileSize(handle Count, errorAddress Count) Count"},
	{"FilePosition", "filePosition(handle Count, errorAddress Count) Count"},
	{"FileClose", "fileClose(handle Count, errorAddress Count)"},
	{"SocketListen", "socketListen(address Count, port Count, errorAddress Count) Count"},
	{"SocketBoundPort", "socketBoundPort(socket Count, errorAddress Count) Count"},
	{"SocketAccept", "socketAccept(socket Count, errorAddress Count) Count"},
	{"SocketConnect", "socketConnect(address Count, port Count, ms Count, errorAddress Count) Count"},
	{"SocketReadAppending", "socketReadAppending(socket Count, buffer Count, most Count, errorAddress Count) Count"},
	{"SocketSendFrom", "socketSendFrom(socket Count, buffer Count, at Count, count Count, errorAddress Count) Count"},
	{"SocketSendPair", "socketSendPair(socket Count, first Count, at Count, second Count, errorAddress Count) Count"},
	{"SocketSendFile", "socketSendFile(socket Count, file Count, count Count, errorAddress Count) Count"},
	{"SocketSetReadDeadline", "socketSetReadDeadline(socket Count, ms Count)"},
	{"SocketSetWriteDeadline", "socketSetWriteDeadline(socket Count, ms Count)"},
	{"SocketSetKeepAlive", "socketSetKeepAlive(socket Count, ms Count, errorAddress Count)"},
	{"SocketTimedOut", "socketTimedOut(socket Count) Bool"},
	{"SocketShutdownWrite", "socketShutdownWrite(socket Count, errorAddress Count)"},
	{"SocketClose", "socketClose(socket Count, errorAddress Count)"},
	{"SocketResolve", "socketResolve(host Count, errorAddress Count) Count"},
	{"SocketNotify", "socketNotify(socket Count, mode Count, record Count)"},
	{"SocketTryRead", "socketTryRead(socket Count, buffer Count, most Count, errorAddress Count) Count"},
	{"SocketTrySend", "socketTrySend(socket Count, buffer Count, at Count, count Count, errorAddress Count) Count"},
	{"SocketTryAccept", "socketTryAccept(socket Count, errorAddress Count) Count"},
	{"OsRun", "osRun(executable String, arguments Count, deadlineMs Count, stdout Count, stderr Count, errorAddress Count) Count"},
	{"OsRunIn", "osRunIn(executable String, arguments Count, directory String, deadlineMs Count, stdout Count, stderr Count, errorAddress Count) Count"},
	{"OsRunCommandLine", "osRunCommandLine(line String, errorAddress Count) Count"},
	{"OsRunInput", "osRunInput(executable String, arguments Count, input String, deadlineMs Count, stdout Count, stderr Count, errorAddress Count) Count"},
	{"SubprocessSpawn", "subprocessSpawn(argv Count, argc Count, cwd String, env Count, envInherit Count, stdinKind Count, stdinData String, stdoutKind Count, stdoutData String, stdoutLimit Count, stderrKind Count, stderrData String, stderrLimit Count, flags Count, stdinLength Count) Count"},
	{"SubprocessGetPid", "subprocessGetPid(handle Count) Count"},
	{"SubprocessWaitCollect", "subprocessWaitCollect(handle Count, ms Count) Count"},
	{"SubprocessResultStatusKind", "subprocessResultStatusKind(result Count) Count"},
	{"SubprocessResultStatusCode", "subprocessResultStatusCode(result Count) Count"},
	{"SubprocessResultStdout", "subprocessResultStdout(result Count) Count"},
	{"SubprocessResultStderr", "subprocessResultStderr(result Count) Count"},
	{"SubprocessResultDurationMs", "subprocessResultDurationMs(result Count) Count"},
	{"SubprocessResultRelease", "subprocessResultRelease(result Count)"},
	{"SubprocessReleaseHandle", "subprocessReleaseHandle(handle Count)"},
	{"SubprocessEndTree", "subprocessEndTree(handle Count) Count"},
	{"SubprocessSpawnStreaming", "subprocessSpawnStreaming(argv Count, argc Count, cwd String, flags Count, env Count, envInherit Count) Count"},
	{"SubprocessReadAvailable", "subprocessReadAvailable(handle Count, stream Count, most Count) Count"},
	{"SubprocessStdoutState", "subprocessStdoutState(handle Count) Count"},
	{"SubprocessStderrState", "subprocessStderrState(handle Count) Count"},
	{"SubprocessWriteStdinAll", "subprocessWriteStdinAll(handle Count, data String) Count"},
	{"SubprocessWriteStdinBytes", "subprocessWriteStdinBytes(handle Count, data String, length Count) Count"},
	{"SubprocessQueueStdin", "subprocessQueueStdin(handle Count, data String, length Count) Count"},
	{"SubprocessPushStdin", "subprocessPushStdin(handle Count) Count"},
	{"SubprocessAwaitStdinWritable", "subprocessAwaitStdinWritable(handle Count, passes Count) Count"},
	{"SubprocessCloseStdin", "subprocessCloseStdin(handle Count)"},
	{"SubprocessWaitExit", "subprocessWaitExit(handle Count, ms Count) Count"},
	{"SubprocessPollExit", "subprocessPollExit(handle Count) Count"},
	{"SubprocessExitSignal", "subprocessExitSignal(handle Count) Count"},
	{"SubprocessLastErrorCode", "subprocessLastErrorCode() Count"},
	{"SubprocessLastErrorMessage", "subprocessLastErrorMessage() Count"},
	{"SubprocessResolveOnPath", "subprocessResolveOnPath(name String) Count"},
	{"OsReadStdin", "osReadStdin(most Count) Count"},
	{"OsWriteStandard", "osWriteStandard(stream Count, bytes Count)"},
	{"LogStream", "logStream(stream Count) Count"},
	{"LogOpenFile", "logOpenFile(path Count, errorAddress Count) Count"},
	{"LogOpenRootFile", "logOpenRootFile(path Count, errorAddress Count) Count"},
	{"LogWrite", "logWrite(id Count, bytes Count)"},
	{"LogDropped", "logDropped(id Count) Count"},
	{"LogEnd", "logEnd(id Count, errorAddress Count)"},
	{"LogOpen", "logOpen(writer Count) Count"},
	{"LogTake", "logTake(id Count) Count"},
	{"LogEnter", "logEnter(id Count) Count"},
	{"LogLeave", "logLeave(id Count)"},
	{"LogStandardWrite", "logStandardWrite(stream Count, data Count, length Count)"},
	{"ScratchBytes", "scratchBytes() Count"},
	{"ReturnScratchBytes", "returnScratchBytes(bytes Count)"},
	{"OsStdoutWantsColor", "osStdoutWantsColor() Bool"},
	{"DebugLaunch", "debugLaunch(executable String, arguments Count, outputToError Bool, errorAddress Count) Count"},
	{"DebugWaitEvent", "debugWaitEvent(budgetMs Count) Count"},
	{"DebugContinueEvent", "debugContinueEvent(processId Count, thread Count, unhandled Bool) Bool"},
	{"DebugReadMemory", "debugReadMemory(process Count, address Count, count Count, errorAddress Count) Count"},
	{"DebugWriteCode", "debugWriteCode(process Count, address Count, content Count, errorAddress Count)"},
	{"DebugReadContext", "debugReadContext(thread Count, errorAddress Count) Count"},
	{"DebugWriteContext", "debugWriteContext(thread Count, context Count, errorAddress Count)"},
	{"DebugSuspend", "debugSuspend(thread Count) Bool"},
	{"DebugResume", "debugResume(thread Count) Bool"},
	{"DebugBreakIn", "debugBreakIn(process Count) Bool"},
	{"DebugDetach", "debugDetach(processId Count) Bool"},
	{"DebugCloseHandle", "debugCloseHandle(handle Count)"},
	{"DebugTerminate", "debugTerminate(process Count, exitCode Count) Bool"},
}

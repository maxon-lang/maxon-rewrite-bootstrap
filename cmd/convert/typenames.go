package main

import (
	"regexp"
	"slices"
)

// typeNamesHere are the types of maxon's that minimaxon types as another: the payload of WaitDeadline.within is a Count here,
// where maxon's is its own alias of that range.
var typeNamesHere = map[string]string{"WaitDeadlineMs": "Count"}

// rewriteTypeNames writes each name of typeNamesHere as minimaxon's, but in a text that declares the type itself, which keeps
// its own.
func rewriteTypeNames(lines []sourceLine) {
	for i := range lines {
		l := &lines[i]
		for k, t := range l.code {
			here, ok := typeNamesHere[t.text]
			if ok && t.kind == tokIdent && (k == 0 || l.code[k-1].text != ".") && !declaresType(lines, t.text) {
				l.code[k].text = here
			}
		}
	}
}

// libraryBesideBuiltins are the types of maxon's Subprocess library that minimaxon also builds in. The library declares each
// as its own, so that a program can name either: the library's is written with besideBuiltinPrefix until the built-ins go
// (stdlib/system/subprocess/Subprocess.maxon, which has graduated, writes them so), and a spec test's program that runs a
// child through the library names them so.
var libraryBesideBuiltins = []string{"CollectedOutput", "Executable", "Subprocess", "SubprocessError", "WaitDeadline"}

// besideBuiltinPrefix starts the name of a type of libraryBesideBuiltins that the library declares.
const besideBuiltinPrefix = "Mx"

// builtinsOfTheBuiltInTypes are the built-ins that take the built-in Executable (Debuggee.launch, runWithInput) or WaitDeadline
// (the waiting removeTree and removeContents), so that a program that reaches one cannot name the library's.
var builtinsOfTheBuiltInTypes = []string{"Debuggee", "runWithInput"}

// builtinsTakingWaitDeadline are the built-ins whose WaitDeadline is the built-in one, which a program names beside them.
var builtinsTakingWaitDeadline = []string{"removeTree", "removeContents"}

// libraryOnlySubprocessTypes are the types of the library's Subprocess that the built-ins have no counterpart of, besides
// Subprocess itself: a program that names one runs a child through the library.
var libraryOnlySubprocessTypes = []string{"Subprocess", "Configuration", "InputSource", "OutputDestination", "WorkingDirectory", "TerminationStatus", "PlatformOptions", "StreamingSubprocess", "StdioStream", "TreeEnd", "ExitPoll", "TerminationPoll"}

// buildsLibraryError matches a program's making of a case of SubprocessError that carries a payload, which the library's union
// has and the built-in enum, whose cases carry none, does not.
var buildsLibraryError = regexp.MustCompile(`(^|[^A-Za-z0-9_.])SubprocessError[.](executableNotFound|spawnFailed|ioFailed|timeout|treeNotEnded|detachRefused|statusLost)[(]`)

// programNames is what the whole of a program (every file of a spec test) says about the names its files write.
type programNames struct {
	// own are the types of libraryTypeNamesHere and libraryBesideBuiltins that the program declares itself, which it keeps.
	own []string
	// ownLog are the types of logLibraryTypes that the program declares itself, which it keeps.
	ownLog []string
	// spawned are the types that the program spawns, which are declared with `service` (README, "Services").
	spawned []string
	// interfaceArities are the number of associated types of each generic interface that any file of the program declares, so
	// that a conformance in one file parenthesizes the bindings of an interface another file declares.
	interfaceArities map[string]int
	// usesLibrarySubprocess is whether the program runs a child through Subprocess and so names the library's types.
	usesLibrarySubprocess bool
	// expectsError is whether the program is a spec test's that expects a compile error; errorLines are the lines of the
	// test's block that its expectation names, and lineOffset is how many lines of the block stand before the program's.
	expectsError bool
	errorLines   []int
	lineOffset   int
}

// programNamesOf reads the names of a program from its source, all its files together.
func programNamesOf(src string) programNames {
	lines := splitLines(src)
	names := programNames{}
	for _, name := range libraryTypeNamesHere {
		if declaresType(lines, name.maxon) {
			names.own = append(names.own, name.maxon)
		}
	}
	for _, name := range libraryBesideBuiltins {
		if declaresType(lines, name) {
			names.own = append(names.own, name)
		}
	}
	names.ownLog = ownLogTypes(lines)
	names.spawned = spawnedTypesIn(lines)
	names.interfaceArities = interfaceArities(lines)
	words := wordsOf(src)
	names.usesLibrarySubprocess = (slices.ContainsFunc(libraryOnlySubprocessTypes, func(word string) bool { return words[word] && !declaresType(lines, word) }) || buildsLibraryError.MatchString(src) && !declaresType(lines, "SubprocessError")) &&
		!slices.ContainsFunc(builtinsOfTheBuiltInTypes, func(word string) bool { return words[word] }) &&
		!(words["WaitDeadline"] && slices.ContainsFunc(builtinsTakingWaitDeadline, func(word string) bool { return words[word] }))
	return names
}

// renameProgramBesideBuiltins writes each type of libraryBesideBuiltins that a program names, and does not declare, as the
// library's.
func renameProgramBesideBuiltins(lines []sourceLine, own []string) {
	for i := range lines {
		l := &lines[i]
		for k, t := range l.code {
			if t.kind == tokIdent && slices.Contains(libraryBesideBuiltins, t.text) && !slices.Contains(own, t.text) && (k == 0 || l.code[k-1].text != ".") {
				l.code[k].text = besideBuiltinPrefix + t.text
			}
		}
	}
}

// libraryTypeNamesHere are the types of maxon's library that minimaxon names otherwise (README, "Where it differs from
// Maxon"): maxon's Slot, one value or none, is Cell here. stdlib/files.txt names the module and file it went to, which has
// graduated since.
var libraryTypeNamesHere = []struct{ maxon, here string }{{"Slot", "Cell"}}

// renameLibraryTypes writes each type of libraryTypeNamesHere that the text names as minimaxon's, in a spec test's program
// and in any file that names it: Cell is the library's own file now (stdlib/collections/cell/Cell.maxon, graduated), so no
// file the conversion reads declares the type. A program that declares a type of that name, or takes a type parameter of
// it, names its own and keeps it, as does a file of a program whose other files declare it (ownTypes).
func renameLibraryTypes(lines []sourceLine, ownTypes []string) {
	for _, name := range libraryTypeNamesHere {
		old, here := name.maxon, name.here
		if declaresType(lines, old) || slices.Contains(ownTypes, old) {
			continue
		}
		for i := range lines {
			l := &lines[i]
			for k, t := range l.code {
				if t.kind == tokIdent && t.text == old && (k == 0 || l.code[k-1].text != ".") {
					l.code[k].text = here
				}
			}
		}
	}
}

// declaresType says whether the text declares a type, an enum, a union, an interface or a typealias named name, or takes
// a type parameter of that name.
func declaresType(lines []sourceLine, name string) bool {
	for _, l := range lines {
		at := skipModifiers(l.code)
		if at+1 < len(l.code) && slices.Contains([]string{"type", "enum", "union", "interface", "typealias"}, l.code[at].text) && l.code[at+1].text == name {
			return true
		}
		inUses := false
		for _, t := range l.code {
			switch {
			case t.kind == tokIdent && t.text == "uses":
				inUses = true
			case t.kind == tokIdent && (t.text == "implements" || t.text == "where"):
				inUses = false
			case inUses && t.kind == tokIdent && t.text == name:
				return true
			}
		}
	}
	return false
}

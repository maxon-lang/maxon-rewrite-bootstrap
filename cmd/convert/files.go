package main

import (
	"slices"
)

// The rules of a program's open file and socket, over the library's __ManagedFile (stdlib/system/file/managedFile.maxon) and
// __ManagedSocket: a buffer of bytes and the labels of a call's arguments.

// fileBuffersAlias is the typealias of a buffer of bytes that the library declares beside __ManagedFile, through which a
// converted file calls a static of the buffer, since a static is called through a typealias of an instance.
const fileBuffersAlias = "ByteMemory"

// rewriteFileBuffers writes maxon's bare buffer, __ManagedMemory, as a buffer of bytes in a file that names __ManagedFile or
// __ManagedSocket (a spec program's), whose rows read and write bytes: the type as `__ManagedMemory with Byte`, and the create of one of the element size 1 through
// the library's alias, `ByteMemory.create(n, 1)`. A bare buffer that some other code of the file names is no file's, and the
// file is left as it is.
func rewriteFileBuffers(lines []sourceLine) {
	if !slices.ContainsFunc(lines, func(l sourceLine) bool {
		return !l.removed && slices.ContainsFunc(l.code, func(t token) bool {
			return t.kind == tokIdent && (t.text == "__ManagedFile" || t.text == "__ManagedSocket")
		})
	}) {
		return
	}
	for i := range lines {
		if lines[i].removed {
			continue
		}
		lines[i].code = labelFileCalls(bytesBuffers(lines[i].code))
	}
}

// fileCallLabels are the labels of the parameters after the first of the methods of __ManagedFile that
// maxon's code gives by their place, which only a built-in's parameter may be given by here: `readAppending(managed, most)` is
// `readAppending(managed, most: most)`.
var fileCallLabels = map[string][]string{"readAppending": {"most"}}

// labelFileCalls is a line's code with each argument after the first of each call of fileCallLabels given by its label.
func labelFileCalls(code []token) []token {
	for k := 1; k+1 < len(code); k++ {
		labels, ok := fileCallLabels[code[k].text]
		if !ok || code[k-1].text != "." || code[k+1].text != "(" {
			continue
		}
		depth := 0
		next := 0
		for j := k + 1; j < len(code) && next < len(labels); j++ {
			switch code[j].text {
			case "(", "[":
				depth++
			case ")", "]":
				depth--
			}
			if depth == 0 {
				break
			}
			if depth == 1 && code[j].text == "," {
				if j+2 < len(code) && code[j+2].text == ":" {
					break
				}
				code = slices.Concat(code[:j+1], []token{{kind: tokIdent, text: labels[next]}, {kind: tokPunct, text: ":"}}, code[j+1:])
				next++
			}
		}
	}
	return code
}

// bytesBuffers is a line's code with each bare __ManagedMemory a buffer of bytes.
func bytesBuffers(code []token) []token {
	var out []token
	for k := range code {
		t := code[k]
		if t.kind != tokIdent || t.text != "__ManagedMemory" || k+1 < len(code) && code[k+1].text == "with" {
			out = append(out, t)
			continue
		}
		if k+2 < len(code) && code[k+1].text == "." && code[k+2].text == "create" {
			out = append(out, token{kind: tokIdent, text: fileBuffersAlias})
			continue
		}
		out = append(out, t, token{kind: tokIdent, text: "with"}, token{kind: tokIdent, text: "Byte"})
	}
	return out
}

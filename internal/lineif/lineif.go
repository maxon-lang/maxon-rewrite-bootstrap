// Package lineif writes Maxon's block ifs that the single-line form says the same in that form (README, "The subset"), by
// the rule that `minimaxon rewrite --single-line-if` follows (self/syntax/lineif.maxon), over text in fmt's layout, where
// an if is three lines of a known shape. The converter (convert/) and the generators that write Maxon put their output through it.
package lineif

import (
	"strings"
	"unicode/utf8"
)

const (
	// lineIfWidth and tabColumns are lineif.maxon's: the widest a single-line if is written, with a tab of its indent
	// taking tabColumns columns.
	lineIfWidth = 120
	tabColumns  = 4
)

// lineIfRefused are the words that start a statement the single-line form does not take: a declaration or a block. A
// block try is `try` and its label, which an expression's `try` never has after it.
var lineIfRefused = []string{"let ", "var ", "@", "if ", "while ", "for ", "parallel ", "match ", "when ", "try '"}

// Write is text with every block if that the single-line form says the same written in it: an if with no else whose
// block is one statement that the form takes, laid out as its header, the statement on one line and its end, with no
// comment on those lines, no break or continue in it that names its label, and a single-line form at most lineIfWidth wide.
func Write(text string) string {
	lines := strings.SplitAfter(text, "\n")
	out := make([]string, 0, len(lines))
	for i := 0; i < len(lines); i++ {
		if i+2 < len(lines) {
			if line, ok := lineIf(lines[i], lines[i+1], lines[i+2]); ok {
				out = append(out, line)
				i += 2
				continue
			}
		}
		out = append(out, lines[i])
	}
	return strings.Join(out, "")
}

// lineIf is the single-line if that the three lines say, when they are a block if that the form says the same.
func lineIf(header, body, end string) (string, bool) {
	header, body, end = strings.TrimSuffix(header, "\n"), strings.TrimSuffix(body, "\n"), strings.TrimSuffix(end, "\n")
	code := strings.TrimLeft(header, "\t")
	indent := header[:len(header)-len(code)]
	if !strings.HasPrefix(code, "if ") || !strings.HasSuffix(code, "'") || strings.HasPrefix(code, "if try ") || strings.HasPrefix(code, "if let ") || strings.HasPrefix(code, "if var ") {
		return "", false
	}
	open := strings.LastIndex(code[:len(code)-1], " '")
	if open < 0 {
		return "", false
	}
	label := code[open+2 : len(code)-1]
	cond := code[len("if "):open]
	if !strings.HasPrefix(body, indent+"\t") || strings.HasPrefix(body, indent+"\t\t") {
		return "", false
	}
	stmt := body[len(indent)+1:]
	if end != indent+"end" && end != indent+"end '"+label+"'" {
		return "", false
	}
	if hasComment(code) || hasComment(stmt) || hasComment(end) || !takesLine(stmt, label) {
		return "", false
	}
	line := "if " + cond + " then " + stmt
	if len(indent)*tabColumns+utf8.RuneCountInString(line) > lineIfWidth {
		return "", false
	}
	return indent + line + "\n", true
}

// takesLine is whether stmt is a statement that the single-line form takes, in the block of an if labelled label: not a
// declaration, a block or a tuple assignment, and no break or continue that names the if's own label, which leaves the if.
func takesLine(stmt, label string) bool {
	for _, word := range lineIfRefused {
		if strings.HasPrefix(stmt, word) {
			return false
		}
	}
	if strings.HasPrefix(stmt, "(") && strings.Contains(stmt, " = ") {
		return false
	}
	return stmt != "break '"+label+"'" && stmt != "continue '"+label+"'"
}

// hasComment is whether a line of code holds a comment: a // or /* outside its strings and quoted labels and characters.
func hasComment(code string) bool {
	var closers []byte
	for i := 0; i < len(code); i++ {
		c := code[i]
		if n := len(closers); n > 0 && closers[n-1] != '}' {
			switch {
			case c == '\\':
				i++
			case c == '{' && closers[n-1] == '"':
				closers = append(closers, '}')
			case c == closers[n-1]:
				closers = closers[:n-1]
			}
			continue
		}
		switch {
		case c == '"' || c == '\'':
			closers = append(closers, c)
		case c == '{':
			closers = append(closers, '}')
		case c == '}' && len(closers) > 0:
			closers = closers[:len(closers)-1]
		case c == '/' && i+1 < len(code) && (code[i+1] == '/' || code[i+1] == '*'):
			return true
		}
	}
	return false
}

// Code is a generated file's code as Write leaves it when the file at path is Maxon, and as it is otherwise.
func Code(path string, code []byte) []byte {
	if !strings.HasSuffix(path, ".maxon") {
		return code
	}
	return []byte(Write(string(code)))
}

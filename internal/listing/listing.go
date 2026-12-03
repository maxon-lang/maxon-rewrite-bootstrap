// Package listing reads stdlib/files.txt, the listing of the files of maxon's library that minimaxon's library holds: a line
// is `file module [name] [graduated]`, the file's path in maxon's library, the module's directory under stdlib/ in slashes
// (`text/string`), the name of the file there when it is not the file's own, and `graduated` for a file that is written by
// hand now. cmd/gate's regeneration of the library reads it here; the converter (convert/listing.maxon) and the generator of
// the spec runner's tiers (gen/library) read it in Maxon.
package listing

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Graduated is the last word of a line whose file has graduated.
const Graduated = "graduated"

// RootModule is the listing's name for the library's root, which holds no file.
const RootModule = "."

// Entry is one line of the listing.
type Entry struct {
	// Source is the file's path in maxon's library, in the system's separators.
	Source string
	// Module is the module's directory under stdlib/, in slashes.
	Module string
	// Name is the file's name in its module.
	Name      string
	Graduated bool
}

// Read reads the listing at path.
func Read(listing string) ([]Entry, error) {
	text, err := os.ReadFile(listing)
	if err != nil {
		return nil, err
	}
	return Parse(listing, string(text))
}

// Parse reads the text of the listing, which file names in its errors.
func Parse(file, text string) ([]Entry, error) {
	var entries []Entry
	for line := range strings.SplitSeq(text, "\n") {
		words := strings.Fields(line)
		switch len(words) {
		case 0:
			continue
		case 1:
			return nil, fmt.Errorf("%s: '%s' names no module: write the module's directory after the file", file, line)
		}
		if words[1] == RootModule {
			return nil, fmt.Errorf("%s: '%s' is a file of the library's root, which holds none: name its module", file, line)
		}
		e := Entry{Source: filepath.FromSlash(words[0]), Module: words[1], Name: filepath.Base(words[0])}
		rest := words[2:]
		if n := len(rest); n > 0 && rest[n-1] == Graduated {
			e.Graduated = true
			rest = rest[:n-1]
		}
		switch len(rest) {
		case 0:
		case 1:
			e.Name = rest[0]
		default:
			return nil, fmt.Errorf("%s: '%s' has more than a file, a module, a name and %s", file, line, Graduated)
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// DirectoryModules maps each directory of maxon's library that holds a listed file, in slashes, to the module its files go
// to, where they all go to one: maxon's `helpers/tls` is minimaxon's `net/tls`. A directory whose files go to several
// modules (maxon's root, `helpers/crypto`) is left out. The directories are sorted.
func DirectoryModules(entries []Entry) ([]string, map[string]string) {
	modules := map[string]string{}
	split := map[string]bool{}
	for _, e := range entries {
		dir := path.Dir(filepath.ToSlash(e.Source))
		if m, ok := modules[dir]; ok && m != e.Module {
			split[dir] = true
		}
		modules[dir] = e.Module
	}
	var dirs []string
	for dir := range modules {
		if split[dir] {
			delete(modules, dir)
			continue
		}
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	return dirs, modules
}

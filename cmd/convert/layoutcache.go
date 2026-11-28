package main

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/gob"
	"os"
	"path/filepath"
)

// A conversion formats every snippet it writes with the compiler, which is most of its time. The layout of a text is a
// function of the text and of the formatter, so a run that is told what the formatter is (--layout-key) keeps what it was
// given in a file (--layout-cache) and takes the layout of a text it has seen from it. The caller owns the key: it must
// change whenever the formatter's output for some text can, and it is the only thing that says so. A cache of another key, a
// file that is missing or one that does not decode is an empty cache, never an error, since it is rebuilt by the run that
// found it so.

type textDigest [sha256.Size]byte

// cachedLayout is a laidOut as a file holds it.
type cachedLayout struct {
	Text      string
	Formatted bool
	Rejected  string
}

// layoutFile is the cache file: the key it was written for and the layouts, each by its text's digest.
type layoutFile struct {
	Key     string
	Digests []textDigest
	Layouts []cachedLayout
}

// layoutCache holds the layouts of the texts of the last run that wrote it, and which of them this run used.
type layoutCache struct {
	path    string
	key     string
	entries map[textDigest]cachedLayout
	used    map[textDigest]bool
	// loaded is how many entries the file had, so that a run that used and added exactly those writes nothing.
	loaded int
}

// openLayoutCache reads the cache at path, empty when the file is not one written for key.
func openLayoutCache(path, key string) *layoutCache {
	c := &layoutCache{path: path, key: key, entries: map[textDigest]cachedLayout{}, used: map[textDigest]bool{}}
	f, err := os.Open(path)
	if err != nil {
		return c
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return c
	}
	var file layoutFile
	if err := gob.NewDecoder(zr).Decode(&file); err != nil || file.Key != key || len(file.Digests) != len(file.Layouts) {
		return c
	}
	for i, d := range file.Digests {
		c.entries[d] = file.Layouts[i]
	}
	c.loaded = len(c.entries)
	return c
}

// take is the cached layout of text, marked used.
func (c *layoutCache) take(text string) (laidOut, bool) {
	d := sha256.Sum256([]byte(text))
	e, ok := c.entries[d]
	if !ok {
		return laidOut{}, false
	}
	c.used[d] = true
	return laidOut{text: e.Text, formatted: e.Formatted, rejected: e.Rejected}, true
}

// put keeps the layout of text.
func (c *layoutCache) put(text string, l laidOut) {
	d := sha256.Sum256([]byte(text))
	c.entries[d] = cachedLayout{Text: l.text, Formatted: l.formatted, Rejected: l.rejected}
	c.used[d] = true
}

// save writes the layouts this run used, so that a text no run reads any more is dropped, unless that is the file as it is.
func (c *layoutCache) save() {
	if len(c.used) == c.loaded && len(c.used) == len(c.entries) {
		return
	}
	file := layoutFile{Key: c.key}
	for d, e := range c.entries {
		if c.used[d] {
			file.Digests = append(file.Digests, d)
			file.Layouts = append(file.Layouts, e)
		}
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		fail(err)
	}
	// Written whole beside the cache and renamed over it, so that a run that ends in the middle leaves no half of a file.
	scratch := c.path + ".tmp"
	f, err := os.Create(scratch)
	if err != nil {
		fail(err)
	}
	zw := gzip.NewWriter(f)
	err = gob.NewEncoder(zw).Encode(&file)
	if err == nil {
		err = zw.Close()
	}
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err == nil {
		err = os.Rename(scratch, c.path)
	}
	if err != nil {
		os.Remove(scratch)
		fail(err)
	}
}

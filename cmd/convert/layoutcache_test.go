package main

import (
	"path/filepath"
	"testing"
)

func TestLayoutCacheKeepsLayoutsOfItsKeyAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "layout.cache")
	c := openLayoutCache(path, "one")
	if _, ok := c.take("a"); ok {
		t.Fatal("a new cache holds a layout")
	}
	c.put("a", laidOut{text: "A", formatted: true})
	c.put("b", laidOut{text: "b", rejected: "no"})
	c.save()

	same := openLayoutCache(path, "one")
	if got, ok := same.take("a"); !ok || got != (laidOut{text: "A", formatted: true}) {
		t.Fatalf("a layout kept for its key came back as %v, %v", got, ok)
	}
	if got, ok := same.take("b"); !ok || got.rejected != "no" || got.formatted {
		t.Fatalf("a refusal kept for its key came back as %v, %v", got, ok)
	}
	if _, ok := openLayoutCache(path, "two").take("a"); ok {
		t.Fatal("a layout is taken under a key it was not written for")
	}

	// A run that used one of the two writes only that one.
	same = openLayoutCache(path, "one")
	same.take("a")
	same.save()
	if _, ok := openLayoutCache(path, "one").take("b"); ok {
		t.Fatal("a layout that a run did not use stays in the cache")
	}
}

package main

import (
	"slices"
	"testing"
)

func TestParseSeedArgs(t *testing.T) {
	for _, c := range []struct {
		args []string
		want seedOptions
	}{
		{nil, seedOptions{}},
		{[]string{"--staged"}, seedOptions{staged: true}},
		{[]string{"--from=abc123"}, seedOptions{from: "abc123"}},
		{[]string{"--from=HEAD~2"}, seedOptions{from: "HEAD~2"}},
	} {
		got, err := parseSeedArgs(c.args)
		if err != nil || got != c.want {
			t.Errorf("parseSeedArgs(%q) = %+v, %v; want %+v", c.args, got, err, c.want)
		}
	}
	for _, args := range [][]string{
		{"--staged", "--from=abc"},
		{"--from=abc", "--staged"},
		{"--from="},
		{"--from=a", "--from=b"},
		{"--staged", "--staged"},
		{"--from"},
		{"abc"},
	} {
		if got, err := parseSeedArgs(args); err == nil {
			t.Errorf("parseSeedArgs(%q) = %+v, want it refused", args, got)
		}
	}
}

// A staged renewal builds C0 of the working tree's self/ against HEAD's runtime; one from a revision builds it of that
// revision's self/ and runtime/ alone, never of the working tree's self/, and never stages a stdlib/, which building self/
// does not read.
func TestC0Source(t *testing.T) {
	if _, ok := (seedOptions{}).c0Source(); ok {
		t.Error("a plain renewal builds a C0")
	}
	staged, ok := seedOptions{staged: true}.c0Source()
	if !ok || staged.revision != "HEAD" || !slices.Equal(staged.trees, []string{"runtime"}) || !staged.workingSelf {
		t.Errorf("staged: %+v, %v; want HEAD's runtime/ and the working tree's self/", staged, ok)
	}
	from, ok := seedOptions{from: "abc123"}.c0Source()
	if !ok || from.revision != "abc123" || !slices.Equal(from.trees, []string{"self", "runtime"}) || from.workingSelf {
		t.Errorf("from: %+v, %v; want the self/ and runtime/ of abc123 alone", from, ok)
	}
}

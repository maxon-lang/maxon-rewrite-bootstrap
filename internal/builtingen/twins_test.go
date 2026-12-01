package main

import (
	"slices"
	"strings"
	"testing"
)

// refuses is whether loading the rows fails with a message that contains want.
func refuses(t *testing.T, rows []function, want string) {
	t.Helper()
	defer func() {
		r := recover()
		te, ok := r.(*tableError)
		if !ok {
			t.Fatalf("loading the rows gave %v, want the table error %q", r, want)
		}
		if !strings.Contains(te.msg, want) {
			t.Errorf("loading the rows gave %q, want one that contains %q", te.msg, want)
		}
	}()
	loadFunctions(rows)
}

// withRows is the table's rows with those that match changed by edit.
func withRows(match func(function) bool, edit func(*function)) []function {
	rows := slices.Clone(functions)
	changed := false
	for i := range rows {
		if match(rows[i]) {
			edit(&rows[i])
			changed = true
		}
	}
	if !changed {
		panic("no row matches")
	}
	return rows
}

func row(owner, name, field string) func(function) bool {
	return func(f function) bool { return f.Owner == owner && f.Name == name && f.Field == field }
}

func intrinsicRows(name string) func(function) bool {
	return func(f function) bool { return f.Intrinsic == name }
}

func TestTwinsOfTheTable(t *testing.T) {
	tb := load()
	twins := map[string]string{}
	for _, f := range tb.fns {
		if f.Proven != "" {
			twins[f.Owner+"."+f.Name] = f.Proven
		}
	}
	for key, want := range map[string]string{
		"Array.get": "ArrayGetProven", "Array.set": "ArraySetProven", "FixedArray.get": "FixedArrayGetProven", "FixedArray.set": "FixedArraySetProven",
		"Array.pop": "ArrayPopProven", "Array.remove": "ArrayRemoveProven", "Array.swapRemove": "ArraySwapRemoveProven", "Array.first": "ArrayFirstProven", "Array.last": "ArrayLastProven",
		"Array.slice": "ArrayMakeViewProven",
	} {
		if twins[key] != want {
			t.Errorf("%s has the twin %q, want %q", key, twins[key], want)
		}
	}
}

func TestColumnsOfTheTable(t *testing.T) {
	tb := load()
	byName := map[string]intrinsic{}
	for _, in := range tb.intrinsics {
		byName[in.name] = in
	}
	for _, c := range []struct{ intrinsic, requires, count, measure string }{
		{"ArrayGet", requiresIndexBelow, countKeep, measureNone},
		{"ArrayGetProven", requiresIndexBelow, countKeep, measureNone},
		{"ArraySetProven", requiresIndexBelow, countKeep, measureNone},
		{"ArrayCount", requiresNone, countKeep, measureCount},
		{"FixedArrayCount", requiresNone, countKeep, measureCount},
		{"ArrayIsEmpty", requiresNone, countKeep, measureIsEmpty},
		{"ArrayPush", requiresNone, countGrowOne, measureNone},
		{"ArrayPop", requiresNonEmpty, countShrink, measureNone},
		{"ArrayPopProven", requiresNonEmpty, countShrinkOne, measureNone},
		{"ArrayRemoveProven", requiresIndexBelow, countShrinkOne, measureNone},
		{"ArraySwapRemove", requiresIndexBelow, countShrink, measureNone},
		{"ArraySwapRemoveProven", requiresIndexBelow, countShrinkOne, measureNone},
		{"ArrayLastProven", requiresNonEmpty, countKeep, measureNone},
		{"ArrayResize", requiresNone, countChange, measureNone},
		{"ArrayDropEmpty", requiresNone, countChange, measureNone},
		{"EnumHash", requiresNone, countKeep, measureNone},
		{"ArrayMakeView", requiresRange, countKeep, measureNone},
		{"ArrayMakeViewProven", requiresRange, countKeep, measureNone},
		{"ArrayViewSlice", requiresNone, countKeep, measureNone},
	} {
		in, ok := byName[c.intrinsic]
		if !ok || in.requires != c.requires || in.count != c.count || in.measure != c.measure {
			t.Errorf("%s has %+v, want requires %s, count %s, measure %s", c.intrinsic, in, c.requires, c.count, c.measure)
		}
	}
}

// TestWidthOfTheTable holds what a word read needs in the count to the bytes it reads, which the checker proves a call by, and
// the one element that every other access covers.
func TestWidthOfTheTable(t *testing.T) {
	tb := load()
	byName := map[string]intrinsic{}
	for _, in := range tb.intrinsics {
		byName[in.name] = in
	}
	for _, c := range []struct {
		intrinsic string
		requires  string
		width     int
	}{
		{"StringReadWord64", requiresRoom, 8}, {"StringReadWord64Proven", requiresRoom, 8},
		{"StringReadWord32", requiresRoom, 4}, {"StringReadWord32Proven", requiresRoom, 4},
		{"StringReadWord16", requiresRoom, 2}, {"StringReadWord16Proven", requiresRoom, 2},
		{"ArrayReadWord64", requiresRoom, 8}, {"ArrayReadWord32Proven", requiresRoom, 4}, {"ArrayReadWord16", requiresRoom, 2},
		{"ArrayGet", requiresIndexBelow, defaultWidth}, {"ArrayPop", requiresNonEmpty, defaultWidth},
	} {
		in, ok := byName[c.intrinsic]
		if !ok || in.requires != c.requires || in.width != c.width {
			t.Errorf("%s has %+v, want requires %s of width %d", c.intrinsic, in, c.requires, c.width)
		}
	}
	if byName["StringByteLength"].measure != measureCount {
		t.Errorf("String.byteLength is not a measured count: %+v", byName["StringByteLength"])
	}
}

func TestWidthRefusals(t *testing.T) {
	t.Run("twin of another width", func(t *testing.T) {
		refuses(t, withRows(intrinsicRows("StringReadWord64Proven"), func(f *function) { f.Width = 4 }), "its twin StringReadWord64Proven needs")
	})
	t.Run("a width on another requirement", func(t *testing.T) {
		refuses(t, withRows(row("Array", "get", ""), func(f *function) { f.Width = 2 }), "no other row has one")
	})
	t.Run("a requirement of room with no width", func(t *testing.T) {
		refuses(t, withRows(row("String", "readWord64", ""), func(f *function) { f.Width = 0 }), "says no Width")
	})
}

func TestTwinRefusals(t *testing.T) {
	t.Run("twin throws", func(t *testing.T) {
		refuses(t, withRows(intrinsicRows("ArrayGetProven"), func(f *function) { f.Throws = "ArrayError" }), "twin ArrayGetProven throws")
	})
	t.Run("twin differs", func(t *testing.T) {
		refuses(t, withRows(row("Array", "get", "ArrayGetProven"), func(f *function) { f.Result = "Bool" }), "differs in its owner")
	})
	t.Run("no twin", func(t *testing.T) {
		refuses(t, withRows(row("Array", "get", ""), func(f *function) { f.Proven = "NoSuchTwin" }), "which no row has")
	})
	t.Run("nothing to rely on", func(t *testing.T) {
		rows := withRows(func(f function) bool { return f.Intrinsic == "ArrayGet" || f.Intrinsic == "ArrayGetProven" }, func(f *function) { f.Requires = "" })
		refuses(t, rows, "Requires nothing")
	})
	t.Run("twin needs another fact", func(t *testing.T) {
		refuses(t, withRows(intrinsicRows("ArraySetProven"), func(f *function) { f.Requires = requiresNonEmpty }), "its twin ArraySetProven needs")
	})
	t.Run("twin has another count effect", func(t *testing.T) {
		refuses(t, withRows(intrinsicRows("ArraySetProven"), func(f *function) { f.Count = countChange }), "its twin ArraySetProven needs")
	})
}

func TestColumnRefusals(t *testing.T) {
	t.Run("rows disagree", func(t *testing.T) {
		refuses(t, withRows(row("FixedArray", "get", ""), func(f *function) { f.Requires = requiresNonEmpty }), "disagree on Requires")
	})
	t.Run("unknown value", func(t *testing.T) {
		refuses(t, withRows(row("Array", "count", ""), func(f *function) { f.Measure = "length" }), "which is none of")
	})
	t.Run("count changed by a row that does not mutate", func(t *testing.T) {
		refuses(t, withRows(row("Array", "slice", ""), func(f *function) { f.Count = countShrink }), "no row of it mutates or consumes its receiver")
	})
	t.Run("range requirement without two indexes", func(t *testing.T) {
		refuses(t, withRows(row("Array", "count", ""), func(f *function) { f.Requires = requiresRange }), "names arguments 0 and 1")
	})
	t.Run("index requirement without an index", func(t *testing.T) {
		refuses(t, withRows(row("Array", "count", ""), func(f *function) { f.Requires = requiresIndexBelow }), "names argument 0")
	})
	t.Run("measure that is not a count", func(t *testing.T) {
		refuses(t, withRows(row("Array", "isEmpty", ""), func(f *function) { f.Measure = measureCount }), "gives a Count")
	})
	t.Run("column on a free function", func(t *testing.T) {
		refuses(t, withRows(row("", "freeze", ""), func(f *function) { f.Count = countKeep }), "describe a method")
	})
}

// TestSpansOfTheTable holds the rows whose let array parameters take a view to their span entries, the parameters the span
// entries take as spans, and the rows that cannot have one.
func TestSpansOfTheTable(t *testing.T) {
	tb := load()
	spans := map[string]string{}
	reads := map[string]int{}
	for _, f := range tb.fns {
		if f.Spans != "" {
			spans[f.Owner+"."+f.Name] = f.Spans
			reads[f.Owner+"."+f.Name] = spanReads(f)
		}
	}
	want := map[string]struct {
		spans string
		reads int
	}{
		"Builtins.aesGcmInit": {"AesGcmInitSpans", 1}, "Builtins.aesGcmSeal": {"AesGcmSealSpans", 3}, "Builtins.aesGcmOpen": {"AesGcmOpenSpans", 3},
		"Builtins.aesGcmSealRange": {"AesGcmSealRangeSpans", 2}, "Builtins.aesGcmOpenRange": {"AesGcmOpenRangeSpans", 2},
		"Builtins.chacha20Xor": {"ChaCha20XorSpans", 3}, "Builtins.chacha20XorRange": {"ChaCha20XorRangeSpans", 2},
		"String.from": {"BytesToStringSpan", 1}, "File.writeBinary": {"OsWriteBinaryModeSpan", 1},
		"Builtins.readBigEndian": {spansInline, 1}, "Builtins.readLittleEndian": {spansInline, 1},
	}
	if len(spans) != len(want) {
		t.Errorf("%d rows have Spans, want %d: %v", len(spans), len(want), spans)
	}
	for key, w := range want {
		if spans[key] != w.spans || reads[key] != w.reads {
			t.Errorf("%s has Spans %q over %d parameters, want %q over %d", key, spans[key], reads[key], w.spans, w.reads)
		}
	}
	refuses(t, withRows(row("Builtins", "cpuHasAes", ""), func(f *function) { f.Spans = "AesGcmSealSpans" }), "no let array parameter")
	refuses(t, withRows(row("Builtins", "aesGcmSeal", ""), func(f *function) { f.Spans = "AesGcmSeal" + "Twin" }), "no entry the IR calls")
	refuses(t, withRows(row("Builtins", "aesGcmSeal", ""), func(f *function) { f.Spans = "BytesToStringSpan" }), "fewer words than three")
	refuses(t, withRows(row("Builtins", "aesGcmSeal", ""), func(f *function) { f.Whole = []int{1} }), "Whole names argument 1")
	refuses(t, withRows(row("Builtins", "aesGcmInit", ""), func(f *function) { f.Spans = ""; f.Whole = []int{1} }), "has no Spans")
}

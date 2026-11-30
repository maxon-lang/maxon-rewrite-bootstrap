package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"minimaxon/internal/selftouch"
)

// cacheOff is the value of the compiler's cache variable that turns the build cache off.
const cacheOff = "off"

// touchCase is a module whose source a measurement touches, one module of the compiler: the one nothing but main names, or one
// that every other module names.
type touchCase struct {
	name   string
	module string
}

var touchCases = []touchCase{{name: "leaf", module: "driver"}, {name: "low", module: "diag"}}

// cacheOffEnvironment is the environment of a compile that neither reads nor writes the build cache.
var cacheOffEnvironment = []string{selftouch.CacheVariable + "=" + cacheOff}

// newIncremental copies the side's tree and compiler, for touches of each touchCase's module, and builds self/ there once,
// which fills the copy's cache.
func newIncremental(s side) (*selftouch.Copy, error) {
	modules := make([]string, 0, len(touchCases))
	for _, c := range touchCases {
		modules = append(modules, c.module)
	}
	inc, err := selftouch.New(s.tree, s.compiler, modules, os.Stderr)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(os.Stderr, "warming the cache of %s\n", s.name)
	if _, err := inc.Build(); err != nil {
		inc.Remove()
		return nil, err
	}
	return inc, nil
}

// measureTouches times the rebuild of both sides after each touchCase's module is touched, N runs of each case, with the sides
// interleaved, and says for each case what it measured.
func measureTouches(a, b side, runs int) error {
	sides := make([]*selftouch.Copy, 0, 2)
	for _, s := range []side{a, b} {
		inc, err := newIncremental(s)
		if err != nil {
			return err
		}
		defer inc.Remove()
		sides = append(sides, inc)
	}
	var summary []string
	for c, tc := range touchCases {
		fmt.Fprintf(os.Stderr, "touching the %s module %s\n", tc.name, tc.module)
		timesA, timesB, err := interleave(runs, func(i int) (time.Duration, error) { return sides[i].Touch(c) })
		if err != nil {
			return err
		}
		title := fmt.Sprintf("rebuild of self/ after touching the %s module (%s), cache warm", tc.name, tc.module)
		printTimes(title, a, b, timesA, timesB)
		summary = append(summary, fmt.Sprintf("%s B/A %.4f", tc.name, float64(median(timesB))/float64(median(timesA))))
	}
	fmt.Println()
	fmt.Println(strings.Join(summary, ", "))
	return nil
}

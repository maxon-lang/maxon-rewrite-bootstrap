package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// `gate preempt` is the stress of a debugging aid, run by hand (no gate step: a round of builds takes longer than a gate step
// may): the compiler built with --fast-preemption, whose monitor stops its green threads a hundred times as often as Go's slice,
// builds self/ again and again. A value that a stop between two instructions breaks (a lent place in a frame that has ended,
// which the saving of the registers below the stack pointer overwrites; a register that the stop does not save) makes such a
// build fail now and then, which at the usual slice takes hundreds of builds to show.

// preemptCommand is the command's name.
const preemptCommand = "preempt"

// fastPreemptionFlag is the compiler's flag that builds a program whose monitor's slice is a hundredth of the usual.
const fastPreemptionFlag = "--fast-preemption"

// preemptAtOnce is how many builds of self/ run at once: more threads than cores, so that the scheduler moves green threads
// between them, as the stress that found the first such fault ran them.
const preemptAtOnce = 3

// preemptMain builds the fast-preemption compiler with bin/minimaxon and has it build self/ the number of times --runs says,
// uncached, preemptAtOnce at once, naming each build that fails by the last line of its output.
func preemptMain(h host, args []string) error {
	fs := flag.NewFlagSet(preemptCommand, flag.ContinueOnError)
	runs := fs.Int("runs", 30, "how many builds of self/ the fast-preemption compiler makes")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *runs < 1 {
		return errors.New("preempt: --runs takes a positive count")
	}
	compiler, err := currentCompiler(h)
	if err != nil {
		return err
	}
	// The compiler finds runtime/ and stdlib/ by walking up from its own executable, so it is built inside the tree.
	fast := h.compiler("preempt-fast")
	args2, err := buildArgs(compiler, fast, hashEnvFlag, "self", fastPreemptionFlag)
	if err != nil {
		return err
	}
	if err := quiet(cacheOffEnvironment(), compiler, args2...); err != nil {
		return fmt.Errorf("preempt: the fast-preemption compiler does not build: %w", err)
	}
	defer os.Remove(fast)
	dir, err := scratchDir("minimaxon-preempt-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	failures := preemptBuilds(*runs, func(i int) error {
		buildArgs, err := buildArgs(fast, filepath.Join(dir, fmt.Sprintf("self%d%s", i%preemptAtOnce, h.exe)), hashEnvFlag, "self")
		if err != nil {
			return err
		}
		out, err := output(cacheOffEnvironment(), "", fast, buildArgs...)
		if err != nil {
			return fmt.Errorf("%s (%w)", lastOutputLine(out), err)
		}
		return nil
	})
	for _, f := range failures {
		fmt.Println(f)
	}
	fmt.Printf("preempt: %d of %d builds of self/ under fast preemption failed\n", len(failures), *runs)
	if len(failures) > 0 {
		return errors.New("preempt: a build under fast preemption failed")
	}
	return nil
}

// preemptBuilds runs build for each of runs builds, preemptAtOnce at once, and gives a line for each that failed, in order.
func preemptBuilds(runs int, build func(i int) error) []string {
	lines := make([]string, runs)
	var wg sync.WaitGroup
	slots := make(chan struct{}, preemptAtOnce)
	for i := range runs {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			if err := build(i); err != nil {
				lines[i] = fmt.Sprintf("build %d: %v", i+1, err)
			}
		}()
	}
	wg.Wait()
	var failures []string
	for _, l := range lines {
		if l != "" {
			failures = append(failures, l)
		}
	}
	return failures
}

// lastOutputLine is the last line of a build's output: what a panic or a refused program ends with.
func lastOutputLine(out string) string {
	text := strings.TrimRight(out, "\r\n")
	if i := strings.LastIndexAny(text, "\n"); i >= 0 {
		text = text[i+1:]
	}
	return strings.TrimSpace(text)
}

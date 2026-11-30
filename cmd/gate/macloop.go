package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// macLoopbackCommand runs the Mac lane's work on this machine, for the host's own target.
const macLoopbackCommand = "mac-loopback"

// noResultMarker is how cmd/batchrun says that a replay asked for a run that no row of the batch has.
const noResultMarker = "batchrun: no result of "

// macLoopback is the corpus step of the Mac (macRun) with this machine as the Mac: the same runs of the test runner stage the
// corpus and its reruns through cmd/batchrun, `batchrun run` runs the staged rows here, and the same runs replay the results,
// all for the host's target, whose executables this machine runs. So a change of how the batch is staged, run or replayed is
// held to the step without a renewal or the Mac, and a run that a replay asks for and the batch does not hold fails it, naming
// how many there were.
func macLoopback(h host, compiler string, testArgs []string) error {
	if err := buildEnvRunner(); err != nil {
		return err
	}
	root, err := scratchDir("minimaxon-macloop-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	batchrun := filepath.Join(root, "batchrun"+h.exe)
	if err := quiet(nil, "go", "build", "-o", batchrun, "./cmd/batchrun"); err != nil {
		return err
	}
	run := suiteRun{h: h, compiler: compiler, testArgs: testArgs}
	behavioursArgs := run.behavioursArgs()
	stage := filepath.Join(root, "stage")
	_, _ = corpusRuns(compiler, h.target, batchrun, recordMode, stage, behavioursArgs, testArgs)
	if out, err := output(nil, "", batchrun, "run", stage); err != nil {
		return fmt.Errorf("%s%w", out, err)
	}
	out, replayed := corpusRuns(compiler, h.target, batchrun, replayMode, stage, behavioursArgs, testArgs)
	for line := range strings.SplitSeq(out, "\n") {
		if line != "" && !strings.HasPrefix(line, "PASS ") {
			fmt.Println(line)
		}
	}
	missing := strings.Count(out, noResultMarker)
	fmt.Printf("mac-loopback: %d runs that the replay asked for are not in the batch\n", missing)
	if replayed == nil && missing > 0 {
		return fmt.Errorf("mac-loopback: %d runs missing", missing)
	}
	return replayed
}

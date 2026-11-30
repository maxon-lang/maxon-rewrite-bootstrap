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

// runBatchHere does with this machine what cmd/batchrun/run.sh does on the Mac: the batch becomes its one archive, which is
// unpacked into a directory of its own beside the stage, batchrun runs the rows there, and what they printed and the batch's
// stamp become the one results archive, which it gives.
func runBatchHere(batchrun, root, stage, stamp string) ([]byte, error) {
	archive := filepath.Join(root, macStageArchive)
	if err := packBatch("mac-loopback", stage, stamp, archive); err != nil {
		return nil, err
	}
	in, err := os.Open(archive)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	unpacked := filepath.Join(root, "unpacked")
	if err := unpackArchive(in, unpacked); err != nil {
		return nil, err
	}
	if out, err := output(nil, "", batchrun, "run", unpacked); err != nil {
		return nil, fmt.Errorf("%s%w", out, err)
	}
	results := filepath.Join(root, macResultsFile)
	if _, err := writeArchiveTo(results, unpacked, macStampFile, macResultsDir); err != nil {
		return nil, err
	}
	return os.ReadFile(results)
}

// macLoopback is the corpus step of the Mac (macRun) with this machine as the Mac: the same runs of the test runner stage the
// corpus and its reruns through cmd/batchrun, the batch goes through its archive (runBatchHere) and `batchrun run` runs its rows
// here, and the same runs replay the results from the results archive, all for the host's target, whose executables this
// machine runs. So a change of how the batch is staged, run or replayed is held to the step without a renewal or the Mac, and
// a run that a replay asks for and the batch does not hold fails it, naming how many there were.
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
	stamp, err := rowStamp(filepath.Join(stage, "rows"))
	if err != nil {
		return err
	}
	results, err := runBatchHere(batchrun, root, stage, stamp)
	if err != nil {
		return err
	}
	replay := filepath.Join(root, "replay")
	if err := unpackResults(results, stamp, replay); err != nil {
		return fmt.Errorf("mac-loopback: %w", err)
	}
	out, replayed := corpusRuns(compiler, h.target, batchrun, replayMode, replay, behavioursArgs, testArgs)
	printReplay(out)
	missing := strings.Count(out, noResultMarker)
	fmt.Printf("mac-loopback: %d runs that the replay asked for are not in the batch\n", missing)
	if replayed == nil && missing > 0 {
		return fmt.Errorf("mac-loopback: %d runs missing", missing)
	}
	return replayed
}

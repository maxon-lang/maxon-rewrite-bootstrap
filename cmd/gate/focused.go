package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The focused gate (`gate check --focused`, README "Tests", .claude/skills/land) is gate/'s (gate/check/focused.maxon): it
// chooses the steps of the gate by the paths that a change touches. This gate runs it as a command of gate/, after the note of
// main's last decided CI run, which is the landing's, and reads the times of its steps for the landing's line.

const (
	focusedFlag     = "--focused"
	maxonSpecsFlag  = "--maxon-specs="
	maxonStdlibFlag = "--maxon-stdlib="
	maxonSpecsEnv   = "MAXON_SPECS"
	// focusedStepsFlag has the focused gate run the steps it names, joined by commas, as a landing's tier does, with the paths
	// that changed read from the file focusedChangedFlag names; focusedTimesFlag names the file it writes its steps' times to.
	focusedStepsFlag   = "--steps="
	focusedChangedFlag = "--changed="
	focusedTimesFlag   = "--times="
	specsRegenerates   = "specs regeneration"
	specsUnsharedStep  = "specs unshared"
)

// focusedGate is `check --focused`: the note of main's CI, then gate/'s focused gate.
func focusedGate(args []string) error {
	mainCINote()
	return focusedRun(args)
}

// focusedRun runs gate/'s focused gate with the arguments, and adds the times of the steps it ran to this run's.
func focusedRun(args []string) error {
	dir, err := os.MkdirTemp("", "minimaxon-focused-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	times := filepath.Join(dir, "times")
	err = maxonGate(checkCommand, append(slices.Clone(args), focusedTimesFlag+times)...)
	readStepTimes(times)
	return err
}

// readStepTimes adds to the table the times that gate/'s focused gate wrote, a line `<name>\t<nanoseconds>` each.
func readStepTimes(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		name, nanos, ok := strings.Cut(strings.TrimSuffix(line, "\r"), "\t")
		n, err := strconv.ParseInt(nanos, 10, 64)
		if ok && err == nil {
			stepTimes = append(stepTimes, stepTime{name, time.Duration(n)})
		}
	}
}

// slowestSteps names the n longest steps run so far, each with its time, the longest first.
func slowestSteps(n int) []string {
	slowest := slices.Clone(stepTimes)
	slices.SortStableFunc(slowest, func(a, b stepTime) int { return int(b.elapsed - a.elapsed) })
	var top []string
	for _, s := range slowest[:min(n, len(slowest))] {
		top = append(top, fmt.Sprintf("%s %.1f min", s.name, s.elapsed.Minutes()))
	}
	return top
}

func shortRev(rev string) string {
	if len(rev) > 8 && !strings.ContainsAny(rev, "~^@:") {
		return rev[:8]
	}
	return rev
}

// ciRun is a finished run of main's CI as `gh run list` describes it.
type ciRun struct {
	Conclusion   string `json:"conclusion"`
	HeadSha      string `json:"headSha"`
	WorkflowName string `json:"workflowName"`
	URL          string `json:"url"`
}

// ciRunsRead is how many of main's latest finished runs are looked through for one that decided anything: CI batches pushes,
// so a run of main is cancelled whenever a newer push replaces it while it waits.
const ciRunsRead = 100

// lastDecidedRun is the newest run (runs come newest first) that ended in success or failure. A cancelled run says nothing
// about main (a newer push replaced it, or a job got no runner), which is the rule of the workflow's main-status job too.
func lastDecidedRun(runs []ciRun) (ciRun, bool) {
	for _, r := range runs {
		if r.Conclusion == "success" || r.Conclusion == "failure" {
			return r, true
		}
	}
	return ciRun{}, false
}

// mainCINote says what main's last decided CI run ended as, and for a red one that it is a note and not a stop: the owner's
// rule is that a landing goes ahead on a red main whose red has a known cause and an owner. A failure to ask is a note too.
func mainCINote() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", "run", "list", "--workflow", "ci.yml", "--branch", "main", "--event", "push", "--status", "completed",
		"--limit", strconv.Itoa(ciRunsRead), "--json", "conclusion,headSha,workflowName,url")
	text, err := cmd.Output()
	var runs []ciRun
	if err == nil {
		err = json.Unmarshal(text, &runs)
	}
	r, found := lastDecidedRun(runs)
	if err == nil && !found {
		err = fmt.Errorf("none of the last %d finished runs ended in success or failure", len(runs))
	}
	if err != nil {
		fmt.Printf("NOTE: main's last decided CI run is not known (gh run list: %v): look it up before the report\n", err)
		return
	}
	short := r.HeadSha
	if len(short) > 8 {
		short = short[:8]
	}
	if r.Conclusion == "success" {
		fmt.Printf("main's last decided CI run: %s %s (%s)\n", short, r.Conclusion, r.WorkflowName)
		return
	}
	fmt.Printf("NOTE: main is red: its last decided CI run is %s %s (%s, %s); a red main with a known owner does not stop a landing: name what is red and who has it in the report, and hold only if nobody owns it or this change touches what fails\n", short, r.Conclusion, r.WorkflowName, r.URL)
}

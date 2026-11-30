package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// macResultsIn is a directory standing in for the share's out\gate, with a stamp in it.
func macResultsIn(t *testing.T) (results, stamp string) {
	t.Helper()
	results = t.TempDir()
	stamp = filepath.Join(results, macStampFile)
	if err := os.WriteFile(stamp, []byte("rows\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return results, stamp
}

func TestAPassOfTheMacsResultsKeepsTheirStamp(t *testing.T) {
	results, stamp := macResultsIn(t)
	if err := dropFailedResults(results, nil); err != nil {
		t.Fatalf("a pass gave %v", err)
	}
	if _, err := os.Stat(stamp); err != nil {
		t.Fatalf("a pass left the stamp %v", err)
	}
}

func TestAFailureOrATimeoutOfTheMacsResultsRemovesTheirStampAndSaysToRerun(t *testing.T) {
	failure := errors.New("exit status 1")
	results, stamp := macResultsIn(t)
	err := dropFailedResults(results, failure)
	if !errors.Is(err, failure) {
		t.Fatalf("got %v, want the failure it replayed", err)
	}
	if !strings.Contains(err.Error(), "run.sh") || !strings.Contains(err.Error(), "on the Mac") {
		t.Errorf("the message %q does not say to run run.sh on the Mac", err)
	}
	if _, statErr := os.Stat(stamp); !os.IsNotExist(statErr) {
		t.Errorf("the stamp is still there after a failure: %v", statErr)
	}
	// With no stamp to remove, as when the Mac's results went already, the failure is the same.
	if again := dropFailedResults(results, failure); !errors.Is(again, failure) {
		t.Errorf("a failure with no stamp gave %v", again)
	}
	if isShareTimeout(err) {
		t.Errorf("%v would be taken for a share that stopped answering, and skipped", err)
	}
}

func TestAFailureWhoseStampCannotBeRemovedIsStillTheLanesFailure(t *testing.T) {
	failure := errors.New("exit status 124")
	// A directory in place of the stamp: removing it fails with an error that is not "no such file".
	results := t.TempDir()
	stamp := filepath.Join(results, macStampFile)
	if err := os.MkdirAll(filepath.Join(stamp, "inside"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := dropFailedResults(results, failure)
	if !errors.Is(err, failure) || !strings.Contains(err.Error(), "could not be removed") || !strings.Contains(err.Error(), "run.sh") {
		t.Fatalf("got %v, want the failure, that the stamp stays, and to run run.sh", err)
	}
}

// withoutRunner is the arguments of a run of the test runner but for the runner's own and the flag of a recording one.
func withoutRunner(args []string) []string {
	return slices.DeleteFunc(slices.Clone(args), func(a string) bool {
		return strings.HasPrefix(a, "--runner=") || a == runnerRecordsFlag
	})
}

// What the Mac's batch holds is what a replay of its results asks for: the staging and the replay are runs of the test runner
// with the same flags (the same worker counts, the same repeats, the same selection of programs), and only the staging says that
// its runner keeps the runs and gives no result, so that no run it asks for depends on one before it, as a replay's does.
func TestTheStagingAndTheReplayOfTheCorpusAreTheSameRunsButForTheRunnersMode(t *testing.T) {
	behaviours := []string{"--worker-counts=" + behaviourWorkers, "--env-runner=bin/envrun", "--executables=2"}
	for _, testArgs := range [][]string{nil, {"tests/run"}, {"--repeat=3"}} {
		record := corpusCommands(macTarget, "batchrun", recordMode, "stage", behaviours, testArgs)
		replay := corpusCommands(macTarget, "batchrun", replayMode, "stage", behaviours, testArgs)
		if len(record) != 2 || len(replay) != len(record) {
			t.Fatalf("%d runs staged and %d replayed, want the corpus and its behaviours both times", len(record), len(replay))
		}
		for i := range record {
			if !slices.Contains(record[i], runnerRecordsFlag) {
				t.Errorf("run %d of the staging %v does not say that its runner records", i, record[i])
			}
			if slices.Contains(replay[i], runnerRecordsFlag) {
				t.Errorf("run %d of the replay %v says that its runner records", i, replay[i])
			}
			if !slices.Equal(withoutRunner(record[i]), withoutRunner(replay[i])) {
				t.Errorf("run %d is not the same run staged and replayed:\n%v\n%v", i, record[i], replay[i])
			}
			if want := "--runner=batchrun," + recordMode + ",stage"; !slices.Contains(record[i], want) {
				t.Errorf("run %d of the staging %v lacks %s", i, record[i], want)
			}
			if want := "--runner=batchrun," + replayMode + ",stage"; !slices.Contains(replay[i], want) {
				t.Errorf("run %d of the replay %v lacks %s", i, replay[i], want)
			}
		}
		if !slices.Contains(record[1], "--worker-counts="+behaviourWorkers) {
			t.Errorf("the rerun of the behaviours %v does not run under the worker counts %s", record[1], behaviourWorkers)
		}
	}
}

func TestShareDoGivesUpOnABlockedOperation(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	_, err := shareDo("blocking", 10*time.Millisecond, func() (int, error) {
		<-release
		return 1, nil
	})
	if !isShareTimeout(err) {
		t.Fatalf("a blocked operation gave %v, want a share timeout", err)
	}
}

func TestShareDoGivesTheResultOfAnOperationInTime(t *testing.T) {
	want := errors.New("failed")
	got, err := shareDo("quick", time.Second, func() (int, error) { return 7, want })
	if got != 7 || err != want {
		t.Fatalf("got %d, %v; want 7, %v", got, err, want)
	}
}

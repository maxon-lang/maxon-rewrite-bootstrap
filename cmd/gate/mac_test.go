package main

import (
	"errors"
	"os"
	"path/filepath"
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

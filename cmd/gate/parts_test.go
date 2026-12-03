package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// CI runs every part of the gate (gate/suites, allParts) on Linux, each as a job of its own: a part that no job runs is a check
// that no push makes.
func TestCIRunsEveryPartOfTheGateOnLinux(t *testing.T) {
	const partFlag = "--part="
	text, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"main", "fuzz", "cross"} {
		if !strings.Contains(string(text), "./check.sh "+partFlag+part+"\n") {
			t.Errorf(".github/workflows/ci.yml has no job that runs ./check.sh %s%s", partFlag, part)
		}
	}
	// macOS has two jobs, the cross part and the rest of the gate, the fuzz steps with it: every part is run on it too.
	if got := strings.Count(string(text), "./check.sh "+partFlag+"cross\n"); got != 2 {
		t.Errorf("the cross part has %d jobs, want a Linux one and a macOS one", got)
	}
	if !strings.Contains(string(text), "./check.sh "+partFlag+"main,fuzz\n") {
		t.Errorf(".github/workflows/ci.yml has no macOS job that runs ./check.sh %smain,fuzz", partFlag)
	}
	// Windows has two jobs as well, one of them the part cross, and the parts main and fuzz together are the other.
	windows := "go run ./cmd/gate check --host-only " + partFlag
	for _, part := range []string{"cross", "main,fuzz"} {
		if got := strings.Count(string(text), windows+part+"\n"); got != 1 {
			t.Errorf(".github/workflows/ci.yml has %d Windows jobs that run `%s%s`, want 1", got, windows, part)
		}
	}
}

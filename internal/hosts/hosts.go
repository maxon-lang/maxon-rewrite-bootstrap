// Package hosts names the systems the repository is built on and the committed compiler that builds self/ on each, which
// the gate and the tools that build compilers share.
package hosts

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
)

// MacOSSeedName is the macOS seed's file name. A Mach-O executable is signed under the name it is built as, so every
// compiler that is compared with it is built under this name too, each in a directory of its own (gate seed).
const MacOSSeedName = "minimaxon-arm64-macos"

// seeds are the committed compilers, one per host target the repository is built on, all built from self/ by the Windows
// one's renewal (gate seed).
var seeds = map[string]string{
	"x64-windows": filepath.Join("seed", "minimaxon.exe"),
	"x64-linux":   filepath.Join("seed", "minimaxon-x64-linux"),
	"arm64-macos": filepath.Join("seed", MacOSSeedName),
}

// SeedPath is the seed of a host target, relative to the repository's root, or "" where there is none (arm64 Linux).
func SeedPath(target string) string {
	return seeds[target]
}

// Target is the compiler's name of the system this program runs on, as --target spells it.
func Target() (string, error) {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "windows/amd64":
		return "x64-windows", nil
	case "linux/amd64":
		return "x64-linux", nil
	case "darwin/arm64":
		return "arm64-macos", nil
	case "linux/arm64":
		return "arm64-linux", nil
	default:
		return "", fmt.Errorf("no host is %s/%s; the hosts are x64 Windows, x64 Linux, arm64 macOS and (without a seed) arm64 Linux", runtime.GOOS, runtime.GOARCH)
	}
}

// outputFlag names the executable a build writes, as maxon spells it, and olderOutputFlag is the spelling of a compiler built
// of a revision before 65cd3b50, the seed or C1 of such a revision: the seeds of R7 and later read outputFlag, but selfab
// builds a base revision with its own seed and C1, and so does the selftouch copy it makes of it, and the gate's
// seed --from builds C1 with C0 of the revision it names.
const (
	outputFlag      = "--output="
	olderOutputFlag = "-o"
)

// outputSpellingKey is a compiler's executable as it is on disk, so that one rebuilt at its path is read again.
type outputSpellingKey struct {
	path    string
	size    int64
	modTime int64
}

var (
	outputSpellingsMu sync.Mutex
	outputSpellings   = map[outputSpellingKey]bool{}
)

// OutputArgs are the arguments that have the compiler write a build to path: --output=<path>, or -o <path> for a compiler
// that does not read --output=, told by its answer to an empty one.
func OutputArgs(compiler, path string) ([]string, error) {
	outputSpellingsMu.Lock()
	defer outputSpellingsMu.Unlock()
	info, err := os.Stat(compiler)
	if err != nil {
		return nil, err
	}
	key := outputSpellingKey{compiler, info.Size(), info.ModTime().UnixNano()}
	takes, known := outputSpellings[key]
	if !known {
		// The compiler is asked to build to an empty --output=, which one that reads it refuses as a bad value of it.
		said, _ := exec.Command(compiler, "build", outputFlag).CombinedOutput()
		takes = bytes.Contains(said, []byte("invalid option value: "+outputFlag))
		outputSpellings[key] = takes
	}
	if takes {
		return []string{outputFlag + path}, nil
	}
	return []string{olderOutputFlag, path}, nil
}

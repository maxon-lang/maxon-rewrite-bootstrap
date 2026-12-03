// Command gate forwards its arguments to the gate written in Maxon (gate/, gate/README.md) through the repository's script of the
// host, gate.ps1 on Windows and gate.sh elsewhere, which build gate/ with the seed and run it: `go run ./cmd/gate <command>` is
// `.\gate.ps1 <command>`. It stays until the last of the Go is deleted, so that a branch cut before the scripts lands with the
// command it was cut with.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func main() {
	root, err := repoRoot()
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("powershell.exe", append([]string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", filepath.Join(root, "gate.ps1")}, os.Args[1:]...)...)
	} else {
		cmd = exec.Command("sh", append([]string{filepath.Join(root, "gate.sh")}, os.Args[1:]...)...)
	}
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			os.Exit(exit.ExitCode())
		}
		fmt.Println(err)
		os.Exit(1)
	}
}

// repoRoot is the directory that holds the gate's scripts and self/, found from the working directory upward.
func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if info, err := os.Stat(filepath.Join(dir, "self")); err == nil && info.IsDir() {
			if _, err := os.Stat(filepath.Join(dir, "gate.sh")); err == nil {
				return dir, nil
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("gate: run it inside the repository")
		}
		dir = parent
	}
}

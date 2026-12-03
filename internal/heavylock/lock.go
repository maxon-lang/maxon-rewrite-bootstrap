// Package heavylock is the machine-wide lock of the heavy commands.
package heavylock

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// The machine-wide lock of the heavy commands (those of cmd/gate and gate/, selftime and selfab among them): one gate or build
// runs on a machine at a time, in whatever checkout, because each takes every core and a second one makes the timeouts of the
// tests fail and the machine unusable. It is the lock of heavyLockFile in the system's directory of temporary files, which every
// checkout on the machine shares, taken as the library's FileLock takes it (gate/sys/machinelock.maxon): LockFileEx of every byte
// on Windows, flock elsewhere, so that the Go gate and gate/ exclude each other. The system gives it up when its holder ends,
// however it ends. A process that runs under one that holds it (heavyOwnerVariable names the holder, which its children inherit)
// does not take it.
const heavyOwnerVariable = "MINIMAXON_HEAVY_OWNER"

// heavyLockFile is the lock's file, in the system's directory of temporary files.
const heavyLockFile = "minimaxon-heavy.lock"

const waitingLine = "waiting for another gate/build on this machine"

// Hold takes the lock, waiting for it when another process holds it, and gives the function that lets it go.
func Hold() (func(), error) { return HoldObserved(nil) }

// HoldObserved is Hold for a caller that times its own work: when the lock has to be waited for, waiting is called as the wait
// begins (nil for a caller that does not care), and the function it gives is called when the wait is over.
func HoldObserved(waiting func() (ended func())) (func(), error) {
	if owner, err := strconv.Atoi(os.Getenv(heavyOwnerVariable)); err == nil && owner != 0 && processAlive(owner) {
		return func() {}, nil
	}
	file, err := os.OpenFile(filepath.Join(os.TempDir(), heavyLockFile), os.O_CREATE|os.O_RDWR, 0o666)
	if err != nil {
		return nil, err
	}
	if err := lockFile(file, false); err != nil {
		if !heldByAnother(err) {
			file.Close()
			return nil, fmt.Errorf("gate: cannot take the machine's lock %s: %w", file.Name(), err)
		}
		fmt.Println(waitingLine)
		ended := func() {}
		if waiting != nil {
			ended = waiting()
		}
		err := lockFile(file, true)
		ended()
		if err != nil {
			file.Close()
			return nil, fmt.Errorf("gate: cannot take the machine's lock %s: %w", file.Name(), err)
		}
	}
	os.Setenv(heavyOwnerVariable, strconv.Itoa(os.Getpid()))
	return func() {
		os.Unsetenv(heavyOwnerVariable)
		unlockFile(file)
		file.Close()
	}, nil
}

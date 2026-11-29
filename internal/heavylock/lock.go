// Package heavylock is the machine-wide lock of the heavy commands.
package heavylock

import (
	"fmt"
	"os"
	"strconv"
)

// The machine-wide lock of the heavy commands (those of cmd/gate, selftime among them, and cmd/selfab): one
// gate or build runs on a machine at a time, in whatever checkout, because each takes every core and a second one makes the
// timeouts of the tests fail and the machine unusable. A process that runs under one that holds it (heavyOwnerVariable names
// the holder, which its children inherit) does not wait for it, and a lock whose holder died is taken over.
const heavyOwnerVariable = "MINIMAXON_HEAVY_OWNER"

const waitingLine = "waiting for another gate/build on this machine"

// Hold takes the lock, waiting for it when another process holds it, and gives the function that lets it go.
func Hold() (func(), error) { return HoldObserved(nil) }

// HoldObserved is Hold for a caller that times its own work: when the lock has to be waited for, waiting is called as the wait
// begins (nil for a caller that does not care), and the function it gives is called when the wait is over.
func HoldObserved(waiting func() (ended func())) (func(), error) {
	if owner, err := strconv.Atoi(os.Getenv(heavyOwnerVariable)); err == nil && owner != 0 && processAlive(owner) {
		return func() {}, nil
	}
	release, err := takeHeavyLock(func() func() {
		fmt.Println(waitingLine)
		if waiting == nil {
			return func() {}
		}
		return waiting()
	})
	if err != nil {
		return nil, err
	}
	os.Setenv(heavyOwnerVariable, strconv.Itoa(os.Getpid()))
	return func() {
		os.Unsetenv(heavyOwnerVariable)
		release()
	}, nil
}

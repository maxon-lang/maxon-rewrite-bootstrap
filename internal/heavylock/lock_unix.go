//go:build unix

package heavylock

import (
	"errors"
	"os"
	"syscall"
)

// lockFile takes the flock of the open file, exclusive, waiting for it or failing at once with EWOULDBLOCK.
func lockFile(file *os.File, wait bool) error {
	how := syscall.LOCK_EX
	if !wait {
		how |= syscall.LOCK_NB
	}
	return syscall.Flock(int(file.Fd()), how)
}

func unlockFile(file *os.File) {
	_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
}

func heldByAnother(err error) bool {
	return errors.Is(err, syscall.EWOULDBLOCK)
}

func processAlive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}

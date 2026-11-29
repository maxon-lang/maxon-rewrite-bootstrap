//go:build unix

package heavylock

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// heavyLockFile is the file whose lock is the machine's, in the system's directory of temporary files, which every
// checkout on the machine shares.
const heavyLockFile = "minimaxon-heavy.lock"

func takeHeavyLock(waiting func() (ended func())) (func(), error) {
	file, err := os.OpenFile(filepath.Join(os.TempDir(), heavyLockFile), os.O_CREATE|os.O_RDWR, 0o666)
	if err != nil {
		return nil, err
	}
	fd := int(file.Fd())
	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			file.Close()
			return nil, err
		}
		ended := waiting()
		err := syscall.Flock(fd, syscall.LOCK_EX)
		ended()
		if err != nil {
			file.Close()
			return nil, err
		}
	}
	return func() {
		_ = syscall.Flock(fd, syscall.LOCK_UN)
		file.Close()
	}, nil
}

func processAlive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}

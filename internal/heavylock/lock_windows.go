package heavylock

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

const (
	// lockfileExclusiveLock and lockfileFailImmediately are LockFileEx's flags: a lock that keeps every other one out, and one
	// that fails with errorLockViolation rather than waiting while another holds it.
	lockfileExclusiveLock   = 0x2
	lockfileFailImmediately = 0x1
	errorLockViolation      = syscall.Errno(33)
	// lockEveryByte is the low and the high word of the length of a lock of every byte of the file from its start, as Go's
	// filelock and the library's FileLock lock a whole file: Windows has no lock of a file, only of a range.
	lockEveryByte = 0xFFFFFFFF
	stillActive   = 259
	queryLimited  = 0x1000
)

var (
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	lockFileEx         = kernel32.NewProc("LockFileEx")
	unlockFileEx       = kernel32.NewProc("UnlockFileEx")
	getExitCodeProcess = kernel32.NewProc("GetExitCodeProcess")
)

// lockFile takes the lock of every byte of the open file, exclusive, waiting for it or failing at once with errorLockViolation.
func lockFile(file *os.File, wait bool) error {
	flags := uintptr(lockfileExclusiveLock)
	if !wait {
		flags |= lockfileFailImmediately
	}
	var overlapped syscall.Overlapped
	if r, _, err := lockFileEx.Call(file.Fd(), flags, 0, lockEveryByte, lockEveryByte, uintptr(unsafe.Pointer(&overlapped))); r == 0 {
		return err
	}
	return nil
}

func unlockFile(file *os.File) {
	var overlapped syscall.Overlapped
	unlockFileEx.Call(file.Fd(), 0, lockEveryByte, lockEveryByte, uintptr(unsafe.Pointer(&overlapped)))
}

func heldByAnother(err error) bool {
	return errors.Is(err, errorLockViolation)
}

func processAlive(pid int) bool {
	handle, err := syscall.OpenProcess(queryLimited, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(handle)
	var code uint32
	ok, _, _ := getExitCodeProcess.Call(uintptr(handle), uintptr(unsafe.Pointer(&code)))
	return ok != 0 && code == stillActive
}

//go:build darwin || linux

package platform

import (
	"os"

	"golang.org/x/sys/unix"
)

// LockFile holds a nonblocking, process-scoped lock until unlock or process exit.
func LockFile(file *os.File) error {
	return unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
}

func UnlockFile(file *os.File) error { return unix.Flock(int(file.Fd()), unix.LOCK_UN) }

// AvailableSpace reports bytes available to the current user, excluding reserves.
func AvailableSpace(path string) (uint64, error) {
	var stat unix.Statfs_t
	if err := unix.Statfs(path, &stat); err != nil {
		return 0, err
	}
	return uint64(stat.Bavail) * uint64(stat.Bsize), nil
}

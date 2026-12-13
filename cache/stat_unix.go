//go:build unix

package cache

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

const devFdPrefix = "/dev/fd/"

// statPath stats path. For /dev/fd/N it stats a dup of descriptor N instead
// of resolving the path: on macOS, concurrent stat(2) calls on /dev/fd/N fail
// intermittently with EBADF. If resolvePath treated that error as "not a
// stream", the caller would read the pipe directly, bypassing the cache and
// consuming the data.
func statPath(path string) (os.FileInfo, error) {
	if rest, ok := strings.CutPrefix(path, devFdPrefix); ok {
		if fd, err := strconv.Atoi(rest); err == nil && fd >= 0 {
			return statFd(path, fd)
		}
	}
	return os.Stat(path)
}

func statFd(path string, fd int) (os.FileInfo, error) {
	syscall.ForkLock.RLock()
	dup, err := syscall.Dup(fd)
	if err == nil {
		syscall.CloseOnExec(dup)
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		return nil, &os.PathError{Op: "stat", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(dup), path)
	defer f.Close()
	return f.Stat()
}

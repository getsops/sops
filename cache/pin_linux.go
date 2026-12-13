//go:build linux

package cache

import (
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// pinStream returns an O_PATH descriptor for path, or nil if it cannot be
// pinned. Linux readily reuses a freed inode number, so without a reference a
// FIFO recreated at the same path can look identical to the cached one.
//
// O_PATH holds the inode without opening the FIFO for reading or writing.
// Keeping a regular read descriptor open instead would make writers' open(2)
// succeed against a reader that never reads: they would fill the pipe buffer,
// block, and get EPIPE on eviction, leaving the next reader a truncated
// stream.
//
// The pin is only kept if it refers to the same file as fi, the stat that
// identified the entry; otherwise the path changed in between and pinning
// the new inode would be meaningless.
func pinStream(path string, fi os.FileInfo) io.Closer {
	if fi == nil {
		return nil
	}
	fd, err := unix.Open(path, unix.O_PATH|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil
	}
	f := os.NewFile(uintptr(fd), path)
	pinned, err := f.Stat()
	if err != nil || !os.SameFile(pinned, fi) {
		_ = f.Close()
		return nil
	}
	return f
}

package common

import (
	"os"
	"time"
)

// FileState records the metadata of a file at one point in time, so that a
// later modification of the file can be detected without reading its contents
// again.
//
// Detection relies on os.Stat metadata (file identity, size, modification time
// and mode) rather than on the file contents. A rewrite that keeps the same
// size and restores the same modification time, or a same-size in-place rewrite
// that happens within the timestamp resolution of the filesystem, can therefore
// go unnoticed.
type FileState struct {
	path    string
	info    os.FileInfo
	modTime time.Time
}

// CaptureFileState records the current metadata of the file at path.
func CaptureFileState(path string) (*FileState, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	return &FileState{path: path, info: info, modTime: info.ModTime()}, nil
}

// Changed reports whether the file has been modified, replaced or removed
// since the state was captured. If the file can no longer be inspected, it is
// reported as changed and the error from os.Stat is returned as well.
func (s *FileState) Changed() (bool, error) {
	info, err := os.Stat(s.path)
	if err != nil {
		return true, err
	}
	changed := !os.SameFile(s.info, info) ||
		s.info.Size() != info.Size() ||
		!s.modTime.Equal(info.ModTime()) ||
		s.info.Mode() != info.Mode()
	return changed, nil
}

// Path returns the path of the file whose state was captured.
func (s *FileState) Path() string {
	return s.path
}

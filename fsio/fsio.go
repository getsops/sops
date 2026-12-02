package fsio

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type cacheEntry struct {
	once    sync.Once
	mu      sync.RWMutex
	data    []byte
	err     error
	cleared bool
	refs    int
}

type streamReadCloser struct {
	mu     sync.Mutex
	reader *bytes.Reader
	buf    []byte
}

func (s *streamReadCloser) Read(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reader == nil {
		return 0, os.ErrClosed
	}
	return s.reader.Read(p)
}

func (s *streamReadCloser) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.buf != nil {
		clear(s.buf)
		s.buf = nil
		s.reader = nil
	}
	return nil
}

var fileStreamCache sync.Map

// ClearCache wipes the cached stream secrets from memory by overwriting
// the byte slices with zeros before deleting them from the map.
//
// If you are using SOPS as a library, you should call ClearCache after
// completing decryption/encryption operations to ensure no sensitive key
// data remains in memory.
func ClearCache() {
	fileStreamCache.Range(func(key, value any) bool {
		if entry, ok := value.(*cacheEntry); ok {
			entry.mu.Lock()
			entry.cleared = true
			fileStreamCache.CompareAndDelete(key, entry)
			if entry.refs == 0 && entry.data != nil {
				clear(entry.data)
			}
			entry.mu.Unlock()
		} else {
			fileStreamCache.Delete(key)
		}
		return true
	})
}

func isFDPath(path string) bool {
	if strings.HasPrefix(path, "/dev/fd/") || path == "/dev/stdin" {
		return true
	}
	if rest, ok := strings.CutPrefix(path, "/proc/"); ok {
		if _, rest, ok := strings.Cut(rest, "/"); ok {
			return strings.HasPrefix(rest, "fd/")
		}
	}
	return false
}

func resolvePath(path string) (string, bool) {
	if absPath, err := filepath.Abs(path); err == nil {
		path = absPath
	}
	if _, ok := fileStreamCache.Load(path); ok {
		return path, true
	}
	if isFDPath(path) {
		return path, true
	}
	fileInfo, err := os.Stat(path)
	if err != nil {
		_, ok := fileStreamCache.Load(path)
		return path, ok
	}
	isStream := fileInfo.Mode()&(os.ModeNamedPipe|os.ModeCharDevice|os.ModeSocket) != 0
	return path, isStream
}

func readStream(path string) ([]byte, error) {
	for {
		val, _ := fileStreamCache.LoadOrStore(path, &cacheEntry{})
		entry := val.(*cacheEntry)

		entry.mu.Lock()
		if entry.cleared {
			entry.mu.Unlock()
			continue
		}
		entry.refs++
		entry.mu.Unlock()

		entry.once.Do(func() {
			b, err := os.ReadFile(path)
			entry.mu.Lock()
			if err != nil {
				entry.err = err
				entry.cleared = true
				fileStreamCache.CompareAndDelete(path, entry)
			} else {
				entry.data = b
			}
			entry.mu.Unlock()
		})

		entry.mu.Lock()
		err := entry.err
		var b []byte
		if err == nil {
			b = make([]byte, len(entry.data))
			copy(b, entry.data)
		}
		entry.refs--
		if entry.cleared && entry.refs == 0 && entry.data != nil {
			clear(entry.data)
		}
		entry.mu.Unlock()

		if err != nil {
			return nil, err
		}
		return b, nil
	}
}

// Read reads a file from the given path. If it is a stream (e.g., /dev/fd/* or /proc/*)
// it caches the content in memory to avoid issues with multiple reads from the same stream.
func Read(path string) ([]byte, error) {
	path, isStream := resolvePath(path)
	if isStream {
		return readStream(path)
	}
	return os.ReadFile(path)
}

// Open opens a file from the given path. If it is a stream, it loads the content
// into the cache and returns a reader over the cached bytes that zeroes its copy on Close.
func Open(path string) (io.ReadCloser, error) {
	path, isStream := resolvePath(path)
	if isStream {
		b, err := readStream(path)
		if err != nil {
			return nil, err
		}
		return &streamReadCloser{
			reader: bytes.NewReader(b),
			buf:    b,
		}, nil
	}
	return os.Open(path)
}

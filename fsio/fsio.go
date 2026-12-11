package fsio

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"sync"
)

type cacheEntry struct {
	once    sync.Once
	mu      sync.RWMutex
	data    []byte
	err     error
	cleared bool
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
			clear(entry.data)
			entry.cleared = true
			entry.mu.Unlock()
			fileStreamCache.CompareAndDelete(key, entry)
		} else {
			fileStreamCache.Delete(key)
		}
		return true
	})
}

func resolvePath(path string) (string, bool) {
	if absPath, err := filepath.Abs(path); err == nil {
		path = absPath
	}
	if _, ok := fileStreamCache.Load(path); ok {
		return path, true
	}
	fileInfo, err := os.Stat(path)
	if err != nil {
		_, ok := fileStreamCache.Load(path)
		return path, ok
	}
	isStream := fileInfo.Mode()&os.ModeNamedPipe != 0 ||
		fileInfo.Mode()&os.ModeCharDevice != 0 ||
		fileInfo.Mode()&os.ModeSocket != 0
	return path, isStream
}

func readStream(path string) ([]byte, error) {
	for {
		val, _ := fileStreamCache.LoadOrStore(path, &cacheEntry{})
		entry := val.(*cacheEntry)

		entry.once.Do(func() {
			b, err := os.ReadFile(path)
			entry.mu.Lock()
			if err != nil {
				entry.err = err
				entry.mu.Unlock()
				fileStreamCache.CompareAndDelete(path, entry)
				return
			}
			if !entry.cleared {
				entry.data = b
			} else {
				clear(b)
			}
			entry.mu.Unlock()
		})

		entry.mu.RLock()
		if entry.err != nil {
			err := entry.err
			entry.mu.RUnlock()
			return nil, err
		}
		if entry.cleared {
			entry.mu.RUnlock()
			continue
		}
		b := make([]byte, len(entry.data))
		copy(b, entry.data)
		entry.mu.RUnlock()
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
// into the cache and returns a reader over the cached bytes.
func Open(path string) (io.ReadCloser, error) {
	path, isStream := resolvePath(path)
	if isStream {
		b, err := readStream(path)
		if err != nil {
			return nil, err
		}
		return io.NopCloser(bytes.NewReader(b)), nil
	}
	return os.Open(path)
}

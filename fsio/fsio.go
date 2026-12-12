package fsio

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

const (
	maxStreamSize   int64 = 10 * 1024 * 1024 // 10 MiB
	defaultCacheTTL       = 5 * time.Minute
)

var ErrStreamTooLarge = errors.New("fsio: stream exceeds maximum allowed size")

var (
	fileStreamCache sync.Map
	cacheTTL        atomic.Int64
)

func init() {
	cacheTTL.Store(int64(defaultCacheTTL))
}

// SetCacheTTL sets the automatic expiration duration for cached stream entries.
// A non-positive duration disables automatic expiration.
func SetCacheTTL(d time.Duration) {
	cacheTTL.Store(int64(d))
}

type cacheEntry struct {
	once     sync.Once
	mu       sync.RWMutex
	fileInfo os.FileInfo
	data     []byte
	err      error
	cleared  bool
	timer    *time.Timer
}

func evictEntry(key any, entry *cacheEntry) {
	entry.mu.Lock()
	if entry.timer != nil {
		entry.timer.Stop()
		entry.timer = nil
	}
	clear(entry.data)
	entry.cleared = true
	entry.mu.Unlock()
	fileStreamCache.CompareAndDelete(key, entry)
}

// ClearCache wipes the cached stream secrets from memory by overwriting
// the byte slices with zeros before deleting them from the map.
//
// If you are using SOPS as a library, you should call ClearCache after
// completing decryption/encryption operations to ensure no sensitive key
// data remains in memory.
func ClearCache() {
	fileStreamCache.Range(func(key, value any) bool {
		if entry, ok := value.(*cacheEntry); ok {
			evictEntry(key, entry)
		} else {
			fileStreamCache.Delete(key)
		}
		return true
	})
}

func resolvePath(path string) (string, os.FileInfo, bool) {
	if absPath, err := filepath.Abs(path); err == nil {
		path = absPath
	}
	fileInfo, err := os.Stat(path)
	if err != nil {
		if val, ok := fileStreamCache.Load(path); ok {
			if entry, ok := val.(*cacheEntry); ok {
				return path, entry.fileInfo, true
			}
			return path, nil, true
		}
		return path, nil, false
	}
	if fileInfo.Mode()&os.ModeNamedPipe == 0 {
		if val, ok := fileStreamCache.Load(path); ok {
			if entry, ok := val.(*cacheEntry); ok {
				evictEntry(path, entry)
			} else {
				fileStreamCache.Delete(path)
			}
		}
		return path, fileInfo, false
	}
	if val, ok := fileStreamCache.Load(path); ok {
		if entry, ok := val.(*cacheEntry); ok {
			if entry.fileInfo != nil && os.SameFile(entry.fileInfo, fileInfo) {
				return path, fileInfo, true
			}
			evictEntry(path, entry)
		}
	}
	matchedKey := path
	fileStreamCache.Range(func(key, value any) bool {
		if entry, ok := value.(*cacheEntry); ok && entry.fileInfo != nil &&
			os.SameFile(entry.fileInfo, fileInfo) {
			if k, ok := key.(string); ok {
				matchedKey = k
				return false
			}
		}
		return true
	})
	return matchedKey, fileInfo, true
}

func readLimited(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	b, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		clear(b)
		return nil, err
	}
	if int64(len(b)) > maxBytes {
		clear(b)
		return nil, ErrStreamTooLarge
	}
	return b, nil
}

func readStream(path string, fileInfo os.FileInfo) ([]byte, error) {
	for {
		val, _ := fileStreamCache.LoadOrStore(path, &cacheEntry{fileInfo: fileInfo})
		entry := val.(*cacheEntry)

		entry.once.Do(func() {
			b, err := readLimited(path, maxStreamSize)
			entry.mu.Lock()
			if err != nil {
				entry.err = err
				entry.mu.Unlock()
				fileStreamCache.CompareAndDelete(path, entry)
				return
			}
			if !entry.cleared {
				entry.data = b
				if ttl := time.Duration(cacheTTL.Load()); ttl > 0 {
					entry.timer = time.AfterFunc(ttl, func() {
						evictEntry(path, entry)
					})
				}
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
// it caches the content in memory (up to 10 MiB) to avoid issues with multiple reads from the same stream.
func Read(path string) ([]byte, error) {
	path, fileInfo, isStream := resolvePath(path)
	if isStream {
		return readStream(path, fileInfo)
	}
	return os.ReadFile(path)
}

// Open opens a file from the given path. If it is a stream, it loads the content
// into the cache (up to 10 MiB) and returns a reader over the cached bytes.
func Open(path string) (io.ReadCloser, error) {
	path, fileInfo, isStream := resolvePath(path)
	if isStream {
		b, err := readStream(path, fileInfo)
		if err != nil {
			return nil, err
		}
		return io.NopCloser(bytes.NewReader(b)), nil
	}
	return os.Open(path)
}

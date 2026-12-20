package cache

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
)

const maxStreamSize int64 = 10 * 1024 * 1024 // 10 MiB

// ErrStreamTooLarge is returned when a stream exceeds the maximum allowed size.
var ErrStreamTooLarge = errors.New("cache: stream exceeds maximum allowed size")

// ErrStreamEmpty is returned when a stream yields no data, which usually means
// it was already consumed (e.g. re-read after its cache entry was cleared).
// It is returned instead of caching empty content.
var ErrStreamEmpty = errors.New("cache: stream is empty or was already consumed")

var (
	cacheEnabled    atomic.Bool
	fileStreamCache sync.Map
)

// Enable turns on in-memory caching. Caching is disabled by default so
// long-running library callers do not retain secrets unexpectedly.
func Enable() {
	cacheEnabled.Store(true)
}

// Disable turns off in-memory caching and clears any existing cached entries.
func Disable() {
	cacheEnabled.Store(false)
	Clear()
}

// IsEnabled reports whether in-memory caching is currently enabled.
func IsEnabled() bool {
	return cacheEnabled.Load()
}

type cacheEntry struct {
	once    sync.Once
	mu      sync.RWMutex
	data    []byte
	err     error
	cleared bool
}

func evictEntry(key any, entry *cacheEntry) {
	entry.mu.Lock()
	defer entry.mu.Unlock()
	clear(entry.data)
	entry.cleared = true
	fileStreamCache.CompareAndDelete(key, entry)
}

// Clear wipes cached stream secrets from memory by overwriting the byte slices
// with zeros before deleting them.
//
// Library users who call Enable should call Clear (e.g. defer cache.Clear())
// after completing decryption/encryption operations.
func Clear() {
	fileStreamCache.Range(func(key, value any) bool {
		if entry, ok := value.(*cacheEntry); ok {
			evictEntry(key, entry)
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
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	if _, ok := fileStreamCache.Load(path); ok {
		return path, true
	}
	fileInfo, err := statPath(path)
	if err != nil || fileInfo.Mode()&os.ModeNamedPipe == 0 {
		return path, false
	}
	return path, true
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
	if len(b) == 0 {
		return nil, ErrStreamEmpty
	}
	return b, nil
}

func (e *cacheEntry) copyData() ([]byte, bool, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.err != nil {
		return nil, false, e.err
	}
	if e.cleared {
		return nil, true, nil
	}
	b := make([]byte, len(e.data))
	copy(b, e.data)
	return b, false, nil
}

func readStream(path string) ([]byte, error) {
	for {
		val, _ := fileStreamCache.LoadOrStore(path, &cacheEntry{})
		entry := val.(*cacheEntry)

		entry.once.Do(func() {
			b, err := readLimited(path, maxStreamSize)
			entry.mu.Lock()
			defer entry.mu.Unlock()
			if err != nil {
				entry.err = err
				fileStreamCache.CompareAndDelete(path, entry)
				return
			}
			if !entry.cleared {
				entry.data = b
			} else {
				clear(b)
			}
		})

		b, cleared, err := entry.copyData()
		if err != nil {
			return nil, err
		}
		if cleared {
			continue
		}
		return b, nil
	}
}

// Stat stats path like os.Stat, but stats /dev/fd/N through a duplicate of
// the descriptor on unix. Callers deciding whether to pass a path to ReadFile
// should use it instead of os.Stat, which can fail intermittently on
// /dev/fd/N (e.g. EBADF under concurrency on macOS).
func Stat(path string) (os.FileInfo, error) {
	return statPath(path)
}

// ReadFile reads a file from the given path. When caching is enabled and the
// path is a stream (e.g., /dev/fd/* or a FIFO), it caches the content in memory
// (up to 10 MiB) to avoid read-once issues across multiple reads.
//
// The returned slice is a copy owned by the caller: Clear does not zero it,
// so callers handling key material should clear it themselves once done.
func ReadFile(path string) ([]byte, error) {
	if !IsEnabled() {
		return os.ReadFile(path)
	}
	path, isStream := resolvePath(path)
	if isStream {
		return readStream(path)
	}
	return os.ReadFile(path)
}

type wipeCloser struct {
	*bytes.Reader
	buf []byte
}

func (w *wipeCloser) Close() error {
	w.Reader.Reset(nil)
	clear(w.buf)
	w.buf = nil
	return nil
}

// OpenFile opens a file from the given path. When caching is enabled and the
// path is a stream, it loads the content into the cache (up to 10 MiB) and
// returns a ReadCloser over a copy of the cached bytes; calling Close zeroes
// that copy.
func OpenFile(path string) (io.ReadCloser, error) {
	if !IsEnabled() {
		return os.Open(path)
	}
	path, isStream := resolvePath(path)
	if isStream {
		b, err := readStream(path)
		if err != nil {
			return nil, err
		}
		return &wipeCloser{Reader: bytes.NewReader(b), buf: b}, nil
	}
	return os.Open(path)
}

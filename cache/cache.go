package cache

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

// ErrStreamTooLarge is returned when a stream exceeds the maximum allowed size.
var ErrStreamTooLarge = errors.New("cache: stream exceeds maximum allowed size")

// ErrStreamEmpty is returned when a stream yields no data, which usually means
// it was already consumed (e.g. re-read after its cache entry was cleared or
// expired). It is returned instead of caching empty content.
var ErrStreamEmpty = errors.New("cache: stream is empty or was already consumed")

var (
	cacheEnabled    atomic.Bool
	cacheTTL        atomic.Int64
	fileStreamCache sync.Map

	streamReadLocksMu sync.Mutex
	streamReadLocks   = make(map[string]*streamReadLock)

	clearersMu    sync.Mutex
	clearers      = make(map[uint64]func())
	nextClearerID uint64
)

type streamReadLock struct {
	mu   sync.Mutex
	refs int
}

func acquireStreamReadLock(path string) func() {
	streamReadLocksMu.Lock()
	rl := streamReadLocks[path]
	if rl == nil {
		rl = &streamReadLock{}
		streamReadLocks[path] = rl
	}
	rl.refs++
	streamReadLocksMu.Unlock()

	rl.mu.Lock()
	return func() {
		rl.mu.Unlock()
		streamReadLocksMu.Lock()
		rl.refs--
		if rl.refs == 0 && streamReadLocks[path] == rl {
			delete(streamReadLocks, path)
		}
		streamReadLocksMu.Unlock()
	}
}

func init() {
	cacheTTL.Store(int64(defaultCacheTTL))
}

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

// SetTTL sets the automatic expiration duration for cached stream entries.
// A non-positive duration disables automatic expiration.
func SetTTL(d time.Duration) {
	cacheTTL.Store(int64(d))
}

// RegisterClearer registers a callback to be invoked whenever Clear is called,
// and returns an idempotent unregister function that removes the callback.
//
// Intended for one-time, package-level registration (e.g. in init()). Callers
// with shorter lifetimes must invoke the returned unregister function when done
// so callbacks do not accumulate globally.
func RegisterClearer(fn func()) func() {
	if fn == nil {
		return func() {}
	}
	clearersMu.Lock()
	id := nextClearerID
	nextClearerID++
	clearers[id] = fn
	clearersMu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			clearersMu.Lock()
			delete(clearers, id)
			clearersMu.Unlock()
		})
	}
}

type cacheEntry struct {
	once     sync.Once
	mu       sync.RWMutex
	fileInfo os.FileInfo
	data     []byte
	err      error
	cleared  bool
	timer    *time.Timer

	// pin holds a reference to the stream's inode while the entry is
	// cached, so its number cannot be reused by a new FIFO created at the
	// same path; this keeps the os.SameFile checks in resolvePath reliable.
	// It must not count as a reader of the stream (see pinStream).
	pin io.Closer
}

func evictEntry(key any, entry *cacheEntry) {
	entry.mu.Lock()
	if entry.timer != nil {
		entry.timer.Stop()
		entry.timer = nil
	}
	clear(entry.data)
	entry.cleared = true
	if entry.pin != nil {
		_ = entry.pin.Close()
		entry.pin = nil
	}
	entry.mu.Unlock()
	fileStreamCache.CompareAndDelete(key, entry)
}

// Clear wipes cached stream secrets from memory by overwriting the byte slices
// with zeros before deleting them, and invokes any registered clearers.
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

	clearersMu.Lock()
	fns := make([]func(), 0, len(clearers))
	for _, fn := range clearers {
		fns = append(fns, fn)
	}
	clearersMu.Unlock()

	for _, fn := range fns {
		fn()
	}
}

func resolvePath(path string) (string, os.FileInfo, bool) {
	if absPath, err := filepath.Abs(path); err == nil {
		path = absPath
	}
	fileInfo, err := statPath(path)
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
			// Path/FD now points to a different stream; evict stale entry.
			evictEntry(path, entry)
		}
	}
	// Deduplicate symlinks or hardlinks pointing to the same underlying stream.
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
	if len(b) == 0 {
		return nil, ErrStreamEmpty
	}
	return b, nil
}

// readStreamData is the read used by readStream; tests replace it to observe
// how stream reads overlap.
var readStreamData = readLimited

func readStream(path string, fileInfo os.FileInfo) ([]byte, error) {
	for {
		val, _ := fileStreamCache.LoadOrStore(path, &cacheEntry{fileInfo: fileInfo})
		entry := val.(*cacheEntry)

		entry.once.Do(func() {
			releaseReadLock := acquireStreamReadLock(path)
			defer releaseReadLock()

			pin := pinStream(path, entry.fileInfo)
			b, err := readStreamData(path, maxStreamSize)
			entry.mu.Lock()
			if err != nil {
				if pin != nil {
					_ = pin.Close()
				}
				entry.err = err
				entry.mu.Unlock()
				fileStreamCache.CompareAndDelete(path, entry)
				return
			}

			if !entry.cleared {
				entry.data = b
				entry.pin = pin
				if ttl := time.Duration(cacheTTL.Load()); ttl > 0 {
					entry.timer = time.AfterFunc(ttl, func() {
						evictEntry(path, entry)
					})
				}
			} else {
				clear(b)
				if pin != nil {
					_ = pin.Close()
				}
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
	path, fileInfo, isStream := resolvePath(path)
	if isStream {
		return readStream(path, fileInfo)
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
	path, fileInfo, isStream := resolvePath(path)
	if isStream {
		b, err := readStream(path, fileInfo)
		if err != nil {
			return nil, err
		}
		return &wipeCloser{Reader: bytes.NewReader(b), buf: b}, nil
	}
	return os.Open(path)
}

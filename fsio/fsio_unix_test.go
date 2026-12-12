//go:build !windows

package fsio

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestReadStreamFile(t *testing.T) {
	tempDir := t.TempDir()
	fifoPath := filepath.Join(tempDir, "test_fifo")

	err := syscall.Mkfifo(fifoPath, 0o600)
	if err != nil {
		t.Fatalf("failed to create named pipe: %v", err)
	}

	content := []byte("super secret key stream")

	go func() {
		f, err := os.OpenFile(fifoPath, os.O_WRONLY, 0)
		if err != nil {
			return
		}
		defer f.Close()
		_, _ = f.Write(content)
	}()

	b1, err := Read(fifoPath)
	if err != nil {
		t.Fatalf("first Read failed: %v", err)
	}
	if !bytes.Equal(b1, content) {
		t.Errorf("expected %q, got %q", content, b1)
	}

	if _, ok := fileStreamCache.Load(fifoPath); !ok {
		t.Error("expected stream file to be cached, but it was not")
	}

	b2, err := Read(fifoPath)
	if err != nil {
		t.Fatalf("second Read failed: %v", err)
	}
	if !bytes.Equal(b2, content) {
		t.Errorf("expected cached %q, got %q", content, b2)
	}

	r, err := Open(fifoPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer r.Close()
	b3, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	if !bytes.Equal(b3, content) {
		t.Errorf("expected read cached %q, got %q", content, b3)
	}

	// Get the cache entry before clearing to verify it gets zeroed
	entryVal, ok := fileStreamCache.Load(fifoPath)
	if !ok {
		t.Fatal("expected entry to be in cache")
	}
	entry := entryVal.(*cacheEntry)

	// Clear cache and check that bytes are zeroed
	ClearCache()

	// The cached slice should be zeroed
	entry.mu.RLock()
	for i, b := range entry.data {
		if b != 0 {
			t.Errorf("expected cached byte at index %d to be zeroed, got %d", i, b)
		}
	}
	entry.mu.RUnlock()

	if _, ok := fileStreamCache.Load(fifoPath); ok {
		t.Error("expected stream file cache to be cleared, but it was still present")
	}
}

func TestConcurrentReadAndClear(t *testing.T) {
	tempDir := t.TempDir()
	fifoPath := filepath.Join(tempDir, "concurrent_fifo")

	err := syscall.Mkfifo(fifoPath, 0o600)
	if err != nil {
		t.Fatalf("failed to create named pipe: %v", err)
	}

	stop := make(chan struct{})
	go func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			f, err := os.OpenFile(fifoPath, os.O_WRONLY, 0)
			if err != nil {
				return
			}
			_, _ = f.Write([]byte("secret_value"))
			f.Close()
		}
	}()

	_, err = Read(fifoPath)
	if err != nil {
		t.Fatalf("initial read failed: %v", err)
	}

	done := make(chan bool)
	go func() {
		for range 100 {
			ClearCache()
			_, _ = Read(fifoPath)
		}
		done <- true
	}()

	go func() {
		for range 100 {
			b, err := Read(fifoPath)
			if err != nil {
				t.Errorf("Read failed: %v", err)
				continue
			}
			if len(b) == 0 || bytes.Contains(b, []byte{0}) ||
				len(bytes.ReplaceAll(b, []byte("secret_value"), nil)) != 0 {
				t.Errorf("unexpected content from FIFO: %q", b)
			}
		}
		done <- true
	}()

	<-done
	<-done

	close(stop)
	dummy, err := os.OpenFile(fifoPath, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err == nil {
		dummy.Close()
	}
}

func TestAnonymousPipe(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("failed to create pipe: %v", err)
	}
	defer r.Close()

	path := filepath.Join("/dev/fd", fmt.Sprintf("%d", r.Fd()))

	content := []byte("anonymous pipe secret key")

	go func() {
		defer w.Close()
		_, _ = w.Write(content)
	}()

	rCloser1, err := Open(path)
	if err != nil {
		t.Fatalf("first Open failed: %v", err)
	}
	b1, err := io.ReadAll(rCloser1)
	rCloser1.Close()
	if err != nil {
		t.Fatalf("first ReadAll failed: %v", err)
	}
	if !bytes.Equal(b1, content) {
		t.Errorf("expected %q, got %q", content, b1)
	}

	if _, ok := fileStreamCache.Load(path); !ok {
		t.Error("expected anonymous pipe to be cached, but it was not")
	}

	rCloser2, err := Open(path)
	if err != nil {
		t.Fatalf("second Open failed: %v", err)
	}
	b2, err := io.ReadAll(rCloser2)
	rCloser2.Close()
	if err != nil {
		t.Fatalf("second ReadAll failed: %v", err)
	}
	if !bytes.Equal(b2, content) {
		t.Errorf("expected cached %q, got %q", content, b2)
	}

	ClearCache()
}

func TestConcurrentReads(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("failed to create pipe: %v", err)
	}
	defer r.Close()

	path := filepath.Join("/dev/fd", fmt.Sprintf("%d", r.Fd()))
	content := []byte("concurrent shared secret key")

	go func() {
		defer w.Close()
		_, _ = w.Write(content)
	}()

	const numGoroutines = 50
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Add(numGoroutines)

	for range numGoroutines {
		go func() {
			defer wg.Done()
			<-start
			b, err := Read(path)
			if err != nil {
				t.Errorf("Read failed: %v", err)
				return
			}
			if !bytes.Equal(b, content) {
				t.Errorf("expected cached %q, got %q", content, b)
			}
		}()
	}

	close(start)
	wg.Wait()
	ClearCache()
}

func TestReadCanonicalization(t *testing.T) {
	tempDir := t.TempDir()
	fifoPath := filepath.Join(tempDir, "canonical_fifo")

	err := syscall.Mkfifo(fifoPath, 0o600)
	if err != nil {
		t.Fatalf("failed to create named pipe: %v", err)
	}

	content := []byte("canonicalized stream content")

	go func() {
		f, err := os.OpenFile(fifoPath, os.O_WRONLY, 0)
		if err != nil {
			return
		}
		defer f.Close()
		_, _ = f.Write(content)
	}()

	absPath := filepath.Join(tempDir, "canonical_fifo")
	altPath := filepath.Join(tempDir, "..", filepath.Base(tempDir), "canonical_fifo")

	b1, err := Read(altPath)
	if err != nil {
		t.Fatalf("first Read with altPath failed: %v", err)
	}
	if !bytes.Equal(b1, content) {
		t.Errorf("expected %q, got %q", content, b1)
	}

	b2, err := Read(absPath)
	if err != nil {
		t.Fatalf("second Read with absPath failed: %v", err)
	}
	if !bytes.Equal(b2, content) {
		t.Errorf("expected cached %q, got %q", content, b2)
	}

	if _, ok := fileStreamCache.Load(absPath); !ok {
		t.Errorf("expected stream to be cached under absolute path %q, but it was not", absPath)
	}

	ClearCache()
}

func TestSymlinkedStream(t *testing.T) {
	tempDir := t.TempDir()
	fifoPath := filepath.Join(tempDir, "target_fifo")
	if err := syscall.Mkfifo(fifoPath, 0o600); err != nil {
		t.Fatalf("failed to create named pipe: %v", err)
	}

	link1 := filepath.Join(tempDir, "link1")
	link2 := filepath.Join(tempDir, "link2")
	if err := os.Symlink(fifoPath, link1); err != nil {
		t.Fatalf("failed to create symlink1: %v", err)
	}
	if err := os.Symlink(fifoPath, link2); err != nil {
		t.Fatalf("failed to create symlink2: %v", err)
	}

	content := []byte("symlinked secret key")
	go func() {
		f, err := os.OpenFile(fifoPath, os.O_WRONLY, 0)
		if err != nil {
			return
		}
		defer f.Close()
		_, _ = f.Write(content)
	}()

	b1, err := Read(link1)
	if err != nil {
		t.Fatalf("first Read via link1 failed: %v", err)
	}
	if !bytes.Equal(b1, content) {
		t.Errorf("expected %q, got %q", content, b1)
	}

	// Second read via a different symlink should hit the same cache entry.
	b2, err := Read(link2)
	if err != nil {
		t.Fatalf("second Read via link2 failed: %v", err)
	}
	if !bytes.Equal(b2, content) {
		t.Errorf("expected cached %q, got %q", content, b2)
	}

	ClearCache()
}

func TestReadStreamTooLarge(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("failed to create pipe: %v", err)
	}
	defer r.Close()

	path := filepath.Join("/dev/fd", fmt.Sprintf("%d", r.Fd()))

	go func() {
		defer w.Close()
		chunk := bytes.Repeat([]byte("a"), 64*1024)
		for written := int64(0); written <= maxStreamSize; {
			n, err := w.Write(chunk)
			written += int64(n)
			if err != nil {
				return
			}
		}
	}()

	_, err = Read(path)
	if !errors.Is(err, ErrStreamTooLarge) {
		t.Fatalf("expected ErrStreamTooLarge, got %v", err)
	}

	if _, ok := fileStreamCache.Load(path); ok {
		t.Error("expected oversized stream NOT to remain in cache")
	}

	ClearCache()
}

func TestCacheTTLExpiration(t *testing.T) {
	SetCacheTTL(50 * time.Millisecond)
	t.Cleanup(func() {
		SetCacheTTL(defaultCacheTTL)
		ClearCache()
	})

	tempDir := t.TempDir()
	fifoPath := filepath.Join(tempDir, "ttl_fifo")
	if err := syscall.Mkfifo(fifoPath, 0o600); err != nil {
		t.Fatalf("failed to create named pipe: %v", err)
	}

	content := []byte("ephemeral secret")
	go func() {
		f, err := os.OpenFile(fifoPath, os.O_WRONLY, 0)
		if err != nil {
			return
		}
		defer f.Close()
		_, _ = f.Write(content)
	}()

	b, err := Read(fifoPath)
	if err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	if !bytes.Equal(b, content) {
		t.Errorf("expected %q, got %q", content, b)
	}

	entryVal, ok := fileStreamCache.Load(fifoPath)
	if !ok {
		t.Fatal("expected entry to be in cache")
	}
	entry := entryVal.(*cacheEntry)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, exists := fileStreamCache.Load(fifoPath); !exists {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	if _, exists := fileStreamCache.Load(fifoPath); exists {
		t.Fatal("expected cache entry to expire and be removed")
	}

	entry.mu.RLock()
	for i, v := range entry.data {
		if v != 0 {
			t.Errorf("expected expired byte at index %d to be zeroed, got %d", i, v)
		}
	}
	entry.mu.RUnlock()
}

func TestReusedStreamPath(t *testing.T) {
	tempDir := t.TempDir()
	path := filepath.Join(tempDir, "reused_path")

	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatalf("failed to create first FIFO: %v", err)
	}
	first := []byte("first stream secret")
	go func() {
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			return
		}
		defer f.Close()
		_, _ = f.Write(first)
	}()

	b1, err := Read(path)
	if err != nil {
		t.Fatalf("first Read failed: %v", err)
	}
	if !bytes.Equal(b1, first) {
		t.Fatalf("expected %q, got %q", first, b1)
	}

	// Replace the FIFO at the same path with a new FIFO (new inode).
	if err := os.Remove(path); err != nil {
		t.Fatalf("failed to remove first FIFO: %v", err)
	}
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatalf("failed to create second FIFO: %v", err)
	}
	second := []byte("second stream secret")
	go func() {
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			return
		}
		defer f.Close()
		_, _ = f.Write(second)
	}()

	b2, err := Read(path)
	if err != nil {
		t.Fatalf("second Read failed: %v", err)
	}
	if !bytes.Equal(b2, second) {
		t.Fatalf("expected %q after FIFO replacement, got %q", second, b2)
	}

	// Replace the FIFO with a regular file at the same path.
	if err := os.Remove(path); err != nil {
		t.Fatalf("failed to remove second FIFO: %v", err)
	}
	regular := []byte("regular file content")
	if err := os.WriteFile(path, regular, 0o600); err != nil {
		t.Fatalf("failed to write regular file: %v", err)
	}

	b3, err := Read(path)
	if err != nil {
		t.Fatalf("third Read (regular file) failed: %v", err)
	}
	if !bytes.Equal(b3, regular) {
		t.Fatalf("expected %q for regular file, got %q", regular, b3)
	}
	if _, ok := fileStreamCache.Load(path); ok {
		t.Error("expected regular file replacement to evict stream cache entry")
	}

	ClearCache()
}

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
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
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
			if len(b) == 0 || bytes.Contains(b, []byte{0}) || len(bytes.ReplaceAll(b, []byte("secret_value"), nil)) != 0 {
				t.Errorf("unexpected content from FIFO: %q", b)
			}
		}
		done <- true
	}()

	<-done
	<-done

	close(stop)
	for {
		select {
		case <-writerDone:
			ClearCache()
			return
		default:
			if dummy, err := os.OpenFile(fifoPath, os.O_RDONLY|syscall.O_NONBLOCK, 0); err == nil {
				_, _ = io.Copy(io.Discard, dummy)
				dummy.Close()
			}
			time.Sleep(time.Millisecond)
		}
	}
}

func TestClearCacheDuringInFlightAnonymousPipeRead(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("failed to create pipe: %v", err)
	}
	defer r.Close()

	path := filepath.Join("/dev/fd", fmt.Sprintf("%d", r.Fd()))
	absPath, err := filepath.Abs(path)
	if err != nil {
		t.Fatalf("failed to resolve abs path: %v", err)
	}
	part1 := []byte("first-half-")
	part2 := []byte("second-half-secret")
	expected := append(append([]byte(nil), part1...), part2...)

	// Write part1 without closing w, so os.ReadFile blocks mid-stream.
	if _, err := w.Write(part1); err != nil {
		t.Fatalf("failed to write part1: %v", err)
	}

	const numReaders = 10
	var wg sync.WaitGroup
	wg.Add(numReaders)
	for range numReaders {
		go func() {
			defer wg.Done()
			b, err := Read(path)
			if err != nil {
				t.Errorf("in-flight Read failed: %v", err)
				return
			}
			if !bytes.Equal(b, expected) {
				t.Errorf("expected %q, got %q", expected, b)
			}
		}()
	}

	// Wait until all readers are registered on the in-flight cacheEntry.
	var entry *cacheEntry
	for {
		if val, ok := fileStreamCache.Load(absPath); ok {
			e := val.(*cacheEntry)
			e.mu.RLock()
			refs := e.refs
			e.mu.RUnlock()
			if refs == numReaders {
				entry = e
				break
			}
		}
		time.Sleep(time.Millisecond)
	}

	// Clear the cache while os.ReadFile is still blocked waiting for EOF.
	ClearCache()

	if _, ok := fileStreamCache.Load(absPath); ok {
		t.Error("expected entry to be removed from cache immediately on ClearCache")
	}

	// Complete the write so in-flight readers finish.
	if _, err := w.Write(part2); err != nil {
		t.Fatalf("failed to write part2: %v", err)
	}
	w.Close()

	wg.Wait()

	// Once all in-flight readers finish, entry.data must be zeroed.
	entry.mu.RLock()
	defer entry.mu.RUnlock()
	if len(entry.data) != len(expected) {
		t.Fatalf("expected entry.data len %d, got %d", len(expected), len(entry.data))
	}
	for i, b := range entry.data {
		if b != 0 {
			t.Errorf("expected byte %d of cleared in-flight entry to be 0, got %d", i, b)
		}
	}
}

func TestOpenZeroesBufferOnClose(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("failed to create pipe: %v", err)
	}
	defer r.Close()
	defer ClearCache()

	path := filepath.Join("/dev/fd", fmt.Sprintf("%d", r.Fd()))
	content := []byte("secret-reader-buffer")
	go func() {
		defer w.Close()
		_, _ = w.Write(content)
	}()

	rc, err := Open(path)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	src, ok := rc.(*streamReadCloser)
	if !ok {
		t.Fatalf("expected *streamReadCloser, got %T", rc)
	}
	backingBuf := src.buf

	got, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("expected %q, got %q", content, got)
	}

	if err := rc.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	for i, b := range backingBuf {
		if b != 0 {
			t.Errorf("expected streamReadCloser buffer byte %d to be zeroed on Close, got %d", i, b)
		}
	}

	var tmp [1]byte
	if _, err := rc.Read(tmp[:]); !errors.Is(err, os.ErrClosed) {
		t.Errorf("expected os.ErrClosed after Close, got %v", err)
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

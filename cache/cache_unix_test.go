//go:build !windows

package cache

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
)

func TestDisabledSkipsStreamCache(t *testing.T) {
	Disable()

	tempDir := t.TempDir()
	fifoPath := filepath.Join(tempDir, "disabled_fifo")
	if err := syscall.Mkfifo(fifoPath, 0o600); err != nil {
		t.Fatalf("failed to create named pipe: %v", err)
	}

	content := []byte("uncached stream secret")
	go func() {
		f, err := os.OpenFile(fifoPath, os.O_WRONLY, 0)
		if err != nil {
			return
		}
		defer f.Close()
		_, _ = f.Write(content)
	}()

	b, err := ReadFile(fifoPath)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if !bytes.Equal(b, content) {
		t.Errorf("expected %q, got %q", content, b)
	}
	if _, ok := fileStreamCache.Load(fifoPath); ok {
		t.Error("expected stream NOT to be cached when cache is disabled")
	}
}

func TestReadStreamFile(t *testing.T) {
	Enable()
	t.Cleanup(Disable)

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

	b1, err := ReadFile(fifoPath)
	if err != nil {
		t.Fatalf("first ReadFile failed: %v", err)
	}
	if !bytes.Equal(b1, content) {
		t.Errorf("expected %q, got %q", content, b1)
	}

	cacheKey, err := filepath.EvalSymlinks(fifoPath)
	if err != nil {
		t.Fatalf("failed to resolve fifoPath: %v", err)
	}

	if _, ok := fileStreamCache.Load(cacheKey); !ok {
		t.Error("expected stream file to be cached, but it was not")
	}

	b2, err := ReadFile(fifoPath)
	if err != nil {
		t.Fatalf("second ReadFile failed: %v", err)
	}
	if !bytes.Equal(b2, content) {
		t.Errorf("expected cached %q, got %q", content, b2)
	}

	r, err := OpenFile(fifoPath)
	if err != nil {
		t.Fatalf("OpenFile failed: %v", err)
	}
	defer r.Close()
	b3, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("ReadAll failed: %v", err)
	}
	if !bytes.Equal(b3, content) {
		t.Errorf("expected read cached %q, got %q", content, b3)
	}

	entryVal, ok := fileStreamCache.Load(cacheKey)
	if !ok {
		t.Fatal("expected entry to be in cache")
	}
	entry := entryVal.(*cacheEntry)

	Clear()

	entry.mu.RLock()
	for i, b := range entry.data {
		if b != 0 {
			t.Errorf("expected cached byte at index %d to be zeroed, got %d", i, b)
		}
	}
	entry.mu.RUnlock()

	if _, ok := fileStreamCache.Load(cacheKey); ok {
		t.Error("expected stream file cache to be cleared, but it was still present")
	}
}

func TestAnonymousPipe(t *testing.T) {
	Enable()
	t.Cleanup(Disable)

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

	rCloser1, err := OpenFile(path)
	if err != nil {
		t.Fatalf("first OpenFile failed: %v", err)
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

	rCloser2, err := OpenFile(path)
	if err != nil {
		t.Fatalf("second OpenFile failed: %v", err)
	}
	b2, err := io.ReadAll(rCloser2)
	rCloser2.Close()
	if err != nil {
		t.Fatalf("second ReadAll failed: %v", err)
	}
	if !bytes.Equal(b2, content) {
		t.Errorf("expected cached %q, got %q", content, b2)
	}
}

func TestConcurrentReads(t *testing.T) {
	Enable()
	t.Cleanup(Disable)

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
			b, err := ReadFile(path)
			if err != nil {
				t.Errorf("ReadFile failed: %v", err)
				return
			}
			if !bytes.Equal(b, content) {
				t.Errorf("expected cached %q, got %q", content, b)
			}
		}()
	}

	close(start)
	wg.Wait()
}

func TestReadCanonicalization(t *testing.T) {
	Enable()
	t.Cleanup(Disable)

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

	b1, err := ReadFile(altPath)
	if err != nil {
		t.Fatalf("first ReadFile with altPath failed: %v", err)
	}
	if !bytes.Equal(b1, content) {
		t.Errorf("expected %q, got %q", content, b1)
	}

	b2, err := ReadFile(absPath)
	if err != nil {
		t.Fatalf("second ReadFile with absPath failed: %v", err)
	}
	if !bytes.Equal(b2, content) {
		t.Errorf("expected cached %q, got %q", content, b2)
	}

	cacheKey, err := filepath.EvalSymlinks(absPath)
	if err != nil {
		t.Fatalf("failed to resolve absPath: %v", err)
	}
	if _, ok := fileStreamCache.Load(cacheKey); !ok {
		t.Errorf("expected stream to be cached under canonical path %q, but it was not", cacheKey)
	}
}

func TestSymlinkedStream(t *testing.T) {
	Enable()
	t.Cleanup(Disable)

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

	b1, err := ReadFile(link1)
	if err != nil {
		t.Fatalf("first ReadFile via link1 failed: %v", err)
	}
	if !bytes.Equal(b1, content) {
		t.Errorf("expected %q, got %q", content, b1)
	}

	b2, err := ReadFile(link2)
	if err != nil {
		t.Fatalf("second ReadFile via link2 failed: %v", err)
	}
	if !bytes.Equal(b2, content) {
		t.Errorf("expected cached %q, got %q", content, b2)
	}
}

func TestReadStreamTooLarge(t *testing.T) {
	Enable()
	t.Cleanup(Disable)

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

	_, err = ReadFile(path)
	if !errors.Is(err, ErrStreamTooLarge) {
		t.Fatalf("expected ErrStreamTooLarge, got %v", err)
	}

	if _, ok := fileStreamCache.Load(path); ok {
		t.Error("expected oversized stream NOT to remain in cache")
	}
}

func TestOpenFileCloseWipesBuffer(t *testing.T) {
	Enable()
	t.Cleanup(Disable)

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("failed to create pipe: %v", err)
	}
	defer r.Close()

	path := filepath.Join("/dev/fd", fmt.Sprintf("%d", r.Fd()))
	content := []byte("openfile secret copy")

	go func() {
		defer w.Close()
		_, _ = w.Write(content)
	}()

	rc, err := OpenFile(path)
	if err != nil {
		t.Fatalf("OpenFile failed: %v", err)
	}
	wc, ok := rc.(*wipeCloser)
	if !ok {
		t.Fatalf("expected *wipeCloser, got %T", rc)
	}
	buf := wc.buf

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
	for i, b := range buf {
		if b != 0 {
			t.Errorf("expected returned buffer byte at index %d to be zeroed after Close, got %d", i, b)
		}
	}
}

func TestConsumedStreamAfterClear(t *testing.T) {
	Enable()
	t.Cleanup(Disable)

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("failed to create pipe: %v", err)
	}
	defer r.Close()
	path := filepath.Join("/dev/fd", fmt.Sprintf("%d", r.Fd()))

	content := []byte("read-once secret")
	if _, err := w.Write(content); err != nil {
		t.Fatalf("failed to write to pipe: %v", err)
	}
	w.Close()

	b, err := ReadFile(path)
	if err != nil {
		t.Fatalf("first ReadFile failed: %v", err)
	}
	if !bytes.Equal(b, content) {
		t.Fatalf("expected %q, got %q", content, b)
	}

	Clear()

	b, err = ReadFile(path)
	if !errors.Is(err, ErrStreamEmpty) {
		t.Fatalf("expected ErrStreamEmpty after Clear, got %q, %v", b, err)
	}
	if _, ok := fileStreamCache.Load(path); ok {
		t.Error("expected consumed stream NOT to be cached")
	}
}

func TestDevFdRegularFile(t *testing.T) {
	Enable()
	t.Cleanup(Disable)

	tempDir := t.TempDir()
	filePath := filepath.Join(tempDir, "secret.txt")
	content := []byte("fd backed by regular file")
	if err := os.WriteFile(filePath, content, 0o600); err != nil {
		t.Fatalf("failed to write temp file: %v", err)
	}

	f, err := os.Open(filePath)
	if err != nil {
		t.Fatalf("failed to open temp file: %v", err)
	}
	defer f.Close()

	fdPath := filepath.Join("/dev/fd", fmt.Sprintf("%d", f.Fd()))
	linkPath := filepath.Join(tempDir, "fd_link")
	if err := os.Symlink(fdPath, linkPath); err != nil {
		t.Fatalf("failed to create symlink to fd: %v", err)
	}

	b1, err := ReadFile(fdPath)
	if err != nil {
		t.Fatalf("first ReadFile on %s failed: %v", fdPath, err)
	}
	if !bytes.Equal(b1, content) {
		t.Errorf("expected %q, got %q", content, b1)
	}

	b2, err := ReadFile(linkPath)
	if err != nil {
		t.Fatalf("second ReadFile via symlink %s failed: %v", linkPath, err)
	}
	if !bytes.Equal(b2, content) {
		t.Errorf("expected %q, got %q", content, b2)
	}
}

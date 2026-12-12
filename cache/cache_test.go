package cache

import (
	"bytes"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestDisabledByDefault(t *testing.T) {
	if IsEnabled() {
		t.Fatal("expected cache to be disabled by default")
	}
}

func TestRegisterClearer(t *testing.T) {
	var called atomic.Bool
	RegisterClearer(func() {
		called.Store(true)
	})
	t.Cleanup(func() {
		clearersMu.Lock()
		clearers = nil
		clearersMu.Unlock()
	})

	Clear()
	if !called.Load() {
		t.Error("expected registered clearer to be called on Clear")
	}
}

func TestReadRegularFile(t *testing.T) {
	Enable()
	t.Cleanup(Disable)

	tempDir := t.TempDir()
	filePath := filepath.Join(tempDir, "test.txt")
	content := []byte("regular file content")

	err := os.WriteFile(filePath, content, 0o600)
	if err != nil {
		t.Fatalf("failed to write temp file: %v", err)
	}

	b1, err := ReadFile(filePath)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if !bytes.Equal(b1, content) {
		t.Errorf("expected %q, got %q", content, b1)
	}

	if _, ok := fileStreamCache.Load(filePath); ok {
		t.Error("expected regular file NOT to be cached, but it was")
	}
}

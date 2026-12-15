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
	var calls atomic.Int32
	unregister := RegisterClearer(func() {
		calls.Add(1)
	})
	t.Cleanup(unregister)

	Clear()
	if got := calls.Load(); got != 1 {
		t.Fatalf("expected 1 call after Clear, got %d", got)
	}

	unregister()
	unregister() // idempotent
	Clear()
	if got := calls.Load(); got != 1 {
		t.Fatalf("expected no additional calls after unregister, got %d", got)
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

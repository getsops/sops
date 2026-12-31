package common

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Distinct, fixed modification times keep these tests independent of the
// timestamp resolution of the filesystem.
var (
	fileStateBaseTime  = time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	fileStateLaterTime = fileStateBaseTime.Add(time.Hour)
)

func writeFileStateTestFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "secret.yaml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0600))
	require.NoError(t, os.Chtimes(path, fileStateBaseTime, fileStateBaseTime))
	return path
}

func TestFileStateUnchanged(t *testing.T) {
	path := writeFileStateTestFile(t, "secret: value\n")
	state, err := CaptureFileState(path)
	require.NoError(t, err)
	assert.Equal(t, path, state.Path())

	changed, err := state.Changed()
	require.NoError(t, err)
	assert.False(t, changed)
}

func TestFileStateModifiedContentAndSize(t *testing.T) {
	path := writeFileStateTestFile(t, "secret: value\n")
	state, err := CaptureFileState(path)
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(path, []byte("secret: a longer value\n"), 0600))
	// Keep the modification time, so that only the size differs.
	require.NoError(t, os.Chtimes(path, fileStateBaseTime, fileStateBaseTime))

	changed, err := state.Changed()
	require.NoError(t, err)
	assert.True(t, changed)
}

func TestFileStateModifiedContentSameSize(t *testing.T) {
	path := writeFileStateTestFile(t, "secret: value\n")
	state, err := CaptureFileState(path)
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(path, []byte("secret: other\n"), 0600))
	require.NoError(t, os.Chtimes(path, fileStateLaterTime, fileStateLaterTime))

	changed, err := state.Changed()
	require.NoError(t, err)
	assert.True(t, changed)
}

func TestFileStateModifiedModTime(t *testing.T) {
	path := writeFileStateTestFile(t, "secret: value\n")
	state, err := CaptureFileState(path)
	require.NoError(t, err)

	require.NoError(t, os.Chtimes(path, fileStateLaterTime, fileStateLaterTime))

	changed, err := state.Changed()
	require.NoError(t, err)
	assert.True(t, changed)
}

func TestFileStateReplacedByRename(t *testing.T) {
	path := writeFileStateTestFile(t, "secret: value\n")
	state, err := CaptureFileState(path)
	require.NoError(t, err)

	// Replace the file with another one of the same size, mode and
	// modification time, as an atomic write followed by a rename would.
	replacement := filepath.Join(filepath.Dir(path), "replacement.yaml")
	require.NoError(t, os.WriteFile(replacement, []byte("secret: other\n"), 0600))
	require.NoError(t, os.Chtimes(replacement, fileStateBaseTime, fileStateBaseTime))
	require.NoError(t, os.Rename(replacement, path))

	changed, err := state.Changed()
	require.NoError(t, err)
	assert.True(t, changed)
}

func TestFileStateRemoved(t *testing.T) {
	path := writeFileStateTestFile(t, "secret: value\n")
	state, err := CaptureFileState(path)
	require.NoError(t, err)

	require.NoError(t, os.Remove(path))

	changed, err := state.Changed()
	assert.ErrorIs(t, err, os.ErrNotExist)
	assert.True(t, changed)
}

func TestCaptureFileStateMissingFile(t *testing.T) {
	_, err := CaptureFileState(filepath.Join(t.TempDir(), "missing.yaml"))
	assert.ErrorIs(t, err, os.ErrNotExist)
}

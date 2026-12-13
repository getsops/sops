package common

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/cmd/sops/codes"
	. "github.com/getsops/sops/v3/cmd/sops/formats"
	"github.com/getsops/sops/v3/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli"
)

func TestCheckNoClobberFlags(t *testing.T) {
	t.Parallel()

	err := CheckNoClobberFlags(false, false, false)
	assert.NoError(t, err)

	err = CheckNoClobberFlags(false, true, false)
	assert.NoError(t, err)

	err = CheckNoClobberFlags(true, true, false)
	assert.NoError(t, err)

	err = CheckNoClobberFlags(true, false, false)
	require.Error(t, err)
	exitErr, ok := err.(*cli.ExitError)
	require.True(t, ok)
	assert.Equal(t, codes.ErrorConflictingParameters, exitErr.ExitCode())
	assert.Contains(t, exitErr.Error(), "--no-clobber requires --output")

	err = CheckNoClobberFlags(true, false, true)
	require.Error(t, err)
	exitErr, ok = err.(*cli.ExitError)
	require.True(t, ok)
	assert.Equal(t, codes.ErrorConflictingParameters, exitErr.ExitCode())
	assert.Contains(t, exitErr.Error(), "cannot use --no-clobber with --in-place")

	err = CheckNoClobberFlags(true, true, true)
	require.Error(t, err)
	exitErr, ok = err.(*cli.ExitError)
	require.True(t, ok)
	assert.Equal(t, codes.ErrorConflictingParameters, exitErr.ExitCode())
	assert.Contains(t, exitErr.Error(), "cannot use --no-clobber with --in-place")
}

func TestOpenOutputFileCreatesNewFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "out.txt")

	file, err := OpenOutputFile(path, true)
	require.NoError(t, err)
	defer file.Close()

	_, err = file.Write([]byte("fresh"))
	require.NoError(t, err)
	require.NoError(t, file.Close())

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, []byte("fresh"), got)
}

func TestOpenOutputFileNoClobberLeavesExistingBytes(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "out.txt")
	original := []byte("do-not-clobber-me")
	require.NoError(t, os.WriteFile(path, original, 0o600))

	file, err := OpenOutputFile(path, true)
	require.Error(t, err)
	assert.Nil(t, file)
	assert.True(t, os.IsExist(err), "expected existence error, got %v", err)

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, original, got)
}

func TestOpenOutputFileNoClobberLeavesSymlinkTarget(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	link := filepath.Join(dir, "link.txt")
	original := []byte("symlink-target-bytes")
	require.NoError(t, os.WriteFile(target, original, 0o600))
	require.NoError(t, os.Symlink(target, link))

	file, err := OpenOutputFile(link, true)
	require.Error(t, err)
	assert.Nil(t, file)
	assert.True(t, os.IsExist(err), "expected existence error, got %v", err)

	got, err := os.ReadFile(target)
	require.NoError(t, err)
	assert.Equal(t, original, got)

	info, err := os.Lstat(link)
	require.NoError(t, err)
	assert.NotEqual(t, 0, info.Mode()&os.ModeSymlink)
}

func TestOpenOutputFileWithoutNoClobberOverwrites(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "out.txt")
	require.NoError(t, os.WriteFile(path, []byte("old"), 0o600))

	file, err := OpenOutputFile(path, false)
	require.NoError(t, err)
	defer file.Close()
	_, err = file.Write([]byte("new"))
	require.NoError(t, err)
	require.NoError(t, file.Close())

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, []byte("new"), got)
}

func TestLoadEncryptedFileNotSopsFile(t *testing.T) {
	store := StoreForFormat(Json, config.NewStoresConfig())

	t.Run("unparsable input mentions sops", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "plain.json")
		assert.NoError(t, os.WriteFile(path, []byte("# this is just a text file\n"), 0o600))
		_, err := LoadEncryptedFile(store, path)
		assert.Error(t, err)
		assert.Equal(t, "Could not unmarshal input data: invalid character '#' looking for beginning of value"+
			" (is the file a SOPS-encrypted file in the expected format?)", err.Error())
	})

	t.Run("missing metadata is still reported as MetadataNotFound", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "plain.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"a": "b"}`), 0o600))
		_, err := LoadEncryptedFile(store, path)
		assert.Equal(t, sops.MetadataNotFound, err)
		assert.Equal(t, "sops metadata not found: the file does not appear to be encrypted with SOPS", err.Error())
	})
}

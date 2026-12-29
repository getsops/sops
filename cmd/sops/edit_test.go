package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/aes"
	"github.com/getsops/sops/v3/age"
	"github.com/getsops/sops/v3/cmd/sops/common"
	"github.com/getsops/sops/v3/keyservice"
)

func TestEditKeepsChanges(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test editor is a shell script")
	}
	for _, showMasterKeys := range []bool{false, true} {
		name := "plain"
		if showMasterKeys {
			name = "show-master-keys"
		}
		t.Run(name, func(t *testing.T) {
			isolateAgeEnvironment(t)
			key := newTestAgeKey(t)
			path := encryptTestFile(t, "secret: old\n", []sops.KeyGroup{{key}})

			editor := filepath.Join(t.TempDir(), "editor.sh")
			script := "#!/bin/sh\nsed 's/secret: old/secret: new/' \"$1\" > \"$1.tmp\" && mv \"$1.tmp\" \"$1\"\n"
			require.NoError(t, os.WriteFile(editor, []byte(script), 0700))
			t.Setenv("SOPS_EDITOR", editor)

			store := testYAMLStore()
			output, err := edit(editOpts{
				Cipher:         aes.NewCipher(),
				InputStore:     store,
				OutputStore:    store,
				InputPath:      path,
				KeyServices:    testKeyServices(),
				ShowMasterKeys: showMasterKeys,
			})
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(path, output, 0600))

			assert.Equal(t, "secret: new\n", decryptTestFile(t, path))
		})
	}
}

func TestEditStopsWhenStdinIsClosed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test editor is a shell script")
	}
	isolateAgeEnvironment(t)
	path := encryptTestFile(t, "secret: old\n", []sops.KeyGroup{{newTestAgeKey(t)}})

	// The first runs write invalid YAML, a later one would succeed
	runs := filepath.Join(t.TempDir(), "runs")
	editor := filepath.Join(t.TempDir(), "editor.sh")
	script := "#!/bin/sh\necho >> '" + runs + "'\n" +
		"if [ $(wc -l < '" + runs + "') -lt 4 ]; then echo 'secret: [' > \"$1\"; else echo 'secret: new' > \"$1\"; fi\n"
	require.NoError(t, os.WriteFile(editor, []byte(script), 0700))
	t.Setenv("SOPS_EDITOR", editor)

	stdin, err := os.Open(os.DevNull)
	require.NoError(t, err)
	defer stdin.Close()
	oldStdin := os.Stdin
	os.Stdin = stdin
	defer func() { os.Stdin = oldStdin }()

	store := testYAMLStore()
	_, err = edit(editOpts{
		Cipher:      aes.NewCipher(),
		InputStore:  store,
		OutputStore: store,
		InputPath:   path,
		KeyServices: testKeyServices(),
	})
	assert.ErrorContains(t, err, "Could not wait for a key press: EOF")

	content, err := os.ReadFile(runs)
	require.NoError(t, err)
	assert.Equal(t, "\n", string(content), "the editor should have run once")
}

func TestEditShowMasterKeysAddsKey(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test editor is a shell script")
	}
	isolateAgeEnvironment(t)
	oldKey := newTestAgeKey(t)
	oldIdentity := os.Getenv(age.SopsAgeKeyEnv)
	path := encryptTestFile(t, "secret: value\n", []sops.KeyGroup{{oldKey}})

	t.Setenv(age.SopsAgeKeyEnv, "")
	newKey := newTestAgeKey(t)
	newIdentity := os.Getenv(age.SopsAgeKeyEnv)

	editor := filepath.Join(t.TempDir(), "editor.sh")
	script := "#!/bin/sh\nawk '{ print } /^ *age:$/ { print \"        - recipient: " + newKey.Recipient + "\" }' " +
		"\"$1\" > \"$1.tmp\" && mv \"$1.tmp\" \"$1\"\n"
	require.NoError(t, os.WriteFile(editor, []byte(script), 0700))
	t.Setenv("SOPS_EDITOR", editor)

	t.Setenv(age.SopsAgeKeyEnv, oldIdentity)
	store := testYAMLStore()
	output, err := edit(editOpts{
		Cipher:         aes.NewCipher(),
		InputStore:     store,
		OutputStore:    store,
		InputPath:      path,
		KeyServices:    testKeyServices(),
		ShowMasterKeys: true,
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, output, 0600))

	for _, identity := range []string{oldIdentity, newIdentity} {
		t.Setenv(age.SopsAgeKeyEnv, identity)
		assert.Equal(t, "secret: value\n", decryptTestFile(t, path))
	}
}

func TestEditDoesNotOverwriteConcurrentChange(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test editor is a shell script")
	}
	for _, showMasterKeys := range []bool{false, true} {
		name := "plain"
		if showMasterKeys {
			name = "show-master-keys"
		}
		t.Run(name, func(t *testing.T) {
			isolateAgeEnvironment(t)
			key := newTestAgeKey(t)
			path := encryptTestFile(t, "secret: old\n", []sops.KeyGroup{{key}})
			before, err := os.ReadFile(path)
			require.NoError(t, err)

			// While the editor is open, replace the encrypted file with a
			// different encryption of the same plaintext, as sops rotate or a
			// second writer would.
			concurrent := encryptTestFile(t, "secret: old\n", []sops.KeyGroup{{key}})
			concurrentBytes, err := os.ReadFile(concurrent)
			require.NoError(t, err)
			require.NotEqual(t, before, concurrentBytes)

			editor := filepath.Join(t.TempDir(), "editor.sh")
			// Give the replacement a distinct modification time, so detection does
			// not depend on the timestamp resolution of the filesystem.
			script := "#!/bin/sh\ncp '" + concurrent + "' '" + path + "'\ntouch -m -t 200001010000 '" + path + "'\nsed 's/secret: old/secret: new/' \"$1\" > \"$1.tmp\" && mv \"$1.tmp\" \"$1\"\n"
			require.NoError(t, os.WriteFile(editor, []byte(script), 0700))
			t.Setenv("SOPS_EDITOR", editor)

			store := testYAMLStore()
			var loaded *common.FileState
			output, editErr := edit(editOpts{
				loadedFileState: &loaded,
				Cipher:          aes.NewCipher(),
				InputStore:      store,
				OutputStore:     store,
				InputPath:       path,
				KeyServices:     testKeyServices(),
				ShowMasterKeys:  showMasterKeys,
			})
			require.NoError(t, editErr)
			require.NotNil(t, loaded)
			// The caller checks for changes once, immediately before writing.
			err = rejectChangedFile(loaded, output)
			require.Error(t, err)
			assert.ErrorContains(t, err, "changed while it was being edited")
			assert.ErrorContains(t, err, "left unchanged")

			after, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, concurrentBytes, after, "the concurrent change must be kept")

			matches, err := filepath.Glob(filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".sops-edit-*"))
			require.NoError(t, err)
			require.Len(t, matches, 1, "the edited result should be saved beside the file")
			assert.Equal(t, "secret: new\n", decryptTestFile(t, matches[0]))
		})
	}
}

func TestRejectChangedFileBeforeWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secret.yaml")
	original := []byte("original ciphertext")
	require.NoError(t, os.WriteFile(path, original, 0600))
	loaded, err := common.CaptureFileState(path)
	require.NoError(t, err)

	require.NoError(t, rejectChangedFile(loaded, []byte("edited ciphertext")))

	changed := []byte("changed ciphertext")
	require.NoError(t, os.WriteFile(path, changed, 0600))
	err = rejectChangedFile(loaded, []byte("edited ciphertext"))
	require.Error(t, err)
	assert.ErrorContains(t, err, "changed while it was being edited")

	after, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, changed, after)

	matches, err := filepath.Glob(filepath.Join(dir, ".secret.yaml.sops-edit-*"))
	require.NoError(t, err)
	require.Len(t, matches, 1)
	saved, err := os.ReadFile(matches[0])
	require.NoError(t, err)
	assert.Equal(t, []byte("edited ciphertext"), saved)
}

// rewritingKeyService replaces the encrypted file the first time a data key is
// decrypted, which is what happens inside DecryptTree. It stands in for a
// change made while sops is waiting for a key, for example at a passphrase
// prompt or while SOPS_AGE_KEY_CMD runs.
type rewritingKeyService struct {
	keyservice.KeyServiceClient
	rewrite func()
	calls   int
}

func (s *rewritingKeyService) Decrypt(ctx context.Context, in *keyservice.DecryptRequest, opts ...grpc.CallOption) (*keyservice.DecryptResponse, error) {
	s.calls++
	if s.calls == 1 && s.rewrite != nil {
		s.rewrite()
	}
	return s.KeyServiceClient.Decrypt(ctx, in, opts...)
}

func TestEditDoesNotOverwriteChangeDuringDecryption(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test editor is a shell script")
	}
	for _, showMasterKeys := range []bool{false, true} {
		name := "plain"
		if showMasterKeys {
			name = "show-master-keys"
		}
		t.Run(name, func(t *testing.T) {
			isolateAgeEnvironment(t)
			key := newTestAgeKey(t)
			path := encryptTestFile(t, "secret: old\n", []sops.KeyGroup{{key}})
			before, err := os.ReadFile(path)
			require.NoError(t, err)

			// Replace the encrypted file with a different encryption of the
			// same plaintext while the data key is being retrieved.
			concurrent := encryptTestFile(t, "secret: old\n", []sops.KeyGroup{{key}})
			concurrentBytes, err := os.ReadFile(concurrent)
			require.NoError(t, err)
			require.NotEqual(t, before, concurrentBytes)

			svc := &rewritingKeyService{
				KeyServiceClient: keyservice.NewLocalClient(),
				rewrite: func() {
					require.NoError(t, os.WriteFile(path, concurrentBytes, 0600))
					// Give the replacement a distinct modification time, so detection
					// does not depend on the timestamp resolution of the filesystem.
					replaced := time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC)
					require.NoError(t, os.Chtimes(path, replaced, replaced))
				},
			}

			editor := filepath.Join(t.TempDir(), "editor.sh")
			script := "#!/bin/sh\nsed 's/secret: old/secret: new/' \"$1\" > \"$1.tmp\" && mv \"$1.tmp\" \"$1\"\n"
			require.NoError(t, os.WriteFile(editor, []byte(script), 0700))
			t.Setenv("SOPS_EDITOR", editor)

			store := testYAMLStore()
			var loaded *common.FileState
			output, editErr := edit(editOpts{
				loadedFileState: &loaded,
				Cipher:          aes.NewCipher(),
				InputStore:      store,
				OutputStore:     store,
				InputPath:       path,
				KeyServices:     []keyservice.KeyServiceClient{svc},
				ShowMasterKeys:  showMasterKeys,
			})
			require.NoError(t, editErr)
			require.NotNil(t, loaded)
			// The caller checks for changes once, immediately before writing.
			err = rejectChangedFile(loaded, output)
			require.Error(t, err)
			assert.ErrorContains(t, err, "changed while it was being edited")
			assert.ErrorContains(t, err, "left unchanged")
			assert.GreaterOrEqual(t, svc.calls, 1, "decryption should have requested the data key")

			after, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, concurrentBytes, after, "the change made during decryption must be kept")

			matches, err := filepath.Glob(filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".sops-edit-*"))
			require.NoError(t, err)
			require.Len(t, matches, 1, "the edited result should be saved beside the file")
			assert.Equal(t, "secret: new\n", decryptTestFile(t, matches[0]))
		})
	}
}

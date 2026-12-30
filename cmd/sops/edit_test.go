package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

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
	isolateAgeEnvironment(t)
	key := newTestAgeKey(t)
	path := encryptTestFile(t, "secret: old\n", []sops.KeyGroup{{key}})
	concurrent := encryptTestFile(t, "secret: concurrent\n", []sops.KeyGroup{{key}})
	concurrentBytes, err := os.ReadFile(concurrent)
	require.NoError(t, err)

	editor := filepath.Join(t.TempDir(), "editor.sh")
	script := "#!/bin/sh\ncp '" + concurrent + "' '" + path + "'\nsed 's/secret: old/secret: new/' \"$1\" > \"$1.tmp\" && mv \"$1.tmp\" \"$1\"\n"
	require.NoError(t, os.WriteFile(editor, []byte(script), 0700))
	t.Setenv("SOPS_EDITOR", editor)

	store := testYAMLStore()
	var loaded *common.FileState
	output, err := edit(editOpts{
		Cipher:          aes.NewCipher(),
		InputStore:      store,
		OutputStore:     store,
		InputPath:       path,
		KeyServices:     testKeyServices(),
		loadedFileState: &loaded,
	})
	require.NoError(t, err)
	require.ErrorContains(t, rejectChangedFile(loaded, output), "changed while it was being edited")

	after, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, concurrentBytes, after)

	matches, err := filepath.Glob(filepath.Join(filepath.Dir(path), filepath.Base(path)+".sops-edit-*"))
	require.NoError(t, err)
	require.Len(t, matches, 1)
	assert.Equal(t, "secret: new\n", decryptTestFile(t, matches[0]))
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

	matches, err := filepath.Glob(filepath.Join(dir, "secret.yaml.sops-edit-*"))
	require.NoError(t, err)
	require.Len(t, matches, 1)
	saved, err := os.ReadFile(matches[0])
	require.NoError(t, err)
	assert.Equal(t, []byte("edited ciphertext"), saved)
}

// setTestStdin replaces the standard input with the given content.
func setTestStdin(t *testing.T, content string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stdin")
	require.NoError(t, os.WriteFile(path, []byte(content), 0600))
	stdin, err := os.Open(path)
	require.NoError(t, err)
	oldStdin := os.Stdin
	os.Stdin = stdin
	t.Cleanup(func() {
		os.Stdin = oldStdin
		stdin.Close()
	})
}

func TestEditReturnsToEditorWhenEncryptionFails(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test editor is a shell script")
	}
	isolateAgeEnvironment(t)
	path := encryptTestFile(t, "secret: old\n", []sops.KeyGroup{{newTestAgeKey(t)}})

	// The first run adds a key that cannot be encrypted, the second one fixes it
	editor := filepath.Join(t.TempDir(), "editor.sh")
	script := "#!/bin/sh\nif grep -q '^8080:' \"$1\"; then sed 's/^8080:/port:/' \"$1\" > \"$1.tmp\" && mv \"$1.tmp\" \"$1\"; " +
		"else echo '8080: new' >> \"$1\"; fi\n"
	require.NoError(t, os.WriteFile(editor, []byte(script), 0700))
	t.Setenv("SOPS_EDITOR", editor)

	store := testYAMLStore()
	opts := editOpts{
		Cipher:      aes.NewCipher(),
		InputStore:  store,
		OutputStore: store,
		InputPath:   path,
		KeyServices: testKeyServices(),
	}

	setTestStdin(t, "")
	_, err := edit(opts)
	assert.ErrorContains(t, err, "non-string key", "without a key press, the original error should be returned")

	setTestStdin(t, "\n")
	output, err := edit(opts)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, output, 0600))
	assert.Equal(t, "secret: old\nport: new\n", decryptTestFile(t, path))
}

// denyFirstEncryptKeyService fails the first encryption request.
type denyFirstEncryptKeyService struct {
	keyservice.KeyServiceClient
	denied bool
}

func (ks *denyFirstEncryptKeyService) Encrypt(ctx context.Context, req *keyservice.EncryptRequest, opts ...grpc.CallOption) (*keyservice.EncryptResponse, error) {
	if !ks.denied {
		ks.denied = true
		return nil, errors.New("access denied")
	}
	return ks.KeyServiceClient.Encrypt(ctx, req, opts...)
}

func TestEditReturnsToEditorWhenKeyAccessIsDenied(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test editor is a shell script")
	}
	isolateAgeEnvironment(t)
	path := encryptTestFile(t, "secret: old\n", []sops.KeyGroup{{newTestAgeKey(t)}})
	oldIdentity := os.Getenv(age.SopsAgeKeyEnv)
	t.Setenv(age.SopsAgeKeyEnv, "")
	newKey := newTestAgeKey(t)
	newIdentity := os.Getenv(age.SopsAgeKeyEnv)
	t.Setenv(age.SopsAgeKeyEnv, oldIdentity)

	// The first run edits the file and adds a recipient, the second one changes nothing
	editor := filepath.Join(t.TempDir(), "editor.sh")
	script := "#!/bin/sh\ngrep -q 'secret: new' \"$1\" && exit\n" +
		"awk '{ sub(/secret: old/, \"secret: new\"); print } /^ *age:$/ { print \"        - recipient: " + newKey.Recipient + "\" }' " +
		"\"$1\" > \"$1.tmp\" && mv \"$1.tmp\" \"$1\"\n"
	require.NoError(t, os.WriteFile(editor, []byte(script), 0700))
	t.Setenv("SOPS_EDITOR", editor)

	setTestStdin(t, "\n")
	store := testYAMLStore()
	output, err := edit(editOpts{
		Cipher:         aes.NewCipher(),
		InputStore:     store,
		OutputStore:    store,
		InputPath:      path,
		KeyServices:    []keyservice.KeyServiceClient{&denyFirstEncryptKeyService{KeyServiceClient: keyservice.NewLocalClient()}},
		ShowMasterKeys: true,
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, output, 0600))

	for _, identity := range []string{oldIdentity, newIdentity} {
		t.Setenv(age.SopsAgeKeyEnv, identity)
		assert.Equal(t, "secret: new\n", decryptTestFile(t, path))
	}
}

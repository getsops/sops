package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/urfave/cli"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/aes"
	"github.com/getsops/sops/v3/cmd/sops/codes"
	"github.com/getsops/sops/v3/cmd/sops/common"
	"github.com/getsops/sops/v3/config"
	"github.com/getsops/sops/v3/version"
)

func replaceTestOpts(path string, plaintext string) replaceOpts {
	store := common.DefaultStoreForPath(config.NewStoresConfig(), path)
	return replaceOpts{
		Cipher:      aes.NewCipher(),
		InputStore:  store,
		OutputStore: store,
		InputPath:   path,
		Plaintext:   []byte(plaintext),
		KeyServices: testKeyServices(),
	}
}

func requireExitCode(t *testing.T, code int, err error) {
	t.Helper()
	var exitErr *cli.ExitError
	require.ErrorAs(t, err, &exitErr)
	require.Equal(t, code, exitErr.ExitCode(), "%s", err)
}

func TestReplaceKeepsUnchangedCiphertext(t *testing.T) {
	isolateAgeEnvironment(t)
	const plaintext = `# first comment
a: 1
b: old
c:
    - x
    # second comment
    - d: true
      e: 2026-01-02T03:04:05Z
removed: value
note_unencrypted: old
---
a: 1.5
`
	const newPlaintext = `# first comment
a: 1
added: value
b: new
c:
    - x
    # second comment
    - d: true
      e: 2026-01-02T03:04:05Z
note_unencrypted: new
---
a: 1.5
`
	path := encryptTestFile(t, plaintext, []sops.KeyGroup{{newTestAgeKey(t)}})
	before, err := os.ReadFile(path)
	require.NoError(t, err)

	output, changed, err := replace(replaceTestOpts(path, newPlaintext))
	require.NoError(t, err)
	require.True(t, changed)
	require.NoError(t, os.WriteFile(path, output, 0600))
	require.Equal(t, newPlaintext, decryptTestFile(t, path))

	// Only these lines may be different. In particular the recipient and the
	// encrypted data key have to stay. The metadata is part of every document.
	isChanged := func(line string) bool {
		for _, key := range []string{"added:", "b:", "removed:", "note_unencrypted:", "    lastmodified:", "    mac:"} {
			if strings.HasPrefix(line, key) {
				return true
			}
		}
		return false
	}
	unchangedLines := func(content []byte) (lines []string) {
		for _, line := range strings.Split(string(content), "\n") {
			if !isChanged(line) {
				lines = append(lines, line)
			}
		}
		return
	}
	require.Equal(t, unchangedLines(before), unchangedLines(output))

	_, changed, err = replace(replaceTestOpts(path, newPlaintext))
	require.NoError(t, err)
	require.False(t, changed)
}

func TestReplaceFormats(t *testing.T) {
	isolateAgeEnvironment(t)
	key := newTestAgeKey(t)

	for _, tt := range []struct {
		name         string
		plaintext    string
		newPlaintext string
		invalid      string
		encrypted    string
	}{
		{"secret.yaml", "a: old\n", "a: new\nb: 1\n", "a: [", "a: b\nsops: {}\n"},
		{"secret.json", "{\n\t\"a\": \"old\"\n}\n", "{\n\t\"a\": \"new\"\n}\n", "{", `{"sops": {}}`},
		{"secret.env", "A=old\n", "#comment\nA=new\n", "A", "sops_version=1\n"},
		{"secret.ini", "[s]\na = old\n", "[s]\na = new\n", "[s", "[sops]\nversion = 1\n"},
		{"secret.bin", "old", "\x00\nnew", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tt.name)
			require.NoError(t, os.WriteFile(path, []byte(tt.plaintext), 0600))

			_, _, err := replace(replaceTestOpts(path, tt.newPlaintext))
			require.Error(t, err, "the file is not encrypted")

			store := common.DefaultStoreForPath(config.NewStoresConfig(), path)
			encrypted, err := encrypt(encryptOpts{
				Cipher:        aes.NewCipher(),
				InputStore:    store,
				OutputStore:   store,
				InputPath:     path,
				KeyServices:   testKeyServices(),
				EncryptConfig: common.EncryptConfig{KeyGroups: []sops.KeyGroup{{key}}},
			})
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(path, encrypted, 0600))

			for _, empty := range []string{"", "\n", " \r\n\n"} {
				_, _, err = replace(replaceTestOpts(path, empty))
				requireExitCode(t, codes.NeedAtLeastOneDocument, err)
			}
			if tt.invalid != "" {
				_, _, err = replace(replaceTestOpts(path, tt.invalid))
				requireExitCode(t, codes.CouldNotReadInputFile, err)
			}
			if tt.encrypted != "" {
				_, _, err = replace(replaceTestOpts(path, tt.encrypted))
				requireExitCode(t, codes.FileAlreadyEncrypted, err)
			}

			_, changed, err := replace(replaceTestOpts(path, tt.plaintext))
			require.NoError(t, err)
			require.False(t, changed)

			output, changed, err := replace(replaceTestOpts(path, tt.newPlaintext))
			require.NoError(t, err)
			require.True(t, changed)
			require.NoError(t, os.WriteFile(path, output, 0600))
			decrypted, err := decrypt(decryptOpts{
				Cipher:      aes.NewCipher(),
				InputStore:  store,
				OutputStore: store,
				InputPath:   path,
				KeyServices: testKeyServices(),
			})
			require.NoError(t, err)
			require.Equal(t, tt.newPlaintext, string(decrypted))
		})
	}
}

func TestReplaceKeepsEncryptionRules(t *testing.T) {
	isolateAgeEnvironment(t)
	path := filepath.Join(t.TempDir(), "secret.yaml")
	require.NoError(t, os.WriteFile(path, []byte("password: old\n"), 0600))
	store := testYAMLStore()
	encrypted, err := encrypt(encryptOpts{
		Cipher:      aes.NewCipher(),
		InputStore:  store,
		OutputStore: store,
		InputPath:   path,
		KeyServices: testKeyServices(),
		EncryptConfig: common.EncryptConfig{
			KeyGroups:      []sops.KeyGroup{{newTestAgeKey(t)}},
			EncryptedRegex: "^pass",
		},
	})
	require.NoError(t, err)
	oldVersion := strings.Replace(string(encrypted), "version: "+version.Version, "version: 3.8.0", 1)
	require.NotEqual(t, string(encrypted), oldVersion)
	require.NoError(t, os.WriteFile(path, []byte(oldVersion), 0600))

	output, _, err := replace(replaceTestOpts(path, "password: new\npassphrase: new\nuser: new\n"))
	require.NoError(t, err)
	tree, err := store.LoadEncryptedFile(output)
	require.NoError(t, err)
	require.Equal(t, "^pass", tree.Metadata.EncryptedRegex)
	require.Equal(t, version.Version, tree.Metadata.Version)
	require.Len(t, tree.Branches[0], 3)
	require.Contains(t, tree.Branches[0][0].Value, "ENC[")
	require.Contains(t, tree.Branches[0][1].Value, "ENC[")
	require.Equal(t, "new", tree.Branches[0][2].Value)
}

func TestReplaceMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.yaml")
	_, _, err := replace(replaceTestOpts(path, "a: b\n"))
	requireExitCode(t, codes.CouldNotReadInputFile, err)
	require.NoFileExists(t, path)
}

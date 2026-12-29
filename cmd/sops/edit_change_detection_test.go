package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/aes"
	"github.com/getsops/sops/v3/age"
	"github.com/getsops/sops/v3/cmd/sops/common"
)

// loadingHookStore runs a hook the first time an encrypted file is parsed,
// after the file's contents have been read from disk.
type loadingHookStore struct {
	common.Store
	hook func()
}

func (s *loadingHookStore) LoadEncryptedFile(in []byte) (sops.Tree, error) {
	tree, err := s.Store.LoadEncryptedFile(in)
	if hook := s.hook; hook != nil {
		s.hook = nil
		hook()
	}
	return tree, err
}

func TestEditDetectsChangeDuringLoading(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test editor is a shell script")
	}
	for _, change := range []bool{false, true} {
		name := "unchanged"
		if change {
			name = "changed"
		}
		t.Run(name, func(t *testing.T) {
			isolateAgeEnvironment(t)
			key := newTestAgeKey(t)
			path := encryptTestFile(t, "secret: old\n", []sops.KeyGroup{{key}})
			initial := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
			require.NoError(t, os.Chtimes(path, initial, initial))

			concurrent := encryptTestFile(t, "secret: old\n", []sops.KeyGroup{{key}})
			concurrentBytes, err := os.ReadFile(concurrent)
			require.NoError(t, err)

			store := testYAMLStore()
			hooked := &loadingHookStore{Store: store}
			hookRan := false
			hooked.hook = func() {
				hookRan = true
				if change {
					require.NoError(t, os.WriteFile(path, concurrentBytes, 0600))
					replaced := initial.Add(time.Hour)
					require.NoError(t, os.Chtimes(path, replaced, replaced))
				}
			}

			editor := filepath.Join(t.TempDir(), "editor.sh")
			script := "#!/bin/sh\nsed 's/secret: old/secret: new/' \"$1\" > \"$1.tmp\" && mv \"$1.tmp\" \"$1\"\n"
			require.NoError(t, os.WriteFile(editor, []byte(script), 0700))
			t.Setenv("SOPS_EDITOR", editor)

			var loaded *common.FileState
			output, err := edit(editOpts{
				Cipher:          aes.NewCipher(),
				InputStore:      hooked,
				OutputStore:     store,
				InputPath:       path,
				KeyServices:     testKeyServices(),
				loadedFileState: &loaded,
			})
			require.NoError(t, err)
			require.True(t, hookRan)
			require.NotNil(t, loaded)

			err = rejectChangedFile(loaded, output)
			if !change {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.ErrorContains(t, err, "changed while it was being edited")

			after, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, concurrentBytes, after)

			matches, err := filepath.Glob(filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".sops-edit-*"))
			require.NoError(t, err)
			require.Len(t, matches, 1)
			assert.Equal(t, "secret: new\n", decryptTestFile(t, matches[0]))
		})
	}
}

// TestEditCLIHelperProcess runs the sops command in a subprocess when
// TestEditCLIChecksChangesBeforeWriting starts it.
func TestEditCLIHelperProcess(t *testing.T) {
	encoded := os.Getenv("GO_SOPS_TEST_EDIT_CLI_ARGS")
	if encoded == "" {
		return
	}
	var args []string
	if err := json.Unmarshal([]byte(encoded), &args); err != nil {
		os.Exit(2)
	}
	os.Args = append([]string{"sops"}, args...)
	main()
	os.Exit(0)
}

func TestEditCLIChecksChangesBeforeWriting(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test editor is a shell script")
	}
	exe, err := os.Executable()
	require.NoError(t, err)

	for _, command := range []string{"edit", "default"} {
		for _, scenario := range []string{"unchanged", "during decryption", "during editing", "new file"} {
			t.Run(command+"/"+scenario, func(t *testing.T) {
				isolateAgeEnvironment(t)
				key := newTestAgeKey(t)
				path := encryptTestFile(t, "secret: old\n", []sops.KeyGroup{{key}})
				initial := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
				require.NoError(t, os.Chtimes(path, initial, initial))

				concurrent := encryptTestFile(t, "secret: old\n", []sops.KeyGroup{{key}})
				concurrentBytes, err := os.ReadFile(concurrent)
				require.NoError(t, err)

				aux := t.TempDir()
				rewrite := "cp '" + concurrent + "' '" + path + "'\ntouch -m -t 200001010000 '" + path + "'\n"
				editorScript := "#!/bin/sh\n"
				if scenario == "during editing" {
					editorScript += rewrite
				}
				if scenario == "new file" {
					path = filepath.Join(t.TempDir(), "new.yaml")
					editorScript += "echo 'secret: new' > \"$1\"\n"
				} else {
					editorScript += "sed 's/secret: old/secret: new/' \"$1\" > \"$1.tmp\" && mv \"$1.tmp\" \"$1\"\n"
				}
				editor := filepath.Join(aux, "editor.sh")
				require.NoError(t, os.WriteFile(editor, []byte(editorScript), 0700))
				t.Setenv("SOPS_EDITOR", editor)

				if scenario == "during decryption" {
					keyFile := filepath.Join(aux, "key.txt")
					require.NoError(t, os.WriteFile(keyFile, []byte(os.Getenv(age.SopsAgeKeyEnv)), 0600))
					marker := filepath.Join(aux, "changed")
					keyCmd := filepath.Join(aux, "key.sh")
					script := "#!/bin/sh\nif [ ! -e '" + marker + "' ]; then\n" + rewrite + "touch '" + marker + "'\nfi\ncat '" + keyFile + "'\n"
					require.NoError(t, os.WriteFile(keyCmd, []byte(script), 0700))
					t.Setenv(age.SopsAgeKeyEnv, "")
					require.NoError(t, os.Unsetenv(age.SopsAgeKeyEnv))
					t.Setenv(age.SopsAgeKeyCmdEnv, keyCmd)
				}

				args := []string{path}
				if scenario == "new file" {
					args = []string{"--age", key.Recipient, path}
				}
				if command == "edit" {
					args = append([]string{"edit"}, args...)
				}
				encoded, err := json.Marshal(args)
				require.NoError(t, err)
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, exe, "-test.run=^TestEditCLIHelperProcess$")
				cmd.Dir = aux
				cmd.Env = append(os.Environ(), "GO_SOPS_TEST_EDIT_CLI_ARGS="+string(encoded))
				out, runErr := cmd.CombinedOutput()

				matches, err := filepath.Glob(filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".sops-edit-*"))
				require.NoError(t, err)

				if scenario == "unchanged" || scenario == "new file" {
					require.NoError(t, runErr, string(out))
					assert.Empty(t, matches)
					assert.Equal(t, "secret: new\n", decryptTestFile(t, path))
					return
				}

				require.Error(t, runErr, string(out))
				assert.Contains(t, string(out), "changed while it was being edited")
				after, err := os.ReadFile(path)
				require.NoError(t, err)
				assert.Equal(t, concurrentBytes, after)
				require.Len(t, matches, 1, "the edited result should be saved once beside the file")
				assert.Equal(t, "secret: new\n", decryptTestFile(t, matches[0]))
			})
		}
	}
}

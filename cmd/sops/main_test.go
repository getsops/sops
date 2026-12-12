package main

import (
	encodingjson "encoding/json"
	"fmt"
	"os"
	osExec "os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/age"
	"github.com/getsops/sops/v3/cmd/sops/codes"
)

const (
	testAgeRecipient = "age1lzd99uklcjnc0e7d860axevet2cz99ce9pq6tzuzd05l5nr28ams36nvun"
	testAgeIdentity  = "AGE-SECRET-KEY-1G0Q5K9TV4REQ3ZSQRMTMG8NSWQGYT0T7TZ33RAZEE0GZYVZN0APSU24RK7"
)

func TestBuildExecEnv(t *testing.T) {
	branchWithComplexValues := sops.TreeBranch{
		sops.TreeItem{
			Key:   sops.Comment{Value: " top-level comment"},
			Value: nil,
		},
		sops.TreeItem{
			Key:   "DB_PASSWORD",
			Value: "secret",
		},
		sops.TreeItem{
			Key:   "MULTILINE",
			Value: "line1\nline2",
		},
		sops.TreeItem{
			Key:   "PORT",
			Value: 5432,
		},
		sops.TreeItem{
			Key: "TAGS",
			Value: []interface{}{
				"prod",
				"primary",
			},
		},
		sops.TreeItem{
			Key: "_meta_unencrypted",
			Value: sops.TreeBranch{
				sops.TreeItem{
					Key:   "version",
					Value: 1,
				},
			},
		},
		sops.TreeItem{
			Key:   "PLAIN_NOTE_unencrypted",
			Value: "keep-me",
		},
	}

	t.Run("default fails on list value", func(t *testing.T) {
		env, err := buildExecEnv(branchWithComplexValues, false)
		require.Error(t, err)
		assert.Nil(t, env)
		assert.ErrorContains(t, err, "cannot use complex value in environment; offending key TAGS")
		var exitErr *cli.ExitError
		require.ErrorAs(t, err, &exitErr)
		assert.Equal(t, codes.ErrorGeneric, exitErr.ExitCode())
	})

	t.Run("default fails on map value", func(t *testing.T) {
		branch := sops.TreeBranch{
			sops.TreeItem{
				Key:   "DB_PASSWORD",
				Value: "secret",
			},
			sops.TreeItem{
				Key: "_meta_unencrypted",
				Value: sops.TreeBranch{
					sops.TreeItem{
						Key:   "version",
						Value: 1,
					},
				},
			},
		}
		env, err := buildExecEnv(branch, false)
		require.Error(t, err)
		assert.Nil(t, env)
		assert.ErrorContains(t, err, "cannot use complex value in environment; offending key _meta_unencrypted")
	})

	t.Run("skipComplexValues omits maps and lists and preserves scalar values", func(t *testing.T) {
		env, err := buildExecEnv(branchWithComplexValues, true)
		require.NoError(t, err)
		assert.Equal(t, []string{
			"DB_PASSWORD=secret",
			"MULTILINE=line1\nline2",
			"PORT=5432",
			"PLAIN_NOTE_unencrypted=keep-me",
		}, env)
	})

	t.Run("skipComplexValues still validates remaining scalar keys", func(t *testing.T) {
		_, err := buildExecEnv(sops.TreeBranch{
			sops.TreeItem{
				Key: "nested",
				Value: sops.TreeBranch{
					sops.TreeItem{Key: "a", Value: "b"},
				},
			},
			sops.TreeItem{
				Key:   "BAD=KEY",
				Value: "val",
			},
		}, true)
		require.Error(t, err)
		assert.ErrorContains(t, err, "cannot use keys with '=' in environment: BAD=KEY")

		_, err = buildExecEnv(sops.TreeBranch{
			sops.TreeItem{
				Key:   123,
				Value: "val",
			},
		}, true)
		require.Error(t, err)
		assert.ErrorContains(t, err, "cannot use non-string keys in environment")
	})
}

func TestSopsCLIHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_SOPS_CLI_HELPER") != "1" {
		return
	}
	for i, arg := range os.Args {
		if arg == "--" {
			os.Args = append([]string{"sops"}, os.Args[i+1:]...)
			main()
			os.Exit(0)
		}
	}
	os.Exit(2)
}

func TestExecEnvDumpHelper(t *testing.T) {
	if os.Getenv("GO_WANT_EXEC_ENV_DUMP_HELPER") != "1" {
		return
	}
	outPath := os.Getenv("GO_EXEC_ENV_DUMP_FILE")
	data, err := encodingjson.Marshal(os.Environ())
	if err != nil {
		os.Exit(1)
	}
	if err := os.WriteFile(outPath, data, 0o600); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func runSopsCLI(t *testing.T, workDir string, extraEnv []string, args ...string) ([]byte, error) {
	t.Helper()
	testBin, err := os.Executable()
	require.NoError(t, err)

	cmdArgs := append([]string{"-test.run=^TestSopsCLIHelperProcess$", "--"}, args...)
	cmd := osExec.Command(testBin, cmdArgs...)
	cmd.Dir = workDir

	var cleanEnv []string
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "SOPS_AGE_") || strings.HasPrefix(entry, "SOPS_CONFIG=") {
			continue
		}
		cleanEnv = append(cleanEnv, entry)
	}
	cleanEnv = append(cleanEnv,
		"GO_WANT_SOPS_CLI_HELPER=1",
		age.SopsAgeKeyEnv+"="+testAgeIdentity,
		"XDG_CONFIG_HOME="+workDir,
		"HOME="+workDir,
	)
	cleanEnv = append(cleanEnv, extraEnv...)
	cmd.Env = cleanEnv

	return cmd.CombinedOutput()
}

func TestExecEnvSkipComplexValuesCLI(t *testing.T) {
	tmpDir := t.TempDir()
	secretFile := filepath.Join(tmpDir, "secrets.yaml")
	plainYAML := strings.Join([]string{
		"DB_PASSWORD: super-secret-password",
		"PLAIN_NOTE_unencrypted: hello-world",
		"_meta_unencrypted:",
		"  version: 1",
		"  secrets:",
		"    DB_PASSWORD:",
		"      source: generated",
		"TAGS:",
		"  - prod",
		"  - db",
		"",
	}, "\n")
	require.NoError(t, os.WriteFile(secretFile, []byte(plainYAML), 0o600))

	out, err := runSopsCLI(t, tmpDir, nil, "encrypt", "--age", testAgeRecipient, "-i", secretFile)
	require.NoError(t, err, "sops encrypt failed: %s", string(out))

	testBin, err := os.Executable()
	require.NoError(t, err)
	dumpCmd := fmt.Sprintf("%q -test.run=^TestExecEnvDumpHelper$", testBin)

	t.Run("fails without --skip-complex-values", func(t *testing.T) {
		dumpFile := filepath.Join(tmpDir, "env_fail.json")
		out, err := runSopsCLI(
			t,
			tmpDir,
			[]string{
				"GO_WANT_EXEC_ENV_DUMP_HELPER=1",
				"GO_EXEC_ENV_DUMP_FILE=" + dumpFile,
			},
			"exec-env",
			secretFile,
			dumpCmd,
		)
		require.Error(t, err)
		assert.Contains(t, string(out), "cannot use complex value in environment; offending key _meta_unencrypted")
		_, statErr := os.Stat(dumpFile)
		assert.True(t, os.IsNotExist(statErr), "command should not have been executed on error")
	})

	t.Run("succeeds with --skip-complex-values", func(t *testing.T) {
		dumpFile := filepath.Join(tmpDir, "env_ok.json")
		out, err := runSopsCLI(
			t,
			tmpDir,
			[]string{
				"GO_WANT_EXEC_ENV_DUMP_HELPER=1",
				"GO_EXEC_ENV_DUMP_FILE=" + dumpFile,
			},
			"exec-env",
			"--skip-complex-values",
			secretFile,
			dumpCmd,
		)
		require.NoError(t, err, "sops exec-env --skip-complex-values failed: %s", string(out))

		raw, err := os.ReadFile(dumpFile)
		require.NoError(t, err)
		var childEnv []string
		require.NoError(t, encodingjson.Unmarshal(raw, &childEnv))

		envMap := make(map[string]string, len(childEnv))
		for _, kv := range childEnv {
			k, v, ok := strings.Cut(kv, "=")
			if ok {
				envMap[k] = v
			}
		}

		assert.Equal(t, "super-secret-password", envMap["DB_PASSWORD"])
		assert.Equal(t, "hello-world", envMap["PLAIN_NOTE_unencrypted"])
		_, hasMeta := envMap["_meta_unencrypted"]
		assert.False(t, hasMeta, "_meta_unencrypted should be omitted from environment")
		_, hasTags := envMap["TAGS"]
		assert.False(t, hasTags, "TAGS should be omitted from environment")
	})
}

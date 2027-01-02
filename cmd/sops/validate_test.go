package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/age"
	"github.com/getsops/sops/v3/cmd/sops/codes"
)

func TestValidateCLI(t *testing.T) {
	isolateAgeEnvironment(t)
	const secret = "test-secret-that-must-not-be-printed"
	key := newTestAgeKey(t)
	identity := os.Getenv(age.SopsAgeKeyEnv)
	path := encryptTestFile(t, "password: "+secret+"\nlabel_unencrypted: original\n", []sops.KeyGroup{{key}})
	encrypted, err := os.ReadFile(path)
	require.NoError(t, err)

	t.Run("valid", func(t *testing.T) {
		output, code := runValidateCLI(t, path)
		require.Zero(t, code, "%s", output)
		require.Contains(t, output, "Valid SOPS file")
		require.NotContains(t, output, secret)
	})

	t.Run("unencrypted comment with default flags", func(t *testing.T) {
		const comment = "test-comment-that-must-not-be-printed"
		withComment := filepath.Join(t.TempDir(), "comment.yaml")
		// Add a legacy-style plaintext comment without changing the MAC.
		contents := append([]byte("# "+comment+"\n"), encrypted...)
		require.NoError(t, os.WriteFile(withComment, contents, 0600))
		output, code := runValidateCLI(t, withComment)
		require.Zero(t, code, "%s", output)
		require.Contains(t, output, "Valid SOPS file")
		require.NotContains(t, output, comment)
	})

	t.Run("wrong key", func(t *testing.T) {
		t.Setenv(age.SopsAgeKeyEnv, "")
		newTestAgeKey(t)
		require.NotEqual(t, identity, os.Getenv(age.SopsAgeKeyEnv))
		output, code := runValidateCLI(t, path)
		require.Equal(t, codes.CouldNotRetrieveKey, code, "%s", output)
		require.NotContains(t, output, secret)
	})

	t.Run("invalid MAC", func(t *testing.T) {
		tampered := filepath.Join(t.TempDir(), "tampered.yaml")
		require.NoError(t, os.WriteFile(tampered, []byte(strings.Replace(string(encrypted), "label_unencrypted: original", "label_unencrypted: changed", 1)), 0600))
		output, code := runValidateCLI(t, tampered)
		require.Equal(t, codes.MacMismatch, code, "%s", output)
		require.NotContains(t, output, secret)
	})

	t.Run("malformed input", func(t *testing.T) {
		invalid := filepath.Join(t.TempDir(), "invalid.env")
		require.NoError(t, os.WriteFile(invalid, []byte(secret+"\n"), 0600))
		output, code := runValidateCLI(t, invalid)
		require.NotZero(t, code)
		require.Contains(t, output, "SOPS validation failed")
		require.NotContains(t, output, secret)
	})

	after, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, encrypted, after)
}

func runValidateCLI(t *testing.T, path string) (string, int) {
	t.Helper()
	binary, err := os.Executable()
	require.NoError(t, err)
	cmd := exec.Command(binary, "-test.run=^TestValidateCLIProcess$", "--", "validate", path)
	cmd.Env = append(os.Environ(), "SOPS_TEST_VALIDATE_CLI=1")
	cmd.Dir = filepath.Dir(path)
	output, err := cmd.CombinedOutput()
	if exitErr, ok := err.(*exec.ExitError); ok {
		return string(output), exitErr.ExitCode()
	}
	require.NoError(t, err)
	return string(output), 0
}

func TestValidateCLIProcess(t *testing.T) {
	if os.Getenv("SOPS_TEST_VALIDATE_CLI") != "1" {
		return
	}
	os.Args = append([]string{os.Args[0]}, os.Args[3:]...)
	main()
	os.Exit(0)
}

package exec

import (
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseExecArgsString(t *testing.T) {
	parsed, err := ParseExecArgs([]string{"file.env", "echo hello"}, true)
	require.NoError(t, err)
	assert.Equal(t, "file.env", parsed.File)
	assert.Equal(t, ExecArgsModeString, parsed.Mode)
	assert.Equal(t, "echo hello", parsed.Command)
	assert.Nil(t, parsed.Argv)
}

func TestParseExecArgsArgv(t *testing.T) {
	parsed, err := ParseExecArgs([]string{"file.env", "--", "tofu", "plan", "-var", "x=1"}, true)
	require.NoError(t, err)
	assert.Equal(t, "file.env", parsed.File)
	assert.Equal(t, ExecArgsModeArgv, parsed.Mode)
	assert.Equal(t, []string{"tofu", "plan", "-var", "x=1"}, parsed.Argv)
	assert.Equal(t, "", parsed.Command)
}

func TestParseExecArgsArgvPassesDashThrough(t *testing.T) {
	parsed, err := ParseExecArgs([]string{"file.env", "--", "git", "checkout", "--", "path"}, false)
	require.NoError(t, err)
	assert.Equal(t, ExecArgsModeArgv, parsed.Mode)
	assert.Equal(t, []string{"git", "checkout", "--", "path"}, parsed.Argv)
}

func TestParseExecArgsSubshell(t *testing.T) {
	parsed, err := ParseExecArgs([]string{"file.env"}, true)
	require.NoError(t, err)
	assert.Equal(t, ExecArgsModeSubshell, parsed.Mode)
	assert.Equal(t, "file.env", parsed.File)

	parsed, err = ParseExecArgs([]string{"file.env", "--"}, true)
	require.NoError(t, err)
	assert.Equal(t, ExecArgsModeSubshell, parsed.Mode)
}

func TestParseExecArgsSubshellNotAllowed(t *testing.T) {
	_, err := ParseExecArgs([]string{"file.env"}, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing command")

	_, err = ParseExecArgs([]string{"file.env", "--"}, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing command to execute after '--'")
}

func TestParseExecArgsErrors(t *testing.T) {
	_, err := ParseExecArgs(nil, true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing file to decrypt")

	_, err = ParseExecArgs([]string{"file.env", "a", "b"}, true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "too many positional arguments")
}

func TestDefaultShell(t *testing.T) {
	t.Setenv("SHELL", "/my/shell")
	assert.Equal(t, "/my/shell", DefaultShell())

	t.Setenv("SHELL", "")
	expected := "/bin/sh"
	if runtime.GOOS == "windows" {
		expected = "cmd.exe"
	}
	assert.Equal(t, expected, DefaultShell())
}

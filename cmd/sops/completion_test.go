package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeCompletionCLI puts a "sops" executable on PATH that stands in for the
// real binary's --generate-bash-completion output.
func fakeCompletionCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake sops is a shell script")
	}
	bin := t.TempDir()
	script := "#!/bin/sh\necho --from-cli\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "sops"), []byte(script), 0700))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestZshCompletion(t *testing.T) {
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh is not installed")
	}
	fakeCompletionCLI(t)
	fpath := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(fpath, "_sops"), []byte(GenZshCompletion("sops")), 0600))

	// _describe and _files stand in for the zsh completion system.
	stubs := `compdef() { :; }
_describe() { print -r -- "describe: ${(P)2}"; }
_files() { print -r -- files; }
`
	complete := func(t *testing.T, how string, words ...string) string {
		quoted := make([]string, len(words))
		for i, w := range words {
			quoted[i] = "'" + w + "'"
		}
		script := stubs + "fpath=(" + fpath + " $fpath)\nwords=(" + strings.Join(quoted, " ") + ")\n" + how
		out, err := exec.Command(zsh, "-f", "-c", script).CombinedOutput()
		require.NoError(t, err, string(out))
		return strings.TrimSpace(string(out))
	}
	sourced := "source " + filepath.Join(fpath, "_sops") + "\n_cli_zsh_autocomplete\n"

	t.Run("file after flag", func(t *testing.T) {
		assert.Equal(t, "files", complete(t, sourced, "sops", "-d", ""))
		assert.Equal(t, "files", complete(t, sourced, "sops", "decrypt", "-i", ""))
	})
	t.Run("flag being typed", func(t *testing.T) {
		assert.Equal(t, "describe: --from-cli", complete(t, sourced, "sops", "-d", "--ag"))
	})
	t.Run("word after command", func(t *testing.T) {
		assert.Equal(t, "describe: --from-cli", complete(t, sourced, "sops", ""))
		assert.Equal(t, "describe: --from-cli", complete(t, sourced, "sops", "decrypt", ""))
	})
	t.Run("first completion after autoload", func(t *testing.T) {
		assert.Equal(t, "files", complete(t, "autoload -Uz _sops\n_sops\n", "sops", "-d", ""))
	})
}

func TestBashCompletion(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	fakeCompletionCLI(t)
	t.Setenv("BASH_ENV", "")
	complete := func(t *testing.T, words ...string) string {
		quoted := make([]string, len(words))
		for i, w := range words {
			quoted[i] = "'" + w + "'"
		}
		script := GenBashCompletion("sops") + "\nCOMP_WORDS=(" + strings.Join(quoted, " ") + ")\n" +
			"COMP_CWORD=$((${#COMP_WORDS[@]} - 1))\n_cli_bash_autocomplete\necho \"${COMPREPLY[*]}\"\n"
		out, err := exec.Command(bash, "--norc", "--noprofile", "-c", script).CombinedOutput()
		require.NoError(t, err, string(out))
		return strings.TrimSpace(string(out))
	}

	// No reply makes bash fall back to file name completion (-o default).
	t.Run("file after flag", func(t *testing.T) {
		assert.Equal(t, "", complete(t, "sops", "-d", ""))
		assert.Equal(t, "", complete(t, "sops", "decrypt", "-i", ""))
	})
	t.Run("flag being typed", func(t *testing.T) {
		assert.Equal(t, "--from-cli", complete(t, "sops", "-d", "--"))
	})
	t.Run("word after command", func(t *testing.T) {
		assert.Equal(t, "--from-cli", complete(t, "sops", ""))
	})
}

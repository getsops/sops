package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/getsops/sops/v3/cmd/sops/codes"
	"github.com/getsops/sops/v3/cmd/sops/common"
	"github.com/getsops/sops/v3/kms"
	"github.com/getsops/sops/v3/stores/yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli"
)

func TestValidateFileForEncryption(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input string
		code  int
	}{
		{name: "empty", code: codes.NeedAtLeastOneDocument},
		{name: "plain single document", input: "secret: value\n"},
		{name: "plain multiple documents", input: "secret: first\n---\nsecret: second\n"},
		{name: "metadata in first document", input: "sops: {}\n---\nsecret: value\n", code: codes.FileAlreadyEncrypted},
		{name: "metadata in second document", input: "secret: value\n---\nsops: {}\n", code: codes.FileAlreadyEncrypted},
		{name: "metadata in middle document", input: "secret: first\n---\nsops: {}\n---\nsecret: last\n", code: codes.FileAlreadyEncrypted},
		{name: "metadata in last document", input: "secret: first\n---\nsecret: second\n---\nsops: {}\n", code: codes.FileAlreadyEncrypted},
		{name: "nested sops key", input: "secret: first\n---\napp:\n  sops: value\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := &yaml.Store{}
			branches, err := store.LoadPlainFile([]byte(tt.input))
			require.NoError(t, err)
			userErr, code := validateFileForEncryption(store, branches)
			assert.Equal(t, tt.code, code)
			switch tt.code {
			case codes.FileAlreadyEncrypted:
				assert.IsType(t, &fileAlreadyEncryptedError{}, userErr)
			case codes.NeedAtLeastOneDocument:
				assert.IsType(t, &needAtLeastOneDocument{}, userErr)
			default:
				assert.Nil(t, userErr)
			}
		})
	}
}

func TestGetEncryptConfigEncryptionContext(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), ".sops.yaml")
	rule := "creation_rules:\n  - kms: arn:aws:kms:us-east-1:123456789012:key/a\n"
	require.NoError(t, os.WriteFile(configPath, []byte(rule), 0600))

	var encryptConfig common.EncryptConfig
	var err error
	app := cli.NewApp()
	app.Writer = io.Discard
	app.Flags = []cli.Flag{cli.StringFlag{Name: "config"}, cli.StringFlag{Name: "encryption-context"}}
	app.Action = func(c *cli.Context) {
		// The encrypt and edit subcommands pass no config.
		encryptConfig, err = getEncryptConfig(c, "secret.yaml", testYAMLStore(), nil)
	}
	require.NoError(t, app.Run([]string{"sops", "--config", configPath, "--encryption-context", "Role:prod"}))
	require.NoError(t, err)

	key := encryptConfig.KeyGroups[0][0].(*kms.MasterKey)
	require.Contains(t, key.EncryptionContext, "Role")
	assert.Equal(t, "prod", *key.EncryptionContext["Role"])
}

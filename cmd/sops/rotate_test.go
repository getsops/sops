package main

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/urfave/cli"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/aes"
	"github.com/getsops/sops/v3/age"
	"github.com/getsops/sops/v3/cmd/sops/codes"
	"github.com/getsops/sops/v3/keys"
)

func TestRotateRemovesRepeatedMasterKey(t *testing.T) {
	isolateAgeEnvironment(t)
	kept, removed := newTestAgeKey(t), newTestAgeKey(t)
	duplicate := func() *age.MasterKey { return &age.MasterKey{Recipient: removed.Recipient} }

	for _, tt := range []struct {
		name  string
		group sops.KeyGroup
	}{
		{name: "once", group: sops.KeyGroup{duplicate(), kept}},
		{name: "adjacent", group: sops.KeyGroup{duplicate(), duplicate(), kept}},
		{name: "separated", group: sops.KeyGroup{duplicate(), kept, duplicate()}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := encryptTestFile(t, "secret: value\n", []sops.KeyGroup{tt.group})
			store := testYAMLStore()
			rotated, err := rotate(rotateOpts{
				Cipher:           aes.NewCipher(),
				InputStore:       store,
				OutputStore:      store,
				InputPath:        path,
				KeyServices:      testKeyServices(),
				RemoveMasterKeys: []keys.MasterKey{duplicate()},
			})
			require.NoError(t, err)

			tree, err := store.LoadEncryptedFile(rotated)
			require.NoError(t, err)
			require.Len(t, tree.Metadata.KeyGroups, 1)
			require.Len(t, tree.Metadata.KeyGroups[0], 1)
			require.Equal(t, kept.ToString(), tree.Metadata.KeyGroups[0][0].ToString())

			require.NoError(t, os.WriteFile(path, rotated, 0600))
			require.Equal(t, "secret: value\n", decryptTestFile(t, path))
		})
	}
}

func TestRotateEncryptionContext(t *testing.T) {
	const arn = "arn:aws:kms:us-east-1:123456789012:key/a"

	for _, tt := range []struct {
		name     string
		args     []string
		expected string
		wantErr  bool
	}{
		{name: "none", expected: arn},
		{name: "empty", args: []string{"--encryption-context", ""}, expected: arn},
		{name: "valid", args: []string{"--encryption-context", "app:web"}, expected: arn + "|app:web"},
		{name: "without value", args: []string{"--encryption-context", "app"}, wantErr: true},
		{name: "one of two without value", args: []string{"--encryption-context", "app:web,env"}, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var opts rotateOpts
			var err error
			app := cli.NewApp()
			app.Flags = []cli.Flag{cli.StringFlag{Name: "add-kms"}, cli.StringFlag{Name: "encryption-context"}}
			app.Action = func(c *cli.Context) { opts, err = getRotateOpts(c, "", nil, nil, nil, nil) }
			require.NoError(t, app.Run(append([]string{"sops", "--add-kms", arn}, tt.args...)))

			if tt.wantErr {
				var exitErr *cli.ExitError
				require.ErrorAs(t, err, &exitErr)
				require.Equal(t, codes.ErrorInvalidKMSEncryptionContextFormat, exitErr.ExitCode())
				return
			}
			require.NoError(t, err)
			require.Len(t, opts.AddMasterKeys, 1)
			require.Equal(t, tt.expected, opts.AddMasterKeys[0].ToString())
		})
	}
}

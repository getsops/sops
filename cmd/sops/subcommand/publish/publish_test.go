package publish

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	fage "filippo.io/age"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/aes"
	"github.com/getsops/sops/v3/age"
	"github.com/getsops/sops/v3/cmd/sops/common"
	"github.com/getsops/sops/v3/cmd/sops/formats"
	"github.com/getsops/sops/v3/config"
	"github.com/getsops/sops/v3/keyservice"
)

func TestRunUsesRecreationRuleSettings(t *testing.T) {
	for _, tc := range []struct {
		rule             string
		metadata         sops.Metadata
		fooIsUnencrypted bool
	}{
		{"unencrypted_suffix: oo", sops.Metadata{UnencryptedSuffix: "oo"}, true},
		{"encrypted_suffix: ar", sops.Metadata{EncryptedSuffix: "ar"}, true},
		{"unencrypted_regex: ^foo$", sops.Metadata{UnencryptedRegex: "^foo$"}, true},
		{"encrypted_regex: ^bar$", sops.Metadata{EncryptedRegex: "^bar$"}, true},
		{"unencrypted_comment_regex: plain", sops.Metadata{UnencryptedCommentRegex: "plain"}, true},
		{"encrypted_comment_regex: secret", sops.Metadata{EncryptedCommentRegex: "secret"}, true},
		{"mac_only_encrypted: true", sops.Metadata{MACOnlyEncrypted: true, UnencryptedSuffix: sops.DefaultUnencryptedSuffix}, false},
		// Without any of these settings, the default suffix is used, like for creation rules.
		{"", sops.Metadata{UnencryptedSuffix: sops.DefaultUnencryptedSuffix}, false},
	} {
		t.Run("rule "+tc.rule, func(t *testing.T) {
			var published []byte
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				published, _ = io.ReadAll(r.Body)
			}))
			defer server.Close()
			t.Setenv("AWS_ENDPOINT_URL", server.URL)
			t.Setenv("AWS_REGION", "us-east-1")
			t.Setenv("AWS_ACCESS_KEY_ID", "test")
			t.Setenv("AWS_SECRET_ACCESS_KEY", "test")

			identity, err := fage.GenerateX25519Identity()
			require.NoError(t, err)
			t.Setenv(age.SopsAgeKeyEnv, identity.String())
			key, err := age.MasterKeyFromRecipient(identity.Recipient().String())
			require.NoError(t, err)

			store := common.StoreForFormat(formats.Yaml, config.NewStoresConfig())
			keyServices := []keyservice.KeyServiceClient{keyservice.NewLocalClient()}

			dir := t.TempDir()
			branches, err := store.LoadPlainFile([]byte("# plain\nfoo: a\n# secret\nbar: b\nbaz_unencrypted: c\n"))
			require.NoError(t, err)
			tree := sops.Tree{Branches: branches, Metadata: sops.Metadata{
				KeyGroups:         []sops.KeyGroup{{key}},
				UnencryptedSuffix: sops.DefaultUnencryptedSuffix,
			}}
			dataKey, errs := tree.GenerateDataKeyWithKeyServices(keyServices)
			require.Empty(t, errs)
			require.NoError(t, common.EncryptTree(common.EncryptTreeOpts{Tree: &tree, Cipher: aes.NewCipher(), DataKey: dataKey}))
			encrypted, err := store.EmitEncryptedFile(tree)
			require.NoError(t, err)
			inputPath := filepath.Join(dir, "secret.yaml")
			require.NoError(t, os.WriteFile(inputPath, encrypted, 0600))

			configPath := filepath.Join(dir, ".sops.yaml")
			require.NoError(t, os.WriteFile(configPath, []byte(fmt.Sprintf(`destination_rules:
  - s3_bucket: bucket
    recreation_rule:
      age: %s
      %s
`, key.Recipient, tc.rule)), 0600))

			require.NoError(t, Run(Opts{
				Cipher:                    aes.NewCipher(),
				ConfigPath:                configPath,
				InputPath:                 inputPath,
				InputStore:                store,
				KeyServices:               keyServices,
				AcceptUnencryptedComments: true,
			}))

			result, err := store.LoadEncryptedFile(published)
			require.NoError(t, err)
			assert.Equal(t, tc.metadata.UnencryptedSuffix, result.Metadata.UnencryptedSuffix)
			assert.Equal(t, tc.metadata.EncryptedSuffix, result.Metadata.EncryptedSuffix)
			assert.Equal(t, tc.metadata.UnencryptedRegex, result.Metadata.UnencryptedRegex)
			assert.Equal(t, tc.metadata.EncryptedRegex, result.Metadata.EncryptedRegex)
			assert.Equal(t, tc.metadata.UnencryptedCommentRegex, result.Metadata.UnencryptedCommentRegex)
			assert.Equal(t, tc.metadata.EncryptedCommentRegex, result.Metadata.EncryptedCommentRegex)
			assert.Equal(t, tc.metadata.MACOnlyEncrypted, result.Metadata.MACOnlyEncrypted)

			foo, err := result.Branches[0].Truncate([]interface{}{"foo"})
			require.NoError(t, err)
			bar, err := result.Branches[0].Truncate([]interface{}{"bar"})
			require.NoError(t, err)
			assert.Equal(t, tc.fooIsUnencrypted, foo == "a")
			assert.NotEqual(t, "b", bar)

			_, err = common.DecryptTree(common.DecryptTreeOpts{Tree: &result, Cipher: aes.NewCipher(), KeyServices: keyServices, AcceptUnencryptedComments: true})
			assert.NoError(t, err)
		})
	}
}

func TestRunWithoutMatchingDestination(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, ".sops.yaml")
	err := os.WriteFile(configPath, []byte(`
destination_rules:
  - vault_path: "foo/"
    path_regex: \.enc\.yml$
`), 0o600)
	assert.NoError(t, err)
	inputPath := filepath.Join(dir, "parameters.yml")
	err = os.WriteFile(inputPath, nil, 0o600)
	assert.NoError(t, err)

	opts := Opts{
		ConfigPath: configPath,
		InputPath:  inputPath,
		RootPath:   dir,
		Recursive:  true,
	}
	assert.ErrorIs(t, Run(opts), config.ErrNoMatchingDestination)

	opts.Recursive = false
	assert.ErrorIs(t, Run(opts), config.ErrNoMatchingDestination)
}

func TestRunRecursiveWithoutDestinationRules(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, ".sops.yaml")
	err := os.WriteFile(configPath, []byte("creation_rules:\n  - pgp: foo\n"), 0o600)
	assert.NoError(t, err)
	inputPath := filepath.Join(dir, "parameters.yml")
	err = os.WriteFile(inputPath, nil, 0o600)
	assert.NoError(t, err)

	err = Run(Opts{
		ConfigPath: configPath,
		InputPath:  inputPath,
		RootPath:   dir,
		Recursive:  true,
	})
	assert.Error(t, err)
	assert.NotErrorIs(t, err, config.ErrNoMatchingDestination)
}

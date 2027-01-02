package decrypt

import (
	"os"
	"testing"
	"time"

	fage "filippo.io/age"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/age"
	"github.com/getsops/sops/v3/cmd/sops/common"
	"github.com/getsops/sops/v3/cmd/sops/formats"
	"github.com/getsops/sops/v3/config"
)

func TestDataReportsWhyDataKeyCouldNotBeDecrypted(t *testing.T) {
	// Make sure that no age identity of the user running the test is found.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	for _, name := range []string{
		age.SopsAgeKeyFileEnv,
		age.SopsAgeKeyCmdEnv,
		age.SopsAgeSshPrivateKeyFileEnv,
		age.SopsAgeSshPrivateKeyCmdEnv,
	} {
		// t.Setenv registers the cleanup that restores the original value.
		t.Setenv(name, "")
		require.NoError(t, os.Unsetenv(name))
	}

	identity, err := fage.GenerateX25519Identity()
	require.NoError(t, err)
	otherIdentity, err := fage.GenerateX25519Identity()
	require.NoError(t, err)
	t.Setenv(age.SopsAgeKeyEnv, otherIdentity.String())

	key, err := age.MasterKeyFromRecipient(identity.Recipient().String())
	require.NoError(t, err)
	require.NoError(t, key.Encrypt([]byte("data key")))

	store := common.StoreForFormat(formats.Yaml, config.NewStoresConfig())
	encrypted, err := store.EmitEncryptedFile(sops.Tree{
		Branches: sops.TreeBranches{{{Key: "secret", Value: "value"}}},
		Metadata: sops.Metadata{
			KeyGroups:                 []sops.KeyGroup{{key}},
			LastModified:              time.Now(),
			MessageAuthenticationCode: "unused",
			Version:                   "3.0.0",
		},
	})
	require.NoError(t, err)

	_, err = Data(encrypted, "yaml")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Error getting data key: 1 successful groups required, got 0")
	assert.Contains(t, err.Error(), key.Recipient)
	assert.Contains(t, err.Error(), "failed to create reader for decrypting sops data key with age")
}

package updatekeys

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	agecrypto "filippo.io/age"
	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/aes"
	"github.com/getsops/sops/v3/age"
	"github.com/getsops/sops/v3/cmd/sops/common"
	"github.com/getsops/sops/v3/config"
	"github.com/getsops/sops/v3/keyservice"
	"github.com/getsops/sops/v3/pgp"
	"github.com/getsops/sops/v3/stores/yaml"
	"github.com/stretchr/testify/require"
)

type ageTestServer struct {
	keyservice.Server
	identities age.ParsedIdentities
}

func (s ageTestServer) Decrypt(_ context.Context, request *keyservice.DecryptRequest) (*keyservice.DecryptResponse, error) {
	key, err := age.MasterKeyFromRecipient(request.Key.GetAgeKey().Recipient)
	if err != nil {
		return nil, err
	}
	key.SetEncryptedDataKey(request.Ciphertext)
	s.identities.ApplyToMasterKey(key)
	plaintext, err := key.Decrypt()
	return &keyservice.DecryptResponse{Plaintext: plaintext}, err
}

func testKey(recipient string) *age.MasterKey {
	return &age.MasterKey{Recipient: recipient}
}

func TestUpdateKeysReordersAgeRecipients(t *testing.T) {
	first, err := agecrypto.GenerateX25519Identity()
	require.NoError(t, err)
	second, err := agecrypto.GenerateX25519Identity()
	require.NoError(t, err)
	services := []keyservice.KeyServiceClient{keyservice.NewCustomLocalClient(ageTestServer{
		identities: age.ParsedIdentities{first, second},
	})}
	store := yaml.NewStore(&config.YAMLStoreConfig{})
	tree := sops.Tree{
		Branches: sops.TreeBranches{{{Key: "secret", Value: "value"}}},
		Metadata: sops.Metadata{KeyGroups: []sops.KeyGroup{{
			testKey(first.Recipient().String()), testKey(second.Recipient().String()),
		}}},
	}
	dataKey, errs := tree.GenerateDataKeyWithKeyServices(services)
	require.Empty(t, errs)
	cipher := aes.NewCipher()
	require.NoError(t, common.EncryptTree(common.EncryptTreeOpts{Tree: &tree, Cipher: cipher, DataKey: dataKey}))
	before, err := store.EmitEncryptedFile(tree)
	require.NoError(t, err)
	dir := t.TempDir()
	input := filepath.Join(dir, "secret.yaml")
	configuration := filepath.Join(dir, ".sops.yaml")
	require.NoError(t, os.WriteFile(input, before, 0600))
	rule := fmt.Sprintf("creation_rules:\n  - age: %s,%s\n", second.Recipient(), first.Recipient())
	require.NoError(t, os.WriteFile(configuration, []byte(rule), 0600))
	opts := Opts{InputPath: input, ConfigPath: configuration}
	// Without --ensure-config-order, changing only the order does not need a key service.
	require.NoError(t, UpdateKeys(opts))
	unchanged, err := os.ReadFile(input)
	require.NoError(t, err)
	require.Equal(t, before, unchanged)

	opts.EnsureConfigOrder = true
	opts.KeyServices = services
	require.NoError(t, UpdateKeys(opts))
	after, err := os.ReadFile(input)
	require.NoError(t, err)
	loaded, err := store.LoadEncryptedFile(after)
	require.NoError(t, err)
	require.Equal(t, second.Recipient().String(), loaded.Metadata.KeyGroups[0][0].ToString())
	require.Equal(t, first.Recipient().String(), loaded.Metadata.KeyGroups[0][1].ToString())
	require.Equal(t, tree.Branches, loaded.Branches)
	require.Equal(t, tree.Metadata.MessageAuthenticationCode, loaded.Metadata.MessageAuthenticationCode)
	_, err = common.DecryptTree(common.DecryptTreeOpts{Tree: &loaded, Cipher: cipher, KeyServices: opts.KeyServices})
	require.NoError(t, err)
	require.Equal(t, "value", loaded.Branches[0][0].Value)
	// A second update must leave the file byte-for-byte unchanged.
	require.NoError(t, UpdateKeys(opts))
	again, err := os.ReadFile(input)
	require.NoError(t, err)
	require.Equal(t, after, again)

	// Removing a recipient still updates the file without opting into reordering.
	opts.EnsureConfigOrder = false
	rule = fmt.Sprintf("creation_rules:\n  - age: %s\n", second.Recipient())
	require.NoError(t, os.WriteFile(configuration, []byte(rule), 0600))
	require.NoError(t, UpdateKeys(opts))
	loadedTree, err := common.LoadEncryptedFile(store, input)
	require.NoError(t, err)
	require.Len(t, loadedTree.Metadata.KeyGroups[0], 1)
	require.Equal(t, second.Recipient().String(), loadedTree.Metadata.KeyGroups[0][0].ToString())
}

func TestUpdateKeysMixedTypesAlreadyCurrent(t *testing.T) {
	identity, err := agecrypto.GenerateX25519Identity()
	require.NoError(t, err)
	store := yaml.NewStore(&config.YAMLStoreConfig{})
	tree := sops.Tree{Branches: sops.TreeBranches{{{Key: "public", Value: "value"}}}, Metadata: sops.Metadata{
		LastModified: time.Now().UTC(),
		KeyGroups: []sops.KeyGroup{{testKey(identity.Recipient().String()),
			&pgp.MasterKey{Fingerprint: "0123456789012345678901234567890123456789", CreationDate: time.Now().UTC()},
		}},
	}}
	before, err := store.EmitEncryptedFile(tree)
	require.NoError(t, err)
	dir := t.TempDir()
	input := filepath.Join(dir, "secret.yaml")
	configuration := filepath.Join(dir, ".sops.yaml")
	require.NoError(t, os.WriteFile(input, before, 0600))
	rule := fmt.Sprintf("creation_rules:\n  - key_groups:\n      - age: [%s]\n        pgp: [0123456789012345678901234567890123456789]\n", identity.Recipient())
	require.NoError(t, os.WriteFile(configuration, []byte(rule), 0600))
	// No key service: the unchanged file must not require decryption.
	require.NoError(t, UpdateKeys(Opts{InputPath: input, ConfigPath: configuration, EnsureConfigOrder: true}))
	after, err := os.ReadFile(input)
	require.NoError(t, err)
	require.Equal(t, before, after)
}

func TestUpdateKeysRemovesAndAddsKeyGroup(t *testing.T) {
	first, err := agecrypto.GenerateX25519Identity()
	require.NoError(t, err)
	second, err := agecrypto.GenerateX25519Identity()
	require.NoError(t, err)
	services := []keyservice.KeyServiceClient{keyservice.NewCustomLocalClient(ageTestServer{
		identities: age.ParsedIdentities{first, second},
	})}
	oneGroup := fmt.Sprintf("creation_rules:\n  - key_groups:\n      - age: [%s]\n", first.Recipient())
	twoGroups := oneGroup + fmt.Sprintf("      - age: [%s]\n", second.Recipient())
	store := yaml.NewStore(&config.YAMLStoreConfig{})
	cipher := aes.NewCipher()

	for _, test := range []struct {
		name      string
		threshold int
		groups    []sops.KeyGroup
		configs   []string
	}{
		{"remove a group and add it again", 2, []sops.KeyGroup{
			{testKey(first.Recipient().String())}, {testKey(second.Recipient().String())},
		}, []string{oneGroup, twoGroups}},
		{"add a group to a file with a threshold of 1", 1, []sops.KeyGroup{
			{testKey(first.Recipient().String())},
		}, []string{twoGroups}},
	} {
		t.Run(test.name, func(t *testing.T) {
			tree := sops.Tree{
				Branches: sops.TreeBranches{{{Key: "secret", Value: "value"}}},
				Metadata: sops.Metadata{KeyGroups: test.groups, ShamirThreshold: test.threshold},
			}
			dataKey, errs := tree.GenerateDataKeyWithKeyServices(services)
			require.Empty(t, errs)
			require.NoError(t, common.EncryptTree(common.EncryptTreeOpts{Tree: &tree, Cipher: cipher, DataKey: dataKey}))
			content, err := store.EmitEncryptedFile(tree)
			require.NoError(t, err)
			dir := t.TempDir()
			input := filepath.Join(dir, "secret.yaml")
			configuration := filepath.Join(dir, ".sops.yaml")
			require.NoError(t, os.WriteFile(input, content, 0600))
			for _, conf := range test.configs {
				require.NoError(t, os.WriteFile(configuration, []byte(conf), 0600))
				require.NoError(t, UpdateKeys(Opts{InputPath: input, ConfigPath: configuration, KeyServices: services}))
			}

			loaded, err := common.LoadEncryptedFile(store, input)
			require.NoError(t, err)
			require.Len(t, loaded.Metadata.KeyGroups, 2)
			require.Equal(t, 2, loaded.Metadata.ShamirThreshold)
			_, err = common.DecryptTree(common.DecryptTreeOpts{Tree: loaded, Cipher: cipher, KeyServices: services})
			require.NoError(t, err)
			require.Equal(t, "value", loaded.Branches[0][0].Value)
		})
	}
}

func TestUpdateKeysUseConfigShamirThreshold(t *testing.T) {
	first, err := agecrypto.GenerateX25519Identity()
	require.NoError(t, err)
	second, err := agecrypto.GenerateX25519Identity()
	require.NoError(t, err)
	third, err := agecrypto.GenerateX25519Identity()
	require.NoError(t, err)

	allServices := []keyservice.KeyServiceClient{keyservice.NewCustomLocalClient(ageTestServer{
		identities: age.ParsedIdentities{first, second, third},
	})}
	twoServices := []keyservice.KeyServiceClient{keyservice.NewCustomLocalClient(ageTestServer{
		identities: age.ParsedIdentities{first, second},
	})}
	store := yaml.NewStore(&config.YAMLStoreConfig{})
	cipher := aes.NewCipher()

	// Start with 3 key groups and ShamirThreshold = 3.
	tree := sops.Tree{
		Branches: sops.TreeBranches{{{Key: "secret", Value: "value"}}},
		Metadata: sops.Metadata{
			KeyGroups: []sops.KeyGroup{
				{testKey(first.Recipient().String())},
				{testKey(second.Recipient().String())},
				{testKey(third.Recipient().String())},
			},
			ShamirThreshold: 3,
		},
	}
	dataKey, errs := tree.GenerateDataKeyWithKeyServices(allServices)
	require.Empty(t, errs)
	require.NoError(t, common.EncryptTree(common.EncryptTreeOpts{Tree: &tree, Cipher: cipher, DataKey: dataKey}))
	before, err := store.EmitEncryptedFile(tree)
	require.NoError(t, err)

	dir := t.TempDir()
	input := filepath.Join(dir, "secret.yaml")
	configuration := filepath.Join(dir, ".sops.yaml")
	require.NoError(t, os.WriteFile(input, before, 0600))

	confWithThreshold := func(threshold int) string {
		return fmt.Sprintf(
			"creation_rules:\n  - shamir_threshold: %d\n    key_groups:\n      - age: [%s]\n      - age: [%s]\n      - age: [%s]\n",
			threshold, first.Recipient(), second.Recipient(), third.Recipient(),
		)
	}
	require.NoError(t, os.WriteFile(configuration, []byte(confWithThreshold(2)), 0600))

	// Default behavior: without UseConfigShamirThreshold, existing threshold (3) is preserved.
	require.NoError(t, UpdateKeys(Opts{InputPath: input, ConfigPath: configuration}))
	unchanged, err := os.ReadFile(input)
	require.NoError(t, err)
	require.Equal(t, before, unchanged)

	// With UseConfigShamirThreshold: threshold is updated from config (3 -> 2).
	opts := Opts{
		InputPath:                input,
		ConfigPath:               configuration,
		KeyServices:              allServices,
		UseConfigShamirThreshold: true,
	}
	require.NoError(t, UpdateKeys(opts))
	after, err := os.ReadFile(input)
	require.NoError(t, err)
	loaded, err := store.LoadEncryptedFile(after)
	require.NoError(t, err)
	require.Equal(t, 2, loaded.Metadata.ShamirThreshold)
	_, err = common.DecryptTree(common.DecryptTreeOpts{Tree: &loaded, Cipher: cipher, KeyServices: twoServices})
	require.NoError(t, err)
	require.Equal(t, "value", loaded.Branches[0][0].Value)

	// Idempotent: a second run with the same config leaves the file unchanged.
	require.NoError(t, UpdateKeys(opts))
	again, err := os.ReadFile(input)
	require.NoError(t, err)
	require.Equal(t, after, again)

	// Explicit CLI override takes precedence over UseConfigShamirThreshold.
	opts.ShamirThreshold = 3
	require.NoError(t, UpdateKeys(opts))
	overridden, err := common.LoadEncryptedFile(store, input)
	require.NoError(t, err)
	require.Equal(t, 3, overridden.Metadata.ShamirThreshold)

	// Oversized config threshold is clamped to len(KeyGroups).
	require.NoError(t, os.WriteFile(configuration, []byte(confWithThreshold(99)), 0600))
	opts.ShamirThreshold = 0
	require.NoError(t, os.WriteFile(input, after, 0600))
	require.NoError(t, UpdateKeys(opts))
	clamped, err := common.LoadEncryptedFile(store, input)
	require.NoError(t, err)
	require.Equal(t, 3, clamped.Metadata.ShamirThreshold)
}

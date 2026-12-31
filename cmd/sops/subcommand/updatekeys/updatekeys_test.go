package updatekeys

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
	"github.com/getsops/sops/v3/version"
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

var svcs = []keyservice.KeyServiceClient{keyservice.NewLocalClient()}

func TestUpdateKeysKeepsCiphertextOfRemainingKeys(t *testing.T) {
	ids := identities(t, 2)
	path, configPath, _ := encryptedFile(t, [][]string{{ids[0]}})
	before := load(t, path).Metadata.KeyGroups[0][0].EncryptedDataKey()

	writeConfig(t, configPath, [][]string{{ids[0], ids[1]}})
	if err := UpdateKeys(Opts{InputPath: path, ConfigPath: configPath, KeyServices: svcs}); err != nil {
		t.Fatal(err)
	}

	after := load(t, path).Metadata.KeyGroups[0][0].EncryptedDataKey()
	if !bytes.Equal(before, after) {
		t.Error("the data key was encrypted again for a key that stayed in the file")
	}
}

func TestUpdateKeysFileStillDecrypts(t *testing.T) {
	ids := identities(t, 3)
	for _, tc := range []struct {
		name     string
		from, to [][]string
	}{
		{"add key", [][]string{{ids[0]}}, [][]string{{ids[0], ids[1]}}},
		{"remove key", [][]string{{ids[0], ids[1]}}, [][]string{{ids[0]}}},
		{"add key to one of two groups", [][]string{{ids[0]}, {ids[1]}}, [][]string{{ids[0], ids[2]}, {ids[1]}}},
		// The remaining key holds a Shamir share, not the data key, so it
		// must be encrypted again.
		{"two groups to one", [][]string{{ids[0]}, {ids[1]}}, [][]string{{ids[0]}}},
		{"one group to two", [][]string{{ids[0]}}, [][]string{{ids[0]}, {ids[1]}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, configPath, dataKey := encryptedFile(t, tc.from)
			writeConfig(t, configPath, tc.to)
			if err := UpdateKeys(Opts{InputPath: path, ConfigPath: configPath, KeyServices: svcs}); err != nil {
				t.Fatal(err)
			}

			got, err := load(t, path).Metadata.GetDataKeyWithKeyServices(svcs, nil)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, dataKey) {
				t.Error("data key changed")
			}
		})
	}
}

func TestUpdateKeysRefusesEmptyKeyGroup(t *testing.T) {
	ids := identities(t, 1)
	path, configPath, _ := encryptedFile(t, [][]string{{ids[0]}})
	before, err := os.ReadFile(path)
	require.NoError(t, err)
	// A misspelled key type leaves the matching rule without any keys.
	config := fmt.Sprintf("creation_rules:\n  - key_groups:\n      - ages:\n          - %s\n", ids[0])
	require.NoError(t, os.WriteFile(configPath, []byte(config), 0o600))

	err = UpdateKeys(Opts{InputPath: path, ConfigPath: configPath, KeyServices: svcs})

	require.ErrorContains(t, err, "empty key group provided")
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, before, after)
}

// identities returns n age recipients and makes their identities available
// for decryption.
func identities(t *testing.T, n int) []string {
	var recipients, secrets []string
	for range n {
		id, err := agecrypto.GenerateHybridIdentity()
		if err != nil {
			t.Fatal(err)
		}
		recipients = append(recipients, id.Recipient().String())
		secrets = append(secrets, id.String())
	}
	t.Setenv(age.SopsAgeKeyEnv, strings.Join(secrets, "\n"))
	return recipients
}

// encryptedFile writes a file encrypted for groups, and a config that lists
// the same groups. It returns both paths and the data key.
func encryptedFile(t *testing.T, groups [][]string) (path, configPath string, dataKey []byte) {
	dir := t.TempDir()
	path = filepath.Join(dir, "secret.yaml")
	configPath = filepath.Join(dir, ".sops.yaml")
	writeConfig(t, configPath, groups)

	conf, err := config.LoadCreationRuleForFile(configPath, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	store := yaml.NewStore(&config.YAMLStoreConfig{})
	branches, err := store.LoadPlainFile([]byte("hello: world\n"))
	if err != nil {
		t.Fatal(err)
	}
	tree := sops.Tree{
		Branches: branches,
		Metadata: sops.Metadata{KeyGroups: conf.KeyGroups, Version: version.Version},
	}
	dataKey, errs := tree.GenerateDataKeyWithKeyServices(svcs)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if err := common.EncryptTree(common.EncryptTreeOpts{DataKey: dataKey, Tree: &tree, Cipher: aes.NewCipher()}); err != nil {
		t.Fatal(err)
	}
	out, err := store.EmitEncryptedFile(tree)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o600); err != nil {
		t.Fatal(err)
	}
	return path, configPath, dataKey
}

func writeConfig(t *testing.T, path string, groups [][]string) {
	var b strings.Builder
	b.WriteString("creation_rules:\n  - key_groups:\n")
	for _, group := range groups {
		b.WriteString("      - age:\n")
		for _, recipient := range group {
			fmt.Fprintf(&b, "          - %s\n", recipient)
		}
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

func load(t *testing.T, path string) *sops.Tree {
	tree, err := common.LoadEncryptedFile(yaml.NewStore(&config.YAMLStoreConfig{}), path)
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

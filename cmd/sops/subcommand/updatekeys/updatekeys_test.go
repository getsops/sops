package updatekeys

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/aes"
	sopsage "github.com/getsops/sops/v3/age"
	"github.com/getsops/sops/v3/cmd/sops/common"
	"github.com/getsops/sops/v3/config"
	"github.com/getsops/sops/v3/keyservice"
	"github.com/getsops/sops/v3/stores/yaml"
	"github.com/getsops/sops/v3/version"
)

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

// identities returns n age recipients and makes their identities available
// for decryption.
func identities(t *testing.T, n int) []string {
	var recipients, secrets []string
	for range n {
		id, err := age.GenerateHybridIdentity()
		if err != nil {
			t.Fatal(err)
		}
		recipients = append(recipients, id.Recipient().String())
		secrets = append(secrets, id.String())
	}
	t.Setenv(sopsage.SopsAgeKeyEnv, strings.Join(secrets, "\n"))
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

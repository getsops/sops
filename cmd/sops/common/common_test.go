package common

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/age"
	. "github.com/getsops/sops/v3/cmd/sops/formats"
	"github.com/getsops/sops/v3/config"
	"github.com/getsops/sops/v3/pgp"
	"github.com/stretchr/testify/assert"
)

func TestDiffKeyGroupsOrder(t *testing.T) {
	first := &age.MasterKey{Recipient: "first"}
	second := &age.MasterKey{Recipient: "second"}
	pgpKey := &pgp.MasterKey{Fingerprint: "fingerprint"}
	otherPGPKey := &pgp.MasterKey{Fingerprint: "other fingerprint"}
	tests := []struct {
		name           string
		ours, theirs   []sops.KeyGroup
		compareOrder   bool
		orderChanged   bool
		added, removed int
	}{
		{
			name:         "same order with distinct key instances",
			ours:         []sops.KeyGroup{{first, second}},
			theirs:       []sops.KeyGroup{{&age.MasterKey{Recipient: "first"}, second}},
			compareOrder: true,
		},
		{
			name:   "order-only change ignored by default",
			ours:   []sops.KeyGroup{{first, second}},
			theirs: []sops.KeyGroup{{second, first}},
		},
		{
			name:         "within-type order changed",
			ours:         []sops.KeyGroup{{first, pgpKey, second}},
			theirs:       []sops.KeyGroup{{second, first, pgpKey}},
			compareOrder: true,
			orderChanged: true,
		},
		{
			name:         "relative order between types is not persisted",
			ours:         []sops.KeyGroup{{first, pgpKey, second}},
			theirs:       []sops.KeyGroup{{pgpKey, first, second}},
			compareOrder: true,
		},
		{
			name:         "replacement is a membership change",
			ours:         []sops.KeyGroup{{first}},
			theirs:       []sops.KeyGroup{{second}},
			compareOrder: true,
			added:        1, removed: 1,
		},
		{
			name:         "reorder alongside addition of a key type",
			ours:         []sops.KeyGroup{{first, second}},
			theirs:       []sops.KeyGroup{{second, first, pgpKey}},
			compareOrder: true,
			orderChanged: true,
			added:        1,
		},
		{
			name:   "reorder alongside addition is not reported by default",
			ours:   []sops.KeyGroup{{first, second}},
			theirs: []sops.KeyGroup{{second, first, pgpKey}},
			added:  1,
		},
		{
			name:         "reorder alongside a length change in another type",
			ours:         []sops.KeyGroup{{first, second, pgpKey, otherPGPKey}},
			theirs:       []sops.KeyGroup{{second, first, pgpKey}},
			compareOrder: true,
			orderChanged: true,
			removed:      1,
		},
		{
			name:         "reorder alongside a replacement in another type",
			ours:         []sops.KeyGroup{{first, second, pgpKey}},
			theirs:       []sops.KeyGroup{{second, first, otherPGPKey}},
			compareOrder: true,
			orderChanged: true,
			added:        1,
			removed:      1,
		},
		{
			name:         "reorder alongside different duplicate counts in another type",
			ours:         []sops.KeyGroup{{first, second, pgpKey, pgpKey, otherPGPKey}},
			theirs:       []sops.KeyGroup{{second, first, pgpKey, otherPGPKey, otherPGPKey}},
			compareOrder: true,
			orderChanged: true,
		},
		{
			name:         "extra duplicate is not an order change",
			ours:         []sops.KeyGroup{{first, second}},
			theirs:       []sops.KeyGroup{{first, first, second}},
			compareOrder: true,
		},
		{
			name:         "different multiplicity is not an order change",
			ours:         []sops.KeyGroup{{first, first, second}},
			theirs:       []sops.KeyGroup{{first, second, second}},
			compareOrder: true,
		},
		{
			name:         "new group is a membership change",
			theirs:       []sops.KeyGroup{{first}},
			compareOrder: true,
			added:        1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			diffs := DiffKeyGroups(tt.ours, tt.theirs, tt.compareOrder)
			if assert.Len(t, diffs, 1) {
				assert.Equal(t, tt.orderChanged, diffs[0].OrderChanged)
				assert.Len(t, diffs[0].Added, tt.added)
				assert.Len(t, diffs[0].Removed, tt.removed)
			}
		})
	}
}

func TestStoreForPathOrFormat(t *testing.T) {
	c := config.NewStoresConfig()
	for _, format := range []string{"", "binary", "dotenv", "ini", "json", "yaml"} {
		store, err := StoreForPathOrFormat(c, "foo.json", format)
		assert.NoError(t, err, "format %q", format)
		assert.IsType(t, DefaultStoreForPathOrFormat(c, "foo.json", format), store, "format %q", format)
	}
	for _, format := range []string{"foo", "yml", "YAML", " "} {
		_, err := StoreForPathOrFormat(c, "foo.json", format)
		assert.ErrorContains(t, err, "unsupported type", "format %q", format)
	}
}

func TestLoadEncryptedFileNotSopsFile(t *testing.T) {
	store := StoreForFormat(Json, config.NewStoresConfig())

	t.Run("unparsable input mentions sops", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "plain.json")
		assert.NoError(t, os.WriteFile(path, []byte("# this is just a text file\n"), 0o600))
		_, err := LoadEncryptedFile(store, path)
		assert.Error(t, err)
		assert.Equal(t, "Could not unmarshal input data: invalid character '#' looking for beginning of value"+
			" (is the file a SOPS-encrypted file in the expected format?)", err.Error())
	})

	t.Run("missing metadata is still reported as MetadataNotFound", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "plain.json")
		assert.NoError(t, os.WriteFile(path, []byte(`{"a": "b"}`), 0o600))
		_, err := LoadEncryptedFile(store, path)
		assert.Equal(t, sops.MetadataNotFound, err)
		assert.Equal(t, "sops metadata not found: the file does not appear to be encrypted with SOPS", err.Error())
	})
}

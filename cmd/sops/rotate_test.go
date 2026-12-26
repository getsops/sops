package main

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/aes"
	"github.com/getsops/sops/v3/age"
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

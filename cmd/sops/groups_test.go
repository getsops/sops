package main

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/age"
	"github.com/getsops/sops/v3/cmd/sops/subcommand/groups"
)

func TestGroupsAdd(t *testing.T) {
	isolateAgeEnvironment(t)
	first, second := newTestAgeKey(t), newTestAgeKey(t)

	for _, tt := range []struct {
		name      string
		group     sops.KeyGroup
		threshold int
		wantErr   bool
	}{
		{name: "valid group", group: sops.KeyGroup{second}},
		{name: "threshold larger than number of groups", group: sops.KeyGroup{second}, threshold: 5, wantErr: true},
		{name: "threshold too small", group: sops.KeyGroup{second}, threshold: 1, wantErr: true},
		{name: "empty group", group: sops.KeyGroup{}, wantErr: true},
		{name: "invalid recipient", group: sops.KeyGroup{&age.MasterKey{Recipient: "invalid"}}, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := encryptTestFile(t, "secret: value\n", []sops.KeyGroup{{first}})
			before, err := os.ReadFile(path)
			require.NoError(t, err)

			err = groups.Add(groups.AddOpts{
				InputPath:      path,
				InputStore:     testYAMLStore(),
				OutputStore:    testYAMLStore(),
				Group:          tt.group,
				GroupThreshold: tt.threshold,
				InPlace:        true,
				KeyServices:    testKeyServices(),
			})
			after, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			if tt.wantErr {
				require.Error(t, err)
				require.Equal(t, string(before), string(after))
			} else {
				require.NoError(t, err)
				require.NotEqual(t, string(before), string(after))
			}
			// The file must never end up in a state where it cannot be decrypted.
			require.Equal(t, "secret: value\n", decryptTestFile(t, path))
		})
	}
}

func TestGroupsDelete(t *testing.T) {
	isolateAgeEnvironment(t)
	first, second, third := newTestAgeKey(t), newTestAgeKey(t), newTestAgeKey(t)

	for _, tt := range []struct {
		name      string
		index     uint
		threshold int
		wantErr   bool
	}{
		{name: "valid index", index: 2, threshold: 2},
		{name: "index out of range", index: 3, threshold: 2, wantErr: true},
		{name: "threshold too small", index: 2, threshold: 1, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := encryptTestFile(t, "secret: value\n", []sops.KeyGroup{{first}, {second}, {third}})
			before, err := os.ReadFile(path)
			require.NoError(t, err)

			err = groups.Delete(groups.DeleteOpts{
				InputPath:      path,
				InputStore:     testYAMLStore(),
				OutputStore:    testYAMLStore(),
				Group:          tt.index,
				GroupThreshold: tt.threshold,
				InPlace:        true,
				KeyServices:    testKeyServices(),
			})
			after, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			if tt.wantErr {
				require.Error(t, err)
				require.Equal(t, string(before), string(after))
			} else {
				require.NoError(t, err)
				require.NotEqual(t, string(before), string(after))
			}
			require.Equal(t, "secret: value\n", decryptTestFile(t, path))
		})
	}
}

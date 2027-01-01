package main

import (
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/age"
	"github.com/getsops/sops/v3/cmd/sops/codes"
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
				InputPath:       path,
				InputStore:      testYAMLStore(),
				OutputStore:     testYAMLStore(),
				Group:           tt.group,
				ShamirThreshold: tt.threshold,
				InPlace:         true,
				KeyServices:     testKeyServices(),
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
				InputPath:       path,
				InputStore:      testYAMLStore(),
				OutputStore:     testYAMLStore(),
				Group:           tt.index,
				ShamirThreshold: tt.threshold,
				InPlace:         true,
				KeyServices:     testKeyServices(),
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

func TestGroupsReportWhyDecryptionFailed(t *testing.T) {
	isolateAgeEnvironment(t)
	first, second := newTestAgeKey(t), newTestAgeKey(t)
	path := encryptTestFile(t, "secret: value\n", []sops.KeyGroup{{first}, {second}})
	t.Setenv(age.SopsAgeKeyEnv, "")
	other := newTestAgeKey(t)

	store := testYAMLStore()
	for name, err := range map[string]error{
		"add": groups.Add(groups.AddOpts{
			InputPath:   path,
			InputStore:  store,
			OutputStore: store,
			Group:       sops.KeyGroup{other},
			KeyServices: testKeyServices(),
		}),
		"delete": groups.Delete(groups.DeleteOpts{
			InputPath:   path,
			InputStore:  store,
			OutputStore: store,
			Group:       1,
			KeyServices: testKeyServices(),
		}),
	} {
		t.Run(name, func(t *testing.T) {
			var exitErr *cli.ExitError
			require.ErrorAs(t, err, &exitErr)
			assert.Equal(t, codes.CouldNotRetrieveKey, exitErr.ExitCode())
			assert.Contains(t, exitErr.Error(), first.Recipient)
		})
	}
}

func TestGroupsAddKeyGroup(t *testing.T) {
	const (
		arn   = "arn:aws:kms:us-east-1:123456789012:key/"
		vault = "https://vault.example.com:8200/v1/transit/keys/"
		azure = "https://test.vault.azure.net/keys/"
		gcp   = "projects/p/locations/l/keyRings/r/cryptoKeys/"
		hw    = "tr-west-1:12345678-1234-1234-1234-12345678901"
	)
	isolateAgeEnvironment(t)
	age1, age2 := newTestAgeKey(t).Recipient, newTestAgeKey(t).Recipient

	for _, tt := range []struct {
		name     string
		args     []string
		expected []string
		wantErr  string
	}{
		{name: "none"},
		{name: "one", args: []string{"--age", age1}, expected: []string{age1}},
		{name: "repeated kms", args: []string{"--kms", arn + "a", "--kms", arn + "b"}, expected: []string{arn + "a", arn + "b"}},
		{name: "list of kms", args: []string{"--kms", arn + "a," + arn + "b"}, expected: []string{arn + "a", arn + "b"}},
		{name: "list of pgp", args: []string{"--pgp", "AAAA, BBBB"}, expected: []string{"AAAA", "BBBB"}},
		{name: "list of gcp-kms", args: []string{"--gcp-kms", gcp + "a," + gcp + "b"}, expected: []string{gcp + "a", gcp + "b"}},
		{name: "list of hckms", args: []string{"--hckms", hw + "0," + hw + "1"}, expected: []string{hw + "0", hw + "1"}},
		{name: "list of azure-kv", args: []string{"--azure-kv", azure + "a/1," + azure + "b/2"}, expected: []string{azure + "a/1", azure + "b/2"}},
		{name: "list of hc-vault-transit", args: []string{"--hc-vault-transit", vault + "a," + vault + "b"}, expected: []string{vault + "a", vault + "b"}},
		{name: "list of age", args: []string{"--age", age1 + "," + age2}, expected: []string{age1, age2}},
		{name: "empty hc-vault-transit", args: []string{"--hc-vault-transit", "", "--age", age1}, expected: []string{age1}},
		{name: "empty pgp", args: []string{"--pgp", "", "--age", age1}, expected: []string{age1}},
		{name: "invalid hc-vault-transit", args: []string{"--hc-vault-transit", "vault"}, wantErr: "missing scheme"},
		{name: "invalid encryption-context", args: []string{"--kms", arn + "a", "--encryption-context", "foo"}, wantErr: "Invalid KMS encryption context format"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var group sops.KeyGroup
			var err error
			app := cli.NewApp()
			app.Writer = io.Discard
			for _, name := range []string{"kms", "pgp", "gcp-kms", "hckms", "azure-kv", "hc-vault-transit", "age"} {
				app.Flags = append(app.Flags, cli.StringSliceFlag{Name: name})
			}
			app.Flags = append(app.Flags, cli.StringFlag{Name: "encryption-context"}, cli.StringFlag{Name: "aws-profile"})
			app.Action = func(c *cli.Context) { group, err = keyGroupToAdd(c) }
			require.NoError(t, app.Run(append([]string{"sops"}, tt.args...)))

			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			var actual []string
			for _, key := range group {
				actual = append(actual, key.ToString())
			}
			assert.Equal(t, tt.expected, actual)
		})
	}
}

func TestGroupsDeleteToSingleGroupClearsThreshold(t *testing.T) {
	isolateAgeEnvironment(t)
	first, second, third := newTestAgeKey(t), newTestAgeKey(t), newTestAgeKey(t)
	path := encryptTestFile(t, "secret: value\n", []sops.KeyGroup{{first}, {second}})

	require.NoError(t, groups.Delete(groups.DeleteOpts{
		InputPath:       path,
		InputStore:      testYAMLStore(),
		OutputStore:     testYAMLStore(),
		Group:           1,
		ShamirThreshold: 1,
		InPlace:         true,
		KeyServices:     testKeyServices(),
	}))
	require.NoError(t, groups.Add(groups.AddOpts{
		InputPath:   path,
		InputStore:  testYAMLStore(),
		OutputStore: testYAMLStore(),
		Group:       sops.KeyGroup{third},
		InPlace:     true,
		KeyServices: testKeyServices(),
	}))
	require.Equal(t, "secret: value\n", decryptTestFile(t, path))
}

func TestGroupsDeleteRejectsNegativeThreshold(t *testing.T) {
	isolateAgeEnvironment(t)
	first, second := newTestAgeKey(t), newTestAgeKey(t)
	path := encryptTestFile(t, "secret: value\n", []sops.KeyGroup{{first}, {second}})
	before, err := os.ReadFile(path)
	require.NoError(t, err)

	err = groups.Delete(groups.DeleteOpts{
		InputPath:       path,
		InputStore:      testYAMLStore(),
		OutputStore:     testYAMLStore(),
		Group:           1,
		ShamirThreshold: -1,
		InPlace:         true,
		KeyServices:     testKeyServices(),
	})
	require.Error(t, err)
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, string(before), string(after))
}

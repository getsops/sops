package main

import (
	"flag"
	"testing"

	"github.com/getsops/sops/v3"
	"github.com/stretchr/testify/assert"
	"github.com/urfave/cli"
)

func TestParseTreePath(t *testing.T) {
	path, err := parseTreePath(`["a"][0]['b'][12]`)
	assert.NoError(t, err)
	assert.Equal(t, []interface{}{"a", 0, "b", 12}, path)
}

func TestParseTreePathInvalid(t *testing.T) {
	// These used to make sops panic instead of reporting an error.
	for _, arg := range []string{`[]`, `["]`, `[']`, `["a"][-1]`, `[-1]`, `["a"][]`} {
		path, err := parseTreePath(arg)
		assert.Error(t, err, arg)
		assert.Nil(t, path, arg)
	}
	// These used to be accepted with the last character of the key removed.
	for _, arg := range []string{`["a]`, `['a]`, `["a']`, `["key]["b"]`} {
		path, err := parseTreePath(arg)
		assert.ErrorContains(t, err, "unterminated string", arg)
		assert.Nil(t, path, arg)
	}
}

func TestJSONValueToTreeInsertableValue(t *testing.T) {
	for _, tc := range []struct {
		json     string
		expected interface{}
	}{
		{`8080`, 8080},
		{`-1`, -1},
		{`123456789012`, 123456789012},
		{`1234567890123456789`, 1234567890123456789},
		{" 8080\n", 8080},
		{`1.5`, 1.5},
		{`1e3`, 1000.0},
		{`12345678901234567890`, 12345678901234567890.0},
		{`"8080"`, "8080"},
		{`true`, true},
		{`null`, nil},
		{`{"a": 123456789012}`, sops.TreeBranch{sops.TreeItem{Key: "a", Value: 123456789012}}},
	} {
		value, err := jsonValueToTreeInsertableValue(tc.json)
		assert.NoError(t, err, tc.json)
		assert.Equal(t, tc.expected, value, tc.json)
	}
}

func TestJSONValueToTreeInsertableValueInvalid(t *testing.T) {
	for _, arg := range []string{``, `8080 1`, `8080, "a": 1`, `8080}`, `foo`} {
		_, err := jsonValueToTreeInsertableValue(arg)
		assert.Error(t, err, arg)
	}
}

func TestNewKeyGroup(t *testing.T) {
	const (
		hckmsKey     = "tr-west-1:12345678-1234-1234-1234-123456789abc"
		ageRecipient = "age1lzd99uklcjnc0e7d860axevet2cz99ce9pq6tzuzd05l5nr28ams36nvun"
	)
	for _, tt := range []struct {
		name    string
		flags   map[string][]string
		want    []string
		wantErr bool
	}{
		{name: "no keys"},
		{name: "hckms", flags: map[string][]string{"hckms": {hckmsKey}}, want: []string{hckmsKey}},
		{
			name:  "hckms with another key",
			flags: map[string][]string{"hckms": {hckmsKey}, "age": {ageRecipient}},
			want:  []string{hckmsKey, ageRecipient},
		},
		{
			name: "one key of every type",
			flags: map[string][]string{
				"pgp":              {"FBC7B9E2A4F9289AC0C1D4843D16CEE4A27381B4"},
				"kms":              {"arn:aws:kms:us-east-1:656532927350:key/920aff2e-c5f1-4040-943a-047fa387b27e"},
				"gcp-kms":          {"projects/p/locations/global/keyRings/r/cryptoKeys/k"},
				"hckms":            {hckmsKey},
				"hc-vault-transit": {"https://vault.example.org:8200/v1/transit/keys/dev"},
				"azure-kv":         {"https://example.vault.azure.net/keys/k/version"},
				"age":              {ageRecipient},
			},
			want: []string{
				"FBC7B9E2A4F9289AC0C1D4843D16CEE4A27381B4",
				"arn:aws:kms:us-east-1:656532927350:key/920aff2e-c5f1-4040-943a-047fa387b27e",
				"projects/p/locations/global/keyRings/r/cryptoKeys/k",
				hckmsKey,
				"https://vault.example.org:8200/v1/transit/keys/dev",
				"https://example.vault.azure.net/keys/k/version",
				ageRecipient,
			},
		},
		{name: "invalid hckms", flags: map[string][]string{"age": {ageRecipient}, "hckms": {"invalid"}}, wantErr: true},
		{name: "invalid hc-vault-transit", flags: map[string][]string{"age": {ageRecipient}, "hc-vault-transit": {"invalid"}}, wantErr: true},
		{name: "invalid azure-kv", flags: map[string][]string{"age": {ageRecipient}, "azure-kv": {"invalid"}}, wantErr: true},
		{name: "invalid age", flags: map[string][]string{"age": {ageRecipient, "invalid"}}, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			flags := flag.NewFlagSet("add", flag.ContinueOnError)
			for name, values := range tt.flags {
				value := cli.StringSlice(values)
				flags.Var(&value, name, "")
			}
			group, err := newKeyGroup(cli.NewContext(nil, flags, nil))
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, group)
				return
			}
			assert.NoError(t, err)
			var got []string
			for _, key := range group {
				got = append(got, key.ToString())
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

package main

import (
	"testing"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/config"
	"github.com/getsops/sops/v3/stores/ini"
	"github.com/getsops/sops/v3/stores/json"
	"github.com/getsops/sops/v3/stores/yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractIniSection(t *testing.T) {
	store := ini.NewStore(&config.INIStoreConfig{})
	branches, err := store.LoadPlainFile([]byte("[first]\na = 1\n\n[second]\n; comment\nb = 2\nc = x = y\n"))
	require.NoError(t, err)
	tree := &sops.Tree{Branches: branches}

	out, err := extract(tree, []interface{}{"second"}, store)
	require.NoError(t, err)
	assert.Equal(t, "; comment\nb = 2\nc = x = y\n", string(out))

	out, err = extract(tree, []interface{}{"second", "b"}, store)
	require.NoError(t, err)
	assert.Equal(t, "2", string(out))
}

func TestExtractFromMultiDocumentFile(t *testing.T) {
	yamlStore := yaml.NewStore(&config.YAMLStoreConfig{})
	jsonStore := json.NewStore(&config.JSONStoreConfig{Indent: -1})
	in := []byte("a:\n    b:\n        c: 1\n    list:\n        - 2\n    str: three\n---\nother: secret\n")

	for _, tt := range []struct {
		name        string
		path        []interface{}
		outputStore sops.Store
		expected    string
	}{
		{"mapping", []interface{}{"a", "b"}, yamlStore, "c: 1\n"},
		{"mapping as JSON", []interface{}{"a", "b"}, jsonStore, "{\n\t\"c\": 1\n}\n"},
		{"list", []interface{}{"a", "list"}, yamlStore, "- 2\n"},
		{"string", []interface{}{"a", "str"}, yamlStore, "three"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			branches, err := yamlStore.LoadPlainFile(in)
			require.NoError(t, err)
			require.Len(t, branches, 2)
			out, err := extract(&sops.Tree{Branches: branches}, tt.path, tt.outputStore)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, string(out))
		})
	}
}

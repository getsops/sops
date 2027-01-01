package main

import (
	"testing"

	"github.com/getsops/sops/v3"
	"github.com/stretchr/testify/assert"
)

func TestParseTreePath(t *testing.T) {
	path, err := parseTreePath(`["a"][0]['b'][12]`)
	assert.NoError(t, err)
	assert.Equal(t, []interface{}{"a", 0, "b", 12}, path)

	path, err = parseTreePath(`/a~1b/0/m~0n/-`)
	assert.NoError(t, err)
	assert.Equal(t, []interface{}{
		sops.PointerToken{Key: "a/b"},
		sops.PointerToken{Key: "0", Index: 0, HasIndex: true},
		sops.PointerToken{Key: "m~n"},
		sops.PointerToken{Key: "-", IsAppend: true},
	}, path)
}

func TestParseTreePathInvalid(t *testing.T) {
	// These used to make sops panic instead of reporting an error.
	for _, arg := range []string{`[]`, `["]`, `[']`, `["a"][-1]`, `[-1]`, `["a"][]`, `/~2`, `/~`} {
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

func TestExtractSetArgumentsJSONPointer(t *testing.T) {
	path, val, err := extractSetArguments(`/key3/sub0 true`)
	assert.NoError(t, err)
	assert.Equal(t, []interface{}{
		sops.PointerToken{Key: "key3"},
		sops.PointerToken{Key: "sub0"},
	}, path)
	assert.Equal(t, true, val)

	path, val, err = extractSetArguments(`/a~1b/0 "hello world"`)
	assert.NoError(t, err)
	assert.Equal(t, []interface{}{
		sops.PointerToken{Key: "a/b"},
		sops.PointerToken{Key: "0", Index: 0, HasIndex: true},
	}, path)
	assert.Equal(t, "hello world", val)

	path, val, err = extractSetArguments(`/items/- {"k": 1}`)
	assert.NoError(t, err)
	assert.Equal(t, []interface{}{
		sops.PointerToken{Key: "items"},
		sops.PointerToken{Key: "-", IsAppend: true},
	}, path)
	assert.Equal(t, sops.TreeBranch{sops.TreeItem{Key: "k", Value: 1}}, val)

	for _, invalid := range []string{`/key3/sub0`, `/key3/sub0 notjson`, `/~2 true`} {
		_, _, err := extractSetArguments(invalid)
		assert.Error(t, err, invalid)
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
		{`{}`, sops.TreeBranch(nil)},
		{`["a", 123456789012, {"b": ["c"]}]`, []interface{}{
			"a", 123456789012, sops.TreeBranch{sops.TreeItem{Key: "b", Value: []interface{}{"c"}}},
		}},
		{`[]`, []interface{}(nil)},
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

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

func TestParseTreePathBrackets(t *testing.T) {
	for _, tc := range []struct {
		arg      string
		expected []interface{}
	}{
		{`["a[0]"]`, []interface{}{"a[0]"}},
		{`['a[0]']`, []interface{}{"a[0]"}},
		{`["x"]["[y]"][1]`, []interface{}{"x", "[y]", 1}},
		{`["a["]["b"]`, []interface{}{"a[", "b"}},
		{`["a]"]`, []interface{}{"a]"}},
		{`['a"b']`, []interface{}{`a"b`}},
		{`["a"b"]`, []interface{}{`a"b`}},
		{`["a"]b"][0]`, []interface{}{`a"]b`, 0}},
		{`[""]`, []interface{}{""}},
	} {
		path, err := parseTreePath(tc.arg)
		assert.NoError(t, err, tc.arg)
		assert.Equal(t, tc.expected, path, tc.arg)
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

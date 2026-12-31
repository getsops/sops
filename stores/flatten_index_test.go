package stores

import (
	"testing"

	"github.com/getsops/sops/v3"
	"github.com/stretchr/testify/require"
)

func TestUnflattenRejectsInvalidListIndices(t *testing.T) {
	cases := []struct {
		name string
		key  string
	}{
		{"non-numeric", "items__list_abc"},
		{"empty", "items__list_"},
		{"leading zero", "items__list_00"},
		{"explicit plus", "items__list_+0"},
		{"negative", "items__list_-1"},
		{"overflow", "items__list_99999999999999999999999999"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			branch := sops.TreeBranch{{Key: tc.key, Value: "v"}}
			_, err := unflattenTreeBranch(branch)
			require.Error(t, err, "expected error for invalid list index key %q", tc.key)
		})
	}
}

func TestUnflattenAcceptsCanonicalListIndices(t *testing.T) {
	branch := sops.TreeBranch{
		{Key: "items__list_0", Value: "a"},
		{Key: "items__list_1", Value: "b"},
	}
	got, err := unflattenTreeBranch(branch)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, "items", got[0].Key)
	require.Equal(t, []interface{}{"a", "b"}, got[0].Value)
}

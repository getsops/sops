package dotenv

import (
	"testing"

	"github.com/getsops/sops/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEmitPlainFileEmptyAndCRKeyAndMultilineComment(t *testing.T) {
	store := &Store{}

	t.Run("empty branches does not panic", func(t *testing.T) {
		out, err := store.EmitPlainFile(nil)
		require.NoError(t, err)
		assert.Empty(t, out)
	})

	t.Run("key containing CR is rejected", func(t *testing.T) {
		_, err := store.EmitPlainFile(sops.TreeBranches{{
			{Key: "FOO\rBAR", Value: "val"},
		}})
		require.Error(t, err)
	})

	t.Run("comment containing newline is rejected", func(t *testing.T) {
		_, err := store.EmitPlainFile(sops.TreeBranches{{
			{Key: sops.Comment{Value: "ok\nINJECTED=1"}, Value: nil},
		}})
		require.Error(t, err)
	})

	t.Run("comment containing CR is rejected", func(t *testing.T) {
		_, err := store.EmitPlainFile(sops.TreeBranches{{
			{Key: sops.Comment{Value: "ok\rINJECTED=1"}, Value: nil},
		}})
		require.Error(t, err)
	})
}

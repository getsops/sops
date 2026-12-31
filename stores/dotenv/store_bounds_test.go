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

	for _, tc := range []struct {
		name    string
		comment string
	}{
		{"comment containing LF is split and prefixed", "ok\nINJECTED=1"},
		{"comment containing CR is split and prefixed", "ok\rINJECTED=1"},
		{"comment containing CRLF is split and prefixed", "ok\r\nINJECTED=1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := store.EmitPlainFile(sops.TreeBranches{{
				{Key: sops.Comment{Value: tc.comment}, Value: nil},
			}})
			require.NoError(t, err)
			assert.Equal(t, "#ok\n#INJECTED=1\n", string(out))

			parsed, err := store.LoadPlainFile(out)
			require.NoError(t, err)
			assert.Equal(t, sops.TreeBranches{{
				{Key: sops.Comment{Value: "ok"}, Value: nil},
				{Key: sops.Comment{Value: "INJECTED=1"}, Value: nil},
			}}, parsed)
		})
	}
}

package main

import (
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/aes"
	"github.com/getsops/sops/v3/cmd/sops/common"
	"github.com/getsops/sops/v3/config"
	"github.com/getsops/sops/v3/stores/yaml"
)

func TestUnset(t *testing.T) {
	isolateAgeEnvironment(t)
	key := newTestAgeKey(t)
	store := yaml.NewStore(&config.YAMLStoreConfig{})
	for _, tt := range []struct {
		name            string
		content         string
		config          common.EncryptConfig
		path            []interface{}
		keys            []interface{}
		foundRegexes    []string
		notFoundRegexes []string
		unsetErr        string
	}{
		{
			name:    "key not found",
			content: "x: y",
			config: common.EncryptConfig{
				KeyGroups:         []sops.KeyGroup{{key}},
				UnencryptedSuffix: sops.DefaultUnencryptedSuffix,
			},
			path:     []interface{}{"z"},
			unsetErr: "Key not found: z",
		},
		{
			name:    "simple slice",
			content: "foo:\n  # comment\n- x",
			config: common.EncryptConfig{
				KeyGroups:         []sops.KeyGroup{{key}},
				UnencryptedSuffix: sops.DefaultUnencryptedSuffix,
			},
			path: []interface{}{"foo", 0},
			keys: []interface{}{"foo"},
			foundRegexes: []string{
				"\n *- ENC\\[[^]]+,type:comment",
			},
			notFoundRegexes: []string{
				"\n    - [^E]",
			},
		},
		{
			name:    "simple map",
			content: "# comment\nx: y",
			config: common.EncryptConfig{
				KeyGroups:         []sops.KeyGroup{{key}},
				UnencryptedSuffix: sops.DefaultUnencryptedSuffix,
			},
			path: []interface{}{"x"},
			keys: []interface{}{sops.Comment{Value: " comment"}},
		},
		{
			name:    "unencrypted_comment_regex in branch",
			content: "foo: bar\n# sops:plain\nx: y\nbaz: bam",
			config: common.EncryptConfig{
				KeyGroups:               []sops.KeyGroup{{key}},
				UnencryptedCommentRegex: "sops:plain",
			},
			path: []interface{}{"x"},
			keys: []interface{}{"foo", "baz"},
			foundRegexes: []string{
				"^foo: ENC\\[",
				"\nbaz: ENC\\[",
			},
		},
		{
			name:    "encrypted_comment_regex in branch",
			content: "foo: bar\n# sops:secret\nx: y\nbaz: bam",
			config: common.EncryptConfig{
				KeyGroups:             []sops.KeyGroup{{key}},
				EncryptedCommentRegex: "sops:secret",
			},
			path: []interface{}{"x"},
			keys: []interface{}{"foo", "baz"},
			foundRegexes: []string{
				"^foo: bar\n",
				"\nbaz: bam\n",
			},
		},
		{
			name:    "unencrypted_comment_regex in slice",
			content: "foo:\n- bar\n  # sops:plain\n- x\n- bam",
			config: common.EncryptConfig{
				KeyGroups:               []sops.KeyGroup{{key}},
				UnencryptedCommentRegex: "sops:plain",
			},
			path: []interface{}{"foo", 1},
			keys: []interface{}{"foo"},
			notFoundRegexes: []string{
				"\n    - [^E]",
			},
		},
		{
			name:    "encrypted_comment_regex in slice",
			content: "foo:\n- bar\n  # sops:secret\n- x\n- bam",
			config: common.EncryptConfig{
				KeyGroups:             []sops.KeyGroup{{key}},
				EncryptedCommentRegex: "sops:secret",
			},
			path: []interface{}{"foo", 1},
			keys: []interface{}{"foo"},
			notFoundRegexes: []string{
				"\n    - ENC",
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := encryptTestFileWithConfig(t, tt.content, tt.config)
			result, err := unset(unsetOpts{
				Cipher:                    aes.NewCipher(),
				InputStore:                store,
				OutputStore:               store,
				InputPath:                 path,
				IgnoreMAC:                 false,
				TreePath:                  tt.path,
				KeyServices:               testKeyServices(),
				DecryptionOrder:           []string{"age"},
				AcceptUnencryptedComments: false,
			})
			if tt.unsetErr != "" {
				require.Error(t, err)
				assert.ErrorContains(t, err, tt.unsetErr)
				return
			}
			require.NoError(t, err)

			for _, regex := range tt.foundRegexes {
				matched, _ := regexp.Match(regex, result)
				if !matched {
					t.Errorf("Regex %q does not match output: %q", regex, string(result))
				}
			}
			for _, regex := range tt.notFoundRegexes {
				matched, _ := regexp.Match(regex, result)
				if matched {
					t.Errorf("Regex %q does match output: %q", regex, string(result))
				}
			}

			os.WriteFile(path, result, 0600)
			tree, err := decryptTree(decryptOpts{
				Cipher:                    aes.NewCipher(),
				InputStore:                store,
				OutputStore:               store,
				InputPath:                 path,
				ReadFromStdin:             false,
				IgnoreMAC:                 false,
				KeyServices:               testKeyServices(),
				DecryptionOrder:           []string{"age"},
				AcceptUnencryptedComments: false,
			})
			require.NoError(t, err)
			assert.Equal(t, 1, len(tree.Branches))
			assert.Equal(t, len(tt.keys), len(tree.Branches[0]))
			for i, key := range tt.keys {
				assert.Equal(t, key, tree.Branches[0][i].Key)
			}
		})
	}
}

package sops_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/aes"
)

// TestMACWithCommentInSequence is a regression test for getsops/sops#2243.
//
// A comment inside a sequence is a Comment node in the plaintext tree, but
// Encrypt turns it into an ordinary (non-Comment) encrypted string whose
// metadata records that it is a comment; Decrypt restores it to a Comment.
// Encrypt excludes the comment from the MAC, so Decrypt must exclude it too,
// which requires inspecting the decrypted result's type, not the input's.
// Before the fix the MACs disagreed and decryption of any file with a comment
// inside a sequence failed with "MAC mismatch".
func TestMACWithCommentInSequence(t *testing.T) {
	branches := sops.TreeBranches{
		sops.TreeBranch{
			sops.TreeItem{
				Key: "list",
				Value: []interface{}{
					sops.Comment{Value: "commented"},
					"real",
				},
			},
		},
	}
	tree := sops.Tree{Branches: branches, Metadata: sops.Metadata{}}
	cipher := aes.NewCipher()
	key := bytes.Repeat([]byte{'k'}, 32)

	// Encrypt computes the MAC and mutates the tree in place.
	encMAC, err := tree.Encrypt(key, cipher)
	assert.NoError(t, err)

	// The sequence comment is now an encrypted string, not a Comment node.
	seq := tree.Branches[0][0].Value.([]interface{})
	_, stillComment := seq[0].(sops.Comment)
	assert.False(t, stillComment)
	assert.IsType(t, "", seq[0])

	// Decrypting the same tree must reproduce the MAC Encrypt computed...
	decMAC, err := tree.Decrypt(key, cipher)
	assert.NoError(t, err)
	assert.Equal(t, encMAC, decMAC)

	// ...and restore the sequence element to a Comment with its content.
	seq = tree.Branches[0][0].Value.([]interface{})
	comment, ok := seq[0].(sops.Comment)
	assert.True(t, ok)
	assert.Equal(t, "commented", comment.Value)
}

// TestInlineCommentRoundTrip checks that encrypting and decrypting a comment
// keeps the information that it is on the same line as a value.
func TestInlineCommentRoundTrip(t *testing.T) {
	branches := func() sops.TreeBranches {
		return sops.TreeBranches{
			sops.TreeBranch{
				sops.TreeItem{Key: sops.Comment{Value: " above"}, Value: nil},
				sops.TreeItem{Key: sops.Comment{Value: " inline", Inline: true}, Value: nil},
				sops.TreeItem{Key: "foo", Value: "bar"},
				sops.TreeItem{Key: "map", Value: sops.TreeBranch{
					sops.TreeItem{Key: sops.Comment{Value: " nested", Inline: true}, Value: nil},
					sops.TreeItem{Key: "baz", Value: "bam"},
				}},
			},
		}
	}
	tree := sops.Tree{Branches: branches(), Metadata: sops.Metadata{}}
	cipher := aes.NewCipher()
	key := bytes.Repeat([]byte{'k'}, 32)

	_, err := tree.Encrypt(key, cipher)
	assert.NoError(t, err)
	_, err = tree.Decrypt(key, cipher)
	assert.NoError(t, err)
	assert.Equal(t, branches(), tree.Branches)
}

// TestEmptyCommentInSequence checks that a comment without text in a sequence
// stays a comment, and does not become an empty string, which would be an
// additional item in the sequence.
func TestEmptyCommentInSequence(t *testing.T) {
	list := func() []interface{} {
		return []interface{}{
			sops.Comment{Value: " encrypt this"},
			sops.Comment{Value: ""},
			sops.Comment{Value: " another line"},
			"foo",
			"",
			sops.Comment{Value: ""},
		}
	}
	for _, metadata := range []sops.Metadata{
		{},
		{EncryptedCommentRegex: "encrypt this"},
	} {
		tree := sops.Tree{
			Branches: sops.TreeBranches{{{Key: "list", Value: list()}}},
			Metadata: metadata,
		}
		cipher := aes.NewCipher()
		key := bytes.Repeat([]byte{'k'}, 32)

		encMAC, err := tree.Encrypt(key, cipher)
		assert.NoError(t, err)
		// The comment has to be encrypted like other comments in sequences. If it stayed a YAML comment,
		// it could end up in another place when the encrypted file is loaded.
		assert.Regexp(t, `^ENC\[.*,type:comment\]$`, tree.Branches[0][0].Value.([]interface{})[1])

		decMAC, err := tree.Decrypt(key, cipher)
		assert.NoError(t, err)
		assert.Equal(t, encMAC, decMAC)
		assert.Equal(t, list(), tree.Branches[0][0].Value)
	}
}

// TestUnencryptedCommentInSequence checks that comments in a sequence that are not encrypted
// stay as they are. Empty comments in maps are never encrypted, and can be part of a sequence
// when the file is loaded again, so they have to be accepted in any case.
func TestUnencryptedCommentInSequence(t *testing.T) {
	key := bytes.Repeat([]byte{'k'}, 32)
	for comment, acceptUnencrypted := range map[string]bool{"": false, " ": true} {
		list := func() []interface{} {
			return []interface{}{sops.Comment{Value: comment}}
		}
		tree := sops.Tree{Branches: sops.TreeBranches{{{Key: "list", Value: list()}}}}
		options := &sops.DecryptOptions{AcceptUnencryptedComments: acceptUnencrypted}
		_, err := tree.DecryptWithOptions(key, aes.NewCipher(), options)
		assert.NoError(t, err)
		assert.Equal(t, list(), tree.Branches[0][0].Value)
	}
}

package dotenv

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/logging"
	"github.com/stretchr/testify/assert"
)

var PLAIN = []byte(strings.TrimLeft(`
VAR1=val1
VAR2=val2
#comment
VAR3_unencrypted=val3
VAR4=val4\nval4
`, "\n"))

var BRANCH = sops.TreeBranch{
	sops.TreeItem{
		Key:   "VAR1",
		Value: "val1",
	},
	sops.TreeItem{
		Key:   "VAR2",
		Value: "val2",
	},
	sops.TreeItem{
		Key:   sops.Comment{Value: "comment"},
		Value: nil,
	},
	sops.TreeItem{
		Key:   "VAR3_unencrypted",
		Value: "val3",
	},
	sops.TreeItem{
		Key:   "VAR4",
		Value: "val4\nval4",
	},
}

func TestLoadPlainFile(t *testing.T) {
	branches, err := (&Store{}).LoadPlainFile(PLAIN)
	assert.Nil(t, err)
	assert.Equal(t, BRANCH, branches[0])
}

func TestLoadPlainFileCRLF(t *testing.T) {
	in := []byte("VAR1=val1\r\nVAR2=val2\r\n#comment\r\n")
	branches, err := (&Store{}).LoadPlainFile(in)
	assert.NoError(t, err)
	expected := sops.TreeBranch{
		sops.TreeItem{Key: "VAR1", Value: "val1"},
		sops.TreeItem{Key: "VAR2", Value: "val2"},
		sops.TreeItem{Key: sops.Comment{Value: "comment"}, Value: nil},
	}
	assert.Equal(t, expected, branches[0])
}

func TestLoadEncryptedFileNoMetadata(t *testing.T) {
	branches, err := (&Store{}).LoadEncryptedFile(PLAIN)
	assert.Equal(t, err, sops.MetadataNotFound)
	assert.Equal(t, branches, sops.Tree{})
}

func TestEmitPlainFile(t *testing.T) {
	branches := sops.TreeBranches{
		BRANCH,
	}
	bytes, err := (&Store{}).EmitPlainFile(branches)
	assert.Nil(t, err)
	assert.Equal(t, PLAIN, bytes)
}

func TestEmitValueString(t *testing.T) {
	bytes, err := (&Store{}).EmitValue("hello")
	assert.Nil(t, err)
	assert.Equal(t, []byte("hello"), bytes)
}

func TestEmitValueSimple(t *testing.T) {
	for _, tc := range []struct {
		value    interface{}
		expected string
	}{
		{
			sops.TreeBranches{
				sops.TreeBranch{
					sops.TreeItem{
						Key:   "foo",
						Value: "bar",
					},
					sops.TreeItem{
						Key:   "baz",
						Value: "bam",
					},
				},
			},
			"foo=bar\nbaz=bam\n",
		},
		{
			sops.TreeBranch{
				sops.TreeItem{
					Key:   "foo",
					Value: "bar",
				},
			},
			"foo=bar\n",
		},
		{8080, "8080"},
		{1.5, "1.5"},
		{2.0, "2.0"},
		{true, "true"},
		{time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC), "2024-01-02T03:04:05Z"},
	} {
		bytes, err := (&Store{}).EmitValue(tc.value)
		assert.Nil(t, err)
		assert.Equal(t, tc.expected, string(bytes))
	}
}

func TestEmitValueNotSimple(t *testing.T) {
	for _, value := range []interface{}{
		[]interface{}{"a", "b"},
		nil,
	} {
		_, err := (&Store{}).EmitValue(value)
		assert.NotNil(t, err)
	}
}

func TestEmitEncryptedFileStability(t *testing.T) {
	// emit the same tree multiple times to ensure the output is stable
	// i.e. emitting the same tree always yields exactly the same output
	var previous []byte
	for i := 0; i < 10; i += 1 {
		bytes, err := (&Store{}).EmitEncryptedFile(sops.Tree{
			Branches: []sops.TreeBranch{{}},
		})
		assert.Nil(t, err)
		assert.NotEmpty(t, bytes)
		if previous != nil {
			assert.Equal(t, previous, bytes)
		}
		previous = bytes
	}
}

func TestHasSopsTopLevelKey(t *testing.T) {
	ok := (&Store{}).HasSopsTopLevelKey(sops.TreeBranch{
		sops.TreeItem{
			Key:   "sops",
			Value: "value",
		},
	})
	assert.Equal(t, ok, false)
	ok = (&Store{}).HasSopsTopLevelKey(sops.TreeBranch{
		sops.TreeItem{
			Key:   "sops_",
			Value: "value",
		},
	})
	assert.Equal(t, ok, true)
}

func TestEmitMultipleDocuments(t *testing.T) {
	var logs bytes.Buffer
	logger := logging.Loggers["STORES"]
	defer logger.SetOutput(logger.Out)
	logger.SetOutput(&logs)

	store := &Store{}
	branches := sops.TreeBranches{sops.TreeBranch{{Key: "a", Value: "1"}}}
	single, err := store.EmitPlainFile(branches)
	assert.NoError(t, err)
	assert.Empty(t, logs.String())

	branches = append(branches, sops.TreeBranch{{Key: "b", Value: "2"}})
	out, err := store.EmitPlainFile(branches)
	assert.NoError(t, err)
	assert.Equal(t, string(single), string(out))
	assert.Contains(t, logs.String(), "Only the first of the 2 documents is written")
}

func TestEmitInvalidKeys(t *testing.T) {
	store := &Store{}
	for _, key := range []string{"#a", "a=b", "=", "a\nb"} {
		_, err := store.EmitPlainFile(sops.TreeBranches{{{Key: key, Value: "value"}}})
		assert.ErrorContains(t, err, fmt.Sprintf("offending key %q", key))
	}
	// Unusual keys that can be read back are still accepted.
	for _, key := range []string{"", "a#b", " #a", "a b", "a:b"} {
		branches := sops.TreeBranches{{{Key: key, Value: "value"}}}
		out, err := store.EmitPlainFile(branches)
		assert.NoError(t, err)
		loaded, err := store.LoadPlainFile(out)
		assert.NoError(t, err)
		assert.Equal(t, branches, loaded)
	}
}

package ini

import (
	"strings"
	"testing"
	"time"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/age"
	"github.com/stretchr/testify/assert"
	"gopkg.in/ini.v1"
)

func TestDecodeIni(t *testing.T) {
	in := `
; last modified 1 April 2001 by John Doe
[owner]
name=John Doe
organization=Acme Widgets Inc.

[database]
; use IP address in case network name resolution is not working
server=192.0.2.62     
port=143
file="payroll.dat"
`
	expected := sops.TreeBranches{
		sops.TreeBranch{
			sops.TreeItem{
				Key:   "DEFAULT",
				Value: sops.TreeBranch(nil),
			},
			sops.TreeItem{
				Key: "owner",
				Value: sops.TreeBranch{
					sops.TreeItem{
						Key:   sops.Comment{Value: "last modified 1 April 2001 by John Doe"},
						Value: nil,
					},
					sops.TreeItem{
						Key:   "name",
						Value: "John Doe",
					},
					sops.TreeItem{
						Key:   "organization",
						Value: "Acme Widgets Inc.",
					},
				},
			},
			sops.TreeItem{
				Key: "database",
				Value: sops.TreeBranch{
					sops.TreeItem{
						Key:   "server",
						Value: "192.0.2.62",
					},
					sops.TreeItem{
						Key:   sops.Comment{Value: "use IP address in case network name resolution is not working"},
						Value: nil,
					},
					sops.TreeItem{
						Key:   "port",
						Value: "143",
					},
					sops.TreeItem{
						Key:   "file",
						Value: "payroll.dat",
					},
				},
			},
		},
	}
	branch, err := Store{}.treeBranchesFromIni([]byte(in))
	assert.Nil(t, err)
	assert.Equal(t, expected, branch)
}

func TestRepeatedKeysRoundTrip(t *testing.T) {
	input := []byte("[oslo_messaging_notifications]\ndriver = messagingv2\ndriver = log\ndriver = messagingv2\n")
	store := Store{}

	branches, err := store.treeBranchesFromIni(input)
	assert.NoError(t, err)

	section := branches[0][1].Value.(sops.TreeBranch)
	assert.Equal(t, sops.TreeBranch{
		{Key: "driver", Value: "messagingv2"},
		{Key: "driver", Value: "log"},
		{Key: "driver", Value: "messagingv2"},
	}, section)

	encoded, err := store.encodeTree(branches)
	assert.NoError(t, err)
	assert.Equal(t, input, encoded)
	assert.Equal(t, 3, strings.Count(string(encoded), "driver ="))

	decoded, err := store.treeBranchesFromIni(encoded)
	assert.NoError(t, err)
	assert.Equal(t, branches, decoded)
}

func TestRepeatedKeyCommentIsAddedOnce(t *testing.T) {
	input := []byte("[sec]\ndriver = a\n; note mid\ndriver = b\n")
	store := Store{}

	branches, err := store.treeBranchesFromIni(input)
	assert.NoError(t, err)

	section := branches[0][1].Value.(sops.TreeBranch)
	assert.Equal(t, sops.TreeBranch{
		{Key: "driver", Value: "a"},
		{Key: "driver", Value: "b"},
		{Key: sops.Comment{Value: "note mid"}, Value: nil},
	}, section)
	encoded, err := store.encodeTree(branches)
	assert.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(encoded), "note mid"))
}

func TestEmptyValuesRoundTrip(t *testing.T) {
	input := []byte("[app]\ndebug = \nname = x\ndriver = log\ndriver = \n")
	store := Store{}

	branches, err := store.treeBranchesFromIni(input)
	assert.NoError(t, err)

	section := branches[0][1].Value.(sops.TreeBranch)
	assert.Equal(t, sops.TreeBranch{
		{Key: "debug", Value: ""},
		{Key: "name", Value: "x"},
		{Key: "driver", Value: "log"},
		{Key: "driver", Value: ""},
	}, section)

	encoded, err := store.encodeTree(branches)
	assert.NoError(t, err)

	decoded, err := store.treeBranchesFromIni(encoded)
	assert.NoError(t, err)
	assert.Equal(t, branches, decoded)
}

// testMetadata has a key, since files without one cannot be loaded.
var testMetadata = sops.Metadata{
	KeyGroups: []sops.KeyGroup{{&age.MasterKey{Recipient: "recipient", EncryptedKey: "key"}}},
}

func TestTrailingCommentsRoundTrip(t *testing.T) {
	keys := sops.TreeBranch{{Key: "a", Value: "1"}}
	comment := sops.TreeItem{Key: sops.Comment{Value: "b = 2"}}
	end := sops.TreeItem{Key: sops.Comment{Value: "end"}}
	for input, branch := range map[string]sops.TreeBranch{
		"[s]\na = 1\n; b = 2\n; end\n": {{Key: "DEFAULT", Value: sops.TreeBranch(nil)}, {Key: "s", Value: keys}, comment, end},
		"a = 1\n; end\n":               {{Key: "DEFAULT", Value: keys}, end},
		"; end\n":                      {{Key: "DEFAULT", Value: sops.TreeBranch(nil)}, end},
	} {
		t.Run(input, func(t *testing.T) {
			store := new(Store)
			branches, err := store.LoadPlainFile([]byte(input))
			assert.NoError(t, err)
			assert.Equal(t, sops.TreeBranches{branch}, branches)

			encoded, err := store.EmitPlainFile(branches)
			assert.NoError(t, err)
			assert.Equal(t, input, string(encoded))

			// The metadata section follows the comments in an encrypted file.
			encrypted, err := store.EmitEncryptedFile(sops.Tree{Branches: branches, Metadata: testMetadata})
			assert.NoError(t, err)
			tree, err := store.LoadEncryptedFile(encrypted)
			assert.NoError(t, err)
			assert.Equal(t, sops.TreeBranches{branch}, tree.Branches)
		})
	}
}

func TestCommentsAboveSections(t *testing.T) {
	store := new(Store)
	above := sops.TreeItem{Key: sops.Comment{Value: "above"}}
	section := sops.TreeItem{Key: "s", Value: sops.TreeBranch{
		{Key: sops.Comment{Value: "inside"}},
		{Key: "a", Value: "1"},
	}}
	branches := sops.TreeBranches{{above, section}}

	plain, err := store.EmitPlainFile(branches)
	assert.NoError(t, err)
	assert.Equal(t, "; above\n; inside\n[s]\na = 1\n", string(plain))

	// The path of an encrypted comment is authenticated, so it must stay outside of the section.
	encrypted, err := store.EmitEncryptedFile(sops.Tree{Branches: branches, Metadata: testMetadata})
	assert.NoError(t, err)
	tree, err := store.LoadEncryptedFile(encrypted)
	assert.NoError(t, err)
	assert.Equal(t, sops.TreeBranches{{{Key: "DEFAULT", Value: sops.TreeBranch(nil)}, section, above}}, tree.Branches)
}

func TestMultiLineCommentsOnWindows(t *testing.T) {
	lineBreak := ini.LineBreak
	ini.LineBreak = "\r\n"
	t.Cleanup(func() { ini.LineBreak = lineBreak })

	store := new(Store)
	branches, err := store.LoadPlainFile([]byte("; one\n;\n; two\n[s]\n"))
	assert.NoError(t, err)
	assert.Equal(t, sops.TreeBranch{
		{Key: sops.Comment{Value: "one"}},
		{Key: sops.Comment{Value: ""}},
		{Key: sops.Comment{Value: "two"}},
	}, branches[0][1].Value)

	encoded, err := store.EmitPlainFile(branches)
	assert.NoError(t, err)
	assert.Equal(t, "; one\r\n; \r\n; two\r\n[s]\r\n", string(encoded))
}

func TestEncodeSimpleIni(t *testing.T) {
	branches := sops.TreeBranches{
		sops.TreeBranch{
			sops.TreeItem{
				Key: "DEFAULT",
				Value: sops.TreeBranch{
					sops.TreeItem{
						Key:   "foo",
						Value: "bar",
					},
					sops.TreeItem{
						Key:   "baz",
						Value: "3.0",
					},
					sops.TreeItem{
						Key:   "qux",
						Value: "false",
					},
				},
			},
		},
	}
	out, err := Store{}.encodeTree(branches)
	assert.Nil(t, err)
	expected, _ := Store{}.treeBranchesFromIni(out)
	assert.Equal(t, expected, branches)
}

func TestEncodeIniWithEscaping(t *testing.T) {
	branches := sops.TreeBranches{
		sops.TreeBranch{
			sops.TreeItem{
				Key: "DEFAULT",
				Value: sops.TreeBranch{
					sops.TreeItem{
						Key:   "foo\\bar",
						Value: "value",
					},
					sops.TreeItem{
						Key:   "a_key_with\"quotes\"",
						Value: "4.0",
					},
					sops.TreeItem{
						Key:   "baz\\\\foo",
						Value: "2.0",
					},
				},
			},
		},
	}
	out, err := Store{}.encodeTree(branches)
	assert.Nil(t, err)
	expected, _ := Store{}.treeBranchesFromIni(out)
	assert.Equal(t, expected, branches)
}

func TestEncodeIniWithDuplicateSections(t *testing.T) {
	branches := sops.TreeBranches{
		sops.TreeBranch{
			sops.TreeItem{
				Key:   "DEFAULT",
				Value: interface{}(sops.TreeBranch(nil)),
			},
			sops.TreeItem{
				Key: "foo",
				Value: sops.TreeBranch{
					sops.TreeItem{
						Key:   "foo",
						Value: "bar",
					},
					sops.TreeItem{
						Key:   "baz",
						Value: "3.0",
					},
					sops.TreeItem{
						Key:   "qux",
						Value: "false",
					},
				},
			},
			sops.TreeItem{
				Key: "foo",
				Value: sops.TreeBranch{
					sops.TreeItem{
						Key:   "foo",
						Value: "bar",
					},
					sops.TreeItem{
						Key:   "baz",
						Value: "3.0",
					},
					sops.TreeItem{
						Key:   "qux",
						Value: "false",
					},
				},
			},
		},
	}
	out, err := Store{}.encodeTree(branches)
	assert.Nil(t, err)
	expected, _ := Store{}.treeBranchesFromIni(out)
	assert.Equal(t, expected, branches)
}

func TestUnmarshalMetadataFromNonSOPSFile(t *testing.T) {
	data := []byte(`hello=2`)
	store := Store{}
	_, err := store.LoadEncryptedFile(data)
	assert.Equal(t, sops.MetadataNotFound, err)
}

// https://github.com/getsops/sops/issues/766
func TestEmitPlainFileWithEmptyCommentLines(t *testing.T) {
	in := `;;;;;;;;;;;;;;;;;
; block comment ;
; ;;;;;;;;;;;;;;;;
;a
; a
;  a
[foo]
;
; key comment
foo = 1
bar = 2
`
	store := Store{}
	branches, err := store.LoadPlainFile([]byte(in))
	assert.Nil(t, err)

	out, err := store.EmitPlainFile(branches)
	assert.Nil(t, err)
	// The library writes "; " for the lines that were empty.
	assert.Equal(t, "; ;;;;;;;;;;;;;;;;\n; block comment ;\n; ;;;;;;;;;;;;;;;;\n; a\n; a\n; a\n[foo]\n; \n; key comment\nfoo = 1\nbar = 2\n", string(out))

	// Reading and writing the output again only changes it slightly
	again, err := store.LoadPlainFile(out)
	assert.Nil(t, err)
	outAgain, err := store.EmitPlainFile(again)
	assert.Nil(t, err)
	// Here one more comment symbol is removed. Fixing this would require breaking support for already
	// encrypted INI file comments, therefore we have to live with it I guess... :(
	assert.Equal(t, string(out), string(outAgain))
}

func TestEmitVariousTypes(t *testing.T) {
	s := Store{}

	for _, tc := range []struct {
		input          interface{}
		expectedOutput string
	}{
		{
			sops.TreeBranches{
				sops.TreeBranch{
					sops.TreeItem{
						Key: "foo",
						Value: sops.TreeBranch{
							sops.TreeItem{
								Key:   "bar",
								Value: "baz",
							},
							sops.TreeItem{
								Key:   "int",
								Value: 123,
							},
							sops.TreeItem{
								Key:   "float",
								Value: 12.34,
							},
							sops.TreeItem{
								Key:   "bool",
								Value: true,
							},
						},
					},
				},
			},
			`[foo]
bar   = baz
int   = 123
float = 12.34
bool  = true
`,
		},
		{
			sops.TreeBranch{
				sops.TreeItem{
					Key: "foo",
					Value: sops.TreeBranch{
						sops.TreeItem{
							Key:   "bar",
							Value: "baz",
						},
					},
				},
			},
			"[foo]\nbar = baz\n",
		},
		{"baz", "baz"},
		{123, "123"},
		{1.0, "1.0"},
		{1.23, "1.23"},
		{1e99, "1E+99"},
		{true, "true"},
		{false, "false"},
		{time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC), "2024-01-02T03:04:05Z"},
	} {
		out, err := s.EmitValue(tc.input)
		assert.Nil(t, err)
		assert.Equal(t, tc.expectedOutput, string(out))
	}

	for _, tc := range []struct {
		input         interface{}
		expectedError string
	}{
		{nil, "the INI store does not support nil/null values"},
		{make([]interface{}, 0), "the INI store only supports emitting simple values, got []interface {}"},
	} {
		out, err := s.EmitValue(tc.input)
		assert.Nil(t, out)
		assert.NotNil(t, err)
		assert.Equal(t, tc.expectedError, err.Error())
	}
}

func TestEmitComplexValues(t *testing.T) {
	store := &Store{}
	for _, value := range []interface{}{
		sops.TreeBranch{{Key: "nested", Value: "value"}},
		[]interface{}{"a", "b"},
	} {
		_, err := store.EmitPlainFile(sops.TreeBranches{{{
			Key:   "section",
			Value: sops.TreeBranch{{Key: "key", Value: value}},
		}}})
		assert.ErrorContains(t, err, "cannot use complex value in INI file; offending key key")
	}
}

func TestEmitNonStringSectionKey(t *testing.T) {
	store := &Store{}
	_, err := store.EmitPlainFile(sops.TreeBranches{{{
		Key:   123,
		Value: sops.TreeBranch{{Key: "key", Value: "value"}},
	}}})
	assert.ErrorContains(t, err, "cannot use non-string section names in INI files")
}

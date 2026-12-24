package ini

import (
	"strings"
	"testing"

	"github.com/getsops/sops/v3"
	"github.com/stretchr/testify/assert"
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

	encoded, err := store.iniFromTreeBranches(branches)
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
	encoded, err := store.iniFromTreeBranches(branches)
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

	encoded, err := store.iniFromTreeBranches(branches)
	assert.NoError(t, err)

	decoded, err := store.treeBranchesFromIni(encoded)
	assert.NoError(t, err)
	assert.Equal(t, branches, decoded)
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
	out, err := Store{}.iniFromTreeBranches(branches)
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
	out, err := Store{}.iniFromTreeBranches(branches)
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
	out, err := Store{}.iniFromTreeBranches(branches)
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

func TestEmitPlainFileNull(t *testing.T) {
	branches := sops.TreeBranches{
		sops.TreeBranch{
			sops.TreeItem{
				Key: "foo",
				Value: sops.TreeBranch{
					sops.TreeItem{Key: "bar", Value: nil},
					sops.TreeItem{Key: "baz", Value: "hello"},
				},
			},
		},
	}
	out, err := (&Store{}).EmitPlainFile(branches)
	assert.Nil(t, err)

	branches, err = (&Store{}).LoadPlainFile(out)
	assert.Nil(t, err)
	section := branches[0][len(branches[0])-1]
	assert.Equal(t, "foo", section.Key)
	assert.Equal(t, sops.TreeBranch{
		sops.TreeItem{Key: "bar", Value: ""},
		sops.TreeItem{Key: "baz", Value: "hello"},
	}, section.Value)
}

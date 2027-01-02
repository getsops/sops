package yaml

import (
	"bytes"
	"testing"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/aes"
	"github.com/getsops/sops/v3/config"
	"github.com/stretchr/testify/assert"
)

func ptr[T any](v T) *T { return &v }

func TestParseEmit(t *testing.T) {
	tests := []struct {
		name              string
		input             string
		config            *config.YAMLStoreConfig
		expectedError     *string
		expectedBranches  *sops.TreeBranches
		expectedOutput    *string
		expectedEmitError *string
	}{
		{
			name: "simple test 1",
			input: `---
# comment 0
key1: value
key1_a: value
# ^ comment 1
---
key2: value2`,
			expectedBranches: &sops.TreeBranches{
				sops.TreeBranch{
					sops.TreeItem{
						Key:   sops.Comment{Value: " comment 0"},
						Value: nil,
					},
					sops.TreeItem{
						Key:   "key1",
						Value: "value",
					},
					sops.TreeItem{
						Key:   "key1_a",
						Value: "value",
					},
					sops.TreeItem{
						Key:   sops.Comment{Value: " ^ comment 1"},
						Value: nil,
					},
				},
				sops.TreeBranch{
					sops.TreeItem{
						Key:   "key2",
						Value: "value2",
					},
				},
			},
			expectedOutput: ptr(`# comment 0
key1: value
key1_a: value
# ^ comment 1
---
key2: value2
`),
		},
		{
			name: "simple with aliases",
			input: `---
key1: &foo
  - foo
key2: *foo
key3: &bar
  foo: bar
  baz: bam
key4: *bar
`,
			expectedBranches: &sops.TreeBranches{
				sops.TreeBranch{
					sops.TreeItem{
						Key: "key1",
						Value: []interface{}{
							"foo",
						},
					},
					sops.TreeItem{
						Key: "key2",
						Value: []interface{}{
							"foo",
						},
					},
					sops.TreeItem{
						Key: "key3",
						Value: sops.TreeBranch{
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
					sops.TreeItem{
						Key: "key4",
						Value: sops.TreeBranch{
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
				},
			},
			expectedOutput: ptr(`key1:
    - foo
key2:
    - foo
key3:
    foo: bar
    baz: bam
key4:
    foo: bar
    baz: bam
`),
		},
		{
			name: "comment 1",
			input: `# test
a:
    b: null
    # foo
`,
		},
		{
			name: "comment 2",
			input: `a:
    # foo
    b: null
`,
		},
		{
			name: "comment 3",
			input: `## Configuration for prometheus-node-exporter subchart
##
prometheus-node-exporter:
  podLabels:
    ## Add the 'node-exporter' label to be used by serviceMonitor to match standard common usage in rules and grafana dashboards
    ##

    jobLabel: node-exporter
  extraArgs:
    - --collector.filesystem.ignored-mount-points=^/(dev|proc|sys|var/lib/docker/.+)($|/)
    - --collector.filesystem.ignored-fs-types=^(autofs|binfmt_misc|cgroup|configfs|debugfs|devpts|devtmpfs|fusectl|hugetlbfs|mqueue|overlay|proc|procfs|pstore|rpc_pipefs|securityfs|sysfs|tracefs)$
`,
			expectedOutput: ptr(`## Configuration for prometheus-node-exporter subchart
##
prometheus-node-exporter:
    podLabels:
        ## Add the 'node-exporter' label to be used by serviceMonitor to match standard common usage in rules and grafana dashboards
        ##
        jobLabel: node-exporter
    extraArgs:
        - --collector.filesystem.ignored-mount-points=^/(dev|proc|sys|var/lib/docker/.+)($|/)
        - --collector.filesystem.ignored-fs-types=^(autofs|binfmt_misc|cgroup|configfs|debugfs|devpts|devtmpfs|fusectl|hugetlbfs|mqueue|overlay|proc|procfs|pstore|rpc_pipefs|securityfs|sysfs|tracefs)$
`),
		},
		/* TODO: re-enable once https://github.com/go-yaml/yaml/pull/690 is merged
				{
					name: "comment 4",
					input: `# foo
		`,
				},
				{
					name: "comment 4",
					input: `# foo
		---
		key: value
		`,
				},
		*/
		{
			name:             "empty",
			input:            "",
			expectedBranches: ptr[sops.TreeBranches](nil),
		},
		{
			name:             "empty document with start",
			input:            "---\n",
			expectedBranches: &sops.TreeBranches{sops.TreeBranch{}},
			// Would be great if we could get rid of the {} in the output; see https://github.com/go-yaml/yaml/pull/690
			expectedOutput: ptr("{}\n"),
		},
		{
			name:             "non-empty document with start",
			input:            "---\na: b\n",
			expectedBranches: &sops.TreeBranches{sops.TreeBranch{sops.TreeItem{Key: "a", Value: "b"}}},
			expectedOutput:   ptr("a: b\n"),
		},
		{
			name:             "empty map",
			input:            "{}\n",
			expectedBranches: &sops.TreeBranches{sops.TreeBranch{}},
		},
		{
			name: "comment 6",
			input: `a:
    - a
    # I no longer get duplicated
    - {}
`,
			expectedBranches: &sops.TreeBranches{
				sops.TreeBranch{
					sops.TreeItem{
						Key: "a",
						Value: []interface{}{
							"a",
							sops.Comment{Value: " I no longer get duplicated"},
							sops.TreeBranch{},
						},
					},
				},
			},
		},
		{
			// regression test for https://github.com/mozilla/sops/issues/1068
			name: "comment 7",
			input: `a:
    b:
        c: d
    # comment

e:
    - f
`,
			expectedBranches: &sops.TreeBranches{
				sops.TreeBranch{
					sops.TreeItem{
						Key: "a",
						Value: sops.TreeBranch{
							sops.TreeItem{
								Key: "b",
								Value: sops.TreeBranch{
									sops.TreeItem{
										Key:   "c",
										Value: "d",
									},
								},
							},
							sops.TreeItem{
								Key:   sops.Comment{Value: " comment"},
								Value: nil,
							},
						},
					},
					sops.TreeItem{
						Key: "e",
						Value: []interface{}{
							"f",
						},
					},
				},
			},
			expectedOutput: ptr(`a:
    b:
        c: d
    # comment
e:
    - f
`),
		},
		{
			// Regression test for inline comment preservation through load/emit roundtrip.
			// https://github.com/getsops/sops/issues/2130
			name: "comment inline",
			input: `key1: value1 # inline comment
key2: value2
# head comment
key3: value3 # another inline
`,
		},
		{
			name: "comment inline sequence",
			input: `items:
    - value1 # inline on list item
    - value2
`,
		},
		{
			name: "comment inline mixed",
			input: `# heading
key1: value1 # inline
key2: value2
`,
		},
		{
			name: "comment inline nested",
			input: `parent:
    child1: value1 # nested inline
    child2: value2
`,
		},
		{
			name: "comment inline on alias",
			input: `a: &a
    b: c
d: *a # like a
e: {}
`,
			expectedOutput: ptr(`a:
    b: c
# like a
d:
    b: c
e: {}
`),
		},
		{
			name: "comment inline on alias, first key",
			input: `a: &a [b]
c:
    # foo
    d: *a # like a
e: {}
`,
			expectedOutput: ptr(`a:
    - b
c:
    # foo
    # like a
    d:
        - b
e: {}
`),
		},
		{
			name: "comment inline on list item in flow style",
			input: `a:
    - {b: c} # first
    - [d] # second
    - e # third
    - f
`,
			expectedOutput: ptr(`a:
    # first
    - b: c
    # second
    - - d
    - e # third
    - f
`),
		},
		{
			name: "comment inline on empty map and list",
			input: `a: {} # no map
b: [] # no list
c:
    - {} # no map
    - d
`,
		},
		{
			name: "comment after dash",
			input: `a:
    # foo
    - # bar
      b: c
      d: e
    - # baz
      - f
      - g
`,
			expectedBranches: &sops.TreeBranches{
				sops.TreeBranch{
					sops.TreeItem{
						Key: "a",
						Value: []interface{}{
							sops.Comment{Value: " foo"},
							sops.TreeBranch{
								sops.TreeItem{Key: sops.Comment{Value: " bar"}, Value: nil},
								sops.TreeItem{Key: "b", Value: "c"},
								sops.TreeItem{Key: "d", Value: "e"},
							},
							[]interface{}{
								sops.Comment{Value: " baz"},
								"f",
								"g",
							},
						},
					},
				},
			},
		},
		{
			name: "indent 1",
			input: `## Configuration for prometheus-node-exporter subchart
##
prometheus-node-exporter:
  podLabels:
    ## Add the 'node-exporter' label to be used by serviceMonitor to match standard common usage in rules and grafana dashboards
    ##

    jobLabel: node-exporter
  extraArgs:
    - --collector.filesystem.ignored-mount-points=^/(dev|proc|sys|var/lib/docker/.+)($|/)
    - --collector.filesystem.ignored-fs-types=^(autofs|binfmt_misc|cgroup|configfs|debugfs|devpts|devtmpfs|fusectl|hugetlbfs|mqueue|overlay|proc|procfs|pstore|rpc_pipefs|securityfs|sysfs|tracefs)$
`,
			config: &config.YAMLStoreConfig{
				Indent: 2,
			},
			expectedOutput: ptr(`## Configuration for prometheus-node-exporter subchart
##
prometheus-node-exporter:
  podLabels:
    ## Add the 'node-exporter' label to be used by serviceMonitor to match standard common usage in rules and grafana dashboards
    ##
    jobLabel: node-exporter
  extraArgs:
    - --collector.filesystem.ignored-mount-points=^/(dev|proc|sys|var/lib/docker/.+)($|/)
    - --collector.filesystem.ignored-fs-types=^(autofs|binfmt_misc|cgroup|configfs|debugfs|devpts|devtmpfs|fusectl|hugetlbfs|mqueue|overlay|proc|procfs|pstore|rpc_pipefs|securityfs|sysfs|tracefs)$
`),
		},
		{
			name: "multiline string with leading tab",
			input: `value: "\tfoo\n\tbar\n"
list:
    - "\tfoo\n\tbar\n"
    - baz
? "\tfoo\n\tbar\n"
: key
`,
			expectedBranches: &sops.TreeBranches{
				sops.TreeBranch{
					sops.TreeItem{Key: "value", Value: "\tfoo\n\tbar\n"},
					sops.TreeItem{Key: "list", Value: []interface{}{"\tfoo\n\tbar\n", "baz"}},
					sops.TreeItem{Key: "\tfoo\n\tbar\n", Value: "key"},
				},
			},
		},
		{
			// Duplicate keys are _not_ valid yaml.
			//
			// See https://yaml.org/spec/1.2.2/#mapping
			// > The content of a mapping node is an unordered set of key/value node pairs,
			// > with the restriction that each of the keys is unique.
			name: "duplicate attributes",
			input: `
hello: Sops config file
hello: Duplicates are not ok
rootunique:
  key2: "value"
  key2: "foo"
`,
			expectedError: ptr(`yaml: unmarshal errors:
  line 3: mapping key "hello" already defined at line 2`),
		},
		{
			name: "recursive aliases",
			input: `
foo: bar
---
a: &a [*a]
`,
			expectedError: ptr(`Error unmarshaling input YAML: Anchor "a" value contains itself.`),
		},
		{
			// https://en.wikipedia.org/wiki/Billion_laughs_attack#Variations
			name: "billion laughs",
			input: `
foo: bar
---
a: &a ["lol","lol","lol","lol","lol","lol","lol","lol","lol","lol"]
b: &b [*a,*a,*a,*a,*a,*a,*a,*a,*a,*a]
c: &c [*b,*b,*b,*b,*b,*b,*b,*b,*b,*b]
d: &d [*c,*c,*c,*c,*c,*c,*c,*c,*c,*c]
e: &e [*d,*d,*d,*d,*d,*d,*d,*d,*d,*d]
f: &f [*e,*e,*e,*e,*e,*e,*e,*e,*e,*e]
g: &g [*f,*f,*f,*f,*f,*f,*f,*f,*f,*f]
h: &h [*g,*g,*g,*g,*g,*g,*g,*g,*g,*g]
i: &i [*h,*h,*h,*h,*h,*h,*h,*h,*h,*h]
`,
			expectedError: ptr("Error unmarshaling input YAML: Document contains excessive aliasing."),
		},
		{
			name:          "invalid int tag in second document value",
			input:         "a: 1\n---\nb: !!int notanint\n",
			expectedError: ptr("Error unmarshaling input YAML: Error decoding YAML value: yaml: cannot decode !!str `notanint` as a !!int"),
		},
		{
			name:          "invalid int tag in second document key",
			input:         "a: 1\n---\n!!int badkey: value\n",
			expectedError: ptr("Error unmarshaling input YAML: Error decoding YAML key: yaml: cannot decode !!str `badkey` as a !!int"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &Store{}
			branches, err := store.LoadPlainFile([]byte(tt.input))
			if tt.expectedError != nil {
				assert.Error(t, err)
				assert.Equal(t, *tt.expectedError, err.Error())
				return
			}

			assert.NoError(t, err)
			if tt.expectedBranches != nil {
				assert.Equal(t, *tt.expectedBranches, branches)
			}

			if tt.config != nil {
				store = &Store{*tt.config}
			}

			bytes, err := store.EmitPlainFile(branches)
			if tt.expectedEmitError != nil {
				assert.Error(t, err)
				assert.Equal(t, *tt.expectedEmitError, err.Error())
				return
			}

			assert.NoError(t, err)
			if tt.expectedOutput != nil {
				assert.Equal(t, *tt.expectedOutput, string(bytes))
			} else {
				assert.Equal(t, tt.input, string(bytes))
			}
		})
	}
}

// The comments select which values are encrypted, so they must still be in the
// same place when the encrypted file is read again.
func TestEncryptedCommentRegexInList(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input string
	}{
		{name: "inline, map", input: "a:\n    - {b: c, d: e} # sops:enc\n    - {b: c}\n"},
		{name: "inline, list", input: "a:\n    - [b, c] # sops:enc\n    - [d]\n"},
		{name: "after dash, map", input: "a:\n    - # sops:enc\n      b: c\n      d: e\n"},
		{name: "after dash, list", input: "a:\n    - # sops:enc\n      - b\n      - c\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := &Store{}
			branches, err := store.LoadPlainFile([]byte(tt.input))
			assert.NoError(t, err)
			tree := sops.Tree{Branches: branches, Metadata: sops.Metadata{EncryptedCommentRegex: "sops:enc"}}
			cipher := aes.NewCipher()
			key := bytes.Repeat([]byte{'k'}, 32)
			encMAC, err := tree.Encrypt(key, cipher)
			assert.NoError(t, err)

			encrypted, err := store.EmitPlainFile(tree.Branches)
			assert.NoError(t, err)
			tree.Branches, err = store.LoadPlainFile(encrypted)
			assert.NoError(t, err)

			decMAC, err := tree.Decrypt(key, cipher)
			assert.NoError(t, err)
			assert.Equal(t, encMAC, decMAC)
		})
	}
}

func TestUnmarshalMetadataFromNonSOPSFile(t *testing.T) {
	data := []byte(`hello: 2`)
	_, err := (&Store{}).LoadEncryptedFile(data)
	assert.Equal(t, sops.MetadataNotFound, err)
}

func TestEmitValue(t *testing.T) {
	tests := []struct {
		name           string
		input          interface{}
		config         *config.YAMLStoreConfig
		expectedOutput string
		expectedError  *string
	}{
		{
			name: "tree branch",
			input: sops.TreeBranch{
				sops.TreeItem{
					Key:   sops.Comment{Value: " comment 0"},
					Value: nil,
				},
				sops.TreeItem{
					Key:   "key1",
					Value: "value",
				},
				sops.TreeItem{
					Key:   "key1_a",
					Value: "value",
				},
				sops.TreeItem{
					Key:   sops.Comment{Value: " ^ comment 1"},
					Value: nil,
				},
			},
			expectedOutput: `# comment 0
key1: value
key1_a: value
# ^ comment 1
`,
		},
		{
			name:           "multiline string with leading tab",
			input:          "\tfoo\n\tbar\n",
			expectedOutput: "\"\\tfoo\\n\\tbar\\n\"\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &Store{}
			if tt.config != nil {
				store = &Store{*tt.config}
			}

			bytes, err := store.EmitValue(tt.input)
			if tt.expectedError != nil {
				assert.Error(t, err)
				assert.Equal(t, *tt.expectedError, err.Error())
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tt.expectedOutput, string(bytes))
		})
	}
}

func TestHasSopsTopLevelKey(t *testing.T) {
	ok := (&Store{}).HasSopsTopLevelKey(sops.TreeBranch{
		sops.TreeItem{
			Key:   "sops",
			Value: "value",
		},
	})
	assert.Equal(t, ok, true)
	ok = (&Store{}).HasSopsTopLevelKey(sops.TreeBranch{
		sops.TreeItem{
			Key:   "sops_",
			Value: "value",
		},
	})
	assert.Equal(t, ok, false)
}

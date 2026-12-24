package yaml

import (
	"bytes"
	"io"
	"testing"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/config"
	"github.com/stretchr/testify/assert"
	"go.yaml.in/yaml/v3"
)

var PLAIN = []byte(`---
# comment 0
key1: value
key1_a: value
# ^ comment 1
---
key2: value2`)

var PLAIN_0 = []byte(`# comment 0
key1: value
key1_a: value
# ^ comment 1
`)

var BRANCHES = sops.TreeBranches{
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
}

var ALIASES = []byte(`---
key1: &foo
  - foo
key2: *foo
key3: &bar
  foo: bar
  baz: bam
key4: *bar
`)

var ALIASES_BRANCHES = sops.TreeBranches{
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
}

var COMMENT_1 = []byte(`# test
a:
    b: null
    # foo
`)

var COMMENT_2 = []byte(`a:
    # foo
    b: null
`)

var COMMENT_3_IN = []byte(`## Configuration for prometheus-node-exporter subchart
##
prometheus-node-exporter:
  podLabels:
    ## Add the 'node-exporter' label to be used by serviceMonitor to match standard common usage in rules and grafana dashboards
    ##

    jobLabel: node-exporter
  extraArgs:
    - --collector.filesystem.ignored-mount-points=^/(dev|proc|sys|var/lib/docker/.+)($|/)
    - --collector.filesystem.ignored-fs-types=^(autofs|binfmt_misc|cgroup|configfs|debugfs|devpts|devtmpfs|fusectl|hugetlbfs|mqueue|overlay|proc|procfs|pstore|rpc_pipefs|securityfs|sysfs|tracefs)$
`)
var COMMENT_3_OUT = []byte(`## Configuration for prometheus-node-exporter subchart
##
prometheus-node-exporter:
    podLabels:
        ## Add the 'node-exporter' label to be used by serviceMonitor to match standard common usage in rules and grafana dashboards
        ##
        jobLabel: node-exporter
    extraArgs:
        - --collector.filesystem.ignored-mount-points=^/(dev|proc|sys|var/lib/docker/.+)($|/)
        - --collector.filesystem.ignored-fs-types=^(autofs|binfmt_misc|cgroup|configfs|debugfs|devpts|devtmpfs|fusectl|hugetlbfs|mqueue|overlay|proc|procfs|pstore|rpc_pipefs|securityfs|sysfs|tracefs)$
`)

var COMMENT_4 = []byte(`# foo
`)

var COMMENT_5 = []byte(`# foo
---
key: value
`)

// The following is a regression test for https://github.com/mozilla/sops/issues/865
var COMMENT_6 = []byte(`a:
    - a
    # I no longer get duplicated
    - {}
`)

var COMMENT_6_BRANCHES = sops.TreeBranches{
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
}

// The following is a regression test for https://github.com/mozilla/sops/issues/1068
var COMMENT_7_IN = []byte(`a:
    b:
        c: d
    # comment

e:
    - f
`)

var COMMENT_7_BRANCHES = sops.TreeBranches{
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
}

var COMMENT_7_OUT = []byte(`a:
    b:
        c: d
    # comment
e:
    - f
`)

var INDENT_1_IN = []byte(`## Configuration for prometheus-node-exporter subchart
##
prometheus-node-exporter:
  podLabels:
    ## Add the 'node-exporter' label to be used by serviceMonitor to match standard common usage in rules and grafana dashboards
    ##

    jobLabel: node-exporter
  extraArgs:
    - --collector.filesystem.ignored-mount-points=^/(dev|proc|sys|var/lib/docker/.+)($|/)
    - --collector.filesystem.ignored-fs-types=^(autofs|binfmt_misc|cgroup|configfs|debugfs|devpts|devtmpfs|fusectl|hugetlbfs|mqueue|overlay|proc|procfs|pstore|rpc_pipefs|securityfs|sysfs|tracefs)$
`)

var INDENT_1_OUT = []byte(`## Configuration for prometheus-node-exporter subchart
##
prometheus-node-exporter:
  podLabels:
    ## Add the 'node-exporter' label to be used by serviceMonitor to match standard common usage in rules and grafana dashboards
    ##
    jobLabel: node-exporter
  extraArgs:
    - --collector.filesystem.ignored-mount-points=^/(dev|proc|sys|var/lib/docker/.+)($|/)
    - --collector.filesystem.ignored-fs-types=^(autofs|binfmt_misc|cgroup|configfs|debugfs|devpts|devtmpfs|fusectl|hugetlbfs|mqueue|overlay|proc|procfs|pstore|rpc_pipefs|securityfs|sysfs|tracefs)$
`)

func TestUnmarshalMetadataFromNonSOPSFile(t *testing.T) {
	data := []byte(`hello: 2`)
	_, err := (&Store{}).LoadEncryptedFile(data)
	assert.Equal(t, sops.MetadataNotFound, err)
}

func TestLoadPlainFile(t *testing.T) {
	branches, err := (&Store{}).LoadPlainFile(PLAIN)
	assert.Nil(t, err)
	assert.Equal(t, BRANCHES, branches)
}

func TestLoadAliasesPlainFile(t *testing.T) {
	branches, err := (&Store{}).LoadPlainFile(ALIASES)
	assert.Nil(t, err)
	assert.Equal(t, ALIASES_BRANCHES, branches)
}

func TestComment1(t *testing.T) {
	// First iteration: load and store
	branches, err := (&Store{}).LoadPlainFile(COMMENT_1)
	assert.Nil(t, err)
	bytes, err := (&Store{}).EmitPlainFile(branches)
	assert.Nil(t, err)
	assert.Equal(t, string(COMMENT_1), string(bytes))
	assert.Equal(t, COMMENT_1, bytes)
}

func TestComment2(t *testing.T) {
	// First iteration: load and store
	branches, err := (&Store{}).LoadPlainFile(COMMENT_2)
	assert.Nil(t, err)
	bytes, err := (&Store{}).EmitPlainFile(branches)
	assert.Nil(t, err)
	assert.Equal(t, string(COMMENT_2), string(bytes))
	assert.Equal(t, COMMENT_2, bytes)
}

func TestComment3(t *testing.T) {
	// First iteration: load and store
	branches, err := (&Store{}).LoadPlainFile(COMMENT_3_IN)
	assert.Nil(t, err)
	bytes, err := (&Store{}).EmitPlainFile(branches)
	assert.Nil(t, err)
	assert.Equal(t, string(COMMENT_3_OUT), string(bytes))
	assert.Equal(t, COMMENT_3_OUT, bytes)
}

/* TODO: re-enable once https://github.com/go-yaml/yaml/pull/690 is merged
func TestComment4(t *testing.T) {
	// First iteration: load and store
	branches, err := (&Store{}).LoadPlainFile(COMMENT_4)
	assert.Nil(t, err)
	bytes, err := (&Store{}).EmitPlainFile(branches)
	assert.Nil(t, err)
	assert.Equal(t, string(COMMENT_4), string(bytes))
	assert.Equal(t, COMMENT_4, bytes)
}

func TestComment5(t *testing.T) {
	// First iteration: load and store
	branches, err := (&Store{}).LoadPlainFile(COMMENT_5)
	assert.Nil(t, err)
	bytes, err := (&Store{}).EmitPlainFile(branches)
	assert.Nil(t, err)
	assert.Equal(t, string(COMMENT_5), string(bytes))
	assert.Equal(t, COMMENT_5, bytes)
}
*/

func TestEmpty(t *testing.T) {
	// First iteration: load and store
	branches, err := (&Store{}).LoadPlainFile([]byte(``))
	assert.Nil(t, err)
	assert.Equal(t, len(branches), 0)
	bytes, err := (&Store{}).EmitPlainFile(branches)
	assert.Nil(t, err)
	assert.Equal(t, ``, string(bytes))
}

/* TODO: re-enable once https://github.com/go-yaml/yaml/pull/690 is merged
func TestEmpty2(t *testing.T) {
	// First iteration: load and store
	branches, err := (&Store{}).LoadPlainFile([]byte(`---`))
	assert.Nil(t, err)
	assert.Equal(t, len(branches), 1)
	assert.Equal(t, len(branches[0]), 0)
	bytes, err := (&Store{}).EmitPlainFile(branches)
	assert.Nil(t, err)
	assert.Equal(t, ``, string(bytes))
}
*/

func TestEmpty3(t *testing.T) {
	branches, err := (&Store{}).LoadPlainFile([]byte("{}\n"))
	assert.Nil(t, err)
	assert.Equal(t, len(branches), 1)
	bytes, err := (&Store{}).EmitPlainFile(branches)
	assert.Nil(t, err)
	assert.Equal(t, "{}\n", string(bytes))
}

func TestComment6(t *testing.T) {
	branches, err := (&Store{}).LoadPlainFile(COMMENT_6)
	assert.Nil(t, err)
	assert.Equal(t, COMMENT_6_BRANCHES, branches)
	bytes, err := (&Store{}).EmitPlainFile(branches)
	assert.Nil(t, err)
	assert.Equal(t, string(COMMENT_6), string(bytes))
	assert.Equal(t, COMMENT_6, bytes)
}

func TestEmitValue(t *testing.T) {
	// First iteration: load and store
	bytes, err := (&Store{}).EmitValue(BRANCHES[0])
	assert.Nil(t, err)
	assert.Equal(t, string(PLAIN_0), string(bytes))
	assert.Equal(t, PLAIN_0, bytes)
}

func TestComment7(t *testing.T) {
	branches, err := (&Store{}).LoadPlainFile(COMMENT_7_IN)
	assert.Nil(t, err)
	assert.Equal(t, COMMENT_7_BRANCHES, branches)
	bytes, err := (&Store{}).EmitPlainFile(branches)
	assert.Nil(t, err)
	assert.Equal(t, string(COMMENT_7_OUT), string(bytes))
	assert.Equal(t, COMMENT_7_OUT, bytes)
}

// Regression test for inline comment preservation through load/emit roundtrip.
// https://github.com/getsops/sops/issues/2130
var COMMENT_INLINE = []byte(`key1: value1 # inline comment
key2: value2
# head comment
key3: value3 # another inline
`)

func TestCommentInline(t *testing.T) {
	branches, err := (&Store{}).LoadPlainFile(COMMENT_INLINE)
	assert.Nil(t, err)
	bytes, err := (&Store{}).EmitPlainFile(branches)
	assert.Nil(t, err)
	assert.Equal(t, string(COMMENT_INLINE), string(bytes))
	assert.Equal(t, COMMENT_INLINE, bytes)
}

var COMMENT_INLINE_SEQ = []byte(`items:
    - value1 # inline on list item
    - value2
`)

func TestCommentInlineSequence(t *testing.T) {
	branches, err := (&Store{}).LoadPlainFile(COMMENT_INLINE_SEQ)
	assert.Nil(t, err)
	bytes, err := (&Store{}).EmitPlainFile(branches)
	assert.Nil(t, err)
	assert.Equal(t, string(COMMENT_INLINE_SEQ), string(bytes))
	assert.Equal(t, COMMENT_INLINE_SEQ, bytes)
}

var COMMENT_INLINE_MIXED = []byte(`# heading
key1: value1 # inline
key2: value2
`)

func TestCommentInlineMixed(t *testing.T) {
	branches, err := (&Store{}).LoadPlainFile(COMMENT_INLINE_MIXED)
	assert.Nil(t, err)
	bytes, err := (&Store{}).EmitPlainFile(branches)
	assert.Nil(t, err)
	assert.Equal(t, string(COMMENT_INLINE_MIXED), string(bytes))
	assert.Equal(t, COMMENT_INLINE_MIXED, bytes)
}

var COMMENT_INLINE_NESTED = []byte(`parent:
    child1: value1 # nested inline
    child2: value2
`)

func TestCommentInlineNested(t *testing.T) {
	branches, err := (&Store{}).LoadPlainFile(COMMENT_INLINE_NESTED)
	assert.Nil(t, err)
	bytes, err := (&Store{}).EmitPlainFile(branches)
	assert.Nil(t, err)
	assert.Equal(t, string(COMMENT_INLINE_NESTED), string(bytes))
	assert.Equal(t, COMMENT_INLINE_NESTED, bytes)
}

func TestIndent1(t *testing.T) {
	// First iteration: load and store
	branches, err := (&Store{}).LoadPlainFile(INDENT_1_IN)
	assert.Nil(t, err)
	bytes, err := (&Store{
		config: config.YAMLStoreConfig{
			Indent: 2,
		},
	}).EmitPlainFile(branches)
	assert.Nil(t, err)
	assert.Equal(t, string(INDENT_1_OUT), string(bytes))
	assert.Equal(t, INDENT_1_OUT, bytes)
}

func TestMultilineStringWithLeadingTab(t *testing.T) {
	value := "\tfoo\n\tbar\n"
	branches := sops.TreeBranches{
		sops.TreeBranch{
			sops.TreeItem{Key: "value", Value: value},
			sops.TreeItem{Key: "list", Value: []interface{}{value, "baz"}},
			sops.TreeItem{Key: value, Value: "key"},
		},
	}
	expected := `value: "\tfoo\n\tbar\n"
list:
    - "\tfoo\n\tbar\n"
    - baz
? "\tfoo\n\tbar\n"
: key
`
	bytes, err := (&Store{}).EmitPlainFile(branches)
	assert.Nil(t, err)
	assert.Equal(t, expected, string(bytes))
	result, err := (&Store{}).LoadPlainFile(bytes)
	assert.Nil(t, err)
	assert.Equal(t, branches, result)

	bytes, err = (&Store{}).EmitValue(value)
	assert.Nil(t, err)
	assert.Equal(t, "\"\\tfoo\\n\\tbar\\n\"\n", string(bytes))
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

func TestDuplicateAttributes(t *testing.T) {
	// Duplicate keys are _not_ valid yaml.
	//
	// See https://yaml.org/spec/1.2.2/#mapping
	// > The content of a mapping node is an unordered set of key/value node pairs,
	// > with the restriction that each of the keys is unique.
	//
	data := `
hello: Sops config file
hello: Duplicates are not ok
rootunique:
  key2: "value"
  key2: "foo"
`
	s := new(Store)
	_, err := s.LoadPlainFile([]byte(data))
	assert.NotNil(t, err)
	assert.Equal(t, `yaml: unmarshal errors:
  line 3: mapping key "hello" already defined at line 2`, err.Error())
}

// treeToMap converts a tree to the types go-yaml uses, without comments.
func treeToMap(t *testing.T, in interface{}) interface{} {
	switch in := in.(type) {
	case sops.TreeBranch:
		result := make(map[string]interface{})
		for _, item := range in {
			if _, ok := item.Key.(sops.Comment); ok {
				continue
			}
			key := item.Key.(string)
			assert.NotContains(t, result, key, "duplicate key")
			result[key] = treeToMap(t, item.Value)
		}
		return result
	case []interface{}:
		result := make([]interface{}, 0)
		for _, item := range in {
			if _, ok := item.(sops.Comment); !ok {
				result = append(result, treeToMap(t, item))
			}
		}
		return result
	default:
		return in
	}
}

const mergeAnchors = `
a: &a {x: 1, y: 2}
b: &b {y: 3, z: {deep: 4}}
c: &c
  <<: *a
  x: 5
  w: [1, {<<: *b}]
d: &d
  <<: [*c, *b]
  v: null
empty: &empty {}
`

// The loaded data must be what go-yaml's Unmarshal() returns.
func TestMergeKeySameDataAsGoYAML(t *testing.T) {
	for _, in := range []string{
		"r: {<<: *a}",
		"r: {<<: *a, x: 9}",
		"r: {x: 9, <<: *a}",
		"r: {n: 0, <<: *a, x: null}",
		"r: {<<: [*a, *b]}",
		"r: {<<: [*b, *a], z: 1}",
		"r: {<<: {p: 1, <<: *a, x: 7}}",
		"r: {<<: [{y: 0}, *a, {y: 8, q: 1}]}",
		"r: {<<: *c}",
		"r: {<<: *d, y: 0}",
		"r: {<<: [*d, *a]}",
		"r: {<<: *empty}",
		"r: {<<: []}",
		"r: {<<: [], <: 1}",
		"r: [{<<: *a}, {<<: *b}, *d]",
		"r: {!!merge <<: *a}",
		"r: {!!merge \"<<\": *a}",
		"r: {! <<: *a}",
		"r: {\"<<\": *a}",
		"r: {'<<': text}",
		"r: {!!str <<: *a}",
		"r: {k: <<}",
		"<<: *a",
		"<<: [*d, {top: 1}]\nx: 0",
	} {
		// Test both the first and a later document, since go-yaml checks the first one more strictly
		data := []byte(mergeAnchors + in + "\n---" + mergeAnchors + in + "\n")
		branches, err := (&Store{}).LoadPlainFile(data)
		if !assert.Nil(t, err, in) {
			continue
		}
		assert.Len(t, branches, 2)
		decoder := yaml.NewDecoder(bytes.NewReader(data))
		for _, branch := range branches {
			expected := make(map[string]interface{})
			assert.Nil(t, decoder.Decode(&expected), in)
			assert.Equal(t, expected, treeToMap(t, branch), in)
		}
		assert.Equal(t, io.EOF, decoder.Decode(&map[string]interface{}{}))

		// The emitted file must have the same content, and no merge keys
		out, err := (&Store{}).EmitPlainFile(branches)
		assert.Nil(t, err)
		reloaded, err := (&Store{}).LoadPlainFile(out)
		assert.Nil(t, err)
		assert.Equal(t, branches, reloaded, in)
	}
}

func TestMergeKeyInvalidValue(t *testing.T) {
	for _, value := range []string{"text", "null", "1", "[1]", "[[*a]]", "*scalar", "*list", "[*list]", "[*a, *scalar]"} {
		doc := "a: &a {x: 1}\nscalar: &scalar 1\nlist: &list [*a]\nr:\n  <<: " + value + "\n"
		_, err := (&Store{}).LoadPlainFile([]byte(doc))
		assert.EqualError(t, err, "yaml: map merge requires map or sequence of maps as the value", value)
		_, err = (&Store{}).LoadPlainFile([]byte("first: 1\n---\n" + doc))
		assert.EqualError(t, err, "Error unmarshaling input YAML: line 7: map merge requires map or sequence of maps as the value", value)
	}
}

func TestMergeKeyOrderAndComments(t *testing.T) {
	in := `base: &base
    # about a
    a: 1
    # about b
    b: 2
    c: 3 # inline c
    # end of base
single:
    first: 0
    # merge
    <<: *base # inline merge
    # about own b
    b: 4
nothing:
    # merge nothing
    <<: *base
    a: 1
    b: 2
    c: 3
`
	expected := `base:
    # about a
    a: 1
    # about b
    b: 2
    c: 3 # inline c
    # end of base
single:
    first: 0
    # merge
    # inline merge
    # about a
    a: 1
    # merge
    # inline merge
    c: 3 # inline c
    # about own b
    b: 4
nothing:
    a: 1
    b: 2
    c: 3
`
	branches, err := (&Store{}).LoadPlainFile([]byte(in))
	assert.Nil(t, err)
	out, err := (&Store{}).EmitPlainFile(branches)
	assert.Nil(t, err)
	assert.Equal(t, expected, string(out))
}

// Values from the same anchor must not share memory, since trees are encrypted in place
func TestMergeKeyCopiesValues(t *testing.T) {
	branches, err := (&Store{}).LoadPlainFile([]byte("a: &a {m: {k: 1}}\nb: {<<: *a}\nc: {<<: *a}\n"))
	assert.Nil(t, err)
	branches[0][1].Value.(sops.TreeBranch)[0].Value.(sops.TreeBranch)[0].Value = "changed"
	assert.Equal(t, map[string]interface{}{
		"a": map[string]interface{}{"m": map[string]interface{}{"k": 1}},
		"b": map[string]interface{}{"m": map[string]interface{}{"k": "changed"}},
		"c": map[string]interface{}{"m": map[string]interface{}{"k": 1}},
	}, treeToMap(t, branches[0]))
}

// The MAC and the paths of the encrypted values were computed with "<<" as a regular key
func TestMergeKeyEncryptedFileIsNotMerged(t *testing.T) {
	for _, key := range []string{"<<", `"<<"`} {
		tree, err := (&Store{}).LoadEncryptedFile([]byte("b:\n    " + key + `:
        p: 1
    p: 2
sops:
    mac: ""
    lastmodified: "2026-01-01T00:00:00Z"
    version: 3.13.3
    age:
        - recipient: age1
          enc: x
`))
		assert.Nil(t, err)
		assert.Equal(t, sops.TreeBranches{{{
			Key: "b",
			Value: sops.TreeBranch{
				{Key: "<<", Value: sops.TreeBranch{{Key: "p", Value: 1}}},
				{Key: "p", Value: 2},
			},
		}}}, tree.Branches)
	}
}

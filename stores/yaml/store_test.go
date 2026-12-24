package yaml

import (
	"testing"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/config"
	"github.com/stretchr/testify/assert"
)

var PLAIN = []byte(`---
# comment 0
key1: value
key1_a: value
# ^ comment 1
---
key2: value2
key3: aa bb cc dd ee ff gg hh ii jj kk ll mm nn oo pp qq rr ss tt uu vv ww xx yy zz aa bb cc dd ee ff gg hh ii jj kk ll mm nn oo pp qq rr ss tt uu vv ww xx yy zz
`)

var PLAIN_0 = []byte(`# comment 0
key1: value
key1_a: value
# ^ comment 1
`)

var PLAIN_1 = []byte(`key2: value2
key3: aa bb cc dd ee ff gg hh ii jj kk ll mm nn oo pp qq rr ss tt uu vv ww xx yy zz aa bb cc dd ee ff gg hh ii jj kk ll mm nn oo pp qq rr ss tt uu vv ww xx yy zz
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
		sops.TreeItem{
			Key:   "key3",
			Value: "aa bb cc dd ee ff gg hh ii jj kk ll mm nn oo pp qq rr ss tt uu vv ww xx yy zz aa bb cc dd ee ff gg hh ii jj kk ll mm nn oo pp qq rr ss tt uu vv ww xx yy zz",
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
	bytes, err := (&Store{}).EmitValue(BRANCHES[0])
	assert.Nil(t, err)
	assert.Equal(t, string(PLAIN_0), string(bytes))
	assert.Equal(t, PLAIN_0, bytes)

	bytes, err = (&Store{}).EmitValue(BRANCHES[1])
	assert.Nil(t, err)
	assert.Equal(t, string(PLAIN_1), string(bytes))
	assert.Equal(t, PLAIN_1, bytes)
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
	expected := `value: |4
    	foo
    	bar
list:
    - |2
      	foo
      	bar
    - baz
? |4
    	foo
    	bar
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
	assert.Equal(t, `|4
    	foo
    	bar
`, string(bytes))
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
	assert.Equal(t, `yaml: construct errors: line 3: mapping key "hello" already defined at line 2`, err.Error())

	data = `
foo: bar
---
hello: Sops config file
hello: Duplicates are not ok
rootunique:
  key2: "value"
  key2: "foo"
`
	_, err = s.LoadPlainFile([]byte(data))
	assert.NotNil(t, err)
	assert.Equal(t, `Error unmarshaling input YAML: mapping key "hello" already defined`, err.Error())
}

func TestRecursiveAliases(t *testing.T) {
	data := `
foo: bar
---
a: &a [*a]
`
	s := new(Store)
	_, err := s.LoadPlainFile([]byte(data))
	assert.NotNil(t, err)
	assert.Equal(t, `Error unmarshaling input YAML: Anchor "a" value contains itself.`, err.Error())
}

func TestBillionLaughs(t *testing.T) {
	// https://en.wikipedia.org/wiki/Billion_laughs_attack#Variations
	data := `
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
`
	s := new(Store)
	_, err := s.LoadPlainFile([]byte(data))
	assert.NotNil(t, err)
	assert.Equal(t, "Error unmarshaling input YAML: Document contains excessive aliasing.", err.Error())
}

func TestBadMergeKey(t *testing.T) {
	data := `
foo:
  <<: foo
`
	s := new(Store)
	_, err := s.LoadPlainFile([]byte(data))
	assert.NotNil(t, err)
	assert.Equal(t, "yaml: line 3: map merge requires map or sequence of maps as the value", err.Error())

	data = `
foo:
  <<: [foo]
`
	_, err = s.LoadPlainFile([]byte(data))
	assert.NotNil(t, err)
	assert.Equal(t, "yaml: line 3: map merge requires map or sequence of maps as the value", err.Error())

	data = `
foo: bar
---
foo:
  <<: foo
`
	_, err = s.LoadPlainFile([]byte(data))
	assert.NotNil(t, err)
	assert.Equal(t, "Error unmarshaling input YAML: map merge requires map or sequence of maps as the value, got string", err.Error())

	data = `
foo: bar
---
foo:
  <<: [1.0]
`
	_, err = s.LoadPlainFile([]byte(data))
	assert.NotNil(t, err)
	assert.Equal(t, "Error unmarshaling input YAML: map merge requires map or sequence of maps as the value, got float64 in sequence", err.Error())

	data = `
foo: bar
---
foo:
  <<: [1.0]
  <<: foo
`
	_, err = s.LoadPlainFile([]byte(data))
	assert.NotNil(t, err)
	assert.Equal(t, "Error unmarshaling input YAML: merge mapping key already defined", err.Error())
}

func TestMergeKey(t *testing.T) {
	data := `
foo: &foo
  # start
  x: 1  # foo
  # before
  <<: {x: 2, y: 3}
  # after
  z: 4  # bar
bar: &bar
  # start
  x: 1
  # before
  <<: [{x: 2, y: 3}, {x: 4, y: 5, z: 6, a: 7}]
  # after
  z: 4
baz:
  <<: [*foo, *bar]
`
	s := new(Store)
	branches, err := s.LoadPlainFile([]byte(data))
	assert.Nil(t, err)
	assert.Equal(t, len(branches), 1)
	assert.Equal(t, branches[0], sops.TreeBranch{
		sops.TreeItem{
			Key: "foo",
			Value: sops.TreeBranch{
				sops.TreeItem{
					Key:   sops.Comment{Value: " start"},
					Value: nil,
				},
				sops.TreeItem{
					Key:   sops.Comment{Value: " foo", Inline: true},
					Value: nil,
				},
				sops.TreeItem{Key: "x", Value: 1},
				sops.TreeItem{
					Key:   sops.Comment{Value: " before"},
					Value: nil,
				},
				sops.TreeItem{Key: "y", Value: 3},
				sops.TreeItem{
					Key:   sops.Comment{Value: " after"},
					Value: nil,
				},
				sops.TreeItem{
					Key:   sops.Comment{Value: " bar", Inline: true},
					Value: nil,
				},
				sops.TreeItem{Key: "z", Value: 4},
			},
		},
		sops.TreeItem{
			Key: "bar",
			Value: sops.TreeBranch{
				sops.TreeItem{
					Key:   sops.Comment{Value: " start"},
					Value: nil,
				},
				sops.TreeItem{Key: "x", Value: 1},
				sops.TreeItem{
					Key:   sops.Comment{Value: " before"},
					Value: nil,
				},
				sops.TreeItem{Key: "y", Value: 3},
				sops.TreeItem{Key: "a", Value: 7},
				sops.TreeItem{
					Key:   sops.Comment{Value: " after"},
					Value: nil,
				},
				sops.TreeItem{Key: "z", Value: 4},
			},
		},
		sops.TreeItem{
			Key: "baz",
			Value: sops.TreeBranch{
				sops.TreeItem{
					Key:   sops.Comment{Value: " start"},
					Value: nil,
				},
				sops.TreeItem{
					Key:   sops.Comment{Value: " foo", Inline: true},
					Value: nil,
				},
				sops.TreeItem{Key: "x", Value: 1},
				sops.TreeItem{
					Key:   sops.Comment{Value: " before"},
					Value: nil,
				},
				sops.TreeItem{Key: "y", Value: 3},
				sops.TreeItem{
					Key:   sops.Comment{Value: " after"},
					Value: nil,
				},
				sops.TreeItem{
					Key:   sops.Comment{Value: " bar", Inline: true},
					Value: nil,
				},
				sops.TreeItem{Key: "z", Value: 4},
				sops.TreeItem{
					Key:   sops.Comment{Value: " start"},
					Value: nil,
				},
				sops.TreeItem{
					Key:   sops.Comment{Value: " before"},
					Value: nil,
				},
				sops.TreeItem{Key: "a", Value: 7},
				sops.TreeItem{
					Key:   sops.Comment{Value: " after"},
					Value: nil,
				},
			},
		},
	})
}

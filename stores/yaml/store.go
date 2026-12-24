package yaml //import "github.com/getsops/sops/v3/stores/yaml"

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/config"
	"github.com/getsops/sops/v3/stores"
	"go.yaml.in/yaml/v3"
)

const IndentDefault = 4

// Store handles storage of YAML data
type Store struct {
	config config.YAMLStoreConfig
}

func NewStore(c *config.YAMLStoreConfig) *Store {
	return &Store{config: *c}
}

func (store *Store) Name() string {
	return "yaml"
}

func (store Store) appendCommentToList(comment string, list []interface{}) []interface{} {
	return store.appendCommentToListWithInline(comment, list, false)
}

func (store Store) appendInlineCommentToList(comment string, list []interface{}) []interface{} {
	return store.appendCommentToListWithInline(comment, list, true)
}

func (store Store) appendCommentToListWithInline(comment string, list []interface{}, inline bool) []interface{} {
	if comment != "" {
		for _, commentLine := range strings.Split(comment, "\n") {
			if commentLine != "" {
				list = append(list, sops.Comment{
					Value:  commentLine[1:],
					Inline: inline,
				})
			}
		}
	}
	return list
}

func (store Store) appendCommentToMap(comment string, branch sops.TreeBranch) sops.TreeBranch {
	return store.appendCommentToMapWithInline(comment, branch, false)
}

func (store Store) appendInlineCommentToMap(comment string, branch sops.TreeBranch) sops.TreeBranch {
	return store.appendCommentToMapWithInline(comment, branch, true)
}

func (store Store) appendCommentToMapWithInline(comment string, branch sops.TreeBranch, inline bool) sops.TreeBranch {
	if comment != "" {
		for _, commentLine := range strings.Split(comment, "\n") {
			if commentLine != "" {
				branch = append(branch, sops.TreeItem{
					Key: sops.Comment{
						Value:  commentLine[1:],
						Inline: inline,
					},
					Value: nil,
				})
			}
		}
	}
	return branch
}

func (store Store) nodeToTreeValue(node *yaml.Node, commentsWereHandled bool, resolveMerges bool) (interface{}, error) {
	switch node.Kind {
	case yaml.DocumentNode:
		panic("documents should never be passed here")
	case yaml.SequenceNode:
		var result []interface{}
		if !commentsWereHandled {
			result = store.appendCommentToList(node.HeadComment, result)
			result = store.appendCommentToList(node.LineComment, result)
		}
		for _, item := range node.Content {
			result = store.appendCommentToList(item.HeadComment, result)
			result = store.appendInlineCommentToList(item.LineComment, result)
			val, err := store.nodeToTreeValue(item, true, resolveMerges)
			if err != nil {
				return nil, err
			}
			result = append(result, val)
			result = store.appendCommentToList(item.FootComment, result)
		}
		if !commentsWereHandled {
			result = store.appendCommentToList(node.FootComment, result)
		}
		return result, nil
	case yaml.MappingNode:
		branch := make(sops.TreeBranch, 0)
		return store.appendYamlNodeToTreeBranch(node, branch, commentsWereHandled, resolveMerges)
	case yaml.ScalarNode:
		var result interface{}
		node.Decode(&result)
		return result, nil
	case yaml.AliasNode:
		return store.nodeToTreeValue(node.Alias, false, resolveMerges)
	}
	return nil, nil
}

// isMergeKey returns true if the mapping key is a YAML merge key (https://yaml.org/type/merge.html).
// A quoted "<<" is a regular key.
func isMergeKey(key *yaml.Node) bool {
	return key.Kind == yaml.ScalarNode && key.Value == "<<" && key.ShortTag() == "!!merge"
}

// addKey adds key to keys. It returns false if the key was already there.
func addKey(keys map[interface{}]bool, key interface{}) bool {
	if key != nil && !reflect.TypeOf(key).Comparable() {
		// Sequences and mappings cannot be used as keys of a Go map.
		// SOPS rejects such keys later on, when it walks the tree.
		return true
	}
	if keys[key] {
		return false
	}
	keys[key] = true
	return true
}

// explicitKeys returns all keys of a mapping, except merge keys.
func explicitKeys(mapping *yaml.Node) map[interface{}]bool {
	keys := make(map[interface{}]bool)
	for i := 0; i < len(mapping.Content); i += 2 {
		if key := mapping.Content[i]; !isMergeKey(key) {
			var keyValue interface{}
			key.Decode(&keyValue)
			addKey(keys, keyValue)
		}
	}
	return keys
}

// appendMergeToTreeBranch resolves a merge key: it appends the entries of the merged mapping(s)
// to branch, except those whose key is in knownKeys. The appended keys are added to knownKeys.
//
// Comments can select which values are encrypted (see EncryptedCommentRegex and
// UnencryptedCommentRegex), so every comment must apply to the same values as before merging.
// Therefore comments on the merge key are repeated for every merged entry, and comments
// that do not belong to a merged entry are dropped instead of moving on to the next key.
func (store Store) appendMergeToTreeBranch(key *yaml.Node, value *yaml.Node, branch sops.TreeBranch, knownKeys map[interface{}]bool) (sops.TreeBranch, error) {
	invalidValue := fmt.Errorf("line %d: map merge requires map or sequence of maps as the value", value.Line)
	if value.Kind == yaml.AliasNode && value.Alias.Kind != yaml.MappingNode {
		return nil, invalidValue
	}

	branch = store.appendCommentToMap(key.HeadComment, branch)
	branch = store.appendCommentToMap(key.LineComment, branch)
	handleValueComments := value.Kind == yaml.AliasNode
	if handleValueComments {
		branch = store.appendCommentToMap(value.HeadComment, branch)
		branch = store.appendInlineCommentToMap(value.LineComment, branch)
	}
	// Take all comments that apply to the merge key out of the branch. This includes
	// comments that go-yaml considers to be foot comments of the previous key.
	end := len(branch)
	for end > 0 {
		if _, ok := branch[end-1].Key.(sops.Comment); !ok {
			break
		}
		end--
	}
	// Entries can have an inline comment of their own, so do not repeat these comments as inline ones.
	var keyComments sops.TreeBranch
	for _, item := range branch[end:] {
		keyComments = append(keyComments, sops.TreeItem{Key: sops.Comment{Value: item.Key.(sops.Comment).Value}})
	}
	branch = branch[:end]

	merged, err := store.nodeToTreeValue(value, handleValueComments, true)
	if err != nil {
		return nil, err
	}
	var sources []interface{}
	switch merged := merged.(type) {
	case sops.TreeBranch:
		sources = []interface{}{merged}
	case []interface{}:
		sources = merged
	default:
		return nil, invalidValue
	}

	var sourceComments sops.TreeBranch
	for _, source := range sources {
		switch source := source.(type) {
		case sops.Comment:
			sourceComments = append(sourceComments, sops.TreeItem{Key: sops.Comment{Value: source.Value}})
		case sops.TreeBranch:
			var entryComments sops.TreeBranch
			for _, entry := range source {
				if _, ok := entry.Key.(sops.Comment); ok {
					entryComments = append(entryComments, entry)
					continue
				}
				if addKey(knownKeys, entry.Key) {
					branch = append(branch, keyComments...)
					branch = append(branch, sourceComments...)
					branch = append(branch, entryComments...)
					branch = append(branch, entry)
				}
				entryComments = nil
			}
			sourceComments = nil
		default:
			return nil, invalidValue
		}
	}

	if handleValueComments {
		branch = store.appendCommentToMap(value.FootComment, branch)
	}
	return store.appendCommentToMap(key.FootComment, branch), nil
}

func (store Store) appendYamlNodeToTreeBranch(node *yaml.Node, branch sops.TreeBranch, commentsWereHandled bool, resolveMerges bool) (sops.TreeBranch, error) {
	var err error
	if !commentsWereHandled {
		branch = store.appendCommentToMap(node.HeadComment, branch)
		branch = store.appendCommentToMap(node.LineComment, branch)
	}
	switch node.Kind {
	case yaml.DocumentNode:
		for _, item := range node.Content {
			branch, err = store.appendYamlNodeToTreeBranch(item, branch, false, resolveMerges)
			if err != nil {
				return nil, err
			}
		}
	case yaml.SequenceNode:
		return nil, fmt.Errorf("YAML documents that are sequences are not supported")
	case yaml.MappingNode:
		var knownKeys map[interface{}]bool
		if resolveMerges {
			knownKeys = explicitKeys(node)
		}
		for i := 0; i < len(node.Content); i += 2 {
			key := node.Content[i]
			value := node.Content[i+1]
			if resolveMerges && isMergeKey(key) {
				branch, err = store.appendMergeToTreeBranch(key, value, branch, knownKeys)
				if err != nil {
					return nil, err
				}
				continue
			}
			branch = store.appendCommentToMap(key.HeadComment, branch)
			branch = store.appendCommentToMap(key.LineComment, branch)
			handleValueComments := value.Kind == yaml.ScalarNode || value.Kind == yaml.AliasNode
			if handleValueComments {
				branch = store.appendCommentToMap(value.HeadComment, branch)
				branch = store.appendInlineCommentToMap(value.LineComment, branch)
			}
			var keyValue interface{}
			key.Decode(&keyValue)
			valueTV, err := store.nodeToTreeValue(value, handleValueComments, resolveMerges)
			if err != nil {
				return nil, err
			}
			branch = append(branch, sops.TreeItem{
				Key:   keyValue,
				Value: valueTV,
			})
			if handleValueComments {
				branch = store.appendCommentToMap(value.FootComment, branch)
			}
			branch = store.appendCommentToMap(key.FootComment, branch)
		}
	case yaml.ScalarNode:
		// A empty document with a document start marker without comments results in null
		if node.ShortTag() == "!!null" {
			return branch, nil
		}
		return nil, fmt.Errorf("YAML documents that are values are not supported")
	case yaml.AliasNode:
		branch, err = store.appendYamlNodeToTreeBranch(node.Alias, branch, false, resolveMerges)
		if err != nil {
			// This should never happen since node.Alias was already successfully decoded before
			return nil, err
		}
	}
	if !commentsWereHandled {
		branch = store.appendCommentToMap(node.FootComment, branch)
	}
	return branch, nil
}

func (store Store) yamlDocumentNodeToTreeBranch(in yaml.Node, resolveMerges bool) (sops.TreeBranch, error) {
	branch := make(sops.TreeBranch, 0)
	return store.appendYamlNodeToTreeBranch(&in, branch, false, resolveMerges)
}

func (store *Store) addCommentsHead(node *yaml.Node, comments []string) []string {
	if len(comments) > 0 {
		comment := "#" + strings.Join(comments, "\n#")
		if len(node.HeadComment) > 0 {
			node.HeadComment = comment + "\n" + node.HeadComment
		} else {
			node.HeadComment = comment
		}
	}
	return nil
}

func (store *Store) addCommentsFoot(node *yaml.Node, comments []string) []string {
	if len(comments) > 0 {
		comment := "#" + strings.Join(comments, "\n#")
		if len(node.FootComment) > 0 {
			node.FootComment += "\n" + comment
		} else {
			node.FootComment = comment
		}
	}
	return nil
}

func (store *Store) addCommentsLine(node *yaml.Node, comments []string) []string {
	if len(comments) > 0 {
		comment := "#" + strings.Join(comments, "\n#")
		if len(node.LineComment) > 0 {
			node.LineComment += "\n" + comment
		} else {
			node.LineComment = comment
		}
	}
	return nil
}

// scalarToNode converts a scalar value or a key to a YAML node.
func scalarToNode(in interface{}) (*yaml.Node, error) {
	if s, ok := in.(string); ok && strings.HasPrefix(s, "\t") && strings.Contains(s, "\n") {
		// The YAML library writes multi-line strings as block scalars, but cannot
		// read a block scalar back whose first line starts with a tab.
		return &yaml.Node{
			Kind:  yaml.ScalarNode,
			Tag:   "!!str",
			Value: s,
			Style: yaml.DoubleQuotedStyle,
		}, nil
	}
	node := &yaml.Node{}
	if err := node.Encode(in); err != nil {
		return nil, err
	}
	return node, nil
}

func (store *Store) treeValueToNode(in interface{}) (*yaml.Node, error) {
	switch in := in.(type) {
	case sops.TreeBranch:
		var mapping = &yaml.Node{}
		mapping.Kind = yaml.MappingNode
		if err := store.appendTreeBranch(in, mapping); err != nil {
			return nil, err
		}
		return mapping, nil
	case []interface{}:
		var sequence = &yaml.Node{}
		sequence.Kind = yaml.SequenceNode
		if err := store.appendSequence(in, sequence); err != nil {
			return nil, err
		}
		return sequence, nil
	default:
		return scalarToNode(in)
	}
}

func (store *Store) appendSequence(in []interface{}, sequence *yaml.Node) error {
	var headComments []string
	var inlineComments []string
	var beginning bool = true
	for _, item := range in {
		if comment, ok := item.(sops.Comment); ok {
			if comment.Inline {
				inlineComments = append(inlineComments, comment.Value)
			} else {
				headComments = append(headComments, comment.Value)
			}
		} else {
			if beginning {
				headComments = store.addCommentsHead(sequence, headComments)
				beginning = false
			}
			itemNode, err := store.treeValueToNode(item)
			if err != nil {
				return err
			}
			headComments = store.addCommentsHead(itemNode, headComments)
			inlineComments = store.addCommentsLine(itemNode, inlineComments)
			sequence.Content = append(sequence.Content, itemNode)
		}
	}
	headComments = append(headComments, inlineComments...)
	if len(headComments) > 0 {
		if beginning {
			store.addCommentsHead(sequence, headComments)
		} else {
			store.addCommentsFoot(sequence.Content[len(sequence.Content)-1], headComments)
		}
	}
	return nil
}

func (store *Store) appendTreeBranch(branch sops.TreeBranch, mapping *yaml.Node) error {
	var headComments []string
	var inlineComments []string
	var beginning bool = true
	for _, item := range branch {
		if comment, ok := item.Key.(sops.Comment); ok {
			if comment.Inline {
				inlineComments = append(inlineComments, comment.Value)
			} else {
				headComments = append(headComments, comment.Value)
			}
		} else {
			if beginning {
				headComments = store.addCommentsHead(mapping, headComments)
				beginning = false
			}
			keyNode, err := scalarToNode(item.Key)
			if err != nil {
				return err
			}
			headComments = store.addCommentsHead(keyNode, headComments)
			valueNode, err := store.treeValueToNode(item.Value)
			if err != nil {
				return err
			}
			inlineComments = store.addCommentsLine(valueNode, inlineComments)
			mapping.Content = append(mapping.Content, keyNode, valueNode)
		}
	}
	headComments = append(headComments, inlineComments...)
	if len(headComments) > 0 {
		if beginning {
			store.addCommentsHead(mapping, headComments)
		} else {
			store.addCommentsFoot(mapping.Content[len(mapping.Content)-2], headComments)
		}
	}
	return nil
}

// LoadEncryptedFile loads the contents of an encrypted yaml file onto a
// sops.Tree runtime object
func (store *Store) LoadEncryptedFile(in []byte) (sops.Tree, error) {
	// Merge keys must not be resolved here. The path of a value is authenticated when the value
	// is decrypted, and the MAC covers all values in the order of the file. Both were computed
	// for the file as it is, so resolving a merge key would make decryption fail.
	branches, err := store.loadFile(in, false)
	if err != nil {
		return sops.Tree{}, err
	}
	branches, metadata, err := stores.ExtractMetadata(branches, stores.MetadataOpts{
		Flatten: stores.MetadataFlattenNone,
	})
	if err != nil {
		return sops.Tree{}, err
	}
	return sops.Tree{
		Branches: branches,
		Metadata: metadata,
	}, nil
}

// LoadPlainFile loads the contents of a plaintext yaml file onto a
// sops.Tree runtime object. YAML merge keys are resolved.
func (store *Store) LoadPlainFile(in []byte) (sops.TreeBranches, error) {
	return store.loadFile(in, true)
}

func (store *Store) loadFile(in []byte, resolveMerges bool) (sops.TreeBranches, error) {
	var branches sops.TreeBranches
	if len(in) > 0 {
		// This is needed to make the yaml-decoder check for uniqueness of keys
		// Can probably be removed when https://github.com/go-yaml/yaml/issues/814 is merged.
		if err := yaml.NewDecoder(bytes.NewReader(in)).Decode(make(map[string]interface{})); err != nil {
			return nil, err
		}
	}
	d := yaml.NewDecoder(bytes.NewReader(in))
	for {
		var data yaml.Node
		err := d.Decode(&data)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("Error unmarshaling input YAML: %s", err)
		}

		branch, err := store.yamlDocumentNodeToTreeBranch(data, resolveMerges)
		if err != nil {
			return nil, fmt.Errorf("Error unmarshaling input YAML: %s", err)
		}
		branches = append(branches, branch)
	}
	return branches, nil
}

func (store *Store) getIndentation() (int, error) {
	if store.config.Indent > 0 {
		return store.config.Indent, nil
	} else if store.config.Indent < 0 {
		return 0, errors.New("YAML Negative indentation not accepted")
	}
	return IndentDefault, nil
}

// EmitEncryptedFile returns the encrypted bytes of the yaml file corresponding to a
// sops.Tree runtime object
func (store *Store) EmitEncryptedFile(in sops.Tree) ([]byte, error) {
	branches, err := stores.SerializeMetadata(in, stores.MetadataOpts{
		Flatten: stores.MetadataFlattenNone,
	})
	if err != nil {
		return nil, fmt.Errorf("Error marshaling metadata: %s", err)
	}
	return store.EmitPlainFile(branches)
}

// EmitPlainFile returns the plaintext bytes of the yaml file corresponding to a
// sops.TreeBranches runtime object
func (store *Store) EmitPlainFile(branches sops.TreeBranches) ([]byte, error) {
	var b bytes.Buffer
	e := yaml.NewEncoder(io.Writer(&b))
	indent, err := store.getIndentation()
	if err != nil {
		return nil, err
	}
	e.SetIndent(indent)
	for _, branch := range branches {
		// Document root
		var doc = yaml.Node{}
		doc.Kind = yaml.DocumentNode
		// Add global mapping
		var mapping = yaml.Node{}
		mapping.Kind = yaml.MappingNode
		// Marshal branch to global mapping node
		if err := store.appendTreeBranch(branch, &mapping); err != nil {
			return nil, fmt.Errorf("Error encoding to YAML: %s", err)
		}
		doc.Content = append(doc.Content, &mapping)
		// Encode YAML
		err := e.Encode(&doc)
		if err != nil {
			return nil, fmt.Errorf("Error encoding to YAML: %s", err)
		}
	}
	e.Close()
	return b.Bytes(), nil
}

// EmitValue returns bytes corresponding to a single encoded value
// in a generic interface{} object
func (store *Store) EmitValue(v interface{}) ([]byte, error) {
	n, err := store.treeValueToNode(v)
	if err != nil {
		return nil, fmt.Errorf("Error encoding to YAML: %s", err)
	}
	return yaml.Marshal(n)
}

// EmitExample returns the bytes corresponding to an example complex tree
func (store *Store) EmitExample() []byte {
	bytes, err := store.EmitPlainFile(stores.ExampleComplexTree.Branches)
	if err != nil {
		panic(err)
	}
	return bytes
}

// HasSopsTopLevelKey checks whether a top-level "sops" key exists.
func (store *Store) HasSopsTopLevelKey(branch sops.TreeBranch) bool {
	return stores.HasSopsTopLevelKey(branch)
}

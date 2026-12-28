package ini //import "github.com/getsops/sops/v3/stores/ini"

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/config"
	"github.com/getsops/sops/v3/stores"
	"gopkg.in/ini.v1"
)

// Store handles storage of ini data.
type Store struct {
	config *config.INIStoreConfig
}

func NewStore(c *config.INIStoreConfig) *Store {
	return &Store{config: c}
}

func (store *Store) Name() string {
	return "ini"
}

func (store Store) encodeTree(branches sops.TreeBranches) ([]byte, error) {
	iniFile := ini.Empty(ini.LoadOptions{
		AllowNonUniqueSections: true,
		AllowShadows:           true,
		// Keep identical repeated values too; they are separate INI entries.
		AllowDuplicateShadowValues: true,
		PreserveEmptyShadowValues:  true,
	})
	iniFile.DeleteSection(ini.DefaultSection)
	for _, branch := range branches {
		for _, item := range branch {
			if _, ok := item.Key.(sops.Comment); ok {
				continue
			}
			section, err := iniFile.NewSection(item.Key.(string))
			if err != nil {
				return nil, fmt.Errorf("Error encoding section %s: %s", item.Key, err)
			}
			itemTree, ok := item.Value.(sops.TreeBranch)
			if !ok {
				return nil, fmt.Errorf("Error encoding section: Section values should always be TreeBranches")
			}

			var lastItem *ini.Key
			lastItemHasComment := false
			for _, keyVal := range itemTree {
				if comment, ok := keyVal.Key.(sops.Comment); ok {
					if lastItem != nil {
						if lastItemHasComment {
							lastItem.Comment += "\n"
						}
						lastItem.Comment += iniComment(comment.Value)
						lastItemHasComment = true
					} else {
						if lastItemHasComment {
							section.Comment += "\n"
						}
						section.Comment += iniComment(comment.Value)
						lastItemHasComment = true
					}
				} else if keyVal.Value == nil {
					return nil, fmt.Errorf("cannot use null values in INI file; offending key %s", keyVal.Key)
				} else if stores.IsComplexValue(keyVal.Value) {
					return nil, fmt.Errorf("cannot use complex value in INI file; offending key %s", keyVal.Key)
				} else {
					key, ok := keyVal.Key.(string)
					if !ok {
						return nil, fmt.Errorf("cannot use non-string keys in INI files; offending key %q", keyVal.Key)
					}
					if !isReadableKey(key) {
						return nil, fmt.Errorf("cannot use key %q in INI file, since it cannot be read back", key)
					}
					lastItem, err = section.NewKey(key, stores.ValToString(keyVal.Value))
					if err != nil {
						return nil, fmt.Errorf("Error encoding key: %s", err)
					}
					lastItemHasComment = false
				}
			}
		}
	}
	var buffer bytes.Buffer
	iniFile.WriteTo(&buffer)
	return buffer.Bytes(), nil
}

// isReadableKey returns whether the INI library can read back a key that it
// wrote. The library quotes a key if it contains a double quote, a delimiter
// (both with backticks), or a backtick (with three double quotes). Without
// quotes, the first character of the key can turn the line into a comment or a
// section, and '-' stands for an auto-incremented key.
func isReadableKey(key string) bool {
	if strings.TrimSpace(key) != key || strings.Contains(key, "\n") {
		return false
	}
	if strings.ContainsAny(key, "\"=:") {
		return !strings.Contains(key, "`")
	}
	return strings.Contains(key, "`") || key != "-" && strings.IndexAny(key, "#;[") != 0
}

// iniComment prepares a comment for the INI library. When writing, the
// library looks at the first character of every comment line, and panics if a
// line is empty. Such lines show up for example when a comment block starts
// with a line that only has a comment character, like ';'.
func iniComment(comment string) string {
	lines := strings.Split(comment, ini.LineBreak)
	for i, line := range lines {
		if line == "" {
			lines[i] = ";"
		} else if i == 0 {
			lines[i] = "; " + line
		}
	}
	return strings.Join(lines, ini.LineBreak)
}

func (store Store) stripCommentChar(comment string) string {
	// Remove comment character + a single optional space.
	if strings.HasPrefix(comment, ";") {
		comment = strings.TrimPrefix(strings.TrimPrefix(comment, ";"), " ")
	} else if strings.HasPrefix(comment, "#") {
		comment = strings.TrimPrefix(strings.TrimPrefix(comment, "#"), " ")
	}
	return comment
}

func (store Store) treeBranchesFromIni(in []byte) (sops.TreeBranches, error) {
	iniFile, err := ini.LoadSources(ini.LoadOptions{
		AllowNonUniqueSections:     true,
		AllowShadows:               true,
		AllowDuplicateShadowValues: true,
		PreserveEmptyShadowValues:  true,
	}, in)
	if err != nil {
		return nil, err
	}
	var branch sops.TreeBranch
	for _, section := range iniFile.Sections() {

		item, err := store.treeItemFromSection(section)
		if err != nil {
			return sops.TreeBranches{branch}, err
		}
		branch = append(branch, item)
	}
	return sops.TreeBranches{branch}, nil
}

func (store Store) treeItemFromSection(section *ini.Section) (sops.TreeItem, error) {
	var sectionItem sops.TreeItem
	sectionItem.Key = section.Name()
	var items sops.TreeBranch

	if section.Comment != "" {
		for _, line := range strings.Split(section.Comment, ini.LineBreak) {
			items = append(items, sops.TreeItem{
				Key: sops.Comment{
					Value: store.stripCommentChar(line),
				},
				Value: nil,
			})
		}
	}

	for _, key := range section.Keys() {
		for _, value := range key.ValueWithShadows() {
			item := sops.TreeItem{Key: key.Name(), Value: value}
			items = append(items, item)
		}
		if key.Comment != "" {
			for _, line := range strings.Split(key.Comment, ini.LineBreak) {
				items = append(items, sops.TreeItem{
					Key: sops.Comment{
						Value: store.stripCommentChar(line),
					},
					Value: nil,
				})
			}
		}
	}
	sectionItem.Value = items
	return sectionItem, nil
}

// LoadEncryptedFile loads encrypted INI file's bytes onto a sops.Tree runtime object
func (store *Store) LoadEncryptedFile(in []byte) (sops.Tree, error) {
	branches, err := store.LoadPlainFile(in)
	if err != nil {
		return sops.Tree{}, err
	}
	branches, metadata, err := stores.ExtractMetadata(branches, stores.MetadataOpts{
		Flatten:        stores.MetadataFlattenBelowTop,
		EscapeNewlines: true,
	})
	if err != nil {
		return sops.Tree{}, err
	}
	return sops.Tree{
		Branches: branches,
		Metadata: metadata,
	}, nil
}

// LoadPlainFile loads a plaintext INI file's bytes onto a sops.TreeBranches runtime object
func (store *Store) LoadPlainFile(in []byte) (sops.TreeBranches, error) {
	branches, err := store.treeBranchesFromIni(in)
	if err != nil {
		return branches, fmt.Errorf("Could not unmarshal input data: %s", err)
	}
	return branches, nil
}

// EmitEncryptedFile returns encrypted INI file bytes corresponding to a sops.Tree
// runtime object
func (store *Store) EmitEncryptedFile(in sops.Tree) ([]byte, error) {
	branches, err := stores.SerializeMetadata(in, stores.MetadataOpts{
		Flatten:        stores.MetadataFlattenBelowTop,
		EscapeNewlines: true,
	})
	if err != nil {
		return nil, fmt.Errorf("Error marshaling metadata: %s", err)
	}
	return store.EmitPlainFile(branches)
}

// EmitPlainFile returns the plaintext INI file bytes corresponding to a sops.TreeBranches object
func (store *Store) EmitPlainFile(in sops.TreeBranches) ([]byte, error) {
	// An extracted section only has keys. Write them without a section name.
	if len(in) == 1 && !hasSection(in[0]) {
		in = sops.TreeBranches{{{Key: ini.DefaultSection, Value: in[0]}}}
	}
	out, err := store.encodeTree(in)
	if err != nil {
		return nil, fmt.Errorf("Error marshaling to INI: %s", err)
	}
	return out, nil
}

func hasSection(branch sops.TreeBranch) bool {
	for _, item := range branch {
		if _, ok := item.Value.(sops.TreeBranch); ok {
			return true
		}
	}
	return false
}

// EmitValue returns a single value encoded in a generic interface{} as bytes
func (store *Store) EmitValue(v interface{}) ([]byte, error) {
	switch v := v.(type) {
	case sops.TreeBranches:
		return store.encodeTree(v)
	case sops.TreeBranch:
		return store.encodeTree(sops.TreeBranches{v})
	case nil:
		return nil, errors.New("the INI store does not support nil/null values")
	default:
		if stores.IsComplexValue(v) {
			return nil, fmt.Errorf("the INI store only supports emitting simple values, got %T", v)
		}
		return []byte(stores.ValToString(v)), nil
	}
}

// EmitExample returns the plaintext INI file bytes corresponding to the SimpleTree example
func (store *Store) EmitExample() []byte {
	bytes, err := store.EmitPlainFile(stores.ExampleSimpleTree.Branches)
	if err != nil {
		panic(err)
	}
	return bytes
}

// HasSopsTopLevelKey checks whether a top-level "sops" key exists.
func (store *Store) HasSopsTopLevelKey(branch sops.TreeBranch) bool {
	return stores.HasSopsTopLevelKey(branch)
}

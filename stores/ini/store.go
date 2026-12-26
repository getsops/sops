package ini //import "github.com/getsops/sops/v3/stores/ini"

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/config"
	"github.com/getsops/sops/v3/stores"
	"gopkg.in/ini.v1"
)

const (
	// This is a random string of characters. No lower-case letters must be used!
	defaultSectionName = "AH8OFMYD6CRGCFIKDAIEPUTHRA1JVQVPQ3B2TTJFIUQEZLGP1LEXTXRTNI9BN6XKBY1IRC"
	// The name of the default section that gopkg.in/ini.v1 is using
	oldDefaultSectionName = "DEFAULT"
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

type acceptSectionName func(sectionName string) bool

// getDefaultSectionName returns an acceptable default section name that consists
// out of random digits and upper-case letters.
func getDefaultSectionName(accept acceptSectionName) string {
	// Since go-ini isn't thread-safe, we prefer our fixed default name.
	if accept(defaultSectionName) {
		return defaultSectionName
	}
	// Only if that one is not acceptable we'll try random candidates.
	for {
		candidate := strings.ToUpper(rand.Text())
		if accept(candidate) {
			return candidate
		}
	}
}

type sectionEncoder struct {
	section            *ini.Section
	lastItem           *ini.Key
	lastItemHasComment bool
	hasContent         bool
}

func newSectionEncoder(section *ini.Section) *sectionEncoder {
	return &sectionEncoder{
		section:            section,
		lastItem:           nil,
		lastItemHasComment: false,
		hasContent:         false,
	}
}

func (se *sectionEncoder) addTreeItem(item sops.TreeItem) error {
	se.hasContent = true
	if comment, ok := item.Key.(sops.Comment); ok {
		if se.lastItem != nil {
			if se.lastItemHasComment {
				se.lastItem.Comment += "\n"
			}
			se.lastItem.Comment += iniComment(comment.Value)
			se.lastItemHasComment = true
		} else {
			if se.lastItemHasComment {
				se.section.Comment += "\n"
			}
			se.section.Comment += iniComment(comment.Value)
			se.lastItemHasComment = true
		}
		return nil
	}
	key, ok := item.Key.(string)
	if !ok {
		return fmt.Errorf("Error encoding key %q: all keys must be strings, got %T", item.Key, item.Key)
	}
	var err error
	se.lastItem, err = se.section.NewKey(key, stores.ValToString(item.Value))
	if err != nil {
		return fmt.Errorf("Error encoding key: %s", err)
	}
	se.lastItemHasComment = false
	return nil
}

func (store Store) encodeTree(branches sops.TreeBranches) ([]byte, error) {
	dsn := getDefaultSectionName(func(name string) bool {
		for _, branch := range branches {
			for _, item := range branch {
				if _, ok := item.Key.(sops.Comment); ok {
					continue
				}
				// For some reason go-ini checks the upper-case version of a section name
				// against the default section name...
				if key, ok := item.Key.(string); ok && strings.ToUpper(key) == name {
					return false
				}
			}
		}
		return true
	})
	ini.DefaultSection = dsn
	iniFile := ini.Empty(ini.LoadOptions{
		AllowNonUniqueSections: true,
		AllowShadows:           true,
		// Keep identical repeated values too; they are separate INI entries.
		AllowDuplicateShadowValues: true,
		PreserveEmptyShadowValues:  true,
	})
	dse := newSectionEncoder(iniFile.Section(dsn))
	for _, branch := range branches {
		for _, item := range branch {
			if _, ok := item.Key.(sops.Comment); ok {
				err := dse.addTreeItem(item)
				if err != nil {
					return nil, err
				}
				continue
			}
			itemTree, ok := item.Value.(sops.TreeBranch)
			if !ok {
				err := dse.addTreeItem(item)
				if err != nil {
					return nil, err
				}
				continue
			}
			key, ok := item.Key.(string)
			if !ok {
				return nil, fmt.Errorf("Error encoding key %q: all keys must be strings, got %T", item.Key, item.Key)
			}
			section, err := iniFile.NewSection(key)
			if err != nil {
				return nil, fmt.Errorf("Error encoding section %s: %s", key, err)
			}

			se := newSectionEncoder(section)
			for _, keyVal := range itemTree {
				err := se.addTreeItem(keyVal)
				if err != nil {
					return nil, err
				}
			}
		}
	}
	if !dse.hasContent {
		iniFile.DeleteSection(dsn)
	}
	var buffer bytes.Buffer
	iniFile.WriteTo(&buffer)
	return buffer.Bytes(), nil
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

func (store Store) iniFromTreeBranches(branches sops.TreeBranches) ([]byte, error) {
	return store.encodeTree(branches)
}

func (store Store) treeBranchesFromIni(in []byte) (sops.TreeBranches, error) {
	dsn := getDefaultSectionName(func(name string) bool {
		return !bytes.Contains(in, []byte(name))
	})
	ini.DefaultSection = dsn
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
		items, err := store.treeBranchFromSection(section)
		if err != nil {
			return sops.TreeBranches{branch}, err
		}
		if section.Name() == dsn {
			branch = append(branch, items...)
		} else {
			branch = append(branch, sops.TreeItem{
				Key:   section.Name(),
				Value: items,
			})
		}
	}
	return sops.TreeBranches{branch}, nil
}

func (store Store) treeBranchFromSection(section *ini.Section) (sops.TreeBranch, error) {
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
	return items, nil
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
	out, err := store.iniFromTreeBranches(in)
	if err != nil {
		return nil, fmt.Errorf("Error marshaling to INI: %s", err)
	}
	return out, nil
}

func (store Store) encodeValue(v interface{}) ([]byte, error) {
	switch v := v.(type) {
	case sops.TreeBranches:
		return store.encodeTree(v)
	default:
		return json.Marshal(v)
	}
}

// EmitValue returns a single value encoded in a generic interface{} as bytes
func (store *Store) EmitValue(v interface{}) ([]byte, error) {
	return store.encodeValue(v)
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

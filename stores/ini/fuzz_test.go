package ini

import (
	"strings"
	"testing"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/config"
)

// unwritableKey reports a key that holds a backtick and a delimiter: go-ini
// writes such a key between backticks, which it cannot read back.
func unwritableKey(branches sops.TreeBranches) bool {
	for _, branch := range branches {
		for _, section := range branch {
			keys, _ := section.Value.(sops.TreeBranch)
			for _, item := range keys {
				k, _ := item.Key.(string)
				if strings.Contains(k, "`") && strings.ContainsAny(k, "=:") {
					return true
				}
			}
		}
	}
	return false
}

// FuzzLoadPlainFile checks that a file the store loads can be written and
// loaded again.
func FuzzLoadPlainFile(f *testing.F) {
	f.Add([]byte("[s]\na = 1\n; c\nb = x\n"))
	store := NewStore(&config.INIStoreConfig{})
	f.Fuzz(func(t *testing.T, in []byte) {
		branches, err := store.LoadPlainFile(in)
		if err != nil || unwritableKey(branches) {
			return
		}
		out, err := store.EmitPlainFile(branches)
		if err != nil {
			t.Fatalf("emit after load: %v", err)
		}
		if _, err := store.LoadPlainFile(out); err != nil {
			t.Fatalf("emitted file does not load: %v\nin:  %q\nout: %q", err, in, out)
		}
	})
}

// FuzzLoadEncryptedFile checks that LoadEncryptedFile does not panic. It
// parses files that tools such as Flux read from Git.
func FuzzLoadEncryptedFile(f *testing.F) {
	f.Add([]byte("[s]\na = 1\n[sops]\nversion = 3.9.0\n"))
	store := NewStore(&config.INIStoreConfig{})
	f.Fuzz(func(t *testing.T, in []byte) {
		_, _ = store.LoadEncryptedFile(in)
	})
}

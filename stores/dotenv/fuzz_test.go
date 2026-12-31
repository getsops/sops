package dotenv

import (
	"strings"
	"testing"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/config"
)

// FuzzLoadPlainFile checks that a file the store loads can be written and
// loaded again. Keys that contain a carriage return are the exception: the
// store loads them, but refuses to write them.
func FuzzLoadPlainFile(f *testing.F) {
	f.Add([]byte("A=1\n#c\nB=two\n"))
	f.Add([]byte("A\rB=1\n"))
	store := NewStore(&config.DotenvStoreConfig{})
	f.Fuzz(func(t *testing.T, in []byte) {
		branches, err := store.LoadPlainFile(in)
		if err != nil {
			return
		}
		out, err := store.EmitPlainFile(branches)
		if hasCarriageReturnKey(branches) {
			if err == nil {
				t.Fatalf("emitted a key that contains a carriage return: %q", out)
			}
			return
		}
		if err != nil {
			t.Fatalf("emit after load: %v", err)
		}
		if _, err := store.LoadPlainFile(out); err != nil {
			t.Fatalf("emitted file does not load: %v\nin:  %q\nout: %q", err, in, out)
		}
	})
}

func hasCarriageReturnKey(branches sops.TreeBranches) bool {
	for _, branch := range branches {
		for _, item := range branch {
			if key, ok := item.Key.(string); ok && strings.Contains(key, "\r") {
				return true
			}
		}
	}
	return false
}

// FuzzLoadEncryptedFile checks that LoadEncryptedFile does not panic. It
// parses files that tools such as Flux read from Git.
func FuzzLoadEncryptedFile(f *testing.F) {
	f.Add([]byte("A=1\nsops_version=3.9.0\nsops_mac=x\n"))
	store := NewStore(&config.DotenvStoreConfig{})
	f.Fuzz(func(t *testing.T, in []byte) {
		_, _ = store.LoadEncryptedFile(in)
	})
}

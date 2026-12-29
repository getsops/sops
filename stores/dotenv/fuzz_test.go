package dotenv

import (
	"testing"

	"github.com/getsops/sops/v3/config"
)

// FuzzLoadPlainFile checks that a file the store loads can be written and
// loaded again.
func FuzzLoadPlainFile(f *testing.F) {
	f.Add([]byte("A=1\n#c\nB=two\n"))
	store := NewStore(&config.DotenvStoreConfig{})
	f.Fuzz(func(t *testing.T, in []byte) {
		branches, err := store.LoadPlainFile(in)
		if err != nil {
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
	f.Add([]byte("A=1\nsops_version=3.9.0\nsops_mac=x\n"))
	store := NewStore(&config.DotenvStoreConfig{})
	f.Fuzz(func(t *testing.T, in []byte) {
		_, _ = store.LoadEncryptedFile(in)
	})
}

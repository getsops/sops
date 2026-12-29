package json

import (
	"testing"

	"github.com/getsops/sops/v3/config"
)

// FuzzLoadPlainFile checks that a file the store loads can be written and
// loaded again.
func FuzzLoadPlainFile(f *testing.F) {
	f.Add([]byte(`{"a":[1,"b",{"c":null}],"d":1.5}`))
	store := NewStore(&config.JSONStoreConfig{})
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
	f.Add([]byte(`{"a":1,"sops":{"version":"3.9.0","mac":"x","age":[{"recipient":"r","enc":"e"}]}}`))
	store := NewStore(&config.JSONStoreConfig{})
	f.Fuzz(func(t *testing.T, in []byte) {
		_, _ = store.LoadEncryptedFile(in)
	})
}

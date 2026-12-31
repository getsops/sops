package yaml

import (
	"testing"

	"github.com/getsops/sops/v3/config"
)

// FuzzLoadEncryptedFile checks that LoadEncryptedFile does not panic. It
// parses files that tools such as Flux read from Git.
//
// There is no plain round-trip target for YAML: keys such as 0 and 00 load as
// the same integer, which cannot be written back, and encryption rejects
// non-string keys anyway.
func FuzzLoadEncryptedFile(f *testing.F) {
	f.Add([]byte("a: 1\nsops:\n  version: 3.9.0\n  mac: x\n  shamir_threshold: 2\n  age:\n    - recipient: r\n      enc: e\n"))
	store := NewStore(&config.YAMLStoreConfig{})
	f.Fuzz(func(t *testing.T, in []byte) {
		_, _ = store.LoadEncryptedFile(in)
	})
}

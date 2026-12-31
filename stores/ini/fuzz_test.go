package ini

import (
	"regexp"
	"strings"
	"testing"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/config"
)

var plainKey = regexp.MustCompile(`^\w[\w .-]*$`)

// writable reports whether go-ini can read back what it writes for branches.
// It writes most keys as they are, even if that makes the line a comment or a
// section, does not escape quotes, and reads a backslash at the end of a value
// as a line continuation.
func writable(branches sops.TreeBranches) bool {
	for _, branch := range branches {
		for _, section := range branch {
			items, _ := section.Value.(sops.TreeBranch)
			for _, item := range items {
				if _, ok := item.Key.(sops.Comment); ok {
					continue
				}
				key, _ := item.Key.(string)
				value, _ := item.Value.(string)
				if !plainKey.MatchString(key) || strings.ContainsAny(value, "\"`") || strings.HasSuffix(value, "\\") {
					return false
				}
			}
		}
	}
	return true
}

// FuzzLoadPlainFile checks that a file the store loads can be written and
// loaded again.
func FuzzLoadPlainFile(f *testing.F) {
	f.Add([]byte("[s]\na = 1\n; c\nb = x\n"))
	f.Add([]byte("-=`\n`"))
	f.Add([]byte("0=`\"\"\"\n`"))
	f.Add([]byte(" \xff\xfe:"))
	store := NewStore(&config.INIStoreConfig{})
	f.Fuzz(func(t *testing.T, in []byte) {
		branches, err := store.LoadPlainFile(in)
		if err != nil || !writable(branches) {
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

package stores_test

import (
	"strings"
	"testing"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/aes"
	"github.com/getsops/sops/v3/config"
	"github.com/getsops/sops/v3/stores/dotenv"
	"github.com/getsops/sops/v3/stores/ini"
	"github.com/getsops/sops/v3/stores/json"
	"github.com/getsops/sops/v3/stores/yaml"
)

type store interface {
	LoadPlainFile([]byte) (sops.TreeBranches, error)
	EmitPlainFile(sops.TreeBranches) ([]byte, error)
	LoadEncryptedFile([]byte) (sops.Tree, error)
}

// plain checks that a file the store loads can be written and loaded again.
// YAML is left out: keys such as 0 and 00 load as the same integer, which
// cannot be written back, and encryption rejects non-string keys anyway.
func plain(f *testing.F, s store, skip func(sops.TreeBranches) bool, seeds ...string) {
	for _, seed := range seeds {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		branches, err := s.LoadPlainFile(in)
		if err != nil || (skip != nil && skip(branches)) {
			return
		}
		out, err := s.EmitPlainFile(branches)
		if err != nil {
			t.Fatalf("emit after load: %v", err)
		}
		if _, err := s.LoadPlainFile(out); err != nil {
			t.Fatalf("emitted file does not load: %v\nin:  %q\nout: %q", err, in, out)
		}
	})
}

// encrypted feeds arbitrary bytes to LoadEncryptedFile, which parses files
// that tools such as Flux read from Git.
func encrypted(f *testing.F, s store, seeds ...string) {
	for _, seed := range seeds {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		_, _ = s.LoadEncryptedFile(in)
	})
}

func FuzzDotenvPlain(f *testing.F) {
	plain(f, dotenv.NewStore(&config.DotenvStoreConfig{}), nil, "A=1\n#c\nB=two\n")
}

// unwritableINIKey reports a key that holds a backtick and a delimiter: go-ini
// writes such a key between backticks, which it cannot read back.
func unwritableINIKey(branches sops.TreeBranches) bool {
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

func FuzzINIPlain(f *testing.F) {
	plain(f, ini.NewStore(&config.INIStoreConfig{}), unwritableINIKey, "[s]\na = 1\n; c\nb = x\n")
}
func FuzzJSONPlain(f *testing.F) {
	plain(f, json.NewStore(&config.JSONStoreConfig{}), nil, `{"a":[1,"b",{"c":null}],"d":1.5}`)
}

func FuzzDotenvEncrypted(f *testing.F) {
	encrypted(f, dotenv.NewStore(&config.DotenvStoreConfig{}), "A=1\nsops_version=3.9.0\nsops_mac=x\n")
}
func FuzzINIEncrypted(f *testing.F) {
	encrypted(f, ini.NewStore(&config.INIStoreConfig{}), "[s]\na = 1\n[sops]\nversion = 3.9.0\n")
}
func FuzzJSONEncrypted(f *testing.F) {
	encrypted(f, json.NewStore(&config.JSONStoreConfig{}), `{"a":1,"sops":{"version":"3.9.0","mac":"x","age":[{"recipient":"r","enc":"e"}]}}`)
}
func FuzzYAMLEncrypted(f *testing.F) {
	encrypted(f, yaml.NewStore(&config.YAMLStoreConfig{}), "a: 1\nsops:\n  version: 3.9.0\n  mac: x\n  shamir_threshold: 2\n  age:\n    - recipient: r\n      enc: e\n")
}

func FuzzAESDecrypt(f *testing.F) {
	f.Add("ENC[AES256_GCM,data:AAAA,iv:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=,tag:AAAAAAAAAAAAAAAAAAAAAA==,type:str]", []byte("0123456789abcdef0123456789abcdef"))
	f.Fuzz(func(t *testing.T, value string, key []byte) {
		_, _ = aes.NewCipher().Decrypt(value, key, "a:")
	})
}

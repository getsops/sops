package aes

import "testing"

// FuzzDecrypt checks that Decrypt does not panic on arbitrary values and keys.
func FuzzDecrypt(f *testing.F) {
	f.Add("ENC[AES256_GCM,data:AAAA,iv:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=,tag:AAAAAAAAAAAAAAAAAAAAAA==,type:str]", []byte("0123456789abcdef0123456789abcdef"))
	f.Fuzz(func(t *testing.T, value string, key []byte) {
		_, _ = NewCipher().Decrypt(value, key, "a:")
	})
}

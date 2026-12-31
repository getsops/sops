package aes

import (
	"bytes"
	cryptoaes "crypto/aes"
	cryptocipher "crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"testing/quick"
	"time"

	"github.com/getsops/sops/v3"
	"github.com/stretchr/testify/assert"
)

func TestDecrypt(t *testing.T) {
	expected := "foo"
	key := []byte(strings.Repeat("f", 32))
	message := `ENC[AES256_GCM,data:oYyi,iv:MyIDYbT718JRr11QtBkcj3Dwm4k1aCGZBVeZf0EyV8o=,tag:t5z2Z023Up0kxwCgw1gNxg==,type:str]`
	decryption, err := NewCipher().Decrypt(message, key, "bar:")
	if err != nil {
		t.Errorf("%s", err)
	}
	if decryption != expected {
		t.Errorf("Decrypt(\"%s\", \"%s\") == \"%s\", expected %s", message, key, decryption, expected)
	}
}

func TestDecryptInvalidAad(t *testing.T) {
	message := `ENC[AES256_GCM,data:oYyi,iv:MyIDYbT718JRr11QtBkcj3Dwm4k1aCGZBVeZf0EyV8o=,tag:t5z2Z023Up0kxwCgw1gNxg==,type:str]`
	_, err := NewCipher().Decrypt(message, []byte(strings.Repeat("f", 32)), "")
	if err == nil {
		t.Errorf("Decrypting with an invalid AAC should fail")
	}
}

func TestRoundtripString(t *testing.T) {
	f := func(x, aad string) bool {
		key := make([]byte, 32)
		rand.Read(key)
		s, err := NewCipher().Encrypt(x, key, aad)
		if err != nil {
			log.Println(err)
			return false
		}
		d, err := NewCipher().Decrypt(s, key, aad)
		if err != nil {
			return false
		}
		return x == d
	}
	if err := quick.Check(f, nil); err != nil {
		t.Error(err)
	}
}

func TestRoundtripFloat(t *testing.T) {
	key := []byte(strings.Repeat("f", 32))
	f := func(x float64) bool {
		s, err := NewCipher().Encrypt(x, key, "")
		if err != nil {
			log.Println(err)
			return false
		}
		d, err := NewCipher().Decrypt(s, key, "")
		if err != nil {
			return false
		}
		return x == d
	}
	if err := quick.Check(f, nil); err != nil {
		t.Error(err)
	}
}

func TestRoundtripInt(t *testing.T) {
	key := []byte(strings.Repeat("f", 32))
	f := func(x int) bool {
		s, err := NewCipher().Encrypt(x, key, "")
		if err != nil {
			log.Println(err)
			return false
		}
		d, err := NewCipher().Decrypt(s, key, "")
		if err != nil {
			return false
		}
		return x == d
	}
	if err := quick.Check(f, nil); err != nil {
		t.Error(err)
	}
}

func TestRoundtripBool(t *testing.T) {
	key := []byte(strings.Repeat("f", 32))
	f := func(x bool) bool {
		s, err := NewCipher().Encrypt(x, key, "")
		if err != nil {
			log.Println(err)
			return false
		}
		d, err := NewCipher().Decrypt(s, key, "")
		if err != nil {
			return false
		}
		return x == d
	}
	if err := quick.Check(f, nil); err != nil {
		t.Error(err)
	}
}

func TestRoundtripTime(t *testing.T) {
	key := []byte(strings.Repeat("f", 32))
	parsedTime, err := time.Parse(time.RFC3339, "2006-01-02T15:04:05+07:00")
	assert.Nil(t, err)
	loc := time.FixedZone("", 12300) // offset must be divisible by 60, otherwise won't survive a round-trip
	values := []time.Time{
		time.UnixMilli(0).In(time.UTC),
		time.UnixMilli(123456).In(time.UTC),
		time.UnixMilli(123456).In(loc),
		time.UnixMilli(123456789).In(time.UTC),
		time.UnixMilli(123456789).In(loc),
		time.UnixMilli(1234567890).In(time.UTC),
		time.UnixMilli(1234567890).In(loc),
		parsedTime,
	}
	for _, value := range values {
		s, err := NewCipher().Encrypt(value, key, "foo")
		assert.Nil(t, err)
		if err != nil {
			continue
		}
		d, err := NewCipher().Decrypt(s, key, "foo")
		assert.Nil(t, err)
		if err != nil {
			continue
		}
		assert.Equal(t, value, d)
	}
}

func TestEncryptEmptyComment(t *testing.T) {
	key := []byte(strings.Repeat("f", 32))
	s, err := NewCipher().Encrypt(sops.Comment{}, key, "")
	assert.Nil(t, err)
	assert.Equal(t, "", s)
}

func TestDecryptEmptyValue(t *testing.T) {
	key := []byte(strings.Repeat("f", 32))
	s, err := NewCipher().Decrypt("", key, "")
	assert.Nil(t, err)
	assert.Equal(t, "", s)
}

// This test would belong more in sops_test.go, but from there we cannot access
// the aes package to get a cipher which can actually handle time.Time objects.
func TestTimestamps(t *testing.T) {
	unixTime := time.UnixMilli(123456789).In(time.UTC)
	parsedTime, err := time.Parse(time.RFC3339, "2006-01-02T15:04:05+07:00")
	assert.Nil(t, err)
	branches := sops.TreeBranches{
		sops.TreeBranch{
			sops.TreeItem{
				Key:   "foo",
				Value: unixTime,
			},
			sops.TreeItem{
				Key: "bar",
				Value: sops.TreeBranch{
					sops.TreeItem{
						Key:   "foo",
						Value: parsedTime,
					},
				},
			},
		},
	}
	tree := sops.Tree{Branches: branches, Metadata: sops.Metadata{UnencryptedSuffix: "_unencrypted"}}
	expected := sops.TreeBranch{
		sops.TreeItem{
			Key:   "foo",
			Value: unixTime,
		},
		sops.TreeItem{
			Key: "bar",
			Value: sops.TreeBranch{
				sops.TreeItem{
					Key:   "foo",
					Value: parsedTime,
				},
			},
		},
	}
	cipher := NewCipher()
	_, err = tree.Encrypt(bytes.Repeat([]byte("f"), 32), cipher)
	if err != nil {
		t.Errorf("Encrypting the tree failed: %s", err)
	}
	if reflect.DeepEqual(tree.Branches[0], expected) {
		t.Errorf("Trees do match: \ngot \t\t%+v,\n not expected \t\t%+v", tree.Branches[0], expected)
	}
	_, err = tree.Decrypt(bytes.Repeat([]byte("f"), 32), cipher)
	if err != nil {
		t.Errorf("Decrypting the tree failed: %s", err)
	}
	assert.Equal(t, tree.Branches[0][0].Value, unixTime)
	assert.Equal(t, tree.Branches[0], expected)
	if !reflect.DeepEqual(tree.Branches[0], expected) {
		t.Errorf("Trees don't match: \ngot\t\t\t%+v,\nexpected\t\t%+v", tree.Branches[0], expected)
	}
}

func TestReencryptNonDefaultNonceSize(t *testing.T) {
	key := []byte(strings.Repeat("k", 32))
	plaintext := "secret-value"
	aad := "foo:"

	for _, ivLen := range []int{12, 16} {
		t.Run(fmt.Sprintf("iv-%d", ivLen), func(t *testing.T) {
			block, err := cryptoaes.NewCipher(key)
			assert.NoError(t, err)
			gcm, err := cryptocipher.NewGCMWithNonceSize(block, ivLen)
			assert.NoError(t, err)

			iv := bytes.Repeat([]byte{byte(ivLen)}, ivLen)
			sealed := gcm.Seal(nil, iv, []byte(plaintext), []byte(aad))
			ct := fmt.Sprintf("ENC[AES256_GCM,data:%s,iv:%s,tag:%s,type:str]",
				base64.StdEncoding.EncodeToString(sealed[:len(sealed)-cryptoaes.BlockSize]),
				base64.StdEncoding.EncodeToString(iv),
				base64.StdEncoding.EncodeToString(sealed[len(sealed)-cryptoaes.BlockSize:]))

			c := NewCipher()
			dec, err := c.Decrypt(ct, key, aad)
			assert.NoError(t, err)
			assert.Equal(t, plaintext, dec)

			reenc, err := c.Encrypt(dec, key, aad)
			assert.NoError(t, err)
			assert.NotEqual(t, ct, reenc)

			parsed, err := parse(reenc)
			assert.NoError(t, err)
			assert.Equal(t, nonceSize, len(parsed.iv))

			dec2, err := NewCipher().Decrypt(reenc, key, aad)
			assert.NoError(t, err)
			assert.Equal(t, plaintext, dec2)
		})
	}
}

func TestParse(t *testing.T) {
	value, err := parse("ENC[AES256_GCM,data:YQ==,iv:Yg==,tag:Yw==,type:str]")
	assert.NoError(t, err)
	assert.Equal(t, &encryptedValue{data: []byte("a"), iv: []byte("b"), tag: []byte("c"), datatype: "str"}, value)

	for _, value := range []string{
		"foo",
		"ENC[AES256_GCM,data:YQ==,iv:Yg==,tag:Yw==,type:str",
		"ENC[AES256_GCM,data:YQ==,iv:Yg==,tag:Yw==,type:]",
		"ENC[AES256_GCM,data:,iv:Yg==,tag:Yw==,type:str]",
		"ENC[AES256_GCM,data:YQ==,tag:Yw==,iv:Yg==,type:str]",
		"ENC[AES256_GCM,data:YQ==,iv:Yg==,type:str]",
		"ENC[AES256_GCM,data:YQ\n==,iv:Yg==,tag:Yw==,type:str]",
		" ENC[AES256_GCM,data:YQ==,iv:Yg==,tag:Yw==,type:str]",
	} {
		_, err := parse(value)
		assert.ErrorContains(t, err, "does not match sops' data format", value)
	}
}

func TestDecryptParseErrorDoesNotStash(t *testing.T) {
	key := []byte(strings.Repeat("f", 32))

	block, err := cryptoaes.NewCipher(key)
	assert.NoError(t, err)
	gcm, err := cryptocipher.NewGCMWithNonceSize(block, nonceSize)
	assert.NoError(t, err)
	iv := bytes.Repeat([]byte{0x42}, nonceSize)
	sealed := gcm.Seal(nil, iv, []byte("not-an-int"), []byte("n:"))
	badIntCT := fmt.Sprintf("ENC[AES256_GCM,data:%s,iv:%s,tag:%s,type:int]",
		base64.StdEncoding.EncodeToString(sealed[:len(sealed)-cryptoaes.BlockSize]),
		base64.StdEncoding.EncodeToString(iv),
		base64.StdEncoding.EncodeToString(sealed[len(sealed)-cryptoaes.BlockSize:]))

	c := NewCipher()
	_, err = c.Decrypt(badIntCT, key, "n:")
	assert.Error(t, err)
	assert.Empty(t, c.stash)
}

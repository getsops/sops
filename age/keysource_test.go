package age

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	// mockRecipient is a mock age recipient, it matches mockIdentity.
	mockRecipient string = "age1lzd99uklcjnc0e7d860axevet2cz99ce9pq6tzuzd05l5nr28ams36nvun"
	// mockTagRecipient is a mock age tagged recipient.
	mockTagRecipient string = "age1tag1qv0h7q4p5zr5g0cy8rduxr8twtjgu2td4ufsyjgmrgm4zv655fk2v24507v"
	// mockIdentity is a mock age identity.
	mockIdentity string = "AGE-SECRET-KEY-1G0Q5K9TV4REQ3ZSQRMTMG8NSWQGYT0T7TZ33RAZEE0GZYVZN0APSU24RK7"
	// mockHybridIdentity is a mock post-quantum age identity using a hybrid ML-KEM-768 KEM.
	mockHybridIdentity string = "AGE-SECRET-KEY-PQ-1JPDDEMSK6G9MG0VNJRSA0QKZ05CF4H6TK50YZGDKZKTRGC5Z7KEQUDUPG6"
	// mockOtherIdentity is another mock age identity.
	mockOtherIdentity string = "AGE-SECRET-KEY-1432K5YRNSC44GC4986NXMX6GVZ52WTMT9C79CLUVWYY4DKDHD5JSNDP4MC"
	// mockEncryptedKey equals to mockEncryptedKeyPlain when decrypted with mockIdentity.
	mockEncryptedKey string = `-----BEGIN AGE ENCRYPTED FILE-----
YWdlLWVuY3J5cHRpb24ub3JnL3YxCi0+IFgyNTUxOSBvY2t2NkdLUGRvY3l2OGNy
MVJWcUhCOEZrUG8yeCtnRnhxL0I5NFk4YjJFCmE4SVQ3MEdyZkFqRWpSa2F0NVhF
VDUybzBxdS9nSGpHSVRVMUI0UEVqZkkKLS0tIGJjeGhNQ0Y5L2VZRVVYSm90djFF
bzdnQ3UwTGljMmtrbWNMV1MxYkFzUFUK4xjOZOTGdcbzuwUY/zeBXhcF+Md3e5PQ
EylloI7MNGbadPGb
-----END AGE ENCRYPTED FILE-----`
	// mockEncryptedKeyPlain is the plain value of mockEncryptedKey.
	mockEncryptedKeyPlain string = "data"
	// passphrase used to encrypt age identity.
	mockIdentityPassphrase string = "passphrase"
	mockEncryptedIdentity  string = `-----BEGIN AGE ENCRYPTED FILE-----
YWdlLWVuY3J5cHRpb24ub3JnL3YxCi0+IHNjcnlwdCBMN2FXZW9xSFViYjdNeW5D
dy9iSHFnIDE4Ck9zV0ZoNldmci9rL3VXd3BtZmQvK3VZWEpBQjdhZ0UrcmhqR2lF
YThFMzAKLS0tIGVEQ0xwODI1TlNYeHNHaHZKWHoyLzYwMTMvTGhaZG1oa203cSs0
VUpBL1kKsaTnt+H/z8mkL21UYKIt3YMpWSV/oYqTm1cSSUnF9InZEYU9HndK9rc8
ni+MTJCmYf4mgvvGPMf7oIQvs6ijaTdlQb+zeQsL4eif20w+CWgvPNrS6iXUIs8W
w5/fHsxwmrkG96nDkMErJKhmjmLpC+YdbiMe6P/KIpas09m08RTIqcz7ua0Xm3ey
ndU+8ILJOhcnWV55W43nTw/UUFse7f+qY61n7kcd1sGd7ZfSEdEIqS3K2vEtA3ER
fn0s3cyXVEBxL9OZqcAk45bCFVOl13Fp/DBfquHEjvAyeg0=
-----END AGE ENCRYPTED FILE-----`
	// mockSshRecipient is a mock age ssh recipient, it matches mockSshIdentity
	mockSshRecipient string = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAID+Wi8WZw2bXfBpcs/WECttCzP39OkenS6pHWHWGFJvN Test"
	// mockSshIdentity is a mock age identity based on an OpenSSH private key (ed25519)
	mockSshIdentity string = `-----BEGIN OPENSSH PRIVATE KEY-----
b3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAAEbm9uZQAAAAAAAAABAAAAMwAAAAtzc2gtZW
QyNTUxOQAAACA/lovFmcNm13waXLP1hArbQsz9/TpHp0uqR1h1hhSbzQAAAIgCXDMIAlwz
CAAAAAtzc2gtZWQyNTUxOQAAACA/lovFmcNm13waXLP1hArbQsz9/TpHp0uqR1h1hhSbzQ
AAAEBJdWTJ8dC0OnMcwy4gQ96sp6KG8GE9EiyhFGhKldKiST+Wi8WZw2bXfBpcs/WECttC
zP39OkenS6pHWHWGFJvNAAAABFRlc3QB
-----END OPENSSH PRIVATE KEY-----`
	mockEncryptedSshKey string = `-----BEGIN AGE ENCRYPTED FILE-----
YWdlLWVuY3J5cHRpb24ub3JnL3YxCi0+IHNzaC1lZDI1NTE5IDJjd0R4dyB2R3Ns
VUNHaXBiTEJaNU5BMFFQZUpCYWJqODFyTTZ4WWZoRVpUd2M2aTBFCkduUFJHb1U2
K3RqWVQrLzE4anZKZ3h2T3c2MFpZTHlGaHprcElXenByWTAKLS0tIG56MHFSZERl
em9PWmRMMTY4aytYTnVZN04yeER5Z2E3TWxWT3JTZWR2ekUKp/HZLy4MzQqoszGk
+P0hSPPNhOhvFwv4AqCw1+A+WyeHGQPq
-----END AGE ENCRYPTED FILE-----`
)

func captureAgeLogs(t *testing.T) *test.Hook {
	t.Helper()

	originalHooks := log.Hooks
	originalLevel := log.GetLevel()
	originalOutput := log.Out

	log.Hooks = make(logrus.LevelHooks)
	hook := test.NewLocal(log)
	log.SetLevel(logrus.InfoLevel)
	log.SetOutput(io.Discard)

	t.Cleanup(func() {
		log.Hooks = originalHooks
		log.SetLevel(originalLevel)
		log.SetOutput(originalOutput)
	})

	return hook
}

func TestMasterKeysFromRecipients(t *testing.T) {
	const otherRecipient = "age1tmaae3ld5vpevmsh5yacsauzx8jetg300mpvc4ugp5zr5l6ssq9sla97ep"

	t.Run("recipient", func(t *testing.T) {
		got, err := MasterKeysFromRecipients(mockRecipient)
		assert.NoError(t, err)

		assert.Len(t, got, 1)
		assert.Equal(t, got[0].Recipient, mockRecipient)
	})

	t.Run("recipient-ssh", func(t *testing.T) {
		got, err := MasterKeysFromRecipients(mockSshRecipient)
		assert.NoError(t, err)

		assert.Len(t, got, 1)
		assert.Equal(t, got[0].Recipient, mockSshRecipient)
	})

	t.Run("recipients", func(t *testing.T) {
		got, err := MasterKeysFromRecipients(mockRecipient + "," + otherRecipient + "," + mockSshRecipient)
		assert.NoError(t, err)

		assert.Len(t, got, 3)
		assert.Equal(t, got[0].Recipient, mockRecipient)
		assert.Equal(t, got[1].Recipient, otherRecipient)
		assert.Equal(t, got[2].Recipient, mockSshRecipient)
	})

	t.Run("leading and trailing spaces", func(t *testing.T) {
		got, err := MasterKeysFromRecipients("   " + mockRecipient + "   ,   " + otherRecipient + " ,  " + mockSshRecipient + "     ")
		assert.NoError(t, err)

		assert.Len(t, got, 3)
		assert.Equal(t, got[0].Recipient, mockRecipient)
		assert.Equal(t, got[1].Recipient, otherRecipient)
		assert.Equal(t, got[2].Recipient, mockSshRecipient)
	})

	t.Run("empty items", func(t *testing.T) {
		got, err := MasterKeysFromRecipients(mockRecipient + ", ," + otherRecipient + ",")
		assert.NoError(t, err)

		assert.Len(t, got, 2)
		assert.Equal(t, got[0].Recipient, mockRecipient)
		assert.Equal(t, got[1].Recipient, otherRecipient)
	})

	t.Run("empty", func(t *testing.T) {
		got, err := MasterKeysFromRecipients("")
		assert.NoError(t, err)
		assert.Len(t, got, 0)
	})
}

func TestMasterKeyFromRecipient(t *testing.T) {
	t.Run("recipient", func(t *testing.T) {
		got, err := MasterKeyFromRecipient(mockRecipient)
		assert.NoError(t, err)
		assert.EqualValues(t, mockRecipient, got.Recipient)
		assert.NotNil(t, got.parsedRecipient)
		assert.Nil(t, got.parsedIdentities)
	})

	t.Run("recipient-ssh", func(t *testing.T) {
		got, err := MasterKeyFromRecipient(mockSshRecipient)
		assert.NoError(t, err)
		assert.EqualValues(t, mockSshRecipient, got.Recipient)
		assert.NotNil(t, got.parsedRecipient)
		assert.Nil(t, got.parsedIdentities)
	})

	t.Run("leading and trailing spaces", func(t *testing.T) {
		got, err := MasterKeyFromRecipient("   " + mockRecipient + "   ")
		assert.NoError(t, err)
		assert.EqualValues(t, mockRecipient, got.Recipient)
		assert.NotNil(t, got.parsedRecipient)
		assert.Nil(t, got.parsedIdentities)
	})

	t.Run("leading and trailing spaces - ssh", func(t *testing.T) {
		got, err := MasterKeyFromRecipient("   " + mockSshRecipient + "   ")
		assert.NoError(t, err)
		assert.EqualValues(t, mockSshRecipient, got.Recipient)
		assert.NotNil(t, got.parsedRecipient)
		assert.Nil(t, got.parsedIdentities)
	})

	t.Run("invalid recipient", func(t *testing.T) {
		got, err := MasterKeyFromRecipient("invalid")
		assert.Error(t, err)
		assert.Nil(t, got)
	})
}

func TestParsedIdentities_Import(t *testing.T) {
	i := make(ParsedIdentities, 0)
	assert.NoError(t, i.Import(mockIdentity, mockOtherIdentity, mockHybridIdentity))
	assert.Len(t, i, 3)

	assert.Error(t, i.Import("invalid"))
	assert.Len(t, i, 3)
}

func TestParsedIdentities_ApplyToMasterKey(t *testing.T) {
	i := make(ParsedIdentities, 0)
	assert.NoError(t, i.Import(mockIdentity, mockOtherIdentity))

	key := &MasterKey{}
	i.ApplyToMasterKey(key)
	assert.EqualValues(t, key.parsedIdentities, i)
}

func TestMasterKey_Encrypt(t *testing.T) {
	mockParsedRecipient, err := parseRecipient(mockRecipient)
	assert.NoError(t, err)
	mockSshParsedRecipient, err := parseRecipient(mockSshRecipient)
	assert.NoError(t, err)

	t.Run("recipient", func(t *testing.T) {
		key := &MasterKey{
			Recipient: mockRecipient,
		}
		assert.NoError(t, key.Encrypt([]byte(mockEncryptedKeyPlain)))
		assert.NotEmpty(t, key.EncryptedKey)
	})

	t.Run("logs recipient on success", func(t *testing.T) {
		key := &MasterKey{
			Recipient: mockRecipient,
		}
		hook := captureAgeLogs(t)

		assert.NoError(t, key.Encrypt([]byte(mockEncryptedKeyPlain)))
		assert.NotEmpty(t, key.EncryptedKey)

		entries := hook.AllEntries()
		if assert.Len(t, entries, 1) {
			assert.Equal(t, "Encryption succeeded", entries[0].Message)
			assert.Equal(t, mockRecipient, entries[0].Data["recipient"])
		}
	})

	t.Run("recipient ssh", func(t *testing.T) {
		key := &MasterKey{
			Recipient: mockSshRecipient,
		}
		assert.NoError(t, key.Encrypt([]byte(mockEncryptedKeyPlain)))
		assert.NotEmpty(t, key.EncryptedKey)
	})

	t.Run("logs ssh recipient on success", func(t *testing.T) {
		key := &MasterKey{
			Recipient: mockSshRecipient,
		}
		hook := captureAgeLogs(t)

		assert.NoError(t, key.Encrypt([]byte(mockEncryptedKeyPlain)))
		assert.NotEmpty(t, key.EncryptedKey)

		entries := hook.AllEntries()
		if assert.Len(t, entries, 1) {
			assert.Equal(t, "Encryption succeeded", entries[0].Message)
			assert.Equal(t, mockSshRecipient, entries[0].Data["recipient"])
		}
	})

	t.Run("parsed recipient", func(t *testing.T) {
		key := &MasterKey{
			parsedRecipient: mockParsedRecipient,
		}
		assert.NoError(t, key.Encrypt([]byte(mockEncryptedKeyPlain)))
		assert.NotEmpty(t, key.EncryptedKey)
	})

	t.Run("parsed recipient ssh", func(t *testing.T) {
		key := &MasterKey{
			parsedRecipient: mockSshParsedRecipient,
		}
		assert.NoError(t, key.Encrypt([]byte(mockEncryptedKeyPlain)))
		assert.NotEmpty(t, key.EncryptedKey)
	})

	t.Run("invalid recipient", func(t *testing.T) {
		key := &MasterKey{
			Recipient: "invalid",
		}
		err := key.Encrypt([]byte(mockEncryptedKeyPlain))
		assert.Error(t, err)
		assert.ErrorContains(t, err, "failed to parse input, unknown recipient type:")
		assert.Empty(t, key.EncryptedKey)
	})

	t.Run("logs recipient on invalid recipient failure", func(t *testing.T) {
		key := &MasterKey{
			Recipient: "invalid",
		}
		hook := captureAgeLogs(t)

		err := key.Encrypt([]byte(mockEncryptedKeyPlain))
		assert.Error(t, err)
		assert.ErrorContains(t, err, "failed to parse input, unknown recipient type:")
		assert.Empty(t, key.EncryptedKey)

		entries := hook.AllEntries()
		if assert.Len(t, entries, 1) {
			assert.Equal(t, "Encryption failed", entries[0].Message)
			assert.Equal(t, "invalid", entries[0].Data["recipient"])
		}
	})

	t.Run("parsed recipient and invalid recipient", func(t *testing.T) {
		key := &MasterKey{
			Recipient:       "invalid",
			parsedRecipient: mockParsedRecipient,
		}
		// Validates mockParsedRecipient > Recipient
		assert.NoError(t, key.Encrypt([]byte(mockEncryptedKeyPlain)))
		assert.NotEmpty(t, key.EncryptedKey)
	})
}

func TestMasterKey_EncryptIfNeeded(t *testing.T) {
	key, err := MasterKeyFromRecipient(mockRecipient)
	assert.NoError(t, err)

	assert.NoError(t, key.EncryptIfNeeded([]byte(mockEncryptedKeyPlain)))

	encryptedKey := key.EncryptedKey
	assert.Contains(t, encryptedKey, "AGE ENCRYPTED FILE")

	assert.NoError(t, key.EncryptIfNeeded([]byte("some other data")))
	assert.Equal(t, encryptedKey, key.EncryptedKey)
}

func TestMasterKey_EncryptedDataKey(t *testing.T) {
	key := &MasterKey{EncryptedKey: "some key"}
	assert.EqualValues(t, key.EncryptedKey, key.EncryptedDataKey())
}

func TestMasterKey_Decrypt(t *testing.T) {
	t.Run("parsed identities", func(t *testing.T) {
		key := &MasterKey{EncryptedKey: mockEncryptedKey}
		var ids ParsedIdentities
		assert.NoError(t, ids.Import(mockOtherIdentity, mockIdentity))
		ids.ApplyToMasterKey(key)

		got, err := key.Decrypt()
		assert.NoError(t, err)
		assert.EqualValues(t, mockEncryptedKeyPlain, got)
	})

	t.Run("logs recipient on success", func(t *testing.T) {
		key := &MasterKey{EncryptedKey: mockEncryptedKey, Recipient: mockRecipient}
		var ids ParsedIdentities
		assert.NoError(t, ids.Import(mockIdentity))
		ids.ApplyToMasterKey(key)
		hook := captureAgeLogs(t)

		got, err := key.Decrypt()
		assert.NoError(t, err)
		assert.EqualValues(t, mockEncryptedKeyPlain, got)

		entries := hook.AllEntries()
		if assert.Len(t, entries, 1) {
			assert.Equal(t, "Decryption succeeded", entries[0].Message)
			assert.Equal(t, mockRecipient, entries[0].Data["recipient"])
		}
	})

	t.Run("logs ssh recipient on success", func(t *testing.T) {
		identity, err := parseSSHIdentityFromPrivateKeyCmdOutput([]byte(mockSshIdentity))
		assert.NoError(t, err)
		key := &MasterKey{
			EncryptedKey:     mockEncryptedSshKey,
			Recipient:        mockSshRecipient,
			parsedIdentities: ParsedIdentities{identity},
		}
		hook := captureAgeLogs(t)

		got, err := key.Decrypt()
		assert.NoError(t, err)
		assert.EqualValues(t, mockEncryptedKeyPlain, got)

		entries := hook.AllEntries()
		if assert.Len(t, entries, 1) {
			assert.Equal(t, "Decryption succeeded", entries[0].Message)
			assert.Equal(t, mockSshRecipient, entries[0].Data["recipient"])
		}
	})

	t.Run("logs recipient on failure", func(t *testing.T) {
		key := &MasterKey{EncryptedKey: "invalid", Recipient: mockRecipient}
		var ids ParsedIdentities
		assert.NoError(t, ids.Import(mockIdentity))
		ids.ApplyToMasterKey(key)
		hook := captureAgeLogs(t)

		got, err := key.Decrypt()
		assert.Error(t, err)
		assert.ErrorContains(t, err, "failed to create reader for decrypting sops data key with age")
		assert.Nil(t, got)

		entries := hook.AllEntries()
		if assert.Len(t, entries, 1) {
			assert.Equal(t, "Decryption failed", entries[0].Message)
			assert.Equal(t, mockRecipient, entries[0].Data["recipient"])
		}
	})

	t.Run("logs recipient on identity load failure", func(t *testing.T) {
		overwriteUserConfigDir(t, t.TempDir())
		key := &MasterKey{EncryptedKey: mockEncryptedKey, Recipient: mockRecipient}
		hook := captureAgeLogs(t)

		got, err := key.Decrypt()
		assert.Error(t, err)
		assert.ErrorContains(t, err, "failed to load age identities")
		assert.Nil(t, got)

		entries := hook.AllEntries()
		if assert.Len(t, entries, 1) {
			assert.Equal(t, "Decryption failed", entries[0].Message)
			assert.Equal(t, mockRecipient, entries[0].Data["recipient"])
		}
	})

	t.Run("loaded identities", func(t *testing.T) {
		overwriteUserConfigDir(t, t.TempDir())
		key := &MasterKey{EncryptedKey: mockEncryptedKey}
		t.Setenv(SopsAgeKeyEnv, mockIdentity)

		got, err := key.Decrypt()
		assert.NoError(t, err)
		assert.EqualValues(t, mockEncryptedKeyPlain, got)
	})

	t.Run("loaded identities ssh", func(t *testing.T) {
		key := &MasterKey{EncryptedKey: mockEncryptedSshKey}
		tmp := t.TempDir()
		overwriteUserConfigDir(t, tmp)

		homeDir, err := os.UserHomeDir()
		assert.NoError(t, err)
		keyPath := filepath.Join(homeDir, ".ssh/id_25519")
		assert.True(t, strings.HasPrefix(keyPath, homeDir))

		assert.NoError(t, os.MkdirAll(filepath.Dir(keyPath), 0o700))
		assert.NoError(t, os.WriteFile(keyPath, []byte(mockSshIdentity), 0o644))
		t.Setenv(SopsAgeSshPrivateKeyFileEnv, keyPath)

		got, err := key.Decrypt()
		assert.NoError(t, err)
		assert.EqualValues(t, mockEncryptedKeyPlain, got)
	})

	t.Run("no identities", func(t *testing.T) {
		tmpDir := t.TempDir()
		overwriteUserConfigDir(t, tmpDir)

		key := &MasterKey{EncryptedKey: mockEncryptedKey}
		got, err := key.Decrypt()
		assert.Error(t, err)
		assert.ErrorContains(t, err, "failed to load age identities")
		assert.Nil(t, got)
	})

	t.Run("no matching identity", func(t *testing.T) {
		key := &MasterKey{EncryptedKey: mockEncryptedKey}
		var ids ParsedIdentities
		assert.NoError(t, ids.Import(mockOtherIdentity))
		ids.ApplyToMasterKey(key)

		// This confirms lazy-loading works as intended
		t.Setenv(SopsAgeKeyEnv, mockIdentity)

		got, err := key.Decrypt()
		assert.Error(t, err)
		assert.ErrorContains(t, err, "incorrect identity for recipient block")
		assert.Nil(t, got)
	})

	t.Run("invalid encrypted key", func(t *testing.T) {
		overwriteUserConfigDir(t, t.TempDir())
		key := &MasterKey{EncryptedKey: "invalid"}
		t.Setenv(SopsAgeKeyEnv, mockIdentity)

		got, err := key.Decrypt()
		assert.Error(t, err)
		assert.ErrorContains(t, err, "failed to create reader for decrypting sops data key with age")
		assert.Nil(t, got)
	})
}

func TestMasterKey_EncryptDecrypt_RoundTrip(t *testing.T) {
	encryptKey, err := MasterKeyFromRecipient(mockRecipient)
	assert.NoError(t, err)

	data := []byte("some secret data")
	assert.NoError(t, encryptKey.Encrypt(data))
	assert.NotEmpty(t, encryptKey.EncryptedKey)

	var ids ParsedIdentities
	assert.NoError(t, ids.Import(mockIdentity))

	decryptKey := &MasterKey{}
	decryptKey.EncryptedKey = encryptKey.EncryptedKey
	ids.ApplyToMasterKey(decryptKey)

	decryptedData, err := decryptKey.Decrypt()
	assert.NoError(t, err)
	assert.Equal(t, data, decryptedData)
}

func TestMasterKey_NeedsRotation(t *testing.T) {
	key := &MasterKey{Recipient: mockRecipient}
	assert.False(t, key.NeedsRotation())
}

func TestMasterKey_ToString(t *testing.T) {
	key := &MasterKey{Recipient: mockRecipient}
	assert.Equal(t, key.Recipient, key.ToString())
}

func TestMasterKey_ToMap(t *testing.T) {
	key := &MasterKey{
		Recipient:    mockRecipient,
		EncryptedKey: "some-encrypted-key",
	}
	assert.Equal(t, map[string]interface{}{
		"recipient": mockRecipient,
		"enc":       key.EncryptedKey,
	}, key.ToMap())
}

func TestMasterKey_loadIdentities(t *testing.T) {
	t.Run(SopsAgeKeyEnv, func(t *testing.T) {
		tmpDir := t.TempDir()
		// Overwrite to ensure local config is not picked up by tests
		overwriteUserConfigDir(t, tmpDir)

		t.Setenv(SopsAgeKeyEnv, mockIdentity)

		key := &MasterKey{}
		got, unusedLocations, errs := key.loadIdentities()
		assert.Len(t, errs, 0)
		assert.Len(t, got, 1)
		assert.Len(t, unusedLocations, 6)
	})

	t.Run(SopsAgeKeyEnv+" multiple", func(t *testing.T) {
		tmpDir := t.TempDir()
		// Overwrite to ensure local config is not picked up by tests
		overwriteUserConfigDir(t, tmpDir)

		t.Setenv(SopsAgeKeyEnv, mockIdentity+"\n"+mockOtherIdentity)

		key := &MasterKey{}
		got, unusedLocations, errs := key.loadIdentities()
		assert.Len(t, errs, 0)
		assert.Len(t, got, 2)
		assert.Len(t, unusedLocations, 6)
	})

	t.Run(SopsAgeKeyFileEnv, func(t *testing.T) {
		tmpDir := t.TempDir()
		// Overwrite to ensure local config is not picked up by tests
		overwriteUserConfigDir(t, tmpDir)

		keyPath := filepath.Join(tmpDir, "keys.txt")
		assert.NoError(t, os.WriteFile(keyPath, []byte(mockIdentity), 0o644))

		t.Setenv(SopsAgeKeyFileEnv, keyPath)

		key := &MasterKey{}
		got, unusedLocations, errs := key.loadIdentities()
		assert.Len(t, errs, 0)
		assert.Len(t, got, 1)
		assert.Len(t, unusedLocations, 6)
	})

	t.Run(SopsAgeKeyUserConfigPath, func(t *testing.T) {
		tmpDir := t.TempDir()
		overwriteUserConfigDir(t, tmpDir)

		// We need to use getUserConfigDir and not tmpDir as it may add a suffix
		cfgDir, err := getUserConfigDir()
		assert.NoError(t, err)
		keyPath := filepath.Join(cfgDir, SopsAgeKeyUserConfigPath)
		assert.True(t, strings.HasPrefix(keyPath, cfgDir))

		assert.NoError(t, os.MkdirAll(filepath.Dir(keyPath), 0o700))
		assert.NoError(t, os.WriteFile(keyPath, []byte(mockIdentity), 0o644))

		got, unusedLocations, errs := (&MasterKey{}).loadIdentities()
		assert.Len(t, errs, 0)
		assert.Len(t, got, 1)
		assert.Len(t, unusedLocations, 7)
	})

	t.Run(SopsAgeSshPrivateKeyFileEnv, func(t *testing.T) {
		tmpDir := t.TempDir()
		overwriteUserConfigDir(t, tmpDir)

		homeDir, err := os.UserHomeDir()
		assert.NoError(t, err)
		keyPath := filepath.Join(homeDir, ".ssh/id_25519")
		assert.True(t, strings.HasPrefix(keyPath, homeDir))

		assert.NoError(t, os.MkdirAll(filepath.Dir(keyPath), 0o700))
		assert.NoError(t, os.WriteFile(keyPath, []byte(mockSshIdentity), 0o644))
		t.Setenv(SopsAgeSshPrivateKeyFileEnv, keyPath)

		key := &MasterKey{}
		got, unusedLocations, errs := key.loadIdentities()
		assert.Len(t, errs, 0)
		assert.Len(t, got, 1)
		assert.Len(t, unusedLocations, 6)
	})

	t.Run("no identity", func(t *testing.T) {
		tmpDir := t.TempDir()
		overwriteUserConfigDir(t, tmpDir)

		got, unusedLocations, errs := (&MasterKey{}).loadIdentities()
		assert.Len(t, errs, 0)
		assert.Nil(t, got)
		assert.Len(t, unusedLocations, 8)
	})

	t.Run("multiple identities", func(t *testing.T) {
		tmpDir := t.TempDir()
		overwriteUserConfigDir(t, tmpDir)

		// We need to use getUserConfigDir and not tmpDir as it may add a suffix
		cfgDir, err := getUserConfigDir()
		assert.NoError(t, err)
		keyPath1 := filepath.Join(cfgDir, SopsAgeKeyUserConfigPath)
		assert.True(t, strings.HasPrefix(keyPath1, cfgDir))

		assert.NoError(t, os.MkdirAll(filepath.Dir(keyPath1), 0o700))
		assert.NoError(t, os.WriteFile(keyPath1, []byte(mockIdentity), 0o644))

		keyPath2 := filepath.Join(tmpDir, "keys.txt")
		assert.NoError(t, os.WriteFile(keyPath2, []byte(mockOtherIdentity), 0o644))
		t.Setenv(SopsAgeKeyFileEnv, keyPath2)

		got, unusedLocations, errs := (&MasterKey{}).loadIdentities()
		assert.Len(t, errs, 0)
		assert.Len(t, got, 2)
		assert.Len(t, unusedLocations, 6)
	})

	t.Run("parsing error", func(t *testing.T) {
		tmpDir := t.TempDir()
		// Overwrite to ensure local config is not picked up by tests
		overwriteUserConfigDir(t, tmpDir)

		t.Setenv(SopsAgeKeyEnv, "invalid")

		key := &MasterKey{}
		got, unusedLocations, errs := key.loadIdentities()
		assert.Len(t, errs, 1)
		assert.Error(t, errs[0])
		assert.ErrorContains(t, errs[0], fmt.Sprintf("failed to parse '%s' age identities", SopsAgeKeyEnv))
		assert.Nil(t, got)
		assert.Len(t, unusedLocations, 6)
	})

	t.Run(SopsAgeSshPrivateKeyCmdEnv, func(t *testing.T) {
		tmpDir := t.TempDir()
		// Overwrite to ensure local config is not picked up by tests
		overwriteUserConfigDir(t, tmpDir)

		t.Setenv(SopsAgeSshPrivateKeyCmdEnv, "echo '"+mockSshIdentity+"'")

		key := &MasterKey{}
		got, unusedLocations, errs := key.loadIdentities()
		assert.Len(t, errs, 0)
		assert.Len(t, got, 1)
		assert.Len(t, unusedLocations, 6)
	})

	t.Run("cmd error", func(t *testing.T) {
		tmpDir := t.TempDir()
		// Overwrite to ensure local config is not picked up by tests
		overwriteUserConfigDir(t, tmpDir)

		t.Setenv(SopsAgeSshPrivateKeyCmdEnv, "meow")

		key := &MasterKey{}
		got, unusedLocations, errs := key.loadIdentities()
		assert.Len(t, errs, 1)
		assert.Error(t, errs[0])
		assert.ErrorContains(t, errs[0], "failed to execute command meow")
		assert.Nil(t, got)
		assert.Len(t, unusedLocations, 7)
	})

	t.Run(SopsAgeKeyCmdEnv, func(t *testing.T) {
		tmpDir := t.TempDir()
		// Overwrite to ensure local config is not picked up by tests
		overwriteUserConfigDir(t, tmpDir)

		t.Setenv(SopsAgeKeyCmdEnv, "echo '"+mockIdentity+"'")

		key := &MasterKey{}
		got, unusedLocations, errs := key.loadIdentities()
		assert.Len(t, errs, 0)
		assert.Len(t, got, 1)
		assert.Len(t, unusedLocations, 6)
	})

	t.Run(SopsAgeRecipientEnv, func(t *testing.T) {
		tmpDir := t.TempDir()
		// Overwrite to ensure local config is not picked up by tests
		overwriteUserConfigDir(t, tmpDir)

		t.Setenv(SopsAgeKeyCmdEnv, fmt.Sprintf("bash -c 'if [[ $SOPS_AGE_RECIPIENT = %s ]]; then echo %s; fi'", mockRecipient, mockIdentity))

		key := &MasterKey{Recipient: mockRecipient}
		got, unusedLocations, errs := key.loadIdentities()
		assert.Len(t, errs, 0)
		assert.Len(t, got, 1)
		assert.Len(t, unusedLocations, 6)

		key = &MasterKey{Recipient: mockRecipient + "abc"}
		got, unusedLocations, errs = key.loadIdentities()
		assert.Len(t, errs, 0)
		assert.Len(t, got, 0)
		assert.Len(t, unusedLocations, 7)
	})

	t.Run("cmd error", func(t *testing.T) {
		tmpDir := t.TempDir()
		// Overwrite to ensure local config is not picked up by tests
		overwriteUserConfigDir(t, tmpDir)

		t.Setenv(SopsAgeKeyCmdEnv, "meow")

		key := &MasterKey{}
		got, unusedLocations, errs := key.loadIdentities()
		assert.Len(t, errs, 1)
		assert.Error(t, errs[0])
		assert.ErrorContains(t, errs[0], "failed to execute command meow")
		assert.Nil(t, got)
		assert.Len(t, unusedLocations, 7)
	})

	t.Run(SopsAgeKeyCmdCacheEnv, func(t *testing.T) {
		tmpDir := t.TempDir()
		// Overwrite to ensure local config is not picked up by tests
		overwriteUserConfigDir(t, tmpDir)

		countFile := filepath.Join(tmpDir, "count")
		t.Setenv(SopsAgeKeyCmdEnv, fmt.Sprintf("bash -c 'echo x >> %s; echo %s'", countFile, mockIdentity))
		t.Setenv(SopsAgeKeyCmdCacheEnv, "true")

		// The command runs once; the second recipient is served from the cache.
		for _, recipient := range []string{mockRecipient, mockRecipient + "abc"} {
			key := &MasterKey{Recipient: recipient}
			got, unusedLocations, errs := key.loadIdentities()
			assert.Len(t, errs, 0)
			assert.Len(t, got, 1)
			assert.Len(t, unusedLocations, 6)
		}
		count, err := os.ReadFile(countFile)
		assert.NoError(t, err)
		assert.Equal(t, "x\n", string(count))
	})

	t.Run(SopsAgeKeyCmdCacheEnv+" does not cache errors", func(t *testing.T) {
		tmpDir := t.TempDir()
		// Overwrite to ensure local config is not picked up by tests
		overwriteUserConfigDir(t, tmpDir)

		flagFile := filepath.Join(tmpDir, "flag")
		countFile := filepath.Join(tmpDir, "count")
		t.Setenv(SopsAgeKeyCmdEnv, fmt.Sprintf(
			"bash -c 'echo x >> %s; if [ ! -f %s ]; then touch %s; exit 1; fi; echo %s'",
			countFile, flagFile, flagFile, mockIdentity))
		t.Setenv(SopsAgeKeyCmdCacheEnv, "true")

		// First run fails and must not be cached.
		key := &MasterKey{Recipient: mockRecipient}
		got, _, errs := key.loadIdentities()
		assert.Len(t, errs, 1)
		assert.Nil(t, got)

		// Second run succeeds and is cached; the third is served from cache.
		for range 2 {
			key = &MasterKey{Recipient: mockRecipient}
			got, _, errs = key.loadIdentities()
			assert.Len(t, errs, 0)
			assert.Len(t, got, 1)
		}
		count, err := os.ReadFile(countFile)
		assert.NoError(t, err)
		assert.Equal(t, "x\nx\n", string(count))
	})

	t.Run(SopsAgeKeyCmdCacheEnv+" disabled", func(t *testing.T) {
		tmpDir := t.TempDir()
		// Overwrite to ensure local config is not picked up by tests
		overwriteUserConfigDir(t, tmpDir)

		countFile := filepath.Join(tmpDir, "count")
		t.Setenv(SopsAgeKeyCmdEnv, fmt.Sprintf("bash -c 'echo x >> %s; echo %s'", countFile, mockIdentity))

		// Without the cache flag the command runs once per recipient.
		for _, recipient := range []string{mockRecipient, mockRecipient + "abc"} {
			key := &MasterKey{Recipient: recipient}
			got, unusedLocations, errs := key.loadIdentities()
			assert.Len(t, errs, 0)
			assert.Len(t, got, 1)
			assert.Len(t, unusedLocations, 6)
		}
		count, err := os.ReadFile(countFile)
		assert.NoError(t, err)
		assert.Equal(t, "x\nx\n", string(count))
	})
}

func TestMasterKeyFromRecipient_TaggedRecipient(t *testing.T) {
	t.Run("encrypts without an age-plugin-tag binary", func(t *testing.T) {
		// Empty PATH: a regression to the plugin path would try to exec
		// age-plugin-tag here and fail.
		t.Setenv("PATH", t.TempDir())

		key, err := MasterKeyFromRecipient(mockTagRecipient)
		assert.NoError(t, err)

		assert.NoError(t, key.Encrypt([]byte("data")))
		assert.NotEmpty(t, key.EncryptedKey)
	})

	t.Run("routes malformed age1tag to the tag parser, not the plugin", func(t *testing.T) {
		_, err := MasterKeyFromRecipient("age1tag1qqqq")
		assert.ErrorContains(t, err, "tagged")
	})

	t.Run("routes malformed age1tagpq to the tag parser, not the plugin", func(t *testing.T) {
		_, err := MasterKeyFromRecipient("age1tagpq1qqqq")
		assert.ErrorContains(t, err, "tagged")
	})
}

func clearAgeIdentityEnv(t *testing.T) {
	t.Helper()

	for _, name := range []string{
		SopsAgeKeyEnv,
		SopsAgeKeyFileEnv,
		SopsAgeKeyCmdEnv,
		SopsAgeSshPrivateKeyCmdEnv,
		SopsAgeSshPrivateKeyFileEnv,
	} {
		name := name
		value, ok := os.LookupEnv(name)
		assert.NoError(t, os.Unsetenv(name))
		t.Cleanup(func() {
			if ok {
				assert.NoError(t, os.Setenv(name, value))
			} else {
				assert.NoError(t, os.Unsetenv(name))
			}
		})
	}
}

// overwriteUserConfigDir sets the user config directory and the user home directory
// based on the os.UserConfigDir logic. It also clears AGE identity environment
// variables so tests only load identities from sources they explicitly set.
func overwriteUserConfigDir(t *testing.T, path string) {
	clearAgeIdentityEnv(t)

	switch runtime.GOOS {
	case "windows":
		t.Setenv("AppData", path)
	case "plan9": // This adds "/lib" as a suffix to $home
		t.Setenv("home", path)
	default: // Unix
		t.Setenv("XDG_CONFIG_HOME", path)
		t.Setenv("HOME", path)
	}
}

// Make sure that on all supported platforms but Windows, XDG_CONFIG_HOME
// can be used to specify the user's home directory. For most platforms
// this is handled by Go's os.UserConfigDir(), but for Darwin our code
// in getUserConfigDir() handles this explicitly.
func TestUserConfigDir(t *testing.T) {
	if runtime.GOOS != "windows" {
		const dir = "/test/home/dir"
		t.Setenv("XDG_CONFIG_HOME", dir)
		home, err := getUserConfigDir()
		assert.Nil(t, err)
		assert.Equal(t, home, dir)
	}
}

func TestMasterKey_Identities_Passphrase(t *testing.T) {
	t.Run(SopsAgeKeyEnv, func(t *testing.T) {
		overwriteUserConfigDir(t, t.TempDir())
		key := &MasterKey{EncryptedKey: mockEncryptedKey}
		t.Setenv(SopsAgeKeyEnv, mockEncryptedIdentity)
		// blocks calling gpg-agent so tests use testOnlyAgePassword
		os.Unsetenv("XDG_RUNTIME_DIR")
		t.Setenv("GPG_AGENT_INFO", "")
		testOnlyAgePassword = mockIdentityPassphrase
		got, err := key.Decrypt()
		testOnlyAgePassword = ""

		assert.NoError(t, err)
		assert.EqualValues(t, mockEncryptedKeyPlain, got)
	})

	t.Run(SopsAgeKeyFileEnv, func(t *testing.T) {
		tmpDir := t.TempDir()
		// Overwrite to ensure local config is not picked up by tests
		overwriteUserConfigDir(t, tmpDir)

		keyPath := filepath.Join(tmpDir, "keys.txt")
		assert.NoError(t, os.WriteFile(keyPath, []byte(mockEncryptedIdentity), 0o644))

		key := &MasterKey{EncryptedKey: mockEncryptedKey}
		t.Setenv(SopsAgeKeyFileEnv, keyPath)
		// blocks calling gpg-agent so tests use testOnlyAgePassword
		os.Unsetenv("XDG_RUNTIME_DIR")
		t.Setenv("GPG_AGENT_INFO", "")
		testOnlyAgePassword = mockIdentityPassphrase

		got, err := key.Decrypt()
		testOnlyAgePassword = ""

		assert.NoError(t, err)
		assert.EqualValues(t, mockEncryptedKeyPlain, got)
	})

	t.Run("invalid encrypted key", func(t *testing.T) {
		overwriteUserConfigDir(t, t.TempDir())
		key := &MasterKey{EncryptedKey: "invalid"}
		t.Setenv(SopsAgeKeyEnv, mockEncryptedIdentity)
		// blocks calling gpg-agent so tests use testOnlyAgePassword
		os.Unsetenv("XDG_RUNTIME_DIR")
		t.Setenv("GPG_AGENT_INFO", "")
		testOnlyAgePassword = mockIdentityPassphrase

		got, err := key.Decrypt()
		testOnlyAgePassword = ""

		assert.Error(t, err)
		assert.ErrorContains(t, err, "failed to create reader for decrypting sops data key with age")
		assert.Nil(t, got)
	})
}

type failingReader struct {
	data []byte
	read bool
	err  error
}

func (r *failingReader) Read(p []byte) (int, error) {
	if !r.read {
		r.read = true
		n := copy(p, r.data)
		return n, nil
	}
	return 0, r.err
}

func TestParseIdentities_ReturnsScannerError(t *testing.T) {
	readErr := errors.New("boom")

	for _, allowMultiple := range []bool{false, true} {
		name := "single key per line"
		if allowMultiple {
			name = "multiple keys per line"
		}
		t.Run("read error/"+name, func(t *testing.T) {
			r := &failingReader{
				data: []byte(mockIdentity + "\n"),
				err:  readErr,
			}
			ids, err := parseIdentities(r, allowMultiple)
			require.ErrorIs(t, err, readErr)
			assert.Nil(t, ids)
		})

		t.Run("line too long/"+name, func(t *testing.T) {
			longComment := "#" + strings.Repeat("a", bufio.MaxScanTokenSize) + "\n"
			r := io.Reader(strings.NewReader(longComment + mockIdentity + "\n"))
			ids, err := parseIdentities(r, allowMultiple)
			require.ErrorIs(t, err, bufio.ErrTooLong)
			assert.Nil(t, ids)
		})
	}
}

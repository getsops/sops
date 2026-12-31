package publish

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestVaultUploadUnencryptedOnlyWritesChanges(t *testing.T) {
	for version, response := range map[int]string{
		1: `{"data": {"password": "old"}}`,
		2: `{"data": {"data": {"password": "old"}, "metadata": {"version": 1}}}`,
	} {
		t.Run(fmt.Sprintf("kv version %d", version), func(t *testing.T) {
			writes := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					writes++
					w.WriteHeader(http.StatusNoContent)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, response)
			}))
			defer server.Close()
			destination := NewVaultDestination(server.URL, "app", "secret", version)

			assert.NoError(t, destination.UploadUnencrypted(map[string]interface{}{"password": "old"}, "file"))
			assert.Equal(t, 0, writes, "the secret has not changed")

			assert.NoError(t, destination.UploadUnencrypted(map[string]interface{}{"password": "new"}, "file"))
			assert.Equal(t, 1, writes, "the secret has changed")
		})
	}
}

func TestVaultUploadUnencryptedSkipsUnchangedNumbersAndTimestamps(t *testing.T) {
	created := time.Date(2025, 1, 15, 10, 20, 30, 0, time.UTC)
	stored := `{"port": 8080, "ratio": 1.5, "created": "2025-01-15T10:20:30Z", "list": [1, {"a": 2}]}`
	for version, response := range map[int]string{
		1: `{"data": ` + stored + `}`,
		2: `{"data": {"data": ` + stored + `, "metadata": {"version": 1}}}`,
	} {
		t.Run(fmt.Sprintf("kv version %d", version), func(t *testing.T) {
			writes := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					writes++
					w.WriteHeader(http.StatusNoContent)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, response)
			}))
			defer server.Close()
			destination := NewVaultDestination(server.URL, "app", "secret", version)
			data := map[string]interface{}{
				"port":    8080,
				"ratio":   1.5,
				"created": created,
				"list":    []interface{}{1, map[string]interface{}{"a": 2}},
			}

			assert.NoError(t, destination.UploadUnencrypted(data, "file"))
			assert.Equal(t, 0, writes, "the secret has not changed")

			data["port"] = 8081
			assert.NoError(t, destination.UploadUnencrypted(data, "file"))
			assert.Equal(t, 1, writes, "the secret has changed")
		})
	}
}

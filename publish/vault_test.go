package publish

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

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

package publish

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGCSDestinationUpload(t *testing.T) {
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		body = string(data)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"bucket":"bucket","name":"prefix/file.yaml"}`)
	}))
	defer server.Close()
	t.Setenv("STORAGE_EMULATOR_HOST", server.URL)

	err := NewGCSDestination("bucket", "prefix/").Upload([]byte("some: content"), "file.yaml")
	assert.NoError(t, err)
	assert.True(t, strings.Contains(body, "prefix/file.yaml"), "object name missing in %q", body)
	assert.True(t, strings.Contains(body, "some: content"), "file contents missing in %q", body)
}

func TestGCSDestinationUploadReportsServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no access", http.StatusForbidden)
	}))
	defer server.Close()
	t.Setenv("STORAGE_EMULATOR_HOST", server.URL)

	err := NewGCSDestination("bucket", "").Upload([]byte("some: content"), "file.yaml")
	assert.ErrorContains(t, err, "403")
}

package publish

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetDestinationPath(t *testing.T) {
	root := t.TempDir()
	for _, test := range []struct {
		file           string
		recursive      bool
		omitExtensions bool
		expected       string
	}{
		{"app/db/secret.yaml", true, false, "app/db/secret.yaml"},
		{"app/db/secret.yaml", true, true, "app/db/secret"},
		{"app/db/secret.yaml", false, false, "secret.yaml"},
		{"app/db/secret.yaml", false, true, "secret"},
		{"app/.env", true, true, "app/.env"},
		{"app/.env", false, true, ".env"},
		{"app/prod.env", false, true, "prod"},
		{"app/secret", false, true, "secret"},
	} {
		path := filepath.Join(root, filepath.FromSlash(test.file))
		opts := Opts{InputPath: path, RootPath: root, Recursive: test.recursive}

		destinationPath, err := getDestinationPath(opts, path, test.omitExtensions)

		assert.NoError(t, err)
		assert.Equal(t, test.expected, destinationPath)
	}
}

func TestGetDestinationPathRecursiveFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret.yaml")
	opts := Opts{InputPath: path, RootPath: path, Recursive: true}

	destinationPath, err := getDestinationPath(opts, path, false)

	assert.NoError(t, err)
	assert.Equal(t, "secret.yaml", destinationPath)
}

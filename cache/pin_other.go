//go:build !linux

package cache

import (
	"io"
	"os"
)

func pinStream(string, os.FileInfo) io.Closer {
	return nil
}

//go:build !unix

package cache

import "os"

func statPath(path string) (os.FileInfo, error) {
	return os.Stat(path)
}

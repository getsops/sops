package age

import (
	"bufio"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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


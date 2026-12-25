package stores

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestValToString(t *testing.T) {
	assert.Equal(t, "1", ValToString(1))
	assert.Equal(t, "1.0", ValToString(1.0))
	assert.Equal(t, "1.1", ValToString(1.10))
	assert.Equal(t, "1.23", ValToString(1.23))
	assert.Equal(t, "1.2345678901234567", ValToString(1.234567890123456789))
	assert.Equal(t, "200000.0", ValToString(2e5))
	assert.Equal(t, "-2E+10", ValToString(-2e10))
	assert.Equal(t, "2E-10", ValToString(2e-10))
	assert.Equal(t, "1.2345E+100", ValToString(1.2345e100))
	assert.Equal(t, "1.2345E-100", ValToString(1.2345e-100))
	assert.Equal(t, "true", ValToString(true))
	assert.Equal(t, "false", ValToString(false))
	ts, _ := time.Parse(time.RFC3339, "2025-01-02T03:04:05Z")
	assert.Equal(t, "2025-01-02T03:04:05Z", ValToString(ts))
	assert.Equal(t, "a string", ValToString("a string"))
}

func TestKMSContextWithNullValue(t *testing.T) {
	value := "baz"
	key := kmskey{
		Arn:       "foo",
		CreatedAt: "2025-01-02T03:04:05Z",
		Context:   map[string]*string{"bar": &value},
	}
	_, err := key.toInternal()
	assert.NoError(t, err)

	key.Context["bam"] = nil
	_, err = key.toInternal()
	assert.ErrorContains(t, err, `value for "bam" in the encryption context of KMS key "foo" must be a string, not null`)
}

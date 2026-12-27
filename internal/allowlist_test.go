package internal

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAllowlistParse(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		al, err := ParseAllowlistString("all", "fooAllowList")
		assert.NoError(t, err)
		assert.Equal(t, AllowList{
			all:  true,
			uris: nil,
		}, al)

		al, err = ParseAllowlistString("none", "fooAllowList")
		assert.NoError(t, err)
		assert.Equal(t, AllowList{
			all:  false,
			uris: nil,
		}, al)

		al, err = ParseAllowlistString("non", "fooAllowList")
		assert.NoError(t, err)
		assert.Equal(t, AllowList{
			all: false,
			uris: []string{
				"non/",
			},
		}, al)

		al, err = ParseAllowlistString("foo,bar/,baz", "fooAllowList")
		assert.NoError(t, err)
		assert.Equal(t, AllowList{
			all: false,
			uris: []string{
				"foo/",
				"bar/",
				"baz/",
			},
		}, al)

		al, err = ParseAllowlistString(" foo/ ,  bar,   baz    ", "fooAllowList")
		assert.NoError(t, err)
		assert.Equal(t, AllowList{
			all: false,
			uris: []string{
				"foo/",
				"bar/",
				"baz/",
			},
		}, al)
	})

	t.Run("error", func(t *testing.T) {
		al, err := ParseAllowlistString("", "fooAllowList")
		assert.Error(t, err)
		assert.Equal(t, "fooAllowList's entry 1 is empty", err.Error())
		assert.Equal(t, AllowList{
			all:  false,
			uris: nil,
		}, al)

		al, err = ParseAllowlistString(",", "fooAllowList")
		assert.Error(t, err)
		assert.Equal(t, "fooAllowList's entry 1 is empty", err.Error())
		assert.Equal(t, AllowList{
			all:  false,
			uris: nil,
		}, al)

		al, err = ParseAllowlistString(",a", "fooAllowList")
		assert.Error(t, err)
		assert.Equal(t, "fooAllowList's entry 1 is empty", err.Error())
		assert.Equal(t, AllowList{
			all:  false,
			uris: nil,
		}, al)

		al, err = ParseAllowlistString("a,", "fooAllowList")
		assert.Error(t, err)
		assert.Equal(t, "fooAllowList's entry 2 is empty", err.Error())
		assert.Equal(t, AllowList{
			all:  false,
			uris: nil,
		}, al)
	})
}

func TestAllowlistAllow(t *testing.T) {
	al, _ := ParseAllowlistString("all", "fooAllowList")
	assert.Equal(t, al.Allows(""), true)
	assert.Equal(t, al.Allows("foo"), true)
	assert.Equal(t, al.Allows("bar"), true)
	assert.Equal(t, al.Allows("http://example.com"), true)
	assert.Equal(t, al.Allows("http://example.com/"), true)
	assert.Equal(t, al.Allows("https://example.com/foo"), true)

	al, _ = ParseAllowlistString("none", "fooAllowList")
	assert.Equal(t, al.Allows(""), false)
	assert.Equal(t, al.Allows("foo"), false)
	assert.Equal(t, al.Allows("bar"), false)
	assert.Equal(t, al.Allows("http://example.com"), false)
	assert.Equal(t, al.Allows("http://example.com/"), false)
	assert.Equal(t, al.Allows("https://example.com/foo"), false)

	al, _ = ParseAllowlistString("http://example.com", "fooAllowList")
	assert.Equal(t, al.Allows("http://example.co"), false)
	assert.Equal(t, al.Allows("http://example.com"), true)
	assert.Equal(t, al.Allows("http://example.comm"), false)
	assert.Equal(t, al.Allows("http://example.com:80"), false)
	assert.Equal(t, al.Allows("http://example.com/"), true)
	assert.Equal(t, al.Allows("http://example.com/foo"), true)
	assert.Equal(t, al.Allows("http://fiz@example.com/"), false)
	assert.Equal(t, al.Allows("http://example.com:123/"), false)
	assert.Equal(t, al.Allows("https://example.com"), false)
	assert.Equal(t, al.Allows("https://example.com/"), false)
	assert.Equal(t, al.Allows(""), false)

	al, _ = ParseAllowlistString("http://example.com, https://example.org/bar/,http://foo:80", "fooAllowList")
	assert.Equal(t, al.Allows("http://example.com"), true)
	assert.Equal(t, al.Allows("http://example.com/"), true)
	assert.Equal(t, al.Allows("http://example.com/foo"), true)
	assert.Equal(t, al.Allows("http://fiz@example.com/"), false)
	assert.Equal(t, al.Allows("http://example.com:123/"), false)
	assert.Equal(t, al.Allows("https://example.com"), false)
	assert.Equal(t, al.Allows("https://example.com/"), false)
	assert.Equal(t, al.Allows("http://example.org"), false)
	assert.Equal(t, al.Allows("http://example.org/"), false)
	assert.Equal(t, al.Allows("http://example.org/foo"), false)
	assert.Equal(t, al.Allows("http://fiz@example.org/"), false)
	assert.Equal(t, al.Allows("http://example.org:123/"), false)
	assert.Equal(t, al.Allows("https://example.org"), false)
	assert.Equal(t, al.Allows("https://example.org/"), false)
	assert.Equal(t, al.Allows("https://example.org/bar"), true)
	assert.Equal(t, al.Allows("https://example.org/barr"), false)
	assert.Equal(t, al.Allows("https://example.org/bar/"), true)
	assert.Equal(t, al.Allows("https://example.org/bar/baz"), true)
	assert.Equal(t, al.Allows("http://foo"), false)
	assert.Equal(t, al.Allows("http://foo/"), false)
	assert.Equal(t, al.Allows("http://foo:80"), true)
	assert.Equal(t, al.Allows("http://foo:80/"), true)
	assert.Equal(t, al.Allows("http://foo:8080"), false)
	assert.Equal(t, al.Allows("http://foo:8080/"), false)
	assert.Equal(t, al.Allows(""), false)
}

package sops

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetDataKeyErrorError(t *testing.T) {
	keyErr := func(name, cause string) error {
		return decryptKeyErrors{
			&decryptKeyError{keyName: name, errs: []error{errors.New(cause)}},
		}
	}

	tests := []struct {
		name     string
		err      getDataKeyError
		expected string
	}{
		{
			name: "single group without Shamir threshold",
			err: getDataKeyError{
				GroupResults: []error{keyErr("key-a", "permission denied")},
			},
			expected: "Error getting data key: 1 successful groups required, got 0: " +
				"could not decrypt group 0: error decrypting key: " +
				"[error decrypting key key-a: [permission denied]]",
		},
		{
			name: "single group ignores Shamir threshold",
			err: getDataKeyError{
				RequiredSuccessfulKeyGroups: 2,
				GroupResults:                []error{keyErr("key-a", "permission denied")},
			},
			expected: "Error getting data key: 1 successful groups required, got 0: " +
				"could not decrypt group 0: error decrypting key: " +
				"[error decrypting key key-a: [permission denied]]",
		},
		{
			name: "successful groups are not listed",
			err: getDataKeyError{
				RequiredSuccessfulKeyGroups: 2,
				GroupResults:                []error{nil, keyErr("key-b", "not found")},
			},
			expected: "Error getting data key: 2 successful groups required, got 1: " +
				"could not decrypt group 1: error decrypting key: " +
				"[error decrypting key key-b: [not found]]",
		},
		{
			name: "all failed groups are listed",
			err: getDataKeyError{
				RequiredSuccessfulKeyGroups: 2,
				GroupResults: []error{
					keyErr("key-a", "permission denied"),
					nil,
					keyErr("key-c", "not found"),
				},
			},
			expected: "Error getting data key: 2 successful groups required, got 1: " +
				"could not decrypt group 0: error decrypting key: " +
				"[error decrypting key key-a: [permission denied]]; " +
				"could not decrypt group 2: error decrypting key: " +
				"[error decrypting key key-c: [not found]]",
		},
		{
			name:     "no key groups",
			err:      getDataKeyError{},
			expected: "Error getting data key: 1 successful groups required, got 0",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.EqualError(t, &tt.err, tt.expected)
		})
	}
}

func TestGetDataKeyErrorUserError(t *testing.T) {
	const (
		anyKey = "In order for SOPS to recover the file, at least one key has to be successful, but none were."
		shamir = "encrypted with a Shamir threshold of 2, but only 1 part(s) were successfully recovered"
	)
	failed := errors.New("failed")

	tests := []struct {
		name        string
		err         getDataKeyError
		expected    string
		notExpected string
	}{
		{
			name:        "single group without Shamir threshold",
			err:         getDataKeyError{GroupResults: []error{failed}},
			expected:    anyKey,
			notExpected: "Shamir",
		},
		{
			name: "single group ignores Shamir threshold",
			err: getDataKeyError{
				RequiredSuccessfulKeyGroups: 2,
				GroupResults:                []error{failed},
			},
			expected:    anyKey,
			notExpected: "Shamir",
		},
		{
			name: "multiple groups report Shamir threshold",
			err: getDataKeyError{
				RequiredSuccessfulKeyGroups: 2,
				GroupResults:                []error{nil, failed},
			},
			expected:    shamir,
			notExpected: anyKey,
		},
		{
			name: "successful groups are not listed",
			err: getDataKeyError{
				RequiredSuccessfulKeyGroups: 2,
				GroupResults:                []error{nil, failed},
			},
			expected:    "Group 1:",
			notExpected: "Group 0:",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Undo the word wrapping.
			msg := strings.Join(strings.Fields(tt.err.UserError()), " ")
			assert.Contains(t, msg, tt.expected)
			assert.NotContains(t, msg, tt.notExpected)
		})
	}
}

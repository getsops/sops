/* This package is private to SOPS. It might have breaking changes at any point in time. */
package internal

import (
	"fmt"
	"strings"
)

const (
	// Special value for allowlist that allows all hosts
	AllowlistAllHosts = "all"
	// Special value for allowlist that allows no hosts
	AllowlistNoHosts = "none"
)

type AllowList struct {
	all  bool
	uris []string
}

func (al *AllowList) Allows(address string) bool {
	if al.all {
		return true
	}
	if !strings.HasSuffix(address, "/") {
		address = address + "/"
	}
	for _, uri := range al.uris {
		if strings.HasPrefix(address, uri) {
			return true
		}
	}
	return false
}

func ParseAllowlistString(allowlistStr, allowlistName string) (AllowList, error) {
	switch allowlistStr {
	case AllowlistAllHosts:
		return AllowList{
			all:  true,
			uris: nil,
		}, nil
	case AllowlistNoHosts:
		return AllowList{
			all:  false,
			uris: nil,
		}, nil
	}
	uris := strings.Split(allowlistStr, ",")
	for idx, uri := range uris {
		uri = strings.Trim(uri, " ")
		if uri == "" {
			return AllowList{}, fmt.Errorf("%s's entry %d is empty", allowlistName, idx+1)
		}
		if !strings.HasSuffix(uri, "/") {
			uri = uri + "/"
		}
		uris[idx] = uri
	}
	return AllowList{
		all:  false,
		uris: uris,
	}, nil
}

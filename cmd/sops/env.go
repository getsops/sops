package main

import (
	"fmt"
	"strings"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/stores"
)

func buildExecEnv(tree sops.Tree, skipComplex bool) ([]string, error) {
	var env []string
	for _, item := range tree.Branches[0] {
		if stores.IsComplexValue(item.Value) {
			if skipComplex {
				continue
			}
			return nil, fmt.Errorf("cannot use complex value in environment; offending key %s", item.Key)
		}
		if _, ok := item.Key.(sops.Comment); ok {
			continue
		}
		key, ok := item.Key.(string)
		if !ok {
			return nil, fmt.Errorf("cannot use non-string keys in environment, got %T", item.Key)
		}
		if strings.Contains(key, "=") {
			return nil, fmt.Errorf("cannot use keys with '=' in environment: %s", key)
		}
		value, ok := item.Value.(string)
		if !ok {
			value = stores.ValToString(item.Value)
		}
		env = append(env, fmt.Sprintf("%s=%s", key, value))
	}
	return env, nil
}

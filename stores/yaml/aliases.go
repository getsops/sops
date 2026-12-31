/*
Alias checker similar to how go-yaml avoids things such as the Billion Laughs attack.
(https://en.wikipedia.org/wiki/Billion_laughs_attack)

We can only rely on go-yaml to check the first document in a YAML file.
*/
package yaml //import "github.com/getsops/sops/v3/stores/yaml"

import (
	"fmt"

	"go.yaml.in/yaml/v3"
)

type aliasChecker struct {
	// The aliases being currently visited. Used to detect loops.
	aliases map[*yaml.Node]bool
	// The current alias handling depth.
	aliasDepth int
	// All aliases encountered.
	aliasCount int
	// All values encountered (both inside and outside aliases).
	valueCount int
}

func createAliasChecker() *aliasChecker {
	return &aliasChecker{
		aliases:    make(map[*yaml.Node]bool),
		aliasDepth: 0,
		aliasCount: 0,
		valueCount: 0,
	}
}

func (a *aliasChecker) enter(alias *yaml.Node) error {
	if a.aliases[alias] {
		return fmt.Errorf("Anchor %q value contains itself.", alias.Alias.Anchor)
	}
	a.aliasDepth += 1
	a.aliases[alias] = true
	return nil
}

func (a *aliasChecker) leave(alias *yaml.Node) {
	a.aliasDepth -= 1
	delete(a.aliases, alias)
}

const (
	// We adjust the ration in the following range:
	aliasRatioRangeLow  = 400000
	aliasRatioRangeHigh = 4000000
	// We tolerate 99% aliases at the start of the range,and 10% aliases at the end of the range.
	aliasRatioLow  = 0.99
	aliasRatioHigh = 0.10
)

func allowedAliasRatio(count int) float64 {
	switch {
	case count <= aliasRatioRangeLow:
		return aliasRatioLow
	case count >= aliasRatioRangeHigh:
		return aliasRatioHigh
	default:
		// Linear interpolation between low and high:
		return aliasRatioLow + (aliasRatioHigh-aliasRatioLow)*float64(count-aliasRatioRangeLow)/float64(aliasRatioRangeHigh-aliasRatioRangeLow)
	}
}

func (a *aliasChecker) value() error {
	a.valueCount += 1
	if a.aliasDepth > 0 {
		a.aliasCount += 1
		if a.aliasCount > 100 && a.valueCount > 1000 && float64(a.aliasCount)/float64(a.valueCount) > allowedAliasRatio(a.valueCount) {
			return fmt.Errorf("Document contains excessive aliasing.")
		}
	}
	return nil
}

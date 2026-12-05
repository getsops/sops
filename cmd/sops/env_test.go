package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/getsops/sops/v3"
)

func TestBuildExecEnvSkipsComplexValues(t *testing.T) {
	tree := sops.Tree{Branches: []sops.TreeBranch{{
		{Key: "DB_PASSWORD", Value: "secret"},
		{Key: "_meta_unencrypted", Value: sops.TreeBranch{{Key: "version", Value: 1}}},
		{Key: "PORTS", Value: []interface{}{"8000"}},
	}}}

	env, err := buildExecEnv(tree, true)
	if err != nil {
		t.Fatalf("buildExecEnv returned an error: %v", err)
	}
	if want := []string{"DB_PASSWORD=secret"}; !reflect.DeepEqual(env, want) {
		t.Fatalf("unexpected environment: got %#v, want %#v", env, want)
	}
}

func TestBuildExecEnvRejectsComplexValuesByDefault(t *testing.T) {
	tree := sops.Tree{Branches: []sops.TreeBranch{{
		{Key: "_meta_unencrypted", Value: sops.TreeBranch{{Key: "version", Value: 1}}},
	}}}

	_, err := buildExecEnv(tree, false)
	if err == nil || !strings.Contains(err.Error(), "_meta_unencrypted") {
		t.Fatalf("expected an error naming the offending key, got %v", err)
	}
}

package main

import (
	"fmt"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/cmd/sops/codes"
	"github.com/getsops/sops/v3/cmd/sops/common"
	"github.com/getsops/sops/v3/keyservice"
)

type setOpts struct {
	Cipher                    sops.Cipher
	InputStore                sops.Store
	OutputStore               sops.Store
	InputPath                 string
	IgnoreMAC                 bool
	TreePath                  []interface{}
	Value                     interface{}
	KeyServices               []keyservice.KeyServiceClient
	DecryptionOrder           []string
	AcceptUnencryptedComments bool
}

func set(opts setOpts) ([]byte, bool, error) {
	// Load the file
	// TODO: Issue #173: if the file does not exist, create it with the contents passed in as opts.Value
	tree, err := common.LoadEncryptedFileWithBugFixes(common.GenericDecryptOpts{
		Cipher:      opts.Cipher,
		InputStore:  opts.InputStore,
		InputPath:   opts.InputPath,
		IgnoreMAC:   opts.IgnoreMAC,
		KeyServices: opts.KeyServices,
	})
	if err != nil {
		return nil, false, err
	}

	// Decrypt the file
	dataKey, err := common.DecryptTree(common.DecryptTreeOpts{
		Cipher:                    opts.Cipher,
		IgnoreMac:                 opts.IgnoreMAC,
		Tree:                      tree,
		KeyServices:               opts.KeyServices,
		DecryptionOrder:           opts.DecryptionOrder,
		AcceptUnencryptedComments: opts.AcceptUnencryptedComments,
	})
	if err != nil {
		return nil, false, err
	}

	if err := tree.Branches[0].CheckSetPath(opts.TreePath); err != nil {
		return nil, false, err
	}

	// Set the value
	var changed bool
	tree.Branches[0], changed = tree.Branches[0].Set(opts.TreePath, opts.Value)

	if err, code := validateFileForEncryption(opts.OutputStore, tree.Branches); err != nil {
		return nil, false, common.NewExitError(err, code)
	}

	err = common.EncryptTree(common.EncryptTreeOpts{
		DataKey: dataKey, Tree: tree, Cipher: opts.Cipher,
	})
	if err != nil {
		return nil, false, err
	}

	encryptedFile, err := opts.OutputStore.EmitEncryptedFile(*tree)
	if err != nil {
		return nil, false, common.NewExitError(fmt.Sprintf("Could not marshal tree: %s", err), codes.ErrorDumpingTree)
	}
	return encryptedFile, changed, err
}

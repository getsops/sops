package main

import (
	"fmt"
	"slices"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/cmd/sops/codes"
	"github.com/getsops/sops/v3/cmd/sops/common"
	"github.com/getsops/sops/v3/keys"
	"github.com/getsops/sops/v3/keyservice"
)

type rotateOpts struct {
	Cipher                    sops.Cipher
	InputStore                sops.Store
	OutputStore               sops.Store
	InputPath                 string
	IgnoreMAC                 bool
	AddMasterKeys             []keys.MasterKey
	RemoveMasterKeys          []keys.MasterKey
	KeyServices               []keyservice.KeyServiceClient
	DecryptionOrder           []string
	AcceptUnencryptedComments bool
}

func rotate(opts rotateOpts) ([]byte, error) {
	tree, err := common.LoadEncryptedFileWithBugFixes(common.GenericDecryptOpts{
		Cipher:          opts.Cipher,
		InputStore:      opts.InputStore,
		InputPath:       opts.InputPath,
		IgnoreMAC:       opts.IgnoreMAC,
		KeyServices:     opts.KeyServices,
		DecryptionOrder: opts.DecryptionOrder,
	})
	if err != nil {
		return nil, err
	}

	keyGroups := slices.Clone(tree.Metadata.KeyGroups)
	// Add new master keys
	for _, key := range opts.AddMasterKeys {
		keyGroups[0] = append(keyGroups[0], key)
	}
	// Remove master keys
	for _, rmKey := range opts.RemoveMasterKeys {
		for i := range keyGroups {
			keyGroups[i] = slices.DeleteFunc(slices.Clone(keyGroups[i]), func(groupKey keys.MasterKey) bool {
				return rmKey.ToString() == groupKey.ToString()
			})
		}
	}

	tree, err = common.RotateEncryptedTree(tree, common.RotateTreeOpts{
		RejectKMSEncryptionContextBug: false,
		Cipher:                        opts.Cipher,
		IgnoreMAC:                     opts.IgnoreMAC,
		KeyServices:                   opts.KeyServices,
		DecryptionOrder:               opts.DecryptionOrder,
		AcceptUnencryptedComments:     opts.AcceptUnencryptedComments,
		NewKeyGroups:                  keyGroups,
		NewShamirThreshold:            tree.Metadata.ShamirThreshold,
	})
	if err != nil {
		return nil, err
	}

	encryptedFile, err := opts.OutputStore.EmitEncryptedFile(*tree)
	if err != nil {
		return nil, common.NewExitError(fmt.Sprintf("Could not marshal tree: %s", err), codes.ErrorDumpingTree)
	}
	return encryptedFile, nil
}

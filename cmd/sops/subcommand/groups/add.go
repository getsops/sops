package groups

import (
	"fmt"
	"os"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/cmd/sops/codes"
	"github.com/getsops/sops/v3/cmd/sops/common"
	"github.com/getsops/sops/v3/keyservice"
)

// AddOpts are the options for adding a key group to a SOPS file
type AddOpts struct {
	InputPath                 string
	InputStore                sops.Store
	OutputStore               sops.Store
	Group                     sops.KeyGroup
	ShamirThreshold           int
	InPlace                   bool
	KeyServices               []keyservice.KeyServiceClient
	DecryptionOrder           []string
	OutputMode                string
	Rotate                    bool
	Cipher                    sops.Cipher
	AcceptUnencryptedComments bool
}

// Add adds a key group to a SOPS file
func Add(opts AddOpts) error {
	tree, err := common.LoadEncryptedFile(opts.InputStore, opts.InputPath)
	if err != nil {
		return err
	}
	newKeyGroups := append(tree.Metadata.KeyGroups, opts.Group)
	newShamirThreshold := tree.Metadata.ShamirThreshold
	if opts.ShamirThreshold != 0 {
		newShamirThreshold = opts.ShamirThreshold
	}
	if opts.Rotate {
		tree, err = common.RotateEncryptedTree(tree, common.RotateTreeOpts{
			RejectKMSEncryptionContextBug: true,
			Cipher:                        opts.Cipher,
			IgnoreMAC:                     false,
			KeyServices:                   opts.KeyServices,
			DecryptionOrder:               opts.DecryptionOrder,
			AcceptUnencryptedComments:     opts.AcceptUnencryptedComments,
			NewKeyGroups:                  newKeyGroups,
			NewShamirThreshold:            newShamirThreshold,
		})
		if err != nil {
			return err
		}
	} else {
		dataKey, err := tree.Metadata.GetDataKeyWithKeyServices(opts.KeyServices, opts.DecryptionOrder)
		if err != nil {
			return common.NewExitError(err, codes.CouldNotRetrieveKey)
		}
		tree.Metadata.KeyGroups = newKeyGroups
		tree.Metadata.ShamirThreshold = newShamirThreshold
		errs := tree.Metadata.UpdateMasterKeysWithKeyServices(dataKey, opts.KeyServices)
		if len(errs) > 0 {
			return fmt.Errorf("error updating one or more master keys: %s", errs)
		}
	}
	output, err := opts.OutputStore.EmitEncryptedFile(*tree)
	if err != nil {
		return err
	}
	if opts.InPlace {
		return common.WriteFileInplace(opts.InputPath, output, opts.OutputMode)
	}
	_, err = os.Stdout.Write(output)
	return err
}

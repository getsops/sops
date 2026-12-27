package groups

import (
	"fmt"
	"os"
	"slices"

	"github.com/sirupsen/logrus"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/cmd/sops/codes"
	"github.com/getsops/sops/v3/cmd/sops/common"
	"github.com/getsops/sops/v3/keyservice"
	"github.com/getsops/sops/v3/logging"
)

var (
	log *logrus.Logger
)

func init() {
	log = logging.NewLogger("CMD")
}

// DeleteOpts are the options for deleting a key group from a SOPS file
type DeleteOpts struct {
	InputPath                 string
	InputStore                sops.Store
	OutputStore               sops.Store
	Group                     uint
	ShamirThreshold           int
	InPlace                   bool
	KeyServices               []keyservice.KeyServiceClient
	DecryptionOrder           []string
	OutputMode                string
	Rotate                    bool
	Cipher                    sops.Cipher
	AcceptUnencryptedComments bool
}

// Delete deletes a key group from a SOPS file
func Delete(opts DeleteOpts) error {
	tree, err := common.LoadEncryptedFile(opts.InputStore, opts.InputPath)
	if err != nil {
		return err
	}
	if opts.Group >= uint(len(tree.Metadata.KeyGroups)) {
		return fmt.Errorf("key group %d does not exist, the file has %d key group(s)", opts.Group, len(tree.Metadata.KeyGroups))
	}
	newKeyGroups := slices.Delete(slices.Clone(tree.Metadata.KeyGroups), int(opts.Group), int(opts.Group+1))
	newShamirThreshold := tree.Metadata.ShamirThreshold
	if opts.ShamirThreshold != 0 {
		newShamirThreshold = opts.ShamirThreshold
	}
	if len(newKeyGroups) < newShamirThreshold {
		return fmt.Errorf("removing this key group will make the Shamir threshold impossible to satisfy: "+
			"Shamir threshold is %d, but we only have %d key groups", newShamirThreshold,
			len(newKeyGroups))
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
		if newShamirThreshold == 1 {
			log.Warn("When existing keys are removed from a file, we strongly suggest to rotate the encryption key. You can use delete's --rotate option for that. Not rotating the encryption keys can give removed keys access to future versions of this file!")
		}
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

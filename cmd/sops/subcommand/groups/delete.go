package groups

import (
	"os"

	"fmt"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/cmd/sops/codes"
	"github.com/getsops/sops/v3/cmd/sops/common"
	"github.com/getsops/sops/v3/keyservice"
)

// DeleteOpts are the options for deleting a key group from a SOPS file
type DeleteOpts struct {
	InputPath       string
	InputStore      sops.Store
	OutputStore     sops.Store
	Group           uint
	ShamirThreshold int
	InPlace         bool
	KeyServices     []keyservice.KeyServiceClient
	DecryptionOrder []string
	OutputMode      string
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
	if opts.ShamirThreshold < 0 {
		return fmt.Errorf("the Shamir threshold must not be negative, got %d", opts.ShamirThreshold)
	}
	dataKey, err := tree.Metadata.GetDataKeyWithKeyServices(opts.KeyServices, opts.DecryptionOrder)
	if err != nil {
		return common.NewExitError(err, codes.CouldNotRetrieveKey)
	}
	tree.Metadata.KeyGroups = append(tree.Metadata.KeyGroups[:opts.Group], tree.Metadata.KeyGroups[opts.Group+1:]...)

	if opts.ShamirThreshold != 0 {
		tree.Metadata.ShamirThreshold = opts.ShamirThreshold
	}

	if len(tree.Metadata.KeyGroups) == 1 {
		// The threshold isn't used with a single key group, and 1 is invalid once there are more.
		tree.Metadata.ShamirThreshold = 0
	}

	if len(tree.Metadata.KeyGroups) < tree.Metadata.ShamirThreshold {
		return fmt.Errorf("removing this key group will make the Shamir threshold impossible to satisfy: "+
			"Shamir threshold is %d, but we only have %d key groups", tree.Metadata.ShamirThreshold,
			len(tree.Metadata.KeyGroups))
	}

	errs := tree.Metadata.UpdateMasterKeysWithKeyServices(dataKey, opts.KeyServices)
	if len(errs) > 0 {
		return fmt.Errorf("error updating one or more master keys: %s", errs)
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

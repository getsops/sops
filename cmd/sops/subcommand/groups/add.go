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
	InputPath       string
	InputStore      sops.Store
	OutputStore     sops.Store
	Group           sops.KeyGroup
	ShamirThreshold int
	InPlace         bool
	KeyServices     []keyservice.KeyServiceClient
	DecryptionOrder []string
	OutputMode      string
}

// Add adds a key group to a SOPS file
func Add(opts AddOpts) error {
	tree, err := common.LoadEncryptedFile(opts.InputStore, opts.InputPath)
	if err != nil {
		return err
	}
	dataKey, err := tree.Metadata.GetDataKeyWithKeyServices(opts.KeyServices, opts.DecryptionOrder)
	if err != nil {
		return common.NewExitError(err, codes.CouldNotRetrieveKey)
	}
	tree.Metadata.KeyGroups = append(tree.Metadata.KeyGroups, opts.Group)

	if opts.ShamirThreshold != 0 {
		tree.Metadata.ShamirThreshold = opts.ShamirThreshold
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

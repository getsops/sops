package main

import (
	"bytes"
	"fmt"
	"os"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/cmd/sops/codes"
	"github.com/getsops/sops/v3/cmd/sops/common"
	"github.com/getsops/sops/v3/keyservice"
	"github.com/getsops/sops/v3/version"
)

type replaceOpts struct {
	Cipher                    sops.Cipher
	InputStore                sops.Store
	OutputStore               sops.Store
	InputPath                 string
	IgnoreMAC                 bool
	Plaintext                 []byte
	KeyServices               []keyservice.KeyServiceClient
	DecryptionOrder           []string
	AcceptUnencryptedComments bool
}

// replace returns the encrypted file with its contents replaced by
// opts.Plaintext, and whether the contents differ from the current ones.
func replace(opts replaceOpts) ([]byte, bool, error) {
	// Some stores accept empty input. Reject it for all of them, since it is
	// also what a failed command at the start of a pipeline leaves on stdin.
	if len(bytes.TrimSpace(opts.Plaintext)) == 0 {
		return nil, false, common.NewExitError(&needAtLeastOneDocument{}, codes.NeedAtLeastOneDocument)
	}
	branches, err := opts.InputStore.LoadPlainFile(opts.Plaintext)
	if err != nil {
		return nil, false, common.NewExitError(fmt.Sprintf("Error unmarshalling plaintext: %s", err), codes.CouldNotReadInputFile)
	}
	if err, code := validateFileForEncryption(opts.OutputStore, branches); err != nil {
		return nil, false, common.NewExitError(err, code)
	}

	// Load the file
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

	// Decrypt the file. Besides returning the data key, this makes the cipher
	// remember the IVs, so that unchanged values are encrypted to the same
	// ciphertext again.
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

	// Compare the contents before encryption, which modifies the tree. Current
	// contents that cannot be written as plaintext can still be replaced.
	newPlaintext, err := opts.OutputStore.EmitPlainFile(branches)
	if err != nil {
		return nil, false, common.NewExitError(fmt.Sprintf("Could not marshal tree: %s", err), codes.ErrorDumpingTree)
	}
	oldPlaintext, err := opts.OutputStore.EmitPlainFile(tree.Branches)
	changed := err != nil || !bytes.Equal(oldPlaintext, newPlaintext)

	// Replace the contents
	tree.Branches = branches
	needVersionUpdated, err := version.AIsNewerThanB(version.Version, tree.Metadata.Version)
	if err != nil {
		return nil, false, common.NewExitError(fmt.Sprintf("Failed to compare document version %q with program version %q: %v", tree.Metadata.Version, version.Version, err), codes.FailedToCompareVersions)
	}
	if needVersionUpdated {
		tree.Metadata.Version = version.Version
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
	return encryptedFile, changed, nil
}

func isSameFile(path1, path2 string) bool {
	info1, err1 := os.Stat(path1)
	info2, err2 := os.Stat(path2)
	return err1 == nil && err2 == nil && os.SameFile(info1, info2)
}

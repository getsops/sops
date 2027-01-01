package updatekeys

import (
	"fmt"
	logger "log"
	"os"
	"path/filepath"
	"slices"

	"github.com/sirupsen/logrus"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/cmd/sops/codes"
	"github.com/getsops/sops/v3/cmd/sops/common"
	"github.com/getsops/sops/v3/config"
	"github.com/getsops/sops/v3/keys"
	"github.com/getsops/sops/v3/keyservice"
	"github.com/getsops/sops/v3/logging"
)

const (
	// Do not rotate file encryption key.
	RotateNever = "never"
	// Rotate file encryption key when keys were removed or added, or when the Shamir threshold changes.
	RotateKeyChange = "on-change"
	// Rotate file encryption key when keys were removed.
	RotateRemoval = "on-removal"
	// The default is to not rotate the file encryption key.
	RotateDefault = RotateNever
)

var (
	log *logrus.Logger
)

func init() {
	log = logging.NewLogger("CMD")
}

func CheckRotateFlag(rotate string) error {
	if rotate == "" || rotate == RotateNever || rotate == RotateKeyChange || rotate == RotateRemoval {
		return nil
	}
	return fmt.Errorf("--rotate must be one of '%s', '%s', or '%s'", RotateNever, RotateKeyChange, RotateRemoval)
}

// Opts represents key operation options and config
type Opts struct {
	InputPath                 string
	ShamirThreshold           int
	KeyServices               []keyservice.KeyServiceClient
	DecryptionOrder           []string
	Interactive               bool
	EnsureConfigOrder         bool
	UseConfigShamirThreshold  bool
	ConfigPath                string
	InputType                 string
	OutputMode                string
	Rotate                    string
	Cipher                    sops.Cipher
	AcceptUnencryptedComments bool
}

// UpdateKeys update the keys for a given file
func UpdateKeys(opts Opts) error {
	path, err := filepath.Abs(opts.InputPath)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("can't operate on a directory")
	}
	opts.InputPath = path
	return updateFile(opts)
}

func updateFile(opts Opts) error {
	sc, err := config.LoadStoresConfig(opts.ConfigPath)
	if err != nil {
		return err
	}
	store, err := common.DefaultStoreForPathOrFormat(sc, opts.InputPath, opts.InputType)
	if err != nil {
		return fmt.Errorf("invalid --input-type: %w", err)
	}
	logger.Printf("Syncing keys for file %s", opts.InputPath)
	tree, err := common.LoadEncryptedFile(store, opts.InputPath)
	if err != nil {
		return err
	}
	conf, err := config.LoadCreationRuleForFile(opts.ConfigPath, opts.InputPath, make(map[string]*string))
	if err != nil {
		return err
	}
	if conf == nil {
		return fmt.Errorf("The config file %s does not contain any creation rule", opts.ConfigPath)
	}

	diffs := common.DiffKeyGroups(tree.Metadata.KeyGroups, conf.KeyGroups, opts.EnsureConfigOrder)
	keysWillChange := slices.ContainsFunc(diffs, func(diff common.Diff) bool {
		return len(diff.Added) > 0 || len(diff.Removed) > 0 || diff.OrderChanged
	})

	shamirThreshold := tree.Metadata.ShamirThreshold
	if opts.UseConfigShamirThreshold {
		shamirThreshold = conf.ShamirThreshold
	}
	if opts.ShamirThreshold != 0 {
		shamirThreshold = opts.ShamirThreshold
	}
	shamirThreshold = min(shamirThreshold, len(conf.KeyGroups))
	if shamirThreshold == 1 && opts.ShamirThreshold != 1 {
		// The threshold isn't used with a single key group, and 1 is invalid once there are more.
		shamirThreshold = 0
	}
	var shamirThresholdWillChange = tree.Metadata.ShamirThreshold != shamirThreshold

	if !keysWillChange && !shamirThresholdWillChange {
		logger.Printf("File %s already up to date", opts.InputPath)
		return nil
	}
	fmt.Printf("The following changes will be made to the file's groups:\n")
	common.PrettyPrintShamirDiff(tree.Metadata.ShamirThreshold, shamirThreshold)
	common.PrettyPrintDiffs(diffs)

	if opts.Interactive {
		var response string
		for response != "y" && response != "n" {
			fmt.Printf("Is this okay? (y/n):")
			_, err = fmt.Scanln(&response)
			if err != nil {
				return err
			}
		}
		if response == "n" {
			logger.Printf("File %s left unchanged", opts.InputPath)
			return nil
		}
	}
	shouldRotate := false
	if opts.Rotate == RotateKeyChange {
		shouldRotate = shamirThresholdWillChange || slices.ContainsFunc(diffs, func(diff common.Diff) bool {
			return len(diff.Added) > 0 || len(diff.Removed) > 0
		})
	}
	if opts.Rotate == RotateRemoval {
		shouldRotate = slices.ContainsFunc(diffs, func(diff common.Diff) bool {
			return len(diff.Removed) > 0
		})
	}
	rotateSuffix := ""
	if shouldRotate {
		tree, err = common.RotateEncryptedTree(tree, common.RotateTreeOpts{
			RejectKMSEncryptionContextBug: true,
			Cipher:                        opts.Cipher,
			IgnoreMAC:                     false,
			KeyServices:                   opts.KeyServices,
			DecryptionOrder:               opts.DecryptionOrder,
			AcceptUnencryptedComments:     opts.AcceptUnencryptedComments,
			NewKeyGroups:                  conf.KeyGroups,
			NewShamirThreshold:            shamirThreshold,
		})
		if err != nil {
			return err
		}
		rotateSuffix = " and encryption key rotated"
	} else {
		if slices.ContainsFunc(diffs, func(diff common.Diff) bool {
			return len(diff.Removed) > 0
		}) {
			log.Warn("When existing keys are removed from a file, we strongly suggest to rotate the encryption key. You can use updatekey's --rotate option for that. Not rotating the encryption keys can give removed keys access to future versions of this file!")
		}
		key, err := tree.Metadata.GetDataKeyWithKeyServices(opts.KeyServices, opts.DecryptionOrder)
		if err != nil {
			return common.NewExitError(err, codes.CouldNotRetrieveKey)
		}
		oldGroups := tree.Metadata.KeyGroups
		tree.Metadata.KeyGroups = conf.KeyGroups
		tree.Metadata.ShamirThreshold = shamirThreshold
		toEncrypt := &tree.Metadata
		// With a single key group every key encrypts the data key itself, so keys
		// that stay keep their ciphertext and only added keys are encrypted. With
		// several groups each key encrypts a Shamir share, and the shares are
		// split again, so every key is encrypted anew.
		// An empty group is left to UpdateMasterKeys, which rejects it.
		if len(oldGroups) == 1 && len(conf.KeyGroups) == 1 && len(conf.KeyGroups[0]) > 0 {
			keepEncryptedKeys(conf.KeyGroups[0], oldGroups[0])
			var added sops.KeyGroup
			for _, key := range conf.KeyGroups[0] {
				if len(key.EncryptedDataKey()) == 0 {
					added = append(added, key)
				}
			}
			toEncrypt = nil
			if len(added) > 0 {
				toEncrypt = &sops.Metadata{KeyGroups: []sops.KeyGroup{added}}
			}
		}
		if toEncrypt != nil {
			errs := toEncrypt.UpdateMasterKeysWithKeyServices(key, opts.KeyServices)
			if len(errs) > 0 {
				return fmt.Errorf("error updating one or more master keys: %s", errs)
			}
		}
	}
	output, err := store.EmitEncryptedFile(*tree)
	if err != nil {
		return common.NewExitError(fmt.Sprintf("Could not marshal tree: %s", err), codes.ErrorDumpingTree)
	}
	err = common.WriteFileInplace(opts.InputPath, output, opts.OutputMode)
	if err != nil {
		return err
	}
	logger.Printf("File %s synced with new keys%s", opts.InputPath, rotateSuffix)
	return nil
}

// keepEncryptedKeys replaces each key in group that is also in old with the
// key from old, which carries the encrypted data key.
func keepEncryptedKeys(group, old sops.KeyGroup) {
	existing := make(map[string]keys.MasterKey, len(old))
	for _, key := range old {
		existing[key.ToString()] = key
	}
	for i, key := range group {
		if kept, ok := existing[key.ToString()]; ok {
			group[i] = kept
		}
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

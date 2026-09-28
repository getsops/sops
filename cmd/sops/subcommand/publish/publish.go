package publish

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/cmd/sops/codes"
	"github.com/getsops/sops/v3/cmd/sops/common"
	"github.com/getsops/sops/v3/config"
	"github.com/getsops/sops/v3/keyservice"
	"github.com/getsops/sops/v3/logging"
	"github.com/getsops/sops/v3/publish"

	"github.com/sirupsen/logrus"
)

var log *logrus.Logger

func init() {
	log = logging.NewLogger("PUBLISH")
}

// Opts represents publish options and config
type Opts struct {
	Interactive               bool
	Cipher                    sops.Cipher
	ConfigPath                string
	InputPath                 string
	KeyServices               []keyservice.KeyServiceClient
	DecryptionOrder           []string
	InputStore                sops.Store
	OmitExtensions            bool
	Recursive                 bool
	RootPath                  string
	AcceptUnencryptedComments bool
}

// Run publish operation
func Run(opts Opts) error {
	var fileContents []byte
	path, err := filepath.Abs(opts.InputPath)
	if err != nil {
		return err
	}

	conf, err := config.LoadDestinationRuleForFile(opts.ConfigPath, opts.InputPath, make(map[string]*string))
	if err != nil {
		if opts.Recursive && errors.Is(err, config.ErrNoMatchingDestination) {
			fmt.Printf("Skipping %s: no matching destination rule\n", path)
			return nil
		}
		return err
	}
	if conf.Destination == nil {
		return errors.New("no destination configured for this file")
	}

	destinationPath, err := getDestinationPath(opts, path, opts.OmitExtensions || conf.OmitExtensions)
	if err != nil {
		return err
	}

	// Check that this is a sops-encrypted file
	tree, err := common.LoadEncryptedFile(opts.InputStore, opts.InputPath)
	if err != nil {
		return err
	}

	data := map[string]interface{}{}

	switch conf.Destination.(type) {
	case *publish.S3Destination, *publish.GCSDestination:
		// Re-encrypt if settings exist to do so
		if len(conf.KeyGroups[0]) != 0 {
			log.Debug("Re-encrypting tree before publishing")
			_, err = common.DecryptTree(common.DecryptTreeOpts{
				Cipher:                    opts.Cipher,
				IgnoreMac:                 false,
				Tree:                      tree,
				KeyServices:               opts.KeyServices,
				DecryptionOrder:           opts.DecryptionOrder,
				AcceptUnencryptedComments: opts.AcceptUnencryptedComments,
			})
			if err != nil {
				return err
			}

			diffs := common.DiffKeyGroups(tree.Metadata.KeyGroups, conf.KeyGroups, false)
			keysWillChange := false
			for _, diff := range diffs {
				if len(diff.Added) > 0 || len(diff.Removed) > 0 {
					keysWillChange = true
				}
			}
			if keysWillChange {
				fmt.Printf("The following changes will be made to the file's key groups:\n")
				common.PrettyPrintDiffs(diffs)
			}

			tree.Metadata = common.MetadataFromEncryptionConfig(common.EncryptConfig{
				KeyGroups:               conf.KeyGroups,
				UnencryptedSuffix:       conf.UnencryptedSuffix,
				EncryptedSuffix:         conf.EncryptedSuffix,
				UnencryptedRegex:        conf.UnencryptedRegex,
				EncryptedRegex:          conf.EncryptedRegex,
				UnencryptedCommentRegex: conf.UnencryptedCommentRegex,
				EncryptedCommentRegex:   conf.EncryptedCommentRegex,
				MACOnlyEncrypted:        conf.MACOnlyEncrypted,
				GroupThreshold:          conf.ShamirThreshold,
			})
			// Same default as when encrypting a file. Files without any of these settings
			// are decrypted with the default suffix, so it also has to be used here.
			if conf.UnencryptedSuffix == "" && conf.EncryptedSuffix == "" && conf.UnencryptedRegex == "" &&
				conf.EncryptedRegex == "" && conf.UnencryptedCommentRegex == "" && conf.EncryptedCommentRegex == "" {
				tree.Metadata.UnencryptedSuffix = sops.DefaultUnencryptedSuffix
			}

			dataKey, errs := tree.GenerateDataKeyWithKeyServices(opts.KeyServices)
			if len(errs) > 0 {
				err = fmt.Errorf("Could not generate data key: %s", errs)
				return err
			}

			err = common.EncryptTree(common.EncryptTreeOpts{
				DataKey: dataKey,
				Tree:    tree,
				Cipher:  opts.Cipher,
			})
			if err != nil {
				return err
			}

			fileContents, err = opts.InputStore.EmitEncryptedFile(*tree)
			if err != nil {
				return common.NewExitError(fmt.Sprintf("Could not marshal tree: %s", err), codes.ErrorDumpingTree)
			}
		} else {
			fileContents, err = os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("could not read file: %s", err)
			}
		}
	case *publish.VaultDestination:
		_, err = common.DecryptTree(common.DecryptTreeOpts{
			Cipher:                    opts.Cipher,
			IgnoreMac:                 false,
			Tree:                      tree,
			KeyServices:               opts.KeyServices,
			DecryptionOrder:           opts.DecryptionOrder,
			AcceptUnencryptedComments: opts.AcceptUnencryptedComments,
		})
		if err != nil {
			return err
		}
		data, err = sops.EmitAsMap(tree.Branches)
		if err != nil {
			return err
		}
	}

	if opts.Interactive {
		var response string
		for response != "y" && response != "n" {
			fmt.Printf("uploading %s to %s ? (y/n): ", path, conf.Destination.Path(destinationPath))
			_, err := fmt.Scanln(&response)
			if err != nil {
				return err
			}
		}
		if response == "n" {
			msg := fmt.Sprintf("Publication of %s canceled", path)
			if opts.Recursive {
				fmt.Println(msg)
				return nil
			} else {
				return errors.New(msg)
			}
		}
	}

	switch dest := conf.Destination.(type) {
	case *publish.S3Destination, *publish.GCSDestination:
		err = dest.Upload(fileContents, destinationPath)
	case *publish.VaultDestination:
		err = dest.UploadUnencrypted(data, destinationPath)
	}

	if err != nil {
		return err
	}

	return nil
}

// getDestinationPath returns the path of the file in the destination, always with forward slashes
func getDestinationPath(opts Opts, path string, omitExtensions bool) (string, error) {
	_, destinationPath := filepath.Split(path)
	if opts.Recursive {
		var err error
		destinationPath, err = filepath.Rel(opts.RootPath, opts.InputPath)
		if err != nil {
			return "", err
		}
	}
	// The name of a file such as .env is not an extension
	if ext := filepath.Ext(path); omitExtensions && ext != filepath.Base(path) {
		destinationPath = strings.TrimSuffix(destinationPath, ext)
	}
	return filepath.ToSlash(destinationPath), nil
}

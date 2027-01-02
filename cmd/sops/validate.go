package main

import (
	"errors"
	"fmt"

	"github.com/sirupsen/logrus"
	"github.com/urfave/cli"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/aes"
	"github.com/getsops/sops/v3/cmd/sops/codes"
	"github.com/getsops/sops/v3/cmd/sops/common"
	"github.com/getsops/sops/v3/keyservice"
	"github.com/getsops/sops/v3/logging"
)

type validateOpts struct {
	Cipher                    sops.Cipher
	InputStore                sops.Store
	InputPath                 string
	KeyServices               []keyservice.KeyServiceClient
	DecryptionOrder           []string
	AcceptUnencryptedComments bool
}

// validate checks that a file can be loaded and decrypted, including its MAC.
// The decrypted tree is discarded and the file is never written to.
func validate(opts validateOpts) error {
	tree, err := common.LoadEncryptedFile(opts.InputStore, opts.InputPath)
	if err != nil {
		return validationError(err)
	}
	_, err = common.DecryptTree(common.DecryptTreeOpts{
		Cipher:                    opts.Cipher,
		Tree:                      tree,
		KeyServices:               opts.KeyServices,
		DecryptionOrder:           opts.DecryptionOrder,
		AcceptUnencryptedComments: opts.AcceptUnencryptedComments,
		RedactCommentContents:     true,
	})
	if err != nil {
		return validationError(err)
	}
	return nil
}

// validationError replaces err with a description that cannot quote file
// contents: parser and cipher errors may include values from the file.
func validationError(err error) error {
	code := codes.ErrorGeneric
	reason := "the file could not be parsed as a SOPS file in the expected format"

	var exitErr *cli.ExitError
	if errors.Is(err, sops.MetadataNotFound) {
		reason = "no SOPS metadata found"
	} else if errors.As(err, &exitErr) {
		code = exitErr.ExitCode()
		switch code {
		case codes.CouldNotReadInputFile:
			reason = "the file could not be read"
		case codes.CouldNotRetrieveKey:
			// Errors from the master keys do not involve the file's values.
			reason = exitErr.Error()
		case codes.MacMismatch:
			reason = "MAC verification failed"
		default:
			reason = "the file's values could not be decrypted"
		}
	}
	return common.NewExitError(fmt.Sprintf("Error: SOPS validation failed\nReason: %s", reason), code)
}

func validateCommand(flags []cli.Flag) cli.Command {
	return cli.Command{
		Name:      "validate",
		Usage:     "check that a file can be decrypted, without printing or writing its contents",
		ArgsUsage: `file`,
		Flags: concatFlags([]cli.Flag{
			cli.StringFlag{
				Name:  "input-type",
				Usage: "currently json, yaml, dotenv, ini and binary are supported. If not set, sops will use the file's extension to determine the type",
			},
			cli.StringFlag{
				Name:   "decryption-order",
				Usage:  "comma separated list of decryption key types",
				EnvVar: "SOPS_DECRYPTION_ORDER",
			},
		}, flags),
		Action: func(c *cli.Context) error {
			warnGlobalFlagsShadowedBySubcommand(c)
			if c.GlobalBool("verbose") {
				logging.SetLevel(logrus.DebugLevel)
			}
			if c.NArg() == 0 {
				return common.NewExitError("Error: no file specified", codes.NoFileSpecified)
			}
			// Do not let extra files pass unchecked.
			if c.NArg() > 1 {
				return common.NewExitError("Error: validate accepts exactly one file", codes.ErrorConflictingParameters)
			}
			fileName := c.Args()[0]
			inputStore, err := inputStore(c, fileName)
			if err != nil {
				return toExitError(err)
			}
			order, err := decryptionOrder(c.String("decryption-order"))
			if err != nil {
				return toExitError(err)
			}
			err = validate(validateOpts{
				Cipher:                    aes.NewCipher(),
				InputStore:                inputStore,
				InputPath:                 fileName,
				KeyServices:               keyservices(c),
				DecryptionOrder:           order,
				AcceptUnencryptedComments: c.Bool("accept-unencrypted-comments"),
			})
			if err != nil {
				return err
			}
			fmt.Printf("Valid SOPS file: %s\nDecryption key validation: OK\n", fileName)
			return nil
		},
	}
}

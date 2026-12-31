package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/getsops/sops/v3"
	"github.com/getsops/sops/v3/cmd/sops/codes"
	"github.com/getsops/sops/v3/cmd/sops/common"
	"github.com/getsops/sops/v3/keyservice"
	"github.com/getsops/sops/v3/version"
	"github.com/google/shlex"
	exec "golang.org/x/sys/execabs"
)

type editOpts struct {
	Cipher                    sops.Cipher
	InputStore                common.Store
	OutputStore               common.Store
	InputPath                 string
	IgnoreMAC                 bool
	KeyServices               []keyservice.KeyServiceClient
	DecryptionOrder           []string
	ShowMasterKeys            bool
	AcceptUnencryptedComments bool
	// loadedFileState, if non-nil, receives the state of the file as it was
	// before the file was loaded. The caller checks it once immediately
	// before writing the edited result.
	loadedFileState **common.FileState
}

type editExampleOpts struct {
	editOpts
	common.EncryptConfig
}

type runEditorUntilOkOpts struct {
	TmpFileName    string
	OriginalHash   []byte
	InputStore     sops.Store
	OutputStore    common.Store
	ShowMasterKeys bool
	Tree           *sops.Tree
}

func editExample(opts editExampleOpts) ([]byte, error) {
	fileBytes := opts.InputStore.EmitExample()
	branches, err := opts.InputStore.LoadPlainFile(fileBytes)
	if err != nil {
		return nil, common.NewExitError(fmt.Sprintf("Error unmarshalling file: %s", err), codes.CouldNotReadInputFile)
	}
	path, err := filepath.Abs(opts.InputPath)
	if err != nil {
		return nil, err
	}
	tree := sops.Tree{
		Branches: branches,
		Metadata: common.MetadataFromEncryptionConfig(opts.EncryptConfig),
		FilePath: path,
	}

	// Generate a data key
	dataKey, errs := tree.GenerateDataKeyWithKeyServices(opts.KeyServices)
	if len(errs) > 0 {
		return nil, common.NewExitError(fmt.Sprintf("Error encrypting the data key with one or more master keys: %s", errs), codes.CouldNotRetrieveKey)
	}

	return editTree(opts.editOpts, &tree, dataKey)
}

func edit(opts editOpts) ([]byte, error) {
	// Capture the file's state before loading it, so that any change made
	// while loading, during decryption, or while editing is detected before
	// writing.
	loaded, stateErr := common.CaptureFileState(opts.InputPath)

	// Load the file
	tree, err := common.LoadEncryptedFileWithBugFixes(common.GenericDecryptOpts{
		Cipher:      opts.Cipher,
		InputStore:  opts.InputStore,
		InputPath:   opts.InputPath,
		IgnoreMAC:   opts.IgnoreMAC,
		KeyServices: opts.KeyServices,
	})
	if err != nil {
		return nil, err
	}
	if stateErr != nil {
		return nil, common.NewExitError(fmt.Sprintf("Could not read input file: %s", stateErr), codes.CouldNotReadInputFile)
	}
	if opts.loadedFileState != nil {
		*opts.loadedFileState = loaded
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
		return nil, err
	}

	return editTree(opts, tree, dataKey)
}

// rejectChangedFile checks whether the file has changed since loaded was
// captured. If it has, or the file can no longer be inspected, the edited
// result is saved beside the file and an error is returned so the caller does
// not overwrite the change.
func rejectChangedFile(loaded *common.FileState, edited []byte) error {
	changed, err := loaded.Changed()
	if !changed {
		return nil
	}

	path := loaded.Path()
	saved, saveErr := preserveEditedResult(path, edited)
	reason := "changed while it was being edited"
	if err != nil {
		reason = fmt.Sprintf("could not be checked after editing (%s)", err)
	}
	if saveErr != nil {
		return common.NewExitError(fmt.Sprintf("%s %s, and the edited result could not be saved: %s. The file was not overwritten.", path, reason, saveErr), codes.CouldNotWriteOutputFile)
	}
	return common.NewExitError(fmt.Sprintf("%s %s. It was left unchanged, and the edited result was saved to %s.", path, reason, saved), codes.CouldNotWriteOutputFile)
}

// preserveEditedResult writes content to a new file in the same directory as
// path and returns that file's name. The file is created with owner-only
// permissions, and the extension of path is kept so the format can still be
// detected.
func preserveEditedResult(path string, content []byte) (string, error) {
	// Reserve a unique name, then let the common write helper create the file.
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".sops-edit-*"+filepath.Ext(path))
	if err != nil {
		return "", err
	}
	name := f.Name()
	if err := f.Close(); err != nil {
		os.Remove(name)
		return "", err
	}
	if err := common.WriteFileOrStdout(name, content, false, common.OutputModeOwnerAlways); err != nil {
		os.Remove(name)
		return "", err
	}
	return name, nil
}

type cancelError struct{}

func (err *cancelError) Error() string {
	return "User canceled operation"
}

type editTreeResult struct {
	value []byte
	err   error
}

func createError(err error) editTreeResult {
	return editTreeResult{
		value: nil,
		err:   err,
	}
}

func editTree(opts editOpts, tree *sops.Tree, dataKey []byte) ([]byte, error) {
	// Create temporary file for editing
	tmpdir, err := os.MkdirTemp("", "")
	if err != nil {
		return nil, common.NewExitError(fmt.Sprintf("Could not create temporary directory: %s", err), codes.CouldNotWriteOutputFile)
	}
	defer os.RemoveAll(tmpdir)

	tmpfile, err := os.Create(filepath.Join(tmpdir, filepath.Base(opts.InputPath)))
	if err != nil {
		return nil, common.NewExitError(fmt.Sprintf("Could not create temporary file: %s", err), codes.CouldNotWriteOutputFile)
	}
	// Ensure that in any case, the temporary file is always closed.
	defer tmpfile.Close()
	// Ensure that the file is read+write for owner only.
	if err = tmpfile.Chmod(0600); err != nil {
		return nil, common.NewExitError(fmt.Sprintf("Could not change permissions of temporary file to read-write for owner only: %s", err), codes.CouldNotWriteOutputFile)
	}

	tmpfileName := tmpfile.Name()

	// Catch when the user presses Ctrl+C, closes the terminal, or kills SOPS.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGINT, syscall.SIGTERM, syscall.SIGKILL, syscall.SIGHUP)
	defer stop()

	result := make(chan editTreeResult, 1)

	// This goroutine handles signals that exit SOPS, that usually lead to termination
	// before editTree() can clean up the temporary directory and file.
	go func() {
		<-ctx.Done()
		result <- createError(&cancelError{})
	}()

	// This goroutine handles regular execution of editing.
	go func() {
		result <- editTreeImpl(tmpfile, tmpfileName, opts, tree, dataKey)
	}()

	// Wait until the first result shows up (either an exit is requested, or editTreeImpl returns).
	res := <-result
	return res.value, res.err
}

func editTreeImpl(tmpfile *os.File, tmpfileName string, opts editOpts, tree *sops.Tree, dataKey []byte) editTreeResult {
	// Write to temporary file
	var out []byte
	var err error
	if opts.ShowMasterKeys {
		out, err = opts.OutputStore.EmitEncryptedFile(*tree)
	} else {
		out, err = opts.OutputStore.EmitPlainFile(tree.Branches)
	}
	if err != nil {
		return createError(common.NewExitError(fmt.Sprintf("Could not marshal tree: %s", err), codes.ErrorDumpingTree))
	}
	_, err = tmpfile.Write(out)
	if err != nil {
		return createError(common.NewExitError(fmt.Sprintf("Could not write output file: %s", err), codes.CouldNotWriteOutputFile))
	}

	// Compute file hash to detect if the file has been edited
	origHash, err := hashFile(tmpfileName)
	if err != nil {
		return createError(common.NewExitError(fmt.Sprintf("Could not hash file: %s", err), codes.CouldNotReadInputFile))
	}

	// Close the temporary file, so that an editor can open it.
	// We need to do this because some editors (e.g. VSCode) will refuse to
	// open a file on Windows due to the Go standard library not opening
	// files with shared delete access.
	if err := tmpfile.Close(); err != nil {
		return createError(err)
	}

	oldKeyGroups, oldShamirThreshold := tree.Metadata.KeyGroups, tree.Metadata.ShamirThreshold

	for {
		// Let the user edit the file
		err = runEditorUntilOk(runEditorUntilOkOpts{
			InputStore:     opts.InputStore,
			OutputStore:    opts.OutputStore,
			OriginalHash:   origHash,
			TmpFileName:    tmpfileName,
			ShowMasterKeys: opts.ShowMasterKeys,
			Tree:           tree})
		if err != nil {
			return createError(err)
		}

		encryptedFile, err := encryptEditedTree(opts, tree, dataKey, oldKeyGroups, oldShamirThreshold)
		if err == nil {
			return editTreeResult{
				value: encryptedFile,
				err:   nil,
			}
		}
		log.WithField(
			"error",
			err,
		).Error("Could not encrypt the edited file. " + pressKeyMsg)
		if waitForKeyPress() != nil {
			// Nobody can retry, so report why the encryption failed
			return createError(err)
		}
	}
}

func encryptEditedTree(opts editOpts, tree *sops.Tree, dataKey []byte, oldKeyGroups []sops.KeyGroup, oldShamirThreshold int) ([]byte, error) {
	// If the user changed the master keys, the data key has to be encrypted again
	keysChanged := tree.Metadata.ShamirThreshold != oldShamirThreshold
	for _, diff := range common.DiffKeyGroups(oldKeyGroups, tree.Metadata.KeyGroups, false) {
		keysChanged = keysChanged || len(diff.Added) > 0 || len(diff.Removed) > 0
	}
	if keysChanged {
		errs := tree.Metadata.UpdateMasterKeysWithKeyServices(dataKey, opts.KeyServices)
		if len(errs) > 0 {
			return nil, common.NewExitError(fmt.Sprintf("Error encrypting the data key with one or more master keys: %s", errs), codes.CouldNotRetrieveKey)
		}
	}

	// Encrypt the file
	err := common.EncryptTree(common.EncryptTreeOpts{
		DataKey: dataKey, Tree: tree, Cipher: opts.Cipher,
	})
	if err != nil {
		return nil, err
	}

	// Output the file
	encryptedFile, err := opts.OutputStore.EmitEncryptedFile(*tree)
	if err != nil {
		return nil, common.NewExitError(fmt.Sprintf("Could not marshal tree: %s", err), codes.ErrorDumpingTree)
	}
	return encryptedFile, nil
}

const pressKeyMsg = "Press enter to return to the editor, or Ctrl+C to exit."

func waitForKeyPress() error {
	if _, err := bufio.NewReader(os.Stdin).ReadByte(); err != nil {
		return common.NewExitError(fmt.Sprintf("Could not wait for a key press: %s", err), codes.CouldNotReadInputFile)
	}
	return nil
}

func runEditorUntilOk(opts runEditorUntilOkOpts) error {
	for {
		err := runEditor(opts.TmpFileName)
		if err != nil {
			return common.NewExitError(fmt.Sprintf("Could not run editor: %s", err), codes.NoEditorFound)
		}
		newHash, err := hashFile(opts.TmpFileName)
		if err != nil {
			return common.NewExitError(fmt.Sprintf("Could not hash file: %s", err), codes.CouldNotReadInputFile)
		}
		if bytes.Equal(newHash, opts.OriginalHash) {
			return common.NewExitError("File has not changed, exiting.", codes.FileHasNotBeenModified)
		}
		edited, err := os.ReadFile(opts.TmpFileName)
		if err != nil {
			return common.NewExitError(fmt.Sprintf("Could not read edited file: %s", err), codes.CouldNotReadInputFile)
		}
		newBranches, err := opts.InputStore.LoadPlainFile(edited)
		if err != nil {
			log.WithField(
				"error",
				err,
			).Errorf("Could not load tree, probably due to invalid syntax. " + pressKeyMsg)
			if err := waitForKeyPress(); err != nil {
				return err
			}
			continue
		}
		if opts.ShowMasterKeys {
			// The file is not actually encrypted, but it contains SOPS
			// metadata
			t, err := opts.InputStore.LoadEncryptedFile(edited)
			if err == nil {
				err = t.Metadata.CheckRegexes()
			}
			if err != nil {
				log.WithField(
					"error",
					err,
				).Errorf("SOPS metadata is invalid. " + pressKeyMsg)
				if err := waitForKeyPress(); err != nil {
					return err
				}
				continue
			}
			// Replace the whole tree, because otherwise newBranches would
			// contain the SOPS metadata. The caller's tree has to be updated
			// in place, since the caller encrypts and emits that tree.
			t.FilePath = opts.Tree.FilePath
			*opts.Tree = t
		} else {
			if userErr, _ := validateFileForEncryption(opts.OutputStore, newBranches); userErr != nil {
				log.WithField(
					"error",
					userErr.UserError(),
				).Errorf("Tree not valid for encryption. " + pressKeyMsg)
				if err := waitForKeyPress(); err != nil {
					return err
				}
				continue
			}
			opts.Tree.Branches = newBranches
		}
		needVersionUpdated, err := version.AIsNewerThanB(version.Version, opts.Tree.Metadata.Version)
		if err != nil {
			return common.NewExitError(fmt.Sprintf("Failed to compare document version %q with program version %q: %v", opts.Tree.Metadata.Version, version.Version, err), codes.FailedToCompareVersions)
		}
		if needVersionUpdated {
			opts.Tree.Metadata.Version = version.Version
		}
		if opts.Tree.Metadata.MasterKeyCount() == 0 {
			log.Error("No master keys were provided, so sops can't encrypt the file. " + pressKeyMsg)
			if err := waitForKeyPress(); err != nil {
				return err
			}
			continue
		}
		break
	}
	return nil
}

func hashFile(filePath string) ([]byte, error) {
	var result []byte
	file, err := os.Open(filePath)
	if err != nil {
		return result, err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return result, err
	}
	return hash.Sum(result), nil
}

func runEditor(path string) error {
	envVar := "SOPS_EDITOR"
	editor := os.Getenv(envVar)
	if editor == "" {
		envVar = "EDITOR"
		editor = os.Getenv(envVar)
	}
	var cmd *exec.Cmd
	if editor == "" {
		editor, err := lookupAnyEditor("vim", "nano", "vi")
		if err != nil {
			return err
		}
		cmd = exec.Command(editor, path)
	} else {
		parts, err := shlex.Split(editor)
		if err != nil {
			return fmt.Errorf("invalid $%s: %s", envVar, editor)
		}
		parts = append(parts, path)
		cmd = exec.Command(parts[0], parts[1:]...)
	}

	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func lookupAnyEditor(editorNames ...string) (editorPath string, err error) {
	for _, editorName := range editorNames {
		editorPath, err = exec.LookPath(editorName)
		if err == nil {
			return editorPath, nil
		}
	}
	return "", fmt.Errorf("no editor available: sops attempts to use the editor defined in the SOPS_EDITOR or EDITOR environment variables, and if that's not set defaults to any of %s, but none of them could be found", strings.Join(editorNames, ", "))
}

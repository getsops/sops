package exec

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/getsops/sops/v3/logging"

	"github.com/sirupsen/logrus"
)

const (
	FallbackFilename = "tmp-file"
)

var log *logrus.Logger

func init() {
	log = logging.NewLogger("EXEC")
}

type ExecArgsMode int

const (
	ExecArgsModeString ExecArgsMode = iota
	ExecArgsModeArgv
	ExecArgsModeSubshell
)

type ExecArgs struct {
	File string
	Mode ExecArgsMode
	Command string
	Argv []string
}

func ParseExecArgs(args []string, allowSubshell bool) (ExecArgs, error) {
	if len(args) == 0 {
		return ExecArgs{}, errors.New("error: missing file to decrypt")
	}
	parsed := ExecArgs{File: args[0]}
	switch {
	case len(args) == 1:
		if !allowSubshell {
			return ExecArgs{}, errors.New("error: missing command to execute")
		}
		parsed.Mode = ExecArgsModeSubshell
	case args[1] == "--":
		if len(args) == 2 {
			if !allowSubshell {
				return ExecArgs{}, errors.New("error: missing command to execute after '--'")
			}
			parsed.Mode = ExecArgsModeSubshell
		} else {
			parsed.Mode = ExecArgsModeArgv
			parsed.Argv = args[2:]
		}
	case len(args) == 2:
		parsed.Mode = ExecArgsModeString
		parsed.Command = args[1]
	default:
		return ExecArgs{}, errors.New("error: too many positional arguments; if the command takes arguments, separate it from the file with a '--' separator")
	}
	return parsed, nil
}

func DefaultShell() string {
	if shell := os.Getenv("SHELL"); shell != "" {
		return shell
	}
	if runtime.GOOS == "windows" {
		return "cmd.exe"
	}
	return "/bin/sh"
}

func directArgv(opts ExecOpts, shell string) []string {
	if opts.Subshell {
		return []string{shell}
	}
	if len(opts.Argv) > 0 {
		return opts.Argv
	}
	return nil
}

type ExecOpts struct {
	Command string
	Argv []string
	Subshell    bool
	Plaintext   []byte
	Background  bool
	SameProcess bool
	Pristine    bool
	Fifo        bool
	User        string
	Filename    string
	Env         []string
}

func GetFile(dir, filename string) (*os.File, error) {
	// If no filename is provided, create a random one based on FallbackFilename
	if filename == "" {
		handle, err := os.CreateTemp(dir, FallbackFilename)
		if err != nil {
			return nil, err
		}
		return handle, nil
	}
	// If a filename is provided, use that one
	handle, err := os.Create(filepath.Join(dir, filename))
	if err != nil {
		return nil, err
	}
	// read+write for owner only
	if err = handle.Chmod(0600); err != nil {
		return nil, err
	}
	return handle, nil
}

func ExecWithFile(opts ExecOpts) error {
	var userEnv []string
	if opts.User != "" {
		userEnv = UserEnv(opts.User)
		SwitchUser(opts.User)
	}

	if runtime.GOOS == "windows" && opts.Fifo {
		log.Warn("no fifos on windows, use --no-fifo next time")
		opts.Fifo = false
	}

	dir, err := os.MkdirTemp("", ".sops")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	if opts.Filename != "" {
		if filepath.IsAbs(opts.Filename) || !filepath.IsLocal(opts.Filename) {
			return fmt.Errorf("The provided filename is not a local path.")
		}
	}

	var filename string
	if opts.Fifo {
		// fifo handling needs to be async, even opening to write
		// will block if there is no reader present
		filename = opts.Filename
		if filename == "" {
			filename = FallbackFilename
		}
		filename, err = GetPipe(dir, filename)
		if err != nil {
			return err
		}
		go WritePipe(filename, opts.Plaintext)
	} else {
		// GetFile handles opts.Filename == "" specially, that's why we have
		// to pass in opts.Filename without handling the fallback here
		handle, err := GetFile(dir, opts.Filename)
		if err != nil {
			return err
		}
		handle.Write(opts.Plaintext)
		handle.Close()
		filename = handle.Name()
	}

	var env []string
	if !opts.Pristine {
		env = os.Environ()
	}
	env = append(env, userEnv...)
	env = append(env, opts.Env...)

	cmd := BuildCommand(strings.Replace(opts.Command, "{}", filename, -1))
	if len(opts.Argv) > 0 {
		argv := make([]string, len(opts.Argv))
		for i, arg := range opts.Argv {
			argv[i] = strings.Replace(arg, "{}", filename, -1)
		}
		cmd = BuildCommandArgv(argv)
	}
	cmd.Env = env

	if opts.Background {
		return cmd.Start()
	}

	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	return cmd.Run()
}

func ExecWithEnv(opts ExecOpts) error {
	var userEnv []string
	if opts.User != "" {
		userEnv = UserEnv(opts.User)
		SwitchUser(opts.User)
	}

	if runtime.GOOS == "windows" && opts.SameProcess {
		return fmt.Errorf("The --same-process flag is not supported on Windows")
	}

	var shell string
	if opts.Subshell {
		shell = DefaultShell()
		fmt.Fprintf(os.Stderr, "Starting subshell %s, use `exit` to exit the subshell\n", shell)
	}

	var env []string

	if !opts.Pristine {
		env = os.Environ()
	}

	lines := bytes.Split(opts.Plaintext, []byte("\n"))
	for _, line := range lines {
		if len(line) == 0 {
			continue
		}
		if line[0] == '#' {
			continue
		}
		env = append(env, string(line))
	}

	env = append(env, userEnv...)
	env = append(env, opts.Env...)

	if opts.SameProcess {
		if opts.Background {
			log.Fatal("background is not supported for same-process")
		}

		// Note that the call does NOT return, unless an error happens.
		if argv := directArgv(opts, shell); argv != nil {
			return ExecSyscallArgv(argv, env)
		}
		return ExecSyscall(opts.Command, env)
	}

	cmd := BuildCommand(opts.Command)
	if argv := directArgv(opts, shell); argv != nil {
		cmd = BuildCommandArgv(argv)
	}
	cmd.Env = env

	if opts.Background {
		return cmd.Start()
	}

	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	return cmd.Run()
}

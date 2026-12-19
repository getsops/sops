//go:build !windows
// +build !windows

package exec

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
)

func ExecSyscall(command string, env []string) error {
	return syscall.Exec("/bin/sh", []string{"/bin/sh", "-c", command}, env)
}

// ExecSyscallArgv replaces the current process with the given command and
// its arguments, executed directly, without a shell.
func ExecSyscallArgv(argv []string, env []string) error {
	argv0, err := exec.LookPath(argv[0])
	if err != nil {
		return fmt.Errorf("Couldn't find the executable '%s': %w", argv[0], err)
	}
	return syscall.Exec(argv0, argv, env)
}

func BuildCommand(command string) *exec.Cmd {
	return exec.Command("/bin/sh", "-c", command)
}

// BuildCommandArgv builds a command that executes the given command and
// its arguments directly, without a shell.
func BuildCommandArgv(argv []string) *exec.Cmd {
	return exec.Command(argv[0], argv[1:]...)
}

func WritePipe(pipe string, contents []byte) {
	handle, err := os.OpenFile(pipe, os.O_WRONLY, 0600)

	if err != nil {
		os.Remove(pipe)
		log.Fatal(err)
	}

	handle.Write(contents)
	handle.Close()
}

func GetPipe(dir, filename string) (string, error) {
	tmpfn := filepath.Join(dir, filename)
	err := syscall.Mkfifo(tmpfn, 0600)
	if err != nil {
		return "", err
	}

	return tmpfn, nil
}

func UserEnv(username string) []string {
	u, err := user.Lookup(username)
	if err != nil {
		log.Fatal(err)
	}
	return []string{
		"HOME=" + u.HomeDir,
		"USER=" + u.Username,
		"LOGNAME=" + u.Username,
	}
}

func SwitchUser(username string) {
	user, err := user.Lookup(username)
	if err != nil {
		log.Fatal(err)
	}

	uid, _ := strconv.Atoi(user.Uid)
	gid, _ := strconv.Atoi(user.Gid)

	groupIds, err := user.GroupIds()
	var intGroupIds []int
	if err != nil {
		log.Fatal(err)
		intGroupIds = []int{gid}
	} else {
		intGroupIds = make([]int, len(groupIds))
		for i, gid := range groupIds {
			intGroupIds[i], _ = strconv.Atoi(gid)
		}
	}

	err = syscall.Setgroups(intGroupIds)
	if err != nil {
		log.Fatal(err)
	}

	err = syscall.Setgid(gid)
	if err != nil {
		log.Fatal(err)
	}

	err = syscall.Setuid(uid)
	if err != nil {
		log.Fatal(err)
	}

	err = syscall.Setreuid(uid, uid)
	if err != nil {
		log.Fatal(err)
	}

	err = syscall.Setregid(gid, gid)
	if err != nil {
		log.Fatal(err)
	}
}

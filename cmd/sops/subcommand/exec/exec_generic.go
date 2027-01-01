//go:build !linux && !darwin && !windows

package exec

import (
	"os/exec"
	"fmt"
	"runtime"
)

func ExecSyscall(command string, env []string) error {
	log.Fatalf("same-process not available on '%s'", runtime.GOOS)
	return nil
}

func BuildCommand(command string) *exec.Cmd {
	log.Fatalf("BuildCommand not available on '%s'", runtime.GOOS)
	return nil
}

func WritePipe(pipe string, contents []byte) {
	log.Fatalf("fifos are not available on '%s'", runtime.GOOS)
}

func GetPipe(dir, filename string) (string, error) {
	return "", fmt.Errorf("fifos are not available on '%s'", runtime.GOOS)
}

func UserEnv(username string) []string {
	return nil
}

func SwitchUser(username string) {
	log.Fatalf("user switching not available on '%s'", runtime.GOOS)
}

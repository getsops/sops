package exec

import (
	"fmt"
	"os/exec"
)

func ExecSyscall(command string, env []string) error {
	log.Fatal("same-process not available on windows")
	return nil
}

func ExecSyscallArgv(argv []string, env []string) error {
	log.Fatal("same-process not available on windows")
	return nil
}

func BuildCommand(command string) *exec.Cmd {
	return exec.Command("cmd.exe", "/C", command)
}

func BuildCommandArgv(argv []string) *exec.Cmd {
	return exec.Command(argv[0], argv[1:]...)
}

func WritePipe(pipe string, contents []byte) {
	log.Fatal("fifos are not available on windows")
}

func GetPipe(dir, filename string) (string, error) {
	return "", fmt.Errorf("fifos are not available on windows")
}

func UserEnv(username string) []string {
	return nil
}

func SwitchUser(username string) {
	log.Fatal("user switching not available on windows")
}

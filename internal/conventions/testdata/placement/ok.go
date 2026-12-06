package placement

import "os/exec"

func run() *exec.Cmd {
	return exec.Command("true")
}

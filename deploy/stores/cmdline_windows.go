package stores

import (
	"os/exec"
	"strings"
	"syscall"
)

// unrealArgs writes the command line for a program built with Unreal Engine, such as Epic's tool. It reads the
// raw line and knows only -Name="a value", while Go would write "-Name=a value".
func unrealArgs(cmd *exec.Cmd) {
	line := `"` + cmd.Path + `"`
	for _, arg := range cmd.Args[1:] {
		name, value, _ := strings.Cut(arg, "=")
		line += " " + name + `="` + value + `"`
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line}
}

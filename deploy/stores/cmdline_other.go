//go:build !windows

package stores

import "os/exec"

// unrealArgs has nothing to do here: the program gets the arguments as a list.
func unrealArgs(*exec.Cmd) {}

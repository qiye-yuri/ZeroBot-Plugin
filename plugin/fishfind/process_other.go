//go:build !windows

package fishfind

import "os/exec"

func prepareCommand(cmd *exec.Cmd) {}

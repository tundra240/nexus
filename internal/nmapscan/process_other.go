//go:build !windows

package nmapscan

import "os/exec"

func hideWindow(cmd *exec.Cmd) {}

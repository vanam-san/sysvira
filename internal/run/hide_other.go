//go:build !windows

package run

import "os/exec"

// Hide does nothing outside Windows.
func Hide(*exec.Cmd) {}

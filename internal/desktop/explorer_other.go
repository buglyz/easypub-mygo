//go:build !windows

package desktop

import "os/exec"

func buildWindowsExplorerCmd(_ string, _ bool) *exec.Cmd {
	return nil
}

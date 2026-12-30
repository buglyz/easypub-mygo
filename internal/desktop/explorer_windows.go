//go:build windows

package desktop

import (
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// buildWindowsExplorerCmd 构造 explorer.exe 命令行。
// 通过 SysProcAttr.CmdLine 保留 /select,"<path>" 的原生引号形态，
// 避免 Go 参数转义将 /select 与路径整体包裹后导致含空格/逗号路径定位失败。
func buildWindowsExplorerCmd(target string, isDir bool) *exec.Cmd {
	clean := strings.ReplaceAll(filepath.Clean(target), `"`, "")
	cmd := exec.Command("explorer.exe")
	cmdLine := `explorer.exe /select,"` + clean + `"`
	if isDir {
		cmdLine = `explorer.exe "` + clean + `"`
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: cmdLine}
	return cmd
}

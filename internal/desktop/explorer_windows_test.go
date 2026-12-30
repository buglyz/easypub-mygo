//go:build windows

package desktop

import "testing"

func TestWindowsExplorerCmdQuotesCommaAndSpace(t *testing.T) {
	target := `D:\Books\测试, 目录\novel 1.epub`
	cmd := buildWindowsExplorerCmd(target, false)
	if cmd == nil || cmd.SysProcAttr == nil {
		t.Fatal("expected SysProcAttr with CmdLine")
	}
	want := `explorer.exe /select,"D:\Books\测试, 目录\novel 1.epub"`
	if cmd.SysProcAttr.CmdLine != want {
		t.Fatalf("CmdLine = %q, want %q", cmd.SysProcAttr.CmdLine, want)
	}
	dirCmd := buildWindowsExplorerCmd(`D:\Books\测试, 目录`, true)
	wantDir := `explorer.exe "D:\Books\测试, 目录"`
	if dirCmd.SysProcAttr.CmdLine != wantDir {
		t.Fatalf("dir CmdLine = %q, want %q", dirCmd.SysProcAttr.CmdLine, wantDir)
	}
}

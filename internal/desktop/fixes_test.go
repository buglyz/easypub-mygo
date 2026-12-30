package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/text/encoding/traditionalchinese"
)

func TestClearAdditionalRegPersists(t *testing.T) {
	dir := t.TempDir()
	svc := NewService("test", dir)

	cfg := svc.LoadConfig()
	cfg.Split.AdditionalReg = []string{`^\s*番外.*`}
	if err := svc.SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig non-empty: %v", err)
	}
	reloaded := svc.LoadConfig()
	if len(reloaded.Split.AdditionalReg) != 1 {
		t.Fatalf("expected 1 AdditionalReg, got %v", reloaded.Split.AdditionalReg)
	}

	reloaded.Split.AdditionalReg = []string{}
	if err := svc.SaveConfig(reloaded); err != nil {
		t.Fatalf("SaveConfig empty: %v", err)
	}
	afterClear := svc.LoadConfig()
	if len(afterClear.Split.AdditionalReg) != 0 {
		t.Fatalf("clearing AdditionalReg should persist empty slice, got %v", afterClear.Split.AdditionalReg)
	}
}

func TestReloadEncodingSwitchesDecoder(t *testing.T) {
	dir := t.TempDir()
	svc := NewService("test", dir)

	raw, err := traditionalchinese.Big5.NewEncoder().Bytes([]byte("第一章 開始\n　　繁體正文內容。\n"))
	if err != nil {
		t.Fatalf("Big5 encode: %v", err)
	}
	p := filepath.Join(dir, "big5.txt")
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LoadTxtFile(p); err != nil {
		t.Fatalf("LoadTxtFile: %v", err)
	}
	reloaded, err := svc.ReloadEncoding("Big5")
	if err != nil {
		t.Fatalf("ReloadEncoding(Big5): %v", err)
	}
	if reloaded.Encoding != "Big5" || reloaded.LossyDecode {
		t.Fatalf("unexpected reloaded book: enc=%q lossy=%v", reloaded.Encoding, reloaded.LossyDecode)
	}
	chaps, err := svc.DetectChapters(svc.LoadConfig().Split)
	if err != nil || len(chaps) == 0 || !strings.Contains(chaps[0].Title, "第一章") {
		t.Fatalf("unexpected chapters after Big5 reload: err=%v chaps=%+v", err, chaps)
	}
	if _, err := svc.ReloadEncoding("UTF-8"); err == nil {
		t.Fatal("ReloadEncoding(UTF-8) on Big5 bytes should fail")
	}
}

func TestWindowsExplorerCmdQuotesCommaAndSpace(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows only")
	}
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

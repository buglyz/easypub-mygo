package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.xml")
	src := `<?xml version="1.0" encoding="utf-8"?>
<EasyPubConfig>
  <XMLVersion>2</XMLVersion>
  <eReadersConfig>ereaders.xml</eReadersConfig>
  <MyRegExp>
    <AdditionalReg><data>^\s*(前言|自序)</data></AdditionalReg>
    <FullReg><data>^\s*第.*章</data></FullReg>
  </MyRegExp>
  <RecentOptions>
    <lineheight>150</lineheight>
    <fontsize>110</fontsize>
    <margintop>8</margintop>
    <textalign>1</textalign>
    <indent>2</indent>
    <full_reg>^\s*(第\s*[0-9]+\s*章)</full_reg>
    <simple_reg_p1>[第卷]</simple_reg_p1>
    <simple_reg_p2>0</simple_reg_p2>
    <simple_reg_p3>[章回卷节集部]</simple_reg_p3>
    <simple_reg_leadingspace>1</simple_reg_leadingspace>
    <automark>1</automark>
    <removeblankline>1</removeblankline>
    <addspace>0</addspace>
    <addspacecount>2</addspacecount>
  </RecentOptions>
  <AdvancedOptions>
    <kindlegenexe>kindlegen_v2.9.exe</kindlegenexe>
    <kindlegencompress>1</kindlegencompress>
    <forceemptychapter>1</forceemptychapter>
  </AdvancedOptions>
</EasyPubConfig>
`
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Recent.LineHeight != 150 {
		t.Errorf("lineheight=%d", cfg.Recent.LineHeight)
	}
	if cfg.Recent.FontSize != 110 {
		t.Errorf("fontsize=%d", cfg.Recent.FontSize)
	}
	if cfg.Recent.SimpleRegP2 != 0 {
		t.Errorf("simple_reg_p2=%d", cfg.Recent.SimpleRegP2)
	}
	if cfg.Recent.SimpleRegLeadSpace != 1 {
		t.Errorf("simple_reg_leadingspace=%d", cfg.Recent.SimpleRegLeadSpace)
	}
	if cfg.Recent.TextAlign != 1 {
		t.Errorf("textalign=%d", cfg.Recent.TextAlign)
	}
	if cfg.Advanced.ForceEmptyChapter != 1 {
		t.Errorf("forceemptychapter=%d", cfg.Advanced.ForceEmptyChapter)
	}
	if len(cfg.MyRegExp.AdditionalReg) != 1 || cfg.MyRegExp.AdditionalReg[0] != `^\s*(前言|自序)` {
		t.Errorf("AdditionalReg=%v", cfg.MyRegExp.AdditionalReg)
	}

	// 真往返：Save → Load 关键关键字段不丢。
	out := filepath.Join(dir, "out.xml")
	if err := Save(out, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	cfg2, err := Load(out)
	if err != nil {
		t.Fatalf("Load roundtrip: %v", err)
	}
	if cfg2.Recent.LineHeight != cfg.Recent.LineHeight ||
		cfg2.Recent.FontSize != cfg.Recent.FontSize ||
		cfg2.Recent.FullReg != cfg.Recent.FullReg ||
		cfg2.Advanced.ForceEmptyChapter != cfg.Advanced.ForceEmptyChapter ||
		cfg2.Advanced.KindleGenExe != cfg.Advanced.KindleGenExe {
		t.Errorf("往返字段不一致: %#v vs %#v", cfg.Recent, cfg2.Recent)
	}
}

func TestLoadEReaders(t *testing.T) {
	dir := t.TempDir()
	// config 不需存在,直接构造 Root。
	cfg := &Root{EReadersConfig: "ereaders.xml"}
	p := filepath.Join(dir, "ereaders.xml")
	src := `<?xml version="1.0" encoding="utf-8"?>
<EasyPubConfig>
  <eReaders>
    <model>
      <name>测试设备</name>
      <font>res:///a/b/c.ttf</font>
      <font>res:///d/e/f.ttf</font>
    </model>
  </eReaders>
</EasyPubConfig>
`
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	er, err := cfg.LoadEReaders(dir)
	if err != nil {
		t.Fatalf("LoadEReaders: %v", err)
	}
	if len(er.Models) != 1 {
		t.Fatalf("Models len=%d", len(er.Models))
	}
	if er.Models[0].Name != "测试设备" {
		t.Errorf("name=%s", er.Models[0].Name)
	}
	if len(er.Models[0].Fonts) != 2 || er.Models[0].Fonts[1] != "res:///d/e/f.ttf" {
		t.Errorf("Fonts=%v", er.Models[0].Fonts)
	}
}

// Save 必须写出 <EasyPubConfig> 根元素，而不是类型名 <Root>。
func TestSave_RootElementName(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.xml")
	cfg := &Root{XMLVersion: "2", EReadersConfig: "ereaders.xml"}
	cfg.Recent.LineHeight = 150
	if err := Save(p, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	if !strings.Contains(got, "<EasyPubConfig>") {
		t.Errorf("根元素应为 <EasyPubConfig>, got:\n%s", got)
	}
	if strings.Contains(got, "<Root>") || strings.Contains(got, "</Root>") {
		t.Errorf("不应出现类型名根元素 <Root>, got:\n%s", got)
	}
	if !strings.HasPrefix(got, "<?xml") {
		t.Errorf("缺少 XML 头, got:\n%s", got)
	}
	// 能被自己重新加载（XMLName 声明与内容一致）。
	back, err := Load(p)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if back.Recent.LineHeight != 150 || back.XMLVersion != "2" {
		t.Errorf("往返字段不一致: %#v", back)
	}
	// 首次保存不应产生 .bak。
	if _, err := os.Stat(p + ".bak"); !os.IsNotExist(err) {
		t.Errorf("首次保存不应生成 .bak, err=%v", err)
	}
}

// 覆盖已有文件时先备份为 .bak，且保存后原文件是完整 XML。
func TestSave_BacksUpExistingFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.xml")
	orig := `<?xml version="1.0" encoding="utf-8"?>
<EasyPubConfig>
  <!--说明性注释：Save 会丢失注释，靠 .bak 兜底-->
  <XMLVersion>2</XMLVersion>
</EasyPubConfig>
`
	if err := os.WriteFile(p, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Save(p, &Root{XMLVersion: "2"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	bak, err := os.ReadFile(p + ".bak")
	if err != nil {
		t.Fatalf("缺少 .bak: %v", err)
	}
	if string(bak) != orig {
		t.Errorf(".bak 应原样保存旧文件, got:\n%s", bak)
	}
	now, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(now), "<EasyPubConfig>") || !strings.HasSuffix(strings.TrimSpace(string(now)), "</EasyPubConfig>") {
		t.Errorf("保存结果不是完整 XML, got:\n%s", now)
	}
	// 目录里不应残留临时文件。
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("残留临时文件: %s", e.Name())
		}
	}
}

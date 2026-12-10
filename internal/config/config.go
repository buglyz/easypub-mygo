// Package config 加载并保存 EasyPub 风格的 config.xml 与 ereaders.xml。
//
// 字段命名与原 config.xml 保持一致，便于和原工具的配置文件互相替换。
package config

import (
	"encoding/xml"
	"os"
	"path/filepath"
)

// Root 对应 config.xml 的根节点 <EasyPubConfig>。
type Root struct {
	// XMLName 显式声明根元素名。缺了它 MarshalIndent 会用类型名写出 <Root>，
	// 与原版 EasyPub 的 config.xml 无法互换。
	XMLName        xml.Name        `xml:"EasyPubConfig"`
	XMLVersion     string          `xml:"XMLVersion"`
	EReadersConfig string          `xml:"eReadersConfig"`
	MyRegExp       MyRegExp        `xml:"MyRegExp"`
	Recent         RecentOptions   `xml:"RecentOptions"`
	Advanced       AdvancedOptions `xml:"AdvancedOptions"`
}

// MyRegExp 对应预定义正则表达式区段。
type MyRegExp struct {
	AdditionalReg []string `xml:"AdditionalReg>data"`
	FullReg       []string `xml:"FullReg>data"`
}

// RecentOptions 对应“上次的选择”区段。
type RecentOptions struct {
	SplitMode          int    `xml:"splitmode"`
	SplitCount         int    `xml:"splitcount"`
	Top                int    `xml:"top"`
	Bottom             int    `xml:"bottom"`
	Left               int    `xml:"left"`
	Right              int    `xml:"right"`
	LineHeight         int    `xml:"lineheight"`
	FontSize           int    `xml:"fontsize"`
	Indent             int    `xml:"indent"`
	MarginTop          int    `xml:"margintop"`
	RemoveBlankLine    int    `xml:"removeblankline"`
	FontType           int    `xml:"fonttype"`
	MachineID          int    `xml:"machineid"`
	FontCustomized     string `xml:"font_customized"`
	FontEmbedded       string `xml:"font_embedded"`
	FontSubsetting     int    `xml:"font_subsetting"`
	Editor             string `xml:"editor"`
	OutputFolder       string `xml:"outputfolder"`
	CSSOverwrite       int    `xml:"cssoverwrite"`
	ForceTextCover     int    `xml:"forcetextcover"`
	AddSpace           int    `xml:"addspace"`
	SaveCSS            int    `xml:"savecss"`
	SimpleRegP1        string `xml:"simple_reg_p1"`
	SimpleRegP2        int    `xml:"simple_reg_p2"`
	SimpleRegP3        string `xml:"simple_reg_p3"`
	SimpleRegExt       string `xml:"simple_reg_ext"`
	FullReg            string `xml:"full_reg"`
	SimpleRegLeadSpace int    `xml:"simple_reg_leadingspace"`
	TextAlign          int    `xml:"textalign"`
	AddSpaceCount      int    `xml:"addspacecount"`
	PosX1              int    `xml:"posx1"`
	PosY1              int    `xml:"posy1"`
	PosX2              int    `xml:"posx2"`
	PosY2              int    `xml:"posy2"`
	AutoMark           int    `xml:"automark"`
	CoverStyle         int    `xml:"coverstyle"`
	TitleFont          int    `xml:"titlefont"`
	AuthorFont         int    `xml:"authorfont"`
	PageTopUnit        int    `xml:"pagetopunit"`
	PageBottomUnit     int    `xml:"pagebottomunit"`
	PageLeftUnit       int    `xml:"pageleftunit"`
	PageRightUnit      int    `xml:"pagerightunit"`
	MarginTopUnit      int    `xml:"margintopunit"`
}

// AdvancedOptions 对应“高级选项”区段。
type AdvancedOptions struct {
	SilentMode        int    `xml:"silentmode"`
	EnableHTMLRawTag  int    `xml:"enable_htmlrawtag"`
	HTMLRawTag        string `xml:"htmlrawtag"`
	EnableTempDir     int    `xml:"enable_tempdir"`
	TempDir           string `xml:"tempdir"`
	FlowSize          int    `xml:"flowsize"`
	ScreenWidth       int    `xml:"screenwidth"`
	ScreenHeight      int    `xml:"screenheight"`
	CoverStyle        int    `xml:"coverstyle"`
	TOCSpace          int    `xml:"tocspace"`
	ForceEmptyChapter int    `xml:"forceemptychapter"`
	OutputFormat      int    `xml:"outputformat"`
	MobiStrip         int    `xml:"mobistrip"`
	MobiSync          int    `xml:"mobisync"`
	ASINStyle         int    `xml:"asinstyle"`
	MobiASIN          string `xml:"mobiasin"`
	KindleGenExe      string `xml:"kindlegenexe"`
	KindleGenCompress int    `xml:"kindlegencompress"`
	KindleGenOption   string `xml:"kindlegenoption"`
	MobiPeriodical    int    `xml:"mobiperiodical"`
	MobiForceEN       int    `xml:"mobiforceen"`
	MobiFormat        int    `xml:"mobiformat"`
	OutputToSrc       int    `xml:"outputtosrc"`
	EmptyChapterStyle int    `xml:"emptychapterstyle"`
	AlwaysOnTop       int    `xml:"alwaysontop"`
}

// EReaders 对应 ereaders.xml 的根节点。
type EReaders struct {
	XMLName xml.Name `xml:"EasyPubConfig"`
	Models  []Model  `xml:"eReaders>model"`
}

// Model 对应 ereaders.xml 中单个阅读器配置。
type Model struct {
	Name  string   `xml:"name"`
	Fonts []string `xml:"font"`
}

// Load 从 path 读取 config.xml 并解析。
func Load(path string) (*Root, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var r Root
	if err := xml.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	if r.EReadersConfig == "" {
		r.EReadersConfig = "ereaders.xml"
	}
	return &r, nil
}

// LoadEReaders 从 dir/ereaders.xml(或 cfg.EReadersConfig 指定的文件名)读取阅读器字体配置。
func (r *Root) LoadEReaders(dir string) (*EReaders, error) {
	name := r.EReadersConfig
	if name == "" {
		name = "ereaders.xml"
	}
	return LoadEReadersFile(filepath.Join(dir, name))
}

// LoadEReadersFile 从指定绝对/相对路径读取 ereaders.xml。
func LoadEReadersFile(path string) (*EReaders, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var e EReaders
	if err := xml.Unmarshal(b, &e); err != nil {
		return nil, err
	}
	return &e, nil
}

// Save 将配置写回 path。
//
// 写入策略：先写同目录临时文件，成功后再 rename 覆盖，保证中途失败不会把原文件
// 截断成半截 XML。目标文件已存在时先复制一份 path+".bak" 作为回滚副本。
//
// 已知取舍：Save 走结构体映射重新序列化，原文件里的注释与未在 Root 中声明的
// 节点不会保留。想保留注释需要按 token 流做"只替换已知节点"的增量改写，
// 实现与回归风险都高于收益（config.xml 的注释只影响可读性，不影响行为），
// 因此这里选择可靠的最小方案，并靠 .bak 兜住人工回滚。
func Save(path string, r *Root) error {
	b, err := xml.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	out := append([]byte(xml.Header), b...)

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	// 未成功 rename 时清理临时文件；成功时把 tmpPath 置空跳过删除。
	defer func() {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(out); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// CreateTemp 建的是 0600，改回常规权限，避免保存后配置变“私有”。
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		return err
	}

	if _, err := os.Stat(path); err == nil {
		if err := copyFile(path, path+".bak"); err != nil {
			return err
		}
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	tmpPath = ""
	return nil
}

// copyFile 把 src 原样复制到 dst（用于 Save 前的 .bak 备份）。
func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}

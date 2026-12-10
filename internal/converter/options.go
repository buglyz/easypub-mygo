package converter

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/buglyz/easypub-mygo/internal/config"
	"github.com/buglyz/easypub-mygo/internal/css"
	"github.com/buglyz/easypub-mygo/internal/mobi"
	"github.com/buglyz/easypub-mygo/internal/txt"
)

func buildTxtOptions(cfg *config.Root) txt.Options {
	if cfg == nil {
		return txt.Options{AutoMark: true, RemoveBlankLine: true, ForceEmptyChapter: true}
	}
	r := cfg.Recent
	return txt.Options{
		SplitMode:             r.SplitMode,
		SplitCount:            r.SplitCount,
		FullReg:               r.FullReg,
		SimpleRegP1:           r.SimpleRegP1,
		SimpleRegP2:           r.SimpleRegP2,
		SimpleRegP3:           r.SimpleRegP3,
		SimpleRegExt:          r.SimpleRegExt,
		SimpleRegLeadingSpace: r.SimpleRegLeadSpace == 1,
		AdditionalReg:         cfg.MyRegExp.AdditionalReg,
		AutoMark:              r.AutoMark == 1,
		RemoveBlankLine:       r.RemoveBlankLine == 1,
		AddSpace:              r.AddSpace == 1,
		AddSpaceCount:         r.AddSpaceCount,
		ForceEmptyChapter:     cfg.Advanced.ForceEmptyChapter == 1,
	}
}

// mergeTxtOptions 把调用方的覆盖项合并进配置得到的基准值。
//
// all=false（默认）走"逐字段判空"语义：只有非零/非空字段覆盖基准，未填字段保留
// 配置文件里的值。all=true 走"全量覆盖"语义：零值字段也生效，供 WebUI/桌面端这类
// 传完整表单的调用方使用（否则用户显式关掉"自动识别/删空行"会被静默忽略）。
//
// 无论哪种模式，SimpleReg 三段式与 AdditionalReg 都按"非空才替换"处理：
// 它们在表单里是可选项，空值表示"沿用配置"，而不是"清空"。
func mergeTxtOptions(base, override txt.Options, all bool) txt.Options {
	out := base
	if all {
		out = override
	}
	if all || override.SplitMode != 0 {
		out.SplitMode = override.SplitMode
	}
	if all || override.AutoMark {
		out.AutoMark = override.AutoMark
	}
	if all || override.RemoveBlankLine {
		out.RemoveBlankLine = override.RemoveBlankLine
	}
	if all || override.AddSpace {
		out.AddSpace = override.AddSpace
	}
	if all || override.ForceEmptyChapter {
		out.ForceEmptyChapter = override.ForceEmptyChapter
	}
	if override.SplitCount > 0 || all {
		out.SplitCount = override.SplitCount
	}
	if override.AddSpaceCount > 0 || all {
		out.AddSpaceCount = override.AddSpaceCount
	}
	if override.FullReg != "" {
		out.FullReg = override.FullReg
	}
	if override.SimpleRegP1 != "" {
		out.SimpleRegP1 = override.SimpleRegP1
		out.SimpleRegP2 = override.SimpleRegP2
		out.SimpleRegP3 = override.SimpleRegP3
		out.SimpleRegExt = override.SimpleRegExt
		out.SimpleRegLeadingSpace = override.SimpleRegLeadingSpace
	}
	if len(override.AdditionalReg) > 0 {
		out.AdditionalReg = override.AdditionalReg
	}
	return out
}

func applyCSSOverrides(o *css.Options, cfg *config.Root) {
	r := cfg.Recent
	if r.LineHeight > 0 {
		o.LineHeight = r.LineHeight
	}
	if r.FontSize > 0 {
		o.FontSize = r.FontSize
	}
	if r.MarginTop > 0 {
		o.MarginTop = r.MarginTop
	}
	if r.TextAlign >= 0 && r.TextAlign <= 3 {
		o.TextAlign = r.TextAlign
	}
	if r.Indent > 0 {
		o.Indent = float64(r.Indent) / 10.0
	}
}

func applyCSSOverrideValues(o *css.Options, c CSSOverrides) {
	if c.LineHeight > 0 {
		o.LineHeight = c.LineHeight
	}
	if c.FontSize > 0 {
		o.FontSize = c.FontSize
	}
	if c.MarginTopSet || c.MarginTop > 0 {
		o.MarginTop = c.MarginTop
	}
	if c.TextAlign >= 0 && c.TextAlign <= 3 {
		o.TextAlign = c.TextAlign
	}
	if c.Indent > 0 {
		o.Indent = c.Indent
	}
}

func buildMobiOptions(cfg *config.Root) mobi.Options {
	if cfg == nil {
		return mobi.Options{Compress: 1}
	}
	c := cfg.Advanced.KindleGenCompress
	// config.xml 里 0 既可能是"显式不压缩"也可能是"字段缺失"，两者无法区分。
	// 按历史行为把 0 视为未设置(回落 -c1)，避免老配置升级后 MOBI 体积突然翻几倍；
	// 显式的 -c0 由调用方通过 Options.KindleGenCompressSet 传入(桌面端下拉、CLI --mobi-compress)。
	if c < 1 || c > 2 {
		c = 1
	}
	return mobi.Options{Compress: c}
}

func resolveFontSrcs(cfg *config.Root, cfgDir, erPath string, fontIdx int) []string {
	var fontSrcs []string
	p := erPath
	if p == "" {
		name := "ereaders.xml"
		if cfg != nil && cfg.EReadersConfig != "" {
			name = cfg.EReadersConfig
		}
		p = filepath.Join(cfgDir, name)
	}
	if fileExists(p) {
		er, err := config.LoadEReadersFile(p)
		if err == nil && len(er.Models) > 0 {
			idx := fontIdx
			if idx < 0 || idx >= len(er.Models) || len(er.Models[idx].Fonts) == 0 {
				idx = 0
				for i, m := range er.Models {
					if len(m.Fonts) > 0 {
						idx = i
						break
					}
				}
			}
			fontSrcs = er.Models[idx].Fonts
		}
	}
	if len(fontSrcs) == 0 {
		fontSrcs = []string{
			"res:///system/fonts/DroidSansFallback.ttf",
			"res:///ebook/fonts/../../system/fonts/DroidSansFallback.ttf",
		}
	}
	return fontSrcs
}

// InferTitle 从正文首个非空行或文件名推断书名，供 CLI/桌面端复用。
func InferTitle(text, path string) string {
	return inferTitle(text, path)
}

func inferTitle(text, path string) string {
	prefixes := []string{"书名：", "书名:", "题目：", "题目:", "Title:", "Title：", "TITLE:", "TITLE："}
	rest := text
	for len(rest) > 0 {
		var line string
		if idx := strings.IndexByte(rest, '\n'); idx >= 0 {
			line = rest[:idx]
			rest = rest[idx+1:]
		} else {
			line = rest
			rest = ""
		}
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		for _, p := range prefixes {
			if strings.HasPrefix(t, p) {
				v := strings.TrimSpace(t[len(p):])
				if v != "" {
					return v
				}
			}
		}
		return t
	}
	b := filepath.Base(path)
	ext := filepath.Ext(b)
	return strings.TrimSuffix(b, ext)
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

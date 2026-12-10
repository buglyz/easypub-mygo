package txt

import (
	"fmt"
	"regexp"
	"strings"
)

// cnNum 中文/阿拉伯章节数字字符类（含大写数字与〇）。
const cnNum = `0-9零〇一二三四五六七八九十百千万两壹贰叁肆伍陆柒捌玖拾佰仟`

// DefaultRegExps 是 AutoMark=true 时使用的内建章节识别正则列表。
var DefaultRegExps = []string{
	// —— 固定特称 / 书衣信息（可带短副标题）——
	// 注意：不含「正文/上部/中部/下部」——整行只写「正文」太常见，误切概率远高于收益。
	`^\s*[【\[\(（「『]?[☆★※◆■●▲▼＊*]*\s*(内容简介|作品简介|作品简评|作品相关|作品强推|作者简介|编辑推荐|编辑评价|文案|简介|导读|楔子|引子|引言|前言|自序|代序|序章|序言?|序曲|序[0-9` + cnNum + `]|后记|尾声|终章|终卷|结局|番外篇?|外传|特别篇|加笔|感言|完结感言|作者的话|写在前面|写在后面|写在最后|附录|卷首语?|卷末|上篇|中篇|下篇|第一部|第二部|第三部|第四部|第五部)\s*[】\]\)）」』]?[☆★※◆■●▲▼＊*]*([:：、．.·—\-~\s　].{0,40})?$`,

	// —— 第N章 / 第N话 / 第N篇（裸标题必须带分隔符或直接到行尾）——
	// 不能再允许「无分隔符后缀」：`第三章的内容是这样的`、`第1章我们开始吧` 都是正文句子，
	// 旧分支 `[^。！？!?；;\n]{0,30}` 会把它们整行当标题切走。
	`^\s*第\s*[` + cnNum + `]+\s*[章话篇]\s*([:：、．.·—\-~\s　].{0,40})?$`,

	// —— 【第N章】标题 / （第一章）标题（括号包裹已是强标题信号，允许紧跟短标题）——
	`^\s*[【\[\(（「『]\s*第\s*[` + cnNum + `]+\s*[章话篇]\s*[】\]\)）」』]\s*.{0,40}$`,

	// —— 第N回/节/部/集/卷/幕/讲（必须分隔或行尾，防「回合/节课」）——
	`^\s*[【\[\(（「『]?第\s*[` + cnNum + `]+\s*[回节部集卷幕讲][】\]\)）」』]?([:：、．.·—\-~\s　].{0,40})?$`,

	// —— 第N部分 ——
	`^\s*[【\[\(（「『]?第\s*[` + cnNum + `]+\s*部分[】\]\)）」』]?([:：、．.·—\-~\s　].{0,40})?$`,

	// —— 卷N / 卷N 标题（无「第」）——
	`^\s*[【\[\(（「『]?卷\s*[` + cnNum + `]+[】\]\)）」』]?([:：、．.·—\-~\s　].{0,40})?$`,

	// —— 卷之一 / 章之一 等文言编号 ——
	`^\s*[【\[\(（「『]?[章节卷]\s*之\s*[` + cnNum + `]+[】\]\)）」』]?([:：、．.·—\-~\s　].{0,40})?$`,

	// —— 英文 Chapter / Ch. / CHAPTER + 阿拉伯或罗马数字 ——
	`(?i)^\s*Chapter\s+[0-9IVXLCDMivxlcdm]+([:：.·—\-~\s].{0,60})?$`,
	`(?i)^\s*Ch\.?\s*[0-9IVXLCDMivxlcdm]+([:：.·—\-~\s].{0,60})?$`,

	// —— 英文 Part / Volume / Vol. ——
	`(?i)^\s*Part\s+[0-9IVXLCDMivxlcdm]+([:：.·—\-~\s].{0,60})?$`,
	`(?i)^\s*(Volume|Vol\.?)\s*[0-9IVXLCDMivxlcdm]+([:：.·—\-~\s].{0,60})?$`,

	// —— 英文固定特称 ——
	`(?i)^\s*(Prologue|Epilogue|Interlude|Afterword|Preface|Foreword|Appendix|Introduction|Postscript|Extra|Side\s*Story)([:：.·—\-~\s].{0,60})?$`,
}

// defaultCompiledRegExps 在包初始化时预编译 DefaultRegExps，避免每次 Parse 重复编译。
var defaultCompiledRegExps = func() []*regexp.Regexp {
	out := make([]*regexp.Regexp, 0, len(DefaultRegExps))
	for _, s := range DefaultRegExps {
		out = append(out, regexp.MustCompile(s))
	}
	return out
}()

// buildPatterns 构建章节切分正则集合。
func buildPatterns(opt Options) ([]*regexp.Regexp, error) {
	var pats []*regexp.Regexp
	if opt.FullReg != "" {
		p, err := regexp.Compile(opt.FullReg)
		if err != nil {
			return nil, fmt.Errorf("完整正则编译失败: %w", err)
		}
		pats = append(pats, p)
	}
	if opt.SimpleRegP1 != "" || opt.SimpleRegP3 != "" {
		p, err := buildSimplePattern(opt)
		if err != nil {
			return nil, err
		}
		if p != nil {
			pats = append(pats, p)
		}
	}
	for _, s := range opt.AdditionalReg {
		if s == "" {
			continue
		}
		p, err := regexp.Compile(s)
		if err != nil {
			return nil, fmt.Errorf("附加正则编译失败: %w", err)
		}
		pats = append(pats, p)
	}
	if opt.AutoMark || len(pats) == 0 {
		pats = append(pats, defaultCompiledRegExps...)
	}
	return pats, nil
}

// buildSimplePattern 由简易三段式参数合成正则。
func buildSimplePattern(opt Options) (*regexp.Regexp, error) {
	p1 := opt.SimpleRegP1
	if p1 == "" {
		return nil, nil
	}
	// SimpleRegP2 与桌面端 UI 的选项一一对应：
	//   0=阿拉伯/中文数字混合(默认，与 UI 文案一致)、1=仅中文数字、2=仅阿拉伯数字。
	// 其他值按默认的混合集处理，避免旧配置缺字段时切不出任何章节。
	digits := "0-9零〇一二三四五六七八九十百千万两"
	switch opt.SimpleRegP2 {
	case 1:
		digits = "零〇一二三四五六七八九十百千万两"
	case 2:
		digits = "0-9"
	}
	p3 := opt.SimpleRegP3
	if opt.SimpleRegExt != "" {
		p3 = "[" + stripClass(p3) + stripClass(opt.SimpleRegExt) + "]"
	}
	lead := ""
	if opt.SimpleRegLeadingSpace {
		lead = `\s*`
	}
	expr := `^` + lead + p1 + "[" + digits + "]+" + p3 + `.*`
	p, err := regexp.Compile(expr)
	if err != nil {
		return nil, fmt.Errorf("简易正则编译失败: %w", err)
	}
	return p, nil
}

// stripClass 从 "[章回卷节集部]" 形式提取内部字符。
func stripClass(s string) string {
	s = strings.TrimPrefix(s, "[")
	s = strings.TrimSuffix(s, "]")
	return s
}

package util

import (
	"bytes"
	"unicode"
	"unicode/utf8"
)

// detectSampleBytes 是大文件编码探测打分的抽样上限（64KB）。
// 超过此大小时先在对齐的采样片段上打分排名，再对全量做单次解码，避免 3 倍内存与 CPU 峰值。
const detectSampleBytes = 64 << 10

// topFreqHanChars 汇总现代简体与繁体中文小说的高频常用字，用于拉大 GBK 与 Big5 打分区分度：
// Big5 文本被 GBK 错解时常落入 U+4E00..U+9FA5 基本区中的低频生僻字，仅靠区间判断难以区分。
const topFreqHanChars = "" +
	"的一是不了在人有我他这个们中来上大为和国地到以说时要就出会可也你对生能而子那得于着下自之年过发后作里用道行所然家种事成方多经么去法学如都同现当没动面起看定天分还进好小部其些主样理心她本前开但因只从想实日军者意无力它与长把机十民第公此已工使情明性知全三又关点正业外将两高间由问很最重并物手应战向头文体政美相见被利什二等产或新己制身果加西斯月话合回特代内信表化老给世位次度门任常先海通教儿原东声提立及比员解水名真论处走义各入几口认条平系气题活尔更别打女变四神总何电数安少报才结反受目太量再感建务做接必场件计管期市直德资命山金指克许统区保至队形社便空决治展马科司五基眼书非则听白却界达光放强即像难且权思王象完设式色路记南品住告类求据程北边死张该交规万取拉格望觉术领共确传师观清今切院让识候带导争运笑飞风步改收根干造言联持组每济车亲极林服快办议往元英士证近失转夫令准布始怎呢存未远叫台单影具罗字爱击流备兵连调深商算质团红集百需" +
	"這們來國說時會對為學與從實無將兩問書長經還進開頭體見點發過現當動起樣種機關氣電數語車風飛聽讓邊認傳師觀處運設結報統區萬馬臺臺灣後裏點麼於東門聲專書寫夢歲歸劍戰龍雲電燈畫聲響語讀覺讓變話謝誰錯門間難雲風飄夢"

var topFreqHanSet = func() map[rune]struct{} {
	m := make(map[rune]struct{}, 400)
	for _, r := range topFreqHanChars {
		m[r] = struct{}{}
	}
	return m
}()

// extractDetectSample 从大字节切片中抽取最多 maxBytes 字节用于编码打分。
// 尽量按 '\n'（0x0A）切齐边界：0x0A 在 UTF-8/GBK/GB18030/Big5 中均为单字节 ASCII，不会劈开多字节字符。
func extractDetectSample(b []byte, maxBytes int) []byte {
	if len(b) <= maxBytes {
		return b
	}
	headCap := maxBytes / 2
	midCap := maxBytes / 4
	tailCap := maxBytes - headCap - midCap

	head := b[:headCap]
	if idx := bytes.LastIndexByte(head, '\n'); idx > 1024 {
		head = head[:idx+1]
	}

	// 单行超大文本（无换行）直接取前段，避免在中间/尾部误切多字节边界。
	if bytes.IndexByte(head, '\n') < 0 {
		return b[:maxBytes]
	}

	out := make([]byte, 0, maxBytes)
	out = append(out, head...)

	// 中段抽样
	midStart := len(b)/2 - midCap/2
	if midStart > len(head) && midStart+midCap < len(b) {
		seg := sliceBetweenNewlines(b[midStart : midStart+midCap])
		out = append(out, seg...)
	}

	// 尾段抽样
	tailStart := len(b) - tailCap
	if tailStart > len(head) {
		seg := b[tailStart:]
		if idx := bytes.IndexByte(seg, '\n'); idx >= 0 && idx+1 < len(seg) {
			out = append(out, seg[idx+1:]...)
		}
	}
	return out
}

// sliceBetweenNewlines 截取首个 '\n' 之后到末个 '\n' 之前的完整行区间，避免劈开多字节字符。
func sliceBetweenNewlines(seg []byte) []byte {
	first := bytes.IndexByte(seg, '\n')
	if first < 0 || first+1 >= len(seg) {
		return nil
	}
	rest := seg[first+1:]
	last := bytes.LastIndexByte(rest, '\n')
	if last <= 0 {
		return nil
	}
	return rest[:last+1]
}

// scoreDecoded 给一次候选解码结果打分，分数越高越像真实中文文本：
//
//	常用汉字占比 + 高频常用字加权 - 替换符占比*10 - 私有区/生僻区占比*5
//
// 高频字加权用于区分 GBK 与 Big5（错解常落入基本区生僻字）。
func scoreDecoded(s string) float64 {
	total, common, topFreq, repl, rare := 0, 0, 0, 0, 0
	for _, r := range s {
		total++
		switch {
		case r == utf8.RuneError:
			repl++
		case isCommonHan(r):
			common++
			if _, ok := topFreqHanSet[r]; ok {
				topFreq++
			}
		case isRareRune(r):
			rare++
		}
	}
	if total == 0 {
		return 0
	}
	f := float64(total)
	return (float64(common)+float64(topFreq)*0.5)/f - float64(repl)/f*10 - float64(rare)/f*5
}

// isCommonHan 判断是否为日常文本常见的汉字（不含扩展 A/B、兼容区与私有区）。
func isCommonHan(r rune) bool {
	return r < 0x9FA6 && unicode.Is(unicode.Han, r)
}

// isRareRune 判断是否为私有区或生僻汉字（扩展 A/B、兼容区等）。
func isRareRune(r rune) bool {
	if r >= 0xE000 && r <= 0xF8FF { // BMP 私有区
		return true
	}
	if r >= 0xF0000 { // 补充私有区
		return true
	}
	return !isCommonHan(r) && unicode.Is(unicode.Han, r)
}

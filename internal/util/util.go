// Package util 提供 TXT 编码探测、转换与 HTML 转义等通用工具。
package util

import (
	"bytes"
	"fmt"
	"html"
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	xunicode "golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

var xmlAttrReplacer = strings.NewReplacer(
	"&", "&amp;",
	"<", "&lt;",
	">", "&gt;",
	`"`, "&quot;",
	"'", "&apos;",
)

// candidateEncodings 是自动探测时参与打分的候选编码。
// 顺序即同分优先级：GBK > GB18030 > Big5。
// GBK 几乎接受所有双字节组合，因此不能"首个解码成功即返回"，
// 否则 Big5 文本会被 GBK 抢先解成乱码。
var candidateEncodings = []struct {
	e   encoding.Encoding
	tag string
}{
	{simplifiedchinese.GBK, "GBK"},
	{simplifiedchinese.GB18030, "GB18030"},
	{traditionalchinese.Big5, "Big5"},
}

// DetectAndDecode 检测 b 的编码并返回 UTF-8 文本与编码名称。
// 支持 UTF-8 BOM/无 BOM、UTF-16 BE/LE(BOM 或无 BOM 启发式)、GBK/GB18030(简体)、Big5(繁体)。
// 全部解码失败时返回 error，不再静默把原始字节当字符串。
func DetectAndDecode(b []byte) (text, enc string, err error) {
	if bytes.HasPrefix(b, []byte{0xFF, 0xFE}) {
		s, ok := tryDecode(b[2:], xunicode.UTF16(xunicode.LittleEndian, xunicode.IgnoreBOM))
		if !ok {
			return "", "", fmt.Errorf("UTF-16LE 解码失败")
		}
		return s, "UTF-16LE", nil
	}
	if bytes.HasPrefix(b, []byte{0xFE, 0xFF}) {
		s, ok := tryDecode(b[2:], xunicode.UTF16(xunicode.BigEndian, xunicode.IgnoreBOM))
		if !ok {
			return "", "", fmt.Errorf("UTF-16BE 解码失败")
		}
		return s, "UTF-16BE", nil
	}
	if bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}) {
		rest := b[3:]
		if !utf8.Valid(rest) {
			// BOM 后不是合法 UTF-8，回退候选编码。
			if s, tag, ok := tryCandidates(rest); ok {
				return s, tag, nil
			}
			return "", "", fmt.Errorf("UTF-8 BOM 后内容非法且候选编码均失败")
		}
		return string(rest), "UTF-8", nil
	}
	if utf8.Valid(b) {
		return string(b), "UTF-8", nil
	}
	// 无 BOM 的 UTF-16 会落到候选编码里被 GBK 解成乱码，先按零字节分布做启发式判断。
	if s, tag, ok := decodeUTF16NoBOM(b); ok {
		return s, tag, nil
	}
	if s, tag, ok := tryCandidates(b); ok {
		return s, tag, nil
	}
	return "", "", fmt.Errorf("无法识别编码")
}

// tryCandidates 对 GBK / GB18030 / Big5 按打分择优并做严格解码。
// 小文件直接全量打分；大文件（>64KB）先对换行对齐样本打分排序，再按排名对全量做单次严格解码，
// 将常规大文件的内存峰值和 CPU 耗时压缩为原来的约 1/3。
func tryCandidates(b []byte) (string, string, bool) {
	if len(b) <= detectSampleBytes {
		bestText, bestTag := "", ""
		bestScore := 0.0
		found := false
		for _, c := range candidateEncodings {
			s, ok := tryDecode(b, c.e)
			if !ok {
				continue
			}
			sc := scoreDecoded(s)
			if !found || sc > bestScore {
				bestScore, bestText, bestTag, found = sc, s, c.tag, true
			}
		}
		if !found {
			return "", "", false
		}
		return bestText, bestTag, true
	}

	sample := extractDetectSample(b, detectSampleBytes)
	type ranked struct {
		idx   int
		score float64
	}
	order := make([]ranked, len(candidateEncodings))
	for i, c := range candidateEncodings {
		s, _ := decodeWith(sample, c.e)
		order[i] = ranked{idx: i, score: scoreDecoded(s)}
	}
	sort.SliceStable(order, func(i, j int) bool {
		return order[i].score > order[j].score
	})

	for _, r := range order {
		c := candidateEncodings[r.idx]
		if s, ok := tryDecode(b, c.e); ok {
			return s, c.tag, true
		}
	}
	return "", "", false
}

// decodeUTF16NoBOM 用零字节分布判断无 BOM 的 UTF-16 文本。
// 判据：前 4096 字节里 0x00 占比 > 25%，且 0x00 集中在奇数位(LE)或偶数位(BE)。
// 解出的文本必须不含 U+FFFD 才采用，否则交回候选编码流程。
func decodeUTF16NoBOM(b []byte) (string, string, bool) {
	if len(b) < 4 {
		return "", "", false
	}
	head := b
	if len(head) > 4096 {
		head = head[:4096]
	}
	zeros, oddZeros, evenZeros := 0, 0, 0
	for i, c := range head {
		if c != 0 {
			continue
		}
		zeros++
		if i%2 == 1 {
			oddZeros++
		} else {
			evenZeros++
		}
	}
	// 占比 > 25%（zeros*4 > len 而非 >=，严格大于）。
	if zeros*4 <= len(head) {
		return "", "", false
	}
	var e encoding.Encoding
	var tag string
	switch {
	case oddZeros*10 >= zeros*8: // 至少 80% 的零字节在奇数位 → 小端
		e, tag = xunicode.UTF16(xunicode.LittleEndian, xunicode.IgnoreBOM), "UTF-16LE"
	case evenZeros*10 >= zeros*8:
		e, tag = xunicode.UTF16(xunicode.BigEndian, xunicode.IgnoreBOM), "UTF-16BE"
	default:
		return "", "", false
	}
	s, ok := tryDecode(b, e)
	if !ok {
		return "", "", false
	}
	return s, tag, true
}

// decodeWith 用 e 解码 b。返回 error 表示解码器本身报错（如 UTF-16 长度非偶数）；
// 大多数单/双字节解码器遇到非法字节时只是产出 U+FFFD 而不报错。
func decodeWith(b []byte, e encoding.Encoding) (string, error) {
	r := transform.NewReader(bytes.NewReader(b), e.NewDecoder())
	var out bytes.Buffer
	// 预分配容量（GBK/Big5 转 UTF-8 约 1.5x 膨胀 + ReadFrom 余量），减少大文件多次扩容拷贝。
	out.Grow(len(b) + len(b)/2 + bytes.MinRead)
	if _, err := out.ReadFrom(r); err != nil {
		return out.String(), err
	}
	return out.String(), nil
}

// tryDecode 用 e 解码 b；若解码器报错、结果含 U+FFFD 或非合法 UTF-8 则视为解码失败。
func tryDecode(b []byte, e encoding.Encoding) (string, bool) {
	s, err := decodeWith(b, e)
	if err != nil {
		return "", false
	}
	if strings.ContainsRune(s, '\uFFFD') {
		return "", false
	}
	if !utf8.ValidString(s) {
		return "", false
	}
	return s, true
}

// DecodeAs 用指定编码名解码；encName 支持 UTF-8 / UTF-16LE / UTF-16BE / GBK / GB18030 / Big5
// （大小写不敏感，允许带 - 或 _），未知编码名返回 error。
//
// 语义：UTF-8 严格校验（存在非法字节即报错），因为强制 UTF-8 却拿到非 UTF-8 字节属于调用方配置错误；
// UTF-16 仅在解码器硬失败时报错；GBK/GB18030/Big5 为尽力解码，非法字节被替换成 U+FFFD 但不报错，
// 避免用户手动指定编码时个别坏字节导致整本书转换失败。
func DecodeAs(b []byte, encName string) (string, error) {
	name := strings.ToUpper(strings.TrimSpace(encName))
	name = strings.NewReplacer("-", "", "_", "", " ", "").Replace(name)
	switch name {
	case "UTF8":
		rest := bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
		if !utf8.Valid(rest) {
			return "", fmt.Errorf("按 UTF-8 解码失败: 存在非法字节")
		}
		return string(rest), nil
	case "UTF16LE":
		rest := bytes.TrimPrefix(b, []byte{0xFF, 0xFE})
		s, err := decodeWith(rest, xunicode.UTF16(xunicode.LittleEndian, xunicode.IgnoreBOM))
		if err != nil {
			return "", fmt.Errorf("按 UTF-16LE 解码失败: %w", err)
		}
		return strings.TrimPrefix(s, "\uFEFF"), nil
	case "UTF16BE":
		rest := bytes.TrimPrefix(b, []byte{0xFE, 0xFF})
		s, err := decodeWith(rest, xunicode.UTF16(xunicode.BigEndian, xunicode.IgnoreBOM))
		if err != nil {
			return "", fmt.Errorf("按 UTF-16BE 解码失败: %w", err)
		}
		return strings.TrimPrefix(s, "\uFEFF"), nil
	case "GBK", "GB18030", "BIG5":
		e := simplifiedchinese.GBK
		if name == "GB18030" {
			e = simplifiedchinese.GB18030
		} else if name == "BIG5" {
			e = traditionalchinese.Big5
		}
		// 有损但不报错：保留已解出的部分，坏字节成为 U+FFFD。
		s, _ := decodeWith(b, e)
		return s, nil
	}
	return "", fmt.Errorf("未知编码名 %q（支持 UTF-8/UTF-16LE/UTF-16BE/GBK/GB18030/Big5）", encName)
}

// DetectAndDecodeTolerant 与 DetectAndDecode 相同的探测流程，但绝不因个别坏字节失败：
// 全部候选严格解码失败时，用打分最高的候选做有损解码（非法字节替换为 U+FFFD），lossy 置 true。
// 返回值 lossy=true 表示文本里有无法解码的字节被替换。
func DetectAndDecodeTolerant(b []byte) (text, enc string, lossy bool, err error) {
	if t, e, derr := DetectAndDecode(b); derr == nil {
		return t, e, false, nil
	}
	// 严格路径失败。带 BOM 时编码本身是确定的，只是内容有坏字节，按 BOM 指定的编码有损解码。
	switch {
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		s, _ := decodeWith(b[2:], xunicode.UTF16(xunicode.LittleEndian, xunicode.IgnoreBOM))
		return s, "UTF-16LE", true, nil
	case bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		s, _ := decodeWith(b[2:], xunicode.UTF16(xunicode.BigEndian, xunicode.IgnoreBOM))
		return s, "UTF-16BE", true, nil
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		return lossyUTF8(b[3:]), "UTF-8", true, nil
	}
	if len(b) == 0 {
		return "", "UTF-8", false, nil
	}
	s, tag := lossyDecodeBest(b)
	return s, tag, true, nil
}

// lossyDecodeBest 用各候选（含无 BOM 容错 UTF-8）在样本上打分，返回最优编码的全量有损解码结果。
// 将 UTF-8 纳入候选可防止“含个别坏字节的无 BOM UTF-8 文本”被强制按 GBK 解成整本乱码。
func lossyDecodeBest(b []byte) (string, string) {
	sample := extractDetectSample(b, detectSampleBytes)
	useSample := len(sample) < len(b)

	bestIdx := -1 // -1 表示 UTF-8
	bestText := lossyUTF8(sample)
	bestScore := scoreDecoded(bestText)
	bestTag := "UTF-8"

	for i, c := range candidateEncodings {
		s, _ := decodeWith(sample, c.e)
		sc := scoreDecoded(s)
		if sc > bestScore {
			bestScore, bestText, bestTag, bestIdx = sc, s, c.tag, i
		}
	}

	if !useSample {
		return bestText, bestTag
	}
	if bestIdx < 0 {
		return lossyUTF8(b), "UTF-8"
	}
	s, _ := decodeWith(b, candidateEncodings[bestIdx].e)
	return s, bestTag
}

// lossyUTF8 把非法 UTF-8 字节替换为 U+FFFD，保证下游拿到的一定是合法 UTF-8。
func lossyUTF8(b []byte) string {
	return strings.ToValidUTF8(string(b), "\uFFFD")
}

// SanitizeXMLText 丢弃 XML 1.0 不允许的字符（除 \t \n \r 外的 C0 控制符、0xFFFE、0xFFFF、
// 代理区码位），并顺带把非法 UTF-8 字节替换为 U+FFFD。
// GBK 文本里残留的 0x01–0x08/0x0B/0x0C/0x0E–0x1F 若原样进 XHTML 会让整本 EPUB 非法，
// 因此 EscapeText / EscapeForXMLAttr 都会先调用本函数。
func SanitizeXMLText(s string) string {
	clean := utf8.ValidString(s)
	if clean {
		for _, r := range s {
			if !isXMLChar(r) {
				clean = false
				break
			}
		}
	}
	if clean {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		// 非法 UTF-8 字节经 range 得到 U+FFFD，属合法 XML 字符，直接写入。
		if isXMLChar(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// isXMLChar 判断 r 是否属于 XML 1.0 允许的字符集：
// #x9 | #xA | #xD | [#x20-#xD7FF] | [#xE000-#xFFFD] | [#x10000-#x10FFFF]。
func isXMLChar(r rune) bool {
	switch {
	case r == 0x09 || r == 0x0A || r == 0x0D:
		return true
	case r >= 0x20 && r <= 0xD7FF:
		return true
	case r >= 0xE000 && r <= 0xFFFD:
		return true
	case r >= 0x10000 && r <= 0x10FFFF:
		return true
	}
	return false
}

// EscapeText 将一段纯文本转义为可安全放进 XHTML 的字符串。
// 先丢弃 XML 非法字符，再转义 < > & " '；保留全角空格。
// 换行由调用方按段组装，本函数不处理。
func EscapeText(s string) string {
	return html.EscapeString(SanitizeXMLText(s))
}

// NormalizeEOL 将 \r\n / \r 统一为 \n。
func NormalizeEOL(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s
}

// EscapeForXMLAttr 转义用于 XML 属性值的字符串。
// 与 EscapeText 一样先丢弃 XML 非法字符，避免属性值把整份 XHTML 带坏。
func EscapeForXMLAttr(s string) string {
	return xmlAttrReplacer.Replace(SanitizeXMLText(s))
}

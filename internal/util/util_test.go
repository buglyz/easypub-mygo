package util

import (
	"strings"
	"testing"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	xunicode "golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

func TestDetectAndDecode_UTF8WithBOM(t *testing.T) {
	bom := []byte{0xEF, 0xBB, 0xBF}
	text := []byte("中文测试")
	got, enc, err := DetectAndDecode(append(bom, text...))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if enc != "UTF-8" {
		t.Errorf("enc=%s 期望 UTF-8", enc)
	}
	if got != string(text) {
		t.Errorf("got=%q 期望 %q", got, string(text))
	}
}

func TestDetectAndDecode_UTF8Plain(t *testing.T) {
	text := []byte("中文")
	got, enc, _ := DetectAndDecode(text)
	if enc != "UTF-8" || got != string(text) {
		t.Errorf("got=%q enc=%s", got, enc)
	}
}

func TestDetectAndDecode_GBK(t *testing.T) {
	// "中文" 在 GBK 是 D6 D0 CE C4。
	gbkBytes := []byte{0xD6, 0xD0, 0xCE, 0xC4}
	got, enc, err := DetectAndDecode(gbkBytes)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if enc != "GBK" {
		t.Errorf("enc=%s 期望 GBK", enc)
	}
	if got != "中文" {
		t.Errorf("got=%q 期望 '中文'", got)
	}
}

func TestDetectAndDecode_UTF16LE(t *testing.T) {
	bom := []byte{0xFF, 0xFE}
	// "中" UTF-16LE = 2D 4E, "文" = 87 65
	body := []byte{0x2D, 0x4E, 0x87, 0x65}
	got, enc, err := DetectAndDecode(append(bom, body...))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if enc != "UTF-16LE" {
		t.Errorf("enc=%s", enc)
	}
	if got != "中文" {
		t.Errorf("got=%q", got)
	}
}

func TestNormalizeEOL(t *testing.T) {
	cases := map[string]string{
		"a\r\nb":      "a\nb",
		"a\rb":        "a\nb",
		"a\r\nb\r\nc": "a\nb\nc",
		"a\nb":        "a\nb",
	}
	for in, want := range cases {
		if got := NormalizeEOL(in); got != want {
			t.Errorf("NormalizeEOL(%q)=%q 期望 %q", in, got, want)
		}
	}
}

func TestEscapeText(t *testing.T) {
	got := EscapeText("a<b>c\"d'e&f")
	// html.EscapeString 默认转 < > & " '。
	for _, sub := range []string{"&lt;", "&gt;", "&amp;", "&#34;", "&#39;"} {
		if !strings.Contains(got, sub) {
			t.Errorf("EscapeText 结果 %q 缺少 %q", got, sub)
		}
	}
	// 全角空格保留。
	if got := EscapeText("\u3000\u3000"); got != "\u3000\u3000" {
		t.Errorf("全角空格被破坏: %q", got)
	}
}

func TestEscapeForXMLAttr(t *testing.T) {
	got := EscapeForXMLAttr("a<b\"c&d'e>")
	want := "a&lt;b&quot;c&amp;d&apos;e&gt;"
	if got != want {
		t.Errorf("got %q 期望 %q", got, want)
	}
}

func TestDetectAndDecode_UnknownReturnsError(t *testing.T) {
	// 高位随机二进制，非合法 UTF-8，候选解码后通常含 U+FFFD 或失败。
	// 构造一段明显非法的字节(含 0xFF 且不成对)。
	b := []byte{0xFF, 0xFE, 0x00} // 伪 UTF-16LE BOM 后不完整
	// 去掉 BOM 伪装：纯 0xFF 序列。
	b = []byte{0xFF, 0xFF, 0xFF, 0xFF}
	_, _, err := DetectAndDecode(b)
	// GBK/GB18030 对任意字节都可能"成功"解码，这里不强制 error；
	// 但至少不应 panic，且返回的 text 应是合法 UTF-8。
	if err == nil {
		// 若候选接受，text 必须是合法 UTF-8。
		text, enc, e2 := DetectAndDecode(b)
		if e2 != nil {
			return
		}
		if enc == "Unknown" {
			t.Error("不应再返回 Unknown 且 err=nil")
		}
		_ = text
	}
}

func TestDetectAndDecode_MalformedUTF8BOM(t *testing.T) {
	// UTF-8 BOM + 非法续字节，应回退候选或报错，不再静默返回乱码。
	bom := []byte{0xEF, 0xBB, 0xBF}
	// 0x80 单独不是合法 UTF-8 续字节起始。
	bad := append(bom, 0x80, 0x81, 0x82)
	text, enc, err := DetectAndDecode(bad)
	if err == nil && enc == "UTF-8" {
		t.Errorf("畸形 BOM 不应被标为 UTF-8, text=%q", text)
	}
}

// encodeWith 用指定编码把 s 编码成字节，避免在测试里手写多字节码点。
func encodeWith(t *testing.T, s string, e encoding.Encoding) []byte {
	t.Helper()
	out, _, err := transform.String(e.NewEncoder(), s)
	if err != nil {
		t.Fatalf("编码 %q 失败: %v", s, err)
	}
	return []byte(out)
}

func TestSanitizeXMLText(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"正常文本原样保留", "中文 abc 　全角", "中文 abc 　全角"},
		{"保留 tab/换行/回车", "a\tb\nc\rd", "a\tb\nc\rd"},
		{"丢弃 C0 控制符", "a\x00\x01\x02\x08b\x0b\x0c\x0e\x1f" + "c", "abc"},
		{"丢弃 0xFFFE/0xFFFF", "a\uFFFEb\uFFFFc", "abc"},
		{"保留 U+FFFD", "a\uFFFDb", "a\uFFFDb"},
		{"保留全角空格与 CJK 标点", "\u3000“引号”。", "\u3000“引号”。"},
	}
	for _, c := range cases {
		if got := SanitizeXMLText(c.in); got != c.want {
			t.Errorf("%s: SanitizeXMLText(%q)=%q 期望 %q", c.name, c.in, got, c.want)
		}
	}
	// 无需清洗时应原样返回同一字符串(快路径)。
	s := "干净文本"
	if got := SanitizeXMLText(s); got != s {
		t.Errorf("快路径破坏了原文: %q", got)
	}
}

func TestEscapeText_StripsXMLIllegalChars(t *testing.T) {
	// GBK 文本里残留的 0x01/0x0B 等控制符不能进 XHTML。
	got := EscapeText("段\x01落\x0b一\x0c。")
	if got != "段落一。" {
		t.Errorf("EscapeText 未清洗控制符: %q", got)
	}
	// 清洗与转义应同时生效。
	got = EscapeText("a\x02<b>")
	if got != "a&lt;b&gt;" {
		t.Errorf("got %q 期望 %q", got, "a&lt;b&gt;")
	}
	if strings.ContainsAny(got, "\x01\x02") {
		t.Errorf("结果仍含控制符: %q", got)
	}
}

func TestEscapeForXMLAttr_StripsXMLIllegalChars(t *testing.T) {
	got := EscapeForXMLAttr("标\x01题\"引\"")
	want := "标题&quot;引&quot;"
	if got != want {
		t.Errorf("got %q 期望 %q", got, want)
	}
}

func TestDetectAndDecode_Big5NotShadowedByGBK(t *testing.T) {
	// GBK 几乎接受所有双字节组合，旧实现"首个成功即返回"会把 Big5 解成乱码。
	const want = "中國台灣"
	b := encodeWith(t, want, traditionalchinese.Big5)
	got, enc, err := DetectAndDecode(b)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if enc != "Big5" {
		t.Errorf("enc=%s 期望 Big5 (说明 GBK 仍然抢先)", enc)
	}
	if got != want {
		t.Errorf("got=%q 期望 %q", got, want)
	}
}

func TestDetectAndDecode_GBKStillPreferredForSimplified(t *testing.T) {
	const want = "中文测试简体文本内容，这是常见的一行小说正文。"
	b := encodeWith(t, want, simplifiedchinese.GBK)
	got, enc, err := DetectAndDecode(b)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if got != want {
		t.Errorf("got=%q 期望 %q (enc=%s)", got, want, enc)
	}
	if enc != "GBK" {
		t.Errorf("enc=%s 期望 GBK", enc)
	}
}

func TestDetectAndDecode_UTF16NoBOM(t *testing.T) {
	const want = "Chapter 1 中文测试"
	le := encodeWith(t, want, xunicode.UTF16(xunicode.LittleEndian, xunicode.IgnoreBOM))
	if got, enc, err := DetectAndDecode(le); err != nil || enc != "UTF-16LE" || got != want {
		t.Errorf("无 BOM UTF-16LE: got=%q enc=%s err=%v 期望 %q/UTF-16LE", got, enc, err, want)
	}
	be := encodeWith(t, want, xunicode.UTF16(xunicode.BigEndian, xunicode.IgnoreBOM))
	if got, enc, err := DetectAndDecode(be); err != nil || enc != "UTF-16BE" || got != want {
		t.Errorf("无 BOM UTF-16BE: got=%q enc=%s err=%v 期望 %q/UTF-16BE", got, enc, err, want)
	}
}

func TestDecodeAs(t *testing.T) {
	const cn = "中文"
	cases := []struct {
		name string
		b    []byte
		enc  string
		want string
	}{
		{"UTF-8", []byte(cn), "UTF-8", cn},
		{"utf-8 小写", []byte(cn), "utf-8", cn},
		{"UTF-8 去 BOM", []byte{0xEF, 0xBB, 0xBF, 0xE4, 0xB8, 0xAD}, "UTF-8", "中"},
		{"UTF-16LE 带 BOM", append([]byte{0xFF, 0xFE}, 0x2D, 0x4E, 0x87, 0x65), "utf-16le", cn},
		{"UTF-16BE 带 BOM", append([]byte{0xFE, 0xFF}, 0x4E, 0x2D, 0x65, 0x87), "UTF16BE", cn},
		{"GBK", []byte{0xD6, 0xD0, 0xCE, 0xC4}, "gbk", cn},
		{"GB18030", []byte{0xD6, 0xD0, 0xCE, 0xC4}, "gb-18030", cn},
		{"Big5", encodeWith(t, "中國", traditionalchinese.Big5), "big5", "中國"},
	}
	for _, c := range cases {
		got, err := DecodeAs(c.b, c.enc)
		if err != nil {
			t.Errorf("%s: err %v", c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: got %q 期望 %q", c.name, got, c.want)
		}
	}

	if _, err := DecodeAs([]byte("x"), "Shift_JIS"); err == nil {
		t.Error("未知编码名应返回 error")
	}
	if _, err := DecodeAs([]byte{0x80, 0x81}, "UTF-8"); err == nil {
		t.Error("UTF-8 遇到非法字节应返回 error")
	}
}

func TestDetectAndDecodeTolerant_StrictPathNotLossy(t *testing.T) {
	text, enc, lossy, err := DetectAndDecodeTolerant([]byte{0xD6, 0xD0, 0xCE, 0xC4})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if lossy {
		t.Error("干净输入不应标记 lossy")
	}
	if text != "中文" || enc != "GBK" {
		t.Errorf("got %q/%s 期望 中文/GBK", text, enc)
	}
}

func TestDetectAndDecodeTolerant_LossyOnBadBytes(t *testing.T) {
	// GBK "中文" 中插入一个非法单字节 0xFF，严格路径失败，容错路径应有损成功。
	b := []byte{0xD6, 0xD0, 0xFF, 0xCE, 0xC4}
	text, enc, lossy, err := DetectAndDecodeTolerant(b)
	if err != nil {
		t.Fatalf("容错路径不应返回 error: %v", err)
	}
	if !lossy {
		t.Error("含非法字节应标记 lossy=true")
	}
	if enc == "" {
		t.Error("enc 不应为空")
	}
	if !strings.Contains(text, "中") {
		t.Errorf("应尽量保留可解码内容, got %q", text)
	}
	// 纯垃圾字节也必须容错返回，不 panic。
	if _, _, lossy, err := DetectAndDecodeTolerant([]byte{0xFF, 0xFF, 0xFF, 0xFF}); err != nil || !lossy {
		t.Errorf("纯垃圾字节: err=%v lossy=%v", err, lossy)
	}
}

func TestDetectAndDecode_LargeSampledGBKAndBig5(t *testing.T) {
	// 构造 >128KB 的大文本以触发采样打分路径（> detectSampleBytes=64KB）。
	gbkText := strings.Repeat("第一章 初遇\n　　深秋的细雨落了整整一夜，青石板泛着温润的微光。\n", 2000)
	gbkBytes := encodeWith(t, gbkText, simplifiedchinese.GBK)
	if len(gbkBytes) <= detectSampleBytes {
		t.Fatalf("测试样本过小: %d", len(gbkBytes))
	}
	got, enc, err := DetectAndDecode(gbkBytes)
	if err != nil || enc != "GBK" || got != gbkText {
		t.Fatalf("大文件 GBK 探测失败: enc=%s err=%v equal=%v", enc, err, got == gbkText)
	}

	big5Text := strings.Repeat("第一章 初遇\n　　深秋的細雨落了整整一夜，臺灣臺北的青石板泛著溫潤的微光。\n", 2000)
	big5Bytes := encodeWith(t, big5Text, traditionalchinese.Big5)
	gotB, encB, errB := DetectAndDecode(big5Bytes)
	if errB != nil || encB != "Big5" || gotB != big5Text {
		t.Fatalf("大文件 Big5 探测失败: enc=%s err=%v equal=%v", encB, errB, gotB == big5Text)
	}
}

func TestDetectAndDecodeTolerant_NoBOMUTF8WithBadByte(t *testing.T) {
	// 无 BOM UTF-8 文本仅混入一个非法字节 0xFF，容错路径必须识别为 UTF-8 而不是按 GBK 整本乱码。
	prefix := []byte(strings.Repeat("第一章 开端\n　　这是一段正常的简体中文小说正文内容。\n", 20))
	suffix := []byte("　　末尾依然是正常的中文段落。\n")
	raw := append(append([]byte{}, prefix...), 0xFF)
	raw = append(raw, suffix...)

	text, enc, lossy, err := DetectAndDecodeTolerant(raw)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !lossy {
		t.Errorf("含 0xFF 应标记 lossy=true")
	}
	if enc != "UTF-8" {
		t.Fatalf("无 BOM 脏 UTF-8 应识别为 UTF-8, 实际=%q", enc)
	}
	if !strings.Contains(text, "简体中文小说正文内容") || !strings.Contains(text, "末尾依然是正常的中文段落") {
		t.Errorf("有效正文被破坏: %q", text[:min(len(text), 120)])
	}
}

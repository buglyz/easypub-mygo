package mobi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestMobiPathFor(t *testing.T) {
	if got := mobiPathFor("a/b/book.epub"); got != "a/b/book.mobi" {
		t.Errorf("got=%s", got)
	}
}

func TestPalmDOCRoundTrip(t *testing.T) {
	samples := []string{
		"",
		"Hello World! Hello World! Hello World!",
		"　　深秋的细雨落了整整一夜，朱雀大街上的青石板泛着温润的微光。深秋的细雨落了整整一夜。",
		strings.Repeat("<p>测试中文与 ASCII mixed 1234567890   spaced words.</p>\n", 80),
	}
	for idx, s := range samples {
		in := []byte(s)
		comp := compressPalmDOC(in)
		dec, err := decompressPalmDOC(comp)
		if err != nil {
			t.Fatalf("sample[%d] decompress err: %v", idx, err)
		}
		if !bytes.Equal(in, dec) {
			t.Fatalf("sample[%d] mismatch: got len=%d want len=%d", idx, len(dec), len(in))
		}
	}
}

// huffCoverageText 构造 ≥20KB 的 HUFF 测试正文：
//  1. 全部 256 个字节值各出现一次 —— dict1 的 256 个槽位都被真实使用；
//  2. 高频 ASCII 段 —— 常用字符拿到 <=8 位短码，命中 dict1 短码分支；
//  3. 中文段 —— 多字节 rune 短语把符号总数推过 256，迫使出现 >8 位长码，命中 dict2 分支。
func huffCoverageText() []byte {
	var buf bytes.Buffer
	for b := 0; b < 256; b++ {
		buf.WriteByte(byte(b))
	}
	buf.WriteString(strings.Repeat("The quick brown fox jumps over the lazy dog 0123456789 ", 120))
	buf.WriteString(strings.Repeat("　　深秋的细雨落了整整一夜，朱雀大街上的青石板泛着温润的微光。", 200))
	return buf.Bytes()
}

// TestHuffDicRoundTrip 用独立的标准解码器（huffOracle）校验 -c2 编码结果。
func TestHuffDicRoundTrip(t *testing.T) {
	text := huffCoverageText()
	if len(text) < 20<<10 {
		t.Fatalf("测试正文过小: %d 字节", len(text))
	}
	chunks := splitUTF8Chunks(text, palmDOCRecordSize)
	enc, err := buildHuffDic(chunks)
	if err != nil {
		t.Fatalf("buildHuffDic: %v", err)
	}
	if len(enc.huffRecord) != huffRecordSize {
		t.Fatalf("HUFF 长度=%d, 期望 %d", len(enc.huffRecord), huffRecordSize)
	}

	oracle, err := newHuffOracle(enc.huffRecord, enc.cdicRecords)
	if err != nil {
		t.Fatalf("标准解码器拒绝该 HUFF 记录: %v", err)
	}

	var rebuilt bytes.Buffer
	totalComp := 0
	for i, ch := range chunks {
		comp := enc.compressChunk(ch)
		totalComp += len(comp)
		dec, err := oracle.unpack(comp)
		if err != nil {
			t.Fatalf("chunk[%d] 解码失败: %v", i, err)
		}
		if !bytes.Equal(ch, dec) {
			t.Fatalf("chunk[%d] 不一致: got=%d want=%d", i, len(dec), len(ch))
		}
		rebuilt.Write(dec)
	}
	if rebuilt.String() != string(text) {
		t.Fatalf("拼接还原文本不一致")
	}

	// 分支覆盖：只走短码时 dict2 的 (minCode, maxCode) 根本没被读过，
	// 偏移错位也不会暴露，因此必须断言两条路径都真实命中。
	if oracle.shortHits == 0 {
		t.Fatalf("dict1 短码分支未被命中，测试文本未覆盖该路径")
	}
	if oracle.longHits == 0 {
		t.Fatalf("dict2 长码分支未被命中，测试文本未覆盖该路径")
	}
	if totalComp >= len(text) {
		t.Errorf("HUFF/CDIC 未达到压缩效果: comp=%d raw=%d", totalComp, len(text))
	}
}

// TestHuffRecordOffsetsCanonical 断言 HUFF 头里的四个段偏移严格等于规范值。
func TestHuffRecordOffsetsCanonical(t *testing.T) {
	enc, err := buildHuffDic(splitUTF8Chunks(huffCoverageText(), palmDOCRecordSize))
	if err != nil {
		t.Fatalf("buildHuffDic: %v", err)
	}
	h := enc.huffRecord
	want := []struct {
		name string
		off  int
		val  uint32
	}{
		{"off1(dict1 BE)", 4, 24},
		{"off2(dict2 BE)", 8, 1048},
		{"off3(dict1 LE)", 12, 1304},
		{"off4(dict2 LE)", 16, 2328},
		{"reserved", 20, 0},
	}
	for _, w := range want {
		if got := binary.BigEndian.Uint32(h[w.off : w.off+4]); got != w.val {
			t.Errorf("HUFF 头 %s = %d, 期望 %d", w.name, got, w.val)
		}
	}
}

func TestConvertContext_AllCompressionModesAndCover(t *testing.T) {
	dir := t.TempDir()
	epubPath := filepath.Join(dir, "novel.epub")
	writeTestEPUBWithCover(t, epubPath)

	for _, mode := range []int{0, 1, 2} {
		outMobi, err := ConvertContext(context.Background(), Options{Compress: mode}, epubPath)
		if err != nil {
			t.Fatalf("mode=%d ConvertContext 失败: %v", mode, err)
		}
		data, err := os.ReadFile(outMobi)
		if err != nil {
			t.Fatalf("读取产物失败: %v", err)
		}
		verifyMOBIStructure(t, data, mode)
	}
}

// TestMOBIImageRecordsMatchRecindex 覆盖"有封面 + 正文 2 张插图 + 其中 1 张不可解码"：
// 断言正文 recindex 与图片 record 顺序严格一一对应，缩略图排在所有正文图片之后。
func TestMOBIImageRecordsMatchRecindex(t *testing.T) {
	dir := t.TempDir()
	epubPath := filepath.Join(dir, "illustrated.epub")
	writeTestEPUBWithBodyImages(t, epubPath)

	// flat.Images 顺序 = [封面 400x600, img-a 200x300, img-b 不可解码]
	// 期望 record 顺序：封面、img-a、1x1 占位、缩略图 160x240。
	wantDims := [][2]int{{400, 600}, {200, 300}, {1, 1}, {160, 240}}

	for _, mode := range []int{0, 1, 2} {
		outMobi, err := ConvertContext(context.Background(), Options{Compress: mode}, epubPath)
		if err != nil {
			t.Fatalf("mode=%d 转换失败: %v", mode, err)
		}
		data, err := os.ReadFile(outMobi)
		if err != nil {
			t.Fatalf("读取产物失败: %v", err)
		}
		mf := parseMOBIFile(t, data)
		html := string(mf.body(t, mode))
		firstImg := binary.BigEndian.Uint32(mf.r0[108:112])
		if firstImg == noRecord {
			t.Fatalf("mode=%d 未写入图片记录", mode)
		}

		gotIdx := recindexSequence(t, html)
		wantIdx := []int{1, 2, 3}
		if len(gotIdx) != len(wantIdx) {
			t.Fatalf("mode=%d 正文 recindex 序列=%v, 期望 %v", mode, gotIdx, wantIdx)
		}
		for i := range wantIdx {
			if gotIdx[i] != wantIdx[i] {
				t.Fatalf("mode=%d 正文 recindex 序列=%v, 期望 %v", mode, gotIdx, wantIdx)
			}
		}

		// recindex=n 必须落在第 n 个图片 record 上（1-based，相对 firstImgIdx）。
		for _, n := range gotIdx {
			rec := mf.recs[int(firstImg)+n-1]
			w, h := decodeJPEGDims(t, rec)
			if w != wantDims[n-1][0] || h != wantDims[n-1][1] {
				t.Fatalf("mode=%d recindex=%d 指向的 record 尺寸=%dx%d, 期望 %dx%d",
					mode, n, w, h, wantDims[n-1][0], wantDims[n-1][1])
			}
		}

		// 缩略图必须是最后一个图片 record，且紧跟其后的就是 FLIS。
		thumbRec := mf.recs[int(firstImg)+len(wantDims)-1]
		tw, th := decodeJPEGDims(t, thumbRec)
		if tw != wantDims[3][0] || th != wantDims[3][1] {
			t.Fatalf("mode=%d 缩略图尺寸=%dx%d, 期望 %dx%d", mode, tw, th, wantDims[3][0], wantDims[3][1])
		}
		next := mf.recs[int(firstImg)+len(wantDims)]
		if string(next[:4]) != "FLIS" {
			t.Fatalf("mode=%d 图片记录数量异常，缩略图之后不是 FLIS: %q", mode, next[:4])
		}

		// EXTH 202 必须等于缩略图相对 firstImgIdx 的 0-based 偏移。
		exth := mf.exth(t)
		if got := exthU32(t, exth, 201); got != 0 {
			t.Fatalf("mode=%d EXTH 201(封面偏移)=%d, 期望 0", mode, got)
		}
		if got := exthU32(t, exth, 202); got != uint32(len(wantDims)-1) {
			t.Fatalf("mode=%d EXTH 202(缩略图偏移)=%d, 期望 %d", mode, got, len(wantDims)-1)
		}
		if got := exthU32(t, exth, 203); got != 0 {
			t.Fatalf("mode=%d EXTH 203(封面标志)=%d, 期望 0", mode, got)
		}
	}
}

// TestMOBINoDRMFields 断言 DRM 四元组落在标准槽位（offset=0xFFFFFFFF、其余为 0）。
func TestMOBINoDRMFields(t *testing.T) {
	dir := t.TempDir()
	epubPath := filepath.Join(dir, "drm.epub")
	writeTestEPUBWithCover(t, epubPath)

	outMobi, err := ConvertContext(context.Background(), Options{Compress: 1}, epubPath)
	if err != nil {
		t.Fatalf("转换失败: %v", err)
	}
	data, err := os.ReadFile(outMobi)
	if err != nil {
		t.Fatalf("读取产物失败: %v", err)
	}
	mf := parseMOBIFile(t, data)

	// 相对 MOBI 头 0x94..0xA0，即 rec0[164:180]
	if got := binary.BigEndian.Uint32(mf.r0[164:168]); got != noRecord {
		t.Errorf("DRM offset = %#x, 期望 0xFFFFFFFF", got)
	}
	if got := binary.BigEndian.Uint32(mf.r0[168:172]); got != 0 {
		t.Errorf("DRM count = %#x, 期望 0（非 0 会被判定为受 DRM 保护）", got)
	}
	if got := binary.BigEndian.Uint32(mf.r0[172:176]); got != 0 {
		t.Errorf("DRM size = %#x, 期望 0", got)
	}
	if got := binary.BigEndian.Uint32(mf.r0[176:180]); got != 0 {
		t.Errorf("DRM flags = %#x, 期望 0", got)
	}
	// 0xA4（rec0[180:184]）是 unknown 字段，保持 0。
	if got := binary.BigEndian.Uint32(mf.r0[180:184]); got != 0 {
		t.Errorf("rec0[180:184] = %#x, 期望 0", got)
	}
}

func TestConvertContextRejectsInvalidCompress(t *testing.T) {
	dir := t.TempDir()
	epubPath := filepath.Join(dir, "bad.epub")
	writeTestEPUBWithCover(t, epubPath)

	for _, lvl := range []int{3, -1, 42} {
		_, err := ConvertContext(context.Background(), Options{Compress: lvl}, epubPath)
		if err == nil {
			t.Fatalf("compress=%d 未报错", lvl)
		}
		if !strings.Contains(err.Error(), "不支持的压缩级别") {
			t.Fatalf("compress=%d 错误信息不符: %v", lvl, err)
		}
		if _, serr := os.Stat(mobiPathFor(epubPath)); serr == nil {
			t.Fatalf("compress=%d 非法时仍落盘了产物", lvl)
		}
	}
}

// TestBuildMOBIFileHonorsContext 确认 ctx 已贯穿到打包阶段。
func TestBuildMOBIFileHonorsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	book := &epubBook{Title: "T", Language: "zh-CN"}
	flat := &flattenedBook{
		HTML:        []byte("<html><body>x</body></html>"),
		Images:      [][]byte{{0xFF, 0xD8, 0xFF, 0xD9}},
		HasCoverImg: true,
	}
	err := buildMOBIFile(ctx, book, flat, 1, filepath.Join(t.TempDir(), "ctx.mobi"))
	if err == nil {
		t.Fatalf("已取消的 ctx 未生效")
	}
}

// TestFlattenNavPointsLimits 覆盖 NCX 递归的深度与总量上限。
func TestFlattenNavPointsLimits(t *testing.T) {
	// 深度：构造 maxNavDepth+8 层嵌套，结果必须被截到 maxNavDepth+1 条。
	var deep func(d int) []ncxNavPoint
	deep = func(d int) []ncxNavPoint {
		np := ncxNavPoint{}
		np.Label.Text = fmt.Sprintf("L%d", d)
		np.Content.Src = "ch.html"
		if d > 0 {
			np.Children = deep(d - 1)
		}
		return []ncxNavPoint{np}
	}
	var got []epubNavPoint
	flattenNavPoints(&got, deep(maxNavDepth+8), ".", 0)
	if len(got) == 0 {
		t.Fatalf("深度限制把全部条目都丢掉了")
	}
	if len(got) > maxNavDepth+1 {
		t.Fatalf("深度未受限: 收集到 %d 条, 上限 %d", len(got), maxNavDepth+1)
	}

	// 总量：超过 maxNavPoints 的部分必须被截断。
	points := make([]ncxNavPoint, maxNavPoints+5)
	for i := range points {
		points[i].Label.Text = "x"
		points[i].Content.Src = "ch.html"
	}
	var flat []epubNavPoint
	flattenNavPoints(&flat, points, ".", 0)
	if len(flat) != maxNavPoints {
		t.Fatalf("总量上限失效: 收集到 %d 条, 期望 %d", len(flat), maxNavPoints)
	}
}

// TestReadEPUBFailsOnBrokenSpine 覆盖"spine 章节读取失败不再静默跳过"。
func TestReadEPUBFailsOnBrokenSpine(t *testing.T) {
	dir := t.TempDir()
	epubPath := filepath.Join(dir, "broken.epub")

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	writeZipFile(t, zw, "mimetype", []byte("application/epub+zip"))
	writeZipFile(t, zw, "META-INF/container.xml", []byte(`<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`))
	writeZipFile(t, zw, "OEBPS/content.opf", []byte(`<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>T</dc:title></metadata>
  <manifest>
    <item id="ch1" href="chapter1.html" media-type="application/xhtml+xml"/>
    <item id="ch2" href="chapter2.html" media-type="application/xhtml+xml"/>
  </manifest>
  <spine><itemref idref="ch1"/><itemref idref="ch2"/></spine>
</package>`))
	writeZipFile(t, zw, "OEBPS/chapter1.html", []byte(`<html><body><p>ok</p></body></html>`))
	// chapter2.html 故意缺失
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(epubPath, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := readEPUB(epubPath)
	if err == nil {
		t.Fatalf("缺失章节未报错")
	}
	if !strings.Contains(err.Error(), "1 个 spine 章节读取失败") {
		t.Fatalf("错误信息不符: %v", err)
	}
}

// TestReadZipEntryLimit 覆盖单条 zip 条目的读取上限（不信任声明的解压尺寸）。
func TestReadZipEntryLimit(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	writeZipFile(t, zw, "small.png", []byte("tiny"))
	// 33MB 全零：压缩后很小，解压后超过 32MB 上限。
	writeZipFile(t, zw, "bomb.png", make([]byte, 33<<20))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[f.Name] = f
	}

	if data, err := readZipEntry(files, "small.png", maxImageEntryBytes); err != nil || string(data) != "tiny" {
		t.Fatalf("小文件读取失败: data=%q err=%v", data, err)
	}
	if _, err := readZipEntry(files, "bomb.png", maxImageEntryBytes); err == nil {
		t.Fatalf("超限条目未报错")
	} else if !strings.Contains(err.Error(), "上限") {
		t.Fatalf("错误信息不符: %v", err)
	}
}

// TestNormalizeImageToJPEGRejectsOversizedImage 覆盖解码前的像素总量校验。
func TestNormalizeImageToJPEGRejectsOversizedImage(t *testing.T) {
	// 只构造合法 IHDR，声明 30000x30000：DecodeConfig 能读，完整解码要 ~3.6GB。
	huge := fakePNG(t, 30000, 30000)
	if _, _, err := image.DecodeConfig(bytes.NewReader(huge)); err != nil {
		t.Fatalf("构造的 PNG 头无法解析: %v", err)
	}
	if jpg, img := normalizeImageToJPEG(huge); jpg != nil || img != nil {
		t.Fatalf("超限图片未被拒绝")
	}

	// 正常尺寸仍应正常转码。
	var small bytes.Buffer
	if err := png.Encode(&small, solidImage(8, 8, color.RGBA{R: 10, G: 200, B: 30, A: 255})); err != nil {
		t.Fatal(err)
	}
	jpg, img := normalizeImageToJPEG(small.Bytes())
	if len(jpg) == 0 || img == nil {
		t.Fatalf("正常图片被误判为不可解码")
	}
}

// TestTruncateCNCXLabelKeepsUTF8 覆盖 CNCX 标题的 UTF-8 边界截断。
func TestTruncateCNCXLabelKeepsUTF8(t *testing.T) {
	// 中文 3 字节/字：512 字节会劈开第 171 个字，必须回退到 510。
	lbl := truncateCNCXLabel(strings.Repeat("深", 300), 512)
	if len(lbl) != 510 {
		t.Fatalf("截断长度=%d, 期望 510", len(lbl))
	}
	if !utf8.Valid(lbl) {
		t.Fatalf("截断结果不是合法 UTF-8")
	}
	if string(lbl) != strings.Repeat("深", 170) {
		t.Fatalf("截断内容不符")
	}

	// ASCII 正常截到上限。
	if got := truncateCNCXLabel(strings.Repeat("a", 600), 512); len(got) != 512 {
		t.Fatalf("ASCII 截断长度=%d, 期望 512", len(got))
	}
	// 未超限时原样返回。
	if got := truncateCNCXLabel("短标题", 512); string(got) != "短标题" {
		t.Fatalf("未超限标题被改动: %q", got)
	}
}

// TestAnchorOffsetPointsToTagStart 覆盖 id 锚点偏移落在标签起点而非 id 属性处。
func TestAnchorOffsetPointsToTagStart(t *testing.T) {
	book := &epubBook{
		Title:    "T",
		Language: "zh-CN",
		Spine: []epubChapter{{
			Href: "ch1.html",
			HTML: `<html><body><p>前言</p><p class="x" id="sec2">正文</p></body></html>`,
		}},
		NavPoints: []epubNavPoint{{Title: "第二节", Href: "ch1.html", Frag: "sec2"}},
	}
	flat := flattenBookToMOBIHTML(book)
	if len(flat.NCXEntries) != 1 {
		t.Fatalf("NCX 条目数=%d, 期望 1", len(flat.NCXEntries))
	}
	html := string(flat.HTML)
	attrPos := strings.Index(html, `id="sec2"`)
	if attrPos < 0 {
		t.Fatalf("正文中找不到 id 锚点")
	}
	wantStart := strings.LastIndexByte(html[:attrPos], '<')
	if wantStart < 0 {
		t.Fatalf("找不到标签起点")
	}
	if flat.NCXEntries[0].Offset != wantStart {
		t.Fatalf("锚点偏移=%d, 期望标签起点 %d（id 属性位置=%d）",
			flat.NCXEntries[0].Offset, wantStart, attrPos)
	}
	if !strings.HasPrefix(html[flat.NCXEntries[0].Offset:], "<p ") {
		t.Fatalf("锚点偏移未落在标签起点: %q", html[flat.NCXEntries[0].Offset:flat.NCXEntries[0].Offset+8])
	}
}

// ---------- 测试夹具与解析辅助 ----------

type mobiFile struct {
	recs [][]byte
	r0   []byte
}

func parseMOBIFile(t *testing.T, data []byte) *mobiFile {
	t.Helper()
	if len(data) < 256 {
		t.Fatalf("MOBI 文件过小: %d", len(data))
	}
	if string(data[60:64]) != "BOOK" || string(data[64:68]) != "MOBI" {
		t.Fatalf("PalmDB Type/Creator 异常: %q/%q", data[60:64], data[64:68])
	}
	nrecs := int(binary.BigEndian.Uint16(data[76:78]))
	if nrecs < 3 {
		t.Fatalf("记录数过少: %d", nrecs)
	}
	offs := make([]int, nrecs+1)
	for i := 0; i < nrecs; i++ {
		offs[i] = int(binary.BigEndian.Uint32(data[78+i*8:]))
	}
	offs[nrecs] = len(data)
	recs := make([][]byte, nrecs)
	for i := 0; i < nrecs; i++ {
		if offs[i] < 0 || offs[i] > offs[i+1] || offs[i+1] > len(data) {
			t.Fatalf("record[%d] 偏移非法: %d..%d (len=%d)", i, offs[i], offs[i+1], len(data))
		}
		recs[i] = data[offs[i]:offs[i+1]]
	}
	return &mobiFile{recs: recs, r0: recs[0]}
}

// body 用标准解码器还原全部文本记录并拼接成正文 HTML。
func (m *mobiFile) body(t *testing.T, mode int) []byte {
	t.Helper()
	comp := binary.BigEndian.Uint16(m.r0[0:2])
	textRecs := int(binary.BigEndian.Uint16(m.r0[8:10]))
	var out bytes.Buffer
	switch mode {
	case 0:
		if comp != mobiCompNone {
			t.Fatalf("mode=0 压缩码=%d", comp)
		}
		for i := 1; i <= textRecs; i++ {
			out.Write(m.recs[i])
		}
	case 1:
		if comp != mobiCompPalmDOC {
			t.Fatalf("mode=1 压缩码=%d", comp)
		}
		for i := 1; i <= textRecs; i++ {
			dec, err := decompressPalmDOC(m.recs[i])
			if err != nil {
				t.Fatalf("mode=1 解压 rec[%d] 失败: %v", i, err)
			}
			out.Write(dec)
		}
	case 2:
		huffOff := binary.BigEndian.Uint32(m.r0[112:116])
		huffCnt := binary.BigEndian.Uint32(m.r0[116:120])
		if comp != mobiCompHuffDic || huffCnt < 2 {
			t.Fatalf("mode=2 压缩码=%d huffCnt=%d", comp, huffCnt)
		}
		oracle, err := newHuffOracle(m.recs[huffOff], m.recs[huffOff+1:huffOff+huffCnt])
		if err != nil {
			t.Fatalf("mode=2 HUFF 记录非法: %v", err)
		}
		for i := 1; i <= textRecs; i++ {
			dec, err := oracle.unpack(m.recs[i])
			if err != nil {
				t.Fatalf("mode=2 解压 rec[%d] 失败: %v", i, err)
			}
			out.Write(dec)
		}
	}
	return out.Bytes()
}

// exth 解析 Record 0 中的 EXTH 块。
func (m *mobiFile) exth(t *testing.T) map[uint32][]byte {
	t.Helper()
	hdrLen := int(binary.BigEndian.Uint32(m.r0[20:24]))
	start := 16 + hdrLen
	if start+12 > len(m.r0) || string(m.r0[start:start+4]) != "EXTH" {
		t.Fatalf("缺少 EXTH 块: start=%d", start)
	}
	n := int(binary.BigEndian.Uint32(m.r0[start+8 : start+12]))
	pos := start + 12
	out := make(map[uint32][]byte, n)
	for i := 0; i < n; i++ {
		if pos+8 > len(m.r0) {
			t.Fatalf("EXTH 条目越界")
		}
		typ := binary.BigEndian.Uint32(m.r0[pos : pos+4])
		l := int(binary.BigEndian.Uint32(m.r0[pos+4 : pos+8]))
		if l < 8 || pos+l > len(m.r0) {
			t.Fatalf("EXTH 条目长度非法: %d", l)
		}
		out[typ] = m.r0[pos+8 : pos+l]
		pos += l
	}
	return out
}

func exthU32(t *testing.T, exth map[uint32][]byte, typ uint32) uint32 {
	t.Helper()
	v, ok := exth[typ]
	if !ok {
		t.Fatalf("缺少 EXTH %d", typ)
	}
	if len(v) != 4 {
		t.Fatalf("EXTH %d 长度=%d, 期望 4", typ, len(v))
	}
	return binary.BigEndian.Uint32(v)
}

var reRecindex = regexp.MustCompile(`recindex="(\d{5})"`)

func recindexSequence(t *testing.T, html string) []int {
	t.Helper()
	var out []int
	for _, m := range reRecindex.FindAllStringSubmatch(html, -1) {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			t.Fatalf("recindex 解析失败: %q", m[1])
		}
		out = append(out, n)
	}
	return out
}

func decodeJPEGDims(t *testing.T, raw []byte) (int, int) {
	t.Helper()
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("图片记录无法解析: %v", err)
	}
	if format != "jpeg" {
		t.Fatalf("图片记录不是 JPEG: %q", format)
	}
	return cfg.Width, cfg.Height
}

func solidImage(w, h int, c color.RGBA) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// fakePNG 构造一个只有合法 IHDR 的 PNG：DecodeConfig 能读出声明尺寸，
// 但完整解码会尝试按该尺寸分配像素缓冲，用来验证解码前的尺寸校验。
func fakePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	buf.Write([]byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A})
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], uint32(w))
	binary.BigEndian.PutUint32(ihdr[4:8], uint32(h))
	ihdr[8] = 8 // bit depth
	ihdr[9] = 2 // color type: truecolor
	crc := crc32.NewIEEE()
	crc.Write([]byte("IHDR"))
	crc.Write(ihdr)
	var lb [4]byte
	binary.BigEndian.PutUint32(lb[:], 13)
	buf.Write(lb[:])
	buf.WriteString("IHDR")
	buf.Write(ihdr)
	binary.BigEndian.PutUint32(lb[:], crc.Sum32())
	buf.Write(lb[:])
	return buf.Bytes()
}

func writeZipFile(t *testing.T, zw *zip.Writer, name string, body []byte) {
	t.Helper()
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(body); err != nil {
		t.Fatal(err)
	}
}

func writeTestEPUBWithCover(t *testing.T, epubPath string) {
	t.Helper()
	coverPNG := encodePNG(t, solidImage(120, 160, color.RGBA{R: 180, G: 90, B: 60, A: 255}))

	f, err := os.Create(epubPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)

	writeZipFile(t, zw, "mimetype", []byte("application/epub+zip"))
	writeZipFile(t, zw, "META-INF/container.xml", []byte(`<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`))
	writeZipFile(t, zw, "OEBPS/content.opf", []byte(`<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:title>长安旧事</dc:title>
    <dc:creator>沈墨</dc:creator>
    <dc:language>zh-CN</dc:language>
    <dc:identifier id="uid">urn:uuid:test-book-001</dc:identifier>
    <meta name="cover" content="cover-img"/>
  </metadata>
  <manifest>
    <item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>
    <item id="cover-img" href="cover.png" media-type="image/png"/>
    <item id="cover" href="cover.html" media-type="application/xhtml+xml"/>
    <item id="toc" href="book-toc.html" media-type="application/xhtml+xml"/>
    <item id="ch1" href="chapter1.html" media-type="application/xhtml+xml"/>
    <item id="ch2" href="chapter2.html" media-type="application/xhtml+xml"/>
  </manifest>
  <spine toc="ncx">
    <itemref idref="cover"/>
    <itemref idref="toc"/>
    <itemref idref="ch1"/>
    <itemref idref="ch2"/>
  </spine>
  <guide><reference type="toc" title="目录" href="book-toc.html"/></guide>
</package>`))
	writeZipFile(t, zw, "OEBPS/toc.ncx", []byte(`<?xml version="1.0" encoding="utf-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1">
  <navMap>
    <navPoint id="p1" playOrder="1"><navLabel><text>第1章 秋雨入长安</text></navLabel><content src="chapter1.html"/></navPoint>
    <navPoint id="p2" playOrder="2"><navLabel><text>第2章 曲江书肆</text></navLabel><content src="chapter2.html"/></navPoint>
  </navMap>
</ncx>`))
	writeZipFile(t, zw, "OEBPS/cover.png", coverPNG)
	writeZipFile(t, zw, "OEBPS/cover.html", []byte(`<html><body><div><img src="cover.png" alt="cover"/><h1>长安旧事</h1></div></body></html>`))
	writeZipFile(t, zw, "OEBPS/book-toc.html", []byte(`<html><body><h2>目录</h2><a href="chapter1.html">第1章 秋雨入长安</a><br/><a href="chapter2.html">第2章 曲江书肆</a></body></html>`))
	writeZipFile(t, zw, "OEBPS/chapter1.html", []byte(`<html><body><h2>第1章 秋雨入长安</h2>`+strings.Repeat(`<p>　　深秋细雨落了整整一夜，青石板泛着微光。</p>`, 60)+`</body></html>`))
	writeZipFile(t, zw, "OEBPS/chapter2.html", []byte(`<html><body><h2>第2章 曲江书肆</h2>`+strings.Repeat(`<p>　　午后雨势渐歇，云层裂开淡金缝隙。</p>`, 40)+`</body></html>`))

	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// writeTestEPUBWithBodyImages 生成"封面 + 正文两张插图（其一不可解码）"的 EPUB。
func writeTestEPUBWithBodyImages(t *testing.T, epubPath string) {
	t.Helper()
	coverPNG := encodePNG(t, solidImage(400, 600, color.RGBA{R: 30, G: 120, B: 200, A: 255}))
	imgA := encodePNG(t, solidImage(200, 300, color.RGBA{R: 210, G: 60, B: 40, A: 255}))

	f, err := os.Create(epubPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)

	writeZipFile(t, zw, "mimetype", []byte("application/epub+zip"))
	writeZipFile(t, zw, "META-INF/container.xml", []byte(`<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`))
	writeZipFile(t, zw, "OEBPS/content.opf", []byte(`<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:title>插图测试</dc:title>
    <dc:language>zh-CN</dc:language>
    <dc:identifier id="uid">urn:uuid:test-book-002</dc:identifier>
    <meta name="cover" content="cover-img"/>
  </metadata>
  <manifest>
    <item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>
    <item id="cover-img" href="cover.png" media-type="image/png"/>
    <item id="img-a" href="img-a.png" media-type="image/png"/>
    <item id="img-b" href="img-b.png" media-type="image/png"/>
    <item id="cover" href="cover.html" media-type="application/xhtml+xml"/>
    <item id="ch1" href="chapter1.html" media-type="application/xhtml+xml"/>
  </manifest>
  <spine toc="ncx">
    <itemref idref="cover"/>
    <itemref idref="ch1"/>
  </spine>
</package>`))
	writeZipFile(t, zw, "OEBPS/toc.ncx", []byte(`<?xml version="1.0" encoding="utf-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1">
  <navMap>
    <navPoint id="p1" playOrder="1"><navLabel><text>第1章</text></navLabel><content src="chapter1.html"/></navPoint>
  </navMap>
</ncx>`))
	writeZipFile(t, zw, "OEBPS/cover.png", coverPNG)
	writeZipFile(t, zw, "OEBPS/img-a.png", imgA)
	// 不可解码的"图片"：normalizeImageToJPEG 返回空，必须走 1x1 占位保持索引稳定。
	writeZipFile(t, zw, "OEBPS/img-b.png", []byte("this is definitely not a decodable image"))
	writeZipFile(t, zw, "OEBPS/cover.html", []byte(`<html><body><div><img src="cover.png" alt="cover"/></div></body></html>`))
	writeZipFile(t, zw, "OEBPS/chapter1.html", []byte(`<html><body><h2>第1章</h2>`+
		strings.Repeat(`<p>　　正文段落，用于撑出足够多的文本记录。</p>`, 40)+
		`<p><img src="img-a.png"/></p><p><img src="img-b.png"/></p></body></html>`))

	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func verifyMOBIStructure(t *testing.T, data []byte, mode int) {
	t.Helper()
	mf := parseMOBIFile(t, data)
	nrecs := len(mf.recs)
	textLen := binary.BigEndian.Uint32(mf.r0[4:8])
	firstImg := binary.BigEndian.Uint32(mf.r0[108:112])
	indxOff := binary.BigEndian.Uint32(mf.r0[244:248])

	html := mf.body(t, mode)
	if uint32(len(html)) != textLen {
		t.Fatalf("mode=%d 解压正文长度=%d, Header textLen=%d", mode, len(html), textLen)
	}
	htmlStr := string(html)
	for _, want := range []string{"第1章 秋雨入长安", "第2章 曲江书肆", `recindex="00001"`, "filepos=", "<mbp:pagebreak/>"} {
		if !strings.Contains(htmlStr, want) {
			t.Errorf("mode=%d 正文缺少关键内容 %q", mode, want)
		}
	}

	// INDX / JPEG 封面 + 缩略图 / FLIS / FCIS / EOF
	if indxOff == noRecord || string(mf.recs[indxOff][:4]) != "INDX" {
		t.Errorf("mode=%d 缺少有效 INDX 记录: off=%d", mode, indxOff)
	}
	if firstImg == noRecord {
		t.Fatalf("mode=%d 缺少图片记录", mode)
	}
	if w, h := decodeJPEGDims(t, mf.recs[firstImg]); w != 120 || h != 160 {
		t.Errorf("mode=%d 封面尺寸=%dx%d, 期望 120x160", mode, w, h)
	}
	if w, h := decodeJPEGDims(t, mf.recs[firstImg+1]); w != 120 || h != 160 {
		t.Errorf("mode=%d 缩略图尺寸=%dx%d, 期望 120x160", mode, w, h)
	}
	if !bytes.Equal(mf.recs[nrecs-1], []byte{0xE9, 0x8E, 0x0D, 0x0A}) {
		t.Errorf("mode=%d EOF 尾记录异常: %x", mode, mf.recs[nrecs-1])
	}
	if string(mf.recs[nrecs-2][:4]) != "FCIS" || string(mf.recs[nrecs-3][:4]) != "FLIS" {
		t.Errorf("mode=%d 缺少 FLIS/FCIS 尾记录", mode)
	}

	// 封面 EXTH 202 指向缩略图（本夹具只有封面一张图，缩略图 offset=1）
	exth := mf.exth(t)
	if got := exthU32(t, exth, 202); got != 1 {
		t.Errorf("mode=%d EXTH 202=%d, 期望 1", mode, got)
	}
}

func TestPalmDOCRoundTrip_LargeOverHashWindow(t *testing.T) {
	// 构造 >12KB、含大量非重复中文与随机变化偏移的文本，覆盖环形哈希表（4096）覆写与 2047 窗口边界。
	var sb strings.Builder
	for i := 0; i < 320; i++ {
		sb.WriteString(fmt.Sprintf(`<p class="a">第%04d段：长安城外秋风起，青石巷口灯火明灭，编号#%d-%x。</p>`+"\n", i, i*37, i*997))
	}
	raw := []byte(sb.String())
	if len(raw) <= 8192 {
		t.Fatalf("测试数据长度过短: %d", len(raw))
	}
	comp := compressPalmDOC(raw)
	dec, err := decompressPalmDOC(comp)
	if err != nil {
		t.Fatalf("decompressPalmDOC: %v", err)
	}
	if !bytes.Equal(raw, dec) {
		t.Fatalf("解压结果不一致: got=%d want=%d", len(dec), len(raw))
	}
	if len(comp) >= len(raw) {
		t.Errorf("PalmDOC 压缩无收益: comp=%d raw=%d", len(comp), len(raw))
	}
}

func TestHuffDicCapturesParagraphTagAndBigrams(t *testing.T) {
	var buf bytes.Buffer
	for b := 0; b < 256; b++ {
		buf.WriteByte(byte(b))
	}
	buf.WriteString(strings.Repeat(`<p class="a">　　长街细雨落了整夜，说道青石板微光，知道归途未远。</p>`+"\n", 120))
	chunks := splitUTF8Chunks(buf.Bytes(), palmDOCRecordSize)
	enc, err := buildHuffDic(chunks)
	if err != nil {
		t.Fatalf("buildHuffDic: %v", err)
	}
	if _, ok := enc.phraseMap[`<p class="a">`]; !ok {
		t.Errorf("HUFF 词典未收录高频段落标签 <p class=\"a\">")
	}
	hasBigram := false
	for k := range enc.phraseMap {
		if len(k) == 6 && utf8.RuneCountInString(k) == 2 {
			hasBigram = true
			break
		}
	}
	if !hasBigram {
		t.Errorf("HUFF 词典未收录高频中文双字词")
	}
	oracle, err := newHuffOracle(enc.huffRecord, enc.cdicRecords)
	if err != nil {
		t.Fatalf("newHuffOracle: %v", err)
	}
	for i, ch := range chunks {
		dec, err := oracle.unpack(enc.compressChunk(ch))
		if err != nil || !bytes.Equal(ch, dec) {
			t.Fatalf("chunk[%d] 解码校验失败: err=%v", i, err)
		}
	}
}

func TestFlattenBook_FileposInPlaceAccuracy(t *testing.T) {
	book := &epubBook{
		Title:   "链接回填校验",
		TOCHref: "book-toc.html",
		Spine: []epubChapter{
			{Href: "book-toc.html", HTML: `<html><body><a href="chapter1.html">一</a><a href="chapter2.html#s2">二</a></body></html>`},
			{Href: "chapter1.html", HTML: `<html><body><h2>第一章</h2><p>正文一</p></body></html>`},
			{Href: "chapter2.html", HTML: `<html><body><h2>第二章</h2><p id="s2">锚点段</p></body></html>`},
		},
		Images: map[string][]byte{},
	}
	flat := flattenBookToMOBIHTML(book)
	htmlStr := string(flat.HTML)
	if strings.Contains(htmlStr, fileposPlaceholder) {
		t.Fatalf("存在未回填的 filepos 占位符: %s", htmlStr)
	}
	reFP := regexp.MustCompile(`filepos=(\d{10})`)
	matches := reFP.FindAllStringSubmatch(htmlStr, -1)
	if len(matches) < 4 {
		t.Fatalf("期望至少 4 个 filepos（2 guide + 2 toc）, 得到 %d", len(matches))
	}
	// 最后两个 filepos 分别指向 chapter1.html 起点与 chapter2.html#s2 起点
	off1, _ := strconv.Atoi(matches[len(matches)-2][1])
	off2, _ := strconv.Atoi(matches[len(matches)-1][1])
	if !strings.HasPrefix(htmlStr[off1:], "<h2>第一章</h2>") {
		t.Errorf("chapter1 filepos=%d 指向错误: %q", off1, htmlStr[off1:min(len(htmlStr), off1+24)])
	}
	if !strings.HasPrefix(htmlStr[off2:], `<p id="s2">`) {
		t.Errorf("chapter2#s2 filepos=%d 指向错误: %q", off2, htmlStr[off2:min(len(htmlStr), off2+24)])
	}
}

func TestWritePalmDBAtomicRejectsRecordCountOverflow(t *testing.T) {
	recs := make([][]byte, 0x10000)
	err := writePalmDBAtomic(filepath.Join(t.TempDir(), "overflow.mobi"), "Test", recs)
	if err == nil || !strings.Contains(err.Error(), "上限") {
		t.Fatalf("超过 uint16 记录上限应报错, got: %v", err)
	}
}

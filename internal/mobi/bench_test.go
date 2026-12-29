package mobi

import (
	"fmt"
	"strings"
	"testing"
)

func benchmarkMOBIChunks(approxBytes int) [][]byte {
	para := `<p class="a">　　深秋的细雨落了整整一夜，朱雀大街上的青石板泛着温润的微光。他推开木门，檐角滴落的雨珠在石阶上敲出清脆的声响，书案上摊开的旧稿墨迹犹新。</p>` + "\n"
	repeats := approxBytes / len(para)
	if repeats < 1 {
		repeats = 1
	}
	raw := []byte(strings.Repeat(para, repeats))
	return splitUTF8Chunks(raw, palmDOCRecordSize)
}

func BenchmarkCompressPalmDOC_1MB(b *testing.B) {
	chunks := benchmarkMOBIChunks(1 << 20)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		for _, ch := range chunks {
			_ = compressPalmDOC(ch)
		}
	}
}

func BenchmarkHuffDicBuildAndCompress_512KB(b *testing.B) {
	chunks := benchmarkMOBIChunks(512 << 10)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		enc, err := buildHuffDic(chunks)
		if err != nil {
			b.Fatal(err)
		}
		for _, ch := range chunks {
			_ = enc.compressChunk(ch)
		}
	}
}

func BenchmarkFlattenBook_500Chapters(b *testing.B) {
	const numChaps = 500
	var toc strings.Builder
	toc.WriteString("<html><body><h2>目录</h2><dl>")
	spine := make([]epubChapter, 0, numChaps+1)
	nav := make([]epubNavPoint, 0, numChaps)
	for i := 0; i < numChaps; i++ {
		href := fmt.Sprintf("chapter%d.html", i)
		title := fmt.Sprintf("第%d章 基准测试章节", i+1)
		toc.WriteString(fmt.Sprintf(`<dt><a href="%s">%s</a></dt>`, href, title))
		nav = append(nav, epubNavPoint{Title: title, Href: href})
	}
	toc.WriteString("</dl></body></html>")
	spine = append(spine, epubChapter{Href: "book-toc.html", HTML: toc.String()})

	bodyChunk := strings.Repeat(`<p class="a">　　长篇正文测试段落，包含中文与标点符号，用于测量扁平化与回填性能。</p>`, 20)
	for i := 0; i < numChaps; i++ {
		href := fmt.Sprintf("chapter%d.html", i)
		spine = append(spine, epubChapter{
			Href: href,
			HTML: fmt.Sprintf(`<html><body><h2 id="title">第%d章</h2>%s</body></html>`, i+1, bodyChunk),
		})
	}
	book := &epubBook{
		Title:     "基准测试书",
		Language:  "zh-CN",
		TOCHref:   "book-toc.html",
		Spine:     spine,
		NavPoints: nav,
		Images:    map[string][]byte{},
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = flattenBookToMOBIHTML(book)
	}
}

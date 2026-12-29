package mobi

import (
	"bytes"
	"fmt"
	"path"
	"regexp"
	"strings"
)

// flattenedBook 保存扁平化后的 MOBI HTML 字节流、精确目录偏移与有序图片列表。
type flattenedBook struct {
	HTML        []byte
	NCXEntries  []ncxIndexEntry
	Images      [][]byte // 有序图片（若存在封面图，则 Images[0] 为封面图）
	HasCoverImg bool
	TextOffset  int // guide text 偏移（阅读起始位置）
}

type ncxIndexEntry struct {
	Offset int
	Length int
	Label  string
	Depth  int
}

const fileposPlaceholder = "filepos=0000000000" // 固定 18 字节，便于原地回填

var (
	reImgTag      = regexp.MustCompile(`(?is)<img\b[^>]*>`)
	reSrcAttr     = regexp.MustCompile(`(?is)\bsrc\s*=\s*["']([^"']+)["']`)
	reAnchorHref  = regexp.MustCompile(`(?is)<a\b([^>]*?)\bhref\s*=\s*["']([^"']+)["']([^>]*)>`)
	reScriptStyle = regexp.MustCompile(`(?is)<(script|style)\b[^>]*>.*?</(script|style)>`)
	reHTMLComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	reIDAttr      = regexp.MustCompile(`(?is)\bid\s*=\s*["']([^"']+)["']`)
)

// flattenBookToMOBIHTML 将 EPUB 的多章 XHTML 合并为标准 MOBI6 HTML，并完成 10 位 filepos 原地回填。
func flattenBookToMOBIHTML(book *epubBook) *flattenedBook {
	// 1. 确定图片资源顺序：封面图固定在索引 0（对应 recindex="00001"）
	imgIndex := make(map[string]int) // href -> 1-based recindex
	var orderedImages [][]byte
	hasCover := false

	if book.CoverHref != "" {
		if raw, ok := book.Images[book.CoverHref]; ok && len(raw) > 0 {
			orderedImages = append(orderedImages, raw)
			imgIndex[book.CoverHref] = 1
			hasCover = true
		}
	}

	registerImage := func(chapterHref, rawSrc string) int {
		if strings.HasPrefix(strings.ToLower(rawSrc), "http://") ||
			strings.HasPrefix(strings.ToLower(rawSrc), "https://") ||
			strings.HasPrefix(strings.ToLower(rawSrc), "data:") {
			return 0
		}
		h, _ := splitHref(rawSrc)
		dir := path.Dir(chapterHref)
		resolved := path.Clean(h)
		if dir != "." && dir != "" {
			resolved = path.Clean(path.Join(dir, h))
		}
		if idx, ok := imgIndex[resolved]; ok {
			return idx
		}
		raw, ok := book.Images[resolved]
		if !ok || len(raw) == 0 {
			return 0
		}
		orderedImages = append(orderedImages, raw)
		idx := len(orderedImages)
		imgIndex[resolved] = idx
		return idx
	}

	// 2. 第一遍拼装：写入严格 18 字节的占位符并记录精确字节偏移，
	// 拼装完成后直接按偏移原地覆写，避免 strings.NewReplacer 扫描整本 HTML。
	type pendingLink struct {
		offset     int
		targetHref string
	}
	var links []pendingLink

	// 预先决定 guide 中 toc / text 目标
	tocTarget := book.TOCHref
	if tocTarget == "" {
		for _, ch := range book.Spine {
			if strings.Contains(strings.ToLower(ch.Href), "toc") {
				tocTarget = ch.Href
				break
			}
		}
	}
	textTarget := ""
	for _, ch := range book.Spine {
		low := strings.ToLower(ch.Href)
		if strings.Contains(low, "cover") || low == strings.ToLower(tocTarget) {
			continue
		}
		textTarget = ch.Href
		break
	}
	if textTarget == "" && len(book.Spine) > 0 {
		textTarget = book.Spine[0].Href
	}

	estSize := 256
	for _, ch := range book.Spine {
		estSize += len(ch.HTML)
	}
	var buf bytes.Buffer
	buf.Grow(estSize)

	buf.WriteString("<html><head><guide>")
	if tocTarget != "" {
		buf.WriteString(`<reference title="Table Of Contents" type="toc" `)
		links = append(links, pendingLink{offset: buf.Len(), targetHref: tocTarget})
		buf.WriteString(fileposPlaceholder)
		buf.WriteString(` />`)
	}
	buf.WriteString(`<reference title="Beginning" type="text" `)
	links = append(links, pendingLink{offset: buf.Len(), targetHref: textTarget})
	buf.WriteString(fileposPlaceholder)
	buf.WriteString(` /></guide></head><body>`)

	chapterOffsets := make(map[string]int, len(book.Spine))
	chapterEnds := make(map[string]int, len(book.Spine))
	anchorOffsets := make(map[string]int)

	for i, ch := range book.Spine {
		if i > 0 {
			buf.WriteString("<mbp:pagebreak/>")
		}
		startOff := buf.Len()
		chapterOffsets[ch.Href] = startOff

		body := extractBodyHTML(ch.HTML)
		if strings.Contains(body, "<script") || strings.Contains(body, "<style") ||
			strings.Contains(body, "<SCRIPT") || strings.Contains(body, "<STYLE") {
			body = reScriptStyle.ReplaceAllString(body, "")
		}
		if strings.Contains(body, "<!--") {
			body = reHTMLComment.ReplaceAllString(body, "")
		}

		// 替换图片标签为 MOBI recindex
		if strings.Contains(body, "<img") || strings.Contains(body, "<IMG") {
			body = reImgTag.ReplaceAllStringFunc(body, func(tag string) string {
				m := reSrcAttr.FindStringSubmatch(tag)
				if len(m) < 2 {
					return ""
				}
				recIdx := registerImage(ch.Href, m[1])
				if recIdx <= 0 {
					return ""
				}
				return fmt.Sprintf(`<img recindex="%05d" align="baseline"/>`, recIdx)
			})
		}

		// 替换内部链接 href 为固定 18 字节占位符，单遍遍历并精确记录偏移
		if strings.Contains(body, "<a") || strings.Contains(body, "<A") {
			if matches := reAnchorHref.FindAllStringSubmatchIndex(body, -1); len(matches) > 0 {
				chDir := path.Dir(ch.Href)
				var rewritten bytes.Buffer
				rewritten.Grow(len(body) + len(matches)*16)
				last := 0
				for _, m := range matches {
					rewritten.WriteString(body[last:m[0]])
					href := strings.TrimSpace(body[m[4]:m[5]])
					low := strings.ToLower(href)
					if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "mailto:") {
						rewritten.WriteString(body[m[0]:m[1]])
					} else {
						target := resolveInternalHref(chDir, ch.Href, href)
						rewritten.WriteString("<a")
						rewritten.WriteString(body[m[2]:m[3]])
						rewritten.WriteByte(' ')
						links = append(links, pendingLink{
							offset:     startOff + rewritten.Len(),
							targetHref: target,
						})
						rewritten.WriteString(fileposPlaceholder)
						rewritten.WriteString(body[m[6]:m[7]])
						rewritten.WriteByte('>')
					}
					last = m[1]
				}
				rewritten.WriteString(body[last:])
				body = rewritten.String()
			}
		}

		// 记录本章节内所有带 id="..." 元素的精确字节偏移（用于 href="#frag" 跳转）
		if strings.Contains(body, "id=") || strings.Contains(body, "ID=") {
			for _, loc := range reIDAttr.FindAllStringSubmatchIndex(body, -1) {
				if len(loc) >= 4 {
					idVal := body[loc[2]:loc[3]]
					if idVal != "" {
						// loc[0] 是 id 属性在标签内的位置，向前回退到 '<' 才能命中元素起点。
						tagStart := strings.LastIndexByte(body[:loc[0]], '<')
						if tagStart < 0 {
							continue
						}
						anchorOffsets[ch.Href+"#"+idVal] = startOff + tagStart
					}
				}
			}
		}

		buf.WriteString(body)
		chapterEnds[ch.Href] = buf.Len()
	}

	buf.WriteString("</body></html>")
	rawHTML := buf.Bytes()

	// 3. 原地 O(links) 回填：把每个记录偏移处的 18 字节占位符覆写为精确 filepos
	resolveOffset := func(target string) int {
		if off, ok := anchorOffsets[target]; ok {
			return off
		}
		h, _ := splitHref(target)
		if off, ok := chapterOffsets[path.Clean(h)]; ok {
			return off
		}
		return chapterOffsets[textTarget]
	}

	var fp [len(fileposPlaceholder)]byte
	copy(fp[:8], "filepos=")
	for _, lk := range links {
		if lk.offset < 0 || lk.offset+len(fp) > len(rawHTML) {
			continue
		}
		format10Digits(fp[8:], resolveOffset(lk.targetHref))
		copy(rawHTML[lk.offset:lk.offset+len(fp)], fp[:])
	}

	// 4. 构建 NCX 索引条目（优先使用 toc.ncx，缺省时按 spine 生成）
	var ncxEntries []ncxIndexEntry
	if len(book.NavPoints) > 0 {
		ncxEntries = make([]ncxIndexEntry, 0, len(book.NavPoints))
		for i, np := range book.NavPoints {
			key := np.Href
			if np.Frag != "" {
				key += "#" + np.Frag
			}
			off := resolveOffset(key)
			length := 1
			if endOff, ok := chapterEnds[np.Href]; ok && endOff > off {
				length = endOff - off
			} else if i+1 < len(book.NavPoints) {
				nextKey := book.NavPoints[i+1].Href
				if book.NavPoints[i+1].Frag != "" {
					nextKey += "#" + book.NavPoints[i+1].Frag
				}
				if nextOff := resolveOffset(nextKey); nextOff > off {
					length = nextOff - off
				}
			}
			ncxEntries = append(ncxEntries, ncxIndexEntry{
				Offset: off,
				Length: length,
				Label:  np.Title,
				Depth:  np.Depth,
			})
		}
	} else {
		ncxEntries = make([]ncxIndexEntry, 0, len(book.Spine))
		for idx, ch := range book.Spine {
			off := chapterOffsets[ch.Href]
			endOff := chapterEnds[ch.Href]
			length := endOff - off
			if length <= 0 {
				length = 1
			}
			ncxEntries = append(ncxEntries, ncxIndexEntry{
				Offset: off,
				Length: length,
				Label:  fmt.Sprintf("Chapter %d", idx+1),
				Depth:  0,
			})
		}
	}

	return &flattenedBook{
		HTML:        rawHTML,
		NCXEntries:  ncxEntries,
		Images:      orderedImages,
		HasCoverImg: hasCover,
		TextOffset:  resolveOffset(textTarget),
	}
}

// format10Digits 将非负整数 v 零分配格式化为 10 位十进制 ASCII 写入 dst（要求 len(dst)==10）。
func format10Digits(dst []byte, v int) {
	if v < 0 {
		v = 0
	}
	for i := 9; i >= 0; i-- {
		dst[i] = byte('0' + v%10)
		v /= 10
	}
}

// extractBodyHTML 用纯字节扫描定位 <body>...</body> 内容，避免正则 (?s).*? 逐字节扫整章正文。
func extractBodyHTML(xhtml string) string {
	// 快速路径：绝大多数 XHTML（含 EasyPub 输出）都是小写 <body> / </body>。
	openStart := findTagCI(xhtml, "<body")
	if openStart < 0 {
		return strings.TrimSpace(xhtml)
	}
	openEnd := strings.IndexByte(xhtml[openStart+5:], '>')
	if openEnd < 0 {
		return strings.TrimSpace(xhtml)
	}
	contentStart := openStart + 5 + openEnd + 1
	closeStart := findClosingBodyCI(xhtml, contentStart)
	if closeStart < 0 {
		return strings.TrimSpace(xhtml)
	}
	return strings.TrimSpace(xhtml[contentStart:closeStart])
}

func findTagCI(s, lowerPrefix string) int {
	n := len(lowerPrefix)
	for i := 0; i+n < len(s); i++ {
		if s[i] != '<' {
			continue
		}
		if matchASCIIFold(s[i:i+n], lowerPrefix) {
			next := s[i+n]
			if next == '>' || next == ' ' || next == '\t' || next == '\n' || next == '\r' || next == '/' {
				return i
			}
		}
	}
	return -1
}

func findClosingBodyCI(s string, from int) int {
	const closeTag = "</body>"
	n := len(closeTag)
	// 从尾部反向扫描：</body> 通常紧贴文件末尾，几字节即可命中。
	for i := len(s) - n; i >= from; i-- {
		if s[i] == '<' && s[i+1] == '/' && matchASCIIFold(s[i:i+n], closeTag) {
			return i
		}
	}
	return -1
}

func matchASCIIFold(s, lower string) bool {
	if len(s) != len(lower) {
		return false
	}
	for i := 0; i < len(lower); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lower[i] {
			return false
		}
	}
	return true
}

func resolveInternalHref(chDir, currentHref, rawHref string) string {
	h, frag := splitHref(rawHref)
	var clean string
	if h == "" {
		clean = currentHref
	} else if chDir != "." && chDir != "" {
		clean = path.Clean(path.Join(chDir, h))
	} else {
		clean = path.Clean(h)
	}
	if frag != "" {
		return clean + "#" + frag
	}
	return clean
}

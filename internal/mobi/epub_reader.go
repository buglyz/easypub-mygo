package mobi

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"strings"
)

// epubBook 保存从 EPUB 解析出的元信息、阅读顺序章节、目录项与图片资源。
type epubBook struct {
	Title       string
	Author      string
	Language    string
	Publisher   string
	Date        string
	Description string
	Identifier  string
	CoverHref   string // 相对于 OPF 目录的规范路径
	TOCHref     string // HTML 目录页（若有）
	Spine       []epubChapter
	NavPoints   []epubNavPoint
	Images      map[string][]byte // 规范化后的相对 OPF 路径 -> 原始字节
}

type epubChapter struct {
	Href string // 相对 OPF 目录的规范化路径
	HTML string
}

const (
	// maxTextEntryBytes 单条 XML/XHTML 条目的解压上限（64MB），防畸形外部 EPUB 的 zip bomb。
	maxTextEntryBytes = 64 << 20

	// maxImageEntryBytes 单张图片的解压后读取上限。
	// zip 头里声明的 UncompressedSize64 不可信（zip bomb 可以声明 100GB），
	// 必须靠 io.LimitReader 兜住，否则一张高压缩比图片就能打爆内存。
	maxImageEntryBytes = 32 << 20

	// maxNavDepth 是 NCX navPoint 的最大嵌套深度。
	// flattenNavPoints 每层递归一次，深层嵌套会直接触发 fatal error: stack overflow（recover 接不住）。
	maxNavDepth = 32

	// maxNavPoints 是 NCX 目录项的总数上限，避免超大 NCX 撑爆内存与后续 INDX 构建。
	maxNavPoints = 200000
)

type epubNavPoint struct {
	Title string
	Href  string // 去除 fragment 后的规范化相对路径
	Frag  string // #fragment
	Depth int
}

type containerXML struct {
	Rootfiles []struct {
		FullPath string `xml:"full-path,attr"`
	} `xml:"rootfiles>rootfile"`
}

type opfPackage struct {
	Metadata struct {
		Titles      []string `xml:"title"`
		Creators    []string `xml:"creator"`
		Languages   []string `xml:"language"`
		Publishers  []string `xml:"publisher"`
		Dates       []string `xml:"date"`
		Description []string `xml:"description"`
		Identifiers []string `xml:"identifier"`
		Metas       []struct {
			Name    string `xml:"name,attr"`
			Content string `xml:"content,attr"`
		} `xml:"meta"`
	} `xml:"metadata"`
	Manifest struct {
		Items []struct {
			ID         string `xml:"id,attr"`
			Href       string `xml:"href,attr"`
			MediaType  string `xml:"media-type,attr"`
			Properties string `xml:"properties,attr"`
		} `xml:"item"`
	} `xml:"manifest"`
	Spine struct {
		TOC      string `xml:"toc,attr"`
		Itemrefs []struct {
			IDRef string `xml:"idref,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
	Guide struct {
		References []struct {
			Type  string `xml:"type,attr"`
			Title string `xml:"title,attr"`
			Href  string `xml:"href,attr"`
		} `xml:"reference"`
	} `xml:"guide"`
}

type ncxDoc struct {
	NavMap struct {
		Points []ncxNavPoint `xml:"navPoint"`
	} `xml:"navMap"`
}

type ncxNavPoint struct {
	Label struct {
		Text string `xml:"text"`
	} `xml:"navLabel"`
	Content struct {
		Src string `xml:"src,attr"`
	} `xml:"content"`
	Children []ncxNavPoint `xml:"navPoint"`
}

// readEPUB 读取本地 EPUB 文件并解析出构建 MOBI 所需的全部内容。
func readEPUB(epubPath string) (*epubBook, error) {
	zr, err := zip.OpenReader(epubPath)
	if err != nil {
		return nil, fmt.Errorf("打开 EPUB 失败: %w", err)
	}
	defer zr.Close()

	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[path.Clean(strings.ReplaceAll(f.Name, "\\", "/"))] = f
	}

	readEntry := func(p string) ([]byte, error) {
		return readZipEntry(files, p, maxTextEntryBytes)
	}
	readImageEntry := func(p string) ([]byte, error) {
		return readZipEntry(files, p, maxImageEntryBytes)
	}

	// 1. 定位 OPF 路径
	opfPath := ""
	if cb, err := readEntry("META-INF/container.xml"); err == nil {
		var c containerXML
		if xml.Unmarshal(stripUTF8BOM(cb), &c) == nil && len(c.Rootfiles) > 0 {
			opfPath = path.Clean(c.Rootfiles[0].FullPath)
		}
	}
	if opfPath == "" {
		for name := range files {
			if strings.HasSuffix(strings.ToLower(name), ".opf") {
				opfPath = name
				break
			}
		}
	}
	if opfPath == "" {
		return nil, fmt.Errorf("EPUB 中未找到 OPF 文件")
	}

	opfRaw, err := readEntry(opfPath)
	if err != nil {
		return nil, fmt.Errorf("读取 OPF 失败: %w", err)
	}
	var pkg opfPackage
	if err := xml.Unmarshal(stripUTF8BOM(opfRaw), &pkg); err != nil {
		return nil, fmt.Errorf("解析 OPF 失败: %w", err)
	}

	opfDir := path.Dir(opfPath)
	resolveZipPath := func(href string) string {
		if opfDir == "." || opfDir == "" {
			return path.Clean(href)
		}
		return path.Clean(path.Join(opfDir, href))
	}

	book := &epubBook{
		Title:       firstNonEmpty(pkg.Metadata.Titles),
		Author:      firstNonEmpty(pkg.Metadata.Creators),
		Language:    firstNonEmpty(pkg.Metadata.Languages),
		Publisher:   firstNonEmpty(pkg.Metadata.Publishers),
		Date:        firstNonEmpty(pkg.Metadata.Dates),
		Description: firstNonEmpty(pkg.Metadata.Description),
		Identifier:  firstNonEmpty(pkg.Metadata.Identifiers),
		Images:      make(map[string][]byte),
	}
	if book.Title == "" {
		book.Title = "Untitled"
	}
	if book.Language == "" {
		book.Language = "zh-CN"
	}

	// 2. 收集 manifest（识别图片、封面与 NCX）
	type manifestEntry struct {
		href      string
		mediaType string
	}
	manifest := make(map[string]manifestEntry, len(pkg.Manifest.Items))
	coverID := ""
	for _, m := range pkg.Metadata.Metas {
		if strings.EqualFold(strings.TrimSpace(m.Name), "cover") && strings.TrimSpace(m.Content) != "" {
			coverID = strings.TrimSpace(m.Content)
			break
		}
	}

	ncxHref := ""
	for _, it := range pkg.Manifest.Items {
		cleanHref := path.Clean(strings.ReplaceAll(it.Href, "\\", "/"))
		manifest[it.ID] = manifestEntry{href: cleanHref, mediaType: strings.ToLower(it.MediaType)}

		if strings.Contains(it.Properties, "cover-image") || (coverID != "" && it.ID == coverID) {
			if strings.HasPrefix(strings.ToLower(it.MediaType), "image/") {
				book.CoverHref = cleanHref
			}
		}
		if strings.HasPrefix(strings.ToLower(it.MediaType), "image/") {
			// 图片读取失败继续容忍：缺图只影响观感，不该让整本书转换失败；
			// 缺失的图片不会进入 flat.Images，对应的 <img> 在扁平化阶段会被丢弃。
			if raw, rerr := readImageEntry(resolveZipPath(cleanHref)); rerr == nil && len(raw) > 0 {
				book.Images[cleanHref] = raw
			}
		}
		if it.MediaType == "application/x-dtbncx+xml" || (pkg.Spine.TOC != "" && it.ID == pkg.Spine.TOC) {
			ncxHref = cleanHref
		}
	}

	// 3. 解析 guide 定位 HTML 目录页
	for _, ref := range pkg.Guide.References {
		if strings.EqualFold(ref.Type, "toc") && ref.Href != "" {
			h, _ := splitHref(ref.Href)
			book.TOCHref = path.Clean(h)
			break
		}
	}

	// 4. 按 spine 顺序读取所有 XHTML 章节
	var failedChapters []string
	for _, ref := range pkg.Spine.Itemrefs {
		me, ok := manifest[ref.IDRef]
		if !ok {
			continue
		}
		raw, rerr := readEntry(resolveZipPath(me.href))
		if rerr != nil {
			// 章节读取失败不能静默跳过：丢 1 章和丢 20 章的表现完全一样，
			// 残缺产物会被当作转换成功交付，因此先收集，读完统一报错。
			failedChapters = append(failedChapters, fmt.Sprintf("%s(%v)", me.href, rerr))
			continue
		}
		book.Spine = append(book.Spine, epubChapter{
			Href: me.href,
			HTML: string(stripUTF8BOM(raw)),
		})
	}
	if len(failedChapters) > 0 {
		return nil, fmt.Errorf("EPUB 有 %d 个 spine 章节读取失败（首个: %s）", len(failedChapters), failedChapters[0])
	}
	if len(book.Spine) == 0 {
		return nil, fmt.Errorf("EPUB spine 中没有可用的章节内容")
	}

	// 5. 解析 NCX 目录（若有）
	if ncxHref != "" {
		if raw, rerr := readEntry(resolveZipPath(ncxHref)); rerr == nil {
			var doc ncxDoc
			if xml.Unmarshal(stripUTF8BOM(raw), &doc) == nil {
				ncxDir := path.Dir(ncxHref)
				flattenNavPoints(&book.NavPoints, doc.NavMap.Points, ncxDir, 0)
			}
		}
	}

	return book, nil
}

func flattenNavPoints(dst *[]epubNavPoint, points []ncxNavPoint, ncxDir string, depth int) {
	// 深度与总量双上限：畸形/恶意 NCX 的深层嵌套会让递归打爆 goroutine 栈，
	// 而 stack overflow 属于 fatal error，recover 接不住，只能从源头限深。
	if depth > maxNavDepth {
		return
	}
	for _, np := range points {
		if len(*dst) >= maxNavPoints {
			return
		}
		title := strings.TrimSpace(np.Label.Text)
		src := strings.TrimSpace(np.Content.Src)
		if title != "" && src != "" {
			h, frag := splitHref(src)
			if ncxDir != "." && ncxDir != "" {
				h = path.Join(ncxDir, h)
			}
			*dst = append(*dst, epubNavPoint{
				Title: title,
				Href:  path.Clean(h),
				Frag:  frag,
				Depth: depth,
			})
		}
		if len(np.Children) > 0 {
			flattenNavPoints(dst, np.Children, ncxDir, depth+1)
		}
	}
}

func splitHref(src string) (string, string) {
	src = strings.ReplaceAll(src, "\\", "/")
	if idx := strings.IndexByte(src, '#'); idx >= 0 {
		return src[:idx], src[idx+1:]
	}
	return src, ""
}

func firstNonEmpty(list []string) string {
	for _, s := range list {
		if t := strings.TrimSpace(s); t != "" {
			return t
		}
	}
	return ""
}

func stripUTF8BOM(b []byte) []byte {
	return bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
}

// readZipEntry 按规范化路径读取一条 zip 条目。
// limit > 0 时限制解压后字节数（多读 1 字节用于判定是否超限）：zip 条目声明的大小
// 由压缩包自己给出、完全不可信，高压缩比条目只有读取上限能真正约束内存占用。
func readZipEntry(files map[string]*zip.File, p string, limit int64) ([]byte, error) {
	p = path.Clean(strings.ReplaceAll(p, "\\", "/"))
	f, ok := files[p]
	if !ok {
		return nil, fmt.Errorf("EPUB 内缺少文件: %s", p)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	if limit <= 0 {
		return io.ReadAll(rc)
	}
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("EPUB 内文件解压后超过 %d 字节上限: %s", limit, p)
	}
	return data, nil
}

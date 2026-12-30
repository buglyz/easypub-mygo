package desktop

import (
	"bytes"
	"fmt"
	"html"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/buglyz/easypub-mygo/internal/converter"
	"github.com/buglyz/easypub-mygo/internal/epub"
	"github.com/buglyz/easypub-mygo/internal/txt"
	"github.com/buglyz/easypub-mygo/internal/util"
	_ "golang.org/x/image/webp"
)

// Service 提供无 UI 依赖的桌面核心服务（文件加载、章节识别、预览、配置与转换）。
type Service struct {
	version string
	workDir string

	mu          sync.RWMutex
	currentPath string
	currentEnc  string
	currentText string
	lines       []string
}

// NewService 创建桌面服务实例。
func NewService(version, workDir string) *Service {
	if workDir == "" {
		workDir = ResolveWorkDir()
	}
	return &Service{
		version: version,
		workDir: workDir,
	}
}

// Version 返回版本号。
func (s *Service) Version() string { return s.version }

// LoadCoverPreview 读取并校验封面图片，并尽量解码为 image.Image 供 Native UI 渲染。
func (s *Service) LoadCoverPreview(path string) (*CoverInfo, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取封面图片失败: %w", err)
	}
	if len(data) > 20<<20 {
		return nil, fmt.Errorf("封面图片超过 20 MB 限制")
	}
	if _, _, ok := epub.DetectImageType(data); !ok {
		return nil, fmt.Errorf("不支持的图片格式（仅支持 JPG/PNG/GIF/WebP）")
	}
	img, _, _ := image.Decode(bytes.NewReader(data))
	return &CoverInfo{
		Path:  path,
		Name:  filepath.Base(path),
		Image: img,
		Raw:   data,
	}, nil
}

// LoadTxtFile 读取本地 TXT 文件（自动探测编码），缓存解码后的行数据并返回书籍摘要。
func (s *Service) LoadTxtFile(path string) (*LoadedBook, error) {
	return s.LoadTxtFileWithEncoding(path, "")
}

// ReloadEncoding 按指定编码（空字符串或 "auto" 表示重新自动探测）重读当前已打开的 TXT 文件。
func (s *Service) ReloadEncoding(forcedEncoding string) (*LoadedBook, error) {
	s.mu.RLock()
	path := s.currentPath
	s.mu.RUnlock()
	if path == "" {
		return nil, fmt.Errorf("请先导入 TXT 文件")
	}
	return s.LoadTxtFileWithEncoding(path, forcedEncoding)
}

// LoadTxtFileWithEncoding 读取本地 TXT 文件；forcedEncoding 非空时按指定编码严格解码。
func (s *Service) LoadTxtFileWithEncoding(path, forcedEncoding string) (*LoadedBook, error) {
	if path == "" {
		return nil, fmt.Errorf("文件路径为空")
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("无法访问文件: %w", err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("请选择 TXT 文件而非目录")
	}

	data, rerr := os.ReadFile(path)
	if rerr != nil {
		return nil, fmt.Errorf("读取文件失败: %w", rerr)
	}
	var (
		text  string
		enc   string
		lossy bool
		derr  error
	)
	forced := strings.TrimSpace(forcedEncoding)
	if forced != "" && !strings.EqualFold(forced, "auto") {
		text, derr = util.DecodeAs(data, forced)
		if derr != nil {
			return nil, fmt.Errorf("按 %s 解码失败: %w", forced, derr)
		}
		enc = forced
	} else {
		// 用容错解码：个别坏字节不应该让整本书打不开，解码有损时通过 LossyDecode 提示用户。
		text, enc, lossy, derr = util.DetectAndDecodeTolerant(data)
		if derr != nil {
			return nil, fmt.Errorf("识别编码失败: %w", derr)
		}
	}
	norm := util.NormalizeEOL(text)
	lines := strings.Split(norm, "\n")

	totalChars := 0
	for _, l := range lines {
		trimmed := strings.TrimSpace(l)
		if trimmed == "" {
			continue
		}
		totalChars += utf8.RuneCountInString(strings.TrimLeft(trimmed, "\u3000 "))
	}

	s.mu.Lock()
	s.currentPath = path
	s.currentEnc = enc
	s.currentText = norm
	s.lines = lines
	s.mu.Unlock()

	return &LoadedBook{
		Path:          path,
		FileName:      filepath.Base(path),
		SizeBytes:     info.Size(),
		Encoding:      enc,
		TotalLines:    len(lines),
		TotalChars:    totalChars,
		InferredTitle: converter.InferTitle(norm, path),
		LossyDecode:   lossy,
	}, nil
}

// DetectChapters 使用当前缓存的 TXT 与分章配置识别章节列表。
func (s *Service) DetectChapters(cfg SplitConfig) ([]ChapterItem, error) {
	s.mu.RLock()
	text := s.currentText
	totalLines := len(s.lines)
	s.mu.RUnlock()

	if text == "" {
		return nil, fmt.Errorf("请先导入 TXT 文件")
	}

	opt := splitConfigToTxtOptions(cfg)
	chapters, err := txt.Parse(text, opt)
	if err != nil {
		return nil, err
	}

	items := make([]ChapterItem, 0, len(chapters))
	for i, c := range chapters {
		start := c.StartLine
		if start < 1 {
			start = 1
		}
		end := start + c.LineCount - 1
		if end < start {
			end = start
		}
		if end > totalLines {
			end = totalLines
		}
		items = append(items, ChapterItem{
			ID:        i + 1,
			Title:     c.Title,
			StartLine: start,
			EndLine:   end,
			LineCount: end - start + 1,
			CharCount: c.CharCount,
			State:     "normal",
		})
	}
	return items, nil
}

// GetChapterPreview 返回指定行区间的排版段落与原始文本预览。
func (s *Service) GetChapterPreview(item ChapterItem, cfg SplitConfig) (*ChapterPreview, error) {
	s.mu.RLock()
	lines := s.lines
	s.mu.RUnlock()

	if len(lines) == 0 {
		return nil, fmt.Errorf("尚未加载文本")
	}
	startIdx, endIdx := clampLineRange(item.StartLine, item.EndLine, len(lines))

	opt := splitConfigToTxtOptions(cfg)
	escapedBody, charCount := txt.AssembleBody(lines, bodyStartFor(item, lines, cfg), endIdx, opt)

	const maxPreviewParas = 300
	truncated := false
	if len(escapedBody) > maxPreviewParas {
		escapedBody = escapedBody[:maxPreviewParas]
		truncated = true
	}
	paragraphs := make([]string, len(escapedBody))
	for i, p := range escapedBody {
		paragraphs[i] = html.UnescapeString(p)
	}

	const maxRawLines = 300
	rawEnd := endIdx
	if rawEnd-startIdx > maxRawLines {
		rawEnd = startIdx + maxRawLines
		truncated = true
	}
	rawLines := make([]string, 0, rawEnd-startIdx)
	for i := startIdx; i < rawEnd; i++ {
		rawLines = append(rawLines, lines[i])
	}

	return &ChapterPreview{
		Title:      item.Title,
		StartLine:  startIdx + 1,
		EndLine:    endIdx,
		CharCount:  charCount,
		Paragraphs: paragraphs,
		RawLines:   rawLines,
		Truncated:  truncated,
	}, nil
}

// InsertChapterAtLine 在指定 1-based 行号处手动插入新章节，并自动重算相邻章节的行区间与字数。
func (s *Service) InsertChapterAtLine(existing []ChapterItem, lineNo int, title string, cfg SplitConfig) ([]ChapterItem, error) {
	s.mu.RLock()
	lines := s.lines
	s.mu.RUnlock()

	if len(lines) == 0 {
		return nil, fmt.Errorf("请先导入 TXT 文件")
	}
	if lineNo < 1 || lineNo > len(lines) {
		return nil, fmt.Errorf("行号越界，允许范围 1 ~ %d", len(lines))
	}
	t := strings.TrimSpace(title)
	if t == "" {
		t = strings.TrimSpace(lines[lineNo-1])
	}
	if t == "" {
		t = fmt.Sprintf("自定义章节(第%d行)", lineNo)
	}

	nextID := 1
	for _, it := range existing {
		if it.StartLine == lineNo {
			return nil, fmt.Errorf("第 %d 行已存在章节起点", lineNo)
		}
		if it.ID >= nextID {
			nextID = it.ID + 1
		}
	}

	updated := make([]ChapterItem, len(existing)+1)
	copy(updated, existing)
	updated[len(existing)] = ChapterItem{
		ID:        nextID,
		Title:     t,
		StartLine: lineNo,
		State:     "normal",
		Custom:    true,
	}
	sort.Slice(updated, func(i, j int) bool {
		return updated[i].StartLine < updated[j].StartLine
	})

	opt := splitConfigToTxtOptions(cfg)
	for i := range updated {
		endLine := len(lines)
		if i+1 < len(updated) {
			endLine = updated[i+1].StartLine - 1
		}
		if endLine < updated[i].StartLine {
			endLine = updated[i].StartLine
		}
		updated[i].EndLine = endLine
		updated[i].LineCount = endLine - updated[i].StartLine + 1
		_, updated[i].CharCount = txt.AssembleBody(lines, bodyStartFor(updated[i], lines, cfg), endLine, opt)
	}
	return updated, nil
}

func splitConfigToTxtOptions(cfg SplitConfig) txt.Options {
	opt := txt.Options{
		RemoveBlankLine:   cfg.RemoveBlankLine,
		AddSpace:          cfg.AddSpace,
		AddSpaceCount:     cfg.AddSpaceCount,
		ForceEmptyChapter: cfg.ForceEmptyChapter,
		AdditionalReg:     filterNonEmpty(cfg.AdditionalReg),
	}
	if opt.AddSpace && opt.AddSpaceCount <= 0 {
		opt.AddSpaceCount = 1
	}
	switch cfg.Mode {
	case "count":
		opt.SplitMode = 1
		opt.SplitCount = cfg.SplitCount
		if opt.SplitCount < 100 {
			opt.SplitCount = 10000
		}
	case "whole":
		opt.SplitMode = 2
	case "full":
		opt.SplitMode = 0
		opt.FullReg = strings.TrimSpace(cfg.FullReg)
		opt.AutoMark = opt.FullReg == ""
	case "simple":
		opt.SplitMode = 0
		opt.SimpleRegP1 = strings.TrimSpace(cfg.SimpleRegP1)
		opt.SimpleRegP2 = cfg.SimpleRegP2
		opt.SimpleRegP3 = strings.TrimSpace(cfg.SimpleRegP3)
		opt.SimpleRegExt = strings.TrimSpace(cfg.SimpleRegExt)
		opt.SimpleRegLeadingSpace = cfg.SimpleRegLeadingSpace
		opt.AutoMark = opt.SimpleRegP1 == ""
	default:
		opt.SplitMode = 0
		opt.AutoMark = true
	}
	return opt
}

func clampLineRange(startLine, endLine, total int) (int, int) {
	s := startLine - 1
	if s < 0 {
		s = 0
	}
	if s >= total {
		s = total - 1
	}
	e := endLine
	if e <= s {
		e = s + 1
	}
	if e > total {
		e = total
	}
	return s, e
}

// bodyStartFor 统一计算章节正文的起始索引（0-based，作为 txt.AssembleBody 的起点）。
//
// 章节预览、导出 EPUB 与手动插章后的字数重算必须共用同一判断，
// 否则"手动插章"且标题与首行不同时会出现预览多一行、EPUB 少一行。
// 规则：标题非空且不是按字数/整本模式时，标题行单独成标题，不计入正文；
// 单行章节无法拆出正文，保留该行。
func bodyStartFor(item ChapterItem, lines []string, cfg SplitConfig) int {
	startIdx, endIdx := clampLineRange(item.StartLine, item.EndLine, len(lines))
	if strings.TrimSpace(item.Title) == "" {
		return startIdx
	}
	if cfg.Mode == "count" || cfg.Mode == "whole" {
		return startIdx
	}
	if startIdx < endIdx {
		return startIdx + 1
	}
	return startIdx
}

func filterNonEmpty(list []string) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}

package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/buglyz/easypub-mygo/internal/batch"
	"github.com/buglyz/easypub-mygo/internal/converter"
	"github.com/buglyz/easypub-mygo/internal/txt"
)

// ConvertCurrent 将当前加载的 TXT（结合章节管理器中的编辑结果）生成 EPUB/MOBI。
func (s *Service) ConvertCurrent(ctx context.Context, req ConvertRequest) (*ConvertResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.RLock()
	srcPath := s.currentPath
	enc := s.currentEnc
	text := s.currentText
	lines := s.lines
	s.mu.RUnlock()

	if srcPath == "" || text == "" {
		return nil, fmt.Errorf("请先导入 TXT 文件")
	}

	start := time.Now()
	outPath, renamed := resolveOutputPath(srcPath, req.OutputPath, req.Advanced)
	txtOpt := splitConfigToTxtOptions(req.Split)

	var chaptersOverride []txt.Chapter
	if len(req.Chapters) > 0 {
		chaptersOverride = buildEditedChapters(lines, req.Chapters, req.Split, txtOpt)
		if len(chaptersOverride) == 0 {
			return nil, fmt.Errorf("所有章节均已被彻底删除，至少需要保留一章正文")
		}
	}

	cfg := s.LoadConfig()
	// 读取与保存同源：用户在设置页导入过外部 config.xml 时（req.ConfigPath 来自
	// Workspace.Cfg.ConfigPath），转换也要读同一份，否则界面上的分章/排版设置
	// 与实际生效的配置会不一致。
	if p := strings.TrimSpace(req.ConfigPath); p != "" && fileExists(p) {
		if c, cerr := s.LoadConfigFrom(p); cerr == nil {
			cfg = c
		}
		// 解析失败时回落到工作目录配置：配置文件坏了不该让整本转换失败。
	}
	cfgPath := strings.TrimSpace(cfg.ConfigPath)
	if cfgPath != "" && !fileExists(cfgPath) {
		cfgPath = ""
	}
	co := converter.Options{
		Input:             srcPath,
		Output:            outPath,
		Title:             strings.TrimSpace(req.Title),
		Author:            strings.TrimSpace(req.Author),
		BaseDir:           s.workDir,
		ConfigPath:        cfgPath,
		EReadersPath:      cfg.EReadersPath,
		FontIndex:         req.Style.FontIndex,
		EnableMobi:        req.Advanced.EnableMobi,
		Quiet:             true,
		CoverImagePath:    strings.TrimSpace(req.CoverImagePath),
		ChaptersOverride:  chaptersOverride,
		TXTOverrides:      &txtOpt,
		TXTOverrideAll:    true,
		KindleGenCompress: req.Advanced.KindleGenCompress,
		// 桌面端 UI 始终有明确的 0/1/2 选择，0 就是"不压缩 (-c0)"，必须让零值生效。
		KindleGenCompressSet: true,
		CSSOverrides: &converter.CSSOverrides{
			LineHeight:   req.Style.LineHeight,
			FontSize:     req.Style.FontSize,
			MarginTop:    req.Style.MarginTop,
			MarginTopSet: true,
			TextAlign:    req.Style.TextAlign,
			Indent:       req.Style.Indent,
		},
	}

	res, err := converter.ConvertText(ctx, co, text, enc)
	if err != nil {
		// MOBI 阶段失败时 EPUB 已经落盘：返回部分成功结果，不要把产物丢掉。
		if res != nil && res.EpubPath != "" {
			cause := err
			if u := errors.Unwrap(err); u != nil {
				cause = u
			}
			warn := "EPUB 已生成，MOBI 失败: " + cause.Error()
			if res.Warning != "" {
				warn += "；" + res.Warning
			}
			return &ConvertResponse{
				EpubPath:     res.EpubPath,
				MobiPath:     res.MobiPath,
				ChapterCount: res.ChapterCount,
				Encoding:     res.Encoding,
				DurationMs:   time.Since(start).Milliseconds(),
				Partial:      true,
				Warning:      warn,
				Renamed:      renamed,
			}, nil
		}
		return nil, err
	}
	return &ConvertResponse{
		EpubPath:     res.EpubPath,
		MobiPath:     res.MobiPath,
		ChapterCount: res.ChapterCount,
		Encoding:     res.Encoding,
		DurationMs:   time.Since(start).Milliseconds(),
		Warning:      res.Warning,
		Renamed:      renamed,
	}, nil
}

// RunBatchConvert 执行批量目录并发转换，并支持通过 onProgress 实时回报逐文件状态。
func (s *Service) RunBatchConvert(
	ctx context.Context,
	req BatchRequest,
	onProgress func(done, total int, item BatchItemResult),
) (*BatchResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(req.InputDir) == "" {
		return nil, fmt.Errorf("请选择输入目录")
	}
	start := time.Now()
	jobs := req.Jobs
	if jobs <= 0 {
		jobs = runtime.NumCPU()
	}

	outDir := strings.TrimSpace(req.OutputDir)
	if outDir == "" {
		outDir = req.InputDir
	}

	cfgPath := strings.TrimSpace(req.ConfigPath)
	if cfgPath != "" && !fileExists(cfgPath) {
		cfgPath = ""
	}
	erPath := strings.TrimSpace(req.EReadersPath)
	if erPath != "" && !fileExists(erPath) {
		erPath = ""
	}

	results, err := batch.RunContext(ctx, batch.Options{
		InputDir:             req.InputDir,
		OutputDir:            outDir,
		Author:               strings.TrimSpace(req.Author),
		ConfigPath:           cfgPath,
		EReadersPath:         erPath,
		FontIndex:            req.FontIndex,
		EnableMobi:           req.EnableMobi,
		KindleGenCompress:    req.KindleGenCompress,
		KindleGenCompressSet: req.KindleGenCompressSet,
		Quiet:                true,
		SkipExisting:         req.SkipExisting,
		Jobs:                 jobs,
		OnProgress: func(done, total int, r batch.Result) {
			if onProgress != nil {
				onProgress(done, total, batchResultToItem(r))
			}
		},
	})
	if err != nil {
		return nil, err
	}

	resp := &BatchResponse{
		OutputDir:  outDir,
		Total:      len(results),
		DurationMs: time.Since(start).Milliseconds(),
		Items:      make([]BatchItemResult, 0, len(results)),
	}
	for _, r := range results {
		item := batchResultToItem(r)
		switch item.Status {
		case "ok":
			resp.Succeeded++
		case "skipped":
			resp.Skipped++
		case "canceled":
			resp.Canceled++
		default:
			resp.Failed++
		}
		resp.Items = append(resp.Items, item)
	}
	return resp, nil
}

func batchResultToItem(r batch.Result) BatchItemResult {
	item := BatchItemResult{
		Input:    r.Input,
		FileName: filepath.Base(r.Input),
		Output:   r.Output,
		Encoding: r.Encoding,
		Chapters: r.Chapters,
	}
	switch {
	case r.Err == nil:
		item.Status = "ok"
	case errors.Is(r.Err, batch.ErrSkipped):
		item.Status = "skipped"
		item.Error = "目标已存在，已跳过"
	case errors.Is(r.Err, batch.ErrCanceled) || errors.Is(r.Err, context.Canceled):
		// 取消是"中止"而不是"失败"，单独统计，避免被算进失败数报红。
		item.Status = "canceled"
		item.Error = "已取消"
	default:
		item.Status = "failed"
		item.Error = r.Err.Error()
	}
	return item
}

func buildEditedChapters(lines []string, items []ChapterItem, cfg SplitConfig, opt txt.Options) []txt.Chapter {
	var out []txt.Chapter
	for _, it := range items {
		if it.State == "purged" {
			continue
		}
		startIdx, endIdx := clampLineRange(it.StartLine, it.EndLine, len(lines))

		if it.State == "excluded" {
			body, count := txt.AssembleBody(lines, startIdx, endIdx, opt)
			if len(body) == 0 {
				continue
			}
			if len(out) > 0 {
				last := &out[len(out)-1]
				last.Body = append(last.Body, body...)
				last.LineCount += endIdx - startIdx
				last.CharCount += count
			} else {
				out = append(out, txt.Chapter{
					Title:     "",
					Body:      body,
					StartLine: startIdx + 1,
					LineCount: endIdx - startIdx,
					CharCount: count,
				})
			}
			continue
		}

		bodyStart := bodyStartFor(it, lines, cfg)
		body, count := txt.AssembleBody(lines, bodyStart, endIdx, opt)
		if len(body) == 0 && !opt.ForceEmptyChapter {
			continue
		}
		out = append(out, txt.Chapter{
			Title:     strings.TrimSpace(it.Title),
			Body:      body,
			StartLine: startIdx + 1,
			LineCount: endIdx - startIdx,
			CharCount: count,
		})
	}
	return out
}

// resolveOutputPath 计算本次实际写入的 EPUB 路径。
//
// 单本模式不做静默覆盖：目标已存在时自动改用 "name (1).epub" 并递增到不冲突，
// conflict=true 表示发生过改名（批量模式的 SkipExisting 保护在 batch 包内，与此无关）。
func resolveOutputPath(srcPath, explicitOut string, adv AdvancedConfig) (path string, conflict bool) {
	var p string
	if strings.TrimSpace(explicitOut) != "" {
		p = strings.TrimSpace(explicitOut)
		if !strings.HasSuffix(strings.ToLower(p), ".epub") {
			p += ".epub"
		}
	} else {
		stem := strings.TrimSuffix(filepath.Base(srcPath), filepath.Ext(srcPath))
		outDir := filepath.Dir(srcPath)
		if !adv.OutputToSrc && strings.TrimSpace(adv.OutputFolder) != "" {
			outDir = strings.TrimSpace(adv.OutputFolder)
		}
		p = filepath.Join(outDir, stem+".epub")
	}
	if !pathExists(p) {
		return p, false
	}
	dir := filepath.Dir(p)
	base := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	for i := 1; i < 1000; i++ {
		cand := filepath.Join(dir, fmt.Sprintf("%s (%d).epub", base, i))
		if !pathExists(cand) {
			return cand, true
		}
	}
	// 极端情况（同名文件上千个）：退回原路径，由转换器的 tmp+rename 覆盖。
	return p, false
}

// pathExists 判断路径是否已被占用（文件或目录都算占用）。
func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

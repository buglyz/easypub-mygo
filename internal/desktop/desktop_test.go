package desktop

import (
	"archive/zip"
	"context"
	"html"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/buglyz/easypub-mygo/internal/batch"
	"github.com/buglyz/easypub-mygo/internal/txt"
	"github.com/egoist/mygo/ui"
)

var minimalPNG = []byte{
	0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
	0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4,
	0x89, 0x00, 0x00, 0x00, 0x0A, 0x49, 0x44, 0x41,
	0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00,
	0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE,
	0x42, 0x60, 0x82,
}

func TestConfigRoundTrip(t *testing.T) {
	dir := t.TempDir()
	svc := NewService("test", dir)

	cfg := svc.LoadConfig()
	cfg.Split.Mode = "simple"
	cfg.Split.SimpleRegP1 = "[第]"
	cfg.Split.SimpleRegP2 = 1
	cfg.Style.LineHeight = 150
	cfg.Style.Indent = 2.0
	cfg.Advanced.AlwaysOnTop = true

	if err := svc.SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	reloaded := svc.LoadConfig()
	if reloaded.Split.Mode != "simple" || reloaded.Split.SimpleRegP2 != 1 {
		t.Errorf("Split 未正确往返: %+v", reloaded.Split)
	}
	if reloaded.Style.LineHeight != 150 || reloaded.Style.Indent != 2.0 {
		t.Errorf("Style 未正确往返: %+v", reloaded.Style)
	}
	if !reloaded.Advanced.AlwaysOnTop {
		t.Errorf("AlwaysOnTop 未保存")
	}
}

func TestChapterEditingAndCustomCoverConvert(t *testing.T) {
	dir := t.TempDir()
	svc := NewService("test", dir)

	txtPath := filepath.Join(dir, "novel.txt")
	raw := strings.Join([]string{
		"书名：桌面测试书",
		"第1章 初遇",
		"　　第一段内容。",
		"第2章 误切的短章",
		"　　这行应该并入第一章。",
		"第3章 广告章",
		"　　这章会被彻底删除。",
		"第4章 终局",
		"　　最后一段。",
	}, "\n")
	if err := os.WriteFile(txtPath, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	coverPath := filepath.Join(dir, "cover.png")
	if err := os.WriteFile(coverPath, minimalPNG, 0o644); err != nil {
		t.Fatal(err)
	}

	cover, err := svc.LoadCoverPreview(coverPath)
	if err != nil || cover == nil || cover.Image == nil {
		t.Fatalf("LoadCoverPreview 失败: err=%v cover=%+v", err, cover)
	}

	loaded, err := svc.LoadTxtFile(txtPath)
	if err != nil {
		t.Fatalf("LoadTxtFile: %v", err)
	}
	if loaded.InferredTitle != "桌面测试书" {
		t.Errorf("推断书名=%q, 期望 桌面测试书", loaded.InferredTitle)
	}

	cfg := svc.LoadConfig()
	chs, err := svc.DetectChapters(cfg.Split)
	if err != nil {
		t.Fatalf("DetectChapters: %v", err)
	}
	if len(chs) != 5 {
		t.Fatalf("章节数=%d, 期望 5: %+v", len(chs), chs)
	}

	chs[1].Title = "第一章 改名后"
	chs[2].State = "excluded"
	chs[3].State = "purged"

	preview, err := svc.GetChapterPreview(chs[1], cfg.Split)
	if err != nil || len(preview.Paragraphs) == 0 {
		t.Fatalf("GetChapterPreview 失败: err=%v preview=%+v", err, preview)
	}

	outEpub := filepath.Join(dir, "out.epub")
	res, err := svc.ConvertCurrent(context.Background(), ConvertRequest{
		Title:          loaded.InferredTitle,
		Author:         "测试作者",
		OutputPath:     outEpub,
		CoverImagePath: coverPath,
		Split:          cfg.Split,
		Style:          cfg.Style,
		Advanced:       cfg.Advanced,
		Chapters:       chs,
	})
	if err != nil {
		t.Fatalf("ConvertCurrent: %v", err)
	}

	r, err := zip.OpenReader(res.EpubPath)
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer r.Close()

	entries := map[string]string{}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		entries[f.Name] = string(b)
	}

	if _, ok := entries["OEBPS/cover.png"]; !ok {
		t.Errorf("EPUB 缺少自定义封面 OEBPS/cover.png")
	}
	if !strings.Contains(entries["OEBPS/cover.html"], `src="cover.png"`) {
		t.Errorf("cover.html 未引用 cover.png: %s", entries["OEBPS/cover.html"])
	}
	if !strings.Contains(entries["OEBPS/book-toc.html"], "第一章 改名后") {
		t.Errorf("重命名标题未写入目录: %s", entries["OEBPS/book-toc.html"])
	}
	if strings.Contains(entries["OEBPS/book-toc.html"], "误切的短章") {
		t.Errorf("excluded 章节不应出现在目录中")
	}
	if !strings.Contains(entries["OEBPS/chapter1.html"], "这行应该并入第一章") {
		t.Errorf("excluded 章节正文应并入上一章: %s", entries["OEBPS/chapter1.html"])
	}
	for name, body := range entries {
		if strings.HasPrefix(name, "OEBPS/chapter") && strings.Contains(body, "这章会被彻底删除") {
			t.Errorf("purged 章节正文不应出现在产物 %s 中", name)
		}
	}
}

func TestInsertChapterAtLine(t *testing.T) {
	dir := t.TempDir()
	svc := NewService("test", dir)

	txtPath := filepath.Join(dir, "insert.txt")
	raw := "第1章 开端\n段落一\n手动切分点\n段落二\n"
	if err := os.WriteFile(txtPath, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LoadTxtFile(txtPath); err != nil {
		t.Fatal(err)
	}
	cfg := svc.LoadConfig()
	chs, err := svc.DetectChapters(cfg.Split)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := svc.InsertChapterAtLine(chs, 3, "第2章 手动插入", cfg.Split)
	if err != nil {
		t.Fatalf("InsertChapterAtLine: %v", err)
	}
	if len(updated) != 2 || updated[1].Title != "第2章 手动插入" || updated[1].StartLine != 3 {
		t.Fatalf("插入结果异常: %+v", updated)
	}
}

func TestBatchProgressCallback(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "in")
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(inDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.txt", "b.txt"} {
		content := "第1章 开始\n正文内容。\n"
		if err := os.WriteFile(filepath.Join(inDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	svc := NewService("test", dir)
	var callbacks atomic.Int64
	resp, err := svc.RunBatchConvert(context.Background(), BatchRequest{
		InputDir:  inDir,
		OutputDir: outDir,
		Jobs:      2,
	}, func(done, total int, item BatchItemResult) {
		callbacks.Add(1)
	})
	if err != nil {
		t.Fatalf("RunBatchConvert: %v", err)
	}
	if resp.Total != 2 || resp.Succeeded != 2 || callbacks.Load() != 2 {
		t.Fatalf("批量结果或进度回调异常: resp=%+v callbacks=%d", resp, callbacks.Load())
	}
}

func TestHeadlessNativeUIRender(t *testing.T) {
	dir := t.TempDir()
	svc := NewService("test", dir)
	ws := NewWorkspace(svc, nil)
	appUI := NewAppUI(ws)

	renderFrameAt := func(w, h int, dark bool) {
		appUI.darkMode = dark
		img := ui.Render(func(c *ui.Context) {
			c.SetTheme(ClearFolioPalette(dark))
			ui.Box(c).Fill().Children(func() {
				appUI.BuildContent(c)
				ui.Row(c).Absolute().Top(0).Left(0).Right(0).Height(48).
					Padding(6, 8, 6, 8).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Grow(1).MinWidth(0).FillHeight().AlignItems(ui.Center).Clip().Children(func() {
						appUI.BuildHeaderLeading(c)
					})
					ui.Row(c).Shrink(0).Gap(4).Children(func() {
						appUI.BuildHeaderActions(c)
					})
				})
			})
		}, w, h, 1)
		if img == nil || img.Bounds().Dx() != w || img.Bounds().Dy() != h {
			t.Fatalf("无头渲染输出尺寸异常: %dx%d got=%+v", w, h, img)
		}
	}
	renderFrame := func(dark bool) { renderFrameAt(1160, 780, dark) }

	// 1. 空态遍历 5 个页面（浅色与深色）
	for _, p := range []string{PageOverview, PageChapters, PageStyle, PageBatch, PageSettings} {
		ws.ActivePage = p
		renderFrame(false)
		renderFrame(true)
	}

	// 2. 加载中与错误态渲染
	ws.ActivePage = PageOverview
	ws.Task = TaskLoading
	ws.BusyMessage = "正在解析文本..."
	renderFrame(false)
	ws.Task = TaskIdle
	ws.StatusMessage = "读取文件失败"
	ws.StatusIsError = true
	renderFrame(false)
	ws.StatusIsError = false

	// 3. 加载书籍后遍历全部页面、双预览模式与深浅色主题
	txtPath := filepath.Join(dir, "ui.txt")
	if err := os.WriteFile(txtPath, []byte("第1章 初遇\n　　正文内容。\n第2章 重逢\n　　更多内容。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	book, err := svc.LoadTxtFile(txtPath)
	if err != nil {
		t.Fatal(err)
	}
	chs, err := svc.DetectChapters(ws.Cfg.Split)
	if err != nil {
		t.Fatal(err)
	}
	prev, err := svc.GetChapterPreview(chs[0], ws.Cfg.Split)
	if err != nil {
		t.Fatal(err)
	}
	ws.Book = book
	ws.Title = book.InferredTitle
	ws.Author = "沈墨"
	ws.Chapters = chs
	ws.SelectedChapID = chs[0].ID
	ws.Preview = prev

	for _, p := range []string{PageOverview, PageChapters, PageStyle, PageBatch, PageSettings} {
		ws.ActivePage = p
		appUI.previewModeTab = 0
		renderFrame(false)
		renderFrame(true)
	}
	ws.ActivePage = PageChapters
	appUI.previewModeTab = 1
	renderFrame(false)

	// 4. 分章规则弹窗与插章弹窗渲染
	ws.ShowSplitRuleDialog = true
	renderFrame(false)
	ws.ShowSplitRuleDialog = false
	ws.ShowInsertDialog = true
	renderFrame(false)
	ws.ShowInsertDialog = false

	// 5. 三档响应式尺寸（1280×800 / 900×700 / 640×540）全页面渲染
	for _, sz := range [][2]int{{1280, 800}, {900, 700}, {640, 540}} {
		for _, p := range []string{PageOverview, PageChapters, PageStyle, PageBatch, PageSettings} {
			ws.ActivePage = p
			appUI.compactChapView = 0
			renderFrameAt(sz[0], sz[1], false)
		}
		// 窄窗下章节页双视图切换及两个弹窗
		if sz[0] < 820 {
			ws.ActivePage = PageChapters
			appUI.compactChapView = 1
			renderFrameAt(sz[0], sz[1], true)
			ws.ShowSplitRuleDialog = true
			renderFrameAt(sz[0], sz[1], false)
			ws.ShowSplitRuleDialog = false
			ws.ShowInsertDialog = true
			renderFrameAt(sz[0], sz[1], false)
			ws.ShowInsertDialog = false
		}
	}
}

// TestResponsiveLayoutAndFlowNavGeometry 校验放大后的流程导航栏尺寸与居中/铺满表现，
// 以及窄窗下概览堆叠、章节双视图切换与顶栏主按钮边界。
func TestResponsiveLayoutAndFlowNavGeometry(t *testing.T) {
	dir := t.TempDir()
	svc := NewService("test", dir)
	ws := NewWorkspace(svc, nil)
	appUI := NewAppUI(ws)

	txtPath := filepath.Join(dir, "resp.txt")
	if err := os.WriteFile(txtPath, []byte("第1章 开篇\n　　第一段正文内容。\n第2章 转折\n　　第二段正文内容。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	book, err := svc.LoadTxtFile(txtPath)
	if err != nil {
		t.Fatal(err)
	}
	chs, err := svc.DetectChapters(ws.Cfg.Split)
	if err != nil {
		t.Fatal(err)
	}
	prev, err := svc.GetChapterPreview(chs[0], ws.Cfg.Split)
	if err != nil {
		t.Fatal(err)
	}
	ws.Book = book
	ws.Title = book.InferredTitle
	ws.Chapters = chs
	ws.SelectedChapID = chs[0].ID
	ws.Preview = prev

	rootView := func(c *ui.Context) {
		c.SetTheme(ClearFolioPalette(false))
		ui.Box(c).Fill().Children(func() {
			appUI.BuildContent(c)
			ui.Row(c).Absolute().Top(0).Left(0).Right(0).Height(48).
				Padding(6, 8, 6, 8).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Grow(1).MinWidth(0).FillHeight().AlignItems(ui.Center).Clip().Children(func() {
					appUI.BuildHeaderLeading(c)
				})
				ui.Row(c).Shrink(0).Gap(4).Children(func() {
					appUI.BuildHeaderActions(c)
				})
			})
		})
	}

	// 1. 宽窗（1160×780）：流程导航高度 >= 34、互不重叠、相对窗口居中
	wide := ui.NewTester(rootView, 1160, 780)
	labels := []string{"1 概览", "2 章节", "3 排版"}
	rects := make([]ui.Rect, len(labels))
	for i, lbl := range labels {
		r, ok := wide.Find(lbl)
		if !ok {
			t.Fatalf("宽窗未找到流程导航项 %q: %v", lbl, wide.Texts())
		}
		if r.H < 34 {
			t.Fatalf("流程导航项 %q 高度过小: got=%v want>=34", lbl, r.H)
		}
		if i > 0 && r.X < rects[i-1].X+rects[i-1].W {
			t.Fatalf("流程导航项 %q 与前一项重叠: prev=%+v cur=%+v", lbl, rects[i-1], r)
		}
		rects[i] = r
	}
	leftMargin := rects[0].X
	rightMargin := 1160 - (rects[2].X + rects[2].W)
	diff := leftMargin - rightMargin
	if diff < 0 {
		diff = -diff
	}
	if diff > 8 {
		t.Fatalf("宽窗流程导航未居中: left=%v right=%v diff=%v", leftMargin, rightMargin, diff)
	}

	// 2. 窄窗（640×540）：三项落在 [0,640] 内、不重叠、总宽铺满且宽度相近
	ws.ActivePage = PageOverview
	narrow := ui.NewTester(rootView, 640, 540)
	nRects := make([]ui.Rect, len(labels))
	for i, lbl := range labels {
		r, ok := narrow.Find(lbl)
		if !ok {
			t.Fatalf("窄窗未找到流程导航项 %q", lbl)
		}
		if r.X < 0 || r.X+r.W > 640 {
			t.Fatalf("窄窗流程导航项 %q 超出边界: %+v", lbl, r)
		}
		if i > 0 && r.X < nRects[i-1].X+nRects[i-1].W {
			t.Fatalf("窄窗流程导航项 %q 与前一项重叠: prev=%+v cur=%+v", lbl, nRects[i-1], r)
		}
		nRects[i] = r
	}
	minW, maxW := nRects[0].W, nRects[0].W
	for _, r := range nRects[1:] {
		if r.W < minW {
			minW = r.W
		}
		if r.W > maxW {
			maxW = r.W
		}
	}
	if maxW-minW > 4 {
		t.Fatalf("窄窗流程导航未等宽铺满: widths=(%v,%v,%v)", nRects[0].W, nRects[1].W, nRects[2].W)
	}
	if span := (nRects[2].X + nRects[2].W) - nRects[0].X; span < 580 {
		t.Fatalf("窄窗流程导航总宽未铺满: span=%v", span)
	}

	// 窄窗顶栏主按钮收束为「生成」且完整落在窗口内
	genRect, ok := narrow.Find("生成")
	if !ok {
		t.Fatalf("窄窗未找到顶栏主按钮「生成」: %v", narrow.Texts())
	}
	if genRect.X < 0 || genRect.X+genRect.W > 640 {
		t.Fatalf("窄窗顶栏「生成」按钮溢出边界: %+v", genRect)
	}

	// 概览页窄窗纵向堆叠：首章预览标题 Y 坐标大于元数据卡片内「选择封面」按钮 Y 坐标
	coverBtn, ok := narrow.Find("选择封面")
	if !ok {
		t.Fatalf("窄窗概览页未找到「选择封面」按钮")
	}
	previewTitle, ok := narrow.Find("首章排版实时预览")
	if !ok {
		t.Fatalf("窄窗概览页未找到「首章排版实时预览」")
	}
	if previewTitle.Y <= coverBtn.Y {
		t.Fatalf("窄窗概览页未纵向堆叠: previewTitle=%+v coverBtn=%+v", previewTitle, coverBtn)
	}

	// 章节页窄窗渲染「章节目录 / 正文阅读」切换器并可点击切换
	ws.ActivePage = PageChapters
	appUI.compactChapView = 0
	narrow.Frame()
	if _, ok := narrow.Find("章节目录"); !ok {
		t.Fatalf("窄窗章节页未渲染「章节目录」切换项")
	}
	if _, ok := narrow.Find("正文阅读"); !ok {
		t.Fatalf("窄窗章节页未渲染「正文阅读」切换项")
	}
	if err := narrow.Click("正文阅读"); err != nil {
		t.Fatalf("点击「正文阅读」失败: %v", err)
	}
	narrow.Frame()
	if appUI.compactChapView != 1 {
		t.Fatalf("点击「正文阅读」后视图未切换: got=%d want=1", appUI.compactChapView)
	}
}

// TestTaskStateMutualExclusion 覆盖"单本转换与批量转换互斥"：
// 批量运行中不得启动单本转换，单本转换/加载中不得启动批量或重新导入。
func TestTaskStateMutualExclusion(t *testing.T) {
	dir := t.TempDir()
	svc := NewService("test", dir)
	ws := NewWorkspace(svc, nil)

	ws.Lock()
	ws.Book = &LoadedBook{FileName: "x.txt", Path: filepath.Join(dir, "x.txt")}
	ws.BatchInputDir = dir
	ws.Task = TaskBatch
	ws.Unlock()

	ws.StartConvertAsync()
	ws.Lock()
	if ws.Task != TaskBatch {
		t.Fatalf("批量转换中启动单本转换应被拒绝, Task=%s", ws.Task)
	}
	if ws.LastConvert != nil {
		t.Fatalf("被拒绝的转换不应产生结果: %+v", ws.LastConvert)
	}
	ws.Task = TaskConverting
	ws.Unlock()

	ws.StartBatchAsync()
	ws.Lock()
	if ws.Task != TaskConverting || ws.Batch.Running {
		t.Fatalf("单本转换中启动批量应被拒绝, Task=%s Running=%v", ws.Task, ws.Batch.Running)
	}
	ws.Unlock()

	ws.LoadBookAsync(filepath.Join(dir, "no-such.txt"))
	ws.Lock()
	if ws.Task != TaskConverting {
		t.Fatalf("转换中导入 TXT 应被拒绝, Task=%s", ws.Task)
	}
	ws.Unlock()

	if !TaskBatch.Busy() || TaskIdle.Busy() {
		t.Fatalf("TaskState.Busy 语义错误")
	}
}

// TestResolveOutputPathAvoidsOverwrite 覆盖"单本转换静默覆盖已有文件"：
// 目标存在时自动递增为 "name (1).epub"。
func TestResolveOutputPathAvoidsOverwrite(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "book.txt")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(dir, "book.epub")
	if err := os.WriteFile(first, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	p, conflict := resolveOutputPath(src, "", AdvancedConfig{OutputToSrc: true})
	want := filepath.Join(dir, "book (1).epub")
	if !conflict || p != want {
		t.Fatalf("冲突时应改名: got=%q conflict=%v want=%q", p, conflict, want)
	}

	if err := os.WriteFile(p, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	p2, conflict2 := resolveOutputPath(src, "", AdvancedConfig{OutputToSrc: true})
	if !conflict2 || p2 != filepath.Join(dir, "book (2).epub") {
		t.Fatalf("第二次冲突应递增: got=%q conflict=%v", p2, conflict2)
	}

	p3, conflict3 := resolveOutputPath(src, filepath.Join(dir, "custom"), AdvancedConfig{})
	if conflict3 || p3 != filepath.Join(dir, "custom.epub") {
		t.Fatalf("无冲突且缺后缀时应补 .epub: got=%q conflict=%v", p3, conflict3)
	}
}

// TestConvertAvoidsOverwritingExistingEpub 端到端验证：已有同名 EPUB 时不覆盖，改写到 (1)。
func TestConvertAvoidsOverwritingExistingEpub(t *testing.T) {
	dir := t.TempDir()
	svc := NewService("test", dir)
	txtPath := filepath.Join(dir, "novel.txt")
	if err := os.WriteFile(txtPath, []byte("第1章 初遇\n　　正文内容。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := svc.LoadTxtFile(txtPath)
	if err != nil {
		t.Fatal(err)
	}
	cfg := svc.LoadConfig()

	target := filepath.Join(dir, "novel.epub")
	if err := os.WriteFile(target, []byte("旧产物"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := svc.ConvertCurrent(context.Background(), ConvertRequest{
		Title:    loaded.InferredTitle,
		Split:    cfg.Split,
		Style:    cfg.Style,
		Advanced: cfg.Advanced,
	})
	if err != nil {
		t.Fatalf("ConvertCurrent: %v", err)
	}
	want := filepath.Join(dir, "novel (1).epub")
	if !res.Renamed || res.EpubPath != want {
		t.Fatalf("应改写到 %q, 实际 %q (Renamed=%v)", want, res.EpubPath, res.Renamed)
	}
	if b, err := os.ReadFile(target); err != nil || string(b) != "旧产物" {
		t.Fatalf("原文件被覆盖: err=%v content=%q", err, string(b))
	}
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("新产物不存在: %v", err)
	}
}

// TestBatchCanceledIsNotFailure 覆盖"取消批量被计成失败"：
// 取消的文件单独统计，不计入 Failed。
func TestBatchCanceledIsNotFailure(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "in")
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(inDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(inDir, name), []byte("第1章 开始\n正文内容。\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	svc := NewService("test", dir)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var canceledSeen atomic.Int64
	resp, err := svc.RunBatchConvert(ctx, BatchRequest{
		InputDir:  inDir,
		OutputDir: outDir,
		Jobs:      2,
	}, func(done, total int, item BatchItemResult) {
		if item.Status == "canceled" {
			canceledSeen.Add(1)
		}
	})
	if err != nil {
		t.Fatalf("RunBatchConvert: %v", err)
	}
	if resp.Total != 2 || resp.Canceled != 2 || resp.Failed != 0 || resp.Succeeded != 0 {
		t.Fatalf("取消应单独统计: %+v", resp)
	}
	if canceledSeen.Load() != 2 {
		t.Fatalf("进度回调未上报 canceled: %d", canceledSeen.Load())
	}
	for _, it := range resp.Items {
		if it.Status != "canceled" {
			t.Fatalf("取消的文件状态应为 canceled: %+v", it)
		}
	}
	if _, err := os.Stat(filepath.Join(outDir, "a.epub")); err == nil {
		t.Fatalf("取消后不应产生产物")
	}

	// 结果映射：ErrCanceled 不落入 failed 分支。
	if got := batchResultToItem(batch.Result{Input: "x.txt", Err: batch.ErrCanceled}).Status; got != "canceled" {
		t.Fatalf("ErrCanceled 映射为 %q, 期望 canceled", got)
	}
	if got := batchResultToItem(batch.Result{Input: "x.txt", Err: context.Canceled}).Status; got != "canceled" {
		t.Fatalf("context.Canceled 映射为 %q, 期望 canceled", got)
	}
}

// TestBodyStartUnifiedForPreviewAndExport 覆盖"标题行是否计入正文"的不一致：
// 手动插章且标题与首行不同时，预览与导出必须给出同样的正文。
func TestBodyStartUnifiedForPreviewAndExport(t *testing.T) {
	dir := t.TempDir()
	svc := NewService("test", dir)
	txtPath := filepath.Join(dir, "manual.txt")
	raw := "第1章 开端\n段落一\n手动切分点\n段落二\n"
	if err := os.WriteFile(txtPath, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LoadTxtFile(txtPath); err != nil {
		t.Fatal(err)
	}
	cfg := svc.LoadConfig()
	chs, err := svc.DetectChapters(cfg.Split)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := svc.InsertChapterAtLine(chs, 3, "第2章 手动插入", cfg.Split)
	if err != nil {
		t.Fatalf("InsertChapterAtLine: %v", err)
	}

	var manual *ChapterItem
	for i := range updated {
		if updated[i].Title == "第2章 手动插入" {
			manual = &updated[i]
			break
		}
	}
	if manual == nil {
		t.Fatalf("未找到手动插入的章节: %+v", updated)
	}

	preview, err := svc.GetChapterPreview(*manual, cfg.Split)
	if err != nil {
		t.Fatalf("GetChapterPreview: %v", err)
	}
	previewText := strings.Join(preview.Paragraphs, "\n")
	if strings.Contains(previewText, "手动切分点") {
		t.Fatalf("标题行不应计入正文预览: %v", preview.Paragraphs)
	}
	if !strings.Contains(previewText, "段落二") {
		t.Fatalf("正文预览缺少内容: %v", preview.Paragraphs)
	}

	svc.mu.RLock()
	lines := svc.lines
	svc.mu.RUnlock()
	exported := buildEditedChapters(lines, updated, cfg.Split, splitConfigToTxtOptions(cfg.Split))
	var exp *txt.Chapter
	for i := range exported {
		if exported[i].Title == "第2章 手动插入" {
			exp = &exported[i]
			break
		}
	}
	if exp == nil {
		t.Fatalf("导出章节缺少手动插入章: %+v", exported)
	}
	if len(exp.Body) != len(preview.Paragraphs) {
		t.Fatalf("预览 %d 段 / 导出 %d 段不一致: preview=%v body=%v",
			len(preview.Paragraphs), len(exp.Body), preview.Paragraphs, exp.Body)
	}
	for i := range exp.Body {
		if html.UnescapeString(exp.Body[i]) != preview.Paragraphs[i] {
			t.Fatalf("第 %d 段不一致: 导出=%q 预览=%q", i, html.UnescapeString(exp.Body[i]), preview.Paragraphs[i])
		}
	}
	if exp.CharCount != preview.CharCount || manual.CharCount != preview.CharCount {
		t.Fatalf("字数不一致: 导出=%d 预览=%d 章节项=%d", exp.CharCount, preview.CharCount, manual.CharCount)
	}
}

// TestLoadTxtTolerantLossyDecode 覆盖"一个坏字节整本失败"：
// 坏字节被替换为 U+FFFD 并标记 LossyDecode，而不是直接报错。
func TestLoadTxtTolerantLossyDecode(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "lossy.txt")
	content := append([]byte{0xEF, 0xBB, 0xBF}, []byte("第1章 开始\n正文")...)
	content = append(content, 0xFF, '\n')
	if err := os.WriteFile(p, content, 0o644); err != nil {
		t.Fatal(err)
	}

	svc := NewService("test", dir)
	book, err := svc.LoadTxtFile(p)
	if err != nil {
		t.Fatalf("容错解码不应整本失败: %v", err)
	}
	if !book.LossyDecode {
		t.Fatalf("应标记 LossyDecode: %+v", book)
	}
	if book.Encoding != "UTF-8" {
		t.Fatalf("编码=%q, 期望 UTF-8", book.Encoding)
	}
	if book.TotalLines < 2 || book.TotalChars == 0 {
		t.Fatalf("解码内容异常: %+v", book)
	}
}

// TestSettingsSettersDoNotClobberAlwaysOnTop 覆盖"设置页与侧边栏双写互相还原"：
// 字段级 setter 不得把图钉刚改的 AlwaysOnTop 用旧快照写回。
func TestSettingsSettersDoNotClobberAlwaysOnTop(t *testing.T) {
	dir := t.TempDir()
	svc := NewService("test", dir)
	ws := NewWorkspace(svc, nil)

	ws.SetAlwaysOnTop(true) // 侧边栏图钉
	ws.SetOutputToSrc(false)
	ws.SetOutputFolder(dir)
	ws.SetKindleGenCompress(0) // 显式选择"不压缩 (-c0)"
	ws.SetEnableMobi(true)

	ws.Lock()
	got := ws.Cfg.Advanced
	ws.Unlock()
	if !got.AlwaysOnTop {
		t.Fatalf("置顶被设置页写回还原: %+v", got)
	}
	if got.OutputToSrc {
		t.Fatalf("OutputToSrc 未生效: %+v", got)
	}
	if got.OutputFolder != dir {
		t.Fatalf("OutputFolder=%q, 期望 %q", got.OutputFolder, dir)
	}
	if got.KindleGenCompress != 0 || !got.EnableMobi {
		t.Fatalf("MOBI 选项未生效: %+v", got)
	}
}

// TestConvertWithExternalConfigPath 覆盖"单本转换忽略导入的外部 config.xml"：
// 传入外部配置时按它读取（与保存同源）；外部配置损坏时回落工作目录配置，而不是整本失败。
func TestConvertWithExternalConfigPath(t *testing.T) {
	dir := t.TempDir()
	svc := NewService("test", dir)
	txtPath := filepath.Join(dir, "ext.txt")
	if err := os.WriteFile(txtPath, []byte("第1章 开始\n　　正文内容。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := svc.LoadTxtFile(txtPath)
	if err != nil {
		t.Fatal(err)
	}
	cfg := svc.LoadConfig()

	extDir := filepath.Join(dir, "extcfg")
	if err := os.MkdirAll(extDir, 0o755); err != nil {
		t.Fatal(err)
	}
	extPath := filepath.Join(extDir, "config.xml")
	extCfg := cfg
	extCfg.ConfigPath = extPath
	if err := svc.SaveConfig(extCfg); err != nil {
		t.Fatalf("生成外部配置失败: %v", err)
	}

	req := ConvertRequest{
		Title:      loaded.InferredTitle,
		ConfigPath: extPath,
		Split:      cfg.Split,
		Style:      cfg.Style,
		Advanced:   AdvancedConfig{OutputToSrc: true},
	}
	res, err := svc.ConvertCurrent(context.Background(), req)
	if err != nil {
		t.Fatalf("带外部配置的转换失败: %v", err)
	}
	if res.ChapterCount == 0 {
		t.Fatalf("外部配置转换结果异常: %+v", res)
	}

	// 外部配置损坏：应回落工作目录配置继续转换。
	if err := os.WriteFile(extPath, []byte("<not-xml"), 0o644); err != nil {
		t.Fatal(err)
	}
	req.OutputPath = filepath.Join(dir, "fallback.epub")
	if _, err := svc.ConvertCurrent(context.Background(), req); err != nil {
		t.Fatalf("损坏的外部配置应回落而不是失败: %v", err)
	}
}

// TestBackgroundPanicRecoveredAndStateReset 覆盖"后台 goroutine 无 recover"：
// 任务 panic 时不得拖垮进程，且必须把互斥状态复位成空闲，否则工作台永久卡住。
func TestBackgroundPanicRecoveredAndStateReset(t *testing.T) {
	dir := t.TempDir()
	svc := NewService("test", dir)
	ws := NewWorkspace(svc, nil)

	ws.Lock()
	ws.Task = TaskConverting
	ws.Batch.Running = true
	started := make(chan struct{})
	ws.startTaskLocked(func() {
		close(started)
		panic("boom")
	})
	ws.Unlock()
	<-started

	deadline := time.Now().Add(3 * time.Second)
	for {
		ws.Lock()
		task := ws.Task
		msg := ws.ToastMessage
		running := ws.Batch.Running
		ws.Unlock()
		if task == TaskIdle && !running && strings.Contains(msg, "后台任务异常") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("panic 后状态未复位: task=%s running=%v msg=%q", task, running, msg)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestKindleGenCompressLevelsApplied 覆盖"不压缩 (-c0) 不生效"：
// 桌面端恒传 KindleGenCompressSet=true，所以 0 必须真的落到 MOBI 引擎上
// （-c0 的体积应明显大于 -c1 的 LZ77 压缩）。
func TestKindleGenCompressLevelsApplied(t *testing.T) {
	dir := t.TempDir()
	svc := NewService("test", dir)

	var sb strings.Builder
	for i := 0; i < 40; i++ {
		sb.WriteString("第1章 压缩测试\n")
		sb.WriteString(strings.Repeat("这是一段用来测试 MOBI 压缩级别差异的正文内容。", 40))
		sb.WriteString("\n")
	}
	txtPath := filepath.Join(dir, "big.txt")
	if err := os.WriteFile(txtPath, []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LoadTxtFile(txtPath); err != nil {
		t.Fatal(err)
	}
	cfg := svc.LoadConfig()

	sizes := map[int]int64{}
	for _, lvl := range []int{0, 1} {
		res, err := svc.ConvertCurrent(context.Background(), ConvertRequest{
			Title:      "压缩级别测试",
			OutputPath: filepath.Join(dir, "c"+strconv.Itoa(lvl)+".epub"),
			Split:      cfg.Split,
			Style:      cfg.Style,
			Advanced:   AdvancedConfig{EnableMobi: true, KindleGenCompress: lvl},
		})
		if err != nil {
			t.Fatalf("compress=%d 转换失败: %v", lvl, err)
		}
		if res.Partial || res.MobiPath == "" {
			t.Skipf("MOBI 引擎不可用，跳过压缩级别验证: %s", res.Warning)
		}
		fi, serr := os.Stat(res.MobiPath)
		if serr != nil {
			t.Fatalf("compress=%d 未生成 MOBI: %v", lvl, serr)
		}
		sizes[lvl] = fi.Size()
	}
	if sizes[0] <= sizes[1] {
		t.Fatalf("-c0 应比 -c1 更大（未压缩）: c0=%d c1=%d", sizes[0], sizes[1])
	}
}

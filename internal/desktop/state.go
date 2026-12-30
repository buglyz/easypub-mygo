package desktop

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
)

// BatchProgress 描述批量转换实时状态快照。
type BatchProgress struct {
	Running      bool
	Done         int
	Total        int
	Succeeded    int
	Skipped      int
	Failed       int
	Canceled     int  // 因取消而未完成的文件数（不计入失败）
	CanceledFlag bool // 本轮批量是否发生过取消，供 UI 区分"已取消"与"完成"
	OutputDir    string
	Items        []BatchItemResult
	LastError    string
	Duration     int64
}

// Workspace 管理整个 Native UI 桌面工作台的可变状态与异步后台任务。
type Workspace struct {
	Service *Service
	mu      sync.Mutex

	// wg 跟踪单本加载 / 单本转换 / 批量转换三类任务，
	// Close 时等待它们真正退出，避免退出瞬间残留 .easypub-*.tmp。
	wg sync.WaitGroup
	// closing 在 Close 开始时置位，之后不再接受新任务（避免 Add 落在 Wait 之后）。
	closing bool

	onChange func()

	// 配置与书籍元信息
	Cfg            Config
	Book           *LoadedBook
	ForcedEncoding string // "" 表示自动探测，否则为手动指定的编码名
	Title          string
	Author         string
	OutputPath     string
	Cover           *CoverInfo
	Chapters        []ChapterItem
	ChaptersVersion uint64
	SelectedChapID  int
	Preview         *ChapterPreview

	// 页面路由 ("overview" | "chapters" | "style" | "batch" | "settings")
	ActivePage string

	// 章节筛选与编辑态
	ChapterSearch      string
	ShortChapThreshold int
	OnlyShortChapters  bool
	EditingChapID      int
	EditingChapTitle   string

	// 异步任务状态：Task 是唯一的互斥依据，BusyMessage 仅用于 UI 展示
	Task          TaskState
	BusyMessage   string
	LastConvert   *ConvertResponse
	StatusMessage string
	StatusIsError bool
	ToastMessage  string
	ToastIsError  bool
	ToastSeq      int

	// 弹窗状态：插入章节 / 分章规则
	ShowInsertDialog    bool
	InsertLineText      string
	InsertTitle         string
	ShowSplitRuleDialog bool

	// 批量转换页面状态
	BatchInputDir   string
	BatchOutputDir  string
	BatchAuthor     string
	BatchSkipExist  bool
	BatchJobs       int
	BatchEnableMobi bool
	Batch           BatchProgress
	batchCancel     context.CancelFunc
	convertCancel   context.CancelFunc

	// 附加正则输入缓冲（每行一条）
	AdditionalRegText string
}

// NewWorkspace 初始化工作台并加载默认配置。
func NewWorkspace(svc *Service, onChange func()) *Workspace {
	cfg := svc.LoadConfig()
	w := &Workspace{
		Service:            svc,
		onChange:           onChange,
		Cfg:                cfg,
		ActivePage:         "overview",
		ShortChapThreshold: 500,
		BatchSkipExist:     true,
		BatchJobs:          runtime.NumCPU(),
		AdditionalRegText:  strings.Join(cfg.Split.AdditionalReg, "\n"),
		StatusMessage:      "就绪：拖入或点击导入 TXT 文件开始转换",
	}
	return w
}

// Lock / Unlock 供 UI 渲染和回调读取一致快照。
func (w *Workspace) Lock()   { w.mu.Lock() }
func (w *Workspace) Unlock() { w.mu.Unlock() }

func (w *Workspace) notify() {
	if w.onChange != nil {
		w.onChange()
	}
}

// SetToast 设置提示条信息（调用方需已持有或未持有锁？统一内部加锁版本）。
func (w *Workspace) SetToast(msg string, isErr bool) {
	w.mu.Lock()
	w.ToastMessage = msg
	w.ToastIsError = isErr
	w.ToastSeq++
	w.StatusMessage = msg
	w.StatusIsError = isErr
	w.mu.Unlock()
	w.notify()
}

// safeGoDetached 在独立 goroutine 中执行 fn，只做 panic 兜底，不计入 WaitGroup。
// 系统模态对话框（文件/目录选择）可能长时间停留，计入的话会卡住退出流程。
func (w *Workspace) safeGoDetached(fn func()) {
	go w.runGuarded(fn, false)
}

// startTaskLocked 在已持锁的前提下登记并启动一个受管任务 goroutine。
// 先 Add 再起 goroutine，保证 Close 里的 wg.Wait 不会漏掉刚启动的任务。
func (w *Workspace) startTaskLocked(fn func()) {
	w.wg.Add(1)
	go w.runGuarded(fn, true)
}

// runGuarded 统一 recover，把后台任务的 panic 转成 UI 错误提示。
func (w *Workspace) runGuarded(fn func(), tracked bool) {
	if tracked {
		defer w.wg.Done()
	}
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		// panic 可能发生在持有 w.mu 的临界区内，用 TryLock 避免在 recover
		// 路径上把自己锁死；拿不到锁说明锁已泄漏，只能放弃提示。
		if w.mu.TryLock() {
			if tracked {
				// 任务已异常结束，必须把互斥状态复位，否则工作台会永久卡在"忙碌"。
				w.Task = TaskIdle
				w.BusyMessage = ""
				w.Batch.Running = false
				w.batchCancel = nil
				w.convertCancel = nil
			}
			w.ToastMessage = fmt.Sprintf("后台任务异常: %v", r)
			w.ToastIsError = true
			w.ToastSeq++
			w.StatusMessage = w.ToastMessage
			w.StatusIsError = true
			w.mu.Unlock()
		}
		w.notify()
	}()
	fn()
}

// beginTask 在已持锁的前提下尝试占用任务状态；已有任务在跑或正在退出时返回 false。
func (w *Workspace) beginTask(target TaskState) bool {
	if w.closing || w.Task != TaskIdle {
		return false
	}
	w.Task = target
	return true
}

// busyToast 返回"已有任务在运行"的提示文案（需已持锁）。
func (w *Workspace) busyToast() string {
	return "已有任务在运行（" + w.Task.Label() + "），请等待完成或先取消"
}

// Close 取消进行中的后台转换任务并等待它们退出，保证优雅退出。
func (w *Workspace) Close() {
	w.mu.Lock()
	w.closing = true
	if w.batchCancel != nil {
		w.batchCancel()
		w.batchCancel = nil
	}
	if w.convertCancel != nil {
		w.convertCancel()
		w.convertCancel = nil
	}
	w.mu.Unlock()

	// 等任务真正收尾：转换器用 tmp+rename 落盘，提前退出会留下 .easypub-*.tmp。
	w.wg.Wait()
}

// ImportPath 智能导入路径：目录进入批量模式，文件加载并自动识别章节。
func (w *Workspace) ImportPath(path string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		w.SetToast(fmt.Sprintf("无法访问路径: %v", err), true)
		return
	}
	if info.IsDir() {
		w.mu.Lock()
		w.BatchInputDir = path
		if w.BatchOutputDir == "" {
			w.BatchOutputDir = path
		}
		w.ActivePage = "batch"
		w.StatusMessage = "已载入批量目录: " + path
		w.StatusIsError = false
		w.mu.Unlock()
		w.notify()
		return
	}
	w.LoadBookAsync(path)
}

// LoadBookAsync 异步加载 TXT 并自动分章。
func (w *Workspace) LoadBookAsync(path string) {
	w.mu.Lock()
	if !w.beginTask(TaskLoading) {
		if w.closing {
			w.mu.Unlock()
			return
		}
		msg := w.busyToast()
		w.mu.Unlock()
		w.SetToast(msg, true)
		return
	}
	w.BusyMessage = "正在解析文本与识别章节..."
	splitCfg := w.Cfg.Split

	w.startTaskLocked(func() {
		book, err := w.Service.LoadTxtFile(path)
		if err != nil {
			w.mu.Lock()
			w.Task = TaskIdle
			w.BusyMessage = ""
			w.StatusMessage = err.Error()
			w.StatusIsError = true
			w.ToastMessage = err.Error()
			w.ToastIsError = true
			w.ToastSeq++
			w.mu.Unlock()
			w.notify()
			return
		}
		chapters, derr := w.Service.DetectChapters(splitCfg)
		var preview *ChapterPreview
		selectedID := 0
		if derr == nil && len(chapters) > 0 {
			target := defaultPreviewChapter(chapters)
			selectedID = target.ID
			preview, _ = w.Service.GetChapterPreview(target, splitCfg)
		}

		w.mu.Lock()
		w.Task = TaskIdle
		w.BusyMessage = ""
		w.Book = book
		w.ForcedEncoding = ""
		w.Title = book.InferredTitle
		w.OutputPath = ""
		w.LastConvert = nil
		// 换书必须清干净上一本的编辑态，否则旧封面/旧作者/旧筛选会带到新书上。
		w.Cover = nil
		w.Author = ""
		w.EditingChapID = 0
		w.EditingChapTitle = ""
		w.ChapterSearch = ""
		w.OnlyShortChapters = false
		if w.ActivePage == "batch" || w.ActivePage == "settings" {
			w.ActivePage = "overview"
		}
		lossyHint := ""
		if book.LossyDecode {
			lossyHint = "，编码有损：部分字节已被替换"
		}
		if derr != nil {
			w.Chapters = nil
			w.ChaptersVersion++
			w.SelectedChapID = 0
			w.Preview = nil
			w.StatusMessage = fmt.Sprintf("已加载 %s，但分章失败: %v", book.FileName, derr)
			w.StatusIsError = true
			w.ToastMessage = w.StatusMessage
			w.ToastIsError = true
			w.ToastSeq++
		} else {
			w.Chapters = chapters
			w.ChaptersVersion++
			w.SelectedChapID = selectedID
			w.Preview = preview
			w.StatusMessage = fmt.Sprintf("已加载 %s（%s，共 %d 章%s）", book.FileName, book.Encoding, len(chapters), lossyHint)
			w.StatusIsError = book.LossyDecode
			w.ToastMessage = w.StatusMessage
			w.ToastIsError = book.LossyDecode
			w.ToastSeq++
		}
		w.mu.Unlock()
		w.notify()
	})
	w.mu.Unlock()
	w.notify()
}

// ReloadBookEncodingAsync 按指定编码（空字符串表示自动探测）重新解码当前书籍并刷新章节与预览。
func (w *Workspace) ReloadBookEncodingAsync(enc string) {
	w.mu.Lock()
	if w.Book == nil {
		w.mu.Unlock()
		return
	}
	if !w.beginTask(TaskLoading) {
		if w.closing {
			w.mu.Unlock()
			return
		}
		msg := w.busyToast()
		w.mu.Unlock()
		w.SetToast(msg, true)
		return
	}
	prevEnc := w.ForcedEncoding
	prevTitle := w.Title
	splitCfg := w.Cfg.Split
	w.BusyMessage = "正在切换文本编码并重新识别..."
	if enc == "" {
		w.BusyMessage = "正在重新自动探测编码..."
	}

	w.startTaskLocked(func() {
		book, err := w.Service.ReloadEncoding(enc)
		if err != nil {
			w.mu.Lock()
			w.Task = TaskIdle
			w.BusyMessage = ""
			w.ForcedEncoding = prevEnc
			w.StatusMessage = err.Error()
			w.StatusIsError = true
			w.ToastMessage = err.Error()
			w.ToastIsError = true
			w.ToastSeq++
			w.mu.Unlock()
			w.notify()
			return
		}
		chapters, derr := w.Service.DetectChapters(splitCfg)
		var preview *ChapterPreview
		selectedID := 0
		if derr == nil && len(chapters) > 0 {
			target := defaultPreviewChapter(chapters)
			selectedID = target.ID
			preview, _ = w.Service.GetChapterPreview(target, splitCfg)
		}

		w.mu.Lock()
		w.Task = TaskIdle
		w.BusyMessage = ""
		w.Book = book
		w.ForcedEncoding = enc
		w.LastConvert = nil
		if strings.TrimSpace(prevTitle) == "" {
			w.Title = book.InferredTitle
		}
		w.EditingChapID = 0
		w.EditingChapTitle = ""
		if derr != nil {
			w.Chapters = nil
			w.ChaptersVersion++
			w.SelectedChapID = 0
			w.Preview = nil
			w.StatusMessage = fmt.Sprintf("已切换编码为 %s，但分章失败: %v", book.Encoding, derr)
			w.StatusIsError = true
		} else {
			w.Chapters = chapters
			w.ChaptersVersion++
			w.SelectedChapID = selectedID
			w.Preview = preview
			msg := fmt.Sprintf("已按 %s 重新解码（共 %d 章）", book.Encoding, len(chapters))
			if book.LossyDecode {
				msg += "，编码有损：部分字节已被替换"
			}
			w.StatusMessage = msg
			w.StatusIsError = book.LossyDecode
		}
		w.ToastMessage = w.StatusMessage
		w.ToastIsError = w.StatusIsError
		w.ToastSeq++
		w.mu.Unlock()
		w.notify()
	})
	w.mu.Unlock()
	w.notify()
}

// RedetectChaptersAsync 按当前分章参数重新识别章节。
func (w *Workspace) RedetectChaptersAsync() {
	w.mu.Lock()
	if w.Book == nil || w.Task != TaskIdle {
		w.mu.Unlock()
		return
	}
	if !w.beginTask(TaskLoading) {
		w.mu.Unlock()
		return
	}
	w.Cfg.Split.AdditionalReg = parseLines(w.AdditionalRegText)
	splitCfg := w.Cfg.Split
	w.BusyMessage = "正在重新识别章节..."

	w.startTaskLocked(func() {
		chapters, err := w.Service.DetectChapters(splitCfg)
		var preview *ChapterPreview
		selectedID := 0
		if err == nil && len(chapters) > 0 {
			target := defaultPreviewChapter(chapters)
			selectedID = target.ID
			preview, _ = w.Service.GetChapterPreview(target, splitCfg)
		}
		w.mu.Lock()
		w.Task = TaskIdle
		w.BusyMessage = ""
		if err != nil {
			w.StatusMessage = "重新识别失败: " + err.Error()
			w.StatusIsError = true
			w.ToastMessage = w.StatusMessage
			w.ToastIsError = true
			w.ToastSeq++
		} else {
			w.Chapters = chapters
			w.ChaptersVersion++
			w.SelectedChapID = selectedID
			w.Preview = preview
			w.EditingChapID = 0
			w.EditingChapTitle = ""
			w.StatusMessage = fmt.Sprintf("重新识别完成，共 %d 章", len(chapters))
			w.StatusIsError = false
			w.ToastMessage = w.StatusMessage
			w.ToastIsError = false
			w.ToastSeq++
		}
		w.mu.Unlock()
		w.notify()
	})
	w.mu.Unlock()
	w.notify()
}

// SelectChapter 选中章节并刷新预览（调用方未持锁）。
func (w *Workspace) SelectChapter(chapID int) {
	w.mu.Lock()
	var target *ChapterItem
	for i := range w.Chapters {
		if w.Chapters[i].ID == chapID {
			cp := w.Chapters[i]
			target = &cp
			break
		}
	}
	if target == nil {
		w.mu.Unlock()
		return
	}
	w.SelectedChapID = chapID
	if w.EditingChapID != 0 && w.EditingChapID != chapID {
		w.EditingChapID = 0
		w.EditingChapTitle = ""
	}
	splitCfg := w.Cfg.Split
	w.mu.Unlock()

	preview, err := w.Service.GetChapterPreview(*target, splitCfg)
	w.mu.Lock()
	if w.SelectedChapID == chapID {
		if err == nil {
			w.Preview = preview
		} else {
			w.StatusMessage = "预览加载失败: " + err.Error()
			w.StatusIsError = true
		}
	}
	w.mu.Unlock()
	w.notify()
}

// 以下为设置页的字段级 setter。
//
// 设置页原先拷贝整份 AdvancedConfig 后整体写回，会把侧边栏图钉刚改的
// AlwaysOnTop 用旧值还原。改为每个控件只写自己那一个字段，写回前在锁内
// 重读当前配置，互不覆盖。

// SetOutputToSrc 设置"默认输出到源 TXT 所在目录"。
func (w *Workspace) SetOutputToSrc(v bool) {
	w.mu.Lock()
	w.Cfg.Advanced.OutputToSrc = v
	w.mu.Unlock()
}

// SetOutputFolder 设置默认输出目录。
func (w *Workspace) SetOutputFolder(dir string) {
	w.mu.Lock()
	w.Cfg.Advanced.OutputFolder = strings.TrimSpace(dir)
	w.mu.Unlock()
}

// SetEnableMobi 设置是否同时生成 MOBI。
func (w *Workspace) SetEnableMobi(v bool) {
	w.mu.Lock()
	w.Cfg.Advanced.EnableMobi = v
	w.mu.Unlock()
}

// SetKindleGenCompress 设置 MOBI 压缩级别（0=不压缩 / 1=PalmDOC / 2=HUFF-CDIC）。
func (w *Workspace) SetKindleGenCompress(v int) {
	w.mu.Lock()
	w.Cfg.Advanced.KindleGenCompress = v
	w.mu.Unlock()
}

// SetAlwaysOnTop 设置窗口置顶，供设置页开关与侧边栏图钉共用。
func (w *Workspace) SetAlwaysOnTop(v bool) {
	w.mu.Lock()
	w.Cfg.Advanced.AlwaysOnTop = v
	w.mu.Unlock()
}

// SetShortChapThreshold 设置短章筛选的字数阈值。
func (w *Workspace) SetShortChapThreshold(v int) {
	if v < 50 {
		v = 50
	}
	w.mu.Lock()
	w.ShortChapThreshold = v
	w.mu.Unlock()
}

// defaultPreviewChapter 优先选择首个带章节标题的正文章节，避免带 2 行无标题卷前段时首屏只展示书名作者。
func defaultPreviewChapter(chapters []ChapterItem) ChapterItem {
	for _, ch := range chapters {
		if ch.State == "normal" && strings.TrimSpace(ch.Title) != "" && ch.CharCount > 0 {
			return ch
		}
	}
	for _, ch := range chapters {
		if ch.State == "normal" && ch.CharCount > 0 {
			return ch
		}
	}
	return chapters[0]
}

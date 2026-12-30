package desktop

import (
	"fmt"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
	"github.com/oneo-me/onevra/source/shells/plain"
)

const (
	PageOverview = "overview"
	PageChapters = "chapters"
	PageStyle    = "style"
	PageBatch    = "batch"
	PageSettings = "settings"
)

// AppUI 持有方向 C（澄明单轨流）顶栏单轨工作台的布局参数、控件状态与窗口引用。
type AppUI struct {
	WS  *Workspace
	Win *mygo.Window

	chaptersSplitWidth float32

	chapterListState components.ListState
	selectedChapIdx  int
	batchListState   components.ListState

	// 章节筛选缓存：避免长篇数千章时每帧全量拷贝与重复筛选。
	chapFilterVer       uint64
	chapFilterQuery     string
	chapFilterOnlyShort bool
	chapFilterThreshold int
	chapFilterValid     bool
	chapFilterCache     []ChapterItem

	// 顶栏三步流程导航索引（供 ui.TabsBase 复用）与窄窗章节页视图切换（0=章节目录, 1=正文阅读）
	flowTabIdx      int
	previewModeTab  int // 0=排版预览, 1=原始行号
	compactChapView int

	mu          sync.Mutex
	coverPath   string
	coverBitmap *ui.Bitmap

	lastToastSeq int
	darkMode     bool
}

// NewAppUI 创建 Native UI 视图控制器。
func NewAppUI(ws *Workspace) *AppUI {
	return &AppUI{
		WS:                 ws,
		chaptersSplitWidth: 280,
		selectedChapIdx:    -1,
	}
}

// AttachWindow 绑定主窗口并挂载拖放与关闭生命周期。
func (a *AppUI) AttachWindow(win *mygo.Window) {
	a.Win = win
	a.WS.Lock()
	alwaysOnTop := a.WS.Cfg.Advanced.AlwaysOnTop
	a.WS.Unlock()
	if alwaysOnTop {
		win.SetAlwaysOnTop(true)
	}

	win.OnFileDrop(func(e *mygo.FileDropEvent) {
		if len(e.Paths) == 0 {
			return
		}
		a.WS.ImportPath(e.Paths[0])
	})

	win.OnClosed(func() {
		a.WS.Close()
		mygo.App.Quit()
	})
}

// Invalidate 通知窗口重绘并同步任务栏进度条。
func (a *AppUI) Invalidate() {
	if a.Win == nil {
		return
	}
	a.WS.Lock()
	task := a.WS.Task
	done := a.WS.Batch.Done
	total := a.WS.Batch.Total
	a.WS.Unlock()

	if task == TaskBatch && total > 0 {
		a.Win.SetProgressBar(mygo.ProgressBar{
			State: mygo.ProgressNormal,
			Value: float64(done) / float64(total),
		})
	} else if task.Busy() {
		a.Win.SetProgressBar(mygo.ProgressBar{State: mygo.ProgressIndeterminate})
	} else {
		a.Win.SetProgressBar(mygo.ProgressBar{State: mygo.ProgressNone})
	}
	a.Win.Invalidate()
}

// BuildHeaderLeading 渲染顶栏左侧品牌标识与当前文件名（窄窗下自动收缩并避免挤压右侧按钮）。
func (a *AppUI) BuildHeaderLeading(c *ui.Context) {
	th := c.Theme()
	lm := currentLayout(c)

	a.WS.Lock()
	book := a.WS.Book
	a.WS.Unlock()

	showFileName := book != nil && lm.WinW >= 620
	var fileMaxW float32 = 280
	switch {
	case lm.WinW < 760:
		fileMaxW = 110
	case lm.WinW < 920:
		fileMaxW = 180
	}

	ui.Row(c).FillWidth().FillHeight().AlignItems(ui.Center).Gap(8).PaddingLeft(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Shrink(1).MinWidth(0).Children(func() {
			if bmp := AppIconBitmap(); bmp != nil {
				components.Image(c, bmp).Width(24).Height(24).Fit(ui.Contain).Shrink(0)
			} else {
				ft := FolioTokens(th.Dark)
				ui.Row(c).Width(24).Height(24).Center().
					Background(th.Surface).Border(1, ft.BorderStrong).Radius(6).Shrink(0).Children(func() {
					components.Icon(c, lucide.Book()).Width(14).Height(14).TextColor(ft.AccentMark)
				})
			}
			ui.Text(c, "EasyPub").FontSize(15).FontWeight(600).TextColor(th.Text).SingleLine().Shrink(0)
			if showFileName {
				ui.Text(c, "·").FontSize(14).TextColor(th.TextMuted).SingleLine().Shrink(0)
				ui.Text(c, book.FileName).FontSize(13.5).TextColor(th.TextMuted).
					SingleLine().MaxWidth(fileMaxW).Shrink(1).TruncateMiddle()
			}
		})
	})
}

// BuildFlowNavBar 渲染紧贴顶栏下方的大号三步流程导航条（宽/中窗居中，窄窗三等分铺满）。
func (a *AppUI) BuildFlowNavBar(c *ui.Context) {
	th := c.Theme()
	lm := currentLayout(c)

	a.WS.Lock()
	active := a.WS.ActivePage
	chapCount := 0
	for _, ch := range a.WS.Chapters {
		if ch.State == "normal" {
			chapCount++
		}
	}
	a.WS.Unlock()

	flowPages := []string{PageOverview, PageChapters, PageStyle}
	hasActiveFlow := false
	for i, p := range flowPages {
		if active == p {
			a.flowTabIdx = i
			hasActiveFlow = true
			break
		}
	}
	countLabel := ""
	if chapCount > 0 {
		countLabel = fmt.Sprintf("%d", chapCount)
	}
	flowItems := []folioTabItem{
		{StepNum: "1", Label: "概览"},
		{StepNum: "2", Label: "章节", Meta: countLabel},
		{StepNum: "3", Label: "排版"},
	}

	opts := folioTabsOptions{
		HasActive:    hasActiveFlow,
		ItemHeight:   38,
		PadX:         24,
		MinItemWidth: 118,
		FontSize:     15.5,
		StepFontSize: 14.5,
		MetaFontSize: 13,
		TrackPad:     4,
		Gap:          6,
		TrackRadius:  10,
		ItemRadius:   7,
		FillWidth:    false,
	}
	if lm.FillFlowNav() {
		opts.PadX = 12
		opts.MinItemWidth = 0
		opts.FontSize = 14.5
		opts.StepFontSize = 13.5
		opts.MetaFontSize = 12.5
		opts.TrackPad = 3
		opts.Gap = 4
		opts.TrackRadius = 9
		opts.ItemRadius = 7
		opts.FillWidth = true
	}

	ui.Row(c).FillWidth().Height(58).Shrink(0).PaddingX(lm.PagePad()).
		AlignItems(ui.Center).Justify(ui.Center).
		Background(th.Surface).BorderWidth(0, 0, 1, 0).BorderColor(th.Border).Children(func() {
		if nextIdx, ok := folioSegmentedTabsWithOptions(c, &a.flowTabIdx, opts, flowItems); ok {
			if nextIdx >= 0 && nextIdx < len(flowPages) {
				a.setActivePage(flowPages[nextIdx])
			}
		}
	})
}

// BuildHeaderActions 渲染顶栏右侧次级工具图标与全局唯一主按钮。
func (a *AppUI) BuildHeaderActions(c *ui.Context) {
	th := c.Theme()
	lm := currentLayout(c)

	a.WS.Lock()
	active := a.WS.ActivePage
	book := a.WS.Book
	task := a.WS.Task
	onTop := a.WS.Cfg.Advanced.AlwaysOnTop
	a.WS.Unlock()

	busy := task.Busy()
	batchRunning := task == TaskBatch

	var rowGap float32 = 4
	var padRight float32 = 8
	var divMargin float32 = 4
	if lm.NarrowHeader() {
		rowGap = 2
		padRight = 4
		divMargin = 2
	}

	ui.Row(c).AlignItems(ui.Center).Gap(rowGap).PaddingRight(padRight).Children(func() {
		// 批量转换入口（次级图标，运行中带状态点）
		batchTip := "批量转换"
		if batchRunning {
			batchTip = "批量转换（运行中）"
		}
		if a.folioHeaderIconBtn(c, lucide.Layers(), batchTip, active == PageBatch, batchRunning).Clicked() {
			a.setActivePage(PageBatch)
		}

		// 偏好设置入口
		if a.folioHeaderIconBtn(c, lucide.Settings(), "偏好设置", active == PageSettings, false).Clicked() {
			a.setActivePage(PageSettings)
		}

		// 窗口置顶
		pinIcon := lucide.Pin()
		pinTip := "窗口置顶"
		if onTop {
			pinIcon = lucide.PinOff()
			pinTip = "取消置顶"
		}
		if a.folioHeaderIconBtn(c, pinIcon, pinTip, onTop, false).Clicked() {
			next := !onTop
			a.WS.SetAlwaysOnTop(next)
			if a.Win != nil {
				a.Win.SetAlwaysOnTop(next)
			}
		}

		// 明暗主题切换
		themeIcon := lucide.Moon()
		themeTip := "切换深色模式"
		if a.darkMode {
			themeIcon = lucide.Sun()
			themeTip = "切换浅色模式"
		}
		if a.folioHeaderIconBtn(c, themeIcon, themeTip, false, false).Clicked() {
			a.darkMode = !a.darkMode
			if a.darkMode {
				mygo.Theme.SetSource(mygo.ThemeDark)
			} else {
				mygo.Theme.SetSource(mygo.ThemeLight)
			}
		}

		// 细线分隔
		ui.Box(c).Width(1).Height(16).MarginX(divMargin).Background(th.Border).Shrink(0)

		// 次级导入按钮
		if components.Button(c, "导入", components.ButtonOutline).Height(30).PaddingX(11).FontSize(13).Disabled(busy).Clicked() {
			a.pickTxtFileAsync()
		}

		// 全屏唯一主操作：生成 EPUB + 快捷键帽（窄窗收束文案与隐藏键帽）
		convLabel := "生成 EPUB"
		if busy {
			convLabel = "处理中..."
		} else if lm.CompactHeaderAction() {
			convLabel = "生成"
		}
		keycap := exportShortcutLabel()
		if lm.NarrowHeader() {
			keycap = ""
		}
		disabled := book == nil || busy
		if folioPrimaryButton(c, convLabel, 30, 12, 13, disabled, keycap).Clicked() {
			a.WS.StartConvertAsync()
		}
	})
}

func (a *AppUI) folioHeaderIconBtn(c *ui.Context, icon *ui.SVG, tip string, active bool, showDot bool) ui.Element {
	th := c.Theme()
	ft := FolioTokens(th.Dark)

	b := ui.ButtonBase(c).Width(28).Height(28).Radius(6).Label(tip).Center()
	bg := ui.Color{}
	fg := th.TextMuted
	if active {
		bg = ft.AccentSoft
		fg = ft.AccentMark
	} else if b.Pressed() {
		bg = th.SurfacePressed
		fg = th.Text
	} else if b.Hovered() {
		bg = ft.Raised
		fg = th.Text
	}
	b.Background(bg).Children(func() {
		components.Icon(c, icon).Width(16).Height(16).TextColor(fg)
		if showDot {
			ui.Box(c).Absolute().Top(4).Right(4).Width(5).Height(5).Radius(3).Background(ft.AccentMark)
		}
	})
	components.Tooltip(c, b, tip)
	return b
}

// BuildContent 渲染顶栏纸面背景、主内容画布、全局快捷键与弹窗。
func (a *AppUI) BuildContent(c *ui.Context) {
	a.flushPendingToast(c)
	a.registerShortcuts(c)

	th := c.Theme()
	a.WS.Lock()
	active := a.WS.ActivePage
	a.WS.Unlock()

	headerH := plain.HeaderHeight(c)
	ui.Column(c).Fill().Background(th.Background).Children(func() {
		// 顶栏实体 Surface 衬底 + 1px 底部分隔细线
		ui.Box(c).FillWidth().Height(headerH).Shrink(0).
			Background(th.Surface).BorderWidth(0, 0, 1, 0).BorderColor(th.Border)

		// 独立大号三步流程导航栏（宽/中窗居中，窄窗三等分铺满）
		a.BuildFlowNavBar(c)

		ui.Box(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			switch active {
			case PageChapters:
				a.viewChaptersPage(c)
			case PageStyle:
				a.viewStylePage(c)
			case PageBatch:
				a.viewBatchPage(c)
			case PageSettings:
				a.viewSettingsPage(c)
			default:
				a.viewOverviewPage(c)
			}
		})
	})

	a.viewInsertChapterDialog(c)
	a.viewSplitRuleDialog(c)
}

func (a *AppUI) registerShortcuts(c *ui.Context) {
	c.OnWindowShortcut(ui.Cmd, ui.KeyE, func() {
		a.WS.Lock()
		canConvert := a.WS.Book != nil && !a.WS.Task.Busy()
		a.WS.Unlock()
		if canConvert {
			a.WS.StartConvertAsync()
		}
	})
	c.OnWindowShortcut(0, ui.KeyF2, func() {
		a.WS.Lock()
		if a.WS.ActivePage == PageChapters && a.WS.SelectedChapID != 0 {
			filtered := filterChapters(a.WS.Chapters, a.WS.ChapterSearch, a.WS.OnlyShortChapters, a.WS.ShortChapThreshold)
			// 仅当选中章节在当前筛选结果内可见时才进入行内重命名；若旧编辑态已不在可见列表则先清除。
			editingVisible := false
			var target *ChapterItem
			for i := range filtered {
				if filtered[i].ID == a.WS.EditingChapID {
					editingVisible = true
				}
				if filtered[i].ID == a.WS.SelectedChapID {
					cp := filtered[i]
					target = &cp
				}
			}
			if !editingVisible {
				a.WS.EditingChapID = 0
				a.WS.EditingChapTitle = ""
			}
			if a.WS.EditingChapID == 0 && target != nil {
				a.WS.EditingChapID = target.ID
				a.WS.EditingChapTitle = target.Title
			}
		}
		a.WS.Unlock()
	})
	c.OnWindowShortcut(0, ui.KeyEscape, func() {
		a.WS.Lock()
		if a.WS.EditingChapID != 0 {
			a.WS.EditingChapID = 0
			a.WS.EditingChapTitle = ""
		}
		a.WS.Unlock()
	})
	c.OnWindowShortcut(ui.Cmd, ui.Key1, func() { a.setActivePage(PageOverview) })
	c.OnWindowShortcut(ui.Cmd, ui.Key2, func() { a.setActivePage(PageChapters) })
	c.OnWindowShortcut(ui.Cmd, ui.Key3, func() { a.setActivePage(PageStyle) })
}

func (a *AppUI) setActivePage(page string) {
	a.WS.Lock()
	a.WS.ActivePage = page
	if page != PageChapters && a.WS.EditingChapID != 0 {
		a.WS.EditingChapID = 0
		a.WS.EditingChapTitle = ""
	}
	a.WS.Unlock()
}

func (a *AppUI) flushPendingToast(c *ui.Context) {
	a.WS.Lock()
	seq := a.WS.ToastSeq
	msg := a.WS.ToastMessage
	isErr := a.WS.ToastIsError
	a.WS.Unlock()

	if seq == a.lastToastSeq || msg == "" {
		return
	}
	a.lastToastSeq = seq
	toastType := components.ToastSuccess
	if isErr {
		toastType = components.ToastError
	}
	c.AddToast(ui.Toast{
		ID:    "easypub-status",
		Title: msg,
		Type:  toastType,
	})
}

func (a *AppUI) saveCurrentConfig() {
	a.WS.Lock()
	a.WS.Cfg.Split.AdditionalReg = parseLines(a.WS.AdditionalRegText)
	cfg := a.WS.Cfg
	a.WS.Unlock()

	if err := a.WS.Service.SaveConfig(cfg); err != nil {
		a.WS.SetToast("保存配置失败: "+err.Error(), true)
		return
	}
	a.WS.SetToast("配置已保存到 config.xml", false)
}

func (a *AppUI) coverImageSource() *ui.Bitmap {
	a.WS.Lock()
	cover := a.WS.Cover
	a.WS.Unlock()

	a.mu.Lock()
	defer a.mu.Unlock()

	if cover == nil {
		a.coverPath = ""
		a.coverBitmap = nil
		return nil
	}
	if a.coverPath == cover.Path && a.coverBitmap != nil {
		return a.coverBitmap
	}
	var bmp *ui.Bitmap
	if cover.Image != nil {
		bmp = ui.NewBitmap(cover.Image)
	} else if len(cover.Raw) > 0 {
		if b, err := ui.DecodeBitmapScaled(cover.Raw, 512); err == nil {
			bmp = b
		}
	}
	a.coverPath = cover.Path
	a.coverBitmap = bmp
	return bmp
}

func sectionLabel(c *ui.Context, text string) {
	th := c.Theme()
	ui.Text(c, text).FontSize(15).FontWeight(500).TextColor(th.Text)
}

func fieldRow(c *ui.Context, label string, content func()) {
	th := c.Theme()
	ft := FolioTokens(th.Dark)
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(ft.Secondary)
		content()
	})
}

func fieldRowWithHint(c *ui.Context, label, hint string, content func()) {
	th := c.Theme()
	ft := FolioTokens(th.Dark)
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			ui.Text(c, label).FontSize(13).TextColor(ft.Secondary)
			if hint != "" {
				ui.Text(c, hint).FontSize(12.5).TextColor(th.TextMuted)
			}
		})
		content()
	})
}

func styleTextAlign(v int) ui.Align {
	switch v {
	case 2:
		return ui.Center
	case 3:
		return ui.End
	default:
		return ui.Start
	}
}

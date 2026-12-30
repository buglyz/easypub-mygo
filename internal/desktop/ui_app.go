package desktop

import (
	"fmt"
	"runtime"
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

	previewModeTab int // 0=排版预览, 1=原始行号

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

// BuildHeaderLeading 渲染顶栏左侧品牌标识、当前文件名与相对整窗居中的三步流程导航。
func (a *AppUI) BuildHeaderLeading(c *ui.Context) {
	th := c.Theme()
	ft := FolioTokens(th.Dark)

	a.WS.Lock()
	active := a.WS.ActivePage
	book := a.WS.Book
	chapCount := 0
	for _, ch := range a.WS.Chapters {
		if ch.State == "normal" {
			chapCount++
		}
	}
	a.WS.Unlock()

	// 计算相对整窗居中所需的右侧补偿：plain.Shell 将 HeaderLeading 放在 HeaderActions 与窗口按钮左侧，
	// 常规/大窗下根据整窗宽度抵消右侧占位，让三步分段导航精确居中；小窗不足空间时自动退回均分占位避免重叠。
	winW, _ := c.Size()
	var rightReserve float32 = 304
	if runtime.GOOS == "windows" {
		rightReserve = 420
	}
	const navEstimate float32 = 220
	const brandMinClear float32 = 228
	rightGap := winW/2 - rightReserve - navEstimate/2
	canTrueCenter := winW > 0 && rightGap >= 16 && (winW/2-navEstimate/2) >= brandMinClear

	ui.Row(c).FillWidth().FillHeight().AlignItems(ui.Center).Gap(12).PaddingLeft(8).Children(func() {
		// 左侧：平面装帧标 + 产品名 + 当前文件名（严格单行中间省略）
		ui.Row(c).AlignItems(ui.Center).Gap(8).Shrink(1).MinWidth(0).Children(func() {
			ui.Row(c).Width(24).Height(24).Center().
				Background(th.Surface).Border(1, ft.BorderStrong).Radius(6).Shrink(0).Children(func() {
				components.Icon(c, lucide.Book()).Width(14).Height(14).TextColor(ft.AccentMark)
			})
			ui.Text(c, "EasyPub").FontSize(14).FontWeight(600).TextColor(th.Text).SingleLine().Shrink(0)
			if book != nil {
				ui.Text(c, "·").FontSize(13).TextColor(th.TextMuted).SingleLine().Shrink(0)
				ui.Text(c, book.FileName).FontSize(12.5).TextColor(th.TextMuted).
					SingleLine().MaxWidth(150).Shrink(1).TruncateMiddle()
			}
		})

		ui.Spacer(c)

		// 中央：单行三步流程分段导航（1 概览 / 2 章节 / 3 排版）
		ui.Row(c).AlignItems(ui.Center).Gap(4).Padding(3).
			Background(ft.Raised).Border(1, th.Border).Radius(8).Shrink(0).Children(func() {
			a.folioStepButton(c, "1", "概览", "", active == PageOverview, PageOverview)
			countLabel := ""
			if chapCount > 0 {
				countLabel = fmt.Sprintf("%d", chapCount)
			}
			a.folioStepButton(c, "2", "章节", countLabel, active == PageChapters, PageChapters)
			a.folioStepButton(c, "3", "排版", "", active == PageStyle, PageStyle)
		})

		if canTrueCenter {
			ui.Box(c).Width(rightGap).Shrink(0)
		} else {
			ui.Spacer(c)
		}
	})
}

func (a *AppUI) folioStepButton(c *ui.Context, stepNum, label, meta string, active bool, targetPage string) {
	th := c.Theme()
	ft := FolioTokens(th.Dark)

	b := ui.ButtonBase(c).Height(28).PaddingX(12).Radius(6).Label(stepNum + " " + label)
	bg := ui.Color{}
	if active {
		bg = th.Surface
	} else if b.Pressed() {
		bg = th.SurfacePressed
	} else if b.Hovered() {
		bg = th.SurfaceHover
	}
	border := ui.Color{}
	if active {
		border = th.Border
	}
	b.Background(bg).Border(1, border).AlignItems(ui.Center).Gap(6).Children(func() {
		numColor := th.TextMuted
		if active {
			numColor = ft.AccentMark
		}
		ui.Text(c, stepNum).Font(folioMonoFont).FontSize(11).FontFeatures("tnum").TextColor(numColor).SingleLine()

		lblColor := ft.Secondary
		weight := 400
		if active {
			lblColor = th.Text
			weight = 500
		}
		ui.Text(c, label).FontSize(12.5).FontWeight(weight).TextColor(lblColor).SingleLine()

		if meta != "" {
			ui.Text(c, meta).Font(folioMonoFont).FontSize(11).FontFeatures("tnum").TextColor(th.TextMuted).SingleLine()
		}
	})
	if b.Clicked() {
		a.setActivePage(targetPage)
	}
}

// BuildHeaderActions 渲染顶栏右侧次级工具图标与全局唯一主按钮。
func (a *AppUI) BuildHeaderActions(c *ui.Context) {
	th := c.Theme()
	ft := FolioTokens(th.Dark)

	a.WS.Lock()
	active := a.WS.ActivePage
	book := a.WS.Book
	task := a.WS.Task
	onTop := a.WS.Cfg.Advanced.AlwaysOnTop
	a.WS.Unlock()

	busy := task.Busy()
	batchRunning := task == TaskBatch

	ui.Row(c).AlignItems(ui.Center).Gap(4).PaddingRight(8).Children(func() {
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
		ui.Box(c).Width(1).Height(16).MarginX(4).Background(th.Border).Shrink(0)

		// 次级导入按钮
		if components.Button(c, "导入", components.ButtonOutline).Height(28).PaddingX(10).FontSize(12).Disabled(busy).Clicked() {
			a.pickTxtFileAsync()
		}

		// 全屏唯一主操作：生成 EPUB + 快捷键帽
		// 禁用态使用清晰的石墨低对比面 + 静默边框与可读文字，避免暗色下象牙白被压暗后出现灰底暗字。
		convLabel := "生成 EPUB"
		if busy {
			convLabel = "处理中..."
		}
		disabled := book == nil || busy
		if disabled {
			ui.ButtonBase(c).Label(convLabel).Height(28).PaddingX(10).Radius(th.Radius).
				Background(ft.Raised).Border(1, th.Border).
				AlignItems(ui.Center).Justify(ui.Center).Disabled(true).Children(func() {
				ui.Text(c, convLabel).FontSize(12).FontWeight(500).TextColor(th.TextMuted).SingleLine()
			})
		} else {
			primaryBtn := components.Button(c, "", components.ButtonPrimary).
				Label(convLabel).Height(28).PaddingX(10).Gap(6)
			primaryBtn.Children(func() {
				ui.Text(c, convLabel).FontSize(12).FontWeight(500).TextColor(th.AccentText).SingleLine()
				renderKeycap(c, exportShortcutLabel(), true)
			})
			if primaryBtn.Clicked() {
				a.WS.StartConvertAsync()
			}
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
		if a.WS.ActivePage == PageChapters && a.WS.EditingChapID == 0 && a.WS.SelectedChapID != 0 {
			for _, ch := range a.WS.Chapters {
				if ch.ID == a.WS.SelectedChapID {
					a.WS.EditingChapID = ch.ID
					a.WS.EditingChapTitle = ch.Title
					break
				}
			}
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
	ui.Text(c, text).FontSize(14).FontWeight(500).TextColor(th.Text)
}

func fieldRow(c *ui.Context, label string, content func()) {
	th := c.Theme()
	ft := FolioTokens(th.Dark)
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(ft.Secondary)
		content()
	})
}

func fieldRowWithHint(c *ui.Context, label, hint string, content func()) {
	th := c.Theme()
	ft := FolioTokens(th.Dark)
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			ui.Text(c, label).FontSize(12).TextColor(ft.Secondary)
			if hint != "" {
				ui.Text(c, hint).FontSize(11.5).TextColor(th.TextMuted)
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

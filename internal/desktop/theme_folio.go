package desktop

import (
	"runtime"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
)

// FolioPalette 保存方向 C（澄明单轨流）在 Onevra 标准 ui.Theme 之外的补充材质令牌：
// - 主按钮沿用 ui.Theme.Accent（浅色墨黑 #171717 / 深色象牙白 #ededed）；
// - 印红/暖陶强调色（#bd481b / #ed986e）仅用于步骤序数、装帧压线与焦点轮廓；
// - 全部告警/错误/静默前景色在其对应浅/暗底面均满足 WCAG AA ≥ 4.5:1 对比度。
type FolioPalette struct {
	Raised       ui.Color
	Secondary    ui.Color
	BorderStrong ui.Color
	AccentMark   ui.Color
	AccentSoft   ui.Color
	Paper        ui.Color
	CoverBg      ui.Color
	CoverSpine   ui.Color
	SuccessSoft  ui.Color
	WarningSoft  ui.Color
	DangerSoft   ui.Color
}

// FolioTokens 返回当前明暗模式对应的方向 C 扩展令牌。
func FolioTokens(dark bool) FolioPalette {
	if dark {
		return FolioPalette{
			Raised:       ui.Hex("#232325"),
			Secondary:    ui.Hex("#a1a1a6"),
			BorderStrong: ui.RGBA(237, 237, 237, 0.16),
			AccentMark:   ui.Hex("#ed986e"),
			AccentSoft:   ui.RGBA(237, 152, 110, 0.14),
			Paper:        ui.Hex("#19191b"),
			CoverBg:      ui.Hex("#1e1e21"),
			CoverSpine:   ui.RGBA(0, 0, 0, 0.35),
			SuccessSoft:  ui.RGBA(76, 195, 138, 0.12),
			WarningSoft:  ui.RGBA(230, 181, 103, 0.12),
			DangerSoft:   ui.RGBA(248, 113, 113, 0.12),
		}
	}
	return FolioPalette{
		Raised:       ui.Hex("#f4f4f5"),
		Secondary:    ui.Hex("#525252"),
		BorderStrong: ui.RGBA(23, 23, 23, 0.16),
		AccentMark:   ui.Hex("#bd481b"),
		AccentSoft:   ui.RGBA(189, 72, 27, 0.09),
		Paper:        ui.Hex("#ffffff"),
		CoverBg:      ui.Hex("#f6f6f7"),
		CoverSpine:   ui.RGBA(23, 23, 23, 0.06),
		SuccessSoft:  ui.RGBA(22, 163, 74, 0.09),
		WarningSoft:  ui.RGBA(146, 64, 14, 0.09),
		DangerSoft:   ui.RGBA(185, 28, 28, 0.08),
	}
}

// ClearFolioPalette 构造方向 C（澄明单轨流）的标准 ui.Theme。
// 统一将基准字号收束至 13px、间距基数 3.5，使 Onevra 原生控件与标题/标签层级及高度严丝合缝。
func ClearFolioPalette(dark bool) *ui.Theme {
	if dark {
		t := ui.DarkTheme()
		t.Dark = true
		t.FontSize = 14
		t.Spacing = 3.5
		t.Background = ui.Hex("#141415")
		t.Surface = ui.Hex("#19191b")
		t.SurfaceHover = ui.Hex("#232325")
		t.SurfacePressed = ui.Hex("#2c2c2f")
		t.Border = ui.Hex("#28282c")
		t.Text = ui.Hex("#ededed")
		t.TextMuted = ui.Hex("#96969d") // 在 #232325 上对比度 5.34:1 (WCAG AA)
		// 暗色主按钮采用象牙白底深字，克制且高对比。
		t.Accent = ui.Hex("#ededed")
		t.AccentHover = ui.Hex("#ffffff")
		t.AccentPressed = ui.Hex("#d4d4d8")
		t.AccentText = ui.Hex("#141415")
		t.Success = ui.Hex("#4cc38a")
		t.Warning = ui.Hex("#e6b567") // 在 WarningSoft 上对比度 7.34:1
		t.Danger = ui.Hex("#f87171")  // 在 DangerSoft 上对比度 5.33:1
		t.Selection = ui.RGBA(237, 152, 110, 0.24)
		t.Focus = ui.RGBA(237, 152, 110, 0.80)
		t.Scrollbar = t.Text.Alpha(0.32)
		t.Radius = 8
		return t
	}

	t := ui.LightTheme()
	t.FontSize = 14
	t.Spacing = 3.5
	t.Background = ui.Hex("#fafafa")
	t.Surface = ui.Hex("#ffffff")
	t.SurfaceHover = ui.Hex("#f4f4f5")
	t.SurfacePressed = ui.Hex("#e9e9ec")
	t.Border = ui.Hex("#e5e5e7")
	t.Text = ui.Hex("#171717")
	t.TextMuted = ui.Hex("#636369") // 在 #f4f4f5 上对比度 5.43:1 (WCAG AA)
	// 浅色主按钮采用纯墨黑底白字，与纸面形成清晰主次。
	t.Accent = ui.Hex("#171717")
	t.AccentHover = ui.Hex("#2e2e2e")
	t.AccentPressed = ui.Hex("#0a0a0a")
	t.AccentText = ui.Hex("#ffffff")
	t.Success = ui.Hex("#16a34a")
	t.Warning = ui.Hex("#92400e") // 在 WarningSoft 上对比度 6.17:1
	t.Danger = ui.Hex("#b91c1c")  // 在 DangerSoft 上对比度 5.66:1
	t.Selection = ui.RGBA(189, 72, 27, 0.16)
	t.Focus = ui.RGBA(189, 72, 27, 0.65)
	t.Scrollbar = t.Text.Alpha(0.26)
	t.Radius = 8
	return t
}

// ClearFolioTheme 适配 Onevra ShellOptions.Theme，保留方向 C 统一的 13px 基准字号体系，
// 避免系统 TextScale 单独放大原生控件字号而与页面显式标题/按钮/定高控件产生层级倒挂。
func ClearFolioTheme(c *ui.Context) *ui.Theme {
	t := ClearFolioPalette(c.Theme().Dark)
	p := c.Preferences()
	if p.HighContrast {
		t.Border = t.Border.Mix(t.Text, 0.45)
		t.TextMuted = t.TextMuted.Mix(t.Text, 0.4)
		t.Focus.A = 255
		t.Scrollbar = t.Scrollbar.Alpha(1.6)
	}
	return t
}

// ApplyClearFolioTheme 供无头渲染测试或非 Shell 窗口安装方向 C 主题。
func ApplyClearFolioTheme(c *ui.Context) {
	c.SetTheme(ClearFolioTheme(c))
}

const (
	folioSerifFont = "Songti SC, Noto Serif SC, STSong, SimSun, Georgia, Times New Roman, serif"
	folioMonoFont  = "JetBrains Mono, Cascadia Mono, SFMono-Regular, Consolas, monospace"
)

func exportShortcutLabel() string {
	if runtime.GOOS == "darwin" {
		return "⌘E"
	}
	return "Ctrl+E"
}

// renderKeycap 渲染方向 C 标志性的克制快捷键帽，全部色值由主题令牌派生。
func renderKeycap(c *ui.Context, text string, onPrimary bool) {
	th := c.Theme()
	ft := FolioTokens(th.Dark)
	bg := ft.Raised
	border := ft.BorderStrong
	fg := th.TextMuted
	if onPrimary {
		bg = th.AccentText.Alpha(0.14)
		border = th.AccentText.Alpha(0.24)
		fg = th.AccentText
	}
	ui.Row(c).Height(20).PaddingX(5).AlignItems(ui.Center).Justify(ui.Center).
		Background(bg).Border(1, border).Radius(4).Children(func() {
		ui.Text(c, text).Font(folioMonoFont).FontSize(11.5).FontFeatures("tnum").TextColor(fg).SingleLine()
	})
}

// renderStatusDot 渲染 6px 实心语义状态点。
func renderStatusDot(c *ui.Context, color ui.Color) {
	ui.Box(c).Width(6).Height(6).Radius(3).Background(color).Shrink(0)
}

// folioSwitch 渲染方向 C 紧凑高对比开关：保留 MyGo 原生 SwitchBase 键盘与无障碍能力，
// 暗色开启态以象牙白轨道配深墨滑块（#ededed + #141415），彻底消除白叠白问题。
func folioSwitch(c *ui.Context, on *bool, label string) ui.Element {
	th := c.Theme()
	ft := FolioTokens(th.Dark)

	var sw ui.Element
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		const (
			trackW float32 = 36
			trackH float32 = 20
			inset  float32 = 2
			knobSz float32 = 16
		)
		travel := trackW - 2*inset - knobSz

		sw = ui.SwitchBase(c, on).Size(trackW, trackH).Radius(trackH / 2).Label(label)
		pos := sw.AnimateTo("folio-knob", boolToFloat(*on), ui.Animation{
			Duration: 160 * time.Millisecond,
			Ease:     ui.EaseInOut,
		})

		offTrack := th.Border.Mix(th.Text, 0.18)
		onTrack := th.Accent
		trackColor := offTrack.Mix(onTrack, pos)

		var offKnob, onKnob ui.Color
		if th.Dark {
			offKnob = ft.Secondary
			onKnob = th.AccentText
		} else {
			offKnob = th.Surface
			onKnob = th.AccentText
		}
		knobColor := offKnob.Mix(onKnob, pos)

		sw.Background(trackColor).Draw(func(p *ui.Painter, r ui.Rect) {
			kx := r.X + inset + pos*travel
			ky := r.Y + inset
			p.Fill(ui.Rect{X: kx, Y: ky, W: knobSz, H: knobSz}, knobColor, knobSz/2)
		})

		if label != "" {
			lbl := ui.Text(c, label).FontSize(14).TextColor(th.Text).SingleLine()
			if lbl.Clicked() {
				*on = !*on
				sw.SetChanged()
			}
		}
	})
	return sw
}

// folioTabItem 描述基于 ui.TabsBase 的分段选项卡项。
type folioTabItem struct {
	StepNum string
	Label   string
	Meta    string
}

// folioTabsOptions 控制基于 ui.TabsBase 的分段导航尺寸、间距与铺满方式。
type folioTabsOptions struct {
	HasActive    bool
	ItemHeight   float32
	PadX         float32
	MinItemWidth float32
	FontSize     float32
	StepFontSize float32
	MetaFontSize float32
	TrackPad     float32
	Gap          float32
	TrackRadius  float32
	ItemRadius   float32
	FillWidth    bool
}

// folioSegmentedTabsWithOptions 基于 MyGo 原生 ui.TabsBase 渲染方向 C 矩形嵌套圆角分段器，
// 完整保留 RoleTabList/RoleTab 语义、选中态播报及左右/Home/End 键盘导航。
func folioSegmentedTabsWithOptions(c *ui.Context, selected *int, opts folioTabsOptions, items []folioTabItem) (int, bool) {
	th := c.Theme()
	ft := FolioTokens(th.Dark)

	stepFontSize := opts.StepFontSize
	if stepFontSize <= 0 {
		stepFontSize = max(11, opts.FontSize-1)
	}
	metaFontSize := opts.MetaFontSize
	if metaFontSize <= 0 {
		metaFontSize = max(11, opts.FontSize-1.5)
	}
	trackRadius := opts.TrackRadius
	if trackRadius <= 0 {
		trackRadius = 8
	}
	itemRadius := opts.ItemRadius
	if itemRadius <= 0 {
		itemRadius = 6
	}

	chosen := *selected
	clicked := -1

	tabs := ui.TabsBase(c, selected, len(items))
	list := tabs.List.AlignItems(ui.Center).Gap(opts.Gap).Padding(opts.TrackPad).
		Background(ft.Raised).Border(1, th.Border).Radius(trackRadius)
	if opts.FillWidth {
		list.FillWidth()
	} else {
		list.Shrink(0)
	}
	list.Children(func() {
		for i, item := range items {
			idx := i
			active := opts.HasActive && *selected == idx
			name := item.Label
			if item.StepNum != "" {
				name = item.StepNum + " " + item.Label
			}
			tab := tabs.Tab(idx).Height(opts.ItemHeight).PaddingX(opts.PadX).Radius(itemRadius).
				AlignItems(ui.Center).Justify(ui.Center).Gap(6).Label(name)
			if opts.FillWidth {
				tab.Grow(1).MinWidth(0)
			} else if opts.MinItemWidth > 0 {
				tab.MinWidth(opts.MinItemWidth)
			}
			bg := ui.Color{}
			border := ui.Color{}
			fg := ft.Secondary
			weight := 400
			if active {
				bg = th.Surface
				border = th.Border
				fg = th.Text
				weight = 500
			} else if tab.Pressed() {
				bg = th.SurfacePressed
				fg = th.Text
			} else if tab.Hovered() {
				bg = th.SurfaceHover
				fg = th.Text
			}
			tab.Background(bg).Border(1, border).Children(func() {
				if item.StepNum != "" {
					numColor := th.TextMuted
					if active {
						numColor = ft.AccentMark
					}
					ui.Text(c, item.StepNum).Font(folioMonoFont).FontSize(stepFontSize).FontWeight(600).
						FontFeatures("tnum").TextColor(numColor).SingleLine()
				}
				ui.Text(c, item.Label).FontSize(opts.FontSize).FontWeight(weight).TextColor(fg).SingleLine()
				if item.Meta != "" {
					ui.Text(c, item.Meta).Font(folioMonoFont).FontSize(metaFontSize).FontFeatures("tnum").TextColor(th.TextMuted).SingleLine()
				}
			})
			if tab.Clicked() {
				clicked = idx
			}
		}
	})

	if tabs.List.Changed() {
		return *selected, true
	}
	if !opts.HasActive && clicked >= 0 {
		*selected = clicked
		return clicked, true
	}
	return chosen, false
}

// folioSegmentedTabs 保留既有位置参数签名，内部转发至 folioSegmentedTabsWithOptions。
func folioSegmentedTabs(c *ui.Context, selected *int, hasActive bool, itemHeight, padX, fontSize, trackPad, gap float32, items []folioTabItem) (int, bool) {
	return folioSegmentedTabsWithOptions(c, selected, folioTabsOptions{
		HasActive:  hasActive,
		ItemHeight: itemHeight,
		PadX:       padX,
		FontSize:   fontSize,
		TrackPad:   trackPad,
		Gap:        gap,
	}, items)
}

// folioSegmentedControl 渲染与 WebUI .seg-tabs 一致的矩形嵌套圆角分段器（高 30px、圆角 8/6px、12px 字号）。
func folioSegmentedControl(c *ui.Context, selected *int, labels ...string) bool {
	items := make([]folioTabItem, len(labels))
	for i, l := range labels {
		items[i] = folioTabItem{Label: l}
	}
	_, changed := folioSegmentedTabsWithOptions(c, selected, folioTabsOptions{
		HasActive:  true,
		ItemHeight: 26,
		PadX:       10,
		FontSize:   13,
		TrackPad:   2,
		Gap:        2,
	}, items)
	return changed
}

func boolToFloat(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// folioPrimaryButton 渲染方向 C 主按钮：禁用态采用清晰的石墨低对比面（ft.Raised + 细线边框 + 可读文字），
// 避免暗色下象牙白底被压暗后出现灰底暗字，统一顶栏、批量页与弹窗禁用态观感。
func folioPrimaryButton(c *ui.Context, label string, height, padX, fontSize float32, disabled bool, keycap string) ui.Element {
	th := c.Theme()
	ft := FolioTokens(th.Dark)
	if disabled {
		return ui.ButtonBase(c).Label(label).Height(height).PaddingX(padX).Radius(th.Radius).
			Background(ft.Raised).Border(1, th.Border).
			AlignItems(ui.Center).Justify(ui.Center).Disabled(true).Children(func() {
			ui.Text(c, label).FontSize(fontSize).FontWeight(500).TextColor(th.TextMuted).SingleLine()
		})
	}
	b := components.Button(c, "", components.ButtonPrimary).
		Label(label).Height(height).PaddingX(padX).Gap(6)
	b.Children(func() {
		ui.Text(c, label).FontSize(fontSize).FontWeight(500).TextColor(th.AccentText).SingleLine()
		if keycap != "" {
			renderKeycap(c, keycap, true)
		}
	})
	return b
}

package desktop

import (
	"runtime"

	"github.com/egoist/mygo/ui"
)

// FolioPalette 保存方向 C（澄明单轨流）在 Onevra 标准 ui.Theme 之外的补充材质令牌：
// - 主按钮沿用 ui.Theme.Accent（浅色墨黑 #171717 / 深色象牙白 #ededed）；
// - 印红/暖陶强调色（#bd481b / #ed986e）仅用于步骤序数、装帧压线与焦点轮廓。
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
			WarningSoft:  ui.RGBA(230, 181, 103, 0.13),
			DangerSoft:   ui.RGBA(229, 72, 77, 0.14),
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
		WarningSoft:  ui.RGBA(180, 83, 9, 0.10),
		DangerSoft:   ui.RGBA(220, 38, 38, 0.09),
	}
}

// ClearFolioPalette 构造方向 C（澄明单轨流）的标准 ui.Theme。
func ClearFolioPalette(dark bool) *ui.Theme {
	if dark {
		t := ui.DarkTheme()
		t.Dark = true
		t.Background = ui.Hex("#141415")
		t.Surface = ui.Hex("#19191b")
		t.SurfaceHover = ui.Hex("#232325")
		t.SurfacePressed = ui.Hex("#2c2c2f")
		t.Border = ui.Hex("#28282c")
		t.Text = ui.Hex("#ededed")
		t.TextMuted = ui.Hex("#85858b")
		// 暗色主按钮采用象牙白底深字，克制且高对比。
		t.Accent = ui.Hex("#ededed")
		t.AccentHover = ui.Hex("#ffffff")
		t.AccentPressed = ui.Hex("#d4d4d8")
		t.AccentText = ui.Hex("#141415")
		t.Success = ui.Hex("#4cc38a")
		t.Warning = ui.Hex("#e6b567")
		t.Danger = ui.Hex("#e5484d")
		t.Selection = ui.RGBA(237, 152, 110, 0.24)
		t.Focus = ui.RGBA(237, 152, 110, 0.80)
		t.Scrollbar = t.Text.Alpha(0.32)
		t.Radius = 8
		return t
	}

	t := ui.LightTheme()
	t.Background = ui.Hex("#fafafa")
	t.Surface = ui.Hex("#ffffff")
	t.SurfaceHover = ui.Hex("#f4f4f5")
	t.SurfacePressed = ui.Hex("#e9e9ec")
	t.Border = ui.Hex("#e5e5e7")
	t.Text = ui.Hex("#171717")
	t.TextMuted = ui.Hex("#737373")
	// 浅色主按钮采用纯墨黑底白字，与纸面形成清晰主次。
	t.Accent = ui.Hex("#171717")
	t.AccentHover = ui.Hex("#2e2e2e")
	t.AccentPressed = ui.Hex("#0a0a0a")
	t.AccentText = ui.Hex("#ffffff")
	t.Success = ui.Hex("#16a34a")
	t.Warning = ui.Hex("#b45309")
	t.Danger = ui.Hex("#dc2626")
	t.Selection = ui.RGBA(189, 72, 27, 0.16)
	t.Focus = ui.RGBA(189, 72, 27, 0.65)
	t.Scrollbar = t.Text.Alpha(0.26)
	t.Radius = 8
	return t
}

// ClearFolioTheme 适配 Onevra ShellOptions.Theme，自动响应系统高对比度与字号缩放。
func ClearFolioTheme(c *ui.Context) *ui.Theme {
	t := ClearFolioPalette(c.Theme().Dark)
	p := c.Preferences()
	if p.HighContrast {
		t.Border = t.Border.Mix(t.Text, 0.45)
		t.TextMuted = t.TextMuted.Mix(t.Text, 0.4)
		t.Focus.A = 255
		t.Scrollbar = t.Scrollbar.Alpha(1.6)
	}
	if s := p.TextScale; s > 0 && s != 1 {
		t.FontSize *= s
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

// renderKeycap 渲染方向 C 标志性的克制快捷键帽。
func renderKeycap(c *ui.Context, text string, onPrimary bool) {
	th := c.Theme()
	ft := FolioTokens(th.Dark)
	bg := ft.Raised
	border := ft.BorderStrong
	fg := th.TextMuted
	if onPrimary {
		if th.Dark {
			bg = ui.RGBA(20, 20, 21, 0.12)
			border = ui.RGBA(20, 20, 21, 0.24)
			fg = th.AccentText
		} else {
			bg = ui.RGBA(255, 255, 255, 0.16)
			border = ui.RGBA(255, 255, 255, 0.26)
			fg = th.AccentText
		}
	}
	ui.Row(c).Height(20).PaddingX(5).AlignItems(ui.Center).Justify(ui.Center).
		Background(bg).Border(1, border).Radius(4).Children(func() {
		ui.Text(c, text).Font(folioMonoFont).FontSize(10.5).FontFeatures("tnum").TextColor(fg).SingleLine()
	})
}

// renderStatusDot 渲染 6px 实心语义状态点。
func renderStatusDot(c *ui.Context, color ui.Color) {
	ui.Box(c).Width(6).Height(6).Radius(3).Background(color).Shrink(0)
}

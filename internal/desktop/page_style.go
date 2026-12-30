package desktop

import (
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
)

var samplePreviewParagraphs = []string{
	"深秋的细雨落了整整一夜，朱雀大街上的青石板泛着温润的微光。清晨时分，西市的灯笼尚未尽数熄灭，茶肆里已经飘出新焙团茶的香气。",
	"林砚收起油纸伞，站在旧书铺的木门前停顿了片刻。良好的行高、段距与首行缩进，能让长篇阅读保持舒展从容的节奏。",
	"在上方工具条调整字号、行高、段前距或首行缩进时，下方书页版心会即时响应；若已导入 TXT，则自动预览当前选中的章节正文。",
}

func (a *AppUI) viewStylePage(c *ui.Context) {
	th := c.Theme()
	ft := FolioTokens(th.Dark)
	lm := currentLayout(c)

	padX := float32(20)
	const readerW float32 = 232
	if lm.Compact {
		padX = 14
	}

	a.WS.Lock()
	style := a.WS.Cfg.Style
	ereaders := a.WS.Cfg.EReaders
	preview := a.WS.Preview
	bookTitle := strings.TrimSpace(a.WS.Title)
	a.WS.Unlock()

	dirty := false

	ui.Column(c).Fill().Background(th.Background).Children(func() {
		// 方向 C 顶部紧凑参数工具条：
		// 常规/大窗（>=1160px）单行排布且下拉框零截断；中/窄窗自动平滑换行避免溢出。
		ui.Row(c).FillWidth().Padding(10, padX).AlignItems(ui.Center).Gap(10).Wrap().
			Background(th.Surface).BorderWidth(0, 0, 1, 0).BorderColor(th.Border).Children(func() {
			// 第一组：核心排版数值与对齐方式（窄窗自动折行）
			ui.Row(c).AlignItems(ui.Center).Gap(10).Wrap().Children(func() {
				lh := float64(style.LineHeight)
				a.styleRibbonControl(c, "行高", "%", func() {
					n := components.NumberInput(c, &lh, 100, 300, 10)
					n.Width(62).Height(30)
					if n.Changed() {
						style.LineHeight = int(math.Round(lh))
						dirty = true
					}
				})

				fs := float64(style.FontSize)
				a.styleRibbonControl(c, "字号", "%", func() {
					n := components.NumberInput(c, &fs, 60, 220, 5)
					n.Width(62).Height(30)
					if n.Changed() {
						style.FontSize = int(math.Round(fs))
						dirty = true
					}
				})

				mt := float64(style.MarginTop)
				a.styleRibbonControl(c, "段前距", "px", func() {
					n := components.NumberInput(c, &mt, 0, 40, 1)
					n.Width(56).Height(30)
					if n.Changed() {
						style.MarginTop = int(math.Round(mt))
						dirty = true
					}
				})

				indent := style.Indent
				a.styleRibbonControl(c, "缩进", "em", func() {
					n := components.NumberInput(c, &indent, 0, 4, 0.5)
					n.Width(56).Height(30)
					if n.Changed() {
						style.Indent = math.Round(indent*10) / 10
						dirty = true
					}
				})

				alignOpts := []components.NativeSelectOption[int]{
					{Value: 0, Label: "两端对齐"},
					{Value: 1, Label: "左对齐"},
					{Value: 2, Label: "居中对齐"},
					{Value: 3, Label: "右对齐"},
				}
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, "对齐").FontSize(12).TextColor(ft.Secondary).SingleLine()
					sel := components.NativeSelect(c, &style.TextAlign, alignOpts)
					sel.Trigger.Width(112).Height(30)
					if sel.Changed() {
						dirty = true
					}
				})
			})

			// 第二组：阅读器方案 + 弹性空白 + 恢复默认/保存配置（小窗折行时按钮仍贴右）
			ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(10).Wrap().Children(func() {
				if len(ereaders) > 0 {
					opts := make([]components.NativeSelectOption[int], 0, len(ereaders))
					for _, er := range ereaders {
						opts = append(opts, components.NativeSelectOption[int]{
							Value: er.Index,
							Label: er.Name,
						})
					}
					ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
						ui.Text(c, "阅读器").FontSize(12).TextColor(ft.Secondary).SingleLine()
						sel := components.NativeSelect(c, &style.FontIndex, opts)
						sel.Trigger.Width(readerW).Height(30)
						if sel.Changed() {
							dirty = true
						}
					})
				}

				ui.Spacer(c)

				ui.Row(c).AlignItems(ui.Center).Gap(8).Shrink(0).Children(func() {
					if components.Button(c, "恢复默认", components.ButtonGhost).Height(30).PaddingX(10).FontSize(12).Clicked() {
						style = StyleConfig{
							LineHeight: 120,
							FontSize:   100,
							MarginTop:  5,
							Indent:     0,
							TextAlign:  0,
							FontIndex:  style.FontIndex,
						}
						dirty = true
					}
					if components.Button(c, "保存配置", components.ButtonSecondary).Height(30).PaddingX(10).FontSize(12).Clicked() {
						a.saveCurrentConfig()
					}
				})
			})
		})

		if dirty {
			a.WS.Lock()
			a.WS.Cfg.Style = style
			a.WS.Unlock()
		}

		// 下方全宽书页版心预览
		if bookTitle == "" {
			bookTitle = "排版预览样章"
		}
		chapTitle := "第1章 秋雨入长安"
		paras := samplePreviewParagraphs
		lineRange := "样章"
		charCount := 142
		truncated := false
		if preview != nil {
			chapTitle = preview.Title
			paras = preview.Paragraphs
			lineRange = "实时预览"
			charCount = preview.CharCount
			truncated = preview.Truncated
		}

		ui.Scroll(c).FillWidth().Grow(1).Padding(lm.PagePad()).Children(func() {
			renderFolioPaper(c, folioPaperOptions{
				BookTitle:     bookTitle,
				ChapterTitle:  chapTitle,
				LineRange:     lineRange,
				Paragraphs:    paras,
				Style:         style,
				EReaderName:   currentEReaderShortName(ereaders, style.FontIndex),
				CharCount:     charCount,
				ShowFootSpecs: true,
				Dimmed:        false,
				Truncated:     truncated,
			})
		})
	})
}

func (a *AppUI) styleRibbonControl(c *ui.Context, label, unit string, input func()) {
	th := c.Theme()
	ft := FolioTokens(th.Dark)
	ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(ft.Secondary).SingleLine()
		input()
		if unit != "" {
			ui.Text(c, unit).Font(folioMonoFont).FontSize(11.5).TextColor(th.TextMuted).SingleLine()
		}
	})
}

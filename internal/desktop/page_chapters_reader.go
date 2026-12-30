package desktop

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

func (a *AppUI) viewChaptersReaderPane(c *ui.Context) {
	th := c.Theme()
	lm := currentLayout(c)

	a.WS.Lock()
	bookTitle := strings.TrimSpace(a.WS.Title)
	preview := a.WS.Preview
	styleCfg := a.WS.Cfg.Style
	ereaderName := currentEReaderShortName(a.WS.Cfg.EReaders, styleCfg.FontIndex)
	selectedID := a.WS.SelectedChapID
	var selectedChap *ChapterItem
	for i := range a.WS.Chapters {
		if a.WS.Chapters[i].ID == selectedID {
			cp := a.WS.Chapters[i]
			selectedChap = &cp
			break
		}
	}
	a.WS.Unlock()

	if bookTitle == "" {
		bookTitle = "未命名书籍"
	}

	headPadV := float32(12)
	headPadH := float32(20)
	if lm.Compact {
		headPadV = 10
		headPadH = 14
	}

	ui.Column(c).Fill().Background(th.Background).Children(func() {
		// 顶部章节操作栏
		ui.Row(c).FillWidth().Padding(headPadV, headPadH).AlignItems(ui.Center).
			Justify(ui.SpaceBetween).Gap(10).Wrap().Background(th.Surface).
			BorderWidth(0, 0, 1, 0).BorderColor(th.Border).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Shrink(1).MinWidth(0).Children(func() {
				title := "未选择章节"
				meta := ""
				if selectedChap != nil {
					title = displayChapterTitle(*selectedChap)
					meta = fmt.Sprintf("第 %d–%d 行 · %d 字", selectedChap.StartLine, selectedChap.EndLine, selectedChap.CharCount)
					switch selectedChap.State {
					case "excluded":
						meta += " · 已合并至上一章"
					case "purged":
						meta += " · 已标记删除"
					}
				}
				ui.Text(c, title).FontSize(15).FontWeight(500).TextColor(th.Text).SingleLine().TruncateMiddle()
				if meta != "" {
					ui.Text(c, meta).Font(folioMonoFont).FontSize(12.5).FontFeatures("tnum").TextColor(th.TextMuted)
				}
			})

			ui.Row(c).AlignItems(ui.Center).Gap(8).Shrink(0).Children(func() {
				if selectedChap != nil {
					a.viewQuickChapterActions(c, *selectedChap, !lm.Compact)
				}
				folioSegmentedControl(c, &a.previewModeTab, "排版预览", "原始行号")
			})
		})

		if preview == nil {
			ui.Column(c).FillWidth().Grow(1).Center().Children(func() {
				ui.Text(c, "在左侧点选章节查看内容").FontSize(14).TextColor(th.TextMuted)
			})
			return
		}

		ui.Scroll(c).FillWidth().Grow(1).Padding(lm.PagePad()).Children(func() {
			if a.previewModeTab == 0 {
				dim := selectedChap != nil && selectedChap.State != "normal"
				lineRange := fmt.Sprintf("L%d–%d", preview.StartLine, preview.EndLine)
				charCount := preview.CharCount
				if selectedChap != nil && charCount == 0 {
					charCount = selectedChap.CharCount
				}
				renderFolioPaper(c, folioPaperOptions{
					BookTitle:     bookTitle,
					ChapterTitle:  preview.Title,
					LineRange:     lineRange,
					Paragraphs:    preview.Paragraphs,
					Style:         styleCfg,
					EReaderName:   ereaderName,
					CharCount:     charCount,
					ShowFootSpecs: false,
					Dimmed:        dim,
					Truncated:     preview.Truncated,
				})
			} else {
				a.viewRawLinesPreview(c, preview)
			}
		})
	})
}

func (a *AppUI) viewQuickChapterActions(c *ui.Context, ch ChapterItem, showKeycap bool) {
	if a.folioHeaderIconBtn(c, lucide.Pencil(), "重命名当前章节 (F2)", false, false).Clicked() {
		a.WS.Lock()
		a.WS.EditingChapID = ch.ID
		a.WS.EditingChapTitle = ch.Title
		a.WS.Unlock()
	}

	nextMerge := "excluded"
	mergeTip := "移出目录并合并到上一章"
	if ch.State == "excluded" {
		nextMerge = "normal"
		mergeTip = "还原为独立章节"
	}
	if a.folioHeaderIconBtn(c, lucide.EyeOff(), mergeTip, ch.State == "excluded", false).Clicked() {
		a.setSingleChapterState(ch.ID, nextMerge)
	}

	nextPurge := "purged"
	purgeTip := "彻底删除该章正文"
	if ch.State == "purged" {
		nextPurge = "normal"
		purgeTip = "还原该章正文"
	}
	if a.folioHeaderIconBtn(c, lucide.Trash(), purgeTip, ch.State == "purged", false).Clicked() {
		a.setSingleChapterState(ch.ID, nextPurge)
	}

	if showKeycap {
		renderKeycap(c, "F2", false)
	}
}

func (a *AppUI) viewRawLinesPreview(c *ui.Context, preview *ChapterPreview) {
	th := c.Theme()
	ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(680).
			Background(th.Surface).Border(1, th.Border).Radius(10).Clip().Children(func() {
			ui.Row(c).FillWidth().Padding(10, 16).
				BorderWidth(0, 0, 1, 0).BorderColor(th.Border).Children(func() {
				ui.Text(c, "点击任意行右侧「在此切分」即可从该行拆分新章节").FontSize(13).TextColor(th.TextMuted)
			})

			for idx, raw := range preview.RawLines {
				lineNo := preview.StartLine + idx
				lineText := raw
				row := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Padding(8, 16)
				if idx < len(preview.RawLines)-1 {
					row.BorderWidth(0, 0, 1, 0).BorderColor(th.Border)
				}
				row.Children(func() {
					ui.Text(c, fmt.Sprintf("%d", lineNo)).
						Font(folioMonoFont).FontSize(12.5).FontFeatures("tnum").
						TextColor(th.TextMuted).Width(48).TextAlign(ui.End).Shrink(0)
					ui.Text(c, lineText).FontSize(14).TextColor(th.Text).Grow(1).Shrink(1)
					if idx > 0 {
						if components.Button(c, "在此切分", components.ButtonGhost).Height(26).PaddingX(8).FontSize(12.5).Shrink(0).Clicked() {
							a.WS.Lock()
							a.WS.ShowInsertDialog = true
							a.WS.InsertLineText = fmt.Sprintf("%d", lineNo)
							a.WS.InsertTitle = strings.TrimSpace(lineText)
							a.WS.Unlock()
						}
					}
				})
			}

			if preview.Truncated {
				ui.Row(c).FillWidth().Padding(12, 16).Justify(ui.Center).
					BorderWidth(1, 0, 0, 0).BorderColor(th.Border).Children(func() {
					ui.Text(c, "原始行视图仅展示前 300 行").FontSize(13).TextColor(th.TextMuted)
				})
			}
		})
	})
}

type folioPaperOptions struct {
	BookTitle     string
	ChapterTitle  string
	LineRange     string
	Paragraphs    []string
	Style         StyleConfig
	EReaderName   string
	CharCount     int
	ShowFootSpecs bool
	Dimmed        bool
	Truncated     bool
	TruncatedNote string
}

// renderFolioPaper 渲染方向 C 核心视觉锚点：带页眉、衬线正文与页脚刻度的真实书页版心。
func renderFolioPaper(c *ui.Context, opts folioPaperOptions) {
	th := c.Theme()
	ft := FolioTokens(th.Dark)

	fontPx := float32(15.0 * float64(opts.Style.FontSize) / 100.0)
	if fontPx < 12 {
		fontPx = 12
	} else if fontPx > 26 {
		fontPx = 26
	}
	lineHeight := float32(float64(opts.Style.LineHeight) / 100.0)
	if lineHeight < 1.1 {
		lineHeight = 1.2
	}
	marginTop := float32(opts.Style.MarginTop)
	if marginTop < 0 {
		marginTop = 0
	}
	indentPrefix := ""
	if opts.Style.Indent > 0 {
		spaces := int(math.Round(opts.Style.Indent))
		if spaces > 6 {
			spaces = 6
		}
		indentPrefix = strings.Repeat("\u3000", spaces)
	}
	textAlign := styleTextAlign(opts.Style.TextAlign)

	bookHead := strings.TrimSpace(opts.BookTitle)
	if bookHead == "" {
		bookHead = "未命名书籍"
	}
	readerLabel := strings.TrimSpace(opts.EReaderName)
	if readerLabel == "" {
		readerLabel = "EPUB 2.0"
	}

	ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
		compact := currentLayout(c).Compact
		padTop, padH, padBottom := float32(28), float32(36), float32(24)
		if compact {
			padTop, padH, padBottom = 20, 18, 18
		}
		paper := ui.Column(c).FillWidth().MaxWidth(660).
			Background(ft.Paper).Border(1, th.Border).Radius(10).
			Padding(padTop, padH, padBottom, padH)
		if opts.Dimmed {
			paper.Opacity(0.45)
		}
		paper.Children(func() {
			// 页眉：书名 + 原始行号范围
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).
				PaddingBottom(12).MarginBottom(20).
				BorderWidth(0, 0, 1, 0).BorderColor(th.Border).Children(func() {
				ui.Text(c, bookHead).FontSize(13).TextColor(th.TextMuted).SingleLine().Shrink(1).TruncateMiddle()
				if opts.LineRange != "" {
					ui.Text(c, opts.LineRange).Font(folioMonoFont).FontSize(12).FontFeatures("tnum").
						TextColor(th.TextMuted).Shrink(0)
				}
			})

			// 衬线章标题
			if strings.TrimSpace(opts.ChapterTitle) != "" {
				ui.Text(c, opts.ChapterTitle).
					Font(folioSerifFont).FontSize(fontPx * 1.32).FontWeight(500).LineHeight(1.35).
					TextColor(th.Text).TextAlign(ui.Center).FillWidth().PaddingBottom(20)
			}

			// 衬线正文段落
			if len(opts.Paragraphs) == 0 {
				ui.Text(c, "本章节暂无正文段落").FontSize(14).TextColor(th.TextMuted).
					FillWidth().TextAlign(ui.Center).PaddingY(24)
			} else {
				ui.Column(c).FillWidth().Gap(marginTop).Children(func() {
					for _, p := range opts.Paragraphs {
						if strings.TrimSpace(p) == "" {
							ui.Box(c).Height(fontPx * 0.65)
							continue
						}
						line := p
						if indentPrefix != "" && !strings.HasPrefix(line, "\u3000") {
							line = indentPrefix + strings.TrimLeft(line, " ")
						}
						ui.Text(c, line).Font(folioSerifFont).FontSize(fontPx).LineHeight(lineHeight).
							TextColor(th.Text).TextAlign(textAlign).FillWidth()
					}
				})
			}

			if opts.Truncated {
				note := opts.TruncatedNote
				if note == "" {
					note = "预览已截断至前 300 段，实际导出 EPUB 包含完整正文"
				}
				ui.Text(c, note).
					FontSize(12.5).TextColor(th.TextMuted).PaddingTop(16).FillWidth().TextAlign(ui.Center)
			}

			// 页脚刻度：排版参数或字数 + 阅读器方案
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).
				MarginTop(28).PaddingTop(12).
				BorderWidth(1, 0, 0, 0).BorderColor(th.Border).Children(func() {
				footLeft := fmt.Sprintf("%d 字", opts.CharCount)
				if opts.ShowFootSpecs {
					footLeft = fmt.Sprintf("字号 %d%% · 行高 %d%% · 段距 %dpx · 缩进 %.1fem",
						opts.Style.FontSize, opts.Style.LineHeight, opts.Style.MarginTop, opts.Style.Indent)
				}
				ui.Text(c, footLeft).Font(folioMonoFont).FontSize(12).FontFeatures("tnum").
					TextColor(th.TextMuted).SingleLine().Shrink(1).TruncateMiddle()
				ui.Text(c, readerLabel).Font(folioMonoFont).FontSize(12).TextColor(th.TextMuted).Shrink(0)
			})
		})
	})
}

func currentEReaderShortName(ereaders []EReaderOption, idx int) string {
	for _, er := range ereaders {
		if er.Index == idx {
			name := strings.TrimSpace(er.Name)
			if i := strings.IndexAny(name, "(（"); i > 0 {
				return strings.TrimSpace(name[:i])
			}
			return name
		}
	}
	return "EPUB 2.0"
}

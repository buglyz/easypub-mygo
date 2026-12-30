package desktop

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

func (a *AppUI) viewOverviewPage(c *ui.Context) {
	a.WS.Lock()
	book := a.WS.Book
	forcedEnc := a.WS.ForcedEncoding
	title := a.WS.Title
	author := a.WS.Author
	outputPath := a.WS.OutputPath
	cover := a.WS.Cover
	busy := a.WS.Task.Busy()
	busyMsg := a.WS.BusyMessage
	lastConvert := a.WS.LastConvert
	statusMsg := a.WS.StatusMessage
	statusIsErr := a.WS.StatusIsError
	preview := a.WS.Preview
	styleCfg := a.WS.Cfg.Style
	ereaderName := currentEReaderShortName(a.WS.Cfg.EReaders, styleCfg.FontIndex)
	totalChaps := len(a.WS.Chapters)
	normalChaps := 0
	for _, ch := range a.WS.Chapters {
		if ch.State == "normal" {
			normalChaps++
		}
	}
	a.WS.Unlock()

	if book == nil {
		a.viewOverviewEmpty(c, busy, busyMsg, statusMsg, statusIsErr)
		return
	}

	lm := currentLayout(c)
	pagePad := lm.PagePad()

	renderMeta := func(col ui.Element) {
		col.Children(func() {
			a.viewOverviewMetaCard(c, book, forcedEnc, title, author, outputPath, cover, busy, normalChaps, totalChaps)
			a.viewOverviewStatusStrip(c, busy, busyMsg, lastConvert, statusMsg, statusIsErr, book.LossyDecode)
		})
	}
	renderPreview := func(alignCenter bool) {
		body := func() {
			a.viewOverviewPreviewColumn(c, title, preview, styleCfg, ereaderName)
		}
		if alignCenter {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).AlignItems(ui.Center).Children(body)
		} else {
			ui.Column(c).FillWidth().Gap(12).Children(body)
		}
	}

	ui.Scroll(c).Fill().Padding(pagePad).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			if lm.StackOverview() {
				// 窄窗（<920px）：纵向单列堆叠，元数据在前、首章预览在后
				ui.Column(c).FillWidth().MaxWidth(680).Gap(16).Children(func() {
					renderMeta(ui.Column(c).FillWidth().Gap(16))
					renderPreview(false)
				})
				return
			}
			// 常规/大窗（>=920px）：方向 C 双页摊开（Open Book Spread）
			leftW := float32(380)
			gap := float32(24)
			if lm.Medium {
				leftW = 340
				gap = 18
			}
			ui.Row(c).FillWidth().MaxWidth(1160).Gap(gap).AlignItems(ui.Start).Children(func() {
				renderMeta(ui.Column(c).Width(leftW).Shrink(0).Gap(16))
				renderPreview(true)
			})
		})
	})
}

func (a *AppUI) viewOverviewMetaCard(c *ui.Context, book *LoadedBook, forcedEnc, title, author, outputPath string, cover *CoverInfo, busy bool, normalChaps, totalChaps int) {
	th := c.Theme()
	ft := FolioTokens(th.Dark)
	lm := currentLayout(c)

	ui.Column(c).FillWidth().Padding(lm.CardPad()).Gap(16).
		Background(th.Surface).Border(1, th.Border).Radius(12).Children(func() {
		// 顶部：装帧书封 + 书名/作者
		ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Start).Children(func() {
			a.viewOverviewBookCover(c, title, author, book.Encoding, normalChaps, cover)

			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(12).Children(func() {
				fieldRow(c, "书名", func() {
					box := components.TextBox(c, &title, components.TextBoxOptions{}).
						FillWidth().Height(32).Placeholder("从文件名或首行推断")
					if box.Changed() {
						a.WS.Lock()
						a.WS.Title = title
						a.WS.Unlock()
					}
				})

				fieldRow(c, "作者", func() {
					box := components.TextBox(c, &author, components.TextBoxOptions{}).
						FillWidth().Height(32).Placeholder("选填")
					if box.Changed() {
						a.WS.Lock()
						a.WS.Author = author
						a.WS.Unlock()
					}
				})

				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					coverLabel := "选择封面"
					if cover != nil {
						coverLabel = "更换封面"
					}
					if components.Button(c, coverLabel, components.ButtonSecondary).
						Height(28).PaddingX(10).FontSize(12).Disabled(busy).Clicked() {
						a.pickCoverImageAsync()
					}
					if cover != nil {
						if a.folioHeaderIconBtn(c, lucide.X(), "清除自定义封面", false, false).Clicked() {
							a.WS.Lock()
							a.WS.Cover = nil
							a.WS.Unlock()
						}
					}
				})
			})
		})

		ui.Divider(c)

		// 输出路径
		fieldRowWithHint(c, "输出路径", "留空同目录生成", func() {
			defaultName := strings.TrimSuffix(book.FileName, filepath.Ext(book.FileName)) + ".epub"
			box := components.TextBox(c, &outputPath, components.TextBoxOptions{}).
				FillWidth().Height(32).Placeholder(defaultName)
			if box.Changed() {
				a.WS.Lock()
				a.WS.OutputPath = outputPath
				a.WS.Unlock()
			}
		})

		// 编码有损提示
		if book.LossyDecode {
			ui.Box(c).FillWidth().Background(ft.WarningSoft).Border(1, th.Border).Radius(8).Clip().Children(func() {
				ui.Box(c).Absolute().Top(0).Bottom(0).Left(0).Width(3).Background(th.Warning)
				ui.Row(c).FillWidth().Padding(10, 12, 10, 16).Children(func() {
					ui.Text(c, "源文件存在无法解码的字节，已用替换符代替，建议另存为 UTF-8 后重新导入").
						FontSize(12).LineHeight(1.45).TextColor(th.Warning).FillWidth()
				})
			})
		}

		// 静默书志规格表（等宽对齐数字，零胶囊堆砌）
		ui.Column(c).FillWidth().PaddingTop(12).Gap(8).
			BorderWidth(1, 0, 0, 0).BorderColor(th.Border).Children(func() {
			encOpts := []components.NativeSelectOption[string]{
				{Value: "", Label: "自动探测（" + book.Encoding + "）"},
				{Value: "UTF-8", Label: "UTF-8"},
				{Value: "GBK", Label: "GBK"},
				{Value: "GB18030", Label: "GB18030"},
				{Value: "Big5", Label: "Big5"},
				{Value: "UTF-16LE", Label: "UTF-16LE"},
				{Value: "UTF-16BE", Label: "UTF-16BE"},
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
				ui.Text(c, "文本编码").FontSize(12).TextColor(th.TextMuted).SingleLine().Shrink(0)
				selVal := forcedEnc
				sel := components.NativeSelect(c, &selVal, encOpts)
				sel.Trigger.Width(164).Height(28).Disabled(busy)
				if sel.Changed() && selVal != forcedEnc {
					a.WS.ReloadBookEncodingAsync(selVal)
				}
			})
			a.folioSpecRow(c, "编码与体积", fmt.Sprintf("%s · %s", book.Encoding, formatFileSize(book.SizeBytes)))
			a.folioSpecRow(c, "有效章节", fmt.Sprintf("%d / %d", normalChaps, totalChaps))
			a.folioSpecRow(c, "全书字数", formatCharCount(book.TotalChars))
			a.folioSpecRow(c, "源文件", book.FileName)
		})

		// 源文件次级操作
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Wrap().
			PaddingTop(8).BorderWidth(1, 0, 0, 0).BorderColor(th.Border).Children(func() {
			ui.Row(c).Gap(6).Children(func() {
				if components.Button(c, "定位文件", components.ButtonGhost).Height(28).PaddingX(8).FontSize(12).Clicked() {
					if err := OpenInExplorer(book.Path); err != nil {
						a.WS.SetToast("打开目录失败: "+err.Error(), true)
					}
				}
				if components.Button(c, "分章规则", components.ButtonGhost).Height(28).PaddingX(8).FontSize(12).Clicked() {
					a.WS.Lock()
					a.WS.ShowSplitRuleDialog = true
					a.WS.Unlock()
				}
			})
			if components.Button(c, "更换 TXT", components.ButtonOutline).Height(28).PaddingX(10).FontSize(12).Disabled(busy).Clicked() {
				a.pickTxtFileAsync()
			}
		})
	})
}

func (a *AppUI) viewOverviewPreviewColumn(c *ui.Context, title string, preview *ChapterPreview, styleCfg StyleConfig, ereaderName string) {
	th := c.Theme()
	ft := FolioTokens(th.Dark)

	ui.Column(c).FillWidth().MaxWidth(660).Gap(12).Children(func() {
		ui.Row(c).FillWidth().PaddingX(2).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Wrap().Children(func() {
			ui.Text(c, "首章排版实时预览").FontSize(12).TextColor(th.TextMuted)
			ui.Row(c).Gap(4).Children(func() {
				if components.Button(c, "进入章节校对", components.ButtonGhost).Height(28).PaddingX(10).FontSize(12).Clicked() {
					a.setActivePage(PageChapters)
				}
				if components.Button(c, "微调排版", components.ButtonGhost).Height(28).PaddingX(10).FontSize(12).Clicked() {
					a.setActivePage(PageStyle)
				}
			})
		})

		if preview != nil {
			const overviewPreviewMaxParas = 10
			paras := preview.Paragraphs
			truncated := preview.Truncated
			truncNote := ""
			if len(paras) > overviewPreviewMaxParas {
				paras = paras[:overviewPreviewMaxParas]
				truncated = true
				truncNote = fmt.Sprintf("概览仅展示首章前 %d 段，完整正文请进入章节校对", overviewPreviewMaxParas)
			}
			renderFolioPaper(c, folioPaperOptions{
				BookTitle:     title,
				ChapterTitle:  preview.Title,
				LineRange:     fmt.Sprintf("L%d–%d", preview.StartLine, preview.EndLine),
				Paragraphs:    paras,
				Style:         styleCfg,
				EReaderName:   ereaderName,
				CharCount:     preview.CharCount,
				ShowFootSpecs: true,
				Dimmed:        false,
				Truncated:     truncated,
				TruncatedNote: truncNote,
			})
		} else {
			ui.Column(c).FillWidth().Padding(48, 32).Gap(12).Center().
				Background(ft.Paper).Border(1, th.Border).Radius(10).Children(func() {
				ui.Text(c, "暂无可预览的正文章节").FontSize(14).FontWeight(500).TextColor(th.Text)
				ui.Text(c, "可调整分章规则后重新识别，或前往章节校对页手动切分").
					FontSize(12.5).TextColor(th.TextMuted).TextAlign(ui.Center)
				if components.Button(c, "打开分章规则", components.ButtonSecondary).Height(28).FontSize(12).Clicked() {
					a.WS.Lock()
					a.WS.ShowSplitRuleDialog = true
					a.WS.Unlock()
				}
			})
		}
	})
}

func (a *AppUI) viewOverviewBookCover(c *ui.Context, title, author, encoding string, chapCount int, cover *CoverInfo) {
	th := c.Theme()
	ft := FolioTokens(th.Dark)

	bmp := a.coverImageSource()
	if bmp != nil {
		ui.Column(c).Width(112).Height(152).Shrink(0).Center().
			Background(ft.CoverBg).Border(1, ft.BorderStrong).Radius(8).Clip().Children(func() {
			components.Image(c, bmp).Fill().Fit(ui.Contain)
		})
		return
	}

	// 精装书脊默认封面：左侧 10px 书槽折痕 + 2px 印红装帧压线 + 衬线书名
	ui.Box(c).Width(112).Height(152).Shrink(0).
		Background(ft.CoverBg).Border(1, ft.BorderStrong).Radius(8).Clip().Children(func() {
		// 书脊折痕槽
		ui.Box(c).Absolute().Top(0).Bottom(0).Left(0).Width(10).
			Background(ft.CoverSpine).BorderWidth(0, 1, 0, 0).BorderColor(th.Border)
		// 2px 印红压线
		ui.Box(c).Absolute().Top(12).Bottom(12).Left(14).Width(2).
			Background(ft.AccentMark).Opacity(0.75)

		// 封面排版内容
		ui.Column(c).Fill().Padding(12, 10, 10, 22).Justify(ui.SpaceBetween).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, "EPUB").Font(folioMonoFont).FontSize(9.5).TextColor(th.TextMuted)
				ui.Text(c, fmt.Sprintf("%d 章", chapCount)).Font(folioMonoFont).FontSize(9.5).FontFeatures("tnum").TextColor(th.TextMuted)
			})

			ui.Column(c).FillWidth().Gap(4).Children(func() {
				displayTitle := strings.TrimSpace(title)
				if displayTitle == "" {
					displayTitle = "未命名书籍"
				}
				ui.Text(c, displayTitle).Font(folioSerifFont).FontSize(15).FontWeight(600).
					LineHeight(1.3).MaxLines(3).Ellipsis("…").TextColor(th.Text)
				if strings.TrimSpace(author) != "" {
					ui.Text(c, author).FontSize(11).TextColor(ft.Secondary).SingleLine().TruncateMiddle()
				}
			})

			ui.Row(c).FillWidth().PaddingTop(6).BorderWidth(1, 0, 0, 0).BorderColor(th.Border).
				AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, encoding).Font(folioMonoFont).FontSize(9.5).TextColor(th.TextMuted)
			})
		})
	})
}

func (a *AppUI) folioSpecRow(c *ui.Context, key, val string) {
	th := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
		ui.Text(c, key).FontSize(12).TextColor(th.TextMuted).SingleLine().Shrink(0)
		ui.Text(c, val).Font(folioMonoFont).FontSize(12).FontFeatures("tnum").
			TextColor(th.Text).SingleLine().Shrink(1).TruncateMiddle()
	})
}

func (a *AppUI) viewOverviewStatusStrip(c *ui.Context, busy bool, busyMsg string, lastConvert *ConvertResponse, statusMsg string, statusIsErr, lossyDecode bool) {
	th := c.Theme()

	if busy {
		msg := busyMsg
		if msg == "" {
			msg = "正在处理..."
		}
		ui.Row(c).FillWidth().Padding(12, 16).AlignItems(ui.Center).Gap(10).
			Background(th.Surface).Border(1, th.Border).Radius(10).Children(func() {
			components.Spinner(c, components.SpinnerRing).Width(16).Height(16)
			ui.Text(c, msg).FontSize(13).TextColor(th.Text).Grow(1).Shrink(1)
		})
		return
	}

	if lastConvert != nil {
		accent := th.Success
		if lastConvert.Partial {
			accent = th.Warning
		}
		ui.Box(c).FillWidth().Background(th.Surface).Border(1, th.Border).Radius(10).Clip().Children(func() {
			ui.Box(c).Absolute().Top(0).Bottom(0).Left(0).Width(3).Background(accent)
			ui.Row(c).FillWidth().Padding(12, 16, 12, 18).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Children(func() {
				ui.Column(c).Gap(2).Grow(1).Shrink(1).MinWidth(0).Children(func() {
					title := fmt.Sprintf("%s 已就绪", filepath.Base(lastConvert.EpubPath))
					if lastConvert.Partial {
						title = fmt.Sprintf("%s 已生成（MOBI 未生成）", filepath.Base(lastConvert.EpubPath))
					}
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						renderStatusDot(c, accent)
						ui.Text(c, title).FontSize(13).FontWeight(500).TextColor(th.Text).SingleLine().TruncateMiddle()
					})
					meta := fmt.Sprintf("%d 章 · %d ms · %s", lastConvert.ChapterCount, lastConvert.DurationMs, filepath.Dir(lastConvert.EpubPath))
					if lastConvert.MobiPath != "" {
						meta = fmt.Sprintf("%d 章 · 含 MOBI · %d ms", lastConvert.ChapterCount, lastConvert.DurationMs)
					}
					ui.Text(c, meta).Font(folioMonoFont).FontSize(11.5).FontFeatures("tnum").TextColor(th.TextMuted).SingleLine().TruncateMiddle()
					if lastConvert.Warning != "" {
						ui.Text(c, lastConvert.Warning).FontSize(11.5).TextColor(th.Warning)
					}
				})
				if components.Button(c, "打开目录", components.ButtonSecondary).Height(28).PaddingX(10).FontSize(12).Shrink(0).Clicked() {
					if err := OpenInExplorer(lastConvert.EpubPath); err != nil {
						a.WS.SetToast("打开目录失败: "+err.Error(), true)
					}
				}
			})
		})
		return
	}

	// 有损编码已在主卡片内以琥珀告警条提示，不再于底部重复渲染红色错误条。
	if statusIsErr && strings.TrimSpace(statusMsg) != "" && !(lossyDecode && strings.Contains(statusMsg, "编码有损")) {
		ui.Box(c).FillWidth().Background(th.Surface).Border(1, th.Border).Radius(10).Clip().Children(func() {
			ui.Box(c).Absolute().Top(0).Bottom(0).Left(0).Width(3).Background(th.Danger)
			ui.Row(c).FillWidth().Padding(12, 16, 12, 18).AlignItems(ui.Center).Gap(8).Children(func() {
				renderStatusDot(c, th.Danger)
				ui.Text(c, statusMsg).FontSize(12.5).TextColor(th.Danger).Grow(1).Shrink(1)
			})
		})
	}
}

func (a *AppUI) viewOverviewEmpty(c *ui.Context, busy bool, busyMsg, statusMsg string, statusIsErr bool) {
	th := c.Theme()
	ft := FolioTokens(th.Dark)
	lm := currentLayout(c)

	cardPadV := float32(36)
	cardPadH := float32(32)
	if lm.Compact {
		cardPadV = 24
		cardPadH = 20
	}

	ui.Column(c).Fill().Center().Padding(lm.PagePad()).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(520).Padding(cardPadV, cardPadH).Gap(16).Center().
			Background(th.Surface).Border(1, th.Border).Radius(12).Children(func() {
			if busy {
				components.Spinner(c, components.SpinnerRing).Width(28).Height(28)
				msg := busyMsg
				if msg == "" {
					msg = "正在解析文本..."
				}
				ui.Text(c, msg).FontSize(15).FontWeight(500).TextColor(th.Text)
				return
			}

			ui.Row(c).Width(40).Height(40).Center().
				Background(ft.Raised).Border(1, th.Border).Radius(8).Children(func() {
				components.Icon(c, lucide.Upload()).Width(18).Height(18).TextColor(th.TextMuted)
			})

			ui.Text(c, "拖入 TXT 小说或书籍文件夹").FontSize(18).FontWeight(500).TextColor(th.Text)
			ui.Text(c, "自动探测 UTF-8 / GBK / GB18030 / Big5 / UTF-16 编码并切分章节，生成标准 EPUB 2.0 与 MOBI6").
				FontSize(13).LineHeight(1.55).TextColor(th.TextMuted).TextAlign(ui.Center)

			ui.Row(c).Gap(8).PaddingTop(4).Wrap().Justify(ui.Center).Children(func() {
				if components.Button(c, "选择 TXT 文件", components.ButtonPrimary).Height(32).PaddingX(14).FontSize(13).Clicked() {
					a.pickTxtFileAsync()
				}
				if components.Button(c, "批量转换", components.ButtonOutline).Height(32).PaddingX(14).FontSize(13).Clicked() {
					a.setActivePage(PageBatch)
				}
			})

			if statusIsErr && strings.TrimSpace(statusMsg) != "" {
				ui.Row(c).FillWidth().Padding(10, 12).AlignItems(ui.Center).Gap(8).
					Background(ft.DangerSoft).Radius(8).Children(func() {
					renderStatusDot(c, th.Danger)
					ui.Text(c, statusMsg).FontSize(12).TextColor(th.Danger).Grow(1).Shrink(1)
				})
			}

			ui.Divider(c)
			ui.Text(c, "拖入单文件进入单本精修 · 拖入文件夹自动进入批量转换").
				Font(folioMonoFont).FontSize(11.5).TextColor(th.TextMuted).TextAlign(ui.Center)
		})
	})
}

func formatCharCount(n int) string {
	if n >= 10000 {
		return fmt.Sprintf("%.1f 万字", float64(n)/10000.0)
	}
	return fmt.Sprintf("%d 字", n)
}

func formatFileSize(b int64) string {
	switch {
	case b >= 1<<20:
		return fmt.Sprintf("%.2f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(b)/(1<<10))
	default:
		return fmt.Sprintf("%d B", b)
	}
}

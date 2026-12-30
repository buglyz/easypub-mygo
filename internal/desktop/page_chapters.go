package desktop

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

func (a *AppUI) viewChaptersPage(c *ui.Context) {
	lm := currentLayout(c)
	th := c.Theme()

	a.WS.Lock()
	hasBook := a.WS.Book != nil
	chapTotal := len(a.WS.Chapters)
	selectedID := a.WS.SelectedChapID
	selectedTitle := ""
	for i := range a.WS.Chapters {
		if a.WS.Chapters[i].ID == selectedID {
			selectedTitle = displayChapterTitle(a.WS.Chapters[i])
			break
		}
	}
	a.WS.Unlock()

	if !hasBook {
		ft := FolioTokens(th.Dark)
		ui.Column(c).Fill().Center().Padding(lm.PagePad()).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(420).Padding(28, 24).Gap(12).Center().
				Background(th.Surface).Border(1, th.Border).Radius(12).Children(func() {
				ui.Row(c).Width(36).Height(36).Center().
					Background(ft.Raised).Border(1, th.Border).Radius(8).Children(func() {
					components.Icon(c, lucide.List()).Width(18).Height(18).TextColor(th.TextMuted)
				})
				ui.Text(c, "尚未导入文本").FontSize(16).FontWeight(500).TextColor(th.Text)
				ui.Text(c, "导入 TXT 后可搜索章节、按 F2 重命名、合并误切短章或按行手动切分").
					FontSize(13.5).LineHeight(1.5).TextColor(th.TextMuted).TextAlign(ui.Center)
				ui.Box(c).Height(4)
				if components.Button(c, "选择 TXT 文件", components.ButtonPrimary).Height(34).FontSize(14).Clicked() {
					a.pickTxtFileAsync()
				}
			})
		})
		return
	}

	if lm.Compact {
		// 窄窗（<820px）：切换为单栏双视图（章节目录 / 正文阅读）
		ui.Column(c).Fill().Children(func() {
			ui.Row(c).FillWidth().Padding(8, 14).AlignItems(ui.Center).
				Justify(ui.SpaceBetween).Gap(10).Background(th.Surface).
				BorderWidth(0, 0, 1, 0).BorderColor(th.Border).Shrink(0).Children(func() {
				folioSegmentedControl(c, &a.compactChapView, "章节目录", "正文阅读")
				hint := fmt.Sprintf("%d 章", chapTotal)
				if selectedTitle != "" {
					hint = selectedTitle
				}
				ui.Text(c, hint).FontSize(13).TextColor(th.TextMuted).SingleLine().Shrink(1).TruncateMiddle()
			})
			ui.Box(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
				if a.compactChapView == 1 {
					a.viewChaptersReaderPane(c)
				} else {
					a.viewChaptersListPane(c)
				}
			})
		})
		return
	}

	// 常规/大窗：左（章节目录）| 右（宽敞阅读预览 / 原始行切分）
	limits := ui.SplitLimits{
		FirstMin:  240,
		FirstMax:  400,
		SecondMin: 440,
	}
	if lm.Medium {
		limits = ui.SplitLimits{
			FirstMin:  220,
			FirstMax:  320,
			SecondMin: 380,
		}
	}
	ui.Split(c, &a.chaptersSplitWidth,
		func() { a.viewChaptersListPane(c) },
		func() { a.viewChaptersReaderPane(c) },
	).SplitLimits(limits).SplitReset(280).Fill()
}

func (a *AppUI) viewChaptersListPane(c *ui.Context) {
	th := c.Theme()
	lm := currentLayout(c)

	a.WS.Lock()
	search := a.WS.ChapterSearch
	onlyShort := a.WS.OnlyShortChapters
	threshold := a.WS.ShortChapThreshold
	selectedID := a.WS.SelectedChapID
	editingID := a.WS.EditingChapID
	editingTitle := a.WS.EditingChapTitle
	chapVer := a.WS.ChaptersVersion
	needRecompute := !a.chapFilterValid ||
		a.chapFilterVer != chapVer ||
		a.chapFilterQuery != search ||
		a.chapFilterOnlyShort != onlyShort ||
		a.chapFilterThreshold != threshold
	var filtered []ChapterItem
	if needRecompute {
		filtered = filterChapters(a.WS.Chapters, search, onlyShort, threshold)
		a.chapFilterVer = chapVer
		a.chapFilterQuery = search
		a.chapFilterOnlyShort = onlyShort
		a.chapFilterThreshold = threshold
		a.chapFilterValid = true
		a.chapFilterCache = filtered
	} else {
		filtered = a.chapFilterCache
	}
	hasModified := hasModifiedChapters(a.WS.Chapters)
	a.WS.Unlock()
	selectedPos := -1
	for i, ch := range filtered {
		if ch.ID == selectedID {
			selectedPos = i
			break
		}
	}
	a.selectedChapIdx = selectedPos

	ui.Column(c).Fill().Background(th.Surface).Children(func() {
		// 顶部筛选栏
		ui.Column(c).FillWidth().Padding(12).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(th.Border).Children(func() {
			searchBox := components.TextBox(c, &search, components.TextBoxOptions{
				LeadingIcon: lucide.Search(),
			}).FillWidth().Height(32).Placeholder("筛选章节")
			if searchBox.Changed() {
				a.WS.Lock()
				a.WS.ChapterSearch = search
				a.WS.EditingChapID = 0
				a.WS.EditingChapTitle = ""
				a.WS.Unlock()
			}

			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
				if components.Checkbox(c, &onlyShort, fmt.Sprintf("仅短章 (<%d字)", threshold)).Changed() {
					a.WS.Lock()
					a.WS.OnlyShortChapters = onlyShort
					a.WS.EditingChapID = 0
					a.WS.EditingChapTitle = ""
					a.WS.Unlock()
				}
				if onlyShort && len(filtered) > 0 {
					if components.Button(c, "全部合并", components.ButtonGhost).Height(26).PaddingX(6).FontSize(12.5).Clicked() {
						a.setChaptersState(filtered, "excluded")
					}
				} else {
					ui.Text(c, fmt.Sprintf("%d 项", len(filtered))).
						Font(folioMonoFont).FontSize(12.5).FontFeatures("tnum").TextColor(th.TextMuted)
				}
			})

			if hasModified {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
					ui.Text(c, "已调整章节状态").FontSize(12.5).TextColor(th.TextMuted)
					if components.Button(c, "全部还原", components.ButtonLink).FontSize(12.5).Clicked() {
						a.resetAllChaptersState()
					}
				})
			}
		})

		// 章节列表主体
		if len(filtered) == 0 {
			ui.Column(c).FillWidth().Grow(1).Center().Padding(24).Children(func() {
				ui.Text(c, "无匹配章节").FontSize(13.5).TextColor(th.TextMuted)
			})
		} else {
			a.chapterListState.Selected = &a.selectedChapIdx
			a.chapterListState.Key = func(i int) any { return filtered[i].ID }
			a.chapterListState.Label = func(i int) string { return displayChapterTitle(filtered[i]) }
			a.chapterListState.OnChange = func() {
				if a.selectedChapIdx >= 0 && a.selectedChapIdx < len(filtered) {
					id := filtered[a.selectedChapIdx].ID
					a.WS.safeGoDetached(func() { a.WS.SelectChapter(id) })
				}
			}

			ui.Box(c).FillWidth().Grow(1).Padding(8).Children(func() {
				components.List(c, &a.chapterListState, len(filtered), func(i int) {
					ch := filtered[i]
					a.viewChapterRow(c, ch, ch.ID == selectedID, ch.ID == editingID, editingTitle)
				}).Fill()
			})
		}

		// 底部操作条
		ui.Row(c).FillWidth().Padding(10, 12).Gap(8).
			BorderWidth(1, 0, 0, 0).BorderColor(th.Border).Children(func() {
			if components.Button(c, "手动插章", components.ButtonSecondary).Grow(1).Height(32).FontSize(13).Clicked() {
				a.WS.Lock()
				a.WS.ShowInsertDialog = true
				a.WS.InsertLineText = ""
				a.WS.InsertTitle = ""
				a.WS.Unlock()
			}
			if components.Button(c, "分章规则", components.ButtonGhost).Grow(1).Height(32).FontSize(13).Clicked() {
				a.WS.Lock()
				a.WS.ShowSplitRuleDialog = true
				a.WS.Unlock()
			}
			if lm.Compact && selectedID != 0 {
				if components.Button(c, "查看正文", components.ButtonPrimary).Grow(1).Height(32).FontSize(13).Clicked() {
					a.compactChapView = 1
				}
			}
		})
	})
}

func (a *AppUI) viewChapterRow(c *ui.Context, ch ChapterItem, isSelected, isEditing bool, editVal string) {
	th := c.Theme()
	ft := FolioTokens(th.Dark)

	row := ui.Column(c).FillWidth().Padding(8, 10).Gap(2).Children(func() {
		if isEditing {
			val := editVal
			box := components.TextBox(c, &val, components.TextBoxOptions{}).
				FillWidth().Height(30).Placeholder("输入章节标题").
				Background(th.Surface).Border(1, ft.AccentMark).AutoFocus()
			if box.Changed() {
				a.WS.Lock()
				a.WS.EditingChapTitle = val
				a.WS.Unlock()
			}
			if box.Submitted() {
				a.commitChapterRename(ch.ID, val)
			}
			if box.Shortcut(0, ui.KeyEscape) {
				a.WS.Lock()
				a.WS.EditingChapID = 0
				a.WS.EditingChapTitle = ""
				a.WS.Unlock()
			}
			ui.Row(c).Gap(6).PaddingTop(4).Children(func() {
				if components.Button(c, "确定", components.ButtonPrimary).Height(26).PaddingX(10).FontSize(12.5).Clicked() {
					a.commitChapterRename(ch.ID, val)
				}
				if components.Button(c, "取消", components.ButtonGhost).Height(26).PaddingX(10).FontSize(12.5).Clicked() {
					a.WS.Lock()
					a.WS.EditingChapID = 0
					a.WS.Unlock()
				}
			})
			return
		}

		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			titleColor := th.Text
			if ch.State == "excluded" {
				titleColor = th.Warning
			} else if ch.State == "purged" {
				titleColor = th.TextMuted
			}
			weight := 400
			if isSelected {
				weight = 500
			}
			ui.Text(c, displayChapterTitle(ch)).FontSize(14).FontWeight(weight).
				TextColor(titleColor).SingleLine().Grow(1).Shrink(1).TruncateMiddle()

			switch {
			case ch.State == "excluded":
				a.folioInlineTag(c, "合并", ft.WarningSoft, th.Warning)
			case ch.State == "purged":
				a.folioInlineTag(c, "删除", ft.DangerSoft, th.Danger)
			case ch.Custom:
				a.folioInlineTag(c, "手动", ft.AccentSoft, ft.AccentMark)
			}
		})

		ui.Text(c, fmt.Sprintf("L%d–%d · %d 字", ch.StartLine, ch.EndLine, ch.CharCount)).
			Font(folioMonoFont).FontSize(12.5).FontFeatures("tnum").TextColor(th.TextMuted)
	})

	if row.DoubleClicked() && !isEditing {
		a.WS.Lock()
		a.WS.EditingChapID = ch.ID
		a.WS.EditingChapTitle = ch.Title
		a.WS.Unlock()
	}

	components.ContextMenu(c, row, func(m *components.Menu) {
		if m.Item("重命名章节").Shortcut("F2").Chosen() {
			a.WS.Lock()
			a.WS.EditingChapID = ch.ID
			a.WS.EditingChapTitle = ch.Title
			a.WS.Unlock()
		}
		m.Separator()
		if m.Item("正常保留（独立章节）").Checked(ch.State == "normal").Chosen() {
			a.setSingleChapterState(ch.ID, "normal")
		}
		if m.Item("移出目录（合并正文到上一章）").Checked(ch.State == "excluded").Chosen() {
			a.setSingleChapterState(ch.ID, "excluded")
		}
		if m.Item("彻底删除该章正文").Checked(ch.State == "purged").Chosen() {
			a.setSingleChapterState(ch.ID, "purged")
		}
	})
}

func (a *AppUI) folioInlineTag(c *ui.Context, text string, bg, fg ui.Color) {
	ui.Row(c).Padding(1, 6).Radius(4).Background(bg).Shrink(0).Children(func() {
		ui.Text(c, text).FontSize(12).TextColor(fg).SingleLine()
	})
}

func (a *AppUI) commitChapterRename(chapID int, newTitle string) {
	trimmed := strings.TrimSpace(newTitle)
	a.WS.Lock()
	for i := range a.WS.Chapters {
		if a.WS.Chapters[i].ID == chapID {
			a.WS.Chapters[i].Title = trimmed
			if a.WS.SelectedChapID == chapID && a.WS.Preview != nil {
				a.WS.Preview.Title = trimmed
			}
			a.WS.ChaptersVersion++
			break
		}
	}
	a.WS.EditingChapID = 0
	a.WS.EditingChapTitle = ""
	a.WS.Unlock()
}

func (a *AppUI) setSingleChapterState(chapID int, state string) {
	a.WS.Lock()
	for i := range a.WS.Chapters {
		if a.WS.Chapters[i].ID == chapID {
			a.WS.Chapters[i].State = state
			a.WS.ChaptersVersion++
			break
		}
	}
	a.WS.Unlock()
}

func (a *AppUI) setChaptersState(targets []ChapterItem, state string) {
	idSet := make(map[int]struct{}, len(targets))
	for _, t := range targets {
		idSet[t.ID] = struct{}{}
	}
	a.WS.Lock()
	changed := false
	for i := range a.WS.Chapters {
		if _, ok := idSet[a.WS.Chapters[i].ID]; ok {
			a.WS.Chapters[i].State = state
			changed = true
		}
	}
	if changed {
		a.WS.ChaptersVersion++
	}
	a.WS.Unlock()
}

func (a *AppUI) resetAllChaptersState() {
	a.WS.Lock()
	changed := false
	for i := range a.WS.Chapters {
		if a.WS.Chapters[i].State != "normal" {
			a.WS.Chapters[i].State = "normal"
			changed = true
		}
	}
	if changed {
		a.WS.ChaptersVersion++
	}
	a.WS.Unlock()
}

func filterChapters(list []ChapterItem, query string, onlyShort bool, threshold int) []ChapterItem {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]ChapterItem, 0, len(list))
	for _, ch := range list {
		if onlyShort && ch.CharCount >= threshold {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(displayChapterTitle(ch)), q) {
			continue
		}
		out = append(out, ch)
	}
	return out
}

func hasModifiedChapters(list []ChapterItem) bool {
	for _, ch := range list {
		if ch.State != "normal" {
			return true
		}
	}
	return false
}

func displayChapterTitle(ch ChapterItem) string {
	if strings.TrimSpace(ch.Title) == "" {
		return fmt.Sprintf("卷前段 · 第 %d 行起", ch.StartLine)
	}
	return ch.Title
}

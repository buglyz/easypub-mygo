package desktop

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
)

func (a *AppUI) viewInsertChapterDialog(c *ui.Context) {
	a.WS.Lock()
	open := a.WS.ShowInsertDialog
	lineStr := a.WS.InsertLineText
	title := a.WS.InsertTitle
	totalLines := 0
	if a.WS.Book != nil {
		totalLines = a.WS.Book.TotalLines
	}
	a.WS.Unlock()

	if !open {
		return
	}

	th := c.Theme()
	lm := currentLayout(c)
	dlgW := min(float32(420), max(float32(300), lm.WinW-48))
	components.Dialog(c, &open, components.DialogOptions{
		Label: "手动插入章节",
	}, func(panel ui.Element) {
		panel.Width(dlgW).Padding(lm.CardPad()).Children(func() {
			ui.Column(c).FillWidth().Gap(16).Children(func() {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					ui.Text(c, "按行号插入新章节").FontSize(15).FontWeight(500).TextColor(th.Text)
					ui.Text(c, fmt.Sprintf("输入 1–%d 之间的原始行号，相邻章节区间将自动重算", totalLines)).
						FontSize(12).TextColor(th.TextMuted)
				})

				fieldRowWithHint(c, "起始行号", "从 1 开始计数", func() {
					box := components.TextBox(c, &lineStr, components.TextBoxOptions{}).FillWidth().Height(32).Placeholder("例如 128")
					if box.Changed() {
						a.WS.Lock()
						a.WS.InsertLineText = lineStr
						a.WS.Unlock()
					}
				})

				fieldRowWithHint(c, "章节标题", "留空则取该行内容", func() {
					box := components.TextBox(c, &title, components.TextBoxOptions{}).FillWidth().Height(32).Placeholder("例如 第2章 新的起点")
					if box.Changed() {
						a.WS.Lock()
						a.WS.InsertTitle = title
						a.WS.Unlock()
					}
				})

				ui.Row(c).FillWidth().Justify(ui.End).Gap(8).PaddingTop(4).Children(func() {
					if components.Button(c, "取消", components.ButtonOutline).Height(32).PaddingX(12).FontSize(12.5).Clicked() {
						open = false
					}
					if components.Button(c, "插入章节", components.ButtonPrimary).Height(32).PaddingX(14).FontSize(12.5).Clicked() {
						lineNo, err := strconv.Atoi(strings.TrimSpace(lineStr))
						if err != nil {
							a.WS.SetToast("请输入有效的整数行号", true)
						} else {
							a.applyInsertChapter(lineNo, title)
							open = false
						}
					}
				})
			})
		})
	})

	if !open {
		a.WS.Lock()
		a.WS.ShowInsertDialog = false
		a.WS.Unlock()
	}
}

func (a *AppUI) applyInsertChapter(lineNo int, title string) {
	a.WS.Lock()
	existing := make([]ChapterItem, len(a.WS.Chapters))
	copy(existing, a.WS.Chapters)
	splitCfg := a.WS.Cfg.Split
	a.WS.Unlock()

	updated, err := a.WS.Service.InsertChapterAtLine(existing, lineNo, title, splitCfg)
	if err != nil {
		a.WS.SetToast(err.Error(), true)
		return
	}
	var newID int
	for _, ch := range updated {
		if ch.StartLine == lineNo {
			newID = ch.ID
			break
		}
	}
	a.WS.Lock()
	a.WS.Chapters = updated
	a.WS.ChaptersVersion++
	a.WS.Unlock()
	if newID != 0 {
		a.WS.safeGoDetached(func() { a.WS.SelectChapter(newID) })
	}
	a.WS.SetToast(fmt.Sprintf("已在第 %d 行插入新章节", lineNo), false)
}

func (a *AppUI) viewSplitRuleDialog(c *ui.Context) {
	a.WS.Lock()
	open := a.WS.ShowSplitRuleDialog
	// split 是本弹窗内所有分章字段的唯一写回源：输入框回调只改 split，
	// 最后统一写回 Cfg.Split，避免用旧拷贝整体覆盖刚编辑的附加正则。
	split := a.WS.Cfg.Split
	presets := a.WS.Cfg.Presets
	addRegText := a.WS.AdditionalRegText
	hasBook := a.WS.Book != nil
	busy := a.WS.Task.Busy()
	a.WS.Unlock()

	if !open {
		return
	}

	th := c.Theme()
	ft := FolioTokens(th.Dark)
	lm := currentLayout(c)
	dlgW := min(float32(540), max(float32(320), lm.WinW-48))
	maxH := min(float32(620), max(float32(380), lm.WinH-80))
	scrollMaxH := max(float32(200), maxH-160)
	dirty := false

	components.Dialog(c, &open, components.DialogOptions{
		Label: "分章规则设置",
	}, func(panel ui.Element) {
		panel.Width(dlgW).MaxHeight(maxH).Padding(lm.CardPad()).Children(func() {
			ui.Column(c).FillWidth().Gap(16).Children(func() {
				ui.Text(c, "章节识别与段落规则").FontSize(16).FontWeight(500).TextColor(th.Text)

				ui.Scroll(c).FillWidth().MaxHeight(scrollMaxH).Children(func() {
					ui.Column(c).FillWidth().Gap(12).PaddingRight(8).Children(func() {
						modeOptions := []components.NativeSelectOption[string]{
							{Value: "auto", Label: "自动识别"},
							{Value: "simple", Label: "简易三段式正则"},
							{Value: "full", Label: "完整正则表达式"},
							{Value: "count", Label: "按固定字数切分"},
							{Value: "whole", Label: "整本不分章"},
						}
						fieldRow(c, "分章模式", func() {
							sel := components.NativeSelect(c, &split.Mode, modeOptions)
							sel.Trigger.FillWidth().Height(32)
							if sel.Changed() {
								dirty = true
							}
						})

						switch split.Mode {
						case "simple":
							ui.Row(c).FillWidth().Gap(12).Children(func() {
								ui.Column(c).Grow(1).Gap(6).Children(func() {
									ui.Text(c, "前段标识").FontSize(12).TextColor(ft.Secondary)
									if components.TextBox(c, &split.SimpleRegP1, components.TextBoxOptions{}).FillWidth().Height(32).Changed() {
										dirty = true
									}
								})
								ui.Column(c).Grow(1).Gap(6).Children(func() {
									ui.Text(c, "尾段标识").FontSize(12).TextColor(ft.Secondary)
									if components.TextBox(c, &split.SimpleRegP3, components.TextBoxOptions{}).FillWidth().Height(32).Changed() {
										dirty = true
									}
								})
							})
							numOpts := []components.NativeSelectOption[int]{
								{Value: 0, Label: "阿拉伯 / 中文数字混合"},
								{Value: 1, Label: "仅中文数字"},
								{Value: 2, Label: "仅阿拉伯数字"},
							}
							fieldRow(c, "序号类型", func() {
								sel := components.NativeSelect(c, &split.SimpleRegP2, numOpts)
								sel.Trigger.FillWidth().Height(32)
								if sel.Changed() {
									dirty = true
								}
							})
							fieldRowWithHint(c, "扩展尾段", "选填", func() {
								if components.TextBox(c, &split.SimpleRegExt, components.TextBoxOptions{}).FillWidth().Height(32).Changed() {
									dirty = true
								}
							})
							if components.Checkbox(c, &split.SimpleRegLeadingSpace, "允许行首空白字符").Changed() {
								dirty = true
							}

						case "full":
							fieldRow(c, "完整正则表达式", func() {
								if components.TextBox(c, &split.FullReg, components.TextBoxOptions{}).FillWidth().Height(32).Changed() {
									dirty = true
								}
							})
							if len(presets.FullRegs) > 0 {
								chosen := ""
								pOpts := make([]components.NativeSelectOption[string], 0, len(presets.FullRegs)+1)
								pOpts = append(pOpts, components.NativeSelectOption[string]{Value: "", Label: "快速套用预置正则"})
								for _, r := range presets.FullRegs {
									pOpts = append(pOpts, components.NativeSelectOption[string]{Value: r, Label: r})
								}
								sel := components.NativeSelect(c, &chosen, pOpts)
								sel.Trigger.FillWidth().Height(32)
								if sel.Changed() && chosen != "" {
									split.FullReg = chosen
									dirty = true
								}
							}

						case "count":
							cnt := float64(split.SplitCount)
							fieldRow(c, "每章字数", func() {
								n := components.NumberInput(c, &cnt, 500, 200000, 500)
								n.FillWidth().Height(32)
								if n.Changed() {
									split.SplitCount = int(cnt)
									dirty = true
								}
							})
						}

						fieldRowWithHint(c, "附加章节正则", "每行一条", func() {
							addBox := components.TextBox(c, &addRegText, components.TextBoxOptions{
								Multiline: true,
							}).FillWidth().Height(72)
							if addBox.Changed() {
								a.WS.Lock()
								a.WS.AdditionalRegText = addRegText
								a.WS.Unlock()
								split.AdditionalReg = parseLines(addRegText)
								dirty = true
							}
						})

						ui.Divider(c)
						if folioSwitch(c, &split.RemoveBlankLine, "删除原文空行").Changed() {
							dirty = true
						}
						if folioSwitch(c, &split.AddSpace, "段落之间增加空行").Changed() {
							dirty = true
						}
						if split.AddSpace {
							sc := float64(split.AddSpaceCount)
							fieldRow(c, "段间空行数", func() {
								n := components.NumberInput(c, &sc, 1, 5, 1)
								n.FillWidth().Height(32)
								if n.Changed() {
									split.AddSpaceCount = int(sc)
									dirty = true
								}
							})
						}
						if folioSwitch(c, &split.ForceEmptyChapter, "保留无正文空章节").Changed() {
							dirty = true
						}
					})
				})

				if dirty {
					a.WS.Lock()
					a.WS.Cfg.Split = split
					a.WS.Unlock()
				}

				ui.Row(c).FillWidth().Justify(ui.End).Gap(8).PaddingTop(4).Children(func() {
					if components.Button(c, "关闭", components.ButtonOutline).Height(32).PaddingX(12).FontSize(12.5).Clicked() {
						open = false
					}
					if hasBook {
						if folioPrimaryButton(c, "应用并重新识别", 32, 14, 12.5, busy, "").Clicked() {
							open = false
							a.WS.RedetectChaptersAsync()
						}
					}
				})
			})
		})
	})

	if !open {
		a.WS.Lock()
		a.WS.ShowSplitRuleDialog = false
		a.WS.Unlock()
	}
}

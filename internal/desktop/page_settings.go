package desktop

import (
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
)

func (a *AppUI) viewSettingsPage(c *ui.Context) {
	th := c.Theme()
	ft := FolioTokens(th.Dark)
	lm := currentLayout(c)
	cardPad := lm.CardPad()

	a.WS.Lock()
	adv := a.WS.Cfg.Advanced
	cfgPath := a.WS.Cfg.ConfigPath
	shortThreshold := a.WS.ShortChapThreshold
	ver := a.WS.Service.Version()
	a.WS.Unlock()

	// 只把 Cfg.Advanced 当渲染初值：任何控件变更都走字段级 setter，
	// 避免用旧值还原顶栏图钉刚改的 AlwaysOnTop。
	outToSrc := adv.OutputToSrc
	outFolder := adv.OutputFolder
	enableMobi := adv.EnableMobi
	compress := adv.KindleGenCompress
	alwaysOnTop := adv.AlwaysOnTop

	ui.Scroll(c).Fill().Padding(lm.PagePad()).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(760).Gap(16).Children(func() {
				ui.Column(c).FillWidth().Gap(2).PaddingX(4).Children(func() {
					ui.Text(c, "偏好设置").FontSize(17).FontWeight(500).TextColor(th.Text)
					ui.Text(c, "输出策略、内置 MOBI 引擎与 config.xml 配置管理").FontSize(13).TextColor(th.TextMuted)
				})

				// 卡片 1：输出目录策略
				ui.Column(c).FillWidth().Padding(cardPad).Gap(12).
					Background(th.Surface).Border(1, th.Border).Radius(12).Children(func() {
					sectionLabel(c, "输出目录策略")

					if folioSwitch(c, &outToSrc, "默认输出到源 TXT 所在目录").Changed() {
						a.WS.SetOutputToSrc(outToSrc)
					}
					if !outToSrc {
						fieldRow(c, "统一输出目录", func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
								box := components.TextBox(c, &outFolder, components.TextBoxOptions{}).
									Grow(1).Shrink(1).Height(32).Placeholder("选择默认输出文件夹")
								if box.Changed() {
									a.WS.SetOutputFolder(outFolder)
								}
								if components.Button(c, "浏览", components.ButtonOutline).Height(34).PaddingX(12).FontSize(13).Clicked() {
									a.pickDirectoryAsync("选择默认输出目录", func(dir string) {
										a.WS.SetOutputFolder(dir)
										a.Invalidate()
									})
								}
							})
						})
					}
				})

				// 卡片 2：MOBI 输出
				ui.Column(c).FillWidth().Padding(cardPad).Gap(12).
					Background(th.Surface).Border(1, th.Border).Radius(12).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Wrap().Children(func() {
						sectionLabel(c, "MOBI6 内置引擎")
						ui.Text(c, "纯 Go 实现 · 免 KindleGen").Font(folioMonoFont).FontSize(12.5).TextColor(th.TextMuted)
					})

					if folioSwitch(c, &enableMobi, "生成 EPUB 后自动输出 MOBI").Changed() {
						a.WS.SetEnableMobi(enableMobi)
					}

					if enableMobi {
						renderCompSelect := func(fill bool) {
							col := ui.Column(c).Gap(6)
							if fill {
								col.FillWidth()
							} else {
								col.Width(276).Shrink(0)
							}
							col.Children(func() {
								ui.Text(c, "压缩算法").FontSize(13).TextColor(ft.Secondary)
								compOpts := []components.NativeSelectOption[int]{
									{Value: 0, Label: "不压缩 (-c0)"},
									{Value: 1, Label: "PalmDOC LZ77 标准压缩 (-c1)"},
									{Value: 2, Label: "HUFF/CDIC 高压缩 (-c2)"},
								}
								sel := components.NativeSelect(c, &compress, compOpts)
								sel.Trigger.FillWidth().Height(32)
								if sel.Changed() {
									a.WS.SetKindleGenCompress(compress)
								}
							})
						}
						renderCompNote := func(fill bool) {
							col := ui.Column(c).Gap(6)
							if fill {
								col.FillWidth()
							} else {
								col.Grow(1).Shrink(1)
							}
							col.Children(func() {
								ui.Text(c, "兼容说明").FontSize(13).TextColor(ft.Secondary)
								ui.Text(c, "内置标准 MOBI6 生成器（含 NCX 目录索引与封面 JPEG 转码），支持全平台与 ARM 设备").
									FontSize(13).LineHeight(1.45).TextColor(th.TextMuted).PaddingTop(4)
							})
						}
						if lm.StackFormPairs() {
							ui.Column(c).FillWidth().Gap(12).Children(func() {
								renderCompSelect(true)
								renderCompNote(true)
							})
						} else {
							ui.Row(c).FillWidth().Gap(16).Children(func() {
								renderCompSelect(false)
								renderCompNote(false)
							})
						}
					}
				})

				// 卡片 3：工作台与配置文件
				ui.Column(c).FillWidth().Padding(cardPad).Gap(16).
					Background(th.Surface).Border(1, th.Border).Radius(12).Children(func() {
					sectionLabel(c, "工作台与配置文件")

					renderThreshold := func(fill bool) {
						col := ui.Column(c).Gap(6)
						if fill {
							col.FillWidth()
						} else {
							col.Width(220)
						}
						col.Children(func() {
							ui.Text(c, "短章筛选字数阈值").FontSize(13).TextColor(ft.Secondary)
							thVal := float64(shortThreshold)
							n := components.NumberInput(c, &thVal, 50, 5000, 50)
							n.FillWidth().Height(32)
							if n.Changed() {
								a.WS.SetShortChapThreshold(int(math.Round(thVal)))
							}
						})
					}
					renderPin := func(fill bool) {
						col := ui.Column(c)
						if fill {
							col.FillWidth()
						} else {
							col.Grow(1).PaddingTop(20)
						}
						col.Children(func() {
							if folioSwitch(c, &alwaysOnTop, "窗口总在最前").Changed() {
								a.WS.SetAlwaysOnTop(alwaysOnTop)
								if a.Win != nil {
									a.Win.SetAlwaysOnTop(alwaysOnTop)
								}
							}
						})
					}
					if lm.StackFormPairs() {
						ui.Column(c).FillWidth().Gap(12).Children(func() {
							renderThreshold(true)
							renderPin(true)
						})
					} else {
						ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
							renderThreshold(false)
							renderPin(false)
						})
					}

					ui.Divider(c)

					ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Wrap().Children(func() {
						ui.Column(c).Gap(2).Grow(1).Shrink(1).MinWidth(0).Children(func() {
							ui.Text(c, "当前配置文件（兼容原版 EasyPub config.xml）").FontSize(12.5).TextColor(th.TextMuted)
							ui.Text(c, cfgPath).Font(folioMonoFont).FontSize(13).TextColor(th.Text).SingleLine().TruncateMiddle()
						})
						ui.Row(c).Gap(8).Shrink(0).Children(func() {
							if components.Button(c, "导入配置", components.ButtonOutline).Height(32).PaddingX(12).FontSize(13).Clicked() {
								a.pickConfigFileAsync()
							}
							if components.Button(c, "保存配置", components.ButtonPrimary).Height(32).PaddingX(12).FontSize(13).Clicked() {
								a.saveCurrentConfig()
							}
						})
					})
				})

				ui.Text(c, "EasyPub Desktop "+ver+" · MyGo & Onevra").
					Font(folioMonoFont).FontSize(12.5).TextColor(th.TextMuted).FillWidth().TextAlign(ui.Center)
			})
		})
	})
}

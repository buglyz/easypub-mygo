package desktop

import (
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
)

func (a *AppUI) viewSettingsPage(c *ui.Context) {
	th := c.Theme()

	a.WS.Lock()
	adv := a.WS.Cfg.Advanced
	cfgPath := a.WS.Cfg.ConfigPath
	shortThreshold := a.WS.ShortChapThreshold
	ver := a.WS.Service.Version()
	a.WS.Unlock()

	// 只把 Cfg.Advanced 当渲染初值：任何控件变更都走字段级 setter，
	// 不再把整份 AdvancedConfig 写回，避免用旧值还原侧边栏图钉刚改的 AlwaysOnTop。
	outToSrc := adv.OutputToSrc
	outFolder := adv.OutputFolder
	enableMobi := adv.EnableMobi
	compress := adv.KindleGenCompress
	alwaysOnTop := adv.AlwaysOnTop

	ui.Scroll(c).Fill().Padding(24, 32).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(760).Gap(18).Children(func() {
				// 卡片 1：输出策略
				ui.Column(c).FillWidth().Padding(20).Gap(12).
					Background(th.Surface).Border(1, th.Border).Radius(12).Children(func() {
					sectionLabel(c, "输出目录策略")

					if components.Switch(c, &outToSrc, "默认输出到源 TXT 所在目录").Changed() {
						a.WS.SetOutputToSrc(outToSrc)
					}
					if !outToSrc {
						fieldRow(c, "指定统一输出目录", func() {
							ui.Row(c).FillWidth().Gap(8).Children(func() {
								box := components.TextBox(c, &outFolder, components.TextBoxOptions{}).Grow(1).Shrink(1).Placeholder("选择默认输出文件夹")
								if box.Changed() {
									a.WS.SetOutputFolder(outFolder)
								}
								if components.Button(c, "浏览", components.ButtonOutline).Height(32).FontSize(12).Clicked() {
									a.pickDirectoryAsync("选择默认输出目录", func(dir string) {
										a.WS.SetOutputFolder(dir)
										a.Invalidate()
									})
								}
							})
						})
					}
				})

				// 卡片 2：MOBI 输出（纯 Go 内置引擎）
				ui.Column(c).FillWidth().Padding(20).Gap(12).
					Background(th.Surface).Border(1, th.Border).Radius(12).Children(func() {
					sectionLabel(c, "MOBI 生成（内置纯 Go 引擎，免安装 KindleGen）")

					if components.Switch(c, &enableMobi, "生成 EPUB 后自动输出 MOBI（支持全平台/ARM）").Changed() {
						a.WS.SetEnableMobi(enableMobi)
					}

					if enableMobi {
						ui.Row(c).FillWidth().Gap(14).Children(func() {
							ui.Column(c).Width(240).Gap(5).Children(func() {
								ui.Text(c, "压缩算法").FontSize(12).TextColor(th.Text)
								compOpts := []components.NativeSelectOption[int]{
									{Value: 0, Label: "不压缩 (-c0)"},
									{Value: 1, Label: "PalmDOC LZ77 标准压缩 (-c1)"},
									{Value: 2, Label: "HUFF/CDIC 高压缩 (-c2)"},
								}
								sel := components.NativeSelect(c, &compress, compOpts)
								sel.Trigger.FillWidth()
								if sel.Changed() {
									a.WS.SetKindleGenCompress(compress)
								}
							})
							ui.Column(c).Grow(1).Shrink(1).Gap(5).Children(func() {
								ui.Text(c, "兼容说明").FontSize(12).TextColor(th.Text)
								ui.Text(c, "内置标准 MOBI6 引擎（含 NCX 目录索引与封面 JPEG 转码），无需外部 kindlegen.exe。").
									FontSize(11.5).TextColor(th.TextMuted).PaddingTop(6)
							})
						})
					}
				})

				// 卡片 3：工作台与配置文件
				ui.Column(c).FillWidth().Padding(20).Gap(14).
					Background(th.Surface).Border(1, th.Border).Radius(12).Children(func() {
					sectionLabel(c, "工作台与 EasyPub 配置文件")

					ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Width(220).Gap(5).Children(func() {
							ui.Text(c, "短章筛选字数阈值").FontSize(12).TextColor(th.Text)
							thVal := float64(shortThreshold)
							n := components.NumberInput(c, &thVal, 50, 5000, 50)
							n.FillWidth()
							if n.Changed() {
								a.WS.SetShortChapThreshold(int(math.Round(thVal)))
							}
						})
						ui.Column(c).Grow(1).PaddingTop(16).Children(func() {
							if components.Switch(c, &alwaysOnTop, "窗口总在最前").Changed() {
								a.WS.SetAlwaysOnTop(alwaysOnTop)
								if a.Win != nil {
									a.Win.SetAlwaysOnTop(alwaysOnTop)
								}
							}
						})
					})

					ui.Divider(c)

					ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Children(func() {
						ui.Column(c).Gap(2).Grow(1).Shrink(1).Children(func() {
							ui.Text(c, "当前配置文件（与原版 EasyPub config.xml 兼容）").FontSize(11.5).TextColor(th.TextMuted)
							ui.Text(c, cfgPath).FontSize(12).TextColor(th.Text).TruncateMiddle()
						})
						ui.Row(c).Gap(8).Shrink(0).Children(func() {
							if components.Button(c, "导入外部配置", components.ButtonOutline).Height(30).FontSize(12).Clicked() {
								a.pickConfigFileAsync()
							}
							if components.Button(c, "保存配置", components.ButtonPrimary).Height(30).FontSize(12).Clicked() {
								a.saveCurrentConfig()
							}
						})
					})
				})

				ui.Text(c, "EasyPub Desktop "+ver+" · Powered by MyGo & Onevra").
					FontSize(11).TextColor(th.TextMuted).FillWidth().TextAlign(ui.Center)
			})
		})
	})
}

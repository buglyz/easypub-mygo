package desktop

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
)

func (a *AppUI) viewBatchPage(c *ui.Context) {
	th := c.Theme()
	ft := FolioTokens(th.Dark)
	lm := currentLayout(c)
	cardPad := lm.CardPad()
	errMaxW := float32(260)
	if lm.Compact {
		errMaxW = 150
	}

	a.WS.Lock()
	inDir := a.WS.BatchInputDir
	outDir := a.WS.BatchOutputDir
	author := a.WS.BatchAuthor
	skipExist := a.WS.BatchSkipExist
	jobs := a.WS.BatchJobs
	enableMobi := a.WS.BatchEnableMobi
	bp := a.WS.Batch
	// 互斥状态统一读 TaskState：批量运行中不允许任何单本任务，反之亦然。
	task := a.WS.Task
	running := task == TaskBatch
	items := make([]BatchItemResult, len(bp.Items))
	copy(items, bp.Items)
	a.WS.Unlock()

	ui.Scroll(c).Fill().Padding(lm.PagePad()).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(840).Gap(16).Children(func() {
				// 页面标题行
				ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(10).Wrap().PaddingX(4).Children(func() {
					ui.Column(c).Gap(2).Children(func() {
						ui.Text(c, "批量目录转换").FontSize(17).FontWeight(500).TextColor(th.Text)
						ui.Text(c, "扫描目录下全部 .txt / .utf8 / .gbk 文件并发生成 EPUB").FontSize(13).TextColor(th.TextMuted)
					})
					if running {
						ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
							components.Spinner(c, components.SpinnerRing).Width(14).Height(14)
							ui.Text(c, fmt.Sprintf("转换中 %d / %d", bp.Done, bp.Total)).
								Font(folioMonoFont).FontSize(13).FontFeatures("tnum").TextColor(th.Text)
						})
					} else if bp.CanceledFlag {
						ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
							renderStatusDot(c, th.Warning)
							ui.Text(c, "已取消").FontSize(13).TextColor(th.Warning)
						})
					}
				})

				// 参数配置卡片
				ui.Column(c).FillWidth().Padding(cardPad).Gap(16).
					Background(th.Surface).Border(1, th.Border).Radius(12).Children(func() {
					fieldRowWithHint(c, "输入目录", "支持直接拖入文件夹到窗口", func() {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
							box := components.TextBox(c, &inDir, components.TextBoxOptions{}).
								Grow(1).Shrink(1).Height(32).Placeholder("选择包含 TXT 的目录").Disabled(running)
							if box.Changed() {
								a.WS.Lock()
								a.WS.BatchInputDir = inDir
								a.WS.Unlock()
							}
							if components.Button(c, "选择目录", components.ButtonOutline).Height(34).PaddingX(12).FontSize(13).Disabled(running).Clicked() {
								a.pickDirectoryAsync("选择 TXT 输入目录", func(dir string) {
									a.WS.Lock()
									a.WS.BatchInputDir = dir
									if a.WS.BatchOutputDir == "" {
										a.WS.BatchOutputDir = dir
									}
									a.WS.Unlock()
									a.Invalidate()
								})
							}
						})
					})

					fieldRowWithHint(c, "输出目录", "留空则输出到输入目录", func() {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
							box := components.TextBox(c, &outDir, components.TextBoxOptions{}).
								Grow(1).Shrink(1).Height(32).Placeholder("默认与输入目录相同").Disabled(running)
							if box.Changed() {
								a.WS.Lock()
								a.WS.BatchOutputDir = outDir
								a.WS.Unlock()
							}
							if components.Button(c, "选择目录", components.ButtonOutline).Height(34).PaddingX(12).FontSize(13).Disabled(running).Clicked() {
								a.pickDirectoryAsync("选择 EPUB 输出目录", func(dir string) {
									a.WS.Lock()
									a.WS.BatchOutputDir = dir
									a.WS.Unlock()
									a.Invalidate()
								})
							}
						})
					})

					renderAuthor := func(fill bool) {
						col := ui.Column(c).Gap(6)
						if fill {
							col.FillWidth()
						} else {
							col.Grow(1).Shrink(1)
						}
						col.Children(func() {
							ui.Text(c, "统一作者").FontSize(13).TextColor(ft.Secondary)
							box := components.TextBox(c, &author, components.TextBoxOptions{}).
								FillWidth().Height(32).Placeholder("选填").Disabled(running)
							if box.Changed() {
								a.WS.Lock()
								a.WS.BatchAuthor = author
								a.WS.Unlock()
							}
						})
					}
					renderJobs := func(fill bool) {
						col := ui.Column(c).Gap(6)
						if fill {
							col.FillWidth()
						} else {
							col.Width(160)
						}
						col.Children(func() {
							ui.Text(c, "并发线程数").FontSize(13).TextColor(ft.Secondary)
							jf := float64(jobs)
							n := components.NumberInput(c, &jf, 1, 32, 1)
							n.FillWidth().Height(32).Disabled(running)
							if n.Changed() {
								a.WS.Lock()
								a.WS.BatchJobs = int(math.Round(jf))
								a.WS.Unlock()
							}
						})
					}
					if lm.StackFormPairs() {
						ui.Column(c).FillWidth().Gap(12).Children(func() {
							renderAuthor(true)
							renderJobs(true)
						})
					} else {
						ui.Row(c).FillWidth().Gap(16).Children(func() {
							renderAuthor(false)
							renderJobs(false)
						})
					}

					ui.Divider(c)

					ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Wrap().Children(func() {
						ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
							if components.Checkbox(c, &skipExist, "跳过已存在的 EPUB").Disabled(running).Changed() {
								a.WS.Lock()
								a.WS.BatchSkipExist = skipExist
								a.WS.Unlock()
							}
							if components.Checkbox(c, &enableMobi, "同时生成 MOBI").Disabled(running).Changed() {
								a.WS.Lock()
								a.WS.BatchEnableMobi = enableMobi
								a.WS.Unlock()
							}
						})

						ui.Row(c).Gap(8).Children(func() {
							if !running && bp.OutputDir != "" && len(items) > 0 {
								if components.Button(c, "打开输出目录", components.ButtonOutline).Height(34).PaddingX(12).FontSize(13).Clicked() {
									if err := OpenInExplorer(bp.OutputDir); err != nil {
										a.WS.SetToast("打开目录失败: "+err.Error(), true)
									}
								}
							}
							if running {
								if components.Button(c, "取消任务", components.ButtonOutline).Height(34).PaddingX(12).FontSize(13).Clicked() {
									a.WS.CancelBatch()
								}
							} else {
								if folioPrimaryButton(c, "开始批量转换", 32, 14, 12.5, strings.TrimSpace(inDir) == "" || task.Busy(), "").Clicked() {
									a.WS.StartBatchAsync()
								}
							}
						})
					})
				})

				// 进度与结果卡片
				if bp.Total > 0 || running || bp.LastError != "" {
					ui.Column(c).FillWidth().Padding(cardPad).Gap(12).
						Background(th.Surface).Border(1, th.Border).Radius(12).Children(func() {
						ratio := 0.0
						if bp.Total > 0 {
							ratio = float64(bp.Done) / float64(bp.Total)
						}
						components.Progress(c, ratio).FillWidth()

						// 静默等宽统计行
						ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Wrap().Children(func() {
							ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
								a.batchMetric(c, th.TextMuted, fmt.Sprintf("总计 %d", bp.Total))
								a.batchMetric(c, th.Success, fmt.Sprintf("成功 %d", bp.Succeeded))
								if bp.Skipped > 0 {
									a.batchMetric(c, th.TextMuted, fmt.Sprintf("跳过 %d", bp.Skipped))
								}
								if bp.Canceled > 0 {
									a.batchMetric(c, th.Warning, fmt.Sprintf("取消 %d", bp.Canceled))
								}
								if bp.Failed > 0 {
									a.batchMetric(c, th.Danger, fmt.Sprintf("失败 %d", bp.Failed))
								}
							})
							if !running && bp.Duration > 0 {
								ui.Text(c, fmt.Sprintf("耗时 %d ms", bp.Duration)).
									Font(folioMonoFont).FontSize(12.5).FontFeatures("tnum").TextColor(th.TextMuted)
							}
						})

						if bp.LastError != "" {
							ui.Row(c).FillWidth().Padding(10, 12).Gap(8).AlignItems(ui.Center).
								Background(ft.DangerSoft).Radius(8).Children(func() {
								renderStatusDot(c, th.Danger)
								ui.Text(c, bp.LastError).FontSize(13).TextColor(th.Danger).Grow(1).Shrink(1)
							})
						}

						if len(items) > 0 {
							a.batchListState.Key = func(i int) any { return items[i].Input }
							components.List(c, &a.batchListState, len(items), func(i int) {
								it := items[i]
								ui.Row(c).FillWidth().Padding(8, 12).AlignItems(ui.Center).
									Justify(ui.SpaceBetween).Gap(12).Children(func() {
									ui.Text(c, it.FileName).FontSize(14).TextColor(th.Text).SingleLine().Grow(1).Shrink(1).TruncateMiddle()
									switch it.Status {
									case "ok":
										ui.Text(c, fmt.Sprintf("%s · %d 章", it.Encoding, it.Chapters)).
											Font(folioMonoFont).FontSize(12.5).FontFeatures("tnum").TextColor(th.TextMuted)
										a.batchMetric(c, th.Success, "成功")
									case "skipped":
										a.batchMetric(c, th.TextMuted, "已跳过")
									case "canceled":
										a.batchMetric(c, th.Warning, "已取消")
									default:
										ui.Text(c, it.Error).FontSize(12.5).TextColor(th.Danger).SingleLine().MaxWidth(errMaxW).TruncateMiddle()
										a.batchMetric(c, th.Danger, "失败")
									}
								})
							}).FillWidth().Height(280).Border(1, th.Border).Radius(8)
						}
					})
				}
			})
		})
	})
}

func (a *AppUI) batchMetric(c *ui.Context, dotColor ui.Color, text string) {
	th := c.Theme()
	ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
		renderStatusDot(c, dotColor)
		ui.Text(c, text).Font(folioMonoFont).FontSize(13).FontFeatures("tnum").TextColor(th.Text)
	})
}

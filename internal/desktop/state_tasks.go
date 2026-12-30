package desktop

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// StartConvertAsync 异步执行当前单本转换。
// 批量转换或加载中一律拒绝启动，避免两个 converter 写同一个 EPUB 目标。
func (w *Workspace) StartConvertAsync() {
	w.mu.Lock()
	if w.Book == nil {
		w.mu.Unlock()
		w.SetToast("请先导入 TXT 文件", true)
		return
	}
	if !w.beginTask(TaskConverting) {
		if w.closing {
			w.mu.Unlock()
			return
		}
		msg := w.busyToast()
		w.mu.Unlock()
		w.SetToast(msg, true)
		return
	}
	w.Cfg.Split.AdditionalReg = parseLines(w.AdditionalRegText)
	coverPath := ""
	if w.Cover != nil {
		coverPath = w.Cover.Path
	}
	chs := make([]ChapterItem, len(w.Chapters))
	copy(chs, w.Chapters)
	req := ConvertRequest{
		Title:          w.Title,
		Author:         w.Author,
		OutputPath:     w.OutputPath,
		CoverImagePath: coverPath,
		ConfigPath:     w.Cfg.ConfigPath,
		Split:          w.Cfg.Split,
		Style:          w.Cfg.Style,
		Advanced:       w.Cfg.Advanced,
		Chapters:       chs,
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.convertCancel = cancel
	w.BusyMessage = "正在生成 EPUB..."

	w.startTaskLocked(func() {
		defer cancel()
		res, err := w.Service.ConvertCurrent(ctx, req)
		w.mu.Lock()
		w.Task = TaskIdle
		w.BusyMessage = ""
		w.convertCancel = nil
		switch {
		case err != nil:
			w.StatusMessage = "转换失败: " + err.Error()
			w.StatusIsError = true
			w.ToastMessage = w.StatusMessage
			w.ToastIsError = true
			w.ToastSeq++
		case res != nil && res.Partial:
			// EPUB 已落盘，只有 MOBI 阶段失败：仍记录结果，让"打开所在目录"可用，
			// 但按错误提示，避免用户以为 MOBI 也生成好了。
			w.LastConvert = res
			w.StatusMessage = res.Warning
			w.StatusIsError = true
			w.ToastMessage = res.Warning
			w.ToastIsError = true
			w.ToastSeq++
		default:
			w.LastConvert = res
			msg := fmt.Sprintf("转换成功：%s（%d 章，%d ms）", filepath.Base(res.EpubPath), res.ChapterCount, res.DurationMs)
			if res.MobiPath != "" {
				msg += " + MOBI"
			}
			if res.Renamed {
				msg += "；目标文件已存在，已另存为新文件"
			}
			if res.Warning != "" {
				msg += "；" + res.Warning
			}
			w.StatusMessage = msg
			w.StatusIsError = false
			w.ToastMessage = msg
			w.ToastIsError = false
			w.ToastSeq++
		}
		w.mu.Unlock()
		w.notify()
	})
	w.mu.Unlock()
	w.notify()
}

// StartBatchAsync 异步执行批量目录转换，逐文件实时更新进度。
// 单本加载/转换进行中一律拒绝启动。
func (w *Workspace) StartBatchAsync() {
	w.mu.Lock()
	if w.Task == TaskBatch {
		w.mu.Unlock()
		return
	}
	if !w.beginTask(TaskBatch) {
		if w.closing {
			w.mu.Unlock()
			return
		}
		msg := w.busyToast()
		w.mu.Unlock()
		w.SetToast(msg, true)
		return
	}
	if strings.TrimSpace(w.BatchInputDir) == "" {
		w.Task = TaskIdle
		w.mu.Unlock()
		w.SetToast("请先选择批量输入目录", true)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.batchCancel = cancel
	req := BatchRequest{
		InputDir:             w.BatchInputDir,
		OutputDir:            w.BatchOutputDir,
		Author:               w.BatchAuthor,
		SkipExisting:         w.BatchSkipExist,
		Jobs:                 w.BatchJobs,
		EnableMobi:           w.BatchEnableMobi,
		KindleGenCompress:    w.Cfg.Advanced.KindleGenCompress,
		KindleGenCompressSet: true,
		FontIndex:            w.Cfg.Style.FontIndex,
		ConfigPath:           w.Cfg.ConfigPath,
		EReadersPath:         w.Cfg.EReadersPath,
	}
	w.Batch = BatchProgress{
		Running:   true,
		OutputDir: req.OutputDir,
	}

	w.startTaskLocked(func() {
		defer cancel()
		resp, err := w.Service.RunBatchConvert(ctx, req, func(done, total int, item BatchItemResult) {
			w.mu.Lock()
			w.Batch.Done = done
			w.Batch.Total = total
			w.Batch.Items = append(w.Batch.Items, item)
			switch item.Status {
			case "ok":
				w.Batch.Succeeded++
			case "skipped":
				w.Batch.Skipped++
			case "canceled":
				w.Batch.Canceled++
				w.Batch.CanceledFlag = true
			default:
				w.Batch.Failed++
			}
			w.mu.Unlock()
			w.notify()
		})
		w.mu.Lock()
		w.Task = TaskIdle
		w.Batch.Running = false
		w.batchCancel = nil
		if err != nil {
			w.Batch.LastError = err.Error()
			w.StatusMessage = "批量转换失败: " + err.Error()
			w.StatusIsError = true
			w.ToastMessage = w.StatusMessage
			w.ToastIsError = true
			w.ToastSeq++
		} else if resp != nil {
			w.Batch.OutputDir = resp.OutputDir
			w.Batch.Total = resp.Total
			w.Batch.Done = resp.Total
			w.Batch.Succeeded = resp.Succeeded
			w.Batch.Skipped = resp.Skipped
			w.Batch.Failed = resp.Failed
			w.Batch.Canceled = resp.Canceled
			if resp.Canceled > 0 {
				w.Batch.CanceledFlag = true
			}
			w.Batch.Items = resp.Items
			w.Batch.Duration = resp.DurationMs
			var msg string
			if resp.Canceled > 0 {
				// 取消是"中止"而不是"失败"：单独提示，不要报成红色失败。
				msg = fmt.Sprintf("已取消（完成 %d/%d）：成功 %d / 跳过 %d / 取消 %d",
					resp.Succeeded+resp.Skipped, resp.Total, resp.Succeeded, resp.Skipped, resp.Canceled)
				if resp.Failed > 0 {
					msg += fmt.Sprintf(" / 失败 %d", resp.Failed)
				}
			} else {
				msg = fmt.Sprintf("批量完成：成功 %d / 跳过 %d / 失败 %d（共 %d 本，%d ms）",
					resp.Succeeded, resp.Skipped, resp.Failed, resp.Total, resp.DurationMs)
			}
			w.StatusMessage = msg
			w.StatusIsError = resp.Failed > 0
			w.ToastMessage = msg
			w.ToastIsError = resp.Failed > 0
			w.ToastSeq++
		}
		w.mu.Unlock()
		w.notify()
	})
	w.mu.Unlock()
	w.notify()
}

// CancelBatch 取消正在进行的批量转换。
func (w *Workspace) CancelBatch() {
	w.mu.Lock()
	if w.batchCancel != nil {
		w.batchCancel()
	}
	w.mu.Unlock()
}

// OpenInExplorer 在系统文件管理器中打开目标文件或目录。
func OpenInExplorer(target string) error {
	if strings.TrimSpace(target) == "" {
		return fmt.Errorf("路径为空")
	}
	info, err := os.Stat(target)
	if err != nil {
		return fmt.Errorf("路径不存在: %w", err)
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = buildWindowsExplorerCmd(target, info.IsDir())
	case "darwin":
		if !info.IsDir() {
			cmd = exec.Command("open", "-R", target)
		} else {
			cmd = exec.Command("open", target)
		}
	default:
		dir := target
		if !info.IsDir() {
			dir = filepath.Dir(target)
		}
		cmd = exec.Command("xdg-open", dir)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	// 异步回收子进程，避免 Linux/macOS 反复调用 open/xdg-open 积累僵尸进程。
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}

func parseLines(raw string) []string {
	parts := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	return filterNonEmpty(parts)
}

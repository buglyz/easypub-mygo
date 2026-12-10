// Package batch 提供目录批量转换能力，面向服务器/脚本场景：
//
//	将某个目录下的全部 TXT 逐文件转换为 EPUB，单个文件失败不中断，
//	支持通过 Jobs 开启有界并发（worker pool），全部结束后返回按文件名排序的结果汇总。
package batch

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/buglyz/easypub-mygo/internal/converter"
)

// Options 描述一次批量转换。
type Options struct {
	// InputDir 扫描的 TXT 目录。
	InputDir string
	// OutputDir 输出目录；为空时使用 InputDir（与单文件模式"输出到输入同目录"一致）。
	OutputDir string
	// Title/Author 应用到所有文件；为空时逐文件自动推断。
	Title  string
	Author string
	// ConfigPath / EReadersPath / FontIndex 透传给单文件转换。
	ConfigPath   string
	EReadersPath string
	FontIndex    int
	EnableMobi   bool
	// Encoding 强制指定输入编码(空=自动探测)，透传给单文件转换。
	Encoding string
	// KindleGenCompress / KindleGenCompressSet 透传 MOBI 压缩级别（0/1/2）。
	KindleGenCompress    int
	KindleGenCompressSet bool
	// Quiet 抑制 kindlegen 输出。
	Quiet bool
	// SkipExisting 已存在同名 EPUB 时跳过该文件，便于重复执行（幂等）。
	SkipExisting bool
	// Exts 参与转换的扩展名；为空时使用默认 [.txt .utf8 .gbk]。
	Exts []string
	// Jobs 并发转换数；<=1 为单线程顺序执行，>1 使用有界 worker pool 并发执行。
	Jobs int
	// OnProgress 可选的逐文件完成回调（并发安全串行调用）。
	OnProgress func(done, total int, res Result)
}

// Result 记录单个文件的转换结果。
type Result struct {
	Input    string
	Output   string
	Encoding string
	Chapters int
	Err      error
}

// defaultExts 默认参与转换的扩展名。
var defaultExts = []string{".txt", ".utf8", ".gbk"}

// Run 转换 InputDir 内所有匹配扩展名的文件（返回结果始终按文件名排序）。
// 至少扫描到一个文件时返回 nil 错误（单文件错误在 Result.Err 中），
// 目录不存在或无匹配文件时返回错误。
func Run(opt Options) ([]Result, error) {
	return RunContext(context.Background(), opt)
}

// RunContext 同 Run，但支持通过 ctx 取消尚未开始或进行中的转换任务。
func RunContext(ctx context.Context, opt Options) ([]Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if opt.InputDir == "" {
		return nil, fmt.Errorf("输入目录为空")
	}
	entries, err := os.ReadDir(opt.InputDir)
	if err != nil {
		return nil, fmt.Errorf("读取输入目录失败: %w", err)
	}

	exts := opt.Exts
	if len(exts) == 0 {
		exts = defaultExts
	}
	lower := make(map[string]bool, len(exts))
	for _, e := range exts {
		e = strings.ToLower(e)
		if !strings.HasPrefix(e, ".") {
			e = "." + e
		}
		lower[e] = true
	}

	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if lower[strings.ToLower(filepath.Ext(e.Name()))] {
			files = append(files, e.Name())
		}
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("目录 %s 中没有匹配的 TXT 文件(支持 %s)", opt.InputDir, strings.Join(exts, "/"))
	}
	sort.Strings(files)

	outDir := opt.OutputDir
	if outDir == "" {
		outDir = opt.InputDir
	}

	// 预先分配输出文件名：同 stem 不同扩展名(如 a.txt / a.gbk)默认都会映射到 a.epub，
	// 并发转换时会互相覆盖(Windows 上直接 rename 失败，Linux 上静默丢一个)。
	// 冲突时用扩展名区分：a-gbk.epub、a-gbk2.epub…
	outNames := make(map[string]string, len(files))
	taken := make(map[string]bool, len(files))
	for _, name := range files {
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		cand := stem + ".epub"
		if taken[strings.ToLower(cand)] {
			ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
			if ext == "" {
				ext = "txt"
			}
			cand = stem + "-" + ext + ".epub"
			for i := 2; taken[strings.ToLower(cand)]; i++ {
				cand = fmt.Sprintf("%s-%s%d.epub", stem, ext, i)
			}
		}
		taken[strings.ToLower(cand)] = true
		outNames[name] = cand
	}

	results := make([]Result, len(files))
	var completed atomic.Int64
	var progressMu sync.Mutex
	notifyProgress := func(res Result) {
		if opt.OnProgress == nil {
			return
		}
		done := int(completed.Add(1))
		progressMu.Lock()
		opt.OnProgress(done, len(files), res)
		progressMu.Unlock()
	}

	processOne := func(idx int, name string) {
		inPath := filepath.Join(opt.InputDir, name)
		outPath := filepath.Join(outDir, outNames[name])

		res := Result{Input: inPath, Output: outPath}
		if err := ctx.Err(); err != nil {
			// 取消是"中止"而不是"失败"：单独标记，避免上层把被取消的文件计入失败数。
			res.Err = ErrCanceled
			results[idx] = res
			notifyProgress(res)
			return
		}
		if opt.SkipExisting {
			if _, err := os.Stat(outPath); err == nil {
				res.Err = ErrSkipped
				results[idx] = res
				notifyProgress(res)
				return
			}
		}

		cr, cerr := converter.ConvertContext(ctx, converter.Options{
			Input:                inPath,
			Output:               outPath,
			Title:                opt.Title,
			Author:               opt.Author,
			ConfigPath:           opt.ConfigPath,
			EReadersPath:         opt.EReadersPath,
			FontIndex:            opt.FontIndex,
			EnableMobi:           opt.EnableMobi,
			Encoding:             opt.Encoding,
			Quiet:                opt.Quiet,
			KindleGenCompress:    opt.KindleGenCompress,
			KindleGenCompressSet: opt.KindleGenCompressSet,
		})
		if cerr != nil {
			res.Err = cerr
		} else {
			res.Encoding = cr.Encoding
			res.Chapters = cr.ChapterCount
		}
		results[idx] = res
		notifyProgress(res)
	}

	workers := opt.Jobs
	if workers <= 1 || len(files) <= 1 {
		for i, name := range files {
			processOne(i, name)
		}
		return results, nil
	}
	if workers > len(files) {
		workers = len(files)
	}

	type job struct {
		idx  int
		name string
	}
	ch := make(chan job, len(files))
	for i, name := range files {
		ch <- job{idx: i, name: name}
	}
	close(ch)

	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func() {
			defer wg.Done()
			for j := range ch {
				processOne(j.idx, j.name)
			}
		}()
	}
	wg.Wait()
	return results, nil
}

// ErrSkipped 标记因目标已存在而跳过的文件。
var ErrSkipped = fmt.Errorf("目标 EPUB 已存在,已跳过(--skip-existing)")

// ErrCanceled 标记因 ctx 取消而未完成的文件。
// 与 ErrSkipped 同级：调用方应把它统计为"已取消"而不是"失败"。
var ErrCanceled = fmt.Errorf("转换已取消")

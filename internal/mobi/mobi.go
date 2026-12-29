// Package mobi 提供纯 Go 原生 EPUB → MOBI6 转换引擎（零外部依赖，全平台可用）。
package mobi

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Options 控制 MOBI 转换行为。
type Options struct {
	// Compress 压缩级别：0=不压缩(-c0)、1=PalmDOC LZ77(-c1，默认)、2=HUFF/CDIC(-c2)。
	Compress int
}

// ConvertContext 使用纯 Go 内置引擎将 epubPath 转换为同目录同名 .mobi 文件，支持通过 ctx 取消。
// opt.Compress: 0=无压缩(-c0)、1=PalmDOC LZ77(-c1)、2=HUFF/CDIC(-c2)，其余值返回错误。
func ConvertContext(ctx context.Context, opt Options, epubPath string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	book, err := readEPUB(epubPath)
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	flat := flattenBookToMOBIHTML(book)
	if err := ctx.Err(); err != nil {
		return "", err
	}
	outPath := mobiPathFor(epubPath)
	if err := buildMOBIFile(ctx, book, flat, opt.Compress, outPath); err != nil {
		return "", err
	}
	return outPath, nil
}

func mobiPathFor(epubPath string) string {
	ext := filepath.Ext(epubPath)
	return strings.TrimSuffix(epubPath, ext) + ".mobi"
}

// compressChunksParallel 按分块并发执行无状态压缩（chunks 数量较少或单核时顺序执行），并响应 ctx 取消。
func compressChunksParallel(ctx context.Context, chunks [][]byte, fn func([]byte) []byte) ([][]byte, error) {
	out := make([][]byte, len(chunks))
	workers := runtime.GOMAXPROCS(0)
	if len(chunks) < 16 || workers <= 1 {
		for i, ch := range chunks {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			out[i] = fn(ch)
		}
		return out, nil
	}
	if workers > len(chunks) {
		workers = len(chunks)
	}

	var next atomic.Int64
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func() {
			defer wg.Done()
			for {
				if ctx.Err() != nil {
					return
				}
				idx := int(next.Add(1) - 1)
				if idx >= len(chunks) {
					return
				}
				out[idx] = fn(chunks[idx])
			}
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// writePalmDBAtomic 直接以流式缓冲将 PalmDB 头与所有记录原子写入 dst，
// 避免先把整本 MOBI 拼进一块连续 []byte 导致峰值内存翻倍。
func writePalmDBAtomic(dst, name string, records [][]byte) error {
	if len(records) > math.MaxUint16 {
		return fmt.Errorf("MOBI 记录总数 %d 超过 PalmDB uint16 上限 (%d)", len(records), math.MaxUint16)
	}
	hdrSize := uint64(78 + len(records)*8 + 2)
	totalSize := hdrSize
	for _, r := range records {
		totalSize += uint64(len(r))
	}
	if totalSize > math.MaxUint32 {
		return fmt.Errorf("MOBI 文件体积 %d 字节超过 PalmDB uint32 偏移上限", totalSize)
	}

	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".easypub-mobi-*.tmp")
	if err != nil {
		return fmt.Errorf("创建 MOBI 临时文件失败: %w", err)
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()

	bw := bufio.NewWriterSize(tmp, 256<<10)
	now := uint32(time.Now().Unix())

	var pdbHdr [78]byte
	copy(pdbHdr[0:31], name)
	binary.BigEndian.PutUint32(pdbHdr[36:40], now)
	binary.BigEndian.PutUint32(pdbHdr[40:44], now)
	copy(pdbHdr[60:64], "BOOK")
	copy(pdbHdr[64:68], "MOBI")
	binary.BigEndian.PutUint32(pdbHdr[68:72], uint32(len(records)*2))
	binary.BigEndian.PutUint16(pdbHdr[76:78], uint16(len(records)))
	if _, err := bw.Write(pdbHdr[:]); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("写入 MOBI 头失败: %w", err)
	}

	curOff := uint32(hdrSize)
	var recEntry [8]byte
	for i, r := range records {
		binary.BigEndian.PutUint32(recEntry[0:4], curOff)
		recEntry[4] = 0
		uid := uint32(i * 2)
		recEntry[5] = byte(uid >> 16)
		recEntry[6] = byte(uid >> 8)
		recEntry[7] = byte(uid)
		if _, err := bw.Write(recEntry[:]); err != nil {
			_ = tmp.Close()
			return fmt.Errorf("写入 MOBI 记录表失败: %w", err)
		}
		curOff += uint32(len(r))
	}
	// PalmDB 记录表后的 2 字节填充
	if _, err := bw.Write([]byte{0, 0}); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("写入 MOBI 填充失败: %w", err)
	}
	for _, r := range records {
		if _, err := bw.Write(r); err != nil {
			_ = tmp.Close()
			return fmt.Errorf("写入 MOBI 记录体失败: %w", err)
		}
	}
	if err := bw.Flush(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("刷盘 MOBI 失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// CreateTemp 默认权限为 0600，POSIX / Docker 挂载目录下需改回常规权限。
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		return fmt.Errorf("设置 MOBI 文件权限失败: %w", err)
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return fmt.Errorf("落盘 MOBI 失败: %w", err)
	}
	ok = true
	return nil
}

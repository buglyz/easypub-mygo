package mobi

import (
	"unicode/utf8"
)

const (
	palmDOCRecordSize = 4096
	palmWindowSize    = 2047
	palmHashBits      = 12
	palmHashSize      = 1 << palmHashBits
	palmPrevMask      = palmHashSize - 1
	palmMaxChain      = 64
)

// splitUTF8Chunks 将 UTF-8 字节流按不超过 maxChunk 字节分块，并保证每块边界不劈开多字节 UTF-8 字符。
func splitUTF8Chunks(data []byte, maxChunk int) [][]byte {
	if maxChunk <= 0 {
		maxChunk = palmDOCRecordSize
	}
	if len(data) == 0 {
		return [][]byte{[]byte{}}
	}
	chunks := make([][]byte, 0, (len(data)+maxChunk-1)/maxChunk)
	for pos := 0; pos < len(data); {
		end := pos + maxChunk
		if end >= len(data) {
			chunks = append(chunks, data[pos:])
			break
		}
		// 若 end 恰好落在 UTF-8 续字节（10xxxxxx）上，向前退到字符起点（最多退 3 字节）
		if end > pos && (data[end]&0xC0) == 0x80 {
			back := end - 1
			for back > pos && (data[back]&0xC0) == 0x80 && end-back < utf8.UTFMax {
				back--
			}
			if back > pos {
				end = back
			}
		}
		chunks = append(chunks, data[pos:end])
		pos = end
	}
	return chunks
}

func palmHash3(b0, b1, b2 byte) uint32 {
	v := (uint32(b0) << 16) | (uint32(b1) << 8) | uint32(b2)
	return (v * 0x1e35a7bd) >> (32 - palmHashBits)
}

// compressPalmDOC 使用标准 PalmDOC LZ77 算法（对应 kindlegen -c1）压缩单个分块。
// 通过栈上固定大小的 3 字节哈希链替代 O(N*2047) 线性回溯，零额外堆分配。
func compressPalmDOC(src []byte) []byte {
	if len(src) == 0 {
		return nil
	}
	out := make([]byte, 0, len(src))
	n := len(src)

	// 存 pos+1，使零值 0 代表空槽，省去显式初始化循环。
	var head [palmHashSize]int32
	var prev [palmHashSize]int32

	insertPos := func(p int) {
		h := palmHash3(src[p], src[p+1], src[p+2])
		prev[p&palmPrevMask] = head[h]
		head[h] = int32(p + 1)
	}

	for i := 0; i < n; {
		// 1. 尝试在过去 2047 字节窗口内通过 3 字节哈希链查找 3..10 字节最长回溯匹配
		bestLen := 0
		bestDist := 0
		if i+3 <= n {
			winStart := i - palmWindowSize
			if winStart < 0 {
				winStart = 0
			}
			maxMatch := 10
			if n-i < maxMatch {
				maxMatch = n - i
			}
			b0, b1, b2 := src[i], src[i+1], src[i+2]
			h := palmHash3(b0, b1, b2)
			cand := int(head[h]) - 1
			// 先取链头再插入当前位置，避免匹配到自身。
			prev[i&palmPrevMask] = head[h]
			head[h] = int32(i + 1)

			for steps := 0; cand >= winStart && cand < i && steps < palmMaxChain; steps++ {
				if src[cand] == b0 && src[cand+1] == b1 && src[cand+2] == b2 {
					l := 3
					for l < maxMatch && src[cand+l] == src[i+l] {
						l++
					}
					if l > bestLen {
						bestLen = l
						bestDist = i - cand
						if bestLen == maxMatch {
							break
						}
					}
				}
				next := int(prev[cand&palmPrevMask]) - 1
				if next >= cand {
					// 环形缓冲被更晚位置覆写时的防回环保护（len(src) > 4096 场景）。
					break
				}
				cand = next
			}
		}

		if bestLen >= 3 {
			// PalmDOC 2-byte length-distance pair:
			// bit15=1, bit14=0, bits 13..3 = distance (1..2047), bits 2..0 = length-3 (0..7)
			pair := uint16(0x8000) | uint16(bestDist<<3) | uint16(bestLen-3)
			out = append(out, byte(pair>>8), byte(pair))
			// 将匹配区间内跳过的位置录入哈希表，保持高压缩率。
			for p := i + 1; p < i+bestLen && p+3 <= n; p++ {
				insertPos(p)
			}
			i += bestLen
			continue
		}

		b := src[i]
		// 2. 空格 + 0x40..0x7F 的 ASCII 字符可压成单字节 (c ^ 0x80)
		if b == ' ' && i+1 < n && src[i+1] >= 0x40 && src[i+1] <= 0x7F {
			out = append(out, src[i+1]^0x80)
			if i+1+3 <= n {
				insertPos(i + 1)
			}
			i += 2
			continue
		}

		// 3. 普通单字节字面量：0x00 或 0x09..0x7F
		if b == 0x00 || (b >= 0x09 && b <= 0x7F) {
			out = append(out, b)
			i++
			continue
		}

		// 4. 其余字节（0x01..0x08 或 >=0x80，如 UTF-8 中文）打包为 0x01..0x08 字面量序列
		runStart := i
		for i < n && i-runStart < 8 {
			c := src[i]
			if c == 0x00 || (c >= 0x09 && c <= 0x7F) {
				break
			}
			if i > runStart && i+3 <= n {
				insertPos(i)
			}
			i++
		}
		runLen := i - runStart
		out = append(out, byte(runLen))
		out = append(out, src[runStart:i]...)
	}

	return out
}

package mobi

import (
	"bytes"
	"context"
	"encoding/binary"
	"sort"
	"unicode/utf8"
)

// HUFF 记录（2584B）内部各数据段的标准偏移，详见 buildHuffDicContext 中的说明。
const (
	huffRecordSize      = 2584
	huffOff1            = 24   // dict1 Big-Endian
	huffOff2            = 1048 // dict2 Big-Endian
	huffOff3            = 1304 // dict1 Little-Endian
	huffOff4            = 2328 // dict2 Little-Endian
	huffMaxBigramKeys   = 16384
)

type huffCommonTag struct {
	str string
	raw []byte
}

// huffCommonTags 包含 EasyPub 生成的典型 HTML 段落与缩进片段。
var huffCommonTags = []huffCommonTag{
	{str: `<p class="a">`, raw: []byte(`<p class="a">`)},
	{str: "</p>", raw: []byte("</p>")},
	{str: "<p>", raw: []byte("<p>")},
	{str: "<br/>", raw: []byte("<br/>")},
	{str: "<div>", raw: []byte("<div>")},
	{str: "</div>", raw: []byte("</div>")},
	{str: "　　", raw: []byte("　　")},
}

// huffDicEncoder 实现 Amazon Kindle HUFF/CDIC (-c2) 词典哈夫曼压缩。
type huffDicEncoder struct {
	huffRecord  []byte
	cdicRecords [][]byte

	// 编码查找表：短语 -> (code, bitLen)
	phraseMap    map[string]huffCode
	phraseStarts [256]bool // 首字节快速过滤，非短语起始字节 O(1) 跳过 map 查询
	phraseLens   []int     // 词典中实际出现的短语长度（降序），避免枚举无用长度
	byteCodes    [256]huffCode
}

type huffCode struct {
	code   uint32
	bitLen uint8
}

type huffSymbol struct {
	text   string
	freq   int
	bitLen int
}

// buildHuffDic 基于输入文本块统计词频，构建标准 Kindle HUFF (2584B) + CDIC 记录与编码表。
func buildHuffDic(chunks [][]byte) (*huffDicEncoder, error) {
	return buildHuffDicContext(context.Background(), chunks)
}

// buildHuffDicContext 同 buildHuffDic，支持通过 ctx 在统计阶段响应取消。
func buildHuffDicContext(ctx context.Context, chunks [][]byte) (*huffDicEncoder, error) {
	// 1. 统计单字节频次 + 常见 HTML 标签 + 高频多字节单字/中文双字词（用 rune/uint64 键避免扫描期 string 分配）
	var byteFreq [256]int
	tagFreq := make([]int, len(huffCommonTags))
	runeFreq := make(map[rune]int, 2048)
	bigramFreq := make(map[uint64]int, 4096)

	for _, ch := range chunks {
		if ctx != nil {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		for _, b := range ch {
			byteFreq[b]++
		}
		collectCandidatePhrases(ch, tagFreq, runeFreq, bigramFreq)
	}

	// 选出收益最高的前 256 个多字节短语（高频标签、常用汉字与双字中文词）
	type cand struct {
		text  string
		score int
		freq  int
	}
	cands := make([]cand, 0, len(huffCommonTags)+len(runeFreq)+256)
	for i, f := range tagFreq {
		if f >= 4 {
			t := huffCommonTags[i].str
			cands = append(cands, cand{text: t, score: f * (len(t) - 1), freq: f})
		}
	}
	var utfBuf [8]byte
	for r, f := range runeFreq {
		if f < 4 {
			continue
		}
		sz := utf8.EncodeRune(utfBuf[:], r)
		if sz >= 2 {
			cands = append(cands, cand{text: string(utfBuf[:sz]), score: f * (sz - 1), freq: f})
		}
	}
	for k, f := range bigramFreq {
		if f < 6 {
			continue
		}
		r1 := rune(k >> 32)
		r2 := rune(k & 0xFFFFFFFF)
		n1 := utf8.EncodeRune(utfBuf[:], r1)
		n2 := utf8.EncodeRune(utfBuf[n1:], r2)
		sz := n1 + n2
		cands = append(cands, cand{text: string(utfBuf[:sz]), score: f * (sz - 1), freq: f})
	}

	sort.Slice(cands, func(i, j int) bool {
		if cands[i].score != cands[j].score {
			return cands[i].score > cands[j].score
		}
		return cands[i].text < cands[j].text
	})
	const maxPhrases = 256
	if len(cands) > maxPhrases {
		cands = cands[:maxPhrases]
	}

	// 2. 组装完整符号集：256 个单字节（保证任意字节流 100% 可编码）+ 精选高频短语
	symbols := make([]huffSymbol, 0, 256+len(cands))
	for b := 0; b < 256; b++ {
		f := byteFreq[b]
		if f <= 0 {
			f = 1 // 保留低频兜底，避免漏编任何字节
		}
		symbols = append(symbols, huffSymbol{text: string([]byte{byte(b)}), freq: f})
	}
	for _, c := range cands {
		symbols = append(symbols, huffSymbol{text: c.text, freq: c.freq})
	}

	// 3. 构建长度受限（<= 24 bit）的规范 Huffman 码长
	assignBoundedCodeLengths(symbols, 24)

	sort.Slice(symbols, func(i, j int) bool {
		if symbols[i].bitLen != symbols[j].bitLen {
			return symbols[i].bitLen < symbols[j].bitLen
		}
		return symbols[i].text < symbols[j].text
	})

	// 4. 逆向 Canonical 码值分配（与 kindlegen_v2.9 完全一致：从全 1 向下分配）
	var countByLen [33]int
	for _, s := range symbols {
		countByLen[s.bitLen]++
	}

	var minCodeUnshifted [33]uint32
	var baseMaxUnshifted [33]uint32

	enc := &huffDicEncoder{
		phraseMap: make(map[string]huffCode, len(cands)),
	}
	lenSet := make(map[int]struct{}, 8)

	prevMin := uint32(1)
	symIdx := 0
	for l := 1; l <= 32; l++ {
		cnt := countByLen[l]
		if cnt == 0 {
			prevMin <<= 1
			minCodeUnshifted[l] = prevMin
			baseMaxUnshifted[l] = 0
			continue
		}
		maxRaw := (prevMin << 1) - 1
		minRaw := maxRaw - uint32(cnt) + 1
		minCodeUnshifted[l] = minRaw
		baseMaxUnshifted[l] = maxRaw + uint32(symIdx)

		for k := 0; k < cnt; k++ {
			code := maxRaw - uint32(k)
			sym := symbols[symIdx+k]
			hc := huffCode{code: code, bitLen: uint8(l)}
			if len(sym.text) == 1 {
				enc.byteCodes[sym.text[0]] = hc
			} else {
				enc.phraseMap[sym.text] = hc
				enc.phraseStarts[sym.text[0]] = true
				lenSet[len(sym.text)] = struct{}{}
			}
		}
		prevMin = minRaw
		symIdx += cnt
	}
	enc.phraseLens = make([]int, 0, len(lenSet))
	for l := range lenSet {
		enc.phraseLens = append(enc.phraseLens, l)
	}
	sort.Slice(enc.phraseLens, func(i, j int) bool {
		return enc.phraseLens[i] > enc.phraseLens[j]
	})

	// 5. 构建 2584 字节 HUFF 记录（前段 Big-Endian，后段 Little-Endian）
	var dict1 [256]uint32
	var dict2 [64]uint32
	var minShifted [33]uint32
	for l := 1; l <= 32; l++ {
		dict2[(l-1)*2] = minCodeUnshifted[l]
		dict2[(l-1)*2+1] = baseMaxUnshifted[l]
		if l < 32 {
			minShifted[l] = minCodeUnshifted[l] << (32 - l)
		} else {
			minShifted[l] = minCodeUnshifted[l]
		}
	}

	for b := 0; b < 256; b++ {
		prefixLo := uint32(b) << 24
		matchedShort := false
		for l := 1; l <= 8; l++ {
			if countByLen[l] > 0 && prefixLo >= minShifted[l] {
				dict1[b] = (baseMaxUnshifted[l] << 8) | 0x80 | uint32(l)
				matchedShort = true
				break
			}
		}
		if !matchedShort {
			firstLong := 9
			for firstLong <= 32 && countByLen[firstLong] == 0 {
				firstLong++
			}
			dict1[b] = uint32(firstLong)
		}
	}

	huffRec := make([]byte, huffRecordSize)
	copy(huffRec[0:4], "HUFF")
	binary.BigEndian.PutUint32(huffRec[4:8], huffOff1)
	binary.BigEndian.PutUint32(huffRec[8:12], huffOff2)
	binary.BigEndian.PutUint32(huffRec[12:16], huffOff3)
	binary.BigEndian.PutUint32(huffRec[16:20], huffOff4)
	binary.BigEndian.PutUint32(huffRec[20:24], 0)
	for i := 0; i < 256; i++ {
		binary.BigEndian.PutUint32(huffRec[huffOff1+i*4:], dict1[i])
		binary.LittleEndian.PutUint32(huffRec[huffOff3+i*4:], dict1[i])
	}
	for i := 0; i < 64; i++ {
		binary.BigEndian.PutUint32(huffRec[huffOff2+i*4:], dict2[i])
		binary.LittleEndian.PutUint32(huffRec[huffOff4+i*4:], dict2[i])
	}
	enc.huffRecord = huffRec

	// 6. 构建 CDIC 记录（codeBits=7，每条 CDIC 最多 128 个终结词条，flag=0x8000）
	const codeBits = 7
	const pageSize = 1 << codeBits
	totalPhrases := len(symbols)
	for start := 0; start < totalPhrases; start += pageSize {
		end := start + pageSize
		if end > totalPhrases {
			end = totalPhrases
		}
		cnt := end - start
		tableBytes := cnt * 2
		dataLen := 0
		for i := start; i < end; i++ {
			dataLen += 2 + len(symbols[i].text)
		}
		rec := make([]byte, 16+tableBytes+dataLen)
		copy(rec[0:4], "CDIC")
		binary.BigEndian.PutUint32(rec[4:8], 16)
		binary.BigEndian.PutUint32(rec[8:12], uint32(totalPhrases))
		binary.BigEndian.PutUint32(rec[12:16], codeBits)

		cur := tableBytes
		for i := 0; i < cnt; i++ {
			s := symbols[start+i].text
			binary.BigEndian.PutUint16(rec[16+i*2:], uint16(cur))
			binary.BigEndian.PutUint16(rec[16+cur:], uint16(0x8000|len(s)))
			copy(rec[16+cur+2:], s)
			cur += 2 + len(s)
		}
		enc.cdicRecords = append(enc.cdicRecords, rec)
	}

	return enc, nil
}

// compressChunk 使用已构建的 HUFF/CDIC 码表压缩单个文本块（并发安全，只读访问编码表）。
func (e *huffDicEncoder) compressChunk(src []byte) []byte {
	out := make([]byte, 0, len(src))
	var bitBuf uint64
	var bitCnt uint8

	emit := func(hc huffCode) {
		bitBuf = (bitBuf << hc.bitLen) | uint64(hc.code)
		bitCnt += hc.bitLen
		for bitCnt >= 8 {
			bitCnt -= 8
			out = append(out, byte(bitBuf>>bitCnt))
		}
	}

	n := len(src)
	for i := 0; i < n; {
		matched := false
		if e.phraseStarts[src[i]] {
			rem := n - i
			for _, l := range e.phraseLens {
				if l > rem {
					continue
				}
				if hc, ok := e.phraseMap[string(src[i:i+l])]; ok {
					emit(hc)
					i += l
					matched = true
					break
				}
			}
		}
		if !matched {
			emit(e.byteCodes[src[i]])
			i++
		}
	}
	if bitCnt > 0 {
		out = append(out, byte(bitBuf<<(8-bitCnt)))
	}
	return out
}

func collectCandidatePhrases(ch []byte, tagFreq []int, runeFreq map[rune]int, bigramFreq map[uint64]int) {
	// 1. 使用 bytes.Index 零分配统计常见 HTML 标签片段
	for idx, t := range huffCommonTags {
		tb := t.raw
		pos := 0
		for pos+len(tb) <= len(ch) {
			off := bytes.Index(ch[pos:], tb)
			if off < 0 {
				break
			}
			tagFreq[idx]++
			pos += off + len(tb)
		}
	}
	// 2. 单趟统计高频多字节字符及相邻中文双字词（零 string 堆分配）
	var prevHan rune
	for i := 0; i < len(ch); {
		if ch[i] < 0x80 {
			prevHan = 0
			i++
			continue
		}
		r, sz := utf8.DecodeRune(ch[i:])
		if sz >= 2 && r != utf8.RuneError && i+sz <= len(ch) {
			runeFreq[r]++
			if isCJKBasic(r) {
				if prevHan != 0 {
					key := (uint64(prevHan) << 32) | uint64(r)
					if _, exists := bigramFreq[key]; exists || len(bigramFreq) < huffMaxBigramKeys {
						bigramFreq[key]++
					}
				}
				prevHan = r
			} else {
				prevHan = 0
			}
			i += sz
		} else {
			prevHan = 0
			i++
		}
	}
}

func isCJKBasic(r rune) bool {
	return r >= 0x4E00 && r <= 0x9FFF
}

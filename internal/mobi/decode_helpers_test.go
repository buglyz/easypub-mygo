package mobi

import (
	"encoding/binary"
	"fmt"
)

// decompressPalmDOC 解压 PalmDOC LZ77 字节流（仅供往返单元测试校验）。
func decompressPalmDOC(src []byte) ([]byte, error) {
	out := make([]byte, 0, len(src)*2)
	for i := 0; i < len(src); {
		c := src[i]
		i++
		switch {
		case c == 0x00 || (c >= 0x09 && c <= 0x7F):
			out = append(out, c)
		case c >= 0x01 && c <= 0x08:
			n := int(c)
			if i+n > len(src) {
				return nil, fmt.Errorf("PalmDOC 字面量序列越界: need %d, left %d", n, len(src)-i)
			}
			out = append(out, src[i:i+n]...)
			i += n
		case c >= 0x80 && c <= 0xBF:
			if i >= len(src) {
				return nil, fmt.Errorf("PalmDOC 回溯对截断")
			}
			b1 := src[i]
			i++
			v := (uint16(c)<<8 | uint16(b1)) & 0x3FFF
			dist := int(v >> 3)
			length := int(v&7) + 3
			if dist == 0 || dist > len(out) {
				return nil, fmt.Errorf("PalmDOC 回溯距离非法: dist=%d out=%d", dist, len(out))
			}
			for k := 0; k < length; k++ {
				out = append(out, out[len(out)-dist])
			}
		default:
			out = append(out, ' ', c^0x80)
		}
	}
	return out, nil
}

// HUFF 记录的标准数据段偏移（MOBI 规范常量）。
// 这里刻意写成字面量、不复用 huffdic.go 的 huffOffN 常量：oracle 必须独立于被测实现，
// 否则实现把偏移整体挪一格时，测试会跟着一起错，往返测试永远是绿的。
const (
	oracleHuffLen = 2584
	oracleOff1    = 24   // dict1 Big-Endian
	oracleOff2    = 1048 // dict2 Big-Endian
	oracleOff3    = 1304 // dict1 Little-Endian
	oracleOff4    = 2328 // dict2 Little-Endian
)

type oraclePhrase struct {
	term bool
	data []byte
}

// huffOracle 是独立实现的 HUFF/CDIC 解码器，充当"标准解码器"的校验基准。
// shortHits/longHits 统计 dict1 短码分支（0x80 标记位）与 dict2 长码分支的实际命中次数，
// 用于断言测试文本确实覆盖了两条路径。
type huffOracle struct {
	dict1     [256]uint32
	mincode   [33]uint32
	maxcode   [33]uint32
	phrases   []oraclePhrase
	shortHits int
	longHits  int
}

// newHuffOracle 按标准布局解析 HUFF 记录与 CDIC 记录，并校验头部偏移严格等于规范值。
func newHuffOracle(huff []byte, cdics [][]byte) (*huffOracle, error) {
	if len(huff) != oracleHuffLen {
		return nil, fmt.Errorf("HUFF 记录长度=%d, 期望 %d", len(huff), oracleHuffLen)
	}
	if string(huff[:4]) != "HUFF" {
		return nil, fmt.Errorf("HUFF 记录魔数非法")
	}
	off1 := int(binary.BigEndian.Uint32(huff[4:8]))
	off2 := int(binary.BigEndian.Uint32(huff[8:12]))
	off3 := int(binary.BigEndian.Uint32(huff[12:16]))
	off4 := int(binary.BigEndian.Uint32(huff[16:20]))
	if off1 != oracleOff1 || off2 != oracleOff2 || off3 != oracleOff3 || off4 != oracleOff4 {
		return nil, fmt.Errorf("HUFF 头偏移不符合标准布局: got=(%d,%d,%d,%d) want=(%d,%d,%d,%d)",
			off1, off2, off3, off4, oracleOff1, oracleOff2, oracleOff3, oracleOff4)
	}
	if pad := binary.BigEndian.Uint32(huff[20:24]); pad != 0 {
		return nil, fmt.Errorf("HUFF 头 [20:24] 应为 0, got=%d", pad)
	}

	o := &huffOracle{}
	// BE 主字典与 LE 镜像必须内容一致（LE 副本供逆向工具使用）。
	for i := 0; i < 256; i++ {
		be := binary.BigEndian.Uint32(huff[off1+i*4:])
		le := binary.LittleEndian.Uint32(huff[off3+i*4:])
		if be != le {
			return nil, fmt.Errorf("dict1[%d] BE/LE 不一致: %#x vs %#x", i, be, le)
		}
		o.dict1[i] = be
	}
	for i := 0; i < 64; i++ {
		be := binary.BigEndian.Uint32(huff[off2+i*4:])
		le := binary.LittleEndian.Uint32(huff[off4+i*4:])
		if be != le {
			return nil, fmt.Errorf("dict2[%d] BE/LE 不一致: %#x vs %#x", i, be, le)
		}
	}

	// dict2 按 (minCode, maxCode) 成对存放，长度 l 对应第 (l-1) 对。
	for l := 1; l <= 32; l++ {
		mn := binary.BigEndian.Uint32(huff[off2+(l-1)*8:])
		mx := binary.BigEndian.Uint32(huff[off2+(l-1)*8+4:])
		if l < 32 {
			o.mincode[l] = mn << (32 - l)
			o.maxcode[l] = ((mx + 1) << (32 - l)) - 1
		} else {
			o.mincode[l] = mn
			o.maxcode[l] = mx
		}
	}

	for _, c := range cdics {
		if len(c) < 16 || string(c[:4]) != "CDIC" {
			return nil, fmt.Errorf("无效的 CDIC 记录")
		}
		nph := int(binary.BigEndian.Uint32(c[8:12]))
		cbits := binary.BigEndian.Uint32(c[12:16])
		cnt := 1 << cbits
		if nph-len(o.phrases) < cnt {
			cnt = nph - len(o.phrases)
		}
		if cnt < 0 {
			cnt = 0
		}
		for i := 0; i < cnt; i++ {
			if 16+i*2+2 > len(c) {
				return nil, fmt.Errorf("CDIC 索引表越界")
			}
			off := int(binary.BigEndian.Uint16(c[16+i*2:]))
			if 16+off+2 > len(c) {
				return nil, fmt.Errorf("CDIC 词条偏移越界: %d", off)
			}
			w := binary.BigEndian.Uint16(c[16+off:])
			plen := int(w & 0x7FFF)
			if 18+off+plen > len(c) {
				return nil, fmt.Errorf("CDIC 词条数据越界: off=%d len=%d", off, plen)
			}
			o.phrases = append(o.phrases, oraclePhrase{
				term: (w & 0x8000) != 0,
				data: c[18+off : 18+off+plen],
			})
		}
	}
	if len(o.phrases) == 0 {
		return nil, fmt.Errorf("CDIC 词条为空")
	}
	return o, nil
}

// unpack 解压一条 HUFF 编码的文本记录。
func (o *huffOracle) unpack(src []byte) ([]byte, error) {
	return o.unpackDepth(src, 0)
}

func (o *huffOracle) unpackDepth(in []byte, depth int) ([]byte, error) {
	if depth > 16 {
		return nil, fmt.Errorf("HUFF/CDIC 递归过深")
	}
	out := make([]byte, 0, len(in)*2)
	bitsLeft := len(in) * 8
	buf := make([]byte, len(in)+8)
	copy(buf, in)
	pos := 0
	x := binary.BigEndian.Uint64(buf[0:8])
	n := 32

	for {
		if n <= 0 {
			pos += 4
			x = binary.BigEndian.Uint64(buf[pos : pos+8])
			n += 32
		}
		code := uint32((x >> n) & 0xFFFFFFFF)
		v := o.dict1[code>>24]
		codelen := int(v & 0x1F)
		var mc uint32
		if (v & 0x80) == 0 {
			// 长码分支：dict1 只给了起始码长，真正的区间要查 dict2 的 (minCode, maxCode)。
			o.longHits++
			for codelen < 32 && code < o.mincode[codelen] {
				codelen++
			}
			if codelen > 32 || codelen < 1 {
				return nil, fmt.Errorf("HUFF 码长非法: %d", codelen)
			}
			mc = o.maxcode[codelen]
		} else {
			// 短码分支：dict1 里直接编码了 maxCode 与码长。
			o.shortHits++
			mc = (((v >> 8) + 1) << (32 - codelen)) - 1
		}
		if codelen <= 0 || codelen > 32 {
			return nil, fmt.Errorf("HUFF 码长非法: %d", codelen)
		}
		n -= codelen
		bitsLeft -= codelen
		if bitsLeft < 0 {
			break
		}
		var r uint32
		if codelen < 32 {
			r = (mc - code) >> (32 - codelen)
		} else {
			r = mc - code
		}
		if int(r) >= len(o.phrases) {
			return nil, fmt.Errorf("CDIC 索引越界: %d >= %d", r, len(o.phrases))
		}
		p := o.phrases[r]
		if p.term {
			out = append(out, p.data...)
		} else {
			sub, err := o.unpackDepth(p.data, depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, sub...)
		}
	}
	return out, nil
}

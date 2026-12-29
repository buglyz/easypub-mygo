package util

import (
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/transform"
)

func benchmarkEncodedText(b *testing.B, approxBytes int, useBig5 bool) []byte {
	b.Helper()
	unit := "第一章 初遇\n　　深秋的细雨落了整整一夜，青石板泛着温润的微光。他推开木门，看见桌上摊开的旧书。\n"
	if useBig5 {
		unit = "第一章 初遇\n　　深秋的細雨落了整整一夜，青石板泛著溫潤的微光。他推開木門，看見桌上攤開的舊書。\n"
	}
	text := strings.Repeat(unit, approxBytes/len(unit)+1)
	enc := simplifiedchinese.GBK.NewEncoder()
	if useBig5 {
		enc = traditionalchinese.Big5.NewEncoder()
	}
	out, _, err := transform.String(enc, text)
	if err != nil {
		b.Fatalf("encode benchmark text: %v", err)
	}
	return []byte(out)
}

func BenchmarkDetectAndDecode_GBK_2MB(b *testing.B) {
	data := benchmarkEncodedText(b, 2<<20, false)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, err := DetectAndDecode(data)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDetectAndDecode_Big5_2MB(b *testing.B) {
	data := benchmarkEncodedText(b, 2<<20, true)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, err := DetectAndDecode(data)
		if err != nil {
			b.Fatal(err)
		}
	}
}

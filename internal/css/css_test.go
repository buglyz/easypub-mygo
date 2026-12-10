package css

import (
	"math"
	"strings"
	"testing"
)

func TestGenerate_DefaultMatchesSample(t *testing.T) {
	fontSrcs := []string{
		"res:///system/fonts/DroidSansFallback.ttf",
		"res:///ebook/fonts/../../system/fonts/DroidSansFallback.ttf",
	}
	got := Generate(Default(fontSrcs))
	// 与样例 epub style.css 关键片段对照。
	mustContain := []string{
		`font-family: "easypub";`,
		"url(res:///system/fonts/DroidSansFallback.ttf)",
		"font-size: 100%;",
		"line-height: 120%;",
		"margin-top: 5px;",
		`.a {`,
		"text-indent: 0em;",
		".booktitle",
		".titlel2std",
		".tocl2",
		".toc a { text-decoration: none; color: #000000; }",
	}
	for _, s := range mustContain {
		if !strings.Contains(got, s) {
			t.Errorf("CSS 缺少片段: %q", s)
		}
	}
}

func TestGenerate_LineHeightAndFontSize(t *testing.T) {
	got := Generate(Options{
		FontFamily: "customfont",
		LineHeight: 180,
		FontSize:   120,
		MarginTop:  8,
	})
	if !strings.Contains(got, "line-height: 180%;") {
		t.Errorf("期望 line-height 180%%")
	}
	if !strings.Contains(got, "font-size: 120%;") {
		t.Errorf("期望 font-size 120%%")
	}
	if !strings.Contains(got, "margin-top: 8px;") {
		t.Errorf("期望 margin-top 8px")
	}
}

func TestGenerate_TextAlign(t *testing.T) {
	cases := []struct {
		align int
		want  string
	}{
		{0, "justify"},
		{1, "left"},
		{2, "center"},
		{3, "right"},
	}
	for _, c := range cases {
		got := Generate(Options{TextAlign: c.align})
		if !strings.Contains(got, "text-align: "+c.want) {
			t.Errorf("align=%d 期望含 'text-align: %s'", c.align, c.want)
		}
	}
}

func TestGenerate_Indent(t *testing.T) {
	got := Generate(Options{Indent: 2})
	if !strings.Contains(got, "text-indent: 2em;") {
		t.Errorf("期望 text-indent 2em, got:\n%s", got)
	}
}

func TestGenerate_MarginTopZero(t *testing.T) {
	got := Generate(Options{MarginTop: 0})
	if !strings.Contains(got, "margin-top: 0px;") {
		t.Errorf("期望 margin-top: 0px;")
	}
}

func TestGenerate_NoFontSrc(t *testing.T) {
	got := Generate(Options{})
	if !strings.Contains(got, "local(sans-serif)") {
		t.Errorf("无字体路径时应用 local(sans-serif)")
	}
}

// 危险路径必须走 url("...") 转义形式，不能原样拼进 url()。
func TestGenerate_FontSrcInjectionEscaped(t *testing.T) {
	evil := "a.ttf);}\nbody{background:url(http://evil/x)"
	got := Generate(Default([]string{evil}))

	want := `url("a.ttf);} body{background:url(http://evil/x)")`
	if !strings.Contains(got, want) {
		t.Fatalf("未按 CSS 字符串转义输出，got:\n%s", got)
	}
	if strings.Contains(got, "url(a.ttf") {
		t.Errorf("危险路径不应裸拼进 url()")
	}

	// src 行引号必须成对，说明注入内容被关在字符串里。
	var srcLine string
	for _, l := range strings.Split(got, "\n") {
		if strings.HasPrefix(l, "      src: ") {
			srcLine = l
			break
		}
	}
	if srcLine == "" {
		t.Fatal("未找到 src 行")
	}
	if n := strings.Count(srcLine, `"`); n != 2 {
		t.Errorf("src 行引号数为 %d(应为 2): %q", n, srcLine)
	}
	if n := strings.Count(srcLine, ")"); n != 3 {
		// url( ... ) + 注入里原生的 url(...) 的右括号，共 3 个；
		// 只要引号成对，这些括号都在字符串内部。
		t.Errorf("src 行右括号数为 %d, got: %q", n, srcLine)
	}
}

// 含空格等非安全字符但无注入意图的路径也要转义。
func TestGenerate_FontSrcWithSpaceQuoted(t *testing.T) {
	got := Generate(Default([]string{"res:///a b.ttf"}))
	if !strings.Contains(got, `url("res:///a b.ttf")`) {
		t.Errorf("含空格路径应加引号, got:\n%s", got)
	}
}

// 反斜杠与双引号按 CSS 字符串规则转义。
func TestGenerate_FontSrcBackslashAndQuote(t *testing.T) {
	got := Generate(Default([]string{`C:\fonts\"a.ttf`}))
	if !strings.Contains(got, `url("C:\\fonts\\\"a.ttf")`) {
		t.Errorf("反斜杠/引号转义不正确, got:\n%s", got)
	}
}

// 默认字体路径必须保持不带引号的原始格式（与样例 epub 字节一致）。
func TestGenerate_DefaultFontSrcUnquoted(t *testing.T) {
	got := Generate(Default([]string{
		"res:///system/fonts/DroidSansFallback.ttf",
		"res:///ebook/fonts/../../system/fonts/DroidSansFallback.ttf",
	}))
	want := "      src: url(res:///system/fonts/DroidSansFallback.ttf),\n" +
		"           url(res:///ebook/fonts/../../system/fonts/DroidSansFallback.ttf);\n"
	if !strings.Contains(got, want) {
		t.Fatalf("默认字体路径输出格式变了, got:\n%s", got)
	}
}

// 数值字段统一钳制：负数、超大值、NaN、Inf 都不能漏进 CSS。
func TestGenerate_ClampNumericFields(t *testing.T) {
	cases := []struct {
		name string
		in   Options
		want []string
		bad  []string
	}{
		{
			name: "fontsize 负数",
			in:   Options{FontSize: -50},
			want: []string{"font-size: 50%;"},
			bad:  []string{"font-size: -50%"},
		},
		{
			name: "fontsize 超大",
			in:   Options{FontSize: 99999999},
			want: []string{"font-size: 300%;"},
			bad:  []string{"99999999"},
		},
		{
			name: "lineheight 负数",
			in:   Options{LineHeight: -1},
			want: []string{"line-height: 50%;"},
			bad:  []string{"line-height: -1%"},
		},
		{
			name: "lineheight 超大",
			in:   Options{LineHeight: 99999999},
			want: []string{"line-height: 300%;"},
			bad:  []string{"99999999"},
		},
		{
			name: "零值仍取默认",
			in:   Options{},
			want: []string{"font-size: 100%;", "line-height: 120%;"},
		},
		{
			name: "margintop 负数",
			in:   Options{MarginTop: -3},
			want: []string{"margin-top: 0px;"},
			bad:  []string{"margin-top: -3px"},
		},
		{
			name: "margintop 超大",
			in:   Options{MarginTop: 999},
			want: []string{"margin-top: 50px;"},
			bad:  []string{"margin-top: 999px"},
		},
		{
			name: "indent 负数",
			in:   Options{Indent: -2},
			want: []string{"text-indent: 0em;"},
			bad:  []string{"-2em"},
		},
		{
			name: "indent 超大",
			in:   Options{Indent: 99},
			want: []string{"text-indent: 8em;"},
			bad:  []string{"99em"},
		},
		{
			name: "indent NaN",
			in:   Options{Indent: math.NaN()},
			want: []string{"text-indent: 0em;"},
			bad:  []string{"NaNem"},
		},
		{
			name: "indent +Inf",
			in:   Options{Indent: math.Inf(1)},
			want: []string{"text-indent: 0em;"},
			bad:  []string{"+Infem"},
		},
		{
			name: "indent -Inf",
			in:   Options{Indent: math.Inf(-1)},
			want: []string{"text-indent: 0em;"},
			bad:  []string{"-Infem"},
		},
	}
	for _, c := range cases {
		got := Generate(c.in)
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: 缺少 %q, got:\n%s", c.name, w, got)
			}
		}
		for _, b := range c.bad {
			if strings.Contains(got, b) {
				t.Errorf("%s: 不应出现 %q, got:\n%s", c.name, b, got)
			}
		}
	}
}

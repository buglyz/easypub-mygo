// Package converter 封装一次完整的 TXT→EPUB(可选 MOBI) 转换流程，
// 供命令行 CLI、桌面端与 WebUI 复用。
package converter

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/buglyz/easypub-mygo/internal/config"
	"github.com/buglyz/easypub-mygo/internal/css"
	"github.com/buglyz/easypub-mygo/internal/epub"
	"github.com/buglyz/easypub-mygo/internal/mobi"
	"github.com/buglyz/easypub-mygo/internal/txt"
	"github.com/buglyz/easypub-mygo/internal/util"
)

// InputError 表示用户输入参数/正则/编码等问题导致的错误，
// 供上层（如 WebUI）与服务端内部错误区分（HTTP 400 vs 500）。
type InputError struct {
	Err error
}

func (e *InputError) Error() string { return e.Err.Error() }
func (e *InputError) Unwrap() error { return e.Err }

// Options 描述一次转换所需的所有输入。
type Options struct {
	// Input TXT 文件绝对路径。
	Input string
	// Output 输出 EPUB 路径；为空时与 Input 同名同目录。
	Output string
	// Title/Author 书名与作者；Title 为空时自动推断。
	Title  string
	Author string
	// ConfigPath 可选的 config.xml 路径；为空自动探测。
	ConfigPath string
	// EReadersPath 可选的 ereaders.xml 路径；为空随 config 目录。
	EReadersPath string
	// FontIndex 阅读器字体方案索引；<0 用第一个。
	FontIndex int
	// EnableMobi 是否顺带通过内置引擎生成 MOBI。
	EnableMobi bool
	// Quiet 静默模式。
	Quiet bool
	// TXTOverrides 可选的逐项覆盖(WebUI/桌面端传入)。为 nil 时全部读 config 或默认。
	TXTOverrides *txt.Options
	// TXTOverrideAll 控制 TXTOverrides 的合并语义：
	//   false(默认) = 逐字段判空合并，只有非零/非空字段覆盖配置，未填字段保留 config 值；
	//   true        = 全量覆盖，TXTOverrides 的零值字段也生效(WebUI/桌面端传完整表单时使用)。
	// 之所以要显式开关，是因为 bool 字段无法区分"用户想关掉"与"没填"。
	TXTOverrideAll bool
	// CSSOverrides 可选的 CSS 排版覆盖(WebUI/桌面端传入)。
	CSSOverrides *CSSOverrides
	// BaseDir 独立于 Input 的配置查找基准目录(如 WebUI/桌面端的工作目录)。
	BaseDir string
	// CoverImagePath 可选本地封面图片路径(JPG/PNG/GIF/WebP)。
	CoverImagePath string
	// CoverImage 可选内存中的封面图片字节(优先级高于 CoverImagePath)。
	CoverImage []byte
	// ChaptersOverride 可选预编辑好的章节列表(桌面端可视化编辑后直出，非空时跳过 txt.Parse)。
	ChaptersOverride []txt.Chapter
	// KindleGenCompress 可选覆盖 MOBI 压缩级别（0/1/2）。
	KindleGenCompress int
	// KindleGenCompressSet 为 true 时 KindleGenCompress 的 0 值也生效(即 -c0 不压缩)。
	// 不设此标志时 0 表示"未指定"，回落到 config 的配置。
	KindleGenCompressSet bool
	// Encoding 强制指定输入 TXT 的编码(如 "GBK"/"Big5"/"UTF-16LE")；
	// 为空时自动探测。用于探测失败或误判时的人工兜底。
	Encoding string
}

// CSSOverrides 覆盖 CSS 排版参数(零值表示不使用该覆盖；MarginTop 为 0 时可配合 MarginTopSet=true 显式生效)。
type CSSOverrides struct {
	LineHeight   int
	FontSize     int
	MarginTop    int
	MarginTopSet bool
	TextAlign    int // 0=justify 1=left 2=center 3=right
	Indent       float64
}

// Result 描述一次转换的产物。
type Result struct {
	EpubPath     string
	MobiPath     string
	ChapterCount int
	Encoding     string
	OutputDir    string
	// Warning 是"成功但有降级"的提示(如编码有损解码)，供 UI 展示，不影响退出码。
	Warning string
	// LossyDecode 表示输入文本存在无法解码的字节，已被替换符替代。
	LossyDecode bool
}

// Convert 执行完整转换，返回产物信息。
func Convert(opt Options) (*Result, error) {
	return ConvertContext(context.Background(), opt)
}

// ConvertContext 同 Convert，但支持通过 ctx 取消（如取消耗时 mobi 转换或批量任务）。
func ConvertContext(ctx context.Context, opt Options) (*Result, error) {
	if !fileExists(opt.Input) {
		return nil, &InputError{Err: fmt.Errorf("输入文件不存在: %s", opt.Input)}
	}

	outPath := opt.Output
	if outPath == "" {
		ext := filepath.Ext(opt.Input)
		outPath = strings.TrimSuffix(opt.Input, ext) + ".epub"
	}

	text, enc, lossy, err := decodeInput(opt.Input, opt.Encoding)
	if err != nil {
		return nil, &InputError{Err: fmt.Errorf("读取 TXT 失败: %w", err)}
	}
	return convertContent(ctx, opt, text, enc, outPath, lossy)
}

// ConvertText 直接使用已解码的文本与编码名称执行转换，避免 WebUI/桌面端重复落盘与重读。
func ConvertText(ctx context.Context, opt Options, text, encoding string) (*Result, error) {
	if opt.Output == "" {
		return nil, &InputError{Err: fmt.Errorf("输出路径不能为空")}
	}
	if encoding == "" {
		encoding = "UTF-8"
	}
	return convertContent(ctx, opt, text, encoding, opt.Output, false)
}

// decodeInput 读取并解码输入文件。encoding 非空时强制按该编码解码，否则自动探测；
// 自动探测走容错路径，个别坏字节会被替换而不是让整本书转换失败。
func decodeInput(path, encoding string) (text, enc string, lossy bool, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", "", false, err
	}
	if strings.TrimSpace(encoding) != "" {
		s, derr := util.DecodeAs(b, strings.TrimSpace(encoding))
		if derr != nil {
			return "", "", false, derr
		}
		return s, strings.ToUpper(strings.TrimSpace(encoding)), false, nil
	}
	return util.DetectAndDecodeTolerant(b)
}

func convertContent(ctx context.Context, opt Options, text, enc, outPath string, lossy bool) (*Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	baseDir := opt.BaseDir
	if baseDir == "" {
		baseDir = filepath.Dir(opt.Input)
	}
	var cfg *config.Root
	cfgDir := baseDir
	if opt.ConfigPath != "" {
		c, err := config.Load(opt.ConfigPath)
		if err != nil {
			return nil, fmt.Errorf("读取 config 失败: %w", err)
		}
		cfg = c
		cfgDir = filepath.Dir(opt.ConfigPath)
	} else if baseDir != "" {
		cand := filepath.Join(baseDir, "config.xml")
		if fileExists(cand) {
			c, err := config.Load(cand)
			if err != nil {
				return nil, fmt.Errorf("读取 config 失败(%s): %w", cand, err)
			}
			cfg = c
			cfgDir = filepath.Dir(cand)
		}
	}

	var chapters []txt.Chapter
	if len(opt.ChaptersOverride) > 0 {
		chapters = opt.ChaptersOverride
	} else {
		txtOpt := buildTxtOptions(cfg)
		if opt.TXTOverrides != nil {
			txtOpt = mergeTxtOptions(txtOpt, *opt.TXTOverrides, opt.TXTOverrideAll)
		}
		var err error
		chapters, err = txt.Parse(text, txtOpt)
		if err != nil {
			return nil, &InputError{Err: fmt.Errorf("解析 TXT 失败: %w", err)}
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	bookTitle := opt.Title
	if bookTitle == "" {
		bookTitle = inferTitle(text, opt.Input)
	}

	coverImg := opt.CoverImage
	if len(coverImg) == 0 && opt.CoverImagePath != "" {
		b, err := os.ReadFile(opt.CoverImagePath)
		if err != nil {
			return nil, &InputError{Err: fmt.Errorf("读取封面图片失败: %w", err)}
		}
		if _, _, ok := epub.DetectImageType(b); !ok {
			return nil, &InputError{Err: fmt.Errorf("不支持的封面图片格式（仅支持 JPG/PNG/GIF/WebP）")}
		}
		coverImg = b
	}

	fontSrcs := resolveFontSrcs(cfg, cfgDir, opt.EReadersPath, opt.FontIndex)

	cssOpts := css.Default(fontSrcs)
	if cfg != nil && opt.CSSOverrides == nil {
		applyCSSOverrides(&cssOpts, cfg)
	}
	if opt.CSSOverrides != nil {
		applyCSSOverrideValues(&cssOpts, *opt.CSSOverrides)
	}
	cssContent := css.Generate(cssOpts)

	book := &epub.Book{
		Title:      bookTitle,
		Author:     opt.Author,
		Language:   "zh-CN",
		CSS:        cssContent,
		Chapters:   chapters,
		CoverImage: coverImg,
	}
	gen := epub.New(book)
	if err := gen.Build(outPath); err != nil {
		return nil, fmt.Errorf("生成 EPUB 失败: %w", err)
	}

	res := &Result{
		EpubPath:     outPath,
		ChapterCount: len(chapters),
		Encoding:     enc,
		OutputDir:    filepath.Dir(outPath),
		LossyDecode:  lossy,
	}
	if lossy {
		res.Warning = "输入文本存在无法解码的字节，已用替换符代替，请检查生成结果或用 --encoding 显式指定编码"
	}

	if opt.EnableMobi {
		mobiOpt := buildMobiOptions(cfg)
		// KindleGenCompressSet 让 -c0(不压缩) 这种"合法零值"也能生效；
		// 未设标志时 0 表示"未指定"，保留 config 里的级别。
		if opt.KindleGenCompressSet || opt.KindleGenCompress > 0 {
			mobiOpt.Compress = opt.KindleGenCompress
		}
		mobiPath, merr := mobi.ConvertContext(ctx, mobiOpt, outPath)
		if merr != nil {
			// 返回已生成的 EPUB 结果 + 错误：调用方据此提示"EPUB 已生成但 MOBI 失败"，
			// 而不是把整次转换当失败丢掉已经落盘的产物。
			return res, fmt.Errorf("EPUB 已生成但 MOBI 失败: %w", merr)
		}
		res.MobiPath = mobiPath
	}

	return res, nil
}

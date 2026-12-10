package mobi

import (
	"bytes"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"
)

// maxImagePixels 是单张图片允许解码的像素总数上限（约 40MP，超过常见印刷级扫描件）。
// image.Decode 会按图片声明的宽高一次性分配整幅像素缓冲：30000x30000 的高压缩比
// PNG 文件可能只有几百 KB，解码却要 ~3.6GB 内存，因此解码前必须先做尺寸校验。
const maxImagePixels = 40_000_000

// normalizeImageToJPEG 把任意受支持的图片规范化为 JPEG；无法解码时返回 (nil, nil)。
func normalizeImageToJPEG(raw []byte) ([]byte, image.Image) {
	// 只读头部（IHDR/SOF 等）拿宽高，不做完整解码。
	// 校验失败（头部损坏）时继续走完整解码，由解码器给出最终结论。
	if cfg, _, cerr := image.DecodeConfig(bytes.NewReader(raw)); cerr == nil {
		if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
			return nil, nil
		}
	}
	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xD8 {
			return raw, nil
		}
		return nil, nil
	}
	if format == "jpeg" && len(raw) <= 512<<10 {
		return raw, img
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		return nil, img
	}
	return buf.Bytes(), img
}

// placeholderJPEG 是一个合法的 1x1 灰度 JPEG。
// 图片转码失败时用它占住 record 槽位：recindex 在扁平化阶段已按 1-based 下标写死，
// 跳过失败的图片会让后续图片整体前移，正文插图全部错位到别的图。
var placeholderJPEG = buildPlaceholderJPEG()

func buildPlaceholderJPEG() []byte {
	img := image.NewGray(image.Rect(0, 0, 1, 1))
	var buf bytes.Buffer
	// 1x1 灰度图编码不可能失败（bytes.Buffer 写入永不报错），此处仅为形式上的兜底。
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 50}); err == nil && buf.Len() > 0 {
		return buf.Bytes()
	}
	return []byte{0xFF, 0xD8, 0xFF, 0xD9}
}

func buildThumbnailJPEG(src image.Image, maxW, maxH int) []byte {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return nil
	}
	dw, dh := sw, sh
	if dw > maxW {
		dh = dh * maxW / dw
		dw = maxW
	}
	if dh > maxH {
		dw = dw * maxH / dh
		dh = maxH
	}
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}

	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		sy := b.Min.Y + y*sh/dh
		for x := 0; x < dw; x++ {
			sx := b.Min.X + x*sw/dw
			c := color.RGBAModel.Convert(src.At(sx, sy)).(color.RGBA)
			dst.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 80}); err != nil {
		return nil
	}
	return buf.Bytes()
}

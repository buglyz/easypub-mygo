package desktop

import (
	_ "embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/icon.png
var appIconPNG []byte

var (
	appIconBitmapOnce sync.Once
	appIconBitmap     *ui.Bitmap
)

// AppIconPNG 返回由 assets/icon.svg 导出的 256×256 PNG 桌面图标字节数据。
func AppIconPNG() []byte {
	return appIconPNG
}

// AppIconBitmap 返回缓存的桌面图标位图（供顶栏品牌徽标复用，最高 96px 兼顾高 DPI 清晰度）。
func AppIconBitmap() *ui.Bitmap {
	appIconBitmapOnce.Do(func() {
		if len(appIconPNG) == 0 {
			return
		}
		if bmp, err := ui.DecodeBitmapScaled(appIconPNG, 96); err == nil {
			appIconBitmap = bmp
		}
	})
	return appIconBitmap
}

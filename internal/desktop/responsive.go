package desktop

import "github.com/egoist/mygo/ui"

// layoutMetrics 描述当前窗口尺寸下的三档响应式断点与派生参数。
type layoutMetrics struct {
	WinW    float32
	WinH    float32
	Compact bool
	Medium  bool
	Wide    bool
}

// currentLayout 读取当前上下文视口尺寸并计算响应式断点。
// 无头渲染或首帧尺寸尚未就绪时回落为默认窗宽 1160x780。
func currentLayout(c *ui.Context) layoutMetrics {
	w, h := c.Size()
	if w <= 0 {
		w = 1160
	}
	if h <= 0 {
		h = 780
	}
	return layoutMetrics{
		WinW:    w,
		WinH:    h,
		Compact: w < 820,
		Medium:  w >= 820 && w < 1060,
		Wide:    w >= 1060,
	}
}

func (m layoutMetrics) PagePad() float32 {
	switch {
	case m.Compact:
		return 14
	case m.Medium:
		return 20
	default:
		return 24
	}
}

func (m layoutMetrics) CardPad() float32 {
	if m.Compact {
		return 16
	}
	return 20
}

func (m layoutMetrics) StackOverview() bool {
	return m.WinW < 920
}

func (m layoutMetrics) StackFormPairs() bool {
	return m.WinW < 720
}

func (m layoutMetrics) NarrowHeader() bool {
	return m.WinW < 780
}

func (m layoutMetrics) CompactHeaderAction() bool {
	return m.WinW < 700
}

func (m layoutMetrics) FillFlowNav() bool {
	return m.WinW < 720
}

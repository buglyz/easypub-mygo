package desktop

import "image"

// TaskState 表示工作台后台任务的互斥状态。
//
// 单本加载、单本转换与批量转换共用这一份状态：同一时刻只允许一个任务运行。
// 之前分别用 Busy / Batch.Running 两个布尔判断，两套标志互不相干，
// 批量运行中仍能再启动单本转换，两个 converter 会对同一个 stem+".epub"
// 各做一次 tmp+rename，后写覆盖前写。
type TaskState int

const (
	// TaskIdle 空闲，可以启动任意任务。
	TaskIdle TaskState = iota
	// TaskLoading 正在加载 TXT 并识别章节。
	TaskLoading
	// TaskConverting 正在生成单本 EPUB/MOBI。
	TaskConverting
	// TaskBatch 正在批量转换目录。
	TaskBatch
)

// Busy 报告该状态是否表示有后台任务在运行（UI 禁用逻辑统一读它）。
func (s TaskState) Busy() bool { return s != TaskIdle }

// Label 返回用于提示文案的中文状态名。
func (s TaskState) Label() string {
	switch s {
	case TaskLoading:
		return "正在加载 TXT"
	case TaskConverting:
		return "正在生成 EPUB"
	case TaskBatch:
		return "正在批量转换"
	default:
		return "空闲"
	}
}

// String 便于日志与测试断言。
func (s TaskState) String() string {
	switch s {
	case TaskLoading:
		return "loading"
	case TaskConverting:
		return "converting"
	case TaskBatch:
		return "batch"
	default:
		return "idle"
	}
}

// SplitConfig 描述章节切分相关参数（与原版 EasyPub config.xml 对齐）。
type SplitConfig struct {
	Mode                  string   // auto | simple | full | count | whole
	SplitCount            int      // 按字数分章时的每章字数
	FullReg               string   // 完整正则
	SimpleRegP1           string   // 简易正则前段
	SimpleRegP2           int      // 序号类型: 0=阿拉伯/中文数字混合, 1=仅中文数字, 2=仅阿拉伯数字
	SimpleRegP3           string   // 简易正则尾段
	SimpleRegExt          string   // 简易正则扩展尾段
	SimpleRegLeadingSpace bool     // 允许行首空白
	AdditionalReg         []string // 附加正则列表
	RemoveBlankLine       bool     // 删除空行
	AddSpace              bool     // 段间加空行
	AddSpaceCount         int      // 空行数
	ForceEmptyChapter     bool     // 保留空章节
}

// StyleConfig 描述排版与阅读器字体参数。
type StyleConfig struct {
	LineHeight int     // 行高 %
	FontSize   int     // 字号 %
	MarginTop  int     // 段前距 px
	Indent     float64 // 首行缩进 em
	TextAlign  int     // 0=justify,1=left,2=center,3=right
	FontIndex  int     // ereaders.xml 阅读器索引
}

// AdvancedConfig 描述 MOBI / 输出与窗口设置。
type AdvancedConfig struct {
	EnableMobi        bool
	OutputToSrc       bool
	OutputFolder      string
	KindleGenCompress int // 0/1/2
	AlwaysOnTop       bool
}

// EReaderOption 描述 ereaders.xml 中的阅读器字体方案。
type EReaderOption struct {
	Index int
	Name  string
	Fonts []string
}

// PresetConfig 描述 config.xml 中预定义正则模板列表。
type PresetConfig struct {
	FullRegs       []string
	AdditionalRegs []string
}

// Config 是桌面端完整配置快照。
type Config struct {
	WorkDir      string
	ConfigPath   string
	EReadersPath string
	Split        SplitConfig
	Style        StyleConfig
	Advanced     AdvancedConfig
	Presets      PresetConfig
	EReaders     []EReaderOption
}

// LoadedBook 描述已导入的 TXT 文件摘要。
type LoadedBook struct {
	Path          string
	FileName      string
	SizeBytes     int64
	Encoding      string
	TotalLines    int
	TotalChars    int
	InferredTitle string
	// LossyDecode 表示源文件存在无法解码的字节，已被替换为 U+FFFD。
	LossyDecode bool
}

// ChapterItem 是可视化章节管理器中的单条章节记录。
// State: normal(正常) | excluded(移出目录/合并到上一章) | purged(彻底删除正文)
type ChapterItem struct {
	ID        int
	Title     string
	StartLine int // 1-based 原始起始行
	EndLine   int // 1-based 原始结束行(含)
	LineCount int
	CharCount int
	State     string
	Custom    bool // 手动按行号插入的章节
}

// ChapterPreview 返回单章排版段落与原始行文本。
type ChapterPreview struct {
	Title      string
	StartLine  int
	EndLine    int
	CharCount  int
	Paragraphs []string
	RawLines   []string
	Truncated  bool
}

// CoverInfo 描述自定义封面图片预览（包含已解码图像供 Native UI 直接渲染）。
type CoverInfo struct {
	Path  string
	Name  string
	Image image.Image
	Raw   []byte
}

// ConvertRequest 是桌面端单本转换请求。
type ConvertRequest struct {
	Title          string
	Author         string
	OutputPath     string
	CoverImagePath string
	// ConfigPath 是当前生效的 config.xml（用户导入过外部配置时指向该文件），
	// 保证转换读取的配置与设置页保存的是同一份。
	ConfigPath string
	Split      SplitConfig
	Style      StyleConfig
	Advanced   AdvancedConfig
	Chapters   []ChapterItem
}

// ConvertResponse 是单本转换结果。
type ConvertResponse struct {
	EpubPath     string
	MobiPath     string
	ChapterCount int
	Encoding     string
	DurationMs   int64
	// Partial 表示 EPUB 已成功落盘但 MOBI 阶段失败：结果算"部分成功"，
	// 调用方仍应记录 EpubPath 以便"打开所在目录"可用。
	Partial bool
	// Warning 是成功但有降级的提示（MOBI 失败原因、编码有损等），可直接展示给用户。
	Warning string
	// Renamed 表示目标文件已存在，实际写入的是自动递增的新路径（EpubPath 为真实路径）。
	Renamed bool
}

// BatchRequest 是批量目录转换请求。
type BatchRequest struct {
	InputDir             string
	OutputDir            string
	Author               string
	SkipExisting         bool
	Jobs                 int
	EnableMobi           bool
	KindleGenCompress    int
	KindleGenCompressSet bool
	FontIndex            int
	ConfigPath           string
	EReadersPath         string
}

// BatchItemResult 是批量模式单文件结果。
type BatchItemResult struct {
	Input    string
	FileName string
	Output   string
	Encoding string
	Chapters int
	Status   string // ok | skipped | failed
	Error    string
}

// BatchResponse 是批量目录转换汇总。
type BatchResponse struct {
	OutputDir  string
	Total      int
	Succeeded  int
	Skipped    int
	Failed     int
	Canceled   int
	DurationMs int64
	Items      []BatchItemResult
}

// osu 包实现了 osu! 谱面文件的解析和数据模型。
// 核心功能：解压 .osz 文件、解析 .osu 格式的谱面文件、
// 提取音频/背景图片路径。
// 依赖：标准库（archive/zip、bufio、strconv）
package osu

// Beatmap 表示一个已解析的 osu! 谱面（仅支持 mania 模式，即 Mode=3）。
// 字段映射自 .osu 文件各章节（[General]、[Metadata]、[Difficulty] 等）。
// 如果 KeyCount < 1（未设置），GetKeyCount() 默认返回 4（4K 模式）。
type Beatmap struct {
	// General 章节
	AudioFilename string // 音频文件名（相对于 .osz 内路径）
	AudioLeadIn   int    // 音频提前播放时间（毫秒）
	PreviewTime   int    // 预览起始点（毫秒）
	Mode          int    // 游戏模式（3 = mania，其他模式会被过滤）

	// Metadata 章节
	Title         string // 歌曲标题（ASCII）
	TitleUnicode  string // 歌曲标题（Unicode，含日文/中文等字符）
	Artist        string // 艺术家（ASCII）
	ArtistUnicode string // 艺术家（Unicode）
	Creator       string // 谱面作者
	Version       string // 难度名（如 "Another"、"Expert"）
	BeatmapID     int    // 谱面唯一 ID
	BeatmapSetID  int    // 谱面集 ID（同一首歌的不同难度共享此 ID）

	// Difficulty 章节
	HPDrainRate       float64 // HP 掉血速度
	KeyCount          int     // mania 模式下的键位数（来自 CircleSize 字段）
	OverallDifficulty float64 // 整体难度（OD，影响判定窗口）
	ApproachRate      float64 // 接近速度（AR，影响音符出现到判定线的时长）

	// TimingPoints 章节
	TimingPoints []TimingPoint // 时间点列表（BPM 变化点）

	// HitObjects 章节
	HitObjects []HitObject // 击打对象列表（所有音符）

	// Events 章节
	BackgroundImage string // 背景图片文件名
}

// TimingPoint 表示一个时间点，定义该时刻之后的 BPM 和节拍信息。
// osu! 的时间点分两种：
//   - 非继承（Uninherited=true）：定义新的 BPM
//   - 继承（Uninherited=false，即滑条速度点）：负的 BeatLength 表示速度倍率
type TimingPoint struct {
	Time        int     // 起始时间（毫秒）
	BeatLength  float64 // 每拍时长（毫秒），负值 = 继承时间点
	Meter       int     // 拍号（如 4 = 4/4 拍）
	SampleSet   int     // 音效集编号
	SampleIndex int     // 音效索引
	Volume      int     // 音量（0~100）
	Uninherited bool    // true=非继承（BPM 点），false=继承（滑条速度点）
	Effects     int     // 效果标志位
}

// HitObject 表示谱面中的一个击打对象（音符或长按音符）。
// 对于 hold 音符（Type & 128 != 0），IsHold=true，HoldReleaseTime 为释放时间。
// Column 由 X 坐标和 KeyCount 计算得出（parser.go 中 ParseBeatmapFile 自动计算）。
type HitObject struct {
	X               int  // X 坐标（0~512，决定所属列）
	Y               int  // Y 坐标（osu!mania 中通常为 192，不使用）
	HitTime         int  // 击打时间（毫秒，从谱面起始计算）
	Type            int  // 类型标志位（1=普通, 5=长按头, 6=长按尾）
	HitSound        int  // 击打音效
	HitEndTime      int  // 长按音符的结束时间（毫秒）
	Column          int  // 计算后的列索引（0 ~ KeyCount-1）
	IsHold          bool // 是否为长按音符（hold/long note）
	HoldReleaseTime int  // 长按音符的释放时间（毫秒）
}

// GetKeyCount 返回谱面的键位数。
// 如果 KeyCount 未设置或小于 1，默认返回 4（4K 模式）。
// 用于在解析后确定列数和 UI 布局。
func (b *Beatmap) GetKeyCount() int {
	keys := b.KeyCount
	if keys < 1 {
		keys = 4 // 默认 4K
	}
	return keys
}

// GetColumn 根据 HitObject 的 X 坐标计算所属列。
// osu!mania 的 playfield 宽度固定为 512 像素，等分为 keyCount 列。
// 列号 = X / (512 / keyCount)，超出范围时截断到最后一列。
func (h *HitObject) GetColumn(keyCount int) int {
	columnWidth := 512 / keyCount
	col := h.X / columnWidth
	if col >= keyCount {
		col = keyCount - 1
	}
	return col
}

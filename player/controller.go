// player 包实现了 osu!mania 的播放/游戏主逻辑。
// 核心文件：controller.go（播放控制接口定义）、game.go（游戏循环实现）
// 依赖：audio（音频播放）、osu（谱面解析）
package player

// PlayStatus 表示当前播放状态
type PlayStatus int

const (
	StatusStopped PlayStatus = iota // 停止：无播放，位置已重置
	StatusPlaying                   // 播放中：音频和音符滚动正在运行
	StatusPaused                    // 暂停：音频暂停，位置保持
)

// PlaybackState 表示当前的完整播放状态快照，用于 UI 展示或状态同步
type PlaybackState struct {
	Status   PlayStatus // 播放状态（停止/播放中/暂停）
	Position float64    // 当前播放位置（秒）
	Duration float64    // 音频总时长（秒）
	Speed    float64    // 播放速度倍率（1.0 = 正常速度）
}

// PlaybackController 定义了播放控制的统一接口。
// Game 结构体实现了该接口（在 game.go 中有编译期类型断言验证）。
// 通过接口抽象，便于未来替换音频后端或添加 mock 测试。
type PlaybackController interface {
	// Play 开始或恢复播放。
	// 如果已在播放状态，应返回 nil（无操作）。
	Play() error

	// Pause 暂停播放，保持当前位置以便恢复
	Pause() error

	// Stop 停止播放并重置位置到起始点
	Stop() error

	// Seek 跳转到指定位置（秒）。
	// 非负值：跳到该位置；负值：跳到 0
	Seek(seconds float64) error

	// SetSpeed 设置播放速度倍率。
	// 注意：当前音频层不支持变速（仅视觉卷轴速度受此影响）
	SetSpeed(rate float64) error

	// GetPosition 返回当前播放位置（秒）
	GetPosition() float64

	// GetDuration 返回音频总时长（秒）
	GetDuration() float64

	// IsPlaying 返回是否正在播放
	IsPlaying() bool

	// GetState 返回完整的播放状态快照
	GetState() PlaybackState

	// SetVolume 设置音量（0.0 = 静音，1.0 = 最大）
	SetVolume(volume float64) error

	// GetVolume 返回当前音量
	GetVolume() float64
}

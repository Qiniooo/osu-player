// audio 包封装了 osu!mania 的音频播放功能。
// 基于 Ebitengine 的 audio.Context 实现 MP3/WAV/OGG 解码和播放。
// 依赖：github.com/hajimehoshi/ebiten/v2/audio 及其子包（mp3、vorbis、wav）
//
// 关键设计决策：
//   - 使用 wall-clock 时间跟踪播放位置（而非 audio.Player.Current()），
//     因为 Current() 返回的是解码缓冲区位置（超前于实际扬声器输出），
//     直接用它做音符同步会产生偏差。
//   - Seek 通过重新加载并设置虚拟位置实现（底层流解码器不支持随机访问）。
//   - 变速功能仅影响视觉卷轴速度（ebiten 音频层不支持真实的音频变速）。
package audio

import (
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/mp3"
	"github.com/hajimehoshi/ebiten/v2/audio/vorbis"
	"github.com/hajimehoshi/ebiten/v2/audio/wav"
)

// PlayStatus 表示音频播放状态
type PlayStatus int

const (
	StatusStopped PlayStatus = iota // 停止：无音频加载或已手动停止
	StatusPlaying                   // 播放中：音频输出到扬声器
	StatusPaused                    // 暂停：音频暂停，位置已冻结
)

// Player 管理音频文件的解码、播放控制和时间追踪。
// 每个 Player 实例对应一个音频文件，调用 Load() 后即可播放。
// 不提供并发安全保护，应在单个 goroutine 中使用。
type Player struct {
	audioContext *audio.Context // Ebitengine 音频上下文（共享）
	audioPlayer  *audio.Player  // Ebitengine 音频播放器实例
	status       PlayStatus     // 当前播放状态
	sampleRate   int            // 音频采样率（MP3/WAV=44100, OGG=48000）
	duration     time.Duration  // 音频总时长（从 PCM 长度计算）
	speed        float64        // 速度倍率（仅视觉，不影响实际音频）
	volume       float64        // 音量（0.0~1.0）
	audioFile    *os.File       // 打开的音频文件句柄（解码器流式读取时需要保持打开）

	// 使用 wall-clock 时间追踪实际播放位置。
	// 原理：记录开始播放的时刻，每次 GetPosition() 用 time.Since() 计算。
	// 这样避免使用 audio.Player.Current()（其返回解码器位置，与实际输出有延迟）。
	playStartTime time.Time     // 最近一次 Play() 或 Seek() 的时刻
	pausedTime    time.Duration // 暂停前已播放的累计时间

	// 当前音频文件路径，用于 Seek() 操作时重新解码
	currentFilePath string
}

// NewPlayer 创建一个新的音频播放器实例。
// audioContext 应全局共享，每个音频上下文可创建多个 Player。
func NewPlayer(audioContext *audio.Context) *Player {
	return &Player{
		audioContext: audioContext,
		status:       StatusStopped,
		speed:        1.0,
		volume:       1.0,
	}
}

// Load 加载指定路径的音频文件并解码。
// 支持格式：.mp3（44100Hz）、.wav（44100Hz）、.ogg（48000Hz）。
// 自动关闭前一次加载的文件，保存文件句柄以备流式读取。
func (p *Player) Load(filePath string) error {
	// 停止当前播放并关闭之前的文件
	p.Stop()

	log.Printf("loading audio file: %s", filePath)

	file, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("failed to open audio file: %w", err)
	}

	// 根据文件扩展名选择对应的解码器
	var stream io.ReadSeeker

	switch {
	case len(filePath) > 4 && filePath[len(filePath)-4:] == ".mp3":
		s, err := mp3.Decode(p.audioContext, file)
		if err != nil {
			file.Close()
			return fmt.Errorf("failed to decode mp3: %w", err)
		}
		stream = s
		p.sampleRate = 44100
	case len(filePath) > 4 && filePath[len(filePath)-4:] == ".wav":
		s, err := wav.Decode(p.audioContext, file)
		if err != nil {
			file.Close()
			return fmt.Errorf("failed to decode wav: %w", err)
		}
		stream = s
		p.sampleRate = 44100
	case len(filePath) > 4 && filePath[len(filePath)-4:] == ".ogg":
		s, err := vorbis.Decode(p.audioContext, file)
		if err != nil {
			file.Close()
			return fmt.Errorf("failed to decode ogg: %w", err)
		}
		stream = s
		p.sampleRate = 48000
	default:
		file.Close()
		return fmt.Errorf("unsupported audio format: %s", filePath)
	}

	// 从解码流中获取 PCM 数据总字节数，计算音频时长。
	// Length() 返回 PCM 字节数，对于双声道 16-bit PCM：
	// 每帧 = 2声道 × 2字节 = 4字节
	// 时长 = 总帧数 / 采样率
	if ss, ok := stream.(interface{ Length() int64 }); ok {
		totalBytes := ss.Length()
		if totalBytes > 0 {
			const bytesPerFrame = 4 // 双声道 16-bit PCM
			totalFrames := totalBytes / bytesPerFrame
			p.duration = time.Duration(totalFrames) * time.Second / time.Duration(p.sampleRate)
		}
	}

	// 创建 Ebitengine 音频播放器
	player, err := audio.NewPlayer(p.audioContext, stream)
	if err != nil {
		file.Close()
		return fmt.Errorf("failed to create audio player: %w", err)
	}
	p.audioPlayer = player
	p.audioFile = file // 保持文件打开，供解码器底层流式读取
	p.currentFilePath = filePath

	return nil
}

// Play 开始或恢复播放。
// 如果当前状态已是 StatusPlaying，直接返回 nil（防重复调用）。
// 从停止状态恢复时重置累计时间；从暂停状态恢复时保留累计时间。
func (p *Player) Play() error {
	if p.audioPlayer == nil {
		return fmt.Errorf("no audio loaded")
	}
	if p.status == StatusPlaying {
		return nil // 已是播放状态，防止 playStartTime 被覆盖
	}

	// 从停止状态启动时，清除之前残留的 pausedTime
	if p.status == StatusStopped {
		p.pausedTime = 0
	}
	p.audioPlayer.Play()
	p.playStartTime = time.Now()
	p.status = StatusPlaying
	return nil
}

// Pause 暂停播放。
// 累计从本次播放开始到暂停的时刻差，保存到 pausedTime 中。
func (p *Player) Pause() {
	if p.audioPlayer == nil || p.status != StatusPlaying {
		return
	}
	p.audioPlayer.Pause()
	p.pausedTime += time.Since(p.playStartTime)
	p.status = StatusPaused
}

// Stop 停止播放并释放资源。
// 关闭音频播放器和文件句柄，重置位置和时间追踪。
func (p *Player) Stop() {
	if p.audioPlayer != nil {
		p.audioPlayer.Pause()
		p.audioPlayer = nil
	}
	if p.audioFile != nil {
		p.audioFile.Close()
		p.audioFile = nil
	}
	p.playStartTime = time.Time{}
	p.pausedTime = 0
	p.status = StatusStopped
}

// Seek 跳转到指定位置（秒）。
// 实现方式：重新解码音频文件（因为 Ebitengine 的流式解码器不支持随机访问），
// 然后通过设置 pausedTime 模拟跳转位置。
// 如果原状态为播放中，跳转后自动恢复播放。
func (p *Player) Seek(seconds float64) error {
	if p.currentFilePath == "" {
		return fmt.Errorf("no audio file loaded")
	}

	wasPlaying := p.status == StatusPlaying

	// 重新加载音频文件（重新解码）
	if err := p.Load(p.currentFilePath); err != nil {
		return fmt.Errorf("seek failed: %w", err)
	}

	if p.audioPlayer != nil {
		p.audioPlayer.Pause()

		// 通过 wall-clock 模拟跳转：
		// 设置 pausedTime = 目标秒数，playStartTime = 当前时刻，
		// GetPosition() 返回 pausedTime + (time.Now - playStartTime)，
		// 在未播放时 pausedTime 就是当前位置。
		seekDuration := time.Duration(seconds * float64(time.Second))
		p.pausedTime = seekDuration
		p.playStartTime = time.Now()
		p.status = StatusStopped

		if wasPlaying {
			p.status = StatusPaused
			if err := p.Play(); err != nil {
				return fmt.Errorf("seek play resume failed: %w", err)
			}
		}
	}

	return nil
}

// SetSpeed 设置播放速度倍率。
// 注意：Ebitengine 的音频层不支持真实的音频变速（改变音调），
// 因此此方法仅记录速度值供视觉卷轴速度使用，音频播放速度不变。
func (p *Player) SetSpeed(speed float64) {
	p.speed = speed
	log.Printf("audio speed set to %.2fx (note: audio pitch remains unchanged, only scroll speed adjusts)", speed)
}

// GetPosition 返回当前播放位置（秒）。
// 使用 wall-clock 时间计算，避免 audio.Player.Current() 的偏差。
// 计算公式：
//   - 播放中：pausedTime + (当前时刻 - playStartTime)
//   - 暂停中：pausedTime（已冻结）
//   - 停止中：0
func (p *Player) GetPosition() float64 {
	if p.status == StatusStopped || p.playStartTime.IsZero() {
		return 0
	}
	if p.status == StatusPaused {
		return p.pausedTime.Seconds()
	}
	return (p.pausedTime + time.Since(p.playStartTime)).Seconds()
}

// GetDuration 返回音频总时长（秒）。
// 在 Load() 时从 PCM 数据长度计算得出。
func (p *Player) GetDuration() float64 {
	if p.duration > 0 {
		return p.duration.Seconds()
	}
	return 0
}

// IsPlaying 返回是否正在播放
func (p *Player) IsPlaying() bool {
	return p.status == StatusPlaying
}

// GetStatus 返回当前播放状态
func (p *Player) GetStatus() PlayStatus {
	return p.status
}

// GetSpeed 返回当前播放速度倍率
func (p *Player) GetSpeed() float64 {
	return p.speed
}

// SetVolume 设置音量（0.0 = 静音，1.0 = 最大）
func (p *Player) SetVolume(volume float64) {
	p.volume = volume
	if p.audioPlayer != nil {
		p.audioPlayer.SetVolume(volume)
	}
}

// Close 释放所有资源（播放器停止、文件关闭）
func (p *Player) Close() {
	p.Stop()
}

// player 包实现了 osu!mania 的播放/游戏主逻辑。
// 核心文件：controller.go（播放控制接口定义）、game.go（游戏循环实现）
// 依赖：audio（音频播放）、osu（谱面解析）、ebiten（窗口与渲染）
package player

import (
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg" // 注册 JPEG 解码器供 image.Decode 识别
	_ "image/png"  // 注册 PNG 解码器供 image.Decode 识别
	"log"
	"math"
	"os"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"

	audio2 "osu-player/audio"
	"osu-player/osu"
)

// ==================== 布局常量 ====================

const (
	screenWidth  = 800 // 窗口宽度（像素）
	screenHeight = 600 // 窗口高度（像素）

	playFieldX      = 60  // 游戏区域左上角 X
	playFieldY      = 40  // 游戏区域左上角 Y
	playFieldWidth  = 420 // 游戏区域宽度
	playFieldHeight = 520 // 游戏区域高度

	judgeLineY = playFieldY + playFieldHeight - 40 // 判定线的 Y 坐标（音符击打线）

	noteHeight = 16 // 音符精灵的高度（像素）
	noteGap    = 4  // 音符与列边缘的间距（像素）

	// 卷轴速度分级：按 [ 和 ] 键调节
	scrollTierMin     = 200.0  // 最低速度（像素/秒）
	scrollTierMax     = 1400.0 // 最高速度（像素/秒）
	scrollTierStep    = 100.0  // 每级增减量（像素/秒）
	scrollTierDefault = 4      // 默认等级：200+4*100 = 600 px/s
)

// ==================== 颜色常亮 ====================

var (
	clrBg         = color.RGBA{0x1a, 0x1a, 0x2e, 0xff} // 背景底色（深蓝紫）
	clrTrack      = color.RGBA{0x16, 0x21, 0x3e, 0xff} // 轨道底色
	clrColumn     = color.RGBA{0x2a, 0x3a, 0x5e, 0x66} // 列分隔线
	clrJudge      = color.RGBA{0xff, 0x6b, 0x9d, 0xff} // 判定线（亮粉红）
	clrJudgeGlow  = color.RGBA{0xff, 0x6b, 0x9d, 0x18} // 判定线辉光
	clrNote       = color.RGBA{0xff, 0x6b, 0x9d, 0xff} // 音符颜色
	clrHold       = color.RGBA{0xff, 0x6b, 0x9d, 0x55} // 长按条颜色（半透明）
	clrMissed     = color.RGBA{0x66, 0x66, 0x66, 0x66} // 已 Miss 的音符
	clrText       = color.RGBA{0xff, 0xff, 0xff, 0xff} // 主文字（白色）
	clrTextDim    = color.RGBA{0xaa, 0xaa, 0xcc, 0xff} // 次要文字（淡紫灰）
	clrAccent     = color.RGBA{0xff, 0x6b, 0x9d, 0xff} // 强调色（粉红）
	clrSpeed      = color.RGBA{0xff, 0xeb, 0x3b, 0xff} // 速度文字（黄色）
	clrProgressBg = color.RGBA{0x2a, 0x2a, 0x3e, 0xff} // 进度条背景
	clrProgress   = color.RGBA{0xff, 0x6b, 0x9d, 0xff} // 进度条填充
	clrDebug      = color.RGBA{0x00, 0xff, 0x88, 0xff} // 调试信息（绿色）
)

// 编译期检查：Game 是否实现了 PlaybackController 接口
var _ PlaybackController = (*Game)(nil)

// ==================== 核心结构体 ====================

// Game 是 Ebitengine 游戏主循环的实现（实现了 ebiten.Game 接口）。
// 职责包括：
//   - 输入处理（键盘快捷键）
//   - 音频播放控制（播放/暂停/停止/跳转/变速）
//   - 音符状态管理（已打中/已错过）
//   - 画面渲染（背景/轨道/判定线/音符/UI/调试信息）
//   - 谱面切换（左右方向键）
//
// 生命周期：main.go 创建 → ebiten.RunGame 循环调用 Update/Draw → 窗口关闭后销毁
type Game struct {
	// 音频系统
	audioCtx *audio.Context // Ebitengine 音频上下文（全局共享，44100Hz）
	audioPl  *audio2.Player // 音频播放器封装（支持 MP3/WAV/OGG）

	// 谱面数据
	beatmap    *osu.Beatmap    // 当前选中的谱面
	loadResult *osu.LoadResult // .osz 加载结果（包含所有谱面和资源路径）
	oszLoader  *osu.OszLoader  // OSZ 解压器

	// 播放控制状态
	status PlayStatus // 当前播放状态（停止/播放/暂停）
	speed  float64    // 播放速度倍率（0.25~3.0）
	volume float64    // 音量（0.0~1.0）

	// 音符动画状态
	notes []NoteAnim // 与 beatmap.HitObjects 一一对应的动画状态

	// 字体资源
	font      font.Face // 正文字体（16px）
	fontSmall font.Face // 小字体（13px）
	fontLarge font.Face // 大字体（22px）

	// 背景图片（预渲染，每帧复用）
	backgroundImage     *ebiten.Image            // 缩放并调暗后的背景
	backgroundImageOpts *ebiten.DrawImageOptions // 绘制选项

	// 调试模式
	showDebugInfo bool // 是否显示 FPS/TPS/位置等调试信息

	// 多谱面管理
	loadedBeatmaps       []*osu.Beatmap // 从 .osz 中解析出的所有谱面
	selectedBeatmapIndex int            // 当前选中的谱面索引
	oszFilePath          string         // .osz 文件路径

	// 卷轴速度
	currentScrollTier int // 当前速度等级（0 ~ (scrollTierMax-scrollTierMin)/scrollTierStep）

	// ========== 预渲染精灵（preRender() 中初始化，每帧复用） ==========
	trackImage            *ebiten.Image // 轨道背景（含列分隔线）
	judgeLineImage        *ebiten.Image // 判定线（2px 高亮线）
	judgeLineGlowImage    *ebiten.Image // 判定线辉光（4px 半透明延伸）
	noteSprite            *ebiten.Image // 音符精灵
	missedNoteSprite      *ebiten.Image // 已错过音符精灵
	progressBarBackground *ebiten.Image // 进度条背景
	progressBarFill       *ebiten.Image // 进度条填充
	columnWidth           int           // 每列宽度（像素）
	keyCountInBeatmap     int           // 当前谱面的键位数

	// 长按条 body 的 1px 高 tile，通过 GeoM.Scale(1, height) 拉伸，
	// 避免每帧创建新 Image 造成 GC 压力
	holdBodyTile *ebiten.Image
}

// NoteAnim 表示一个音符的动画状态，与 osu.HitObject 一一对应。
// 状态转移：Active=true → Hit/Missed=true → 不再渲染
type NoteAnim struct {
	Obj    *osu.HitObject // 对应的原始谱面数据
	Active bool           // 是否活跃（false = 已从画面移除）
	Hit    bool           // 是否已打中
	Missed bool           // 是否已错过（音符越过判定线未被击打）
}

// ==================== 初始化 ====================

// NewGame 创建并初始化 Game 实例。
// 初始化顺序：
//  1. 创建 Game 结构体（设置默认值）
//  2. 初始化音频上下文（audio.NewContext(44100)）
//  3. 加载系统字体（Windows Fonts）
//  4. 解压并加载 .osz 文件（包括谱面解析、音频加载、背景加载）
func NewGame(oszPath string) (*Game, error) {
	g := &Game{
		status:            StatusStopped,
		speed:             1.0,
		volume:            1.0,
		oszFilePath:       oszPath,
		currentScrollTier: scrollTierDefault,
		oszLoader:         osu.NewOszLoader("extracted"),
		holdBodyTile:      nil, // 在 preRender 中初始化
	}

	// 初始化音频上下文和播放器（全局只需一次）
	g.initAudio()

	g.loadFont()
	if err := g.loadOsz(oszPath); err != nil {
		return nil, fmt.Errorf("failed to load .osz: %w", err)
	}

	return g, nil
}

// loadFont 尝试加载系统字体用于文本渲染。
// 按优先级尝试：NotoSansSC（中文）→ Microsoft YaHei → Arial
// 如果所有字体都加载失败，文字相关 UI 将不显示（不会崩溃）。
func (g *Game) loadFont() {
	paths := []string{
		"C:\\Windows\\Fonts\\NotoSansSC-VF.ttf",
		"C:\\Windows\\Fonts\\msyh.ttc",
		"C:\\Windows\\Fonts\\arial.ttf",
	}
	var loaded bool
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		tt, err := opentype.Parse(data)
		if err != nil {
			continue
		}
		g.fontLarge, _ = opentype.NewFace(tt, &opentype.FaceOptions{Size: 22, DPI: 72, Hinting: font.HintingFull})
		g.font, _ = opentype.NewFace(tt, &opentype.FaceOptions{Size: 16, DPI: 72, Hinting: font.HintingFull})
		g.fontSmall, _ = opentype.NewFace(tt, &opentype.FaceOptions{Size: 13, DPI: 72, Hinting: font.HintingFull})
		loaded = true
		break
	}
	if !loaded {
		fmt.Println("Warning: Could not load any system ttf fonts. UI text may not display.")
	}
}

// loadOsz 解压并加载 .osz 文件，包括解析所有谱面、加载音频和背景图片。
func (g *Game) loadOsz(path string) error {
	res, err := g.oszLoader.Load(path)
	if err != nil {
		return err
	}
	g.loadResult = res
	g.loadedBeatmaps = res.Beatmaps
	if len(g.loadedBeatmaps) > 0 {
		g.selectBeatmap(0) // 默认选择第一个谱面
	}
	if res.BgImagePath != "" {
		g.loadBg(res.BgImagePath)
	}
	return nil
}

// selectBeatmap 切换到指定索引的谱面。
// 会停止当前播放、重置音符状态、预渲染精灵、加载对应的音频文件。
func (g *Game) selectBeatmap(idx int) {
	if idx < 0 || idx >= len(g.loadedBeatmaps) {
		return
	}

	// 先停止当前播放
	g.Stop()

	g.selectedBeatmapIndex = idx
	g.beatmap = g.loadedBeatmaps[idx]

	// 创建音符动画状态数组，与谱面 HitObjects 一一对应
	g.notes = make([]NoteAnim, len(g.beatmap.HitObjects))
	for i := range g.beatmap.HitObjects {
		g.notes[i] = NoteAnim{Obj: &g.beatmap.HitObjects[i], Active: true}
	}

	g.preRender() // 重新预渲染精灵（列宽可能变化）

	// 加载对应的音频文件
	if g.loadResult != nil {
		audioPath := g.findAudioPath()
		if audioPath != "" && g.audioPl != nil {
			if err := g.audioPl.Load(audioPath); err != nil {
				fmt.Printf("audio warn: %v\n", err)
			}
		}
	}
}

// preRender 预渲染所有可复用的精灵图像。
// 在谱面切换或初始化时调用一次，之后每帧绘制时直接使用预渲染图像。
// 预渲染内容：轨道背景、列分隔线、判定线、音符精灵、长按条 tile、进度条
func (g *Game) preRender() {
	if g.beatmap == nil {
		return
	}

	g.keyCountInBeatmap = g.beatmap.GetKeyCount()
	g.columnWidth = playFieldWidth / g.keyCountInBeatmap

	// ----- 轨道背景 -----
	g.trackImage = ebiten.NewImage(playFieldWidth, playFieldHeight)
	g.trackImage.Fill(clrTrack)

	// 列分隔线（竖线）
	for i := 1; i < g.keyCountInBeatmap; i++ {
		x := i * g.columnWidth
		colImg := ebiten.NewImage(1, playFieldHeight)
		colImg.Fill(clrColumn)
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(float64(x), 0)
		g.trackImage.DrawImage(colImg, op)
	}

	// ----- 判定线 -----
	g.judgeLineImage = ebiten.NewImage(playFieldWidth, 2)
	g.judgeLineImage.Fill(clrJudge)
	g.judgeLineGlowImage = ebiten.NewImage(playFieldWidth, 4)
	g.judgeLineGlowImage.Fill(clrJudgeGlow)

	// ----- 音符精灵 -----
	nw := g.columnWidth - noteGap*2
	if nw < 4 {
		nw = 4 // 最小宽度保护
	}
	g.noteSprite = ebiten.NewImage(nw, noteHeight)
	g.noteSprite.Fill(clrNote)

	g.missedNoteSprite = ebiten.NewImage(nw, noteHeight)
	g.missedNoteSprite.Fill(clrMissed)

	// 长按条 body tile：1px 高，通过 GeoM.Scale 垂直拉伸
	holdBodyWidth := nw - 8
	if holdBodyWidth < 2 {
		holdBodyWidth = 2
	}
	g.holdBodyTile = ebiten.NewImage(holdBodyWidth, 1)
	g.holdBodyTile.Fill(clrHold)

	// ----- 进度条 -----
	g.progressBarBackground = ebiten.NewImage(260, 6)
	g.progressBarBackground.Fill(clrProgressBg)
	g.progressBarFill = ebiten.NewImage(260, 6)
	g.progressBarFill.Fill(clrProgress)
}

// loadBg 加载并处理背景图片。
// 流程：打开图片文件 → 解码 → 缩放到铺满窗口 → 调暗颜色
// 如果加载或解码失败，只记录警告不阻止程序运行。
func (g *Game) loadBg(path string) {
	f, err := os.Open(path)
	if err != nil {
		log.Printf("Warning: failed to open background image %s: %v", path, err)
		return
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		log.Printf("Warning: failed to decode background image %s: %v", path, err)
		return
	}
	g.backgroundImage = ebiten.NewImageFromImage(img)

	// 缩放图片使其铺满窗口（保持宽高比，取较大缩放比）
	w, h := g.backgroundImage.Bounds().Dx(), g.backgroundImage.Bounds().Dy()
	sx := float64(screenWidth) / float64(w)
	sy := float64(screenHeight) / float64(h)
	s := sx
	if sy > s {
		s = sy
	}
	g.backgroundImageOpts = &ebiten.DrawImageOptions{}
	g.backgroundImageOpts.ColorM.Scale(0.25, 0.25, 0.3, 0.35) // 调暗至 25~35% 亮度
	g.backgroundImageOpts.GeoM.Scale(s, s)                    // 应用缩放
}

// initAudio 初始化音频上下文和播放器（仅首次调用时生效）。
func (g *Game) initAudio() {
	if g.audioCtx == nil {
		g.audioCtx = audio.NewContext(44100)
	}
	if g.audioPl == nil {
		g.audioPl = audio2.NewPlayer(g.audioCtx)
	}
}

// findAudioPath 查找当前谱面对应的音频文件路径。
// 优先使用谱面中声明的 AudioFilename，如果文件不存在则回退到加载结果中的第一个音频。
func (g *Game) findAudioPath() string {
	if g.loadResult == nil || g.beatmap == nil {
		return ""
	}
	// 优先使用谱面中声明的文件名
	if g.beatmap.AudioFilename != "" {
		audioPath := g.loadResult.ExtractPath + "/" + g.beatmap.AudioFilename
		if _, err := os.Stat(audioPath); err == nil {
			return audioPath
		}
	}
	// 回退到第一个发现的音频文件
	return g.loadResult.AudioPath
}

// getScrollSpeed 根据当前速度等级计算实际卷轴速度（像素/秒）。
func (g *Game) getScrollSpeed() float64 {
	return scrollTierMin + float64(g.currentScrollTier)*scrollTierStep
}

// ==================== Ebitengine 游戏循环接口 ====================

// Update 每帧调用一次，用于更新游戏逻辑。
// 包括：输入处理、播放状态更新、音符状态更新。
func (g *Game) Update() error {
	g.handleInput()
	if g.status == StatusPlaying {
		g.updateNotes()
	}
	return nil
}

// handleInput 处理键盘输入：
//
//	Space     播放/暂停切换
//	Esc       停止
//	+ / -     速度 ±0.25x
//	0         重置速度到 1.0x
//	↑ / ↓     跳转 ±5 秒
//	← / →     切换谱面难度
//	[ / ]     卷轴速度等级 ±1
//	F1        调试信息开关
func (g *Game) handleInput() {
	// 播放/暂停
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		if g.status == StatusPlaying {
			g.Pause()
		} else {
			g.Play()
		}
	}
	// 停止
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.Stop()
	}
	// 速度调节
	if inpututil.IsKeyJustPressed(ebiten.KeyMinus) {
		g.SetSpeed(g.speed - 0.25)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEqual) {
		g.SetSpeed(g.speed + 0.25)
	}
	if inpututil.IsKeyJustPressed(ebiten.Key0) {
		g.SetSpeed(1.0)
	}
	// 谱面切换
	if inpututil.IsKeyJustPressed(ebiten.KeyLeft) {
		g.selectBeatmap(g.selectedBeatmapIndex - 1)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyRight) {
		g.selectBeatmap(g.selectedBeatmapIndex + 1)
	}
	// 调试开关
	if inpututil.IsKeyJustPressed(ebiten.KeyF1) {
		g.showDebugInfo = !g.showDebugInfo
	}
	// 跳转
	if inpututil.IsKeyJustPressed(ebiten.KeyUp) {
		g.Seek(g.GetPosition() + 5)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyDown) {
		g.Seek(g.GetPosition() - 5)
	}
	// 卷轴速度等级
	if inpututil.IsKeyJustPressed(ebiten.KeyLeftBracket) {
		g.currentScrollTier--
		if g.currentScrollTier < 0 {
			g.currentScrollTier = 0
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyRightBracket) {
		maxTier := int((scrollTierMax - scrollTierMin) / scrollTierStep)
		g.currentScrollTier++
		if g.currentScrollTier > maxTier {
			g.currentScrollTier = maxTier
		}
	}
}

// updateNotes 更新音符状态：检查哪些音符已超过判定线，标记为 Missed。
func (g *Game) updateNotes() {
	ct := g.GetPosition() * 1000 // 当前时间（毫秒）
	for i := range g.notes {
		n := &g.notes[i]
		if !n.Active || n.Hit || n.Missed {
			continue
		}
		// 如果当前时间超过了音符的 HitTime，标记为错过
		if ct >= float64(n.Obj.HitTime) {
			n.Missed = true
		}
	}
}

// Draw 每帧调用一次，负责所有画面渲染。
// 渲染顺序（从底到顶）：背景 → 轨道 → 判定线 → 音符 → UI → 调试信息
func (g *Game) Draw(screen *ebiten.Image) {
	screen.Fill(clrBg) // 清屏

	// 背景图片（半透明，置于最底层）
	if g.backgroundImage != nil && g.backgroundImageOpts != nil {
		screen.DrawImage(g.backgroundImage, g.backgroundImageOpts)
	}

	g.drawField(screen) // 轨道和判定线
	g.drawNotes(screen) // 音符
	g.drawUI(screen)    // 用户界面

	if g.showDebugInfo {
		g.drawDebug(screen) // 调试信息
	}
}

// drawField 绘制游戏区域：轨道背景和判定线。
func (g *Game) drawField(screen *ebiten.Image) {
	if g.trackImage == nil {
		return
	}
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(playFieldX, playFieldY)
	screen.DrawImage(g.trackImage, op)

	// 判定线（亮线 + 辉光）
	jop := &ebiten.DrawImageOptions{}
	jop.GeoM.Translate(playFieldX, judgeLineY)
	screen.DrawImage(g.judgeLineImage, jop)

	jgop := &ebiten.DrawImageOptions{}
	jgop.GeoM.Translate(playFieldX, judgeLineY-1)
	screen.DrawImage(g.judgeLineGlowImage, jgop)
}

// drawNotes 绘制所有活跃的音符和长按条。
// 位置计算：音符的 Y 坐标 = 判定线 Y - (HitTime - 当前时间) * 卷轴速度 / 1000
// 长按条 body 使用预渲染的 1px tile 通过 GeoM.Scale 拉伸，避免每帧创建 Image。
func (g *Game) drawNotes(screen *ebiten.Image) {
	if g.beatmap == nil || g.noteSprite == nil {
		return
	}

	ct := g.GetPosition() * 1000        // 当前时间（毫秒）
	spd := g.getScrollSpeed() * g.speed // 最终卷轴速度（考虑速度倍率）

	for _, n := range g.notes {
		if !n.Active || n.Hit || n.Missed {
			continue // 跳过已处理或已移除的音符
		}

		// 计算音符到判定线的垂直偏移
		td := float64(n.Obj.HitTime) - ct
		yOff := td * spd / 1000.0
		ny := judgeLineY - int(yOff)

		// 裁剪：不绘制超出判定线或超出轨道顶部的音符
		if ny >= judgeLineY || ny < playFieldY {
			continue
		}

		nx := playFieldX + n.Obj.Column*g.columnWidth + noteGap

		if n.Obj.IsHold {
			// 长按音符：先绘制头部方块
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(float64(nx), float64(ny))
			screen.DrawImage(g.noteSprite, op)

			// 再绘制长按条 body（拉伸的 tile）
			hd := float64(n.Obj.HoldReleaseTime) - float64(n.Obj.HitTime)
			hh := int(hd * spd / 1000.0)
			if hh > 0 && g.holdBodyTile != nil {
				// 使用 1px tile 垂直拉伸，避免每帧 ebiten.NewImage
				bodyOpts := &ebiten.DrawImageOptions{}
				bodyOpts.GeoM.Scale(1.0, float64(hh))
				bodyOpts.GeoM.Translate(float64(nx+4), float64(ny+noteHeight))
				screen.DrawImage(g.holdBodyTile, bodyOpts)
			}
		} else {
			// 普通音符
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(float64(nx), float64(ny))
			screen.DrawImage(g.noteSprite, op)
		}
	}
}

// drawUI 绘制用户界面元素（右侧信息面板）。
// 包括：歌曲标题、难度名、谱面选择器、进度条、时间显示、
// 播放状态、速度、卷轴速度、键盘操作指南。
func (g *Game) drawUI(screen *ebiten.Image) {
	if g.beatmap == nil {
		return
	}

	ux := 500 // UI 面板起始 X 坐标

	// ----- 歌曲信息 -----
	title := fmt.Sprintf("%s - %s", g.beatmap.Artist, g.beatmap.Title)
	versionText := fmt.Sprintf("[%s] %dK", g.beatmap.Version, g.keyCountInBeatmap)

	if g.fontLarge != nil {
		text.Draw(screen, title, g.fontLarge, ux, 70, clrText)
	}
	if g.font != nil {
		text.Draw(screen, versionText, g.font, ux, 95, clrAccent)
	}

	// 多谱面选择器（显示当前索引/总数）
	if len(g.loadedBeatmaps) > 1 && g.fontSmall != nil {
		selectionText := fmt.Sprintf("< %d / %d >", g.selectedBeatmapIndex+1, len(g.loadedBeatmaps))
		text.Draw(screen, selectionText, g.fontSmall, ux, 118, clrTextDim)
	}

	// ----- 进度条 -----
	progressBarX, progressBarY := ux, 140
	if g.progressBarBackground != nil {
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(float64(progressBarX), float64(progressBarY))
		screen.DrawImage(g.progressBarBackground, op)
	}

	currentPosition := g.GetPosition()
	totalDuration := g.GetDuration()
	if totalDuration > 0 && g.progressBarFill != nil {
		progressRatio := currentPosition / totalDuration
		if progressRatio > 0.01 {
			currentWidth := int(float64(260) * progressRatio)
			if currentWidth > 260 {
				currentWidth = 260
			}

			// 使用 SubImage 而非创建新 Image 以减少 GC
			part := g.progressBarFill.SubImage(image.Rect(0, 0, currentWidth, 6)).(*ebiten.Image)
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(float64(progressBarX), float64(progressBarY))
			screen.DrawImage(part, op)
		}
	}

	// 时间显示
	if g.fontSmall != nil {
		timeText := fmt.Sprintf("%s / %s", fmtTime(currentPosition), fmtTime(totalDuration))
		text.Draw(screen, timeText, g.fontSmall, progressBarX, progressBarY+22, clrTextDim)
	}

	// ----- 播放状态 -----
	statusText := "■ Stopped"
	statusClr := clrTextDim
	switch g.status {
	case StatusPlaying:
		statusText = "▶ Playing"
		statusClr = clrAccent
	case StatusPaused:
		statusText = "⏸ Paused"
		statusClr = clrSpeed
	}
	if g.font != nil {
		text.Draw(screen, statusText, g.font, ux, 190, statusClr)
	}

	// ----- 速度 -----
	if g.font != nil {
		text.Draw(screen, fmt.Sprintf("Speed: %.2fx", g.speed), g.font, ux, 215, clrSpeed)
	}

	// ----- 卷轴速度 -----
	scrollVal := g.getScrollSpeed()
	if g.fontSmall != nil {
		text.Draw(screen, fmt.Sprintf("Scroll: %.0f px/s [Tier %d]", scrollVal, g.currentScrollTier), g.fontSmall, ux, 235, clrTextDim)
	}

	// ----- 操作指南 -----
	controlsInfo := []string{
		"Space  Play / Pause",
		"+ / -  Speed",
		"0      Reset Speed",
		"[ / ]  Scroll Speed",
		"↑ / ↓  Seek ±5s",
		"← / →  Difficulty",
		"Esc    Stop",
		"F1     Debug",
	}
	sy := screenHeight - 30 - len(controlsInfo)*18
	for i, c := range controlsInfo {
		if g.fontSmall != nil {
			text.Draw(screen, c, g.fontSmall, ux, sy+i*18, clrTextDim)
		}
	}
}

// drawDebug 绘制调试信息（绿色文字，显示在屏幕左下角）。
// 仅在 F1 开启时调用。
func (g *Game) drawDebug(screen *ebiten.Image) {
	if g.fontSmall == nil {
		return
	}
	debugInfo := []string{
		fmt.Sprintf("FPS: %.1f", ebiten.ActualFPS()),
		fmt.Sprintf("TPS: %.1f", ebiten.ActualTPS()),
		fmt.Sprintf("Notes: %d", len(g.notes)),
		fmt.Sprintf("Pos: %.2fs", g.GetPosition()),
		fmt.Sprintf("Dur: %.2fs", g.GetDuration()),
		fmt.Sprintf("Speed: %.2f", g.speed),
		fmt.Sprintf("Scroll: %.0f (Tier %d)", g.getScrollSpeed(), g.currentScrollTier),
	}
	for i, s := range debugInfo {
		text.Draw(screen, s, g.fontSmall, 10, screenHeight-20-18*(len(debugInfo)-1-i), clrDebug)
	}
}

// Layout 返回窗口的实际绘制尺寸（固定 800x600，不支持缩放）。
func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return screenWidth, screenHeight
}

// ==================== PlaybackController 接口实现 ====================

// Play 开始或恢复播放。如果已在播放状态则无操作。
func (g *Game) Play() error {
	if g.audioPl == nil {
		return fmt.Errorf("no audio")
	}
	if g.status == StatusPlaying {
		return nil // 已在播放，防止重复调用
	}
	if err := g.audioPl.Play(); err != nil {
		return err
	}
	g.status = StatusPlaying
	return nil
}

// Pause 暂停播放。保持当前位置。
func (g *Game) Pause() error {
	if g.audioPl != nil {
		g.audioPl.Pause()
	}
	g.status = StatusPaused
	return nil
}

// Stop 停止播放并重置音符状态（所有音符恢复为 Active）。
func (g *Game) Stop() error {
	if g.audioPl != nil {
		g.audioPl.Stop()
	}
	g.status = StatusStopped
	// 重置所有音符为活跃状态
	for i := range g.notes {
		g.notes[i].Active = true
		g.notes[i].Hit = false
		g.notes[i].Missed = false
	}
	return nil
}

// Seek 跳转到指定位置（秒）。委托给 audio.Player 实现。
func (g *Game) Seek(seconds float64) error {
	if g.audioPl != nil {
		return g.audioPl.Seek(seconds)
	}
	return nil
}

// SetSpeed 设置播放速度倍率（0.25~3.0）。
// 注意：仅视觉卷轴速度受影响，音频音调不变。
func (g *Game) SetSpeed(rate float64) error {
	g.speed = math.Max(0.25, math.Min(3.0, rate))
	if g.audioPl != nil {
		g.audioPl.SetSpeed(g.speed)
	}
	return nil
}

// GetPosition 返回当前播放位置（秒）。
func (g *Game) GetPosition() float64 {
	if g.audioPl != nil {
		return g.audioPl.GetPosition()
	}
	return 0
}

// GetDuration 返回音频总时长（秒）。
func (g *Game) GetDuration() float64 {
	if g.audioPl != nil {
		return g.audioPl.GetDuration()
	}
	return 0
}

// IsPlaying 返回是否正在播放。
func (g *Game) IsPlaying() bool {
	return g.status == StatusPlaying
}

// GetState 返回当前播放状态的完整快照。
func (g *Game) GetState() PlaybackState {
	return PlaybackState{
		Status:   g.status,
		Position: g.GetPosition(),
		Duration: g.GetDuration(),
		Speed:    g.speed,
	}
}

// SetVolume 设置音量（0.0~1.0）。
func (g *Game) SetVolume(vol float64) error {
	g.volume = math.Max(0, math.Min(1, vol))
	if g.audioPl != nil {
		g.audioPl.SetVolume(g.volume)
	}
	return nil
}

// GetVolume 返回当前音量。
func (g *Game) GetVolume() float64 {
	return g.volume
}

// ==================== 工具函数 ====================

// fmtTime 将秒数格式化为 "MM:SS" 格式。
// 负值会被自动截断为 0。
func fmtTime(s float64) string {
	if s < 0 {
		s = 0
	}
	return fmt.Sprintf("%02d:%02d", int(s)/60, int(s)%60)
}

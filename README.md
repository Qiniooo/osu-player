# osu!mania Player

一个基于 Go 语言和 Ebitengine 的简单 osu!mania 模式播放器。

## 功能

- 加载并播放 `.osz` 谱面文件
- 支持多难度切换（← / → 键）
- 播放/暂停（Space 键）
- 速度调节（+ / - 键，0 重置）
- 滚动速度调节（[ / ] 键，13 档）
- 进度条显示
- 调试信息（F1 键）

## 使用方法

```bash
# 直接运行（使用默认谱面）
go run main.go

# 指定谱面文件
go run main.go your_beatmap.osz

# 编译后运行
go build -o osu-player.exe
./osu-player.exe your_beatmap.osz
```

### 快捷键

| 按键 | 功能 |
|------|------|
| Space | 播放 / 暂停 |
| + / - | 调节播放速度 |
| 0 | 重置速度为 1.0x |
| [ / ] | 调节滚动速度（13 档） |
| ↑ / ↓ | 快进 / 快退 5 秒 |
| ← / → | 切换难度 |
| Esc | 停止 |
| F1 | 显示调试信息 |

## 技术栈

- **语言**: Go
- **GUI 框架**: [Ebitengine v2](https://github.com/hajimehoshi/ebiten)（开源，Go 原生 2D 游戏引擎）
- **音频**: Ebitengine 内置音频库（mp3/wav/ogg 解码）
- **字体渲染**: [golang.org/x/image/font](https://pkg.go.dev/golang.org/x/image/font)

## 引用项目

- [Ebitengine](https://github.com/hajimehoshi/ebiten) - 2D 游戏引擎（GUI 和音频）
- [osu! wiki](https://osu.ppy.sh/wiki/en/osu%21_File_Formats) - `.osz` 和 `.osu` 文件格式参考
- [go-osu-parser](https://github.com/omegaes/go-osu-parser) - 谱面解析参考

## 许可证

本项目采用 GPLv3 许可证。

## 致谢

- 本项目由 AI 辅助编程完成
- 感谢 osu! 社区提供的谱面格式文档

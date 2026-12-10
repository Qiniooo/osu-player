# osu!mania Player

一个基于 Go 语言和 Ebitengine 的简单 osu!mania 模式播放器。

## 功能

- 加载并播放 `.osz` 谱面文件
- 拖拽 `.osz` 到窗口直接加载并自动播放（解析失败时旧谱面继续播放）
- Adobe 风格顶部菜单栏：文件 / 编辑 / 视图 / 帮助（播放、流速、难度、调试、快捷键说明、退出）
- 支持多难度切换（← / → 键，或视图菜单）
- 播放/暂停（Space 键）
- 滚动速度调节（[ / ] 键，13 档）
- Seek 前后跳转（↑ / ↓ 键，正负 5 秒）
- 回到开头（Esc 键）
- 进度条显示
- 调试信息（F1 键）

## 环境要求

- Go 1.22 或更高版本
- Linux 构建需要的系统库：X11、GL 与 ALSA 开发包。Debian/Ubuntu 可运行：

```bash
sudo apt-get install libgl1-mesa-dev xorg-dev libasound2-dev
```

## 使用方法

无参数运行时扫描当前目录的 `.osz` 文件（按文件名排序取第一个）；也可传入参数指定谱面文件。无参数且当前目录没有 `.osz` 时以空谱面启动，界面提示拖拽，拖入 `.osz` 文件即可开始播放。

```bash
# 直接运行（扫描当前目录的 .osz，或使用参数指定谱面）
go run main.go

# 指定谱面文件
go run main.go your_beatmap.osz

# 编译后运行
go build -o osu-player .
./osu-player your_beatmap.osz
```

### 快捷键

| 按键 | 功能 |
|------|------|
| Space | 播放 / 暂停 |
| [ / ] | 调节流速（滚动速度，13 档） |
| ↑ / ↓ | Seek 正负 5 秒 |
| ← / → | 切换难度 |
| Esc | 回到开头（菜单/说明面板打开时先关闭它们） |
| F1 | 显示调试信息 |
| 拖拽 .osz | 将 `.osz` 文件拖到窗口加载并自动播放 |
| 顶部菜单栏 | 文件 / 编辑 / 视图 / 帮助，含播放、流速、难度、调试、退出等 |

## 技术栈

- **语言**: Go 1.22 或更高
- **GUI 框架**: [Ebitengine v2](https://github.com/hajimehoshi/ebiten)（开源，Go 原生 2D 游戏引擎）
- **音频**: Ebitengine 内置音频库（mp3/wav/ogg 解码）
- **字体渲染**: [golang.org/x/image/font](https://pkg.go.dev/golang.org/x/image/font)

## 引用项目

- [Ebitengine](https://github.com/hajimehoshi/ebiten) - 2D 游戏引擎（GUI 和音频）
- [osu! wiki](https://osu.ppy.sh/wiki/en/osu%21_File_Formats) - `.osz` 和 `.osu` 文件格式参考
- [go-osu-parser](https://github.com/omegaes/go-osu-parser) - 谱面解析参考

## 许可证

本项目采用 GPLv3 许可证，见 `LICENSE`。

## 致谢

- 本项目由 AI 辅助编程完成
- 感谢 osu! 社区提供的谱面格式文档

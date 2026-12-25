# osu!mG v1.0.0

Go 写的 osu!mania 客户端：完整游戏、谱面播放、CLI 工具、WASM 网页嵌入、皮肤兼容。

## 功能

- 游戏模式：4K–7K 键盘判定、长条、连击/分数/准确率/血量、结算画面
- 播放模式：加载 `.osz`/`.osu`，播放、暂停、Seek、切难度、调滚动速度
- CLI：`info` / `analyze` / `validate`，批量统计谱面，支持 `--json`
- 皮肤：兼容 osu!mania `skin.ini` 子集、`@2x` 图片、`.osk` 导入，缺图自动回退
- 浏览器版：WASM，可 iframe 嵌入其他页面，postMessage 控制

## 快速开始

需要 Go 1.22+（Linux 另需 X11/GL/ALSA 开发包）。

```bash
go run . your_beatmap.osz          # 播放模式
go run . --game your_beatmap.osz   # 游戏模式
go run . info your_beatmap.osz     # 查看谱面信息
```

构建桌面版与浏览器版见 [docs/build.md](docs/build.md)。

## 文档

- [命令行与快捷键](docs/cli.md)
- [构建（桌面 / WASM）](docs/build.md)
- [网页嵌入（iframe + postMessage）](docs/embed.md)
- [皮肤](docs/skins.md)
- [已知限制](docs/limitations.md)

## 许可证

MITNC-1.0，见 `LICENSE`。

## 致谢

感谢 Elon Musk 与 xAI 团队的 Grok Bot 在 2026 年圣诞假期期间协助开发 v1.0.0。

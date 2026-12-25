# 命令行与快捷键

```text
osu-player [file.osz]                 播放模式；不传参数时用当前目录第一个 .osz
osu-player --game [file.osz]          游戏模式
osu-player --config <settings.json>   指定设置文件
osu-player info <file.osu|file.osz> [--json]
osu-player analyze <file|dir> [more...] [--json] [--jobs N]
osu-player validate <file|dir> [more...] [--json]
```

- `info`：元数据、键数、BPM、时长、物件数、长条比例、NPS。
- `analyze`：同上统计；传目录时并发解析并输出汇总表。
- `validate`：检查谱面错误和警告，有错误时退出码为 1。

## 快捷键

播放模式：Space 播放/暂停，`[` `]` 滚动速度，↑/↓ Seek 5 秒，←/→ 切难度，Esc 回开头，Tab 切游戏模式，F1 调试信息。

游戏模式：绑定键击打（4K 默认 D F J K），Enter 开始/重试，Esc/P 暂停，`` ` `` 重开，↑/↓ Seek（重置分数），`[` `]` 滚动速度，S 设置，Tab 切回播放模式。音乐速度固定 1.00x。

设置（按键绑定 4K–7K、音频偏移、滚动速度、皮肤、音符形状）保存在 `settings.json`。窗口可缩放，画面等比缩放留黑边。

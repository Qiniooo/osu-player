# 皮肤

从 `skins/` 读取 osu!mania 皮肤，缺图回退内置默认皮肤（深蓝底 + 粉/青）。查找顺序：环境变量 `OSU_PLAYER_SKINS`、当前目录 `skins/`、可执行文件旁 `skins/`。`.osk` 放进 `skins/` 会自动解压导入。

```
skins/
  my-skin/skin.ini + 图片
  another-skin.osk
```

游戏模式设置界面（S）可切换皮肤与音符形状，立即生效并保存。无皮肤图片时内置四种程序化形状：bar / circle / ellipse / arrow。

判定锚点为音符中心：中心落在判定线上为正时；长条头中心为按下时机、尾中心为松开时机。音符在判定线处裁剪。

## 支持的 skin.ini 字段

- `[General]`：`Name`
- `[Mania]`（按 `Keys` 匹配，省略视为 4）：`Colour0–17`、`ColourLight0–17`、`ColourJudgementLine`、`NoteImage0–17`、`NoteImageNH/NL/NT`（长条头/身/尾）、`KeyImageN/ND`、`Hit0/50/100/200/300/300g`、`SplitStages`（仅读取）
- `[Fonts]`：`ComboPrefix`；扩展字段 `FontSans`、`FontMono`（皮肤目录内 .ttf/.otf）

未写图片字段时按 osu! 默认文件名查找（`mania-note*`、`mania-key*`、`mania-hit*`）。图片支持 png/jpg，优先 `@2x`；音符按列宽等比缩放不拉伸；长条身体平铺、头尾不变形；图片路径不能跳出皮肤目录，`.osk` 跳过绝对/`..` 路径条目。

布局、舞台图、动画帧、方向等其余社区字段暂不支持（忽略并记日志警告），动画只用 `-0` 帧；判定图与连击数字只从 4K 段读取。尚未用真实社区皮肤测试。

调试环境变量：`OSU_PLAYER_SKIN`、`OSU_PLAYER_NOTE_SHAPE`、`OSU_PLAYER_DEBUG_SEEK`、`OSU_PLAYER_HIDE_PAUSE_OVERLAY`（默认关闭）。

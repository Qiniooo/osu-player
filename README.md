# osu!mania Player v1.0.0

基于 Go 和 Ebitengine 的 osu!mania 游戏与播放器。v1.0.0 从单纯的谱面播放器升级为完整游戏：键盘判定、结算、皮肤、命令行工具和可嵌入网页的 WASM 版本。同一份代码可以编译成桌面程序（Windows、macOS、Linux）和浏览器 WASM 版本，浏览器版本可以通过 iframe 嵌入其他页面。

## 功能

- 播放模式：加载 `.osz`（或单个 `.osu`），播放、暂停、Seek、切换难度、调节滚动速度。
- 命令行工具：`info`、`analyze`、`validate`，支持 `--json` 输出。
- 游戏模式（`--game`）：键盘判定、Perfect/Great/Good/OK/Meh/Miss、连击、分数、准确率、血量、长条判定、暂停、难度选择、结算画面。
- 设置界面：按键绑定（4K–7K）、音频偏移、滚动速度、皮肤、音符形状，保存到 `settings.json`。
- 皮肤：从 `skins/` 目录读取 osu!mania 皮肤（`skin.ini` 的 `[Mania]` 段、`@2x` 图片、`.osk` 导入），缺图时回退到内置默认皮肤。
- 判定锚点是音符中心：音符中心落在判定线上为正时，长条头中心是按下时机，尾中心是松开时机。音符在判定线处裁剪，判定线下方不画音符。
- 窗口可以调整大小，画面按比例缩放，比例不同时留黑边。
- 浏览器版本：拖放 `.osz`、页面控件、iframe + postMessage 接口、加载进度条、压缩版 WASM。

## 环境要求

- Go 1.22 或更高版本。
- Linux 构建需要 X11、GL 与 ALSA 开发包。Debian/Ubuntu：

```bash
sudo apt-get install libgl1-mesa-dev xorg-dev libasound2-dev
```

## 命令行用法

```text
osu-player [file.osz]                 播放谱面（播放模式）；不传参数时使用当前目录按文件名排序的第一个 .osz
osu-player --game [file.osz]          直接进入游戏模式
osu-player --config <settings.json>   指定设置文件
osu-player info <file.osu|file.osz> [--json]
osu-player analyze <file|dir> [more...] [--json] [--jobs N]
osu-player validate <file|dir> [more...] [--json]
```

- `info`：显示元数据、键数、BPM、时长、物件数、长条比例、NPS。
- `analyze`：同样的统计；传入目录时并发解析并输出汇总表。
- `validate`：检查谱面错误和警告，有错误时退出码为 1。

从源码运行：

```bash
go run . your_beatmap.osz
go run . --game your_beatmap.osz
go run . info your_beatmap.osz --json
```

### 播放模式快捷键

| 按键 | 功能 |
|------|------|
| Space | 播放 / 暂停 |
| [ / ] | 调节滚动速度 |
| ↑ / ↓ | 向前 / 向后 Seek 5 秒 |
| ← / → | 切换难度 |
| Esc | 回到开头 |
| F1 | 显示调试信息 |
| Tab | 切换到游戏模式 |

### 游戏模式快捷键

| 按键 | 功能 |
|------|------|
| 绑定键（4K 默认 D F J K） | 击打音符 |
| Enter | 在难度选择界面开始；结算界面重试 |
| Esc / P | 暂停 / 继续 |
| ` | 重新开始 |
| ↑ / ↓ | Seek 5 秒（会重置分数、连击、准确率和血量） |
| [ / ] | 调节滚动速度 |
| S | 打开设置（难度选择或暂停时） |
| Tab | 切换回播放模式 |

游戏模式的音乐速度固定为 1.00x，滚动速度只改变音符下落速度。

## 窗口大小

桌面窗口默认 800x600，可以拖动边框调整大小，最小 320x240。程序内部始终以 800x600 的逻辑分辨率绘制，Ebitengine 再把它等比缩放到窗口大小；窗口比例不是 4:3 时，两侧或上下会出现黑边，画面不会被拉伸变形。浏览器版本中画布跟随所在页面或 iframe 的大小，缩放方式相同。

## 构建桌面版本

```bash
# Linux（在 Linux 上本机编译）
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -trimpath -o osu-player-linux-amd64 .

# Windows amd64（Ebitengine 在 Windows 上不需要 C 编译器，可从 Linux 交叉编译）
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -o osu-player-windows-amd64.exe .

# macOS：本次交付没有在这里构建 macOS 版本。Ebitengine 在 macOS 上依赖 GLFW 的 C 代码，
# 从 Linux 交叉编译需要 macOS 工具链和 SDK。macOS 版本应之后在 macOS 上构建，例如 GitHub Actions 的 macOS runner：
CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 go build -trimpath -o osu-player-darwin-arm64 .
CGO_ENABLED=1 GOOS=darwin GOARCH=amd64 go build -trimpath -o osu-player-darwin-amd64 .
```

## 构建浏览器（WASM）版本

```bash
sh scripts/build-wasm.sh
```

脚本会执行：

```bash
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o web/osu-player.wasm .
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" web/wasm_exec.js
# 写出 web/wasm-size.js（记录解压后的字节数，供进度条计算百分比）
gzip -9 -n -c web/osu-player.wasm > web/osu-player.wasm.gz
brotli -q 11 -f -c web/osu-player.wasm > web/osu-player.wasm.br   # 需要安装 brotli
```

然后通过 HTTP 提供 `web/` 目录（不能直接用 file:// 打开）：

```bash
cd web && python3 -m http.server 8765
# 打开 http://localhost:8765/index.html
```

### 压缩与服务器配置

`web/osu-player.wasm.gz` 和 `web/osu-player.wasm.br` 是预压缩文件。**Web 服务器必须开启 gzip 或 brotli**，并对 `osu-player.wasm` 请求返回对应的 `Content-Encoding: gzip` 或 `Content-Encoding: br`，浏览器才会下载压缩后的数据并自动解压。如果服务器不压缩，浏览器下载的是完整大小的 `osu-player.wasm`。

如果服务器不能设置 `Content-Encoding`，可以打开 `player.html?wasm=gz`：页面会直接下载 `osu-player.wasm.gz`，并用浏览器的 `DecompressionStream` 在页面内解压。页面内解压不支持 brotli（Chrome 的 `DecompressionStream` 不支持 `"brotli"`），所以 brotli 只能依靠服务器的 `Content-Encoding: br`。

服务器示例（nginx）：

```nginx
gzip on;
gzip_types application/wasm;
# 或者使用预压缩文件：
gzip_static on;
brotli_static on;   # 需要 ngx_brotli 模块
```

### 加载进度条

`player.html` 在 WASM 下载和启动期间显示进度条和百分比，启动完成后移除。服务器用 `Content-Encoding` 压缩时，浏览器交给页面的是解压后的数据流，所以百分比按解压后的字节数除以 `wasm-size.js` 中记录的大小计算。

## 嵌入到其他页面（iframe + postMessage）

`web/` 目录下的 `player.html`、`memfs.js`、`wasm_exec.js`、`wasm-size.js` 和 `osu-player.wasm`（以及可选的 `.gz`/`.br`）需要放在一起。`web/embed-demo.html` 是一个嵌入示例。

```html
<iframe id="osu" src="https://player-host.example/osu-player/player.html?allow_origin=https://your-site.example"
        width="800" height="600" allow="autoplay"></iframe>
<script>
  const frame = document.getElementById("osu");
  // 必须写明播放器页面的 origin，不要用 "*"。
  const playerOrigin = new URL(frame.src).origin;

  async function loadOsz(file) {
    const buf = await file.arrayBuffer();
    frame.contentWindow.postMessage({ type: "load", name: file.name, data: buf }, playerOrigin, [buf]);
  }
  function send(msg) { frame.contentWindow.postMessage(msg, playerOrigin); }

  // send({ type: "play" });
  // send({ type: "pause" });
  // send({ type: "seek", time: 3.0 });   // 秒

  window.addEventListener("message", (e) => {
    // 检查发送方 origin 和发送方窗口。
    if (e.origin !== playerOrigin || e.source !== frame.contentWindow) return;
    if (!e.data || e.data.source !== "osu-player") return;
    console.log("osu-player reply", e.data);
  });
</script>
```

发送给 iframe 的消息：

- `{type:"load", name:"song.osz", data:ArrayBuffer|Uint8Array|Blob|base64 字符串, mode?:"playback"|"game"}`
- `{type:"play"}`、`{type:"pause"}`
- `{type:"seek", time:<秒>}`（也接受 `position`）
- `{type:"speed", value:<px/s>}`、`{type:"mode", mode:"playback"|"game"}`、`{type:"difficulty", index:<n>}`、`{type:"state"}`

回复格式：`{source:"osu-player", type:"result", command, ok, error?, ...状态字段}`。

### origin 检查

播放器页面只接受来自以下 origin 的消息：

1. 播放器页面自身的 origin；
2. 嵌入页面的 origin（浏览器通过 `document.referrer` 提供时）；
3. 播放器 URL 查询参数 `?allow_origin=` 中列出的 origin（多个用逗号分隔）。`*` 会被忽略。

其他 origin 发来的消息会被忽略。回复和事件发送给对方的具体 origin，从不使用 `*`。跨域嵌入时，如果浏览器没有提供 referrer，就需要在 URL 中加上 `allow_origin`。跨域嵌入本身尚未实际测试，目前只在同域页面上验证过来源检查。

浏览器会限制自动播放：没有用户点击或按键之前，音频处于锁定状态，页面显示「点击开始」。

## 皮肤（Skins）

渲染层只通过 `skin.Skin` 接口读取视觉定义：音符图、长条头/身/尾、按键两态、轨道颜色、判定图、连击数字、背景压暗程度、字体、颜色和尺寸。内置默认皮肤是深蓝底 + 粉/青配色，也是所有缺图情况的兜底。

### 目录结构

```
skins/
  my-skin/
    skin.ini
    mania-note1.png
    mania-note1@2x.png
    ...
  another-skin.osk      # 启动或打开设置时自动解压到 skins/another-skin/
```

皮肤目录按以下顺序查找：环境变量 `OSU_PLAYER_SKINS`，当前目录的 `skins/`，可执行文件旁边的 `skins/`。

在游戏模式的设置界面（难度选择或暂停时按 S）用 Left/Right 切换 Skin 和 Note shape，立即生效，不需要重启。选择会保存到 settings.json（`skin`、`note_shape`）。

调试用环境变量：`OSU_PLAYER_SKIN=<目录名>`、`OSU_PLAYER_NOTE_SHAPE=bar|circle|ellipse|arrow`。

调试开关（默认关闭，正常使用时不需要设置）：`OSU_PLAYER_DEBUG_SEEK=<秒>`（谱面开始后跳到该时间并暂停）、`OSU_PLAYER_HIDE_PAUSE_OVERLAY=1`（暂停时不画暂停面板）。

没有皮肤图片时，内置皮肤提供四种程序化形状：bar（圆角条）、circle、ellipse、arrow。皮肤缺某张图时，该部件回退到当前选择的程序化形状。

### 判定锚点

音符的判定锚点是音符中心：音符中心落在判定线上时为正时。长条相同：头的中心是按下时机，尾的中心是松开时机，身体画在头中心和尾中心之间。音符图层在判定线处裁剪，判定线以下不画音符。播放模式中音符中心越过判定线后淡出并移除；游戏模式中音符被判定或漏掉后立即移除。

### 支持的 skin.ini 字段

`[General]`
- `Name`：显示名（仅用于日志/显示）。

`[Mania]`（每个键数一个段，按 `Keys` 匹配；省略 `Keys` 时视为 4）
- `Keys`
- `Colour0` … `Colour17`：轨道背景色，`r,g,b` 或 `r,g,b,a`
- `ColourLight0` … `ColourLight17`：按键时的轨道光效颜色
- `ColourJudgementLine`：判定线颜色
- `NoteImage0` … `NoteImage17`：每列音符图
- `NoteImageNH`：长条头；`NoteImageNL`：长条身；`NoteImageNT`：长条尾
- `KeyImageN` / `KeyImageND`：按键未按下 / 按下
- `Hit0`、`Hit50`、`Hit100`、`Hit200`、`Hit300`、`Hit300g`：判定图（Miss、Meh、OK、Good、Great、Perfect）
- `SplitStages`：读取但不改变布局

未写 `NoteImage`/`KeyImage`/`Hit*` 时，会按 osu! 默认文件名查找（`mania-note1/2/S` 及其 H/L/T、`mania-key1/2/S`、`mania-hit*`）。找不到就用内置默认。

`[Fonts]`
- `ComboPrefix`：连击数字图前缀，加载 `<prefix>-0` … `<prefix>-9`，默认 `combo`
- `FontSans`、`FontMono`：本程序扩展字段，指向皮肤目录内的 .ttf/.otf

图片规则：
- 支持 `.png`、`.jpg`；透明 PNG 原样绘制。
- 优先加载 `@2x` 高清图。
- 音符按列宽等比缩放，保持宽高比，不旋转、不拉伸；锚点为图片中心，对齐判定线。
- 长条身体：皮肤图片纵向平铺；内置程序化身体纵向拉伸。头尾不变形。
- 图片路径不能跳出皮肤目录。
- `.osk` 导入会跳过绝对路径、盘符路径和包含 `..` 的条目。

### 不支持的社区 skin.ini 字段

以下字段会被忽略（记录在日志警告里），不代表完整兼容 osu!mania 皮肤：

- 布局：`ColumnStart`、`ColumnRight`、`ColumnSpacing`、`ColumnWidth`、`ColumnLineWidth`、`BarlineHeight`、`HitPosition`、`LightPosition`、`ComboPosition`、`ScorePosition`、`JudgementLine`
- 长条样式：`NoteBodyStyle`、`WidthForNoteHeightScale`、`NoteFlipWhenUpsideDown`、`NoteFlipWhenUpsideDownH/L/T`
- 方向与层级：`UpsideDown`、`KeysUnderNotes`、`SpecialStyle`
- 舞台图：`StageLeft`、`StageRight`、`StageBottom`、`StageHint`、`StageLight`、`LightingN`、`LightingL`、`LightingNWidth`、`LightingLWidth`、`LightFramePerSecond`、`WarningArrow`
- 颜色：`ColourBarline`、`ColourHold`、`ColourBreak`、`ColourKeyWarning`、`ColourColumnLine`
- 动画：音符、长条、判定的逐帧动画只使用 `-0` 帧（若存在），不做动画
- 其他段：`[General]` 中除 `Name` 外的字段、`[Colours]`、`[Fonts]` 中除 `ComboPrefix`/`FontSans`/`FontMono` 外的字段
- 判定图和连击数字图只从 4K 段（或第一个 `[Mania]` 段）读取
- 背景压暗程度没有对应的 skin.ini 字段，始终使用内置值

尚未用真实社区皮肤测试。

## 已知限制

- macOS 桌面版本没有在本次交付的 Linux 环境中构建，也没有运行过。Windows 版本已交叉编译出来，但没有在 Windows 上运行过。
- 阶段二的独立音频位置测试（在游戏循环之外）位置没有前进，已跳过；游戏内的状态日志显示了位置前进、暂停冻结和 Seek。
- 真实音频延迟和判定手感没有测试。
- 5K/6K/7K 的按键游玩没有用按键注入测试。
- 游戏模式中 Seek 会重置分数、连击、准确率和血量。
- 血量降到 0 会标记为失败，但仍会继续到结算画面。
- 游戏模式音乐速度固定为 1.00x。
- 没有用真实社区皮肤测试；动画帧只使用 `-0`；部分 skin.ini 字段不支持（见上文）。
- 跨域 iframe 嵌入没有测试。
- 判定锚点只在默认条形皮肤上测量过，偏差约 0.5 px，精度 ±1 px。
- 浏览器自动播放限制：没有用户操作前音频锁定，播放位置停在 0。
- 内置字体没有中文字形；浏览器中的「点击开始」由页面 HTML 绘制。
- 浏览器中的播放位置使用墙上时钟，不反映音频设备延迟。
- 详见交付报告中的未验证项。

## 技术栈

- Go 1.22+
- [Ebitengine v2](https://github.com/hajimehoshi/ebiten)（GUI 和音频）
- [golang.org/x/image/font](https://pkg.go.dev/golang.org/x/image/font)

## 许可证

本项目采用 MIT + NO CLAUDE 许可证（MITNC-1.0），见 `LICENSE`。

## 致谢

感谢 Elon Musk 与 xAI 团队的 Grok Bot 在 2026 年圣诞假期期间协助开发 v1.0.0 的游戏模式、CLI、WASM 嵌入与皮肤架构。

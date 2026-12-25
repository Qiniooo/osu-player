# 构建

需要 Go 1.22+。Linux 构建另需 X11、GL 与 ALSA 开发包：

```bash
sudo apt-get install libgl1-mesa-dev xorg-dev libasound2-dev
```

## 桌面版

```bash
# Linux
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -trimpath -o osu-player-linux-amd64 .
# Windows（可从 Linux 交叉编译）
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -o osu-player-windows-amd64.exe .
# macOS（需在 macOS 上构建，Ebitengine 依赖 GLFW C 代码）
CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 go build -trimpath -o osu-player-darwin-arm64 .
```

## 浏览器版（WASM）

```bash
sh scripts/build-wasm.sh
cd web && python3 -m http.server 8765
# 打开 http://localhost:8765/index.html（须经 HTTP，不能用 file://）
```

脚本生成 `web/osu-player.wasm` 及预压缩的 `.gz`/`.br`。服务器应开启 gzip/brotli 并返回对应 `Content-Encoding`，否则浏览器下载完整大小；无法设置时可用 `player.html?wasm=gz` 在页面内解压（仅 gzip）。加载期间页面显示进度条。

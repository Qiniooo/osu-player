# 网页嵌入（iframe + postMessage）

将 `web/` 下的 `player.html`、`memfs.js`、`wasm_exec.js`、`wasm-size.js`、`osu-player.wasm`（及可选 `.gz`/`.br`）放在一起部署。`web/embed-demo.html` 是示例。

```html
<iframe id="osu" src="https://player-host.example/osu-player/player.html?allow_origin=https://your-site.example"
        width="800" height="600" allow="autoplay"></iframe>
<script>
  const frame = document.getElementById("osu");
  const playerOrigin = new URL(frame.src).origin; // 不要用 "*"

  async function loadOsz(file) {
    const buf = await file.arrayBuffer();
    frame.contentWindow.postMessage({ type: "load", name: file.name, data: buf }, playerOrigin, [buf]);
  }
  function send(msg) { frame.contentWindow.postMessage(msg, playerOrigin); }
  // send({ type: "play" });  send({ type: "pause" });  send({ type: "seek", time: 3.0 });

  window.addEventListener("message", (e) => {
    if (e.origin !== playerOrigin || e.source !== frame.contentWindow) return;
    if (!e.data || e.data.source !== "osu-player") return;
    console.log("osu-player reply", e.data);
  });
</script>
```

消息：`load`（name + data，data 可为 ArrayBuffer/Uint8Array/Blob/base64，可带 `mode`）、`play`、`pause`、`seek`（time 秒）、`speed`（value px/s）、`mode`、`difficulty`（index）、`state`。回复格式 `{source:"osu-player", type:"result", command, ok, error?, ...}`。

播放器只接受自身 origin、referrer origin、`?allow_origin=` 列出的 origin（逗号分隔，`*` 被忽略）；回复从不使用 `*`。无用户操作前音频锁定，页面显示「点击开始」。

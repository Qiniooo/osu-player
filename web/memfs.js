// Minimal in-memory filesystem for Go's js/wasm runtime in the browser.
// wasm_exec.js only provides a stub "fs" whose file operations return
// ENOSYS, so writing the dropped .osz and extracting it would fail with
// "not implemented on js". This implements the Node-style callback API
// that the Go runtime calls. Files live only in memory for the lifetime
// of the page.
(function () {
  if (globalThis.fs && globalThis.fs.__osuMemfs) return;
  const ENOENT = () => { const e = new Error("ENOENT: no such file or directory"); e.code = "ENOENT"; return e; };
  const EEXIST = () => { const e = new Error("EEXIST: file already exists"); e.code = "EEXIST"; return e; };
  const ENOTDIR = () => { const e = new Error("ENOTDIR: not a directory"); e.code = "ENOTDIR"; return e; };
  const EISDIR = () => { const e = new Error("EISDIR: illegal operation on a directory"); e.code = "EISDIR"; return e; };
  const ENOTEMPTY = () => { const e = new Error("ENOTEMPTY: directory not empty"); e.code = "ENOTEMPTY"; return e; };

  // Linux/Node flag values; Go maps its open flags through fs.constants.
  const C = { O_RDONLY: 0, O_WRONLY: 1, O_RDWR: 2, O_CREAT: 64, O_EXCL: 128, O_TRUNC: 512, O_APPEND: 1024, O_DIRECTORY: 65536 };

  const nodes = new Map(); // normalized path -> {dir:bool, data:Uint8Array, mtime:number}
  let ino = 1;
  function norm(p) {
    p = String(p);
    const abs = p.startsWith("/");
    const out = [];
    for (const part of p.split("/")) {
      if (part === "" || part === ".") continue;
      if (part === "..") { out.pop(); continue; }
      out.push(part);
    }
    return "/" + out.join("/");
  }
  function mknode(dir, data) { return { dir, data: data || new Uint8Array(0), mtime: Date.now(), ino: ino++ }; }
  nodes.set("/", mknode(true));
  function parent(p) { const i = p.lastIndexOf("/"); return i <= 0 ? "/" : p.slice(0, i); }

  const fds = new Map();
  let nextFd = 10;
  function statObj(n) {
    const mode = n.dir ? (0o040000 | 0o755) : (0o100000 | 0o644);
    return {
      dev: 1, ino: n.ino, mode, nlink: 1, uid: 0, gid: 0, rdev: 0,
      size: n.dir ? 0 : n.data.length, blksize: 4096, blocks: Math.ceil((n.dir ? 0 : n.data.length) / 512),
      atimeMs: n.mtime, mtimeMs: n.mtime, ctimeMs: n.mtime, birthtimeMs: n.mtime,
      isDirectory() { return n.dir; },
      isFile() { return !n.dir; },
      isSymbolicLink() { return false; },
    };
  }
  const async = (cb, err, val) => { Promise.resolve().then(() => cb(err, val)); };

  const fs = {
    __osuMemfs: true,
    constants: C,
    open(path, flags, mode, cb) {
      if (typeof flags === "string") {
        // string flags are not used by Go, but handle the common ones
        flags = flags.includes("w") ? (C.O_WRONLY | C.O_CREAT | C.O_TRUNC) : 0;
      }
      flags = flags | 0;
      const p = norm(path);
      let n = nodes.get(p);
      const access = flags & 3;
      if (!n) {
        if (!(flags & C.O_CREAT)) return async(cb, ENOENT());
        const par = nodes.get(parent(p));
        if (!par || !par.dir) return async(cb, ENOENT());
        n = mknode(false);
        nodes.set(p, n);
      } else {
        if ((flags & C.O_CREAT) && (flags & C.O_EXCL)) return async(cb, EEXIST());
        if (n.dir && access !== 0) return async(cb, EISDIR());
        if ((flags & C.O_DIRECTORY) && !n.dir) return async(cb, ENOTDIR());
        if ((flags & C.O_TRUNC) && !n.dir) n.data = new Uint8Array(0);
      }
      const fd = nextFd++;
      fds.set(fd, { node: n, path: p, pos: (flags & C.O_APPEND) ? n.data.length : 0, append: !!(flags & C.O_APPEND) });
      async(cb, null, fd);
    },
    close(fd, cb) { fds.delete(fd); async(cb, null); },
    read(fd, buffer, offset, length, position, cb) {
      const f = fds.get(fd);
      if (!f) return async(cb, new Error("EBADF"));
      const pos = (position === null || position === undefined) ? f.pos : Number(position);
      const data = f.node.data;
      if (pos >= data.length) return async(cb, null, 0);
      const n = Math.min(length, data.length - pos);
      const src = data.subarray(pos, pos + n);
      if (buffer instanceof Uint8Array) buffer.set(src, offset);
      else new Uint8Array(buffer.buffer, buffer.byteOffset, buffer.byteLength).set(src, offset);
      if (position === null || position === undefined) f.pos = pos + n;
      async(cb, null, n);
    },
    write(fd, buffer, offset, length, position, cb) {
      if (fd === 1 || fd === 2) {
        // keep console output working
        return globalThis.__osuOrigWrite ? globalThis.__osuOrigWrite(fd, buffer, offset, length, position, cb) : async(cb, null, length);
      }
      const f = fds.get(fd);
      if (!f) return async(cb, new Error("EBADF"));
      let pos = (position === null || position === undefined) ? f.pos : Number(position);
      if (f.append) pos = f.node.data.length;
      const src = new Uint8Array(buffer.buffer, buffer.byteOffset + offset, length);
      const end = pos + length;
      if (end > f.node.data.length) {
        const grown = new Uint8Array(end);
        grown.set(f.node.data);
        f.node.data = grown;
      }
      f.node.data.set(src, pos);
      f.node.mtime = Date.now();
      if (position === null || position === undefined) f.pos = end;
      async(cb, null, length);
    },
    fstat(fd, cb) {
      const f = fds.get(fd);
      if (!f) return async(cb, new Error("EBADF"));
      async(cb, null, statObj(f.node));
    },
    stat(path, cb) { const n = nodes.get(norm(path)); if (!n) return async(cb, ENOENT()); async(cb, null, statObj(n)); },
    lstat(path, cb) { fs.stat(path, cb); },
    mkdir(path, perm, cb) {
      const p = norm(path);
      if (nodes.has(p)) return async(cb, EEXIST());
      const par = nodes.get(parent(p));
      if (!par || !par.dir) return async(cb, ENOENT());
      nodes.set(p, mknode(true));
      async(cb, null);
    },
    readdir(path, cb) {
      const p = norm(path);
      const n = nodes.get(p);
      if (!n) return async(cb, ENOENT());
      if (!n.dir) return async(cb, ENOTDIR());
      const prefix = p === "/" ? "/" : p + "/";
      const out = [];
      for (const k of nodes.keys()) {
        if (k !== p && k.startsWith(prefix) && !k.slice(prefix.length).includes("/")) out.push(k.slice(prefix.length));
      }
      async(cb, null, out);
    },
    unlink(path, cb) {
      const p = norm(path);
      const n = nodes.get(p);
      if (!n) return async(cb, ENOENT());
      if (n.dir) return async(cb, EISDIR());
      nodes.delete(p);
      async(cb, null);
    },
    rmdir(path, cb) {
      const p = norm(path);
      const n = nodes.get(p);
      if (!n) return async(cb, ENOENT());
      const prefix = p + "/";
      for (const k of nodes.keys()) if (k.startsWith(prefix)) return async(cb, ENOTEMPTY());
      nodes.delete(p);
      async(cb, null);
    },
    rename(from, to, cb) {
      const a = norm(from), b = norm(to);
      const n = nodes.get(a);
      if (!n) return async(cb, ENOENT());
      const moves = [];
      for (const [k, v] of nodes) if (k === a || k.startsWith(a + "/")) moves.push([k, v]);
      for (const [k] of moves) nodes.delete(k);
      for (const [k, v] of moves) nodes.set(b + k.slice(a.length), v);
      async(cb, null);
    },
    truncate(path, len, cb) {
      const n = nodes.get(norm(path));
      if (!n) return async(cb, ENOENT());
      const d = new Uint8Array(len || 0);
      d.set(n.data.subarray(0, len || 0));
      n.data = d;
      async(cb, null);
    },
    ftruncate(fd, len, cb) {
      const f = fds.get(fd);
      if (!f) return async(cb, new Error("EBADF"));
      const d = new Uint8Array(len || 0);
      d.set(f.node.data.subarray(0, len || 0));
      f.node.data = d;
      async(cb, null);
    },
    fsync(fd, cb) { async(cb, null); },
    chmod(path, mode, cb) { async(cb, null); },
    fchmod(fd, mode, cb) { async(cb, null); },
    chown() {}, lchown() {}, fchown() {},
    readlink(path, cb) { async(cb, ENOENT()); },
    symlink(a, b, cb) { const e = new Error("ENOSYS"); e.code = "ENOSYS"; async(cb, e); },
    link(a, b, cb) { const e = new Error("ENOSYS"); e.code = "ENOSYS"; async(cb, e); },
    utimes(path, a, m, cb) { async(cb, null); },
    writeSync(fd, buf) {
      if (globalThis.__osuOrigWriteSync) return globalThis.__osuOrigWriteSync(fd, buf);
      return buf.length;
    },
  };
  // wasm_exec.js installs its stub only if globalThis.fs is missing, so
  // defining it first keeps this implementation. Console writes from the
  // stub are reproduced here.
  const decoder = new TextDecoder();
  let out = "";
  globalThis.__osuOrigWriteSync = (fd, buf) => {
    out += decoder.decode(buf);
    const nl = out.lastIndexOf("\n");
    if (nl !== -1) { console.log(out.substring(0, nl)); out = out.substring(nl + 1); }
    return buf.length;
  };
  globalThis.__osuOrigWrite = (fd, buf, offset, length, position, cb) => {
    const n = fs.writeSync(fd, buf.subarray(offset, offset + length));
    async(cb, null, n);
  };
  globalThis.fs = fs;

  const cwdState = { dir: "/" };
  globalThis.process = Object.assign(globalThis.process || {}, {
    getuid() { return -1; }, getgid() { return -1; }, geteuid() { return -1; }, getegid() { return -1; },
    getgroups() { return []; }, pid: -1, ppid: -1,
    cwd() { return cwdState.dir; },
    chdir(p) { const n = nodes.get(norm(p)); if (!n || !n.dir) throw ENOENT(); cwdState.dir = norm(p); },
  });
})();

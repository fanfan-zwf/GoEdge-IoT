// ---------------------------------------------------------------------------
// 把 ezuikit-js 自带的播放器静态资源（约 14MB）复制到 public/ezuikit_static。
//
// 背景：萤石官方 CDN（openstatic.ys7.com/ezuikit）已 404，且官方明确禁止外链，
// 播放器解码 wasm / 皮肤 / 音频等资源必须从本地加载：播放器初始化时传
// staticPath = import.meta.env.BASE_URL + "ezuikit_static"。
//
// 依赖安装后由 package.json 的 postinstall 自动执行；源目录缺失（离线安装、
// 裁剪依赖、还没装包）时只打印警告并成功退出，不阻断安装与 CI。
// 复制目标不进版本库（见 .gitignore），每次 install 都重建，避免残留旧文件。
// ---------------------------------------------------------------------------
import { cp, mkdir, rm, stat } from "node:fs/promises";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const source = resolve(root, "node_modules/ezuikit-js/ezuikit_static");
const target = resolve(root, "public/ezuikit_static");

try {
  await stat(source);
} catch {
  console.warn(`[ezuikit] 未找到 ${source}，跳过静态资源复制（请先执行 pnpm install）`);
  process.exit(0);
}

await rm(target, { recursive: true, force: true });
await mkdir(target, { recursive: true });
await cp(source, target, { recursive: true });
console.log(`[ezuikit] 播放器静态资源已复制到 ${target}`);

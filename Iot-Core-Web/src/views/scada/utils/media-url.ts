/**
 * 组态图片地址解析与加载。
 *
 * 图片统一走 Core 的「获取文件」接口（`media.go` 的 `/download`）：
 *   /api/v1.0/config/media/download?Path=<媒体库 key>
 *
 * `<image href>` 带不了自定义请求头，浏览器原生请求这个地址只会拿到 401，
 * 所以 DOM 上从不挂 /download：
 *   1. 从 href（或 `data-media-key`）解析出 key；
 *   2. href 先写透明占位（data URL，不发网络请求），key 暂存在 `data-media-key`；
 *   3. 全局 axios（`api/config.ts` 的 `http`）带 `F-User-accountToken` 拉回字节，
 *      转 `blob:` URL 再写回 href。
 *
 * 同一个 key 只发一次请求（blobCache / blobInflight），画面里多处引用共享一份。
 * `svg_xml` 里仍然只存相对 `/download?Path=<key>`：域名、端口、令牌、blob UUID
 * 一律不入库。入库（clone 后 `storeMediaHrefs`）把 blob / 占位还原成媒体库地址，
 * 并清掉 `data-media-key`。
 *
 * 手输的 `http(s)://`、`data:image/…`、站内路径原样使用，不参与改写，也不走 blob。
 */
import { mediaApi, resolveBaseURL } from "@/api/config";

/** 获取文件接口（带登录态，302 到存储）——选图、渲染、入库只用这一个入口 */
const MEDIA_DOWNLOAD_PATH = "/config/media/download";

/** 入库用的相对地址前缀（不带域名、端口，换部署不改库） */
const MEDIA_STORED_PREFIX = `/api/v1.0${MEDIA_DOWNLOAD_PATH}?Path=`;

/** 同时下载的图片上限：一个画面几十张图，不限并发会把浏览器连接池和 Core 一起压住 */
const MAX_PARALLEL = 6;

/** 图片未就绪时的透明占位：data URL 不发网络请求，避免浏览器原生取 /download 白拿一个 401 */
const BLANK_IMAGE = "data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7";

/**
 * 元素上暂存的媒体库 key。href 会被换成占位 / blob，靠它把 key 留给回显与入库；
 * 只临时存在 DOM 上，`storeMediaHrefs` 序列化到 clone 时会删掉，不进库。
 */
export const MEDIA_KEY_ATTR = "data-media-key";

const XLINK_NS = "http://www.w3.org/1999/xlink";

/** key → blob URL：同一个 key 只拉一次，画面里多张图共用一份 */
const blobCache = new Map<string, string>();
/** blob URL → key：面板回显与入库靠它把 blob 还原成媒体库地址 */
const keyOfBlob = new Map<string, string>();
/** key → 进行中的下载（并发去重，避免同一张图在首屏被拉多次） */
const blobInflight = new Map<string, Promise<string>>();

/**
 * 媒体接口的 origin（`/api/v1.0` 之前的部分），直接用 axios 的 baseURL，
 * 保证「接口能通，图片就一定拼到同一个主机」。
 * - 同源部署（baseURL 是相对路径）：返回空串，图片保持相对，跟随页面协议与端口；
 * - 跨主机：按 baseURL 的主机拼绝对地址；页面是 https 时换成 https，不产生混合内容。
 */
function mediaOrigin(): string {
  const base = resolveBaseURL() || "";
  if (!base || base.startsWith("/")) return "";
  try {
    const u = new URL(base);
    if (typeof window !== "undefined" && window.location.protocol === "https:") u.protocol = "https:";
    return `${u.protocol}//${u.host}`;
  } catch {
    return "";
  }
}

/** 媒体库 key → `/download` 地址（带 origin，用于面板输入框与入库前的展示） */
export function mediaHrefOf(key: string): string {
  return mediaHrefIn(mediaOrigin(), key);
}

/** 媒体库 key → 入库地址：不带 origin，换 IP / 端口 / 域名都不用改库 */
export function mediaStoredHref(key: string): string {
  return mediaHrefIn("", key);
}

/** 拼 /download 地址，origin 为空时就是相对路径 */
function mediaHrefIn(origin: string, key: string): string {
  return `${origin}${MEDIA_STORED_PREFIX}${encodeURIComponent((key ?? "").trim())}`;
}

/** 取出媒体库 key：`/download?Path=`、已加载的 `blob:`；其它（外链 / data: / 占位）返回空串 */
export function mediaKeyOf(href: string): string {
  const value = (href ?? "").trim();
  if (!value) return "";
  if (value.startsWith("blob:")) return keyOfBlob.get(value) ?? "";

  const atDownload = value.indexOf(MEDIA_DOWNLOAD_PATH + "?");
  if (atDownload < 0) return "";
  try {
    const q = value.slice(atDownload + MEDIA_DOWNLOAD_PATH.length);
    return (new URLSearchParams(q).get("Path") ?? "").trim();
  } catch {
    return "";
  }
}

/**
 * DOM 上的 href → 面板回显用的规范地址。
 * 画布上挂的是 blob URL，直接回显会让用户看到一个 `blob:http://…` 的临时串，
 * 必须反查成媒体库地址；外链 / data: 原样返回。
 */
export function displayHrefOf(href: string): string {
  const value = (href ?? "").trim();
  if (!value || value === BLANK_IMAGE) return "";
  const key = mediaKeyOf(value);
  return key ? mediaHrefOf(key) : value;
}

/**
 * 元素当前对应的媒体库 key：优先读 `data-media-key`，退回 href 反查。
 * 图片加载后 href 是 blob / 占位，只有元素上记着 key 才能还原成媒体库地址。
 */
export function mediaKeyOfElement(el: Element): string {
  const cached = (el.getAttribute(MEDIA_KEY_ATTR) ?? "").trim();
  if (cached) return cached;
  for (const name of ["href", "xlink:href"]) {
    const key = mediaKeyOf(el.getAttribute(name) ?? "");
    if (key) return key;
  }
  return "";
}

/** 任意形态 → /download 地址；外链 / data: / 站内路径原样返回 */
export function parseMediaHref(href: string): string {
  const value = (href ?? "").trim();
  const key = mediaKeyOf(value);
  return key ? mediaHrefOf(key) : value;
}

/**
 * 写图片地址：媒体库 key 一律落到占位 / blob（DOM 上绝不出现 /download），
 * 外链、data:、站内路径原样写入。`attr` 只为兼容老调用方，媒体图片统一写 href。
 */
export function writeMediaHref(el: Element, attr: string, value: string): void {
  const next = (value ?? "").trim();
  const key = mediaKeyOf(next);
  if (!key) {
    el.removeAttribute(MEDIA_KEY_ATTR);
    el.setAttribute(attr, next);
    return;
  }
  el.setAttribute(MEDIA_KEY_ATTR, key);
  const hit = blobCache.get(key) ?? BLANK_IMAGE;
  // 同一个 key 已经显示 blob 时保持不动，避免闪图
  if (el.getAttribute("href") !== hit) el.setAttribute("href", hit);
  el.removeAttribute("xlink:href");
  el.removeAttributeNS(XLINK_NS, "href");
  void loadMediaImage(el).catch(() => undefined);
}

/**
 * 媒体库 key → 可直接给 `<img src>` / `<image href>` 的 blob URL。
 * 选图器缩略图、属性面板预览与画面共用同一份缓存，同一张图只拉一次。
 */
export function loadMediaUrl(key: string): Promise<string> {
  return loadBlobUrl(key);
}

/**
 * 拉一张图的 blob URL。同一个 key 命中缓存或进行中的请求直接复用，
 * 失败不写缓存，下次重试还能再拉一次。
 */
function loadBlobUrl(key: string): Promise<string> {
  const hit = blobCache.get(key);
  if (hit) return Promise.resolve(hit);
  const running = blobInflight.get(key);
  if (running) return running;

  // silent：画面里几十张图同时失败时不能每张弹一个提示框，由页面提示条统一降级
  const job = mediaApi
    .download(key, true)
    .then(blob => {
      const url = URL.createObjectURL(blob);
      blobCache.set(key, url);
      keyOfBlob.set(url, key);
      return url;
    })
    .catch((err: unknown) => {
      // 静默失败不弹窗，但必须留下控制台记录：网段不通 / 权限缺失都只会表现为「图片空白」
      console.warn("[scada] 媒体图片加载失败", key, err instanceof Error ? err.message : err);
      throw err;
    })
    .finally(() => {
      blobInflight.delete(key);
    });
  blobInflight.set(key, job);
  return job;
}

/**
 * 同步做三件事：记下 key、把 xlink:href 归一成 href、把 /download 地址换成透明占位。
 * 必须在发请求前就调用：并发池要排队，排在后面的 /download 地址会被浏览器原生请求。
 * 返回是否有媒体库 key（外链 / data: 不参与）。
 */
function maskMediaImage(el: Element): boolean {
  const key = mediaKeyOfElement(el);
  if (!key) return false;
  if (!el.hasAttribute(MEDIA_KEY_ATTR)) el.setAttribute(MEDIA_KEY_ATTR, key);
  // 统一到 SVG2 的 href：老画面的 xlink:href 留着会被浏览器当第二份地址再请求一次
  if (!el.hasAttribute("href")) {
    const legacy = el.getAttribute("xlink:href");
    if (legacy) el.setAttribute("href", legacy);
  }
  el.removeAttribute("xlink:href");
  el.removeAttributeNS(XLINK_NS, "href");
  if (mediaKeyOf(el.getAttribute("href") ?? "")) el.setAttribute("href", BLANK_IMAGE);
  return true;
}

/** 给一个 `<image>` 加载图片；返回是否真的改了地址（外链 / 已加载的不算） */
async function loadMediaImage(el: Element): Promise<boolean> {
  if (!maskMediaImage(el)) return false; // 外链 / data: / 站内路径：浏览器原生取即可
  const key = mediaKeyOfElement(el);

  const hit = blobCache.get(key);
  if (hit) {
    if (el.getAttribute("href") === hit) return false;
    el.setAttribute("href", hit);
    return true;
  }

  const url = await loadBlobUrl(key);
  if (el.getAttribute("href") === url) return false;
  el.setAttribute("href", url);
  return true;
}

/** 并发池：按 MAX_PARALLEL 分批跑完所有任务，单个失败不影响其它 */
async function runLimited(jobs: Array<() => Promise<void>>, limit: number): Promise<void> {
  let next = 0;
  const workers = Array.from({ length: Math.min(limit, jobs.length) }, async () => {
    while (next < jobs.length) {
      const job = jobs[next];
      next += 1;
      await job().catch(() => undefined);
    }
  });
  await Promise.all(workers);
}

/**
 * 挂载 / 导入 / 选图后调用：把子树里所有 `<image>` 的 /download 地址换成 blob URL。
 * 返回处理的图片数量（不表示成功张数，单张失败保持透明占位）。
 * blob URL 随页面存活（浏览器关页自动回收），不做主动 revoke：
 * 同一张图可能被多个画面共用，提前释放会打裂别人的图。
 */
export async function loadMediaImages(root: ParentNode): Promise<number> {
  const jobs: Array<() => Promise<void>> = [];
  root.querySelectorAll("image").forEach(el => {
    // 先同步挂占位：并发池只有 6 个工位，排队的 /download 地址会被浏览器原生请求（必 401）
    if (!maskMediaImage(el)) return;
    jobs.push(async () => {
      await loadMediaImage(el);
    });
  });
  await runLimited(jobs, MAX_PARALLEL);
  return jobs.length;
}

/**
 * 入库前调用（只传 clone）：把地址统一成相对 `/download?Path=`，
 * 并清掉临时属性 `data-media-key`。画布上的 blob / 占位都收为媒体库地址；
 * 手输外链、data:、站内路径一律不动，保证 `svg_xml` 里没有域名、端口、令牌和 blob UUID。
 */
export function storeMediaHrefs(root: ParentNode): number {
  let changed = 0;
  root.querySelectorAll("image").forEach(el => {
    const key = mediaKeyOfElement(el);
    if (!key) return;
    const next = mediaStoredHref(key);
    if (el.getAttribute("href") !== next) {
      el.setAttribute("href", next);
      changed += 1;
    }
    if (el.hasAttribute("xlink:href")) {
      el.removeAttribute("xlink:href");
      el.removeAttributeNS(XLINK_NS, "href");
      changed += 1;
    }
    if (el.hasAttribute(MEDIA_KEY_ATTR)) el.removeAttribute(MEDIA_KEY_ATTR);
  });
  return changed;
}

/** 导出 SVG 文件：先把 blob / 占位收成媒体库地址，再补 origin，换机器打开也能拼出完整链接 */
export async function absolutizeMediaHrefs(root: ParentNode): Promise<number> {
  const changed = storeMediaHrefs(root);
  if (!mediaOrigin()) return changed;
  let patched = 0;
  root.querySelectorAll("image").forEach(el => {
    for (const name of ["href", "xlink:href"]) {
      const value = (el.getAttribute(name) ?? "").trim();
      if (!value) continue;
      const next = parseMediaHref(value);
      if (next !== value) {
        el.setAttribute(name, next);
        patched += 1;
      }
    }
  });
  return changed + patched;
}

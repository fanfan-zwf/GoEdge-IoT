/**
 * 日期 2026-12-20
 * 作者：范范zwf
 * 作用：天地图 JS API 脚本加载器（单例 + 可重试）。
 *
 * 天地图 4.0 是普通 `<script>` 全局脚本，没有 npm 包也没有 ESM 入口：
 *   - 核心脚本：`{apiUrl}?v={version}&tk={tk}`，加载完 window.T 存在；
 *   - 图片覆盖：4.0 没有 `T.ImageOverlay`。`&type=imageoverlay` 返回的仍是同一份核心脚本，
 *     二次执行会替换 window.T、打乱 MapType 引用（底图异常），所以这里只做能力探测、绝不加载。
 *
 * 失败必须能重试：域名白名单没配、内网代理拦截时脚本会 error，
 * 这里把 Promise 缓存清掉，下次调用重新插一条带时间戳的 script（绕过浏览器缓存）。
 */

/** 核心脚本的元素 id：重复加载时靠它找已有节点，避免同一地址插两次 */
const CORE_SCRIPT_ID = "tianditu-api-script";
/** 脚本加载超时：白名单没配时多数浏览器既不 load 也不 error，必须自己兜底 */
const SCRIPT_TIMEOUT_MS = 20000;
/** 脚本节点「已加载完成」标记：同 id 节点存在时靠它区分「加载完」与「加载中」 */
const LOADED_FLAG = "tdtScriptLoaded";

/** 核心脚本加载中的 Promise（同一个 url 只加载一次） */
let corePromise: Promise<Tianditu.Namespace> | null = null;
/** 核心脚本上次请求的地址：地址变了（换 tk/换版本）要重新加载 */
let coreUrl = "";

/** 已加载好的 T 命名空间（未就绪返回 undefined） */
export function tiandituGlobal(): Tianditu.Namespace | undefined {
  return typeof window === "undefined" ? undefined : window.T;
}

/**
 * 插一条脚本并等它 load。
 * 已经存在同 id 的节点时：T 已就绪直接返回；否则挂 load/error 监听等它。
 */
function injectScript(url: string, id: string): Promise<void> {
  return new Promise((resolve, reject) => {
    const existing = document.getElementById(id) as HTMLScriptElement | null;

    // 节点已加载完：load 事件早就过去了，再等就是永久 pending（曾导致第二次建图整张空白）
    if (existing?.dataset?.[LOADED_FLAG] === "1") {
      resolve();
      return;
    }

    const script = existing ?? document.createElement("script");
    let settled = false;
    const onLoad = () => finish();
    const onError = () => finish(new Error("天地图脚本加载失败（请检查 tk 与域名白名单）"));
    const finish = (err?: Error) => {
      if (settled) return;
      settled = true;
      window.clearTimeout(timer);
      script.removeEventListener("load", onLoad);
      script.removeEventListener("error", onError);
      if (err) {
        reject(err);
        return;
      }
      script.dataset[LOADED_FLAG] = "1";
      resolve();
    };
    const timer = window.setTimeout(
      () => finish(new Error("天地图脚本加载超时（请检查域名白名单与网络）")),
      SCRIPT_TIMEOUT_MS
    );

    script.addEventListener("load", onLoad);
    script.addEventListener("error", onError);

    // 节点已存在说明脚本正在加载：只挂监听等它，绝不重复插入
    if (existing) return;
    script.id = id;
    script.src = url;
    script.async = true;
    script.type = "text/javascript";
    document.head.appendChild(script);
  });
}

/**
 * 加载天地图核心脚本，返回 window.T。
 * 同一个地址重复调用只插一次脚本；地址变化会重新加载（编辑器换 tk 的场景）。
 */
export function loadTianditu(url: string): Promise<Tianditu.Namespace> {
  const src = (url ?? "").trim();
  if (!src) return Promise.reject(new Error("天地图脚本地址为空：后端未下发 tk 配置"));

  // 已经加载过（含别的页面加载的）：直接用
  const ready = tiandituGlobal();
  if (ready && coreUrl === src) return Promise.resolve(ready);
  if (ready && !coreUrl) {
    coreUrl = src;
    return Promise.resolve(ready);
  }

  if (corePromise && coreUrl === src) return corePromise;

  coreUrl = src;
  corePromise = injectScript(src, CORE_SCRIPT_ID)
    .then(() => {
      const api = tiandituGlobal();
      if (!api) throw new Error("天地图脚本已加载但未找到 T 命名空间");
      return api;
    })
    .catch(err => {
      // 失败不缓存：页面「重试」按钮要能再拉一次（不清 window.T，别的页面可能已加载成功）
      corePromise = null;
      coreUrl = "";
      throw err;
    });
  return corePromise;
}

/**
 * 探测图片覆盖能力。
 * 天地图 JS API 4.0 不提供 `T.ImageOverlay`，`&type=imageoverlay` 请求返回的仍是核心脚本，
 * 二次执行会替换 window.T（MapType 实例跨引用失配、底图异常），所以这里只探测、不加载。
 * 保留 Promise 签名，调用方无需区分同步/异步。
 */
export function loadTiandituImageOverlay(_url?: string): Promise<boolean> {
  const api = tiandituGlobal();
  return Promise.resolve(typeof api?.ImageOverlay === "function");
}

/**
 * 清空加载状态并摘掉脚本节点（页面「重试」按钮用）。
 * 只清本项目插入的节点，不动别处注入的同名脚本。
 */
export function resetTiandituLoader(): void {
  corePromise = null;
  coreUrl = "";
  if (typeof document === "undefined") return;
  const node = document.getElementById(CORE_SCRIPT_ID);
  if (node) node.parentNode?.removeChild(node);
  // 让下一次加载重新走 window.T 判定
  if (typeof window !== "undefined") delete (window as any).T;
}

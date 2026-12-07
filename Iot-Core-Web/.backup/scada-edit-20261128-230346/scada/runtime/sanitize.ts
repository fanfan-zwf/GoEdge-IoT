/**
 * SVG 清洗。规范 §4.4 要求运行前必须过 sanitizer，这里不自写过滤器：
 * 手写白名单漏一个属性（比如 xlink:href 指向外部文档）就是一个可直接利用的 XSS 面。
 *
 * DOMPurify 只给了一个全局实例，addHook 会影响同页其它调用方，所以钩子成对增删；
 * addHook → sanitize → removeHook 全在同一同步调用里，中间没有 await，不会被插队。
 */
import DOMPurify from "dompurify";

/** 内联事件：onload / onbegin / onclick …… 后端的 svgScriptRe 在保存时就拒了，这里再挡一道，
 *  防的是绕过接口直接往桶里塞对象的场景 */
const ON_ATTR_RE = /^on[a-z]/i;
/** 图元引用只允许文档内片段（<use href="#svg-valve">）；外部引用等价于把渲染交给别人的服务器 */
const FRAGMENT_REF_RE = /^#/;
/** 图片图元的内联来源：编辑期已经把文件压成 data URI 写进 props.src，运行时必须放行 */
const DATA_IMAGE_RE = /^data:image\/(png|jpe?g|gif|webp|bmp|x-icon|vnd\.microsoft\.icon|avif|apng|svg\+xml);base64,/i;
const REF_ATTRS = new Set(["href", "xlink:href", "src"]);

interface AttrEvent {
  attrName: string;
  attrValue: string;
  keepAttr: boolean;
}

const dropHandlers = (_node: Element, evt: AttrEvent) => {
  if (ON_ATTR_RE.test(evt.attrName)) {
    evt.keepAttr = false;
    return;
  }
  const name = evt.attrName.toLowerCase();
  if (!REF_ATTRS.has(name)) return;
  const value = (evt.attrValue ?? "").trim();
  if (FRAGMENT_REF_RE.test(value)) return;
  // <image> 上的 data URI 是图片图元的正常来源（<img src="x.svg"> 同级别的安全模型）；
  // 其他元素（尤其 <use>）仍只认 #片段，外部文档引用一律丢掉
  const tag = (_node?.nodeName ?? "").toLowerCase();
  if (DATA_IMAGE_RE.test(value) && (tag === "image" || tag === "img")) return;
  evt.keepAttr = false;
};

export interface SanitizeResult {
  /** 可直接 appendChild 的 <svg> 元素（已 import 进当前 document） */
  svg: SVGSVGElement | null;
  /** 清洗失败的原因；为空表示成功 */
  error: string | null;
}

/**
 * 把画面原文洗成可挂载的 SVG DOM。
 * viewBox 必须保住：它是整屏坐标基准（规范 §4.1），丢了它所有位置尺寸都失去意义。
 */
export function sanitizeSvg(raw: string): SanitizeResult {
  if (!raw || !raw.includes("<svg")) {
    return { svg: null, error: "SVG 内容缺少 <svg> 根节点" };
  }

  DOMPurify.addHook("uponSanitizeAttribute", dropHandlers as never);
  let returned: Node;
  try {
    returned = DOMPurify.sanitize(raw, {
      USE_PROFILES: { svg: true, svgFilters: true },
      // 图片图元的来源是 data URI：DOMPurify 默认的数据 URI 白名单不含 SVG 声明，补上
      ADD_DATA_URI_TAGS: ["image"],
      // foreignObject 里能塞完整 HTML，等于绕过整个 sanitizer，一律禁
      FORBID_TAGS: ["script", "foreignObject", "iframe", "embed", "object"],
      NAMESPACE: "svg",
      RETURN_DOM: true
    });
  } catch (e: any) {
    return { svg: null, error: `SVG 清洗失败：${e?.message ?? e}` };
  } finally {
    DOMPurify.removeHook("uponSanitizeAttribute", dropHandlers as never);
  }

  // RETURN_DOM 的类型是 Node，且不同版本可能多包一层 <svg>，两种情况都认
  const root = returned as Element;
  const isSvg = (n?: Element | null): boolean => !!n && n.tagName?.toLowerCase() === "svg";
  const el = isSvg(root) ? root : root?.querySelector?.("svg");
  if (!isSvg(el)) {
    return { svg: null, error: "SVG 清洗后没有可渲染的根节点" };
  }
  if (!el.getAttribute("viewBox")) {
    // 缺 viewBox 后端已判 error 拦住发布，运行时只提醒不拒绝：历史版本画面还得能看
    console.warn("[scada] SVG 缺少 viewBox，坐标基准丢失");
  }
  const imported = document.importNode(el, true) as SVGSVGElement;
  return { svg: imported, error: null };
}

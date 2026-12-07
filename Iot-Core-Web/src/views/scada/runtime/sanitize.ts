/**
 * 运行时 SVG 净化。
 *
 * 画面 SVG 来自数据库，而导入/粘贴是允许的入口，所以不能假设它一定干净：
 * 一个 `<script>` 或 `onload=` 就能在运行页拿到登录态。这里按白名单思路只做"减法"：
 *   · 删掉可执行/可嵌入的标签（script / foreignObject / iframe / object / embed）；
 *   · 删掉所有 `on*` 事件属性；
 *   · 删掉 `javascript:` 协议的链接；
 *   · 删掉 style 里的 expression()。
 *
 * 净化后仍保留完整 SVG 结构，编辑器与运行页共用同一份文本。
 */
/** 黑名单标签：能执行脚本或嵌入外部内容的，一律整棵子树删除 */
const FORBIDDEN_TAGS = new Set(["script", "foreignobject", "iframe", "object", "embed"]);

/** 危险的属性值前缀（大小写与空白都容错） */
const DANGEROUS_URL = /^\s*javascript\s*:/i;

/** 净化结果：成功时给根节点，失败时给 error 文案 */
export interface SanitizeResult {
  svg: SVGSVGElement | null;
  /** 清理掉的节点/属性说明，供控制台排查导入的脏文件 */
  removed: string[];
  error?: string;
}

/** 就地净化一个已解析的 SVG 根节点，返回清理日志 */
export function sanitizeSvgElement(root: SVGSVGElement): string[] {
  const removed: string[] = [];

  // 1) 危险标签整棵子树移除（用数组快照，边遍历边删会漏节点）
  root.querySelectorAll("*").forEach(el => {
    const tag = el.tagName?.toLowerCase() ?? "";
    if (FORBIDDEN_TAGS.has(tag)) {
      removed.push(`<${tag}>`);
      el.remove();
    }
  });

  // 2) 逐元素清属性
  const all = [root, ...Array.from(root.querySelectorAll("*"))];
  for (const el of all) {
    for (const attr of Array.from(el.attributes)) {
      const name = attr.name.toLowerCase();
      if (name.startsWith("on")) {
        el.removeAttribute(attr.name);
        removed.push(`${el.tagName}.${attr.name}`);
        continue;
      }
      if ((name === "href" || name === "xlink:href" || name === "src") && DANGEROUS_URL.test(attr.value)) {
        el.removeAttribute(attr.name);
        removed.push(`${el.tagName}.${attr.name}=javascript:`);
      }
    }
    const style = el.getAttribute("style");
    if (style && /expression\s*\(/i.test(style)) {
      el.setAttribute("style", style.replace(/expression\s*\([^)]*\)/gi, ""));
      removed.push(`${el.tagName}.style:expression`);
    }
  }

  return removed;
}

/** 解析 + 净化；解析失败返回 error，页面据此显示"内容损坏"而不是白屏 */
export function sanitizeSvg(raw: string): SanitizeResult {
  const text = (raw ?? "").trim();
  if (!text) return { svg: null, removed: [], error: "画面内容为空" };

  const doc = new DOMParser().parseFromString(text, "image/svg+xml");
  if (doc.querySelector("parsererror")) {
    return { svg: null, removed: [], error: "SVG 解析失败（XML 不合法）" };
  }
  const root = doc.documentElement as unknown as SVGSVGElement;
  if (!root || root.tagName?.toLowerCase() !== "svg") {
    return { svg: null, removed: [], error: "根节点不是 <svg>" };
  }

  const removed = sanitizeSvgElement(root);
  // 从解析文档移到当前文档：DOMParser 生成的节点跨文档使用是合法的，
  // 但显式 importNode 能避免部分浏览器在事件与 CSS 继承上的怪行为
  const imported = document.importNode(root, true) as unknown as SVGSVGElement;
  return { svg: imported, removed };
}

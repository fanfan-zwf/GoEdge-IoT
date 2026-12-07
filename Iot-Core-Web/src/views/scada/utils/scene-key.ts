/**
 * 画面编码（scene_code）规则的前端镜像。
 *
 * 后端 `scadaCheckKey` 只认 `^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`：字母或数字开头，
 * 其余只允许字母、数字、下划线、中划线，长度 1-64。前端必须逐字符同源校验，
 * 否则用户拿中文当编码，能一路画完再点保存时才被 417 挡回来（真实踩过：编码填「净水站」）。
 *
 * 编码建成后不可改：它既是库内唯一键，也会写进 binding_json 的 sceneCode。
 */
import { pinyin } from "pinyin-pro";

/** 编码最大长度（与后端 scadaCheckKey 的 64 对齐） */
export const SCENE_KEY_MAX = 64;

/** 合法编码：字母/数字开头，后续只允许字母、数字、下划线、中划线 */
const SCENE_KEY_RE = /^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/;

/** 是否合法画面编码（先 trim，与后端 scadaCheckKey 一致） */
export function isValidSceneKey(value: string): boolean {
  return SCENE_KEY_RE.test(value.trim());
}

/**
 * 由名称推一个合法编码：中文转无调拼音，非法字符折叠成一个下划线。
 *
 * 只作为默认值与修正建议，不保证唯一——撞了由后端 409 报冲突，让用户换一个。
 */
export function suggestSceneKey(name: string): string {
  const parts: string[] = [];
  for (const ch of name.trim()) {
    if (/[A-Za-z0-9]/.test(ch)) parts.push(ch.toLowerCase());
    else if (/\p{Script=Han}/u.test(ch)) parts.push(pinyin(ch, { toneType: "none" }));
    else if (ch === "-" || ch === "_") parts.push(ch);
    else parts.push("_");
  }
  const key = parts
    .join("")
    .replace(/[^A-Za-z0-9_-]/g, "")
    .replace(/_{2,}/g, "_")
    .replace(/-{2,}/g, "-")
    .replace(/^[_-]+|[_-]+$/g, "");
  if (!key) return `scene_${Date.now().toString(36)}`;
  const head = /^[A-Za-z0-9]/.test(key) ? key : `s${key}`;
  return head.slice(0, SCENE_KEY_MAX).replace(/[_-]+$/, "") || `scene_${Date.now().toString(36)}`;
}

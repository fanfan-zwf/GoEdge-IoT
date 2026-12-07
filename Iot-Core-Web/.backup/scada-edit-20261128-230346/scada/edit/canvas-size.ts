/**
 * 画布设计尺寸（= 导出 SVG 的 viewBox 尺寸）。
 *
 * 单独成模块是为了避开循环引用：converter 依赖 library（取图元定义），library 依赖 store
 * （instanceId 造实例 id），尺寸若放在 converter 里，store 反过来 import converter 就成环了。
 *
 * 规范 §4.1 要求 viewBox 写死设计基准尺寸（例子里就是 1920×1080），所有坐标都以它为参照、
 * 不随屏幕分辨率变化；早先转换器是按内容包围盒反推 viewBox 的，画几个图元尺寸就跟着变，
 * 既不符合规范也让运行时的缩放基准飘忽，所以改成显式可设置。
 */
import type { WebtopoDataModel } from "webtopo-svg-edit";

export interface CanvasSize {
  width: number;
  height: number;
}

/** 没配过尺寸的老画面按它走 */
export const DEFAULT_CANVAS_SIZE: CanvasSize = { width: 1920, height: 1080 };

/** 手输一个数量级写错就能让画面看不见，这里硬拦一道 */
export const CANVAS_MIN = 64;
export const CANVAS_MAX = 16384;

/** 认 {width,height}，不合法（非数、越界、NaN）一律返回 null 交给调用方兜底 */
export function normalizeCanvasSize(raw: unknown): CanvasSize | null {
  if (!raw || typeof raw !== "object") return null;
  const r = raw as { width?: unknown; height?: unknown };
  const toInt = (v: unknown): number => {
    const n = typeof v === "number" ? v : Number(v);
    return Number.isFinite(n) ? Math.round(n) : NaN;
  };
  const w = toInt(r.width);
  const h = toInt(r.height);
  if (!Number.isFinite(w) || !Number.isFinite(h)) return null;
  if (w < CANVAS_MIN || w > CANVAS_MAX || h < CANVAS_MIN || h > CANVAS_MAX) return null;
  return { width: w, height: h };
}

/** 从编辑器工程里读回设计尺寸（存在 config.canvas_size，见 types/webtopo-svg-edit.d.ts） */
export function readCanvasSize(model: WebtopoDataModel | null | undefined): CanvasSize | null {
  return normalizeCanvasSize((model?.config as { canvas_size?: unknown } | undefined)?.canvas_size);
}

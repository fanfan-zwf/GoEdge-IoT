/**
 * 图片图元的文件读取与压缩。
 *
 * 图片以 data URL 内联进 props.src：组态画面因此是自包含的——运行端不依赖
 * 对象存储，导出的 SVG 离线打开也能看到图。对象存储的预签名地址会过期，
 * 不能直接当图元的长期来源。
 *
 * 放行浏览器能直接渲染的格式：PNG/JPEG/GIF/WebP/SVG/BMP/ICO/AVIF/APNG。
 * GIF（可能是动画）与 SVG（矢量）不能过 canvas，原样内联；位图过大时压到
 * 最长边 1280 的 WebP，免得一张手机照片就把画面 JSON 撑到几兆。
 */

/** file input 的 accept：扩展名与 MIME 都写，Windows 下靠 MIME、Linux 下靠扩展名 */
export const IMAGE_ACCEPT = [
  ".png",
  ".jpg",
  ".jpeg",
  ".gif",
  ".webp",
  ".svg",
  ".bmp",
  ".ico",
  ".avif",
  ".apng",
  "image/png",
  "image/jpeg",
  "image/gif",
  "image/webp",
  "image/svg+xml",
  "image/bmp",
  "image/x-icon",
  "image/vnd.microsoft.icon",
  "image/avif",
  "image/apng"
].join(",");

/** 原文件上限：内联成 base64 还要再大 1/3，超过这个量级画面 JSON 会被拖垮 */
export const MAX_IMAGE_BYTES = 4 * 1024 * 1024;

/** 位图超过这个体积或边长就压缩；GIF/SVG 不参与（动画/矢量会被 canvas 毁掉） */
const COMPRESS_BYTES = 300 * 1024;
const MAX_EDGE = 1280;

const ALLOWED_RE = /^image\/(png|jpe?g|gif|webp|svg\+xml|bmp|x-icon|vnd\.microsoft\.icon|avif|apng)$/i;
const RASTER_RE = /^image\/(png|jpe?g|webp|bmp|x-icon|vnd\.microsoft\.icon|avif)$/i;

const EXT_MIME: Record<string, string> = {
  png: "image/png",
  jpg: "image/jpeg",
  jpeg: "image/jpeg",
  gif: "image/gif",
  webp: "image/webp",
  svg: "image/svg+xml",
  bmp: "image/bmp",
  ico: "image/x-icon",
  avif: "image/avif",
  apng: "image/apng"
};

export type ImageErrorCode = "type" | "size" | "decode";

export class ImagePickError extends Error {
  code: ImageErrorCode;

  constructor(code: ImageErrorCode) {
    super(code);
    this.name = "ImagePickError";
    this.code = code;
  }
}

export interface PickedImage {
  /** 直接写进 props.src */
  dataUrl: string;
  /** 原始像素尺寸（压缩后是压缩后的尺寸） */
  width: number;
  height: number;
  /** 实际内联的 MIME（位图压缩后可能是 image/webp） */
  mime: string;
  name: string;
}

/** 错误码 → i18n key，调用方统一用它弹提示 */
export function imageErrorKey(err: unknown): string {
  const code = err instanceof ImagePickError ? err.code : "decode";
  return code === "type" ? "scada.imageErrType" : code === "size" ? "scada.imageErrSize" : "scada.imageErrDecode";
}

/**
 * 打开系统文件选择框。取消时 resolve(null)。
 * Chrome 113+ 有 input 的 cancel 事件；老浏览器取消后不触发任何事件，
 * 用"窗口重新获得焦点 + 300ms 仍无文件"兜底，避免 Promise 永远挂着。
 */
export function pickImageFile(): Promise<File | null> {
  return new Promise(resolve => {
    const input = document.createElement("input");
    input.type = "file";
    input.accept = IMAGE_ACCEPT;
    input.style.display = "none";
    document.body.appendChild(input);

    let settled = false;
    const done = (file: File | null): void => {
      if (settled) return;
      settled = true;
      input.remove();
      resolve(file);
    };

    input.onchange = () => done(input.files?.[0] ?? null);
    input.addEventListener("cancel", () => done(null));
    window.addEventListener(
      "focus",
      () => {
        window.setTimeout(() => {
          if (!input.files?.length) done(null);
        }, 300);
      },
      { once: true }
    );

    input.click();
  });
}

/** 读文件 → 校验 → （必要时）压缩 → data URL */
export async function readImage(file: File): Promise<PickedImage> {
  const mime = resolveMime(file);
  if (!ALLOWED_RE.test(mime)) throw new ImagePickError("type");
  if (file.size > MAX_IMAGE_BYTES) throw new ImagePickError("size");

  return inlineImage(await fileToDataUrl(file), file.size, file.name);
}

/**
 * 已拿到 data URL 的来源（如媒体库内联）走同一条校验与压缩策略：
 * 位图超过 300KB 或最长边 1280 就转 WebP，避免一张大图把画面 JSON 撑爆；
 * GIF/SVG 保持原样（动画与矢量经 canvas 会失真）。
 * byteSize 是原始字节数：data URL 的 base64 长度含膨胀，不能直接拿来比。
 */
export async function inlineImage(dataUrl: string, byteSize: number, name: string): Promise<PickedImage> {
  const mime = dataUrlMime(dataUrl);
  if (!ALLOWED_RE.test(mime)) throw new ImagePickError("type");
  if (byteSize > MAX_IMAGE_BYTES) throw new ImagePickError("size");

  let out = dataUrl;
  let { width, height } = await decodeSize(dataUrl);
  if (RASTER_RE.test(mime) && (byteSize > COMPRESS_BYTES || Math.max(width, height) > MAX_EDGE)) {
    const shrunk = await shrink(dataUrl, width, height);
    if (shrunk) {
      out = shrunk.dataUrl;
      width = shrunk.width;
      height = shrunk.height;
    }
  }
  return { dataUrl: out, width, height, mime: dataUrlMime(out), name };
}

function resolveMime(file: File): string {
  const type = String(file.type || "").toLowerCase();
  if (type) return type;
  // 部分系统对 .svg / .ico 不给 MIME，退回按扩展名判断
  const ext = String(file.name || "")
    .split(".")
    .pop()
    ?.toLowerCase();
  return (ext && EXT_MIME[ext]) || "";
}

function fileToDataUrl(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result ?? ""));
    reader.onerror = () => reject(new ImagePickError("decode"));
    reader.readAsDataURL(file);
  });
}

function loadImage(src: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.onload = () => resolve(img);
    img.onerror = () => reject(new ImagePickError("decode"));
    img.src = src;
  });
}

async function decodeSize(src: string): Promise<{ width: number; height: number }> {
  const img = await loadImage(src);
  // 没写 width/height 的 SVG 会拿到浏览器默认的 300×150，够用
  return { width: img.naturalWidth || 300, height: img.naturalHeight || 150 };
}

async function shrink(
  src: string,
  width: number,
  height: number
): Promise<{ dataUrl: string; width: number; height: number } | null> {
  const img = await loadImage(src);
  const ratio = Math.min(1, MAX_EDGE / Math.max(width, height));
  const w = Math.max(1, Math.round(width * ratio));
  const h = Math.max(1, Math.round(height * ratio));
  const canvas = document.createElement("canvas");
  canvas.width = w;
  canvas.height = h;
  const ctx = canvas.getContext("2d");
  if (!ctx) return null;
  ctx.drawImage(img, 0, 0, w, h);
  // 不支持 WebP 编码的浏览器会自己回退成 PNG，下面按实际前缀取 MIME
  return { dataUrl: canvas.toDataURL("image/webp", 0.85), width: w, height: h };
}

function dataUrlMime(src: string): string {
  const m = /^data:([^;,]+)/.exec(src);
  return m ? m[1].toLowerCase() : "image/png";
}

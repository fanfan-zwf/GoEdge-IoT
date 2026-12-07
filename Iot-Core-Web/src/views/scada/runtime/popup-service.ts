/**
 * 全局弹窗画面栈（不依赖任何页面实例）。
 *
 * 弹窗宿主在 App.vue 挂一次，运行页、编辑器预览、后续任意页面都通过这里打开；
 * 栈里只存画面内容与元信息，真正的订阅/事件由宿主里的 ScadaPopupWindow 建立，
 * 关闭时随组件卸载一起释放，避免隐藏在页面里的 runner 继续跑。
 */
import { computed, shallowReactive } from "vue";
import { ElMessage, useZIndex } from "element-plus";
import { scadaApi } from "@/api/config";
import type { ScadaSceneContent } from "@/api/config";
import { i18n } from "@/plugins/i18n";
import { DEFAULT_STAGE } from "../types/view-config";

/** 最多同时叠 3 层，防止 A→B→A 无限打开 */
export const MAX_SCADA_POPUPS = 3;

export interface ScadaPopupEntry {
  /** 也是该层运行时的 ownerId：closePanel 只关自己 */
  id: string;
  code: string;
  title: string;
  /** true = 读草稿（编辑器预览/预览路由），false = 只读已发布 */
  preview: boolean;
  content: ScadaSceneContent;
  stage: { width: number; height: number };
  /** 层级：与 Element Plus 共用同一个自增计数器，保证后开的 MessageBox/ElMessage 能压在弹窗之上 */
  zIndex: number;
}

export interface ScadaPopupOptions {
  code: string;
  title?: string;
  preview: boolean;
}

/** 当前打开的弹窗；宿主按数组顺序叠层 */
export const scadaPopups = shallowReactive<ScadaPopupEntry[]>([]);

/** App.vue 用它决定宿主是否挂载：没有弹窗时整块卸载，ESC/滚动锁一并释放 */
export const scadaPopupCount = computed(() => scadaPopups.length);

let seq = 0;
/** 关闭全部弹窗时自增，作废仍在路上的内容请求，避免关了又弹回来 */
let generation = 0;

/** Element Plus 的 z-index 计数器：弹窗、MessageBox、Message 共用，先开者在下 */
const { nextZIndex } = useZIndex();

function t(key: string, params?: Record<string, unknown>): string {
  return (i18n.global as any).t(key, params);
}

/** 同画面已打开时只置顶，不重复拉取/挂载 */
function raise(entry: ScadaPopupEntry): string {
  const index = scadaPopups.indexOf(entry);
  if (index >= 0 && index !== scadaPopups.length - 1) {
    scadaPopups.splice(index, 1);
    scadaPopups.push(entry);
  }
  // 置顶必须重新取号：否则后开的层会比它高，视觉上压不住
  entry.zIndex = nextZIndex();
  return entry.id;
}

/**
 * 打开弹窗画面。
 * 返回弹窗 id；参数错误、层级超限、内容加载失败返回 null（错误已 toast）。
 */
export async function openScadaPopup(options: ScadaPopupOptions): Promise<string | null> {
  const code = String(options.code ?? "").trim();
  if (!code) {
    ElMessage.error(t("scada.targetScreenMissing", { id: "(空)" }));
    return null;
  }

  const existed = scadaPopups.find(item => item.code === code);
  if (existed) return raise(existed);
  if (scadaPopups.length >= MAX_SCADA_POPUPS) {
    ElMessage.warning(t("scada.popupLimit", { n: MAX_SCADA_POPUPS }));
    return null;
  }

  const gen = generation;
  try {
    const res: any = await scadaApi.scene.content({ sceneCode: code, preview: options.preview });
    const content: ScadaSceneContent = res?.Data;
    if (gen !== generation) return null;
    // 2D 正文在 svgXml；3D 正文在 doc（svgXml 是空串占位），只查 svgXml 会把 3D 目标误判成空画面
    const body = content?.sceneType === "3d" ? content?.doc : content?.svgXml;
    if (!body || (typeof body === "object" && !Object.keys(body).length)) {
      ElMessage.error(t("scada.emptyContent"));
      return null;
    }

    // 请求期间可能已经被别的入口打开，或层级已满：以落栈时的状态为准
    const again = scadaPopups.find(item => item.code === code);
    if (again) return raise(again);
    if (scadaPopups.length >= MAX_SCADA_POPUPS) {
      ElMessage.warning(t("scada.popupLimit", { n: MAX_SCADA_POPUPS }));
      return null;
    }

    const stage = content.stage ?? DEFAULT_STAGE;
    const entry: ScadaPopupEntry = {
      id: `scada-popup-${Date.now()}-${++seq}`,
      code,
      title: options.title?.trim() || content.sceneName || code,
      preview: options.preview,
      content,
      stage: {
        width: Math.max(1, Math.round(stage.width || DEFAULT_STAGE.width)),
        height: Math.max(1, Math.round(stage.height || DEFAULT_STAGE.height))
      },
      zIndex: nextZIndex()
    };
    scadaPopups.push(entry);
    return entry.id;
  } catch (e: any) {
    if (gen !== generation) return null;
    ElMessage.error(e?.message ?? t("scada.popupLoadingFailed"));
    return null;
  }
}

/** 关闭指定弹窗；不传 id 关最上层 */
export function closeScadaPopup(id?: string): void {
  if (!scadaPopups.length) return;
  if (!id) {
    scadaPopups.pop();
    return;
  }
  const index = scadaPopups.findIndex(item => item.id === id);
  if (index >= 0) scadaPopups.splice(index, 1);
}

/** 关闭全部弹窗（切路由、切画面、离开运行页时调用） */
export function closeAllScadaPopups(): void {
  generation += 1;
  if (scadaPopups.length) scadaPopups.splice(0, scadaPopups.length);
}

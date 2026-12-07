/**
 * 事件动作执行器：写值（固定值/确认/输入后写）走这里，跳转与弹窗交给宿主回调。
 *
 * 运行页和全局弹窗共用同一份实现，避免两边对可写性、类型归一、防抖的理解不一致。
 * 前端不碰 AK/SK，也不调采集器换票接口：写入最终仍由 CollectorPointSource → collectorPool 完成。
 */
import { ElMessage, ElMessageBox } from "element-plus";
import { i18n } from "@/plugins/i18n";
import { router } from "@/router";
import type { CollectorPointSource } from "./point-source";
import type { ScadaAction } from "../types/view-config";

/** 跳转/弹窗/关闭由宿主实现：运行页走路由，弹窗走全局弹窗栈 */
export interface ScadaActionHost {
  /** focus：目标为 3D 画面时要定位的节点 ID（2D 目标忽略） */
  openScreen: (code: string, focus?: string) => void;
  openPopup: (code: string) => void;
  closePanel: () => void;
}

/** 同一元素同一写值动作 300ms 内只触发一次，避免双击/连点连发请求 */
const WRITE_DEBOUNCE_MS = 300;
const lastWrite = new Map<string, number>();

/** 模块内翻译：执行器不是组件，不能 useI18n */
function t(key: string, params?: Record<string, unknown>): string {
  return (i18n.global as any).t(key, params);
}

/** 写值展示：bool 按现场习惯显示 1/0，其余原样 */
function displayValue(value: unknown): string {
  if (value === true) return "1";
  if (value === false) return "0";
  return String(value ?? "");
}

/** 布尔写入值兼容 true/"true"/1/"1" 等历史写法 */
function toBool(value: unknown): boolean {
  if (typeof value === "string") {
    const text = value.trim().toLowerCase();
    return text === "true" || text === "1";
  }
  return value === true || value === 1;
}

/** 写值前按点位类型归一：bool → boolean，int/float → number，其余保持原值 */
function writePayload(action: ScadaAction, dataType: string | undefined): unknown {
  const raw = action.value;
  if (dataType === "bool") return toBool(raw);
  if (dataType === "int" || dataType === "float") {
    const n = Number(raw);
    if (!Number.isFinite(n)) throw new Error(t("scada.writeValueInvalid", { value: displayValue(raw) }));
    return dataType === "int" ? Math.trunc(n) : n;
  }
  return raw ?? "";
}

/** 防抖：命中窗口返回 true（本次忽略）。key 不含写入值，与文档约定一致 */
function debounced(ownerId: string, elementId: string, tag: string): boolean {
  const key = `${ownerId}|${elementId}|${tag}`;
  const now = Date.now();
  const prev = lastWrite.get(key) ?? 0;
  if (now - prev < WRITE_DEBOUNCE_MS) return true;
  lastWrite.set(key, now);
  window.setTimeout(() => {
    if (lastWrite.get(key) === now) lastWrite.delete(key);
  }, WRITE_DEBOUNCE_MS);
  return false;
}

/** 输入框数字校验：int 只收整数，float 收小数；区间与小数位在这里一并卡住 */
function validatePromptInput(raw: string, action: ScadaAction, dataType: string | undefined): true | string {
  const text = String(raw ?? "").trim();
  if (!text) return t("scada.promptWriteRequired");
  const isInt = dataType === "int";
  if (isInt ? !/^-?\d+$/.test(text) : !/^-?\d+(\.\d+)?$/.test(text)) {
    return isInt ? t("scada.promptWriteIntOnly") : t("scada.promptWriteFloatOnly");
  }
  const n = Number(text);
  if (!Number.isFinite(n)) return t("scada.promptWriteFloatOnly");
  const { min, max } = action.prompt ?? {};
  if (min !== undefined && n < min) return t("scada.promptWriteRange", { min, max: max ?? "∞" });
  if (max !== undefined && n > max) return t("scada.promptWriteRange", { min: min ?? "-∞", max });
  return true;
}

/** 小数位归一：int 恒为 0，float 只接受 0~4 */
function roundByPrecision(value: number, precision: number | undefined, dataType: string | undefined): number {
  if (dataType === "int") return Math.trunc(value);
  if (precision === undefined || !Number.isFinite(precision)) return value;
  const p = Math.min(4, Math.max(0, Math.trunc(precision)));
  return Number(value.toFixed(p));
}

/**
 * 执行一条事件动作。
 * 写值类内部 await 请求，跳转/弹窗只触发宿主回调（多动作之间不互相阻塞）。
 */
export async function runScadaAction(
  action: ScadaAction,
  source: CollectorPointSource,
  ownerId: string,
  elementId: string,
  host: ScadaActionHost
): Promise<void> {
  switch (action.type) {
    case "writeTag":
    case "confirmWrite":
    case "promptWrite": {
      const tag = String(action.tag ?? "").trim();
      if (!tag) {
        ElMessage.error(t("scada.actionMissingTag"));
        return;
      }
      if (!source.writable(tag)) {
        ElMessage.error(t("scada.writeDenied", { tag }));
        return;
      }
      if (debounced(ownerId, elementId, tag)) return;

      const dataType = source.dataTypeOf(tag);
      if (action.type === "promptWrite") {
        if (dataType === "bool" || dataType === "string") {
          ElMessage.error(t("scada.promptWriteNumericOnly"));
          return;
        }
        let raw = "";
        try {
          const res = await ElMessageBox.prompt(
            t("scada.promptWriteMessage", { tag }),
            action.prompt?.title?.trim() || t("scada.promptWriteTitle"),
            {
              inputValue: action.prompt?.defaultValue !== undefined ? String(action.prompt.defaultValue) : "",
              inputPlaceholder: action.prompt?.placeholder?.trim() || t("scada.promptWritePlaceholder"),
              inputValidator: (value: string) => validatePromptInput(value, action, dataType),
              confirmButtonText: t("common.confirm"),
              cancelButtonText: t("common.cancel")
            }
          );
          raw = String(res.value ?? "").trim();
        } catch {
          return;
        }
        const value = roundByPrecision(Number(raw), action.prompt?.precision, dataType);
        try {
          await source.write(tag, value);
          ElMessage.success(t("scada.writeValueSuccess", { tag, value: displayValue(value) }));
        } catch (e: any) {
          ElMessage.error(e?.message ?? t("scada.writeFailed"));
        }
        return;
      }

      if (action.type === "confirmWrite") {
        try {
          await ElMessageBox.confirm(
            action.message || t("scada.writeConfirm", { tag, value: displayValue(action.value) }),
            t("common.warning"),
            { type: "warning", confirmButtonText: t("common.confirm"), cancelButtonText: t("common.cancel") }
          );
        } catch {
          return;
        }
      }

      let payload: unknown;
      try {
        payload = writePayload(action, dataType);
      } catch (e: any) {
        ElMessage.error(e?.message ?? t("scada.writeFailed"));
        return;
      }
      try {
        await source.write(tag, payload);
        ElMessage.success(t("scada.writeValueSuccess", { tag, value: displayValue(payload) }));
      } catch (e: any) {
        ElMessage.error(e?.message ?? t("scada.writeFailed"));
      }
      return;
    }
    case "openScreen": {
      const code = String(action.code ?? "").trim();
      if (!code) {
        ElMessage.error(t("scada.targetScreenMissing", { id: "(空)" }));
        return;
      }
      // focus 只在目标是 3D 画面时生效（2D 宿主会忽略），用于相机对准设备节点
      const focus = String(action.focus ?? "").trim();
      host.openScreen(code, focus || undefined);
      return;
    }
    case "popupPanel": {
      const code = String(action.code ?? "").trim();
      if (!code) {
        ElMessage.error(t("scada.targetScreenMissing", { id: "(空)" }));
        return;
      }
      host.openPopup(code);
      return;
    }
    case "closePanel":
      host.closePanel();
      return;
    case "openUrl": {
      // 只允许站内路径：拦 //evil.com 这类协议相对地址与外站跳转
      const url = String(action.url ?? "").trim();
      if (!url) {
        ElMessage.error(t("scada.edEventUrlMissing"));
        return;
      }
      if (!url.startsWith("/") || url.startsWith("//")) {
        ElMessage.error(t("scada.edEventUrlInvalid"));
        return;
      }
      await router.push(url);
      return;
    }
    default:
      ElMessage.warning(`未知动作：${String((action as ScadaAction).type)}`);
  }
}

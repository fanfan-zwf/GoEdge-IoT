<!--
  日期 2026-12-20
  作者：范范zwf
  作用：【编辑地图】绑定结果值编辑器：颜色/数值/布尔/枚举/文本 + 地图专属几何类型（坐标/点/坐标串/范围/对象）。
-->
<template>
  <!-- 颜色：取色器 -->
  <el-color-picker v-if="kind === 'color'" :model-value="textValue" size="small" @change="onColorChange" />
  <!-- 数值：无箭头数字框（清空回写空串，不伪装成 0） -->
  <el-input-number
    v-else-if="kind === 'number'"
    :model-value="numberValue"
    :controls="false"
    size="small"
    class="mve-number"
    :placeholder="placeholder"
    @update:model-value="onNumberInput"
    @change="emit('commit')"
  />
  <!-- 布尔：开关 -->
  <el-switch v-else-if="kind === 'boolean'" :model-value="boolValue" size="small" @update:model-value="onBoolChange" />
  <!-- 枚举：可输入可选的短下拉（线型等） -->
  <el-select
    v-else-if="kind === 'enum'"
    :model-value="textValue"
    size="small"
    filterable
    allow-create
    default-first-option
    class="mve-select"
    @update:model-value="onTextInput"
    @change="emit('commit')"
  >
    <el-option v-for="item in enumOptions" :key="item.value" :label="item.label" :value="item.value" />
  </el-select>
  <!-- 文本 / 几何 / 对象：普通输入框，失焦时统一解析（几何类允许 JSON 或逗号文本） -->
  <el-input
    v-else
    :model-value="draft ?? textValue"
    size="small"
    :placeholder="placeholder || kindHint"
    @update:model-value="onDraftInput"
    @change="onDraftCommit"
  />
</template>

<script setup lang="ts">
/**
 * 绑定结果值编辑器（地图版）。
 *
 * 与 2D 的 ValueEditor 的区别：多了四种几何目标类型，
 * 它们都以「文本」形态编辑，失焦时再解析成 JSON 值：
 *   lnglat → [lng,lat]；point → [x,y]；array → [[lng,lat],…]；
 *   bounds → [[w,s],[e,n]]（也接受 {west,south,east,north}）；object → 任意 JSON 对象。
 * 解析失败不吞掉用户输入：原样写回字符串，由保存/发布校验给出具体错误。
 */
import { computed, ref, watch } from "vue";
import type { MapOverlayType, MapTargetType } from "../../types";
import { mapPropMetaOf } from "../../prop-meta";
import { normalizeBounds, normalizeLngLat, normalizeLngLats, normalizePoint } from "../../runtime/overlay";

const props = defineProps<{
  modelValue: unknown;
  targetType: MapTargetType;
  /** 用于查枚举合法值与输入提示 */
  overlayType: MapOverlayType;
  prop: string;
  placeholder?: string;
}>();

const emit = defineEmits<{
  "update:modelValue": [value: unknown];
  commit: [];
}>();

/** 控件种类：前五种与 2D 一致，几何/对象统一走文本框 */
const kind = computed<"color" | "number" | "boolean" | "enum" | "text">(() => {
  if (props.targetType === "color") return "color";
  if (props.targetType === "number") return "number";
  if (props.targetType === "boolean") return "boolean";
  if (props.targetType === "enum") return "enum";
  return "text";
});

/** 几何/对象类的输入提示 */
const kindHint = computed(() => {
  switch (props.targetType) {
    case "lnglat":
      return "经度, 纬度 或 [lng,lat]";
    case "point":
      return "x, y 或 [x,y]";
    case "array":
      return "[[lng,lat],[lng,lat],…]";
    case "bounds":
      return "[[西,南],[东,北]] 或 {west,south,east,north}";
    case "object":
      return "JSON 对象";
    default:
      return "";
  }
});

/** 枚举选项：来自 prop-meta 白名单（线型等），未登记时允许自由输入 */
const enumOptions = computed(() => {
  const values = mapPropMetaOf(props.overlayType, props.prop)?.enumValues ?? [];
  return values.map(value => ({ label: value === "solid" ? "实线" : value === "dashed" ? "虚线" : value, value }));
});

/** 文本形态的值：几何类统一转成可读文本 */
const textValue = computed(() => {
  const value = props.modelValue;
  if (value === undefined || value === null) return "";
  if (typeof value === "object") {
    try {
      return JSON.stringify(value);
    } catch {
      return "";
    }
  }
  return String(value);
});

const numberValue = computed<number | undefined>(() => {
  if (props.modelValue === undefined || props.modelValue === null || props.modelValue === "") return undefined;
  const num = Number(props.modelValue);
  return Number.isFinite(num) ? num : undefined;
});

const boolValue = computed(() => {
  if (props.modelValue === true) return true;
  const text = String(props.modelValue ?? "")
    .trim()
    .toLowerCase();
  return text === "true" || text === "1";
});

/** 文本草稿：键入期间保留原文（否则几何 JSON 打一半就被解析回写） */
const draft = ref<string | null>(null);

// 切换属性/目标类型时丢掉草稿，避免旧文本盖住新值
watch(
  () => [props.prop, props.targetType, props.overlayType],
  () => {
    draft.value = null;
  }
);

function onTextInput(value: string | number): void {
  emit("update:modelValue", String(value ?? ""));
}

function onColorChange(value: string | null): void {
  emit("update:modelValue", value ?? "");
  emit("commit");
}

function onNumberInput(value: number | undefined | null): void {
  if (value === undefined || value === null) {
    emit("update:modelValue", "");
    return;
  }
  const num = Number(value);
  emit("update:modelValue", Number.isFinite(num) ? num : "");
}

function onBoolChange(value: string | number | boolean): void {
  emit("update:modelValue", !!value);
  emit("commit");
}

function onDraftInput(value: string | number): void {
  draft.value = String(value ?? "");
}

/** 把逗号文本解析成数字数组（支持 "1,2" 与 "[1,2]"） */
function parseNumbers(text: string): number[] {
  const body = text.trim().replace(/^\[/, "").replace(/\]$/, "");
  if (!body.trim()) return [];
  return body
    .split(/[,，\s]+/)
    .map(item => item.trim())
    .filter(Boolean)
    .map(Number)
    .filter(num => Number.isFinite(num));
}

/** 失焦/回车：按目标类型解析并写回（解析失败保留原文，交给校验提示） */
function onDraftCommit(): void {
  if (draft.value === null) {
    emit("commit");
    return;
  }
  const text = draft.value.trim();
  draft.value = null;
  if (!text) {
    emit("update:modelValue", "");
    emit("commit");
    return;
  }

  let parsed: unknown = text;
  try {
    switch (props.targetType) {
      case "lnglat": {
        const pair = normalizeLngLat(text.trim().startsWith("[") ? JSON.parse(text) : parseNumbers(text));
        parsed = pair ?? text;
        break;
      }
      case "point": {
        const pair = normalizePoint(text.trim().startsWith("[") ? JSON.parse(text) : parseNumbers(text));
        parsed = pair ?? text;
        break;
      }
      case "array": {
        const list = normalizeLngLats(JSON.parse(text));
        parsed = list ?? text;
        break;
      }
      case "bounds": {
        const raw = text.trim().startsWith("{") ? JSON.parse(text) : { bounds: JSON.parse(text) };
        const bounds = normalizeBounds((raw as any)?.bounds ?? raw);
        parsed = bounds
          ? [
              [bounds.west, bounds.south],
              [bounds.east, bounds.north]
            ]
          : text;
        break;
      }
      case "object": {
        const value = JSON.parse(text);
        parsed = value && typeof value === "object" && !Array.isArray(value) ? value : text;
        break;
      }
      case "number": {
        const num = Number(text);
        parsed = Number.isFinite(num) ? num : text;
        break;
      }
      case "boolean": {
        const lower = text.toLowerCase();
        parsed = lower === "true" || lower === "1" ? true : lower === "false" || lower === "0" ? false : text;
        break;
      }
      default:
        parsed = text;
    }
  } catch {
    parsed = text;
  }
  emit("update:modelValue", parsed);
  emit("commit");
}
</script>

<style scoped lang="scss">
/* 数值框与下拉占满面板宽度 */
.mve-number,
.mve-select {
  width: 100%;
}
</style>

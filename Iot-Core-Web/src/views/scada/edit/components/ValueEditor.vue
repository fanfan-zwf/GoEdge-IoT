<!--
  日期 2026-11-29
  作者：范范zwf
  作用：【编辑组态】通用属性值编辑器：按目标类型分发颜色/数值/布尔/枚举/文本控件
-->
<template>
  <!-- 按目标类型切换控件：颜色用取色器 -->
  <el-color-picker
    v-if="kind === 'color'"
    :model-value="textValue"
    size="small"
    @change="onColorChange"
  />
  <!-- 数值用数字输入框（无上下箭头） -->
  <el-input-number
    v-else-if="kind === 'number'"
    :model-value="numberValue"
    :controls="false"
    size="small"
    class="value-number"
    :placeholder="placeholder"
    @update:model-value="onNumberInput"
    @change="onNumberChange"
  />
  <!-- 布尔用开关 -->
  <el-switch
    v-else-if="kind === 'boolean'"
    :model-value="boolValue"
    size="small"
    @update:model-value="onBoolChange"
  />
  <!-- 枚举用可搜索下拉（允许输入未登记的新值） -->
  <el-select
    v-else-if="kind === 'enum'"
    :model-value="textValue"
    size="small"
    filterable
    allow-create
    default-first-option
    class="value-select"
    @update:model-value="onTextInput"
    @change="onTextChange"
  >
    <el-option v-for="item in enumOptions" :key="item.value" :label="item.label" :value="item.value" />
  </el-select>
  <!-- 其余情况（文本/数值框文字）用普通输入框 -->
  <el-input
    v-else
    :model-value="textValue"
    size="small"
    :placeholder="placeholder"
    @update:model-value="onTextInput"
    @change="onTextChange"
  />
</template>

<script setup lang="ts">
/**
 * 绑定结果值编辑器：按 targetType 换控件（颜色/数值/布尔/枚举/文本）。
 *
 * 两个事件分开：
 *   · update:modelValue —— 每次键入都发，父组件即时预览；
 *   · commit —— 失焦/选中/开关落定时发，父组件用它在历史栈压一条。
 */
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import type { BindingValue, PropValueType } from "../../types/view-config";
import { PROP_META, enumLabelKey } from "../../utils/prop-meta";

const props = defineProps<{
  modelValue: BindingValue;
  targetType: PropValueType;
  /** 用于查枚举合法值；prop 为 text 时永远走文本框 */
  prop: string;
  placeholder?: string;
}>();

const emit = defineEmits<{
  "update:modelValue": [value: BindingValue];
  commit: [];
}>();

const { t, te } = useI18n();

/** 根据 targetType（及特殊属性 text）决定用哪种控件 */
const kind = computed<"color" | "number" | "boolean" | "enum" | "text">(() => {
  if (props.prop === "text") return "text";
  if (props.targetType === "color") return "color";
  if (props.targetType === "number") return "number";
  if (props.targetType === "boolean") return "boolean";
  if (props.targetType === "enum-svg") return "enum";
  return "text";
});

/** 枚举下拉：label 走语言包，未登记翻译的取值（SVG 通用术语）直接展示原值 */
const enumOptions = computed(() =>
  (PROP_META[props.prop]?.enumValues ?? []).map(value => {
    const key = enumLabelKey(props.prop, value);
    return { label: te(key) ? t(key) : value, value };
  })
);

/** 文本形式的值：null/undefined 统一显示为空串 */
const textValue = computed(() => (props.modelValue === undefined || props.modelValue === null ? "" : String(props.modelValue)));

/** 空值不伪装成 0：留空时输入框保持空，用户才能看出“未填兜底值” */
const numberValue = computed<number | undefined>(() => {
  if (props.modelValue === undefined || props.modelValue === null || props.modelValue === "") return undefined;
  const num = Number(props.modelValue);
  return Number.isFinite(num) ? num : undefined;
});

/** 布尔显示：兼容 true / True / 1 等写法，避免历史数据大小写不一致时开关误判 */
const boolValue = computed(() => {
  if (props.modelValue === true) return true;
  const text = String(props.modelValue ?? "").trim().toLowerCase();
  return text === "true" || text === "1";
});

/** 文本输入：每次键入都向上抛出（父组件可即时预览） */
function onTextInput(value: string | number): void {
  emit("update:modelValue", String(value ?? ""));
}

/** 文本落定（失焦/回车）：通知父组件压一条历史 */
function onTextChange(): void {
  emit("commit");
}

/** 数值输入：非法/空值回写空串，不伪装成 0 */
function onNumberInput(value: number | undefined | null): void {
  // 清空输入框时回写空串（而不是 0），与“兜底值默认为空”保持一致
  if (value === undefined || value === null) {
    emit("update:modelValue", "");
    return;
  }
  const num = Number(value);
  emit("update:modelValue", Number.isFinite(num) ? num : "");
}

/** 数值落定：通知父组件压历史 */
function onNumberChange(): void {
  emit("commit");
}

/** 布尔开关切换：写入新值并立即提交 */
function onBoolChange(value: string | number | boolean): void {
  emit("update:modelValue", !!value);
  emit("commit");
}

/** 颜色选择：写入新颜色并立即提交 */
function onColorChange(value: string | null): void {
  emit("update:modelValue", value ?? "");
  emit("commit");
}
</script>

<style scoped lang="scss">
/* 数值框与下拉占满面板宽度 */
.value-number,
.value-select {
  width: 100%;
}
</style>

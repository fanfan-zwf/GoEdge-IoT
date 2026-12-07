<!--
  日期 2026-11-29
  作者：范范zwf
  作用：【编辑组态】图元静态属性面板：按图元类型展示可编辑属性
-->
<template>
  <!-- 静态属性面板：选中单个图元时展示其可编辑属性 -->
  <div class="property-panel">
    <!-- 未选中任何图元 -->
    <el-empty v-if="!info.baseId" :image-size="48" :description="t('scada.edNoSelection')" />
    <!-- 多选时不提供逐属性编辑，仅提示数量 -->
    <el-alert v-else-if="isMulti" :title="t('scada.edMultiSelected', { n: info.ids.length })" type="info" :closable="false" show-icon />
    <template v-else-if="info.type">
      <!-- 面板头部：图元类型标签 + 元素 uid -->
      <div class="pp-head">
        <el-tag size="small" effect="plain">{{ TYPE_LABEL[info.type] }}</el-tag>
        <span class="pp-id">{{ info.baseId }}</span>
      </div>

      <!-- 标题/文本内容输入（背景图元不显示） -->
      <div v-if="!info.isBackground" class="pp-row">
        <label class="pp-label">{{ t("scada.edTitle") }}</label>
        <el-input
          :model-value="info.title"
          size="small"
          maxlength="40"
          @update:model-value="value => emit('title', String(value ?? ''), false)"
          @change="value => emit('title', String(value ?? ''), true)"
        />
      </div>

      <!-- 属性行：字段列表由 PANEL_FIELDS / PROP_META 驱动，一行一个属性 -->
      <div v-for="meta in fields" :key="meta.prop" class="pp-row">
        <label class="pp-label" :title="meta.prop">{{ meta.label }}</label>

        <!-- 图片地址属性：用预览+选图器 -->
        <ImagePicker
          v-if="meta.prop === 'href'"
          :model-value="current('href')"
          @update:model-value="value => emit('attr', 'href', value, false)"
          @commit="emit('commit')"
        />

        <!-- 颜色类属性：取色器 + 手填文本框（兼容 none / url(#渐变)） -->
        <div v-else-if="meta.type === 'paint'" class="pp-paint">
          <el-color-picker
            :model-value="paintColor(meta.prop)"
            size="small"
            @change="value => emit('attr', meta.prop, value ?? '', true)"
          />
          <el-input
            :model-value="current(meta.prop)"
            size="small"
            placeholder="#ffffff / none"
            @change="value => emit('attr', meta.prop, String(value ?? ''), true)"
          />
        </div>

        <!-- 枚举属性：下拉选择（可搜索、可新建） -->
        <el-select
          v-else-if="meta.type === 'enum'"
          :model-value="current(meta.prop)"
          size="small"
          filterable
          allow-create
          default-first-option
          class="pp-control"
          @change="value => emit('attr', meta.prop, String(value ?? ''), true)"
        >
          <el-option v-for="item in enumOptions(meta.prop)" :key="item.value" :label="item.label" :value="item.value" />
        </el-select>

        <!-- 长度/数值属性：数字输入框（透明度步长 0.1、范围 0~1） -->
        <el-input-number
          v-else-if="meta.type === 'length' || meta.type === 'number'"
          :model-value="numberValue(meta.prop)"
          :controls="false"
          :step="isOpacityProp(meta.prop) ? 0.1 : 1"
          :min="isOpacityProp(meta.prop) ? 0 : undefined"
          :max="isOpacityProp(meta.prop) ? 1 : undefined"
          size="small"
          class="pp-control"
          @change="value => emit('attr', meta.prop, String(value ?? 0), true)"
        />

        <!-- 点集/路径数据：多行文本编辑 -->
        <el-input
          v-else-if="meta.type === 'points' || meta.type === 'pathData'"
          :model-value="current(meta.prop)"
          type="textarea"
          :rows="2"
          size="small"
          @change="value => emit('attr', meta.prop, String(value ?? ''), true)"
        />

        <!-- 其余属性：普通文本框 -->
        <el-input
          v-else
          :model-value="current(meta.prop)"
          size="small"
          @update:model-value="value => emit('attr', meta.prop, String(value ?? ''), false)"
          @change="value => emit('attr', meta.prop, String(value ?? ''), true)"
        />
      </div>

      <!-- 背景图元提示：尺寸随画布参数走 -->
      <div v-if="info.isBackground" class="pp-hint">{{ t("scada.edBackgroundHint") }}</div>
    </template>
  </div>
</template>

<script setup lang="ts">
/**
 * 静态属性面板（文档 §9.8）。
 *
 * 字段名来自 utils/prop-meta 的 PANEL_FIELDS，标签与控件类型也由 PROP_META 决定，
 * 这里不维护第二份字段表。属性缺失时回落到 factory 的默认值，保证输入框不会一片空。
 *
 * 它被放在 BindingPanel 顶部作为可折叠区块（一个面板同时管"静态值"与"绑定开关"），
 * 不再单独占一列，避免右侧堆成三栏。
 */
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import type { ElementType } from "../../types/view-config";
import { PANEL_FIELDS, PROP_META, enumLabelKey, type PropMeta } from "../../utils/prop-meta";
import { SHAPE_DEFAULTS, isShapeType } from "../factory";
import type { SelectionInfo } from "../canvas";
import ImagePicker from "./ImagePicker.vue";

const props = defineProps<{ info: SelectionInfo }>();

const emit = defineEmits<{
  attr: [prop: string, value: string, commit: boolean];
  title: [value: string, commit: boolean];
  commit: [];
}>();

const { t, te } = useI18n();

/** 图元类型 → 中文名，用于面板头部标签 */
const TYPE_LABEL: Record<ElementType, string> = {
  rect: "矩形",
  circle: "圆",
  ellipse: "椭圆",
  line: "直线",
  polyline: "折线",
  polygon: "多边形",
  path: "路径",
  text: "文本",
  image: "图片",
  group: "分组"
};

/** 是否多选（多选时不展示属性编辑） */
const isMulti = computed(() => props.info.ids.length > 1);

/** 背景图元只开放填充色：尺寸由 stage 决定，改宽高会与画布参数打架 */
const fields = computed<PropMeta[]>(() => {
  const type = props.info.type;
  if (!type) return [];
  const keys = props.info.isBackground ? ["fill"] : (PANEL_FIELDS[type] ?? []);
  return keys.map(prop => PROP_META[prop]).filter((meta): meta is PropMeta => !!meta);
});

/** 透明度类属性：SVG 取值 0~1，缺失时按 1（不透明）渲染 */
function isOpacityProp(prop: string): boolean {
  return prop === "opacity" || prop === "fill-opacity" || prop === "stroke-opacity";
}

/** 取该图元新建时的默认属性值（输入框为空时充当兜底） */
function defaultOf(prop: string): string {
  // SVG 属性缺失时的渲染语义：透明度按 1（完全不透明）画。
  // 若跟着 numberValue 落成 0，会出现“输入框显示 0、图元却正常显示”的假象。
  if (isOpacityProp(prop)) return "1";
  const type = props.info.type;
  if (!type || !isShapeType(type)) return "";
  return SHAPE_DEFAULTS[type]?.[prop] ?? "";
}

/** 读属性当前值：优先 DOM 实际值，其次新建默认值，最后枚举首项 */
function current(prop: string): string {
  const raw = props.info.attrs[prop];
  if (raw !== undefined && raw !== null && raw !== "") return raw;
  const fallback = defaultOf(prop);
  if (fallback) return fallback;
  // 枚举属性在 SVG 上还没有该属性时，下拉默认停在第一个选项，避免空白
  const meta = PROP_META[prop];
  if (meta?.type === "enum") return meta.enumValues?.[0] ?? "";
  return "";
}

/** 枚举下拉：label 走语言包，未登记翻译的取值（SVG 通用术语）直接展示原值 */
function enumOptions(prop: string) {
  return (PROP_META[prop]?.enumValues ?? []).map(value => {
    const key = enumLabelKey(prop, value);
    return { label: te(key) ? t(key) : value, value };
  });
}

/** 数值属性当前值（非法值归 0） */
function numberValue(prop: string): number {
  const num = Number(current(prop));
  return Number.isFinite(num) ? num : 0;
}

/** 颜色选择器只认颜色，none / url(#…) 这类 paint 值不喂给它 */
function paintColor(prop: string): string {
  const value = current(prop);
  return /^#|^rgb/i.test(value) ? value : "#ffffff";
}
</script>

<style scoped lang="scss">
/* 属性面板容器 */
.property-panel {
  padding: 4px 0;
}

/* 面板头部：类型标签 + uid */
.pp-head {
  display: flex;
  gap: 8px;
  align-items: center;
  margin-bottom: 8px;
}

/* 图元 uid：等宽字体、超长省略 */
.pp-id {
  overflow: hidden;
  font-family: var(--el-font-family-mono, monospace);
  font-size: 11px;
  color: var(--el-text-color-secondary);
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 一行属性：标签 + 控件 */
.pp-row {
  display: flex;
  gap: 8px;
  align-items: center;
  margin-bottom: 6px;
}

/* 属性名标签：固定宽、右对齐 */
.pp-label {
  flex: 0 0 84px;
  overflow: hidden;
  font-size: 12px;
  color: var(--el-text-color-regular);
  text-align: right;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 占满剩余宽度的控件 */
.pp-control {
  flex: 1;
  min-width: 0;
}

/* 颜色行：取色器 + 文本框 */
.pp-paint {
  display: flex;
  flex: 1;
  gap: 6px;
  align-items: center;
  min-width: 0;
}

/* 底部提示文字 */
.pp-hint {
  margin-top: 4px;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
</style>

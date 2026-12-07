<!--
  日期 2026-11-29
  作者：范范zwf
  作用：【编辑组态】画布宿主组件：承载 canvas.ts 内核、缩放适配、辅助层
-->
<template>
  <!-- 画布外层：SVG 宿主 + 右下角缩放条 -->
  <div class="svg-canvas">
    <!-- 画布宿主角：ScadaCanvas 实例把 SVG 渲染到这个 div 里 -->
    <div ref="hostRef" class="canvas-viewport" />
    <!-- 缩放控制条：缩小 / 当前百分比 / 放大 / 适应窗口 -->
    <div class="canvas-zoombar">
      <el-button size="small" text :icon="ZoomOut" :title="t('scada.edZoomOut')" @click="zoomBy(1 / 1.2)" />
      <span class="zoom-value">{{ Math.round(zoom * 100) }}%</span>
      <el-button size="small" text :icon="ZoomIn" :title="t('scada.edZoomIn')" @click="zoomBy(1.2)" />
      <el-divider direction="vertical" />
      <el-button size="small" text :icon="FullScreen" :title="t('scada.canvasFit')" @click="fit" />
    </div>
  </div>
</template>

<script setup lang="ts">
/**
 * 画布容器：ScadaCanvas 只认一个 DOM 宿主，这里负责它的生老病死与缩放条。
 *
 * 钩子在这里统一接管再冒泡给页面，避免"页面与组件各 setHooks 一次、后一次覆盖前一次"。
 */
import { onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { FullScreen, ZoomIn, ZoomOut } from "@element-plus/icons-vue";
import { ScadaCanvas } from "../canvas";
import type { SelectionInfo } from "../canvas";

const props = defineProps<{
  gridVisible: boolean;
  gridSize: number;
}>();

const emit = defineEmits<{
  ready: [instance: ScadaCanvas];
  selection: [info: SelectionInfo];
  commit: [label: string];
  change: [];
  zoom: [value: number];
  remove: [ids: string[]];
  duplicate: [copies: Array<{ from: string; to: string }>];
  background: [color: string];
}>();

const { t } = useI18n();
/** SVG 宿主元素（画布实例挂载点） */
const hostRef = ref<HTMLElement>();
/** 当前缩放倍率（1 = 100%），与画布内部保持同步 */
const zoom = ref(1);
/** 画布内核实例（非响应式，避免被 Vue 代理） */
let canvas: ScadaCanvas | null = null;

/** 初始化：创建画布实例、挂上全部钩子、应用初始网格 */
onMounted(() => {
  if (!hostRef.value) return;
  const instance = new ScadaCanvas(hostRef.value);
  instance.setHooks({
    onSelectionChange: info => emit("selection", info),
    onCommit: label => emit("commit", label),
    onChange: () => emit("change"),
    onZoomChange: value => {
      zoom.value = value;
      emit("zoom", value);
    },
    onRemove: ids => emit("remove", ids),
    onDuplicate: copies => emit("duplicate", copies),
    onBackgroundColor: color => emit("background", color)
  });
  instance.setGrid(props.gridSize, props.gridVisible);
  zoom.value = instance.zoomLevel;
  canvas = instance;
  emit("ready", instance);
});

/** 卸载画布：解绑 DOM 事件与内部实例 */
onBeforeUnmount(() => {
  canvas?.destroy();
  canvas = null;
});

/** 网格开关/尺寸变化时实时应用到画布 */
watch(
  () => [props.gridVisible, props.gridSize] as const,
  ([visible, size]) => canvas?.setGrid(size, visible)
);

/** 按倍率缩放（相对当前比例） */
function zoomBy(factor: number): void {
  if (!canvas) return;
  canvas.setZoom(canvas.zoomLevel * factor);
}

/** 适应窗口：根据视口尺寸自动定缩放比 */
function fit(): void {
  canvas?.fit();
}

/** 页面用它取实例（加载画面、导出 SVG） */
function getCanvas(): ScadaCanvas | null {
  return canvas;
}

defineExpose({ getCanvas });
</script>

<style scoped lang="scss">
/* 画布外层：相对定位，供缩放条绝对定位 */
.svg-canvas {
  position: relative;
  display: flex;
  flex: 1;
  min-height: 0;
  min-width: 0;
}

/* 画布可视区：滚动 + 阴影像素底纹背景 */
.canvas-viewport {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 24px;
  background:
    linear-gradient(45deg, #f2f4f8 25%, transparent 25%) -8px 0/16px 16px,
    linear-gradient(-45deg, #f2f4f8 25%, transparent 25%) -8px 0/16px 16px,
    linear-gradient(45deg, transparent 75%, #f2f4f8 75%) -8px 0/16px 16px,
    linear-gradient(-45deg, transparent 75%, #f2f4f8 75%) -8px 0/16px 16px,
    #fafbfd;

  :deep(svg) {
    display: block;
    touch-action: none;
    user-select: none;
    background: #ffffff;
    box-shadow: 0 1px 8px rgb(31 45 61 / 12%);
  }

  &.is-pan {
    cursor: grab;
  }

  &.is-panning {
    cursor: grabbing;
  }
}

/* 右下角缩放条 */
.canvas-zoombar {
  position: absolute;
  right: 16px;
  bottom: 16px;
  display: flex;
  align-items: center;
  gap: 2px;
  padding: 2px 6px;
  background: rgb(255 255 255 / 92%);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 6px;
  box-shadow: 0 2px 8px rgb(31 45 61 / 10%);

  .zoom-value {
    min-width: 44px;
    font-size: 12px;
    color: var(--el-text-color-regular);
    text-align: center;
  }
}
</style>

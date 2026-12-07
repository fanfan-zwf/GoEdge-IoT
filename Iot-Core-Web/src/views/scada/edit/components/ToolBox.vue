<!--
  日期 2026-11-29
  作者：范范zwf
  作用：【编辑组态】左侧图元工具箱：八种基础图元的添加按钮
-->
<template>
  <!-- 工具箱侧边栏：纵向排列八种基础图形的按钮 -->
  <aside class="toolbox">
    <!-- 栏目标题 -->
    <div class="toolbox-title">{{ t("scada.edToolbox") }}</div>
    <!-- 每个按钮对应一种图元：点击后由父组件在画布中心落下该图元 -->
    <button
      v-for="item in SHAPE_TYPES"
      :key="item"
      type="button"
      class="toolbox-item"
      :title="t(ITEM_LABEL[item])"
      @click="emit('add', item)"
    >
      <!-- 按钮图标：用内联 SVG 画出每种图元的轮廓预览 -->
      <svg viewBox="0 0 32 32" class="toolbox-icon" aria-hidden="true">
        <!-- 矩形 -->
        <rect v-if="item === 'rect'" x="6" y="10" width="20" height="12" />
        <!-- 圆 -->
        <circle v-else-if="item === 'circle'" cx="16" cy="16" r="8" />
        <!-- 椭圆 -->
        <ellipse v-else-if="item === 'ellipse'" cx="16" cy="16" rx="11" ry="7" />
        <!-- 直线 -->
        <line v-else-if="item === 'line'" x1="6" y1="24" x2="26" y2="8" />
        <!-- 折线 -->
        <polyline v-else-if="item === 'polyline'" points="5,22 13,10 21,20 27,12" />
        <!-- 多边形 -->
        <polygon v-else-if="item === 'polygon'" points="16,6 27,26 5,26" class="filled" />
        <!-- 文本 -->
        <text v-else-if="item === 'text'" x="9" y="23" font-size="15" fill="currentColor" stroke="none">T</text>
        <!-- 图片：画一个带山与太阳的相框图标 -->
        <template v-else>
          <rect x="6" y="8" width="20" height="16" rx="2" />
          <circle cx="12" cy="14" r="1.8" />
          <path d="M8 22l6-6 4 4 3-3 3 5z" />
        </template>
      </svg>
      <!-- 图元名称（随语言切换） -->
      <span class="toolbox-label">{{ t(ITEM_LABEL[item]) }}</span>
    </button>
  </aside>
</template>

<script setup lang="ts">
/**
 * 图元工具箱：只有八种基础图元（文档 §9.2 / §1.4），没有复合图元库。
 * 点一下就在画布左上角 (0,0) 落一个默认尺寸的图元，尺寸与配色见 factory.ts。
 */
import { useI18n } from "vue-i18n";
import { SHAPE_TYPES, type ShapeType } from "../factory";

const emit = defineEmits<{ add: [type: ShapeType] }>();
const { t } = useI18n();

/** 图元类型 → i18n 文案 key 的映射表 */
const ITEM_LABEL: Record<ShapeType, string> = {
  rect: "scada.edShapeRect",
  circle: "scada.edShapeCircle",
  ellipse: "scada.edShapeEllipse",
  line: "scada.edShapeLine",
  polyline: "scada.edShapePolyline",
  polygon: "scada.edShapePolygon",
  text: "scada.edShapeText",
  image: "scada.edShapeImage"
};
</script>

<style scoped lang="scss">
/* 工具箱容器：纵向排列、内部可滚动，右侧分割线 */
.toolbox {
  display: flex;
  width: 100%;
  height: 100%;
  flex-direction: column;
  gap: 4px;
  padding: 8px 6px;
  overflow-y: auto;
  background: var(--el-bg-color-overlay);
  border-right: 1px solid var(--el-border-color-lighter);
}

/* 栏目小标题 */
.toolbox-title {
  padding: 2px 0 6px;
  font-size: 12px;
  color: var(--el-text-color-secondary);
  text-align: center;
}

/* 单个图元按钮：纵向图标+文字，悬浮高亮 */
.toolbox-item {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
  padding: 6px 2px;
  color: var(--el-text-color-regular);
  cursor: pointer;
  background: transparent;
  border: 1px solid transparent;
  border-radius: 6px;
  transition: all 0.15s;

  &:hover {
    color: var(--el-color-primary);
    background: var(--el-color-primary-light-9);
    border-color: var(--el-color-primary-light-7);
  }

  .toolbox-icon {
    width: 30px;
    height: 30px;
    overflow: visible;
    fill: none;
    stroke: currentcolor;
    stroke-width: 2;
    stroke-linejoin: round;
    stroke-linecap: round;

    .filled {
      fill: currentcolor;
      fill-opacity: 0.16;
    }
  }

  .toolbox-label {
    font-size: 12px;
    line-height: 1.2;
  }
}
</style>

<!--
  日期 2026-11-29
  作者：范范zwf
  作用：【编辑组态】画布操作栏：撤销重做、对齐、等距、层级、缩放、网格
-->
<template>
  <!-- 画布操作栏：按功能分组的按钮群，整体可换行 -->
  <div class="editor-toolbar">
    <!-- 撤销 / 重做：hover 显示将撤销/重做的操作名 -->
    <el-button-group class="tb-group">
      <el-tooltip :content="undoTip" placement="bottom" :disabled="!canUndo">
        <el-button size="small" :icon="RefreshLeft" :disabled="!canUndo" @click="emit('undo')" />
      </el-tooltip>
      <el-tooltip :content="redoTip" placement="bottom" :disabled="!canRedo">
        <el-button size="small" :icon="RefreshRight" :disabled="!canRedo" @click="emit('redo')" />
      </el-tooltip>
    </el-button-group>

    <el-divider direction="vertical" />

    <!-- 对齐：至少选中两个图元才可用（左/水平居中/右/顶/垂直居中/底） -->
    <el-button-group class="tb-group">
      <el-tooltip v-for="item in ALIGNS" :key="item.mode" :content="t(item.label)" placement="bottom">
        <el-button size="small" :icon="item.icon" :disabled="!multi" @click="emit('align', item.mode)" />
      </el-tooltip>
    </el-button-group>

    <!-- 尺寸：至少选中两个图元才可用（等宽/等高） -->
    <el-button-group class="tb-group">
      <el-tooltip v-for="item in SIZES" :key="item.mode" :content="t(item.label)" placement="bottom">
        <el-button size="small" :icon="item.icon" :disabled="!multi" @click="emit('size', item.mode)" />
      </el-tooltip>
    </el-button-group>

    <!-- 等距分布：至少选中三个图元才可用（水平/垂直） -->
    <el-button-group class="tb-group">
      <el-tooltip v-for="item in DISTRIBUTES" :key="item.mode" :content="t(item.label)" placement="bottom">
        <el-button size="small" :icon="item.icon" :disabled="!triple" @click="emit('distribute', item.mode)" />
      </el-tooltip>
    </el-button-group>

    <el-divider direction="vertical" />

    <!-- 层级：置顶 / 上移一层 / 下移一层 / 置底 -->
    <el-button-group class="tb-group">
      <el-tooltip :content="t('scada.edOrderFront')" placement="bottom">
        <el-button size="small" :icon="TbStackFront" :disabled="!hasSelection" @click="emit('order', 'front')" />
      </el-tooltip>
      <el-tooltip :content="t('scada.edOrderForward')" placement="bottom">
        <el-button size="small" :icon="TbArrowUp" :disabled="!hasSelection" @click="emit('order', 'forward')" />
      </el-tooltip>
      <el-tooltip :content="t('scada.edOrderBackward')" placement="bottom">
        <el-button size="small" :icon="TbArrowDown" :disabled="!hasSelection" @click="emit('order', 'backward')" />
      </el-tooltip>
      <el-tooltip :content="t('scada.edOrderBack')" placement="bottom">
        <el-button size="small" :icon="TbStackBack" :disabled="!hasSelection" @click="emit('order', 'back')" />
      </el-tooltip>
    </el-button-group>

    <el-divider direction="vertical" />

    <!-- 剪贴板与删除：复制 / 粘贴 / 原地克隆 / 删除选中 -->
    <el-button-group class="tb-group">
      <el-tooltip :content="t('scada.edCopy')" placement="bottom">
        <el-button size="small" :icon="CopyDocument" :disabled="!hasSelection" @click="emit('copy')" />
      </el-tooltip>
      <el-tooltip :content="t('scada.edPaste')" placement="bottom">
        <el-button size="small" :icon="TbClipboard" :disabled="!canPaste" @click="emit('paste')" />
      </el-tooltip>
      <el-tooltip :content="t('scada.edDuplicate')" placement="bottom">
        <el-button size="small" :icon="DocumentCopy" :disabled="!hasSelection" @click="emit('duplicate')" />
      </el-tooltip>
      <el-tooltip :content="t('scada.edRemove')" placement="bottom">
        <el-button size="small" type="danger" plain :icon="Delete" :disabled="!hasSelection" @click="emit('remove')" />
      </el-tooltip>
    </el-button-group>

    <!-- 全选 / 清空画布 -->
    <el-button-group class="tb-group">
      <el-tooltip :content="t('scada.edSelectAll')" placement="bottom">
        <el-button size="small" :icon="TbSelectAll" :disabled="!elementCount" @click="emit('selectAll')" />
      </el-tooltip>
      <el-tooltip :content="t('scada.edClear')" placement="bottom">
        <el-button size="small" plain type="warning" :icon="Brush" @click="emit('clear')" />
      </el-tooltip>
    </el-button-group>

    <!-- 右侧：网格显示开关 + 网格尺寸选择（关闭网格时尺寸不可选） -->
    <div class="tb-right">
      <el-checkbox :model-value="gridVisible" size="small" @update:model-value="value => emit('update:gridVisible', !!value)">
        {{ t("scada.edGrid") }}
      </el-checkbox>
      <el-select
        :model-value="gridSize"
        size="small"
        class="grid-size"
        :disabled="!gridVisible"
        @update:model-value="value => emit('update:gridSize', Number(value))"
      >
        <el-option v-for="size in GRID_SIZES" :key="size" :label="`${size}px`" :value="size" />
      </el-select>
    </div>
  </div>
</template>

<script setup lang="ts">
/**
 * 画布操作栏：撤销重做、对齐、等宽等高、等距、层级、复制粘贴删除、网格。
 * 文件类操作（保存/预览/发布/版本）在页面顶栏，不在这里重复。
 * 按钮只显示图标，文字说明统一放在悬浮提示里。
 */
import { computed, type Component } from "vue";
import { useI18n } from "vue-i18n";
import { Brush, CopyDocument, Delete, DocumentCopy, RefreshLeft, RefreshRight } from "@element-plus/icons-vue";
import TbAlignBottom from "~icons/tabler/layout-align-bottom";
import TbAlignCenter from "~icons/tabler/layout-align-center";
import TbAlignCenterMiddle from "~icons/tabler/align-box-center-middle";
import TbAlignLeft from "~icons/tabler/layout-align-left";
import TbAlignMiddle from "~icons/tabler/layout-align-middle";
import TbAlignRight from "~icons/tabler/layout-align-right";
import TbAlignTop from "~icons/tabler/layout-align-top";
import TbArrowDown from "~icons/tabler/arrow-down";
import TbArrowUp from "~icons/tabler/arrow-up";
import TbAutofitHeight from "~icons/tabler/arrow-autofit-height";
import TbAutofitWidth from "~icons/tabler/arrow-autofit-width";
import TbClipboard from "~icons/tabler/clipboard";
import TbDimensions from "~icons/tabler/dimensions";
import TbDistributeH from "~icons/tabler/layout-distribute-horizontal";
import TbDistributeV from "~icons/tabler/layout-distribute-vertical";
import TbSelectAll from "~icons/tabler/select-all";
import TbStackBack from "~icons/tabler/stack-back";
import TbStackFront from "~icons/tabler/stack-front";
import type { AlignMode, DistributeMode, SizeMode } from "../../utils/geometry";

const props = defineProps<{
  canUndo: boolean;
  canRedo: boolean;
  undoLabel: string;
  redoLabel: string;
  canPaste: boolean;
  selectionCount: number;
  elementCount: number;
  gridVisible: boolean;
  gridSize: number;
}>();

const emit = defineEmits<{
  undo: [];
  redo: [];
  align: [mode: AlignMode];
  size: [mode: SizeMode];
  distribute: [mode: DistributeMode];
  order: [op: "front" | "forward" | "backward" | "back"];
  copy: [];
  paste: [];
  duplicate: [];
  remove: [];
  selectAll: [];
  clear: [];
  "update:gridVisible": [value: boolean];
  "update:gridSize": [value: number];
}>();

const { t } = useI18n();

/** 对齐至少需选中 2 个图元 */
const multi = computed(() => props.selectionCount >= 2);
/** 等距分布至少需选中 3 个图元 */
const triple = computed(() => props.selectionCount >= 3);
/** 是否有选中（层级/剪贴板/删除类按钮的启用条件） */
const hasSelection = computed(() => props.selectionCount >= 1);
/** 撤销按钮提示：附上将撤销的操作名 */
const undoTip = computed(() => (props.undoLabel ? `${t("scada.edUndo")}：${props.undoLabel}` : t("scada.edUndo")));
/** 重做按钮提示：附上将重做的操作名 */
const redoTip = computed(() => (props.redoLabel ? `${t("scada.edRedo")}：${props.redoLabel}` : t("scada.edRedo")));

/** 可选网格尺寸（px） */
const GRID_SIZES = [5, 10, 20, 50];

/** 对齐方式配置：按钮图标 + i18n 提示 key */
const ALIGNS: Array<{ mode: AlignMode; icon: Component; label: string }> = [
  { mode: "left", icon: TbAlignLeft, label: "scada.edAlignLeft" },
  { mode: "hcenter", icon: TbAlignCenter, label: "scada.edAlignHCenter" },
  { mode: "right", icon: TbAlignRight, label: "scada.edAlignRight" },
  { mode: "top", icon: TbAlignTop, label: "scada.edAlignTop" },
  { mode: "vcenter", icon: TbAlignMiddle, label: "scada.edAlignVCenter" },
  { mode: "bottom", icon: TbAlignBottom, label: "scada.edAlignBottom" },
  { mode: "center", icon: TbAlignCenterMiddle, label: "scada.edAlignCenter" }
];

/** 尺寸均分方式：等宽 / 等高 / 等高等宽 */
const SIZES: Array<{ mode: SizeMode; icon: Component; label: string }> = [
  { mode: "equal-width", icon: TbAutofitWidth, label: "scada.edEqualWidth" },
  { mode: "equal-height", icon: TbAutofitHeight, label: "scada.edEqualHeight" },
  { mode: "equal-size", icon: TbDimensions, label: "scada.edEqualSize" }
];

/** 等距分布方式：水平 / 垂直 */
const DISTRIBUTES: Array<{ mode: DistributeMode; icon: Component; label: string }> = [
  { mode: "horizontal", icon: TbDistributeH, label: "scada.edDistributeH" },
  { mode: "vertical", icon: TbDistributeV, label: "scada.edDistributeV" }
];
</script>

<style scoped lang="scss">
/* 操作栏：横向排列、可换行，底部有分割线 */
.editor-toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  align-items: center;
  padding: 6px 10px;
  background: var(--el-bg-color-overlay);
  border-bottom: 1px solid var(--el-border-color-lighter);
}

/* 按钮分组不伸缩 */
.tb-group {
  flex: 0 0 auto;
}

/* 右侧网格设置：靠右对齐 */
.tb-right {
  display: flex;
  gap: 6px;
  align-items: center;
  margin-left: auto;
}

/* 网格尺寸下拉宽度 */
.grid-size {
  width: 82px;
}
</style>

<!--
  日期 2026-12-20
  作者：范范zwf
  作用：【编辑地图】左侧覆盖物树：按分组展示、选中、显隐、排序（上移/下移/拖拽）、删除。
-->
<template>
  <div class="overlay-tree">
    <!-- 头部：标题 + 总数 + 分组数 -->
    <div class="ot-head">
      <span class="ot-title">覆盖物</span>
      <el-tag size="small" type="info" effect="plain">{{ store.overlays.length }}</el-tag>
      <el-tag v-if="groups.length > 1" size="small" effect="plain">{{ groups.length }} 组</el-tag>
    </div>

    <!-- 分组列表：拖动行到另一行 = 调整绘制顺序（后画的压在上面） -->
    <div class="ot-body">
      <div v-for="group in groups" :key="group.name" class="ot-group">
        <!-- 分组名（未分组统一显示「默认分组」） -->
        <div class="ot-group-name">{{ group.name || "默认分组" }}</div>
        <div
          v-for="ov in group.list"
          :key="ov.overlayKey"
          class="ot-row"
          :class="{ active: ov.overlayKey === store.selectionKey, muted: !ov.visible }"
          draggable="true"
          :title="`${ov.overlayKey}${ov.displayZoom > 0 ? ` · 缩放≥${ov.displayZoom} 显示` : ''}`"
          @click="store.select(ov.overlayKey)"
          @dblclick="emit('focus', ov.overlayKey)"
          @dragstart="onDragStart(ov.overlayKey, $event)"
          @dragover.prevent
          @drop="onDrop(ov.overlayKey)"
        >
          <!-- 类型图标 + 名称 -->
          <span class="ot-type">{{ typeText(ov.overlayType) }}</span>
          <span class="ot-name">{{ ov.overlayName || ov.overlayKey }}</span>
          <!-- 绑定条数 / 缩放门槛（不占点击区域，纯提示） -->
          <el-tag v-if="ov.bindingCount" size="small" effect="plain" class="ot-bind">{{ ov.bindingCount }}</el-tag>
          <span v-if="ov.displayZoom > 0" class="ot-zoom">≥{{ ov.displayZoom }}</span>
          <!-- 显隐：运行期与编辑器同时生效（不删数据） -->
          <el-switch
            :model-value="ov.visible !== false"
            size="small"
            class="ot-eye"
            @click.stop
            @change="value => store.patchOverlay(ov.overlayKey, { visible: !!value })"
          />
          <!-- 删除：已落库的会进 deletedIds，保存时统一提交 -->
          <el-button link size="small" type="danger" class="ot-del" title="删除" @click.stop="remove(ov.overlayKey)">
            删除
          </el-button>
        </div>
      </div>

      <el-empty v-if="!store.overlays.length" :image-size="48" description="用上方工具在地图上绘制覆盖物" />
    </div>

    <!-- 底部：排序提示 -->
    <div class="ot-foot">
      <span>点击选中 · 双击定位</span>
      <span class="ot-order">
        <el-button link size="small" :disabled="!store.selectionKey" @click="store.moveOverlay(store.selectionKey, -1)">
          上移
        </el-button>
        <el-button link size="small" :disabled="!store.selectionKey" @click="store.moveOverlay(store.selectionKey, 1)">
          下移
        </el-button>
      </span>
    </div>
  </div>
</template>

<script setup lang="ts">
/**
 * 覆盖物树：数据直接读写 store（与 2D 编辑器的面板一致）。
 *
 * 排序语义：列表顺序 = sortOrder。拖动/上移下移都会重排并标脏，
 * 保存时逐条回写 sortOrder；先挂后挂决定同一点位上多个覆盖物的压盖关系。
 */
import { computed, ref } from "vue";
import { ElMessageBox } from "element-plus";
import type { MapOverlay, MapOverlayType } from "../../types";
import { MAP_OVERLAY_LABEL } from "../../types";
import { useMapEditorStore } from "../store";

const emit = defineEmits<{ focus: [key: string] }>();

const store = useMapEditorStore();

/** 拖拽中的覆盖物 key */
const dragKey = ref("");

interface Group {
  name: string;
  list: MapOverlay[];
}

/** 按 groupName 分组（保持 sortOrder 顺序；空分组名统一归一） */
const groups = computed<Group[]>(() => {
  const result: Group[] = [];
  for (const ov of store.overlays) {
    const name = String(ov.groupName ?? "").trim();
    let group = result.find(item => item.name === name);
    if (!group) {
      group = { name, list: [] };
      result.push(group);
    }
    group.list.push(ov);
  }
  return result;
});

function typeText(type: MapOverlayType): string {
  return MAP_OVERLAY_LABEL[type] ?? type;
}

/** 删除确认：已配绑定的覆盖物误删会连带丢绑定 */
async function remove(key: string): Promise<void> {
  const ov = store.overlays.find(item => item.overlayKey === key);
  if (!ov) return;
  const hint = ov.bindingCount ? `该覆盖物有 ${ov.bindingCount} 条数据绑定，删除后一并丢失。` : "";
  try {
    await ElMessageBox.confirm(`${hint}确定删除「${ov.overlayName || ov.overlayKey}」？保存后生效。`, "删除覆盖物", {
      type: "warning",
      confirmButtonText: "删除",
      cancelButtonText: "取消"
    });
  } catch {
    return;
  }
  store.removeOverlay(key);
}

function onDragStart(key: string, event: DragEvent): void {
  dragKey.value = key;
  event.dataTransfer?.setData("text/plain", key);
  if (event.dataTransfer) event.dataTransfer.effectAllowed = "move";
}

/** 放到目标行 = 插到目标位置（store 内部会重排 sortOrder） */
function onDrop(targetKey: string): void {
  const from = dragKey.value;
  dragKey.value = "";
  if (!from || from === targetKey) return;
  store.reorder(from, targetKey);
}
</script>

<style scoped lang="scss">
/* 三栏编辑器左栏：纵向撑满，正文滚动 */
.overlay-tree {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  background: var(--el-bg-color);
}

/* 头部 */
.ot-head {
  display: flex;
  gap: 6px;
  align-items: center;
  padding: 8px 10px;
  border-bottom: 1px solid var(--el-border-color-lighter);

  .ot-title {
    font-size: 13px;
    font-weight: 600;
  }
}

/* 列表区 */
.ot-body {
  flex: 1;
  min-height: 0;
  padding: 6px;
  overflow-y: auto;
}

/* 分组 */
.ot-group {
  margin-bottom: 6px;

  .ot-group-name {
    padding: 4px 6px;
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }
}

/* 单行：拖拽手柄即整行 */
.ot-row {
  display: flex;
  gap: 4px;
  align-items: center;
  padding: 5px 6px;
  margin-bottom: 2px;
  font-size: 12px;
  cursor: pointer;
  border: 1px solid transparent;
  border-radius: 4px;

  &:hover {
    background: var(--el-fill-color-light);
  }

  &.active {
    background: var(--el-color-primary-light-9);
    border-color: var(--el-color-primary-light-5);
  }

  &.muted {
    opacity: 0.55;
  }

  .ot-type {
    flex-shrink: 0;
    padding: 0 4px;
    font-size: 11px;
    color: var(--el-color-primary);
    background: var(--el-color-primary-light-9);
    border-radius: 3px;
  }

  .ot-name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .ot-bind {
    flex-shrink: 0;
  }

  .ot-zoom {
    flex-shrink: 0;
    font-size: 11px;
    color: var(--el-text-color-secondary);
  }

  .ot-eye {
    flex-shrink: 0;
  }

  .ot-del {
    flex-shrink: 0;
    padding: 0;
  }
}

/* 底部提示与排序按钮 */
.ot-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 6px 10px;
  font-size: 11px;
  color: var(--el-text-color-secondary);
  border-top: 1px solid var(--el-border-color-lighter);

  .ot-order {
    display: flex;
    gap: 2px;
  }
}
</style>

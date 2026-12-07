<!--
  日期 2026-12-20
  作者：范范zwf
  作用：【编辑地图】天地图画布：建图、绘制七类覆盖物、选中/拖动/节点编辑、几何回写。
  运行页与编辑器共用 map-runtime；这里只多出「绘制」与「编辑态」两件事。
-->
<template>
  <!--
    画布宿主：天地图内部 DOM 由 createMapRuntime 接管。
    注意：天地图（Leaflet 内核）会往容器上追加 tdt-container / tdt-grab 等运行时类，
    宿主元素绝不能再用动态 :class / :style —— Vue patch 会重写整个 className，
    把运行时类抹掉，地图会当场塌陷成空白（“点绘图工具地图就空白”的根因）。
    绘制态交给外层包裹元素控制。
  -->
  <div class="map-canvas-host" :class="{ drawing: tool !== 'select' }">
    <div ref="hostEl" class="map-canvas" />
  </div>
</template>

<script setup lang="ts">
/**
 * 编辑器画布。
 *
 * 交互约定（与设计文档 §6 一致）：
 *   · 选择工具：点覆盖物选中，Marker 可拖动，线/面开节点编辑（enableEdit），
 *     鼠标松开后把实例几何读回来交给页面写进草稿（天地图没有 change 事件可靠回调）；
 *   · 绘制工具：Marker/Label/Image 单击落点；线/面逐点单击、双击结束、右键撤销上一点；
 *     圆第一次点圆心、第二次点定半径；图片覆盖两点定 bounds；
 *   · 绘制中用一个 `__draft__` 覆盖物做预览，结束/取消时 drop，绝不进草稿清单。
 *
 * 三个天地图硬约束见 runtime/map-runtime.ts 文件头（centerAndZoom 最先、无 setVisible、
 * 无统一 setter）；这里额外注意：enableEdit 只在选择工具下开，绘制时开会把单击吞掉。
 */
import { onBeforeUnmount, onMounted, ref, watch } from "vue";
import type { BuiltOverlay } from "../../runtime/overlay";
import { createMapRuntime } from "../../runtime/map-runtime";
import type { MapRuntime, MapViewport } from "../../runtime/map-runtime";
import type { MapLngLat, MapOverlay, MapOverlayType, MapScene } from "../../types";
import { MAP_OVERLAY_LABEL, MAP_OVERLAY_ZOOM_DEFAULTS } from "../../types";
import { mapDefaultIcon, mapDefaultOptions, mapDefaultStyle } from "../../prop-meta";
import { overlayBBox } from "../../utils/bbox";

/** 绘制工具：选择 或 七类覆盖物之一 */
export type MapTool = "select" | MapOverlayType;

const props = defineProps<{
  scene: MapScene;
  overlays: MapOverlay[];
  selectedKey: string;
  tool: MapTool;
}>();

const emit = defineEmits<{
  /** 绘制完成：页面据此把新覆盖物写进草稿 */
  create: [type: MapOverlayType, geom: any];
  /** 选中/取消选中（点击空白处发 null） */
  select: [key: string | null];
  /** 视野变化（标题栏显示缩放与中心） */
  view: [zoom: number, center: MapLngLat];
  /** 几何被拖动/节点编辑改变：页面写回草稿 */
  geometry: [key: string, geom: any];
  /** 非致命问题（覆盖物渲染失败等） */
  issue: [message: string];
  /** 建图完成（图片覆盖扩展是否可用，交给页面禁用对应工具） */
  ready: [imageOverlayReady: boolean];
}>();

const hostEl = ref<HTMLElement>();
/** 运行时实例放普通变量：T.Map 过 Vue 代理会拖慢每次 getCenter */
let runtime: MapRuntime | null = null;

/** 绘制中的顶点（世界坐标） */
let drawPoints: MapLngLat[] = [];
/** 绘制预览用的固定 key（不落库，不进注册表持久态） */
const DRAFT_KEY = "__draft__";
/** 几何回写防抖：节点编辑会连发 mouseup，攒一次读 */
let syncTimer = 0;

/* ------------------------------ 建图 ------------------------------ */

/** 覆盖物构建完成：选择工具下开启拖动/节点编辑，绘制工具下保持只读 */
function enableEditing(built: BuiltOverlay): void {
  if (!built?.inst || built.key === DRAFT_KEY) return;
  const inst: any = built.inst;
  const editing = props.tool === "select";
  try {
    if (built.type === "Marker" || built.type === "Label" || built.type === "Image") {
      if (editing) inst.enableDragging?.();
      else inst.disableDragging?.();
      return;
    }
    if (built.type === "Polyline" || built.type === "Polygon") {
      if (editing) inst.enableEdit?.();
      else inst.disableEdit?.();
    }
  } catch {
    /* 部分版本没有 enableEdit：保持只读即可，不影响选中与属性编辑 */
  }
}

/** 全部覆盖物按当前工具重设可编辑态（切工具时调用） */
function refreshEditing(): void {
  if (!runtime) return;
  for (const key of runtime.overlayKeys()) {
    const built = runtime.overlayFor(key);
    if (built) enableEditing(built);
  }
}

/**
 * 绘制态关掉双击缩放：双击是线/面的「结束绘制」手势，
 * 不能顺带把底图放大一级（否则结束绘制后视野就跑偏了）。
 * 天地图不同小版本开关名不一样，两条路径都试，失败不影响主流程。
 */
function setDoubleClickZoom(enabled: boolean): void {
  const map: any = runtime?.map;
  if (!map) return;
  try {
    if (enabled) {
      map.enableDoubleClickZoom?.();
      map.doubleClickZoom?.enable?.();
    } else {
      map.disableDoubleClickZoom?.();
      map.doubleClickZoom?.disable?.();
    }
  } catch {
    /* 版本差异忽略 */
  }
}

/* ------------------------------ 绘制 ------------------------------ */

/** 两点间距离（米）：圆半径用（haversine，足够精确） */
function distanceMeters(a: MapLngLat, b: MapLngLat): number {
  const R = 6371008.8;
  const rad = Math.PI / 180;
  const dLat = (b[1] - a[1]) * rad;
  const dLng = (b[0] - a[0]) * rad;
  const s = Math.sin(dLat / 2) ** 2 + Math.cos(a[1] * rad) * Math.cos(b[1] * rad) * Math.sin(dLng / 2) ** 2;
  return 2 * R * Math.asin(Math.min(1, Math.sqrt(s)));
}

/** 两点 → 归一化 bounds（[[w,s],[e,n]]） */
function pointsToBounds(a: MapLngLat, b: MapLngLat): [[number, number], [number, number]] {
  return [
    [Math.min(a[0], b[0]), Math.min(a[1], b[1])],
    [Math.max(a[0], b[0]), Math.max(a[1], b[1])]
  ];
}

/** 绘制预览用的临时覆盖物（红色虚线，视觉上明确不是正式数据） */
function makeDraft(type: MapOverlayType, geom: any): MapOverlay {
  return {
    id: 0,
    mapId: props.scene.id,
    overlayKey: DRAFT_KEY,
    overlayType: type,
    overlayName: `${MAP_OVERLAY_LABEL[type]}（绘制中）`,
    groupName: "",
    ...MAP_OVERLAY_ZOOM_DEFAULTS,
    minLng: 0,
    maxLng: 0,
    minLat: 0,
    maxLat: 0,
    lng: null,
    lat: null,
    geom,
    options: mapDefaultOptions(type),
    icon: type === "Marker" ? mapDefaultIcon() : null,
    style: { ...mapDefaultStyle(type), color: "#f56c6c", weight: 3, lineStyle: "dashed", fillColor: "#f56c6c" },
    events: { click: "none" },
    infoWindow: null,
    bindings: [],
    tagList: "",
    bindingCount: 0,
    sortOrder: 9999,
    visible: true,
    remark: "",
    createTime: "",
    updateTime: ""
  };
}

/** 更新绘制预览（点数不够时不预览，避免出现一个点的线） */
function previewDraft(): void {
  const tool = props.tool;
  if (!runtime || tool === "select") return;
  const points = drawPoints;
  let draft: MapOverlay | null = null;
  if (tool === "Polyline" && points.length >= 2) draft = makeDraft(tool, points);
  else if (tool === "Polygon" && points.length >= 3) draft = makeDraft(tool, points);
  else if (tool === "Circle" && points.length >= 1) {
    const radius = points.length >= 2 ? Math.max(1, Math.round(distanceMeters(points[0], points[1]))) : 100;
    draft = makeDraft(tool, { center: points[0], radius });
  }
  if (draft) runtime.upsert(draft);
  else runtime.drop(DRAFT_KEY);
}

/** 清掉绘制状态与预览 */
function cancelDraft(): void {
  drawPoints = [];
  runtime?.drop(DRAFT_KEY);
}

/** 绘制结束：把几何交给页面建正式覆盖物 */
function finishDraft(geom: any): void {
  const tool = props.tool;
  if (tool === "select") return;
  emit("create", tool, geom);
  cancelDraft();
}

/** 画布单击：选择或落点 */
function onMapClick(lngLat: MapLngLat): void {
  if (props.tool === "select") {
    emit("select", null);
    return;
  }
  if (props.tool === "Marker" || props.tool === "Label" || props.tool === "Image") {
    finishDraft([lngLat[0], lngLat[1]]);
    return;
  }
  drawPoints = [...drawPoints, lngLat];
  const tool = props.tool;
  if (tool === "Circle" && drawPoints.length === 2) {
    finishDraft({
      center: drawPoints[0],
      radius: Math.max(1, Math.round(distanceMeters(drawPoints[0], drawPoints[1])))
    });
    return;
  }
  if (tool === "ImageOverlay" && drawPoints.length === 2) {
    finishDraft({ bounds: pointsToBounds(drawPoints[0], drawPoints[1]) });
    return;
  }
  previewDraft();
}

/** 双击结束线/面绘制（双击会先触发两次 click，多出来的重合点在这里去掉） */
function onDblClick(): void {
  const tool = props.tool;
  if (tool !== "Polyline" && tool !== "Polygon") return;
  if (drawPoints.length >= 2) {
    const last = drawPoints[drawPoints.length - 1];
    const prev = drawPoints[drawPoints.length - 2];
    if (Math.abs(last[0] - prev[0]) < 1e-9 && Math.abs(last[1] - prev[1]) < 1e-9) drawPoints.pop();
  }
  const min = tool === "Polygon" ? 3 : 2;
  if (drawPoints.length < min) return;
  finishDraft([...drawPoints]);
}

/** 右键撤销上一个顶点 */
function onContextMenu(event: any): void {
  if (props.tool === "select" || !drawPoints.length) return;
  event?.preventDefault?.();
  drawPoints.pop();
  previewDraft();
}

/* ------------------------------ 几何回写 ------------------------------ */

/** 坐标点 → [lng,lat] */
function pairOf(point: any): MapLngLat | null {
  const lng = Number(point?.getLng?.());
  const lat = Number(point?.getLat?.());
  return Number.isFinite(lng) && Number.isFinite(lat) ? [lng, lat] : null;
}

/** 从实例读回几何（拖动/节点编辑后的唯一可靠来源） */
function readGeom(built: BuiltOverlay): any | null {
  const inst: any = built?.inst;
  if (!inst) return null;
  try {
    if (built.type === "Marker" || built.type === "Label" || built.type === "Image") return pairOf(inst.getLngLat?.());
    if (built.type === "Polyline" || built.type === "Polygon") {
      const points = inst.getLngLats?.() ?? inst.getPath?.();
      if (!Array.isArray(points)) return null;
      const list = points.map(pairOf).filter(Boolean) as MapLngLat[];
      return list.length ? list : null;
    }
    if (built.type === "Circle") {
      const center = pairOf(inst.getCenter?.());
      const radius = Number(inst.getRadius?.());
      if (!center || !Number.isFinite(radius) || radius <= 0) return null;
      return { center, radius: Math.round(radius) };
    }
    if (built.type === "ImageOverlay") {
      const bounds = inst.getBounds?.();
      const sw = pairOf(bounds?.getSouthWest?.());
      const ne = pairOf(bounds?.getNorthEast?.());
      if (!sw || !ne) return null;
      return { bounds: pointsToBounds(sw, ne) };
    }
  } catch {
    return null;
  }
  return null;
}

/**
 * 把实例几何读回并抛出变化项。
 * 页面在「保存前」「切换选中」「工具栏刷新」时调用；地图 mouseup 防抖后也会自动调。
 */
function syncGeometry(): void {
  if (!runtime) return;
  for (const ov of props.overlays) {
    const built = runtime.overlayFor(ov.overlayKey);
    const geom = built ? readGeom(built) : null;
    if (!geom) continue;
    if (JSON.stringify(geom) === JSON.stringify(ov.geom)) continue;
    emit("geometry", ov.overlayKey, geom);
  }
}

/** mouseup 后攒一次几何回写（节点编辑结束、Marker 拖动结束都会冒到地图上） */
function scheduleSync(): void {
  if (syncTimer) window.clearTimeout(syncTimer);
  syncTimer = window.setTimeout(() => {
    syncTimer = 0;
    syncGeometry();
  }, 120);
}

/* ------------------------------ 对外方法 ------------------------------ */

/** 单条重建（新增/属性修改后） */
function applyOverlay(ov: MapOverlay): void {
  runtime?.upsert(ov);
}

/** 单条移除（草稿删除后） */
function dropOverlay(key: string): void {
  runtime?.drop(key);
}

/** 全量替换（载入/发布后刷新） */
function setAll(list: MapOverlay[]): void {
  runtime?.setAll(list);
}

/** 定位到某个覆盖物（双击树节点/属性面板「定位」） */
function focusOverlay(key: string): void {
  const ov = props.overlays.find(item => item.overlayKey === key);
  if (!ov || !runtime) return;
  const box = overlayBBox(ov.overlayType, ov.geom);
  if (box) runtime.fitBounds(box);
}

/** 定位到指定视野（地图设置「回到初始视野」） */
function setView(center: MapLngLat, zoom: number): void {
  runtime?.setView(center, zoom);
}

/** 当前视野中心（地图设置「取当前中心」） */
function currentCenter(): MapLngLat {
  return runtime?.getCenter() ?? [props.scene.center?.lng ?? 118.796, props.scene.center?.lat ?? 32.058];
}

/** 当前缩放（地图设置「取当前缩放」） */
function currentZoom(): number {
  return runtime?.getZoom() ?? props.scene.initZoom ?? 12;
}

/** 当前视野（地图设置「框选 maxBounds」可直接用） */
function currentViewport(): MapViewport | null {
  return runtime?.viewport() ?? null;
}

defineExpose({
  syncGeometry,
  applyOverlay,
  dropOverlay,
  setAll,
  focusOverlay,
  setView,
  currentCenter,
  currentZoom,
  currentViewport
});

/* ------------------------------ 生命周期 ------------------------------ */

onMounted(async () => {
  const container = hostEl.value;
  if (!container) return;
  try {
    runtime = await createMapRuntime(container, props.scene, {
      onIssue: msg => emit("issue", msg),
      onMapClick,
      onOverlayClick: key => {
        if (props.tool !== "select") return;
        emit("select", key);
        syncGeometry();
      },
      onViewChange: (zoom, center) => emit("view", zoom, center),
      onOverlayBuilt: built => enableEditing(built)
    });
    runtime.setAll(props.overlays);
    if (props.selectedKey) runtime.select(props.selectedKey);
    runtime.map?.addEventListener?.("dblclick", onDblClick);
    runtime.map?.addEventListener?.("contextmenu", onContextMenu);
    runtime.map?.addEventListener?.("mouseup", scheduleSync);
    setDoubleClickZoom(props.tool === "select");
    emit("ready", runtime.imageOverlayReady);
  } catch (e: any) {
    emit("issue", e?.message ?? String(e));
  }
});

/** 切换选中：高亮 + 顺带把旧实例的编辑结果读回来 */
watch(
  () => props.selectedKey,
  key => {
    syncGeometry();
    runtime?.select(key || null);
    refreshEditing();
  }
);

/** 切工具：清掉未完成的绘制，并把编辑态按工具重设 */
watch(
  () => props.tool,
  () => {
    cancelDraft();
    refreshEditing();
    setDoubleClickZoom(props.tool === "select");
  }
);

onBeforeUnmount(() => {
  if (syncTimer) window.clearTimeout(syncTimer);
  syncTimer = 0;
  cancelDraft();
  try {
    runtime?.map?.removeEventListener?.("dblclick", onDblClick);
    runtime?.map?.removeEventListener?.("contextmenu", onContextMenu);
    runtime?.map?.removeEventListener?.("mouseup", scheduleSync);
  } catch {
    /* 实例已销毁时解绑会抛，忽略 */
  }
  runtime?.dispose();
  runtime = null;
});
</script>

<style scoped lang="scss">
/* 外层只负责尺寸与绘制光标；内层交给天地图接管，运行时类不能被 Vue 改写 */
.map-canvas-host {
  position: relative;
  width: 100%;
  height: 100%;
  overflow: hidden;

  .map-canvas {
    width: 100%;
    height: 100%;

    /* 绘制中改十字光标：天地图容器自带 tdt-grab 等 cursor 规则，用 !important 压过 */
    cursor: inherit;
  }

  &.drawing .map-canvas {
    cursor: crosshair !important;
  }
}
</style>

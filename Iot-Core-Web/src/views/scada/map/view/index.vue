<!--
  日期 2026-12-20
  作者：范范zwf
  作用：【地图运行】天地图运行页：已发布地图下拉 + 底图切换 + 视口增量覆盖物 + 实时数据绑定。
  与 2D/3D 运行页同构：/scada/map/view 只认已发布，/scada/map/preview/:code 读草稿；
  区别是覆盖物不一次性下发，而是按当前视野矩形分批拉取（拖图时增量并入，不删已渲染的）。
-->
<template>
  <!-- 运行页根容器：整页也作为全屏目标元素 -->
  <div ref="pageEl" class="scada-map-view">
    <!-- 顶部工具栏：地图选择 / 底图切换 / 刷新 / 问题 / 全屏 -->
    <div class="view-toolbar">
      <div class="toolbar-left">
        <!-- 草稿预览：不进已发布下拉，只锁定当前这一幅 -->
        <template v-if="preview">
          <el-tag type="warning" size="small" effect="dark">预览</el-tag>
          <span class="preview-name">{{ meta.name || picked }}</span>
        </template>
        <!-- 正式运行页：只列已发布的天地图 -->
        <el-select
          v-else
          v-model="picked"
          filterable
          class="map-pick"
          placeholder="选择要查看的地图"
          :loading="optionsLoading"
          @change="pickMap"
        >
          <el-option
            v-for="item in options"
            :key="item.mapCode"
            :label="`${item.mapName}（${item.mapCode}）`"
            :value="item.mapCode"
          />
        </el-select>
        <el-tag v-if="meta.overlayCount" type="info" size="small" effect="plain">覆盖物 {{ meta.overlayCount }}</el-tag>
        <el-tag v-if="meta.publishedAt" type="success" size="small" effect="plain">{{ meta.publishedAt }}</el-tag>
        <!-- 底图随时可切：影像/矢量/地形，不写回地图配置（运行页只读） -->
        <el-select v-model="baseType" class="base-pick" :disabled="!runtimeReady" @change="switchBase">
          <el-option v-for="item in MAP_BASE_TYPES" :key="item.value" :label="item.label" :value="item.value" />
        </el-select>
      </div>
      <div class="toolbar-right">
        <!-- 视口命中超上限：只提示，不阻断（放大地图即可恢复完整） -->
        <el-tag v-if="truncated" type="warning" size="small" effect="dark">已截断</el-tag>
        <!-- 渲染/绑定问题：只做提示，不影响其余覆盖物 -->
        <el-button v-if="issues.length" type="danger" plain size="small" @click="issueDrawer = true">
          问题 {{ issues.length }}
        </el-button>
        <el-button :icon="Aim" circle title="回到初始视野" :disabled="!runtimeReady" @click="resetView" />
        <el-button :icon="Refresh" circle :disabled="!picked" :loading="loading" @click="load" />
        <el-button :icon="FullScreen" circle title="全屏" @click="toggleFullscreen" />
      </div>
    </div>

    <!-- 数据源断开必须说出来：静默空白的画面会被当成「设备都没事」 -->
    <el-alert
      v-for="link in downLinks"
      :key="link.collectorId"
      :title="`采集器 ${link.name} 连接异常：${link.message || '原因未知'}`"
      type="error"
      show-icon
      :closable="false"
      class="link-alert"
    />
    <!-- 归属对但采集器上没有的点位：数据永远不会变，必须提示 -->
    <el-alert
      v-if="missingTags.length"
      :title="`以下点位在采集器上不存在或无权限，数值不会更新：${missingTags.join('、')}`"
      type="warning"
      show-icon
      :closable="false"
      class="link-alert"
    />
    <!-- 视口截断：覆盖物太多时只渲染最近视野的一批 -->
    <el-alert
      v-if="truncated"
      :title="`当前视野内覆盖物超过 ${VIEWPORT_LIMIT} 个，已截断显示：请放大地图，或在编辑器中按缩放门槛/分组拆细`"
      type="info"
      show-icon
      :closable="false"
      class="link-alert"
    />

    <div v-loading="loading" class="canvas-wrap">
      <!-- 加载失败（无 tk / 未发布 / 脚本加载失败）时给错误占位与重试 -->
      <el-empty v-if="fatal" :description="fatal">
        <el-button type="primary" @click="load">重试</el-button>
      </el-empty>
      <el-empty v-else-if="!picked" description="选择要查看的地图" />
      <!-- 天地图宿主容器：运行时由 createMapRuntime 接管内部 DOM -->
      <div v-show="!fatal && picked" ref="hostEl" class="canvas-host" />
    </div>

    <!-- 问题抽屉：覆盖物渲染失败、属性写入失败、视口查询失败等 -->
    <el-drawer v-model="issueDrawer" title="问题明细" size="520px">
      <ul class="issue-list">
        <li v-for="(msg, i) in issues" :key="i">{{ msg }}</li>
      </ul>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
/**
 * 天地图运行页（正式 + 预览共用）。
 *
 * 装载顺序（每一步都不能提前，原因写在括号里）：
 *   1. map/get 拿地图配置（preview=false 只认已发布，未发布直接 404）；
 *   2. createMapRuntime 建图（内部先取 tk、再 centerAndZoom，天地图 4.0 的硬要求）；
 *   3. attachMapBinding 挂绑定（先用空文件占位，视口拉回来的绑定再增量并入）；
 *   4. bindViewport 拉当前视野覆盖物（内部立刻跑一次，之后 drag/zoom 防抖 250ms）。
 *
 * 视口策略只增不删：拖出视野的覆盖物继续留在图上（天地图会自己裁掉不可见的），
 * 拖回来立刻恢复，不闪烁；命中超上限由 truncated 提示。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { Aim, FullScreen, Refresh } from "@element-plus/icons-vue";
import { ElMessage } from "element-plus";
import { mapApi } from "@/api/config";
import type { MapPublished, MapScene } from "@/api/config";
import type { LinkInfo } from "@/utils/collectorPool";
import { useMultiTagsStoreHook } from "@/store/modules/multiTags";
import { MAP_BASE_TYPES } from "../types";
import { emptyMapBindingFile } from "../types";
import type { MapOverlay, MapOverlayEvents, MapViewportResponse } from "../types";
import { attachMapBinding } from "../runtime/binding-map";
import type { MapBindingHandle } from "../runtime/binding-map";
import { createMapRuntime, VIEWPORT_LIMIT } from "../runtime/map-runtime";
import type { MapRuntime, MapViewport } from "../runtime/map-runtime";
import { openOverlayInfoWindow } from "../runtime/overlay";
import { openScadaPopup } from "../../runtime/popup-service";
import { mapTabTitle, setMapTabTitle, openMapPreview, openMapView } from "../utils/open-tab";
import { openScenePreview, openScenePreview3D, openSceneView, openSceneView3D } from "../../utils/open-tab";

defineOptions({ name: "ScadaMapView" });

const route = useRoute();
const router = useRouter();

const pageEl = ref<HTMLElement>();
/** 天地图 Map 的宿主容器 */
const hostEl = ref<HTMLElement>();
/** 当前选中的地图编码 */
const picked = ref("");
/** 地图配置加载中开关 */
const loading = ref(false);
/** 致命错误文案（未配置 tk / 地图未发布 / 脚本加载失败） */
const fatal = ref("");
/** 已发布地图下拉选项 */
const options = ref<MapPublished[]>([]);
const optionsLoading = ref(false);
/** 渲染与绑定问题清单（问题抽屉） */
const issues = ref<string[]>([]);
const issueDrawer = ref(false);
/** 地图元信息：名称 / 发布时间 / 覆盖物数 */
const meta = reactive({ name: "", publishedAt: "", overlayCount: 0 });
/** 采集器连接状态（顶部红色告警条） */
const links = ref<LinkInfo[]>([]);
/** 采集器上缺失/无权限的点位 */
const missingTags = ref<string[]>([]);
/** 当前视野命中是否被截断 */
const truncated = ref(false);
/** 运行页底图切换（只影响当前会话，不回写地图配置） */
const baseType = ref("TMAP_NORMAL_MAP");
/** 运行时是否就绪（底图切换与「回到初始视野」按钮的可用性） */
const runtimeReady = ref(false);

/** 当前断线采集器 */
const downLinks = computed(() => links.value.filter(link => link.state === "down"));

/** 是否处于草稿预览模式（预览路由或带 ?preview=1） */
const preview = computed(() => route.name === "ScadaMapPreview" || String(route.query.preview ?? "") === "1");

/**
 * 运行时与绑定会话放普通变量，不进 ref：
 * Vue 的深层代理会包住天地图实例，拖图时每次 getCenter 都要过一遍 Proxy，得不偿失。
 */
let runtime: MapRuntime | null = null;
let bindingHandle: MapBindingHandle | null = null;
let unbindViewport: (() => void) | null = null;
/** 当前地图配置（「回到初始视野」用） */
let currentScene: MapScene | null = null;
/** 图片覆盖不支持只提示一次：4.0 没有该扩展，逐条报会刷屏 */
let warnedImageOverlay = false;

/* ---------------- 装载 ---------------- */

/** 收集问题：去重后进抽屉，最多保留 200 条（视口连续失败时不无限增长） */
function pushIssue(message: string): void {
  const text = String(message ?? "").trim();
  if (!text || issues.value.includes(text)) return;
  if (issues.value.length >= 200) issues.value.shift();
  issues.value.push(text);
}

/** 把数据源上缺失/无权限的点位并进提示条 */
function syncMissing(): void {
  if (!bindingHandle) return;
  const next = bindingHandle.source.missing;
  if (!next.length) return;
  missingTags.value = [...new Set([...missingTags.value, ...next])];
}

/** 拉取已发布地图列表（正式运行页用） */
async function loadOptions(): Promise<void> {
  optionsLoading.value = true;
  try {
    const res: any = await mapApi.published({});
    options.value = Array.isArray(res?.Data) ? res.Data : [];
  } catch {
    options.value = [];
  } finally {
    optionsLoading.value = false;
  }
}

/** 预览态「当前标签替换」：摘掉当前标签条目，换成目标预览标签，原地导航 */
function replacePreviewTab(to: {
  path: string;
  name: string;
  params: { code: string };
  query?: Record<string, any>;
}): void {
  const current = router.currentRoute.value;
  const tags = useMultiTagsStoreHook();
  if (current.path && current.path !== to.path) tags.handleTags("splice", current.path);
  tags.handleTags("push", {
    path: to.path,
    name: to.name,
    params: to.params,
    ...(to.query ? { query: to.query } : {}),
    meta: { title: mapTabTitle(String(to.params.code), "预览") }
  } as any);
  void router.replace(to as any).catch(() => undefined);
}

/**
 * 事件 openScreen：按目标类型（2D / 3D / 地图）与打开方式打开目标页面。
 *
 * - self（打开画面）：当前标签替换（预览页现换画面；运行页本就是单例标签）；
 * - global（打开新画面）：预览页 push 新标签（地图页保留在标签栏）；正式运行页
 *   2D/3D/地图的设计就是单例标签（编码只在 query，多标签会误判当前页），因此同样走替换。
 *
 * 预览态跟随当前页面：从地图预览跳出去也走预览路由，方便调试草稿。
 */
function openTargetEvent(ev: MapOverlayEvents): void {
  const code = String(ev.targetCode ?? "").trim();
  if (!code) {
    ElMessage.error("未配置跳转目标：请在右侧「事件与信息窗」里选择目标页面");
    return;
  }
  const target = ev.targetType ?? "2d";
  const mode = ev.openMode ?? "self";
  const focus = String(ev.focus ?? "").trim() || undefined;
  const label = preview.value ? "预览" : "运行";

  // 正式运行页：2D/3D/地图都是单例标签（open*View 内部会摘旧标签再建），打开新画面与打开画面同义
  if (!preview.value) {
    if (target === "map") openMapView(router, code, code, label);
    else if (target === "3d") openSceneView3D(router, code, code, label, focus);
    else openSceneView(router, code, code, label);
    return;
  }

  // 预览态 + 打开新画面：push 新标签，保留当前地图预览标签
  if (mode === "global") {
    if (target === "map") openMapPreview(router, code, code, label);
    else if (target === "3d") openScenePreview3D(router, code, code, label, focus);
    else openScenePreview(router, code, code, label);
    return;
  }

  // 预览态 + 打开画面：原地换成目标预览路由，标签条目同步替换
  if (target === "map") {
    replacePreviewTab({ path: `/scada/map/preview/${code}`, name: "ScadaMapPreview", params: { code } });
  } else if (target === "3d") {
    replacePreviewTab({
      path: `/scada/preview3d/${code}`,
      name: "ScadaPreview3D",
      params: { code },
      ...(focus ? { query: { focus } } : {})
    });
  } else {
    replacePreviewTab({ path: `/scada/preview/${code}`, name: "ScadaPreview", params: { code } });
  }
}

/**
 * 事件 popupPanel：叠一层画面弹窗（与 2D/3D 的「弹窗画面」同一套全局弹窗栈，最多 3 层）。
 * 弹窗只认 scene 内容，地图没有可弹的画面正文，运行态要求目标已发布。
 */
function openTargetPopup(ev: MapOverlayEvents): void {
  const code = String(ev.targetCode ?? "").trim();
  if (!code) {
    ElMessage.error("未配置弹窗目标：请在右侧「事件与信息窗」里选择目标画面");
    return;
  }
  if ((ev.targetType ?? "2d") === "map") {
    ElMessage.error("弹窗画面只支持 2D/3D 画面，地图请用「打开画面」或「打开新画面」");
    return;
  }
  void openScadaPopup({ code, preview: preview.value });
}

/**
 * 覆盖物点击：信息窗不再是一个动作——只要「窗内容」有值，就按原格式先弹信息窗
 * （{tag} 换成当前值），再执行配置的动作（打开新画面/打开画面/弹窗画面）。
 */
function onOverlayClick(key: string): void {
  if (!runtime) return;
  const built = runtime.overlayFor(key);
  if (!built) return;
  const ov = built.ov;

  // 信息窗：有内容才弹；标题缺省用覆盖物名称
  const template = ov.infoWindow?.content ?? "";
  if (template) {
    const title = ov.infoWindow?.title || ov.overlayName || "详情";
    const content = template.replace(
      /\{([^{}]+)\}/g,
      (_match, name: string) => bindingHandle?.pointText(name.trim()) ?? "-"
    );
    openOverlayInfoWindow(built, runtime.ctx, title, content);
  }

  // 动作在信息窗之后执行：打开画面会换页，弹窗画面会叠在信息窗之上
  if (ov.events?.click === "openScreen") {
    openTargetEvent(ov.events ?? {});
    return;
  }
  if (ov.events?.click === "popupPanel") {
    openTargetPopup(ov.events ?? {});
  }
}

/** 视口加载：矩形相交查询 + 绑定增量并入（同一 overlayKey|prop 不重复入表） */
async function loadViewport(vp: MapViewport, signal: AbortSignal): Promise<MapViewportResponse> {
  const scene = currentScene;
  if (!scene) return { list: [], truncated: false };
  const res = await mapApi.overlays(
    {
      mapId: scene.id,
      preview: preview.value,
      zoom: vp.zoom,
      minLng: vp.minLng,
      minLat: vp.minLat,
      maxLng: vp.maxLng,
      maxLat: vp.maxLat,
      limit: VIEWPORT_LIMIT
    },
    { signal }
  );
  const data: MapViewportResponse = res?.Data ?? { list: [], truncated: false };
  const list: MapOverlay[] = Array.isArray(data.list) ? data.list : [];
  // 旧数据里可能有 ImageOverlay：4.0 渲染不了，提示一次改型（新建已在编辑器里禁用）
  if (!warnedImageOverlay && list.some(ov => ov.overlayType === "ImageOverlay")) {
    warnedImageOverlay = true;
    pushIssue(
      "当前天地图 4.0 不支持「图片覆盖（ImageOverlay）」：这些覆盖物不会显示，请改用「图片」图元（可绑定变量切图）"
    );
  }
  bindingHandle?.addOverlays(list.map(ov => ({ overlayKey: ov.overlayKey, bindings: ov.bindings ?? [] })));
  // addOverlays 里的重新订阅是异步的，missing 要晚一拍才能取到
  window.setTimeout(syncMissing, 300);
  return { list, truncated: !!data.truncated };
}

/** 销毁渲染实例与绑定会话，并清空状态 */
function destroy(): void {
  unbindViewport?.();
  unbindViewport = null;
  bindingHandle?.dispose();
  bindingHandle = null;
  runtime?.dispose();
  runtime = null;
  currentScene = null;
  warnedImageOverlay = false;
  runtimeReady.value = false;
  truncated.value = false;
  links.value = [];
  missingTags.value = [];
  issues.value = [];
}

/** 重新加载当前地图：先销毁旧实例，再拉配置、建图、挂绑定、拉视口 */
async function load(): Promise<void> {
  destroy();
  fatal.value = "";
  meta.name = "";
  meta.publishedAt = "";
  meta.overlayCount = 0;
  if (!picked.value) return;

  loading.value = true;
  try {
    const res: any = await mapApi.get({ mapCode: picked.value, preview: preview.value });
    const scene: MapScene = res?.Data;
    if (!scene?.mapCode) throw new Error("地图不存在或尚未发布");
    currentScene = scene;
    meta.name = scene.mapName || scene.mapCode;
    meta.publishedAt = scene.publishedAt ?? "";
    meta.overlayCount = Number(scene.overlayCount ?? 0);
    baseType.value = scene.baseMapType || "TMAP_NORMAL_MAP";

    await nextTick();
    const container = hostEl.value;
    if (!container) throw new Error("地图容器尚未就绪");

    // 建图：内部取 tk、加载脚本、centerAndZoom、控件与事件
    runtime = await createMapRuntime(container, scene, {
      onIssue: msg => pushIssue(msg),
      onOverlayClick,
      onViewportList: list => {
        truncated.value = !!list.truncated;
      }
    });
    runtimeReady.value = true;

    // 绑定：先用空文件挂上（视口拉回的覆盖物绑定在 loader 里增量并入）
    bindingHandle = await attachMapBinding(
      emptyMapBindingFile(scene.mapCode),
      {
        ctx: runtime.ctx,
        overlayFor: key => runtime?.overlayFor(key) ?? null,
        refreshVisibility: key => runtime?.refreshVisibility(key)
      },
      `scada-map-${Date.now()}`,
      {
        onIssue: msg => pushIssue(msg),
        onLink: next => {
          links.value = next;
          syncMissing();
        }
      }
    );

    // 视口：注册即跑一次，之后 moveend/zoomend 防抖 250ms
    unbindViewport = runtime.bindViewport(loadViewport);
    syncMissing();
    // 首帧写一次默认值：值帧未到之前覆盖物也要显示配置里的兜底样式
    bindingHandle.reapply();
  } catch (e: any) {
    fatal.value = e?.message ?? String(e);
  } finally {
    loading.value = false;
  }
}

/** 下拉切换地图：只同步地址，真正的装载交给路由 watch，避免双载 */
function pickMap(code: string): void {
  if (!code) return;
  void router.replace({ query: { ...route.query, code } }).catch(() => undefined);
}

/** 底图切换：只调 setMapType，不重载覆盖物 */
function switchBase(value: string): void {
  try {
    runtime?.map.setMapType(value);
  } catch (e: any) {
    pushIssue(`底图切换失败：${e?.message ?? e}`);
  }
}

/** 回到地图配置里的初始视野 */
function resetView(): void {
  if (!runtime || !currentScene) return;
  const lng = Number(currentScene.center?.lng ?? 118.796);
  const lat = Number(currentScene.center?.lat ?? 32.058);
  runtime.setView([lng, lat], Number(currentScene.initZoom ?? 12));
}

/** 切换页面全屏状态 */
function toggleFullscreen(): void {
  const el = pageEl.value;
  if (!el) return;
  if (document.fullscreenElement) void document.exitFullscreen();
  else void el.requestFullscreen?.();
}

/* ---------------- 生命周期 ---------------- */

/** 页面启动装配：确定要装入的地图 → 装载 */
async function boot(): Promise<void> {
  if (!preview.value) await loadOptions();
  // 预览把编码放路径参数；正式运行页支持 ?code= / ?mapCode= / ?id=
  const paramCode = String(route.params.code ?? "");
  const queryCode = String(route.query.code ?? route.query.mapCode ?? "");
  const code = paramCode || queryCode;
  const queryId = Number(route.query.id ?? 0);
  if (code) {
    picked.value = code;
  } else if (queryId > 0) {
    try {
      const res: any = await mapApi.get({ id: queryId, preview: true });
      const scene: MapScene = res?.Data;
      if (scene?.mapCode) picked.value = scene.mapCode;
    } catch {
      /* 落回下拉手动选择 */
    }
  }
  if (!preview.value && !picked.value && options.value.length === 1) picked.value = options.value[0].mapCode;
  if (picked.value) await load();
}

onMounted(boot);

/** 标签标题：{地图名}-预览 / {地图名}-运行。刷新后标签是按路由 meta 重建的，拿到名字后补回来 */
watch(
  () => meta.name,
  name => {
    if (!name) return;
    if (route.name !== "ScadaMapPreview" && route.name !== "ScadaMapView") return;
    setMapTabTitle(route.path, mapTabTitle(name, preview.value ? "预览" : "运行"));
  }
);

/** 两条路由共用同一组件：参数变化时组件实例复用，必须按新地址重新装载 */
watch(
  () => route.fullPath,
  () => {
    if (route.name !== "ScadaMapView" && route.name !== "ScadaMapPreview") return;
    destroy();
    picked.value = "";
    fatal.value = "";
    loading.value = false;
    void boot();
  }
);

onBeforeUnmount(() => {
  destroy();
  if (document.fullscreenElement) void document.exitFullscreen();
});
</script>

<style lang="scss" scoped>
/* 运行页容器：纵向铺满视口，全屏时高度改成 100vh */
.scada-map-view {
  display: flex;
  flex-direction: column;
  height: calc(100vh - 130px);
  padding: 12px;
  background: var(--el-bg-color);

  &:fullscreen {
    height: 100vh;
    background: var(--el-bg-color);
  }

  .view-toolbar {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 10px;

    .toolbar-left,
    .toolbar-right {
      display: flex;
      gap: 8px;
      align-items: center;
    }

    .map-pick {
      width: 300px;
    }

    .base-pick {
      width: 130px;
    }

    .preview-name {
      font-size: 13px;
      font-weight: 600;
      color: var(--el-text-color-primary);
    }
  }

  .link-alert {
    margin-bottom: 8px;
  }

  /* 画布外区：占满剩余高度；天地图容器自身铺满 */
  .canvas-wrap {
    position: relative;
    display: flex;
    flex: 1;
    min-height: 0;
    overflow: hidden;
    background: var(--el-fill-color-lighter);
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 6px;
  }

  .canvas-host {
    position: relative;
    flex: 1;
    min-width: 0;
    overflow: hidden;
  }

  .issue-list {
    margin: 0;
    padding-left: 18px;
    font-size: 13px;
    line-height: 1.9;
    color: var(--el-text-color-regular);
  }
}
</style>

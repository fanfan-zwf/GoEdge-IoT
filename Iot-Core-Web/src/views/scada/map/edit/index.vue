<!--
  日期 2026-12-20
  作者：范范zwf
  作用：【地图编辑】天地图编辑器：绘制覆盖物、属性/绑定编辑、地图设置、保存与发布。
  打开方式：地图管理列表 → 编辑 / 预览（框架标签，不在侧边栏）。
-->
<template>
  <div class="scada-map-edit">
    <!-- 顶部：地图信息 + 保存/校验/发布/设置 -->
    <div class="ed-head">
      <div class="head-left">
        <span class="map-name">{{ store.scene.mapName || "未命名地图" }}</span>
        <el-tag size="small" effect="plain">{{ store.scene.mapCode || "-" }}</el-tag>
        <el-tag :type="STATUS_TYPE[store.scene.status]" size="small" effect="plain">{{ statusLabel }}</el-tag>
        <el-tag v-if="store.hasDirty" type="warning" size="small" effect="dark">未保存 {{ store.dirtyCount }}</el-tag>
        <el-tag v-if="store.scene.publishedAt" type="info" size="small" effect="plain">
          {{ store.scene.publishedAt }}
        </el-tag>
        <span class="zoom-text">缩放 {{ view.zoom }} · {{ view.centerText }}</span>
      </div>
      <div class="head-right">
        <el-button v-if="issues.length" type="danger" plain size="small" @click="issueDrawer = true">
          问题 {{ issues.length }}
        </el-button>
        <el-button size="small" :icon="Setting" @click="settingsVisible = true">地图设置</el-button>
        <el-button size="small" :loading="validating" @click="validate(false)">校验</el-button>
        <el-button size="small" :disabled="!canPublish" @click="publish">发布</el-button>
        <el-button v-if="store.scene.status === 'published'" size="small" @click="offline">下线</el-button>
        <el-button type="primary" size="small" :loading="store.saving" @click="save">保存</el-button>
      </div>
    </div>

    <!-- 载入失败：密钥/地图不存在/脚本失败，给重试 -->
    <el-empty v-if="fatal" :description="fatal" class="ed-fatal">
      <el-button type="primary" @click="boot">重试</el-button>
    </el-empty>

    <div v-else-if="loaded" class="ed-body">
      <!-- 左栏：绘制工具 + 覆盖物树 -->
      <aside class="ed-left">
        <div class="tool-box">
          <div class="tool-caption">绘制工具</div>
          <button
            v-for="item in tools"
            :key="item.value"
            type="button"
            class="tool-btn"
            :class="{ active: tool === item.value }"
            :title="item.hint"
            @click="tool = item.value"
          >
            {{ item.label }}
          </button>
          <!-- 图片覆盖（ImageOverlay）依赖的扩展在天地图 4.0 里不存在，不放入工具列表，统一用「图片」图元 -->
        </div>
        <OverlayTree class="tree" @focus="focusOverlay" />
      </aside>

      <!-- 中栏：天地图画布 + 绘制提示 -->
      <main class="ed-canvas">
        <MapCanvas
          ref="canvasRef"
          :key="canvasKey"
          :scene="store.scene"
          :overlays="store.overlays"
          :selected-key="store.selectionKey"
          :tool="tool"
          @create="onCreate"
          @select="key => store.select(key)"
          @geometry="onGeometry"
          @view="onView"
          @issue="pushIssue"
        />
        <!-- 绘制提示条：双击结束线/面、右键撤销上一点 -->
        <div v-if="tool !== 'select'" class="draw-tip">
          {{ drawTip }}
          <el-button link size="small" @click="tool = 'select'">结束绘制</el-button>
        </div>
      </main>

      <!-- 右栏：属性 / 绑定 -->
      <aside class="ed-right">
        <el-tabs v-model="panelTab" class="panel-tabs">
          <el-tab-pane label="属性" name="props">
            <OverlayProps :overlay="store.selected" @patch="onPatch" @focus="focusOverlay(store.selectionKey)" />
          </el-tab-pane>
          <el-tab-pane :label="`绑定 ${store.selected?.bindingCount ?? 0}`" name="bind">
            <BindingPanel :overlay="store.selected" />
          </el-tab-pane>
        </el-tabs>
      </aside>
    </div>

    <!-- 地图设置抽屉：取画布实时中心/缩放/视野 -->
    <MapSettings
      v-if="loaded"
      v-model="settingsVisible"
      :get-center="() => canvasRef?.currentCenter?.() ?? [118.796, 32.058]"
      :get-zoom="() => canvasRef?.currentZoom?.() ?? 12"
      :get-viewport="() => canvasRef?.currentViewport?.() ?? null"
    />

    <!-- 校验结果抽屉：errors 阻断发布，warnings 只提示 -->
    <el-drawer v-model="checkDrawer" title="覆盖物校验" size="560px" append-to-body>
      <template v-if="store.check">
        <div class="check-summary">
          <el-tag type="info" effect="plain">覆盖物 {{ store.check.overlays }}</el-tag>
          <el-tag type="info" effect="plain">绑定 {{ store.check.bindings }}</el-tag>
          <el-tag type="info" effect="plain">点位 {{ store.check.tags }}</el-tag>
          <el-tag :type="store.check.errors.length ? 'danger' : 'success'" effect="plain">
            错误 {{ store.check.errors.length }}
          </el-tag>
          <el-tag :type="store.check.warnings.length ? 'warning' : 'info'" effect="plain">
            告警 {{ store.check.warnings.length }}
          </el-tag>
        </div>
        <div v-if="!store.check.errors.length && !store.check.warnings.length" class="check-ok">
          没有发现问题，可以发布
        </div>
        <div v-if="store.check.errors.length" class="check-group">
          <div class="check-title error">错误（阻断发布）</div>
          <ul>
            <li v-for="(item, i) in store.check.errors" :key="`e${i}`">
              <span class="check-field">{{ item.field }}</span>
              {{ item.msg }}
            </li>
          </ul>
        </div>
        <div v-if="store.check.warnings.length" class="check-group">
          <div class="check-title warn">告警</div>
          <ul>
            <li v-for="(item, i) in store.check.warnings" :key="`w${i}`">
              <span class="check-field">{{ item.field }}</span>
              {{ item.msg }}
            </li>
          </ul>
        </div>
      </template>
      <el-empty v-else :image-size="48" description="点顶部「校验」查看结果" />
    </el-drawer>

    <!-- 问题抽屉：渲染/保存失败等非校验类问题 -->
    <el-drawer v-model="issueDrawer" title="问题明细" size="520px" append-to-body>
      <ul class="issue-list">
        <li v-for="(msg, i) in issues" :key="i">{{ msg }}</li>
      </ul>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
/**
 * 天地图编辑器。
 *
 * 保存流程（顺序固定，任何一步失败立即中止并提示具体 overlayKey）：
 *   1. canvas.syncGeometry()：把拖动/节点编辑后的几何读回草稿；
 *   2. map/save：地图配置整行回写（拿到 id 与最终 mapCode）；
 *   3. overlay/del：提交本次删除的 id 集合；
 *   4. overlay/save：逐条保存脏覆盖物（返回 check 只用于日志，错误不阻断草稿保存）；
 *   5. 重新拉 overlays/all：刷新 bbox/tag_list/binding_count/overlay_count 等后端派生字段。
 *
 * 发布前必须「已保存 + 校验无 error」，与 2D/3D 的分级一致：
 * 保存允许带错误（草稿可以先存），发布不允许。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { onBeforeRouteLeave, useRoute } from "vue-router";
import { ElMessage, ElMessageBox } from "element-plus";
import { Setting } from "@element-plus/icons-vue";
import { mapApi } from "@/api/config";
import type { MapCheckResult, MapOverlay, MapOverlayType, MapScene, MapStatus } from "../types";
import { useMapEditorStore } from "./store";
import MapCanvas from "./components/MapCanvas.vue";
import type { MapTool } from "./components/MapCanvas.vue";
import OverlayTree from "./components/OverlayTree.vue";
import OverlayProps from "./components/OverlayProps.vue";
import BindingPanel from "./components/BindingPanel.vue";
import MapSettings from "./components/MapSettings.vue";
import { mapTabTitle, setMapTabTitle } from "../utils/open-tab";

defineOptions({ name: "ScadaMapEdit" });

const route = useRoute();
const store = useMapEditorStore();

/** 状态 tag 配色 */
const STATUS_TYPE: Record<MapStatus, "warning" | "success" | "info"> = {
  draft: "warning",
  published: "success",
  offline: "info"
};

const loaded = ref(false);
const fatal = ref("");
const validating = ref(false);
/** 画布重建计数（重新载入地图时递增，强制重新建图） */
const canvasKey = ref(0);
/** 当前绘制工具 */
const tool = ref<MapTool>("select");
/** 右栏 Tab：属性 / 绑定 */
const panelTab = ref<"props" | "bind">("props");
const settingsVisible = ref(false);
const checkDrawer = ref(false);
const issueDrawer = ref(false);
/** 非校验类问题（渲染失败、保存失败等） */
const issues = ref<string[]>([]);
/** 标题栏的视野信息 */
const view = reactive({ zoom: 12, centerText: "-" });

const canvasRef = ref<InstanceType<typeof MapCanvas> | null>(null);

const tools: Array<{ value: MapTool; label: string; hint: string }> = [
  { value: "select", label: "选择", hint: "选中、拖动、节点编辑" },
  { value: "Marker", label: "点标记", hint: "单击落点" },
  { value: "Polyline", label: "折线", hint: "逐点单击，双击结束，右键撤销" },
  { value: "Polygon", label: "多边形", hint: "逐点单击，双击结束，右键撤销" },
  { value: "Circle", label: "圆", hint: "先点圆心，再点定半径" },
  { value: "Label", label: "标注", hint: "单击落点后右侧改文本" },
  { value: "Image", label: "图片", hint: "单击落点后右侧选图（可绑定变量切换）" }
];

const statusLabel = computed(() => {
  if (store.scene.status === "published") return "已发布";
  if (store.scene.status === "offline") return "已下线";
  return "草稿";
});

/** 发布按钮可用性：需有 id 且不是正在发布中 */
const canPublish = computed(() => store.scene.id > 0 && store.scene.status !== "published" && !store.hasDirty);

/** 绘制提示文案 */
const drawTip = computed(() => {
  const item = tools.find(entry => entry.value === tool.value);
  return item?.hint ?? "";
});

/* ------------------------------ 载入 ------------------------------ */

function pushIssue(message: string): void {
  const text = String(message ?? "").trim();
  if (!text || issues.value.includes(text)) return;
  if (issues.value.length >= 200) issues.value.shift();
  issues.value.push(text);
}

/** 当前路由标识：纯数字按 id，否则按 mapCode */
const target = computed(() => String(route.params.target ?? "").trim());

/** 拉取地图与全量覆盖物（超上限时后端 truncated） */
async function boot(): Promise<void> {
  fatal.value = "";
  loaded.value = false;
  store.loading = true;
  store.saving = false;
  issues.value = [];
  try {
    const key = target.value;
    if (!key) throw new Error("缺少地图标识");
    const idNum = Number(key);
    const res: any = await mapApi.get(
      Number.isFinite(idNum) && idNum > 0 ? { id: idNum, preview: true } : { mapCode: key, preview: true }
    );
    const scene: MapScene = res?.Data;
    if (!scene?.id) throw new Error("地图不存在或已被删除");

    const listRes = await mapApi.overlaysAll(scene.id);
    const data = listRes?.Data ?? { list: [], truncated: false };
    store.loadState(scene, Array.isArray(data.list) ? data.list : []);
    if (data.truncated) {
      ElMessage.warning("覆盖物数量超过编辑上限，只载入了一部分：请先裁剪或拆分地图");
    }
    loaded.value = true;
    canvasKey.value += 1;
    setTabTitle();
  } catch (e: any) {
    fatal.value = e?.message ?? String(e);
  } finally {
    store.loading = false;
  }
}

/** 只刷新地图行（发布/下线后同步状态与发布时间，不重置草稿） */
async function refreshSceneRow(): Promise<void> {
  if (!store.scene.id) return;
  try {
    const res: any = await mapApi.get({ id: store.scene.id, preview: true });
    const row: MapScene = res?.Data;
    if (!row?.id) return;
    Object.assign(store.scene, {
      status: row.status,
      publishedAt: row.publishedAt,
      overlayCount: row.overlayCount,
      updateTime: row.updateTime
    });
  } catch {
    /* 状态同步失败不影响主流程 */
  }
}

/** 保存后重新拉全量覆盖物：刷新后端派生字段（bbox/tag_list/binding_count） */
async function refreshOverlays(): Promise<void> {
  if (!store.scene.id) return;
  const res = await mapApi.overlaysAll(store.scene.id);
  const list = Array.isArray(res?.Data?.list) ? res.Data.list : [];
  store.setOverlays(list);
  canvasRef.value?.setAll(list);
  await refreshSceneRow();
}

/** 标签标题：{地图名}-编辑（刷新后按 meta 重建，拿到名字后补回来） */
function setTabTitle(): void {
  if (!store.scene.mapName) return;
  setMapTabTitle(route.path, mapTabTitle(store.scene.mapName, "编辑"));
}

watch(
  () => store.scene.mapName,
  () => setTabTitle()
);

/* ------------------------------ 画布交互 ------------------------------ */

function onView(zoom: number, center: [number, number]): void {
  view.zoom = zoom;
  view.centerText = `${center[0].toFixed(5)}, ${center[1].toFixed(5)}`;
}

/** 绘制完成：写进草稿并重建实例，然后回到选择工具（避免下一次点击继续画） */
function onCreate(type: MapOverlayType, geom: any): void {
  const ov = store.addOverlay(type, geom);
  canvasRef.value?.applyOverlay(ov);
  tool.value = "select";
}

/** 属性面板 patch：写 store 后重建该覆盖物实例 */
function onPatch(patch: Partial<MapOverlay>): void {
  const key = store.selectionKey;
  if (!key) return;
  store.patchOverlay(key, patch);
  const ov = store.overlays.find(item => item.overlayKey === key);
  if (ov) canvasRef.value?.applyOverlay(ov);
}

/** 几何被拖动/节点编辑改变：写回草稿并重建（拖动结束才触发，频率很低） */
function onGeometry(key: string, geom: any): void {
  const ov = store.overlays.find(item => item.overlayKey === key);
  if (!ov) return;
  if (JSON.stringify(ov.geom) === JSON.stringify(geom)) return;
  store.patchOverlay(key, { geom });
  const next = store.overlays.find(item => item.overlayKey === key);
  if (next) canvasRef.value?.applyOverlay(next);
}

/** 树双击/定位按钮：把视野移到该覆盖物 */
function focusOverlay(key: string): void {
  if (!key) return;
  store.select(key);
  canvasRef.value?.focusOverlay(key);
}

/** 覆盖物被删除后，把实例从地图上摘掉（store 已删数据） */
watch(
  () => store.overlays.map(ov => ov.overlayKey).join("|"),
  (next, prev) => {
    if (!prev) return;
    const keep = new Set(next ? next.split("|") : []);
    for (const key of prev.split("|")) {
      if (key && !keep.has(key)) canvasRef.value?.dropOverlay(key);
    }
  }
);

/* ------------------------------ 保存 / 校验 / 发布 ------------------------------ */

/** 保存：地图配置 → 删除集合 → 脏覆盖物 → 刷新派生字段 */
async function save(): Promise<boolean> {
  if (store.saving) return false;
  // 先把画布上的几何改动读回草稿（拖动结束后可能还没来得及回写）
  canvasRef.value?.syncGeometry();
  await nextTick();

  if (!String(store.scene.mapName ?? "").trim()) {
    ElMessage.error("地图名称不能为空");
    return false;
  }
  if (!String(store.scene.mapCode ?? "").trim()) {
    ElMessage.error("地图编码不能为空");
    return false;
  }

  store.saving = true;
  try {
    const saveRes: any = await mapApi.save(store.scenePayload());
    const mapId = Number(saveRes?.Data?.id ?? store.scene.id);
    const mapCode = String(saveRes?.Data?.mapCode ?? store.scene.mapCode);
    store.scene.id = mapId;
    store.scene.mapCode = mapCode;

    if (store.deletedIds.length) {
      await mapApi.overlayDel(mapId, [...store.deletedIds]);
    }

    for (const ov of store.dirtyOverlays) {
      try {
        const resp = await mapApi.overlaySave(mapId, store.toPayload(ov));
        const data = resp?.Data;
        if (data?.id) ov.id = Number(data.id);
      } catch (e: any) {
        const message = `覆盖物 ${ov.overlayKey} 保存失败：${e?.message ?? e}`;
        pushIssue(message);
        ElMessage.error(message);
        return false;
      }
    }

    store.clearDirty();
    await refreshOverlays();
    ElMessage.success("已保存");
    return true;
  } catch (e: any) {
    pushIssue(`保存地图失败：${e?.message ?? e}`);
    return false;
  } finally {
    store.saving = false;
  }
}

/** 校验：必须先把脏数据存下去（否则校验的是库里旧数据） */
async function validate(openDrawer = true): Promise<MapCheckResult | null> {
  if (store.hasDirty) {
    ElMessage.warning("有未保存的修改，请先保存再校验");
    return null;
  }
  if (!store.scene.id) return null;
  validating.value = true;
  try {
    const res = await mapApi.overlayValidate({ mapId: store.scene.id });
    store.check = res?.Data ?? null;
    if (openDrawer) checkDrawer.value = true;
    return store.check;
  } catch {
    return null;
  } finally {
    validating.value = false;
  }
}

/** 发布：先校验，有 error 直接阻断并展示第一条 */
async function publish(): Promise<void> {
  if (store.hasDirty) {
    ElMessage.warning("有未保存的修改，请先保存再发布");
    return;
  }
  const check = await validate(false);
  if (!check) return;
  const errors = Array.isArray(check.errors) ? check.errors : [];
  if (errors.length) {
    checkDrawer.value = true;
    ElMessage.error(`校验未通过：${errors[0]?.msg ?? "存在错误"}（共 ${errors.length} 条）`);
    return;
  }
  try {
    await mapApi.publish(store.scene.id);
    await refreshSceneRow();
    ElMessage.success("已发布");
  } catch {
    /* 拦截器已提示 */
  }
}

/** 下线：运行页不再可访问 */
async function offline(): Promise<void> {
  try {
    await ElMessageBox.confirm("下线后运行页将无法打开该地图，确定下线？", "下线地图", {
      type: "warning",
      confirmButtonText: "下线",
      cancelButtonText: "取消"
    });
  } catch {
    return;
  }
  try {
    await mapApi.offline(store.scene.id);
    await refreshSceneRow();
    ElMessage.success("已下线");
  } catch {
    /* 拦截器已提示 */
  }
}

/* ------------------------------ 生命周期 ------------------------------ */

onMounted(boot);

/** 同一路由复用时按新参数重新载入 */
watch(
  () => route.fullPath,
  path => {
    if (!path.startsWith("/scada/map/edit")) return;
    void boot();
  }
);

/** 有未保存改动时：标签内跳转先确认 */
onBeforeRouteLeave(async () => {
  if (!store.hasDirty) return true;
  try {
    await ElMessageBox.confirm("有未保存的修改，离开将丢失。确定离开？", "离开编辑器", {
      type: "warning",
      confirmButtonText: "离开",
      cancelButtonText: "留下"
    });
    return true;
  } catch {
    return false;
  }
});

/** 刷新/关浏览器标签时的兜底提示 */
function beforeUnload(event: BeforeUnloadEvent): void {
  if (!store.hasDirty) return;
  event.preventDefault();
  event.returnValue = "";
}

onMounted(() => window.addEventListener("beforeunload", beforeUnload));
onBeforeUnmount(() => window.removeEventListener("beforeunload", beforeUnload));
</script>

<style scoped lang="scss">
/* 编辑器：纵向撑满视口 */
.scada-map-edit {
  display: flex;
  flex-direction: column;
  height: calc(100vh - 130px);
  background: var(--el-bg-color);
}

/* 顶部工具条 */
.ed-head {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
  justify-content: space-between;
  padding: 8px 12px;
  border-bottom: 1px solid var(--el-border-color-lighter);

  .head-left,
  .head-right {
    display: flex;
    gap: 6px;
    align-items: center;
  }

  .map-name {
    font-size: 14px;
    font-weight: 600;
    color: var(--el-text-color-primary);
  }

  .zoom-text {
    margin-left: 6px;
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }
}

.ed-fatal {
  flex: 1;
}

/* 三栏主体 */
.ed-body {
  display: flex;
  flex: 1;
  min-height: 0;
}

/* 左栏：工具 + 树 */
.ed-left {
  display: flex;
  flex: 0 0 248px;
  flex-direction: column;
  min-width: 0;
  border-right: 1px solid var(--el-border-color-lighter);

  .tool-box {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    padding: 8px;
    border-bottom: 1px solid var(--el-border-color-lighter);
  }

  .tool-caption {
    width: 100%;
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }

  .tool-btn {
    padding: 3px 8px;
    font-size: 12px;
    color: var(--el-text-color-regular);
    cursor: pointer;
    background: var(--el-fill-color-lighter);
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 4px;

    &:hover {
      border-color: var(--el-color-primary);
    }

    &.active {
      color: #fff;
      background: var(--el-color-primary);
      border-color: var(--el-color-primary);
    }

    &.disabled {
      color: var(--el-text-color-disabled);
      cursor: not-allowed;
    }
  }

  .tree {
    flex: 1;
    min-height: 0;
  }
}

/* 中栏：画布与绘制提示 */
.ed-canvas {
  position: relative;
  flex: 1;
  min-width: 0;
  background: var(--el-fill-color-lighter);

  .draw-tip {
    position: absolute;
    top: 10px;
    left: 50%;
    z-index: 10;
    display: flex;
    gap: 8px;
    align-items: center;
    padding: 4px 12px;
    font-size: 12px;
    color: var(--el-text-color-primary);
    background: var(--el-bg-color-overlay);
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 14px;
    box-shadow: var(--el-box-shadow-light);
    transform: translateX(-50%);
  }
}

/* 右栏：属性/绑定 */
.ed-right {
  display: flex;
  flex: 0 0 392px;
  flex-direction: column;
  min-width: 0;
  border-left: 1px solid var(--el-border-color-lighter);

  .panel-tabs {
    display: flex;
    flex: 1;
    flex-direction: column;
    min-height: 0;

    :deep(.el-tabs__content) {
      flex: 1;
      min-height: 0;
      overflow-y: auto;
    }

    :deep(.el-tab-pane) {
      height: 100%;
    }
  }
}

/* 校验抽屉 */
.check-summary {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 10px;
}

.check-ok {
  font-size: 13px;
  color: var(--el-color-success);
}

.check-group {
  margin-bottom: 12px;

  .check-title {
    margin-bottom: 4px;
    font-size: 13px;
    font-weight: 600;

    &.error {
      color: var(--el-color-danger);
    }

    &.warn {
      color: var(--el-color-warning);
    }
  }

  ul {
    padding-left: 18px;
    margin: 0;
    font-size: 12px;
    line-height: 1.9;
    color: var(--el-text-color-regular);
  }

  .check-field {
    margin-right: 6px;
    font-family: monospace;
    color: var(--el-text-color-secondary);
  }
}

/* 问题抽屉 */
.issue-list {
  padding-left: 18px;
  margin: 0;
  font-size: 13px;
  line-height: 1.9;
  color: var(--el-text-color-regular);
}
</style>

<!--
  日期 2026-12-05
  作者：范范zwf
  作用：【组态查看】3D 场景运行页：three.js 渲染 + GLB 模型 + 轨道控制 + 节点点击跳转。
  与 2D 运行页同构：/scada/view3d 读已发布，/scada/preview3d/:code 读草稿；
  画面内容来自 scene 表的 doc_json（scene_type='3d'）。
-->
<template>
  <!-- 运行页根容器：整页也作为全屏目标元素 -->
  <div ref="pageEl" class="scada-view3d">
    <!-- 顶部工具栏：画面选择/版本信息 + 刷新/全屏 -->
    <div class="view-toolbar">
      <div class="toolbar-left">
        <!-- 草稿预览：不进已发布下拉，只锁定当前这一幅 -->
        <template v-if="preview">
          <el-tag type="warning" size="small" effect="dark">{{ t("scada.edPreview") }}</el-tag>
          <span class="preview-name">{{ meta.name || picked }}</span>
        </template>
        <!-- 正式运行页：只列已发布的 3D 画面 -->
        <el-select
          v-else
          v-model="picked"
          filterable
          class="scene-pick"
          :placeholder="t('scada.viewPick')"
          :loading="optionsLoading"
          @change="pickScene"
        >
          <el-option
            v-for="s in options"
            :key="s.sceneCode"
            :label="`${s.sceneName}（${s.sceneCode}）`"
            :value="s.sceneCode"
          />
        </el-select>
        <el-tag v-if="meta.versionNo" type="success" size="small" effect="plain">v{{ meta.versionNo }}</el-tag>
        <el-tag v-if="meta.publishedAt" type="info" size="small" effect="plain">{{ meta.publishedAt }}</el-tag>
        <!-- 模型加载进度：GLB 体积大，进页面后仍在陆续到位 -->
        <el-tag v-if="progress.total && progress.done < progress.total" type="warning" size="small" effect="plain">
          {{ t("scada.scene3dModelProgress", { done: progress.done, total: progress.total }) }}
        </el-tag>
      </div>
      <div class="toolbar-right">
        <!-- 模型加载/配置问题：只做提示，不影响其余模型渲染 -->
        <el-button
          v-if="modelIssues.length"
          type="danger"
          plain
          size="small"
          @click="issueDrawer = true"
        >
          {{ t("scada.issues") }} {{ modelIssues.length }}
        </el-button>
        <el-button :icon="Aim" circle :title="t('scada.scene3dFitView')" @click="fitView" />
        <el-button :icon="Refresh" circle :disabled="!picked" :loading="loading" @click="load" />
        <el-button :icon="FullScreen" circle :title="t('scada.fullscreen')" @click="toggleFullscreen" />
      </div>
    </div>

    <!-- 数据源断开必须说出来：静默空白的场景会被当成「设备都没事」 -->
    <el-alert
      v-for="link in downLinks"
      :key="link.collectorId"
      :title="t('scada.linkDown', { name: link.name, msg: link.message || t('scada.linkUnknown') })"
      type="error"
      show-icon
      :closable="false"
      class="link-alert"
    />
    <!-- 归属对但采集器上没有的点位：数据永远不会变，必须提示 -->
    <el-alert
      v-if="missingTags.length"
      :title="t('scada.missingTags', { keys: missingTags.join(', ') })"
      type="warning"
      show-icon
      :closable="false"
      class="link-alert"
    />

    <div v-loading="loading" class="canvas-wrap" :style="canvasBg ? { background: canvasBg } : undefined">
      <!-- 加载失败时显示错误占位，并提供重试按钮 -->
      <el-empty v-if="fatal" :description="fatal">
        <el-button type="primary" @click="load">{{ t("scada.retry") }}</el-button>
      </el-empty>
      <!-- 未选择任何画面时的占位提示 -->
      <el-empty v-else-if="!picked" :description="t('scada.viewPick')" />
      <!-- 空场景：没有模型时给作者一句明确指引，画布仍然保留背景色 -->
      <div v-show="!fatal && picked" ref="hostEl" class="canvas-host">
        <div v-if="!loading && !hasModels" class="empty-hint">{{ t("scada.scene3dEmpty") }}</div>
      </div>
    </div>

    <!-- 问题抽屉：模型加载失败、节点在 glTF 里找不到等 -->
    <el-drawer v-model="issueDrawer" :title="t('scada.issues')" size="520px">
      <ul class="issue-list">
        <li v-for="(msg, i) in modelIssues" :key="i">{{ msg }}</li>
      </ul>
    </el-drawer>

    <!-- 2D 详情侧滑面板：节点 onClick=panel2d 时嵌入目标 2D 画面（doc §13.4） -->
    <Panel2D v-model:visible="panelVisible" :scene-code="panelCode" :preview="preview" @open="onPanelOpen" />
  </div>
</template>

<script setup lang="ts">
/**
 * 3D 运行页：只认 scene_type='3d' 的画面。
 *
 * 渲染交给 runtime3d/scene3d-runtime（与 3D 编辑器共用同一套装配逻辑）：
 * 这里负责拉内容、选中画面、全屏、把节点点击解析成动作。
 * 节点动作与 2D 事件同名同义（popup 弹窗 / scene3d 切换画面），另有 3D 专属的
 * panel2d（侧滑 2D 面板）与 camera（切相机预设）。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";
import { ElMessage } from "element-plus";
import { Aim, FullScreen, Refresh } from "@element-plus/icons-vue";
import { scadaApi } from "@/api/config";
import type { ScadaPublishedScene, ScadaSceneContent } from "@/api/config";
import { openScadaPopup } from "../runtime/popup-service";
import { createScene3DRuntime } from "../runtime3d/scene3d-runtime";
import type { Scene3DPickResult, Scene3DRuntime } from "../runtime3d/scene3d-runtime";
import { attachScene3DBinding } from "../runtime3d/binding3d";
import type { Binding3DFile, Scene3DBindingHandle } from "../runtime3d/binding3d";
import type { ScadaDoc3DFull } from "../runtime3d/types";
import type { LinkInfo } from "@/utils/collectorPool";
import { openScenePreview, openScenePreview3D, openSceneView, sceneTabTitle, setSceneTabTitle } from "../utils/open-tab";
import Panel2D from "./components/Panel2D.vue";

defineOptions({ name: "ScadaView3D" });

const { t } = useI18n();
const route = useRoute();
const router = useRouter();

const pageEl = ref<HTMLElement>();
/** three.js canvas 的宿主容器 */
const hostEl = ref<HTMLElement>();
/** 当前选中的画面编码 */
const picked = ref("");
/** 画面内容加载中开关 */
const loading = ref(false);
/** 致命错误文案（内容拉取失败 / 类型不符） */
const fatal = ref("");
/** 已发布 3D 画面下拉选项 */
const options = ref<ScadaPublishedScene[]>([]);
/** 下拉选项加载开关 */
const optionsLoading = ref(false);
/** 模型加载进度（GLB 逐个到位） */
const progress = reactive({ done: 0, total: 0 });
/** 模型加载与节点配置问题 */
const modelIssues = ref<string[]>([]);
/** 2D 详情侧滑面板：开关与目标编码 */
const panelVisible = ref(false);
const panelCode = ref("");
/** 问题抽屉开关 */
const issueDrawer = ref(false);
/** 画面元信息：版本号/发布时间/名称 */
const meta = reactive({ versionNo: 0, publishedAt: "", name: "" });
/** 采集器连接状态（顶部红色告警条） */
const links = ref<LinkInfo[]>([]);
/** 采集器上缺失的点位 */
const missingTags = ref<string[]>([]);
/** 当前断线采集器 */
const downLinks = computed(() => links.value.filter(l => l.state === "down"));
/** 当前 3D 文档（保存/重载时整体替换） */
let doc: ScadaDoc3DFull = {};
/**
 * 是否有可渲染的模型（空场景给提示）。
 * doc 是普通变量（不进 ref，避免 Vue 代理 three.js 对象），computed 捕不到它的变化，
 * 这里必须用 ref 在装载后手动同步，否则提示会永远停在首帧的“没有模型”。
 */
const hasModels = ref(false);
/** 画布留白背景：跟随场景背景色（透明背景时留空用浅色兜底），不用死黑 */
const canvasBg = ref("#0b1220");

/** 是否处于草稿预览模式（预览路由或带 ?preview=1） */
const preview = computed(() => route.name === "ScadaPreview3D" || String(route.query.preview ?? "") === "1");

/**
 * three.js 运行时实例放普通变量，不进 ref/reactive：
 * Vue 的深层代理会包住类实例与 WebGL 句柄，既拖慢每帧写入又可能让 dispose 拿不回原对象。
 */
let runtime: Scene3DRuntime | null = null;
/** 3D 绑定会话（数据订阅 + 属性写入） */
let bindingHandle: Scene3DBindingHandle | null = null;
/** 待定位节点：?focus=NODE_ID 且模型尚未加载完时暂存，进度到齐后再对准 */
let focusId = "";

// ======== 装载 ========

/** 拉取已发布画面列表，只保留 3D 类型 */
async function loadOptions(): Promise<void> {
  optionsLoading.value = true;
  try {
    const res: any = await scadaApi.scene.published({ sceneType: "3d" });
    options.value = Array.isArray(res?.Data) ? res.Data : [];
  } catch {
    options.value = [];
  } finally {
    optionsLoading.value = false;
  }
}

/** 节点点击：动作语义与 2D 事件一致（弹窗/切换画面），另有 3D 专属的侧滑面板与相机预设 */
function onNodeClick(hit: Scene3DPickResult): void {
  const action = hit.node?.onClick;
  if (!action || action.type === "none") return;
  if (action.type === "camera" && action.cameraId) {
    runtime?.applyCamera(action.cameraId);
    return;
  }
  if (action.type === "popup" && action.sceneCode) {
    void openScadaPopup({ code: action.sceneCode, preview: preview.value });
    return;
  }
  if (action.type === "panel2d" && action.sceneCode) {
    panelCode.value = action.sceneCode;
    panelVisible.value = true;
    return;
  }
  if (action.type === "scene3d" && action.sceneCode) {
    void openLinkedScene(action.sceneCode, action.focus);
    return;
  }
  // 打开链接：只允许站内路径（与 2D 事件同一套校验），例如跳到带参视频页
  if (action.type === "url") {
    const url = String(action.url ?? "").trim();
    if (!url) {
      ElMessage.error(t("scada.edEventUrlMissing"));
      return;
    }
    if (!url.startsWith("/") || url.startsWith("//")) {
      ElMessage.error(t("scada.edEventUrlInvalid"));
      return;
    }
    void router.push(url);
  }
}

/** 2D 面板内切画面：关面板后按目标类型重新分流 */
function onPanelOpen(code: string, focus?: string): void {
  void openLinkedScene(code, focus);
}

/**
 * 打开节点配置的目标画面：按编码查一次内容确定是 2D 还是 3D，
 * 再按当前模式走对应预览/正式运行页（target 未发布/不存在时给出明确提示）。
 * focus 透传给 3D 目标页，用于相机对准设备节点。
 */
async function openLinkedScene(code: string, focus?: string): Promise<void> {
  if (!code || code === picked.value) return;
  try {
    const res: any = await scadaApi.scene.content({ sceneCode: code, preview: preview.value });
    const target: ScadaSceneContent = res?.Data;
    if (!target?.sceneCode) throw new Error("empty");
    const name = target.sceneName || code;
    if (preview.value) {
      const label = t("scada.edPreview");
      if (target.sceneType === "3d") openScenePreview3D(router, code, name, label, focus);
      else openScenePreview(router, code, name, label);
      return;
    }
    // 正式运行：2D/3D 都改开正式运行页（单例标签），3D→3D 原地换画面即可
    const label = t("scada.actionView");
    if (target.sceneType !== "3d") openSceneView(router, code, name, label);
    else pickScene(code, focus);
  } catch {
    ElMessage.error(t("scada.targetScreenUnpublished", { id: code }));
  }
}

/** 销毁渲染实例与绑定会话，并清空状态 */
function destroy(): void {
  bindingHandle?.dispose();
  bindingHandle = null;
  runtime?.dispose();
  runtime = null;
  hasModels.value = false;
  canvasBg.value = "#0b1220";
  panelVisible.value = false;
  panelCode.value = "";
  progress.done = 0;
  progress.total = 0;
  modelIssues.value = [];
  links.value = [];
  missingTags.value = [];
}

/** 重新加载当前画面：先销毁旧场景，再拉内容、装配 three.js */
async function load(): Promise<void> {
  destroy();
  fatal.value = "";
  meta.versionNo = 0;
  meta.publishedAt = "";
  meta.name = "";
  doc = {};
  if (!picked.value) return;

  loading.value = true;
  try {
    const res: any = await scadaApi.scene.content({ sceneCode: picked.value, preview: preview.value });
    const content: ScadaSceneContent = res?.Data;
    if (!content) throw new Error(t("scada.emptyContent"));
    if (content.sceneType !== "3d") throw new Error(t("scada.scene3dBadType"));

    meta.versionNo = content.versionNo;
    meta.publishedAt = content.publishedAt ?? "";
    meta.name = content.sceneName || content.sceneCode;
    doc = (content.doc ?? {}) as ScadaDoc3DFull;
    hasModels.value = (doc.models ?? []).length > 0;
    // 画布外留白跟随背景色，避免深色背景配灰边、浅色背景配黑边
    canvasBg.value =
      doc.stage?.background?.type === "transparent" ? "" : doc.stage?.background?.color || "#0b1220";

    await nextTick();
    const container = hostEl.value;
    if (!container) throw new Error(t("scada.noContainer"));

    runtime = await createScene3DRuntime(container, doc, {
      onNodeClick,
      onIssue: msg => modelIssues.value.push(msg),
      onProgress: (done, total) => {
        progress.done = done;
        progress.total = total;
        if (done === total) {
          // 2D→3D 联动：模型全部就绪后再对准目标设备（加载中查找会落空）
          if (focusId) {
            runtime?.focusNode(focusId);
            focusId = "";
          }
          // 模型就绪后重算一次：加载期间到达的值帧因节点未就位被跳过
          bindingHandle?.reapply();
        }
      }
    });
    // ?focus=NODE_ID：从 2D 画面跳进来时定位到设备；模型未就绪则等进度到齐再对准
    focusId = String(route.query.focus ?? "").trim();
    if (focusId) runtime.focusNode(focusId);
    // 运行时实时刷新一个「模型数」标签用不到，这里只把进度初始化成清单长度
    progress.total = (doc.models ?? []).length;

    // 3D 绑定：与 2D 同构的求值链，值帧到达后直接写 three.js 节点属性
    const bindingFile = content.binding as unknown as Binding3DFile | undefined;
    bindingHandle = await attachScene3DBinding(bindingFile, runtime, `scada-3d-${Date.now()}`, {
      onIssue: msg => modelIssues.value.push(msg),
      onLink: next => (links.value = next),
      expectedModels: (doc.models ?? []).length
    });
    if (bindingHandle.missing.length) missingTags.value = [...new Set([...missingTags.value, ...bindingHandle.missing])];
    // 模型已全部命中缓存时不会再触发 onProgress，这里主动写一次初始值
    bindingHandle.reapply();
  } catch (e: any) {
    fatal.value = e?.message ?? String(e);
  } finally {
    loading.value = false;
  }
}

/** 下拉切换画面：只同步地址，真正的装载交给路由 watch，避免双载 */
function pickScene(code: string, focus?: string): void {
  if (!code) return;
  const query: Record<string, any> = { ...route.query };
  delete query.id;
  delete query.sceneCode;
  delete query.focus;
  query.code = code;
  if (focus) query.focus = focus;
  void router.replace({ query }).catch(() => undefined);
}

/** 适配视图：把全部模型框进视野（模型尺寸千差万别，工具栏随时能找回全景） */
function fitView(): void {
  runtime?.fitView();
}

/** 切换页面全屏状态 */
function toggleFullscreen(): void {
  const el = pageEl.value;
  if (!el) return;
  if (document.fullscreenElement) void document.exitFullscreen();
  else void el.requestFullscreen?.();
}

// ======== 生命周期 ========

/** 页面启动装配：确定要装入的画面 → 装载内容 */
async function boot(): Promise<void> {
  if (!preview.value) await loadOptions();
  // 预览把编码放路径参数；运行页支持 ?code= / ?sceneCode= / ?id=
  const paramCode = String(route.params.code ?? "");
  const queryCode = String(route.query.code ?? route.query.sceneCode ?? "");
  const code = paramCode || queryCode;
  const queryId = Number(route.query.id ?? 0);
  if (code) {
    picked.value = code;
  } else if (queryId > 0) {
    try {
      const res: any = await scadaApi.scene.content({ id: queryId, preview: preview.value });
      const content: ScadaSceneContent = res?.Data;
      if (content?.sceneCode) picked.value = content.sceneCode;
    } catch {
      /* 落回下拉手动选择 */
    }
  }
  if (!preview.value && !picked.value && options.value.length === 1) picked.value = options.value[0].sceneCode;
  if (picked.value) await load();
}

onMounted(boot);

/**
 * 预览标签标题：{画面名}-预览。刷新后标签是按路由 meta 重建的（只有「查看组态」），
 * 拿到真实画面名后补回来，避免多个 3D 预览标签长得一样。
 */
watch(
  () => meta.name,
  name => {
    if (route.name !== "ScadaPreview3D" || !name) return;
    setSceneTabTitle(route.path, sceneTabTitle(name, t("scada.edPreview")));
  }
);

/** 两条路由共用同一组件：参数变化时组件实例复用，必须按新地址重新装载 */
watch(
  () => route.fullPath,
  () => {
    if (route.name !== "ScadaView3D" && route.name !== "ScadaPreview3D") return;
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
.scada-view3d {
  display: flex;
  flex-direction: column;
  height: calc(100vh - 130px);
  padding: 12px;
  background: var(--el-bg-color);

  &:fullscreen {
    height: 100vh;
    background: var(--el-bg-color);
  }

  /* 顶部工具栏：左右分组、可换行 */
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

    .scene-pick {
      width: 320px;
    }

    .preview-name {
      font-size: 13px;
      font-weight: 600;
      color: var(--el-text-color-primary);
    }
  }

  /* 采集器断线/缺点位告警条间距 */
  .link-alert {
    margin-bottom: 8px;
  }

  /* 画布外区：占满剩余高度，three.js 画布内嵌居中；底色由画面背景色控制（透明/未加载时用浅色兜底） */
  .canvas-wrap {
    display: flex;
    flex: 1;
    min-height: 0;
    overflow: hidden;
    background: var(--el-fill-color-lighter);
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 6px;
  }

  /* three.js 宿主：canvas 由运行器按画布比例居中创建，多余区域留白 */
  .canvas-host {
    position: relative;
    flex: 1;
    min-width: 0;
    overflow: hidden;
  }

  /* 空场景提示：居中浮在画布上，不拦截鼠标（轨道控制仍可用） */
  .empty-hint {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    font-size: 14px;
    color: var(--el-text-color-secondary);
    pointer-events: none;
  }

  /* 问题抽屉列表 */
  .issue-list {
    margin: 0;
    padding-left: 18px;
    font-size: 13px;
    line-height: 1.9;
    color: var(--el-text-color-regular);
  }
}
</style>

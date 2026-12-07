<!--
  日期 2026-12-05
  作者：范范zwf
  作用：【组态运行】全局弹窗里的单幅画面：独立 runner + 数据源，随组件卸载释放
-->
<template>
  <div class="popup-window">
    <!-- 加载/解析失败：保留错误说明，不再挂任何监听 -->
    <el-empty v-if="fatal" :image-size="60" :description="fatal" />
    <template v-else>
      <!-- 采集器断线/无实例时明确说出来，避免把最后一帧当成实时值 -->
      <el-alert
        v-if="linkDown"
        :title="t('scada.popupLinkDown')"
        type="error"
        show-icon
        :closable="false"
        class="popup-alert"
      />
      <el-alert
        v-else-if="noCollector"
        :title="t('scada.popupNoCollector')"
        type="warning"
        show-icon
        :closable="false"
        class="popup-alert"
      />
      <!-- 3D 画面：three.js canvas 宿主，节点点击与 3D 运行页同一套动作语义 -->
      <div v-if="is3D" ref="host3dEl" class="popup-window-host popup-window-host3d">
        <!-- 空场景与加载中要给不同提示：GLB 几十 MB 时空白画布容易被当成“没模型” -->
        <div v-if="empty3d" class="popup-empty3d">{{ t("scada.scene3dEmpty") }}</div>
        <div v-else-if="progress3d.total && progress3d.done < progress3d.total" class="popup-empty3d">
          {{ t("scada.scene3dModelProgress", { done: progress3d.done, total: progress3d.total }) }}
        </div>
      </div>
      <!-- 2D 画面：SVG 宿主，binding-runner 直接往里注入净化后的 svg -->
      <div v-else ref="hostEl" class="popup-window-host" />
      <!-- 运行告警：弹窗没有抽屉，收成右上角角标；悬浮展开明细（级别/元素/属性/点位/说明） -->
      <el-popover
        v-if="issues.length"
        placement="bottom-end"
        :width="440"
        trigger="hover"
        :show-arrow="false"
        :append-to="popupTeleport"
        popper-class="scada-issue-popover"
      >
        <template #reference>
          <span class="popup-issues">
            <el-tag type="warning" effect="dark">{{ t("scada.popupIssues", { n: issues.length }) }}</el-tag>
          </span>
        </template>
        <div class="scada-issue-panel">
          <header class="scada-issue-head">
            <span class="scada-issue-title">{{ t("scada.popupIssuesTitle") }}</span>
            <span class="scada-issue-counts">
              <el-tag size="small" type="danger">{{ errorCount }} {{ t("scada.levelError") }}</el-tag>
              <el-tag size="small" type="warning">{{ warnCount }} {{ t("scada.levelWarn") }}</el-tag>
            </span>
          </header>
          <div class="scada-issue-list">
            <div v-for="(issue, idx) in issues" :key="`${issue.elementId}|${issue.prop}|${issue.msg}|${idx}`" class="scada-issue-item">
              <div class="scada-issue-meta">
                <el-tag size="small" :type="issue.level === 'error' ? 'danger' : 'warning'">
                  {{ issue.level === "error" ? t("scada.levelError") : t("scada.levelWarn") }}
                </el-tag>
                <span v-if="issue.elementId" class="scada-issue-el">{{ t("scada.popupIssueElement", { id: issue.elementId }) }}</span>
                <span v-if="issue.prop" class="scada-issue-prop">{{ t("scada.popupIssueProp", { prop: issue.prop }) }}</span>
              </div>
              <div v-if="issue.tag" class="scada-issue-tag">{{ t("scada.popupIssueTag", { tag: issue.tag }) }}</div>
              <div class="scada-issue-msg">{{ issue.msg }}</div>
            </div>
          </div>
        </div>
      </el-popover>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";
import { ElMessage } from "element-plus";
import { scadaApi } from "@/api/config";
import type { RunnerIssue } from "../runtime/binding-runner";
import { attachSceneRuntime, disposeSceneRuntime } from "../runtime/scene-runtime";
import type { SceneRuntimeHandle } from "../runtime/scene-runtime";
import { runScadaAction } from "../runtime/action-runner";
import type { ScadaActionHost } from "../runtime/action-runner";
import { closeAllScadaPopups, closeScadaPopup, openScadaPopup } from "../runtime/popup-service";
import type { ScadaPopupEntry } from "../runtime/popup-service";
import { createScene3DRuntime } from "../runtime3d/scene3d-runtime";
import type { Scene3DPickResult, Scene3DRuntime } from "../runtime3d/scene3d-runtime";
import { attachScene3DBinding } from "../runtime3d/binding3d";
import type { Binding3DFile, Scene3DBindingHandle } from "../runtime3d/binding3d";
import type { ScadaDoc3DFull } from "../runtime3d/types";
import { is3DScene, openScenePreview3D, openSceneView3D, switchSceneView } from "../utils/open-tab";

defineOptions({ name: "ScadaPopupWindow" });

const props = defineProps<{ popup: ScadaPopupEntry }>();
const { t } = useI18n();
const route = useRoute();
const router = useRouter();

const hostEl = ref<HTMLElement>();
/** 3D canvas 宿主：与 2D 的 SVG 宿主互斥，同一弹窗只渲染其中一种 */
const host3dEl = ref<HTMLElement>();
/** 当前弹窗是不是 3D 画面：正文在 content.doc，2D 正文在 svgXml */
const is3D = computed(() => props.popup.content?.sceneType === "3d");
/** 3D 空场景提示（画面里一个模型都没有） */
const empty3d = ref(false);
/** 3D 模型加载进度：GLB 体积大，加载期间给明确进度而不是一片空白 */
const progress3d = reactive({ done: 0, total: 0 });
const fatal = ref("");
const issues = ref<RunnerIssue[]>([]);
const linkDown = ref(false);
const noCollector = ref(false);
/** 错误/告警计数：问题明细气泡头部展示 */
const errorCount = computed(() => issues.value.filter(item => item.level === "error").length);
const warnCount = computed(() => issues.value.length - errorCount.value);
/** 气泡的 Teleport 目标：全屏时跟随 fullscreenElement，否则 body */
const popupTeleport = ref<HTMLElement | string>("body");
/** 组件是否还活着：内容加载是异步的，回来时可能已被关闭 */
let alive = true;
let runtime: SceneRuntimeHandle | null = null;
/** 3D 运行时与绑定会话：只在 3D 弹窗里存在，卸载时一并释放 */
let runtime3d: Scene3DRuntime | null = null;
let binding3d: Scene3DBindingHandle | null = null;

/** 全屏进出时同步气泡挂载点（全屏下 body 子树不渲染，必须挪进去才看得见） */
function syncPopupTeleport(): void {
  popupTeleport.value = document.fullscreenElement instanceof HTMLElement ? document.fullscreenElement : "body";
}

/** 采集器上定位不到的点位：逐条列入问题，悬浮明细里能看到具体 tag */
function addMissing(tags: string[]): void {
  for (const tag of tags) {
    const msg = t("scada.popupIssueMissingTag");
    if (issues.value.some(item => item.tag === tag && item.msg === msg)) continue;
    issues.value.push({ level: "warn", elementId: "", prop: "", tag, msg });
  }
}

/** 3D 模型/节点问题：与 2D 同用右上角明细气泡，没有元素与点位信息 */
function addModelIssue(msg: string): void {
  if (!msg || issues.value.some(item => item.msg === msg)) return;
  issues.value.push({ level: "warn", elementId: "", prop: "", msg });
}

/** 弹窗内「切换画面」：先关全部弹窗，再让主运行页按路由统一重载 */
async function openScreen(code: string, focus?: string): Promise<void> {
  const name = route.name;
  // 2D/3D 运行页都可以当宿主：目标类型由下面的分流决定
  const hostNames = ["ScadaView", "ScadaPreview", "ScadaView3D", "ScadaPreview3D"];
  if (!hostNames.includes(String(name))) {
    ElMessage.warning(t("scada.popupOpenScreenOnly"));
    return;
  }
  if (!props.popup.preview) {
    try {
      const res: any = await scadaApi.scene.published({});
      const list = Array.isArray(res?.Data) ? res.Data : [];
      if (!list.some((item: any) => item.sceneCode === code)) {
        ElMessage.error(t("scada.targetScreenUnpublished", { id: code }));
        return;
      }
    } catch {
      // 列表拉取失败不阻断切换：真正的准入还会由 scene.content 再拦一次
    }
  }
  closeAllScadaPopups();
  // 目标是 3D 时改开 3D 运行页：与 2D 运行页那边同一条分流规则
  if (await is3DScene(code, props.popup.preview)) {
    if (props.popup.preview) openScenePreview3D(router, code, code, t("scada.edPreview"), focus);
    else openSceneView3D(router, code, code, t("scada.actionView"), focus);
    return;
  }
  switchSceneView(router, code, props.popup.preview, t("scada.edPreview"));
}

/** 事件动作的宿主实现：跳转/弹窗/关闭由弹窗层处理，写值走共享执行器 */
const actionHost: ScadaActionHost = {
  openScreen: (code, focus) => void openScreen(code, focus),
  openPopup: code => void openScadaPopup({ code, preview: props.popup.preview }),
  closePanel: () => closeScadaPopup(props.popup.id)
};

/**
 * 3D 节点点击：弹窗里没有侧滑面板、也不能整页换画面，
 * 所以 popup/panel2d/scene3d 统一叠一层弹窗（弹窗现在 2D/3D 都能渲染），相机预设直接切。
 */
function onNodeClick3D(hit: Scene3DPickResult): void {
  const action = hit.node?.onClick;
  if (!action || action.type === "none") return;
  if (action.type === "camera" && action.cameraId) {
    runtime3d?.applyCamera(action.cameraId);
    return;
  }
  const code = String(action.sceneCode ?? "").trim();
  // 自己不重复叠层（与主运行页同一行为）
  if (!code || code === props.popup.code) return;
  void openScadaPopup({ code, preview: props.popup.preview });
}

/** 3D 弹窗装配：运行时 + 绑定与 3D 运行页同一条链路，只是宿主换成弹窗正文 */
async function mount3D(): Promise<void> {
  const container = host3dEl.value;
  if (!container) return;
  try {
    const doc = (props.popup.content.doc ?? {}) as ScadaDoc3DFull;
    empty3d.value = !(doc.models ?? []).length;
    const handle = await createScene3DRuntime(container, doc, {
      onNodeClick: onNodeClick3D,
      onIssue: addModelIssue,
      onProgress: (done, total) => {
        progress3d.done = done;
        progress3d.total = total;
        // 模型全部就绪后再写一次：加载期间到帧因节点未就位被跳过
        if (done === total) binding3d?.reapply();
      }
    });
    if (!alive) {
      handle.dispose();
      return;
    }
    runtime3d = handle;

    const bindingFile = props.popup.content.binding as unknown as Binding3DFile | undefined;
    const binding = await attachScene3DBinding(bindingFile, handle, `${props.popup.id}-3d`, {
      onIssue: addModelIssue,
      onLink: next => {
        linkDown.value = next.some(item => item.state === "down");
      },
      expectedModels: (doc.models ?? []).length
    });
    if (!alive) {
      binding.dispose();
      handle.dispose();
      return;
    }
    binding3d = binding;
    if (binding.missing.length) addMissing(binding.missing);
    // 模型命中缓存时不会再触发 onProgress，这里主动写一次初始值
    binding.reapply();
  } catch (e: any) {
    fatal.value = e?.message ?? String(e);
    // 失败后模板会移除 3D 宿主，渲染循环必须立即停掉，避免脱离 DOM 的 canvas 继续跑
    runtime3d?.dispose();
    runtime3d = null;
  }
}

onMounted(async () => {
  syncPopupTeleport();
  document.addEventListener("fullscreenchange", syncPopupTeleport);
  if (is3D.value) {
    await mount3D();
    return;
  }
  const container = hostEl.value;
  if (!container) return;
  try {
    const handle = await attachSceneRuntime(props.popup.content, container, props.popup.id, {
      onIssue: issue => issues.value.push(issue),
      onLink: (_links, source) => {
        linkDown.value = source.downAll();
        // 握手被拒后才知道「归属对但采集器上没有」的点位：补进问题明细
        addMissing(source.missing);
      },
      onAction: (action, elementId, source, ownerId) => void runScadaAction(action, source, ownerId, elementId, actionHost)
    });
    if (!alive) {
      disposeSceneRuntime(handle);
      return;
    }
    runtime = handle;
    linkDown.value = handle.source.downAll();
    noCollector.value = !handle.connected && handle.runner.tags().length > 0;
    // 握手后才会知道「归属对但采集器上没有」的点位：逐条列入问题，明细里带具体 tag
    addMissing(handle.source.missing);
  } catch (e: any) {
    fatal.value = e?.message ?? String(e);
  }
});

onBeforeUnmount(() => {
  alive = false;
  document.removeEventListener("fullscreenchange", syncPopupTeleport);
  binding3d?.dispose();
  binding3d = null;
  runtime3d?.dispose();
  runtime3d = null;
  disposeSceneRuntime(runtime);
  runtime = null;
});
</script>

<style scoped lang="scss">
/* 弹窗正文：纵向排列，SVG 占满剩余空间 */
.popup-window {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 6px;
  width: 100%;
  height: 100%;
  min-height: 0;
}

.popup-alert {
  flex-shrink: 0;
}

/* SVG 宿主：等比铺满，preserveAspectRatio 负责留边 */
.popup-window-host {
  display: flex;
  flex: 1;
  align-items: center;
  justify-content: center;
  min-height: 0;
  overflow: hidden;

  :deep(svg) {
    display: block;
    width: 100%;
    height: 100%;
  }
}

/* 3D 画面宿主：canvas 铺满，底色与引擎默认底色一致，加载瞬间不闪白 */
.popup-window-host3d {
  position: relative;
  background: #0b1220;

  :deep(canvas) {
    display: block;
    width: 100%;
    height: 100%;
  }
}

/* 3D 空场景提示：画布保留背景色，居中一句话 */
.popup-empty3d {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 0 16px;
  font-size: 13px;
  color: rgb(255 255 255 / 65%);
  text-align: center;
  pointer-events: none;
}

/* 运行告警角标：不挡画面主体，悬浮展开明细（气泡样式见文件末尾全局块） */
.popup-issues {
  position: absolute;
  top: 4px;
  right: 6px;
  z-index: 1;
  display: inline-flex;
  cursor: help;
}
</style>

<style lang="scss">
/* 问题明细气泡：内容 Teleport 到 body/fullscreenElement，scoped 样式无法穿透，故用前缀类做全局样式 */
.scada-issue-popover.el-popper {
  max-width: min(460px, calc(100vw - 24px));
}

.scada-issue-popover .scada-issue-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 6px;
}

.scada-issue-popover .scada-issue-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}

.scada-issue-popover .scada-issue-counts {
  display: flex;
  gap: 6px;
}

.scada-issue-popover .scada-issue-list {
  max-height: min(320px, calc(100vh - 220px));
  padding-right: 2px;
  overflow-y: auto;
}

.scada-issue-popover .scada-issue-item {
  padding: 8px 0;
  border-top: 1px solid var(--el-border-color-lighter);
}

.scada-issue-popover .scada-issue-item:first-child {
  padding-top: 0;
  border-top: 0;
}

.scada-issue-popover .scada-issue-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.scada-issue-popover .scada-issue-el,
.scada-issue-popover .scada-issue-prop {
  max-width: 180px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.scada-issue-popover .scada-issue-tag {
  margin-top: 4px;
  font-size: 12px;
  color: var(--el-color-primary);
  word-break: break-all;
}

.scada-issue-popover .scada-issue-msg {
  margin-top: 2px;
  font-size: 12px;
  line-height: 1.5;
  color: var(--el-text-color-primary);
  white-space: pre-wrap;
  word-break: break-word;
}
</style>

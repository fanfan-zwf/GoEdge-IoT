<!--
  日期 2026-11-22
  作者：范范zwf
  作用：【组态查看】画面运行页：实时数据渲染、告警提示、事件交互、全屏
-->
<template>
  <!-- 运行页根容器：整页也作为全屏目标元素（pageEl） -->
  <div ref="pageEl" class="scada-view">
    <!-- 顶部工具栏：左侧画面选择/版本信息，右侧刷新/问题列表/全屏 -->
    <div class="view-toolbar">
      <div class="toolbar-left">
        <!-- 草稿预览：不进已发布下拉，只锁定当前这一幅 -->
        <template v-if="preview">
          <el-tag type="warning" size="small" effect="dark">{{ t("scada.edPreview") }}</el-tag>
          <span class="preview-name">{{ meta.name || picked }}</span>
        </template>
        <!-- 正式运行页：下拉选择已发布画面，切换后重新装载 -->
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
        <!-- 当前画面版本号标签 -->
        <el-tag v-if="meta.versionNo" type="success" size="small" effect="plain">v{{ meta.versionNo }}</el-tag>
        <el-tag v-if="meta.publishedAt" type="info" size="small" effect="plain">{{ meta.publishedAt }}</el-tag>
      </div>
      <div class="toolbar-right">
        <!-- AI 助手：只读问答抽屉；无 ai:chat 权限时按钮不渲染 -->
        <el-button v-perms="'ai:chat'" :icon="ChatDotRound" @click="aiDrawer = true">
          {{ t("menus.pureAi") }}
        </el-button>
        <!-- 手动重载当前画面（重新拉内容并重建订阅） -->
        <el-button :icon="Refresh" circle :disabled="!picked" :loading="loading" @click="load" />
        <!-- 打开右侧「问题」抽屉，角标显示错误条数 -->
        <el-button :icon="Tickets" :disabled="!issues.length" @click="issueDrawer = true">
          {{ t("scada.issues") }}
          <el-badge v-if="issueErrors" :value="issueErrors" type="danger" class="issue-badge" />
        </el-button>
        <!-- 整页进入/退出浏览器全屏 -->
        <el-button :icon="FullScreen" circle :title="t('scada.fullscreen')" @click="toggleFullscreen" />
      </div>
    </div>

    <!-- 数据源断开必须说出来：静默空白的画面在现场会被当成"设备都没事" -->
    <el-alert
      v-for="link in downLinks"
      :key="link.collectorId"
      :title="t('scada.linkDown', { name: link.name, msg: link.message || t('scada.linkUnknown') })"
      type="error"
      show-icon
      :closable="false"
      class="link-alert"
    >
      <template #default>
        <el-button size="small" type="danger" plain @click="retry(link.collectorId)">
          {{ t("scada.retry") }}
        </el-button>
      </template>
    </el-alert>
    <el-alert
      v-if="missingTags.length"
      :title="t('scada.missingTags', { keys: missingTags.join(', ') })"
      type="warning"
      show-icon
      :closable="false"
      class="link-alert"
    />

    <div v-loading="loading" class="canvas-wrap">
      <!-- 加载失败时显示错误占位，并提供重试按钮 -->
      <el-empty v-if="fatal" :description="fatal">
        <el-button type="primary" @click="load">{{ t("scada.retry") }}</el-button>
      </el-empty>
      <!-- 未选择任何画面时的占位提示 -->
      <el-empty v-else-if="!picked" :description="t('scada.viewPick')" />
      <!-- 运行时只往这个容器里塞净化后的 <svg>，Vue 不参与 SVG 内部渲染 -->
      <div v-show="!fatal && picked" ref="hostEl" class="canvas-host" />
    </div>

    <!-- 问题抽屉：列出绑定/表达式/类型转换产生的告警与错误 -->
    <el-drawer v-model="issueDrawer" :title="t('scada.issues')" size="560px">
      <el-table :data="issues" border size="small">
        <!-- 列：级别（error 红 / warning 黄） -->
        <el-table-column :label="t('scada.level')" width="80" align="center">
          <template #default="s">
            <el-tag :type="s.row.level === 'error' ? 'danger' : 'warning'" size="small">
              {{ s.row.level === "error" ? t("scada.levelError") : t("scada.levelWarn") }}
            </el-tag>
          </template>
        </el-table-column>
        <!-- 列：出问题的元素 uid（空表示非元素级问题） -->
        <el-table-column :label="t('scada.uid')" prop="elementId" width="150" show-overflow-tooltip />
        <!-- 列：出问题的属性名 -->
        <el-table-column :label="t('scada.field')" prop="prop" width="130" show-overflow-tooltip />
        <!-- 列：具体错误/告警文案 -->
        <el-table-column :label="t('scada.message')" prop="msg" min-width="200" show-overflow-tooltip />
      </el-table>
    </el-drawer>

    <!-- AI 助手抽屉：与 /ai/chat 共用聊天面板，带上当前画面名作为上下文；
         关闭只断开订阅，后台继续生成并落库，可在 AI 页面历史会话中切回续看 -->
    <el-drawer
      v-model="aiDrawer"
      :title="t('menus.pureAi')"
      size="460px"
      append-to-body
      destroy-on-close
      @closed="aiPanelRef?.detach()"
    >
      <AiChatPanel ref="aiPanelRef" embedded :context="{ sceneName: meta.name }" />
    </el-drawer>

    <!-- 弹窗画面由 App.vue 的全局宿主渲染：遮罩覆盖侧边栏/标签栏，切换页面时统 一关闭 -->
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";
import { ElMessage } from "element-plus";
import { ChatDotRound, FullScreen, Refresh, Tickets } from "@element-plus/icons-vue";
import AiChatPanel from "@/views/ai/components/AiChatPanel.vue";
import { scadaApi } from "@/api/config";
import type { ScadaPublishedScene, ScadaSceneContent } from "@/api/config";
import type { RunnerIssue } from "../runtime/binding-runner";
import type { BindingRunner } from "../runtime/binding-runner";
import type { CollectorPointSource } from "../runtime/point-source";
import { attachSceneRuntime } from "../runtime/scene-runtime";
import { runScadaAction } from "../runtime/action-runner";
import type { ScadaActionHost } from "../runtime/action-runner";
import { closeAllScadaPopups, openScadaPopup } from "../runtime/popup-service";
import type { LinkInfo } from "@/utils/collectorPool";
import { sceneTabTitle, setSceneTabTitle, switchSceneView } from "../utils/open-tab";
import { is3DScene, openScenePreview3D, openSceneView3D } from "../utils/open-tab";

defineOptions({ name: "ScadaView" });

const { t } = useI18n();
const route = useRoute();
const router = useRouter();

const pageEl = ref<HTMLElement>();
/** 整屏画面的 SVG 宿主容器（运行时直接向其中注入 SVG） */
const hostEl = ref<HTMLElement>();
/** 当前选中的画面编码 */
const picked = ref("");
/** 画面内容加载中开关 */
const loading = ref(false);
/** 致命错误文案（加载失败时展示占位） */
const fatal = ref("");
/** 已发布画面下拉选项 */
const options = ref<ScadaPublishedScene[]>([]);
/** 下拉选项加载开关 */
const optionsLoading = ref(false);
/** 运行时问题收集（绑定失败/类型不符/采集器异常等） */
const issues = ref<RunnerIssue[]>([]);
/** 问题抽屉开关 */
const issueDrawer = ref(false);
/** AI 助手抽屉开关 */
const aiDrawer = ref(false);
/** AI 面板：关闭抽屉时中止流式生成 */
const aiPanelRef = ref<InstanceType<typeof AiChatPanel>>();
/** 采集器上缺失的点位 tag 列表 */
const missingTags = ref<string[]>([]);
/** 各采集器连接状态（连线/断线信息） */
const links = ref<LinkInfo[]>([]);
/** 画面元信息：版本号/发布时间/名称，用于页头标签展示 */
const meta = reactive({ versionNo: 0, publishedAt: "", name: "" });

/**
 * 草稿预览：预览路由本身是 /scada/preview/:code（scene.content 带 preview=true
 * 才能拿到未发布内容）；兼容旧链接上的 ?preview=1。
 */
/** 是否处于草稿预览模式（预览路由或带 ?preview=1） */
const preview = computed(() => route.name === "ScadaPreview" || String(route.query.preview ?? "") === "1");

/** 错误级问题的数量（用于工具栏角标） */
const issueErrors = computed(() => issues.value.filter(i => i.level === "error").length);
/** 当前断线的采集器列表（用于顶部红色告警条） */
const downLinks = computed(() => links.value.filter(l => l.state === "down"));

/**
 * 运行时实例一律放普通变量/Map，绝不进 ref/reactive：
 * Vue 的深层代理会包住类实例、DOM 引用与定时器句柄，既拖慢写入又可能让 dispose 拿不回原对象。
 */
let mainRunner: BindingRunner | null = null;
/** 整屏画面的数据源（负责订阅采集器、读写点位） */
let mainSource: CollectorPointSource | null = null;
/** 运行时实例自增序号，用于生成唯一 ownerId */
let seq = 0;

// ======== 装载 ========

/** 拉取已发布画面列表，填充画面下拉选项 */
async function loadOptions() {
  optionsLoading.value = true;
  try {
    const res: any = await scadaApi.scene.published({});
    options.value = Array.isArray(res?.Data) ? res.Data : [];
  } catch {
    options.value = [];
  } finally {
    optionsLoading.value = false;
  }
}

/** 合并问题列表：按「级别+元素+属性+文案」去重，避免同一问题重复刷屏 */
function joinIssues(list: RunnerIssue[]) {
  for (const issue of list) {
    const key = `${issue.level}|${issue.elementId}|${issue.prop}|${issue.msg}`;
    if (!issues.value.some(i => `${i.level}|${i.elementId}|${i.prop}|${i.msg}` === key)) issues.value.push(issue);
  }
}

/** 整屏宿主：跳转走路由；弹窗交给全局宿主；整屏没有可关的弹窗 */
const mainActionHost: ScadaActionHost = {
  openScreen: (code, focus) => openScreen(code, focus),
  openPopup: code => openPopup(code),
  closePanel: () => ElMessage.warning(t("scada.closePanelOnScreen"))
};

/**
 * 挂载整屏画面：字典/runner/数据源都交给 scene-runtime 统一装配，
 * 这里只负责把问题、连接状态和事件动作接到页面上。
 */
async function attach(
  content: ScadaSceneContent,
  container: HTMLElement,
  ownerId: string
): Promise<{ runner: BindingRunner; source: CollectorPointSource }> {
  const handle = await attachSceneRuntime(content, container, ownerId, {
    onIssue: issue => joinIssues([issue]),
    onLink: (next, source, runner) => {
      links.value = next;
      // 握手被拒后才能查出「归属对但采集器上没有」的点位，补进提示条；
      // 否则页头只显示连接异常，看不出到底是哪个 tag 配错了
      if (source.missing.length) missingTags.value = [...new Set([...missingTags.value, ...source.missing])];
      // 值帧只在变化时推（首帧是全量快照），协议层 ping 不携带值：全部实例断线时清值回退 invalid/default，
      // 不能让画面停在最后一帧假装还在跑
      if (source.downAll()) runner.reset();
    },
    onAction: (action, elementId, source, owner) =>
      void runScadaAction(action, source, owner, elementId, mainActionHost)
  });

  joinIssues(handle.runner.issues);
  missingTags.value = [...new Set([...missingTags.value, ...handle.source.missing])];
  if (!handle.connected && handle.runner.tags().length) {
    joinIssues([{ level: "error", elementId: "", prop: "", msg: t("scada.noCollector") }]);
  }
  links.value = handle.source.links();
  return { runner: handle.runner, source: handle.source };
}

/** 重新加载整屏画面：先销毁旧实例、清空状态，再拉取内容并重新挂载 */
async function load() {
  destroyAll();
  fatal.value = "";
  issues.value = [];
  missingTags.value = [];
  if (!picked.value) return;

  loading.value = true;
  try {
    const res: any = await scadaApi.scene.content({ sceneCode: picked.value, preview: preview.value });
    const content: ScadaSceneContent = res?.Data;
    if (!content?.svgXml) throw new Error(t("scada.emptyContent"));

    meta.versionNo = content.versionNo;
    meta.publishedAt = content.publishedAt ?? "";
    meta.name = content.sceneName || content.sceneCode;

    await nextTick();
    const container = hostEl.value;
    if (!container) throw new Error(t("scada.noContainer"));

    const { runner, source } = await attach(content, container, `scada-main-${++seq}`);
    mainRunner = runner;
    mainSource = source;
  } catch (e: any) {
    fatal.value = e?.message ?? String(e);
  } finally {
    loading.value = false;
  }
}

/** 重试断线的采集器（可指定单个，不传则全部） */
function retry(collectorId?: string) {
  mainSource?.retry(collectorId);
  window.setTimeout(() => (links.value = mainSource?.links() ?? []), 600);
}

/** 下拉切换画面：只同步地址，真正的装载交给路由 watch，避免双载 */
function pickScene(code: string): void {
  if (!code) return;
  const query = { ...route.query };
  delete query.id;
  delete query.sceneCode;
  query.code = code;
  void router.replace({ query }).catch(() => undefined);
}

/** 切换页面全屏状态 */
function toggleFullscreen() {
  const el = pageEl.value;
  if (!el) return;
  if (document.fullscreenElement) void document.exitFullscreen();
  else void el.requestFullscreen?.();
}

// ======== 事件动作（v2 扩展字段） ========

/**
 * 事件 openScreen：校验已发布、同屏忽略、关全部弹窗后同步 URL，由路由 watch 统一重载。
 * 目标是 3D 时 SVG 画布装不下，按当前模式改开 3D 预览/正式运行页（双向联动入口）；
 * focus 是目标 3D 画面里要定位的节点 ID，2D 目标忽略。
 */
async function openScreen(code: string, focus?: string): Promise<void> {
  if (!preview.value && !options.value.some(item => item.sceneCode === code)) {
    ElMessage.error(t("scada.targetScreenUnpublished", { id: code }));
    return;
  }
  if (code === picked.value) return;
  closeAllScadaPopups();
  if (await is3DScene(code, preview.value)) {
    if (preview.value) openScenePreview3D(router, code, code, t("scada.edPreview"), focus);
    else openSceneView3D(router, code, code, t("scada.actionView"), focus);
    return;
  }
  switchSceneView(router, code, preview.value, t("scada.edPreview"));
}

/** 事件 popupPanel：交给 App.vue 的全局弹窗宿主；preview 跟随当前页面 */
function openPopup(code: string): void {
  void openScadaPopup({ code, preview: preview.value });
}

/** 销毁全部运行时实例（切画面/离开页面时调用），并清空元信息 */
function destroyAll() {
  // 弹窗挂在 App.vue，和主画面同属一次运行会话：主画面重载/切走时一并关闭
  closeAllScadaPopups();
  mainSource?.stop();
  mainRunner?.dispose();
  mainSource = null;
  mainRunner = null;
  meta.versionNo = 0;
  meta.publishedAt = "";
  meta.name = "";
}

// ======== 生命周期 ========

/** 页面启动装配：确定要装入的画面 → 装载内容 → 生成连接状态 */
async function boot(): Promise<void> {
  if (!preview.value) await loadOptions();
  // 预览把画面编码放在路径参数里（多个预览标签靠 params 区分），运行页仍支持 query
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
  links.value = mainSource?.links() ?? [];
}

onMounted(boot);

/**
 * 同一页面组件被两条路由共用（/scada/view 直接访问、/scada/preview/:code 预览标签），
 * 路由之间切换时组件实例会被复用，不会重挂，必须按新参数重新装载；
 * 路由已离开则直接忽略。
 */
watch(
  () => route.fullPath,
  () => {
    if (route.name !== "ScadaView" && route.name !== "ScadaPreview") return;
    destroyAll();
    picked.value = "";
    fatal.value = "";
    issues.value = [];
    loading.value = false;
    void boot();
  }
);

/**
 * 预览标签标题：{画面名}-预览。从画面管理进来时标签已建好，
 * 刷新后标签是按路由 meta 重建的（只有“查看组态”），拿到画面名后补回来。
 */
watch(
  () => meta.name,
  name => {
    if (route.name !== "ScadaPreview" || !name) return;
    setSceneTabTitle(route.path, sceneTabTitle(name, t("scada.edPreview")));
  }
);

onBeforeUnmount(() => {
  destroyAll();
  if (document.fullscreenElement) void document.exitFullscreen();
});
</script>

<style lang="scss" scoped>
/* 运行页容器：纵向铺满视口，全屏时高度改成 100vh */
.scada-view {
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

    .issue-badge {
      margin-left: 6px;
    }
  }

  /* 采集器断线/缺点位告警条间距 */
  .link-alert {
    margin-bottom: 8px;
  }

  /* 画布外区：白底卡片感，占满剩余高度 */
  .canvas-wrap {
    display: flex;
    flex: 1;
    min-height: 0;
    overflow: hidden;
    background: var(--el-fill-color-lighter);
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 6px;
  }

  /* 整屏 SVG 宿主：内容居中，SVG 自动等比铺满 */
  .canvas-host {
    display: flex;
    flex: 1;
    align-items: center;
    justify-content: center;
    min-width: 0;
    overflow: hidden;

    // 按比例缩放：preserveAspectRatio 默认 xMidYMid meet，宽高交给容器即可自动留边
    :deep(svg) {
      display: block;
      width: 100%;
      height: 100%;
    }
  }
}
</style>

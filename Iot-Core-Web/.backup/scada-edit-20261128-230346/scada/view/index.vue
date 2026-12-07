<template>
  <div class="scada-view">
    <div class="view-toolbar">
      <div class="toolbar-left">
        <el-select
          v-model="picked"
          filterable
          class="screen-pick"
          :placeholder="t('scada.viewPick')"
          :loading="optionsLoading"
          @change="load"
        >
          <el-option v-for="s in options" :key="s.screenKey" :label="`${s.name}（${s.screenKey}）`" :value="s.screenKey" />
        </el-select>
        <el-tag v-if="meta.version" type="success" size="small" effect="plain">v{{ meta.version }}</el-tag>
        <el-tag v-if="meta.loadedAt" type="info" size="small" effect="plain">{{ meta.loadedAt }}</el-tag>
      </div>
      <div class="toolbar-right">
        <el-button :icon="Refresh" circle :disabled="!picked" @click="load" />
        <el-button :icon="Tickets" :disabled="!issues.length" @click="issueDrawer = true">
          {{ t("scada.issues") }}
          <el-badge v-if="issueErrors" :value="issueErrors" type="danger" class="issue-badge" />
        </el-button>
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
      :title="missingText"
      type="warning"
      show-icon
      :closable="false"
      class="link-alert"
    />

    <div v-loading="loading" class="canvas-wrap">
      <el-empty v-if="fatal" :description="fatal">
        <el-button type="primary" @click="load">{{ t("scada.retry") }}</el-button>
      </el-empty>
      <el-empty v-else-if="!picked" :description="t('scada.viewPick')" />
      <!-- 运行时把清洗后的 <svg> 挂进这个容器；容器由页面持有，内容由引擎填充 -->
      <div ref="hostEl" class="canvas-host" :class="{ hidden: fatal || !picked }" />
    </div>

    <el-drawer v-model="issueDrawer" :title="t('scada.issues')" size="560px">
      <el-table :data="issues" border size="small">
        <el-table-column :label="t('scada.level')" width="80" align="center">
          <template #default="s">
            <el-tag :type="s.row.level === 'error' ? 'danger' : 'warning'" size="small">
              {{ s.row.level === "error" ? t("scada.levelError") : t("scada.levelWarn") }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('scada.uid')" prop="uid" width="140" show-overflow-tooltip />
        <el-table-column :label="t('scada.field')" prop="field" width="150" show-overflow-tooltip />
        <el-table-column :label="t('scada.message')" prop="msg" min-width="200" show-overflow-tooltip />
      </el-table>
    </el-drawer>

    <!-- 面板栈：每个面板一个独立 Runtime，关面板即 dispose + 退订，不与整屏共用规则表 -->
    <el-dialog
      v-for="p in panels"
      :key="p.id"
      v-model="p.visible"
      :title="p.title"
      :modal="p.modal"
      :append-to-body="true"
      :width="p.width ? `${p.width}px` : '520px'"
      class="panel-dialog"
      @closed="dropPanel(p.id)"
    >
      <div :ref="(el: any) => bindPanelHost(p.id, el)" class="panel-host" :style="panelStyle(p)" />
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute } from "vue-router";
import { ElMessage, ElMessageBox } from "element-plus";
import { Refresh, Tickets } from "@element-plus/icons-vue";
import { scadaApi, mediaApi } from "@/api/config";
import type { ScadaContent, ScadaScreen } from "@/api/config";
import { ScadaRuntime } from "../runtime";
import type { RuntimeHost, RuntimeIssue, ScadaPanelRequest, ScadaWriteRequest } from "../runtime";
import { collectorPool } from "@/utils/collectorPool";
import type { LinkInfo } from "@/utils/collectorPool";
import { hasPerms } from "@/utils/auth";
import { useUserStoreHook } from "@/store/modules/user";

defineOptions({ name: "ScadaView" });

const { t } = useI18n();
const route = useRoute();

/**
 * 当前账号权限码：图元上的 data-perm 就在运行期用它裁剪。
 * 权限是登录时拿到的，挂载期间不会变，传快照即可。
 */
function runtimePerms(): string[] {
  return [...(useUserStoreHook().permissions ?? [])];
}

/**
 * 图片映射的 key → 预签名地址。没权限或请求失败都返 null，
 * 运行时据此保留上一张图，不让一次解析失败把画面刷成空框。
 */
async function resolveMedia(key: string): Promise<string | null> {
  if (!hasPerms("config:media:url")) return null;
  try {
    const res: any = await mediaApi.url({ key });
    return res?.Data?.url ?? null;
  } catch {
    return null;
  }
}

const hostEl = ref<HTMLElement>();
const picked = ref("");
const loading = ref(false);
const fatal = ref("");
const options = ref<ScadaScreen[]>([]);
const optionsLoading = ref(false);
const issues = ref<RuntimeIssue[]>([]);
const issueDrawer = ref(false);
const missingTags = ref<string[]>([]);
const links = ref<LinkInfo[]>([]);
const meta = reactive({ version: 0, loadedAt: "" });

const issueErrors = computed(() => issues.value.filter(i => i.level === "error").length);
const downLinks = computed(() => links.value.filter(l => l.state === "down"));
const missingText = computed(() => t("scada.missingTags", { keys: missingTags.value.join(", ") }));

/**
 * 运行时实例绝不放进 ref/reactive：Vue 会把类实例深层代理掉，
 * 里面的 WeakMap、Element 引用与 requestAnimationFrame 句柄全都会走代理读写，
 * 既拖慢刷 DOM 又可能让 dispose 拿不回原对象。
 */
let mainRuntime: ScadaRuntime | null = null;
const panelRuntimes = new Map<string, ScadaRuntime>();
const panelHosts = new Map<string, HTMLElement>();
/** 跳转码 / screenKey → screenKey，openScreen 与 popupPanel 都靠它认目标 */
let refMap = new Map<string, string>();

interface PanelView {
  id: string;
  /** 目标面板的 screenKey，同一面板不重复弹两份靠它认 */
  key: string;
  visible: boolean;
  title: string;
  modal: boolean;
  width: number;
  height: number;
}
const panels = reactive<PanelView[]>([]);

function panelStyle(p: PanelView): Record<string, string> {
  return {
    height: p.height ? `${p.height}px` : "auto",
    width: p.width ? `${p.width}px` : "100%"
  };
}

// ======== 装载 ========

async function loadOptions() {
  optionsLoading.value = true;
  try {
    const res: any = await scadaApi.screen.query({
      screenType: "screen",
      onlyPublished: true,
      status: 1,
      page: 0,
      pageSize: 0
    });
    options.value = res?.Data?.list ?? [];
  } catch {
    options.value = [];
  } finally {
    optionsLoading.value = false;
  }
}

/** 画面既可按 screenKey 也可按跳转码引用（规范里 openScreen 常用码），一次把两张表并起来 */
async function loadRefs() {
  try {
    const res: any = await scadaApi.screen.query({ page: 0, pageSize: 0, onlyPublished: true });
    const list: ScadaScreen[] = res?.Data?.list ?? [];
    const m = new Map<string, string>();
    for (const s of list) {
      m.set(s.screenKey, s.screenKey);
      if (s.code) m.set(s.code, s.screenKey);
    }
    refMap = m;
  } catch {
    refMap = new Map();
  }
}

function resolveScreen(id: string): string {
  return refMap.get(id) ?? id;
}

async function load() {
  destroyAll();
  if (!picked.value) return;
  loading.value = true;
  fatal.value = "";
  issues.value = [];
  missingTags.value = [];
  try {
    const res: any = await scadaApi.screen.content(picked.value);
    const content: ScadaContent = res?.Data;
    if (!content?.svg) throw new Error(t("scada.emptyContent"));

    await collectorPool.collectors();
    collectorPool.setRoutes(content.tags ?? [], content.missingTags ?? []);
    missingTags.value = content.missingTags ?? [];
    meta.version = content.version;
    meta.loadedAt = content.loadedAt ?? "";

    await nextTick();
    const container = hostEl.value;
    if (!container) throw new Error(t("scada.noContainer"));

    // closePanel 只对面板有意义，整屏没有"自己这个面板"可关，传空串由 host 里判
    const rt = new ScadaRuntime({
      container,
      content,
      nullText: "--",
      perms: runtimePerms(),
      resolveMedia,
      host: makeHost(() => "")
    });
    rt.mount();
    mainRuntime = rt;
    issues.value = [...rt.issues];
    subscribe(rt);
  } catch (e: any) {
    fatal.value = e?.message ?? String(e);
  } finally {
    loading.value = false;
    links.value = collectorPool.states();
  }
}

/** 订阅并把当前连接状态立刻回灌一次，避免提示条慢一帧 */
function subscribe(rt: ScadaRuntime) {
  const tags = rt.tags();
  // 一个点位都没绑就别去连采集器：白占服务端的订阅句柄，还平白多一条活动连接
  if (!tags.length) return;
  const ok = collectorPool.subscribe(rt.id, tags, {
    onValues: batch => rt.setValues(Object.entries(batch)),
    onLink: () => {
      links.value = collectorPool.states();
    }
  });
  if (!ok) {
    issues.value.push({ level: "error", uid: "", field: "collector", msg: t("scada.noCollector") });
    links.value = collectorPool.states();
  }
}

function retry(collectorId?: string) {
  collectorPool.retry(collectorId);
  window.setTimeout(() => (links.value = collectorPool.states()), 600);
}

// ======== 宿主动作 ========

/**
 * closeId 回的是“这个运行时属于哪个面板视图”，而不是 ScadaRuntime.id：
 * 面板条目在 push 时就有 id，而 rt.id 是引擎自增拼的，两者不同源。
 * 拿 rt.id 去比对面板 id 永远对不上，closePanel 动作就会静默失效。
 */
function makeHost(closeId: () => string): RuntimeHost {
  return {
    write: async (req: ScadaWriteRequest) => {
      if (!collectorPool.writable(req.tag)) {
        ElMessage.error(t("scada.writeDenied", { tag: req.tag }));
        return;
      }
      if (req.confirm) {
        try {
          await ElMessageBox.confirm(
            req.message || t("scada.writeConfirm", { tag: req.tag, value: String(req.value) }),
            t("common.warning"),
            { type: "warning", confirmButtonText: t("common.confirm"), cancelButtonText: t("common.cancel") }
          );
        } catch {
          return;
        }
      }
      try {
        await collectorPool.write(req.tag, req.value);
        ElMessage.success(t("scada.writeSuccess", { tag: req.tag }));
      } catch (e: any) {
        ElMessage.error(e?.message ?? t("scada.writeFailed"));
      }
    },
    openScreen: screenId => {
      const key = resolveScreen(screenId);
      if (!key) return void ElMessage.error(t("scada.targetScreenMissing", { id: screenId }));
      const hit = options.value.find(s => s.screenKey === key);
      if (!hit) return void ElMessage.error(t("scada.targetScreenUnpublished", { id: screenId }));
      picked.value = key;
      void load();
    },
    popupPanel: (req: ScadaPanelRequest) => void openPanel(req),
    closePanel: () => closePanelOf(closeId()),
    notify: (level, msg) => ElMessage[level](msg)
  };
}

// ======== 面板 ========

function bindPanelHost(id: string, el: HTMLElement | null) {
  if (el) panelHosts.set(id, el);
  else panelHosts.delete(id);
}

async function openPanel(req: ScadaPanelRequest): Promise<void> {
  const key = resolveScreen(req.panelId);
  // 已开着同一个面板就只提到最前，不重复建运行时（也不白拉一次内容）
  const exist = panels.find(p => p.key === key);
  if (exist) {
    exist.visible = true;
    return;
  }
  try {
    const res: any = await scadaApi.screen.content(key);
    const content: ScadaContent = res?.Data;
    if (!content?.svg) {
      ElMessage.error(t("scada.emptyContent"));
      return;
    }
    // 面板内容也可能带新的点位，路由表要先补上再挂载
    collectorPool.setRoutes(content.tags ?? [], content.missingTags ?? []);

    const id = `${key}-${Date.now()}-${panelRuntimes.size + 1}`;
    const modal = req.mode ? req.mode === "modal" : content.panelModal === 1;
    panels.push({
      id,
      key,
      visible: true,
      title: content.name || key,
      modal,
      width: req.width || content.panelWidth || 0,
      height: req.height || content.panelHeight || 0
    });

    await nextTick();
    const container = panelHosts.get(id);
    if (!container) return;
    const rt = new ScadaRuntime({
      container,
      content,
      nullText: "--",
      perms: runtimePerms(),
      resolveMedia,
      host: makeHost(() => id)
    });
    rt.mount();
    panelRuntimes.set(id, rt);
    subscribe(rt);
    if (rt.issues.length) issues.value = [...issues.value, ...rt.issues];
  } catch (e: any) {
    ElMessage.error(e?.message ?? t("scada.panelLoadFailed"));
  }
}

/** 空串 = 整屏自己的运行时在调 closePanel，没有可关的面板，明说比默不作声好 */
function closePanelOf(id: string) {
  if (!id) return void ElMessage.warning(t("scada.closePanelOnScreen"));
  const hit = panels.find(p => p.id === id);
  // 视图条目已经不在（遮罩关掉的同时又触发了一次动作）：直接回收运行时，别留活订阅
  if (!hit) return void dropPanel(id);
  hit.visible = false;
}

/** 关面板 = 退订 + dispose：规则表、值缓存、事件监听一个都不留 */
function dropPanel(id: string) {
  const rt = panelRuntimes.get(id);
  if (rt) {
    collectorPool.unsubscribe(rt.id);
    rt.dispose();
    panelRuntimes.delete(id);
  }
  panelHosts.delete(id);
  const idx = panels.findIndex(p => p.id === id);
  if (idx >= 0) panels.splice(idx, 1);
}

function destroyAll() {
  for (const p of [...panels]) dropPanel(p.id);
  if (mainRuntime) {
    collectorPool.unsubscribe(mainRuntime.id);
    mainRuntime.dispose();
    mainRuntime = null;
  }
  issues.value = [];
  meta.version = 0;
  meta.loadedAt = "";
}

onMounted(async () => {
  await Promise.all([loadOptions(), loadRefs(), collectorPool.collectors().catch(() => [])]);
  const q = String(route.query.screenKey ?? "");
  if (q) picked.value = resolveScreen(q);
  if (picked.value) await load();
  else if (options.value.length === 1) {
    picked.value = options.value[0].screenKey;
    await load();
  }
  links.value = collectorPool.states();
});

onBeforeUnmount(() => {
  destroyAll();
  links.value = collectorPool.states();
});
</script>

<style lang="scss" scoped>
.scada-view {
  display: flex;
  flex-direction: column;
  height: calc(100vh - 130px);
  padding: 12px;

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

    .screen-pick {
      width: 300px;
    }

    .issue-badge {
      margin-left: 6px;
    }
  }

  .link-alert {
    margin-bottom: 8px;
  }

  .canvas-wrap {
    display: flex;
    flex: 1;
    min-height: 0;
    overflow: auto;
    background: var(--el-fill-color-lighter);
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 6px;
  }

  .canvas-host {
    display: flex;
    flex: 1;
    align-items: center;
    justify-content: center;

    &.hidden {
      display: none;
    }

    // 让画面自己按容器宽度缩放，运行时不去猜屏幕分辨率
    :deep(svg) {
      width: 100%;
      height: 100%;
      max-height: 100%;
    }
  }

  .panel-host {
    display: flex;
    align-items: center;
    justify-content: center;
    min-height: 160px;
    overflow: auto;

    :deep(svg) {
      width: 100%;
      height: 100%;
    }
  }
}
</style>

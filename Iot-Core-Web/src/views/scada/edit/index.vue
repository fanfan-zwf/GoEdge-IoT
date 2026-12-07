<!--
  日期 2026-11-22
  作者：范范zwf
  作用：【编辑组态】组态编辑器主页面：画布 + 工具箱 + 属性面板 + 保存/发布
-->
<template>
  <!-- 编辑器根容器：启动时整体 loading，超时/错误时只显示占位 -->
  <div v-loading="booting" class="scada-editor">
    <!-- 启动失败占位：显示错误原因，并提供返回列表按钮 -->
    <div v-if="bootError" class="ed-fatal">
      <el-empty :description="bootError">
        <el-button type="primary" @click="goList">{{ t("scada.edBackList") }}</el-button>
      </el-empty>
    </div>

    <template v-else>
      <!-- ① 顶栏：画面身份 / 画布参数 / 文件类操作 -->
      <header class="ed-top">
        <div class="top-left">
          <!-- 返回画面列表 -->
          <el-button text :icon="Back" @click="goList">{{ t("scada.edBackList") }}</el-button>
          <el-divider direction="vertical" />

          <!-- 画面名称按钮：点击弹出画面设置（名称/宽高/背景色，需手动点「应用」生效） -->
          <el-popover v-model:visible="infoPop" placement="bottom-start" :width="300" trigger="click">
            <template #reference>
              <button type="button" class="scene-name" :title="t('scada.edSceneSetting')">
                {{ store.meta.sceneName || t("scada.edUntitled") }}
                <el-icon><ArrowDown /></el-icon>
              </button>
            </template>
            <!-- 画面设置面板：名称、画布宽高、背景色 + 应用按钮 -->
            <div class="scene-form">
              <div class="sf-row">
                <span class="sf-label">{{ t("scada.screenName") }}</span>
                <el-input v-model="form.sceneName" size="small" maxlength="60" />
              </div>
              <div class="sf-row">
                <span class="sf-label">{{ t("scada.canvasWidth") }}</span>
                <el-input-number v-model="form.width" size="small" :min="320" :max="7680" :controls="false" />
              </div>
              <div class="sf-row">
                <span class="sf-label">{{ t("scada.canvasHeight") }}</span>
                <el-input-number v-model="form.height" size="small" :min="240" :max="4320" :controls="false" />
              </div>
              <div class="sf-row">
                <span class="sf-label">{{ t("scada.edBackground") }}</span>
                <el-color-picker v-model="form.bgColor" size="small" />
              </div>
              <div class="sf-foot">
                <el-button size="small" type="primary" @click="applySceneSetting">{{ t("scada.edApply") }}</el-button>
              </div>
            </div>
          </el-popover>

          <!-- 画面编码标签 -->
          <el-tag size="small" effect="plain">{{ store.meta.sceneCode || "—" }}</el-tag>
          <!-- 发布状态标签：已发布显示版本号，已下线显示下线，其余显示草稿 -->
          <el-tag v-if="store.meta.status === 'published'" type="success" size="small" effect="plain">
            v{{ store.meta.versionNo }}
          </el-tag>
          <el-tag v-else-if="store.meta.status === 'offline'" type="info" size="small" effect="plain">
            {{ t("scada.statusOffline") }}
          </el-tag>
          <el-tag v-else type="warning" size="small" effect="plain">{{ t("scada.vDraft") }}</el-tag>
          <!-- 未保存修改的脏标记（黄点） -->
          <span v-if="store.dirty" class="ed-dirty" :title="t('scada.edUnsaved')">●</span>
          <el-divider direction="vertical" />
          <!-- 画布尺寸按钮：点击同样打开画面设置 -->
          <button type="button" class="stage-btn" @click="openInfoPop">
            {{ store.stage.width }} × {{ store.stage.height }}
          </button>
        </div>

        <div class="top-right">
          <!-- 校验问题角标：有错显示错误数，无错有告警显示告警数，点击打开问题抽屉 -->
          <el-tag v-if="store.errorCount" type="danger" size="small" class="issue-chip" @click="issueDrawer = true">
            {{ t("scada.edErrorCount", { n: store.errorCount }) }}
          </el-tag>
          <el-tag
            v-else-if="store.warnCount"
            type="warning"
            size="small"
            class="issue-chip"
            @click="issueDrawer = true"
          >
            {{ t("scada.edWarnCount", { n: store.warnCount }) }}
          </el-tag>

          <!-- SVG 导入/导出：导入为追加到当前画布，导出为独立可打开的 .svg 文件 -->
          <el-button size="small" :icon="Upload" @click="pickImport">{{ t("scada.edImportSvg") }}</el-button>
          <el-button size="small" :icon="Download" @click="exportSvg">{{ t("scada.edExportSvg") }}</el-button>
          <!-- 隐藏的文件选择框，由「导入」按钮触发 -->
          <input ref="fileRef" type="file" accept=".svg,image/svg+xml" class="hidden-file" @change="onImportFile" />
          <el-divider direction="vertical" />

          <!-- 变更备注：保存/发布时一并提交，用于版本历史说明 -->
          <el-input
            v-model="changeNote"
            size="small"
            class="note-input"
            maxlength="120"
            :placeholder="t('scada.versionRemark')"
          />
          <!-- 版本历史抽屉入口（新画面未入库前禁用） -->
          <el-button size="small" :icon="Tickets" :disabled="!store.meta.id" @click="openVersions">
            {{ t("scada.versions") }}
          </el-button>
          <!-- 预览：先自动保存草稿，再在框架标签里打开运行页 -->
          <el-button size="small" :icon="View" :disabled="!store.meta.sceneCode" @click="openPreview">
            {{ t("scada.edPreview") }}
          </el-button>
          <!-- 保存：不可用时 hover 显示原因 -->
          <el-button
            size="small"
            type="primary"
            :icon="Check"
            :loading="store.saving"
            :disabled="!canSave"
            :title="saveBlockReason || undefined"
            @click="save()"
          >
            {{ t("scada.actionSave") }}
          </el-button>
          <!-- 发布：有修改先自动保存，再确认发布生成新版本 -->
          <el-button
            size="small"
            type="success"
            :icon="Promotion"
            :loading="publishing"
            :disabled="!canPublish"
            :title="canPublish ? undefined : publishBlockReason || undefined"
            @click="publish"
          >
            {{ t("scada.actionPublish") }}
          </el-button>
        </div>
      </header>

      <!-- ② 工作区：工具箱 / 画布 / 属性与绑定面板，左右两栏可拖拽改宽 -->
      <el-splitter class="ed-main">
        <!-- 左栏：基础图形工具，点击后在画布中心添加图元 -->
        <el-splitter-panel size="76px" min="64px" max="240px">
          <ToolBox @add="onAddShape" />
        </el-splitter-panel>

        <!-- 中栏：上方工具栏 + 下方 SVG 画布 -->
        <el-splitter-panel min="320px">
          <section class="ed-center">
            <!-- 工具栏：撤销重做、对齐/尺寸/分布/层级、剪贴板、网格开关等 -->
            <ToolBar
              :can-undo="store.canUndo"
              :can-redo="store.canRedo"
              :undo-label="store.undoLabel"
              :redo-label="store.redoLabel"
              :can-paste="canPaste"
              :selection-count="store.selection.ids.length"
              :element-count="store.elementIds.length"
              :grid-visible="store.gridVisible"
              :grid-size="store.gridSize"
              @undo="undo"
              @redo="redo"
              @align="onAlign"
              @size="onEqualSize"
              @distribute="onDistribute"
              @order="onOrder"
              @copy="onCopy"
              @paste="onPaste"
              @duplicate="onDuplicate"
              @remove="onRemove"
              @selectAll="onSelectAll"
              @clear="clearCanvas"
              @update:gridVisible="value => (store.gridVisible = value)"
              @update:gridSize="value => (store.gridSize = value)"
            />

            <!-- 画布：负责 SVG 渲染、选中/拖拽/缩放，事件向上抛给页面 -->
            <SvgCanvas
              ref="canvasRef"
              :grid-visible="store.gridVisible"
              :grid-size="store.gridSize"
              @ready="onReady"
              @selection="onSelection"
              @commit="onCommit"
              @change="onChange"
              @zoom="value => (store.zoom = value)"
              @remove="onRemoveElements"
              @duplicate="onDuplicateElements"
              @background="onBackgroundColor"
            />
          </section>
        </el-splitter-panel>

        <!-- 右栏：属性与绑定面板（选中图元的属性、数据绑定、事件配置） -->
        <el-splitter-panel size="336px" min="280px" max="560px">
          <aside class="ed-side">
            <BindingPanel
              :info="store.selection"
              :points="store.pointOptions"
              :issues="store.issues"
              @attr="onAttr"
              @title="onTitle"
              @commit="() => onCommit(t('scada.edChangeBind'))"
            />
          </aside>
        </el-splitter-panel>
      </el-splitter>
    </template>

    <!-- ③ 校验问题抽屉：列出校验器的错误/告警 -->
    <el-drawer v-model="issueDrawer" :title="t('scada.issues')" size="560px">
      <el-table :data="store.issues" border size="small">
        <!-- 列：级别 -->
        <el-table-column :label="t('scada.level')" width="80" align="center">
          <template #default="s">
            <el-tag :type="s.row.level === 'error' ? 'danger' : 'warning'" size="small">
              {{ s.row.level === "error" ? t("scada.levelError") : t("scada.levelWarn") }}
            </el-tag>
          </template>
        </el-table-column>
        <!-- 列：问题元素 uid / 属性名 / 文案 -->
        <el-table-column :label="t('scada.uid')" prop="elementId" width="150" show-overflow-tooltip />
        <el-table-column :label="t('scada.field')" prop="prop" width="130" show-overflow-tooltip />
        <el-table-column :label="t('scada.message')" prop="msg" min-width="200" show-overflow-tooltip />
      </el-table>
    </el-drawer>

    <!-- ④ 版本历史抽屉：列出发布版本，可回滚到指定版本 -->
    <el-drawer v-model="versionDrawer" :title="t('scada.versions')" size="520px">
      <div v-loading="versionLoading" class="version-body">
        <el-table :data="versions" border size="small">
          <!-- 列：版本号 -->
          <el-table-column :label="t('scada.version')" width="72" align="center">
            <template #default="s">v{{ s.row.versionNo }}</template>
          </el-table-column>
          <!-- 列：发布时间 / 变更备注 / 发布人 -->
          <el-table-column :label="t('scada.createdAt')" prop="createTime" width="150" />
          <el-table-column :label="t('scada.remark')" prop="changeNote" min-width="120" show-overflow-tooltip />
          <el-table-column :label="t('scada.createdBy')" prop="createdBy" width="110" show-overflow-tooltip />
          <!-- 操作列：回滚到该版本（二次确认后覆盖当前内容） -->
          <el-table-column :label="t('common.operation')" width="80" align="center">
            <template #default="s">
              <el-button link size="small" type="primary" @click="rollback(s.row as ScadaSceneVersion)">
                {{ t("scada.actionRollback") }}
              </el-button>
            </template>
          </el-table-column>
        </el-table>
        <el-empty v-if="!versionLoading && !versions.length" :image-size="60" :description="t('scada.noData')" />
      </div>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
/**
 * 组态编辑器页面（文档 §9）。
 *
 * 数据流单向且简单：
 *   画布 DOM ──serialize()──▶ 快照 ──push──▶ EditorHistory（页面里的非响应式实例）
 *   面板改绑定 ──upsertEntry──▶ store.binding ──commit──▶ 同一条快照通道
 *
 * 保存时把当前画布与绑定一起提交；撤销/重做是"整幅快照重新装载"，
 * 因此不会留下半截 transform 或监听器。历史栈不放进 Pinia，
 * 避免几十 KB 的 SVG 字符串被 Vue 的深层代理包一遍。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { onBeforeRouteLeave, useRoute, useRouter } from "vue-router";
import { ElMessage, ElMessageBox } from "element-plus";
import { ArrowDown, Back, Check, Download, Promotion, Tickets, Upload, View } from "@element-plus/icons-vue";
import { scadaApi } from "@/api/config";
import type { ScadaSceneContent, ScadaSceneVersion } from "@/api/config";
import { DEFAULT_STAGE } from "../types/view-config";
import { isValidSceneKey, suggestSceneKey } from "../utils/scene-key";
import { openScenePreview, retargetSceneEditor, sceneTabTitle, setSceneTabTitle } from "../utils/open-tab";
import type { AlignMode, DistributeMode, SizeMode } from "../utils/geometry";
import { BACKGROUND_ID, ScadaCanvas } from "./canvas";
import type { SelectionInfo } from "./canvas";
import { EditorHistory } from "./history";
import type { EditorSnapshot } from "./history";
import { useScadaEditorStore } from "./store";
import { type ShapeType } from "./factory";
import ToolBox from "./components/ToolBox.vue";
import ToolBar from "./components/ToolBar.vue";
import SvgCanvas from "./components/SvgCanvas.vue";
import BindingPanel from "./components/BindingPanel.vue";

defineOptions({ name: "ScadaEdit" });

const { t } = useI18n();
const route = useRoute();
const router = useRouter();
/** 编辑器全局状态（Pinia）：元信息、画布参数、绑定、选中、校验、历史标记 */
const store = useScadaEditorStore();

/** 画布组件引用（模板 ref，用后需自行判空） */
const canvasRef = ref<InstanceType<typeof SvgCanvas>>();
/** 隐藏的 SVG 导入文件框 */
const fileRef = ref<HTMLInputElement>();
/** 启动中（全页 loading） */
const booting = ref(true);
/** 启动失败文案（非空则整页显示占位） */
const bootError = ref("");
/** 发布中（发布按钮 loading） */
const publishing = ref(false);
/** 剪贴板是否可粘贴（由画布内部状态同步） */
const canPaste = ref(false);
/** 变更备注输入值（保存/发布时提交） */
const changeNote = ref("");
/** 校验问题抽屉开关 */
const issueDrawer = ref(false);
/** 版本历史抽屉开关 */
const versionDrawer = ref(false);
/** 版本列表加载开关 */
const versionLoading = ref(false);
/** 版本历史列表数据 */
const versions = ref<ScadaSceneVersion[]>([]);
/** 画面设置气泡开关 */
const infoPop = ref(false);

/** 画面设置表单：先编辑在本地，点「应用」才写回 store 与画布 */
const form = reactive({
  sceneName: "",
  width: DEFAULT_STAGE.width,
  height: DEFAULT_STAGE.height,
  bgColor: DEFAULT_STAGE.bgColor
});

let canvas: ScadaCanvas | null = null;
/** 服务端原文：首次装载用（画布为空时序列化结果只有背景） */
let pendingSvg = "";
/** 撤销/重做历史栈（容量 60，非响应式，避免大字符串被代理） */
const history = new EditorHistory(60);
/** 画布 ready 的 resolve 句柄（只响应一次） */
let resolveReady: ((instance: ScadaCanvas) => void) | null = null;
/** 画布 ready 的 Promise：boot 里 await 它，避免画布未就绪就装载 */
const readyPromise = new Promise<ScadaCanvas>(resolve => (resolveReady = resolve));

/**
 * 保存可用性。
 *
 * 注意：canvas 是普通变量（非响应式），这里必须先把 booting / meta / saving
 * 这些响应式依赖全部读一遍，再判断 canvas。若写成 `!!canvas && !booting.value && ...`，
 * 首次渲染时 canvas 还没就绪，`&&` 会短路，导致这些 ref/reactive 根本没被
 * computed 收集成依赖——computed 之后再也不会重算，保存/发布按钮就永久置灰。
 */
/** 保存按钮是否可用（画布就绪 + 非忙 + 元信息齐备） */
const canSave = computed(() => {
  const ready =
    !booting.value && !store.saving && !!store.meta.projectId && !!store.meta.sceneCode && !!store.meta.sceneName;
  return !!canvas && ready;
});
/** 发布按钮是否可用：必须已入库（有 id）且可保存 */
const canPublish = computed(() => {
  const ready = canSave.value && !publishing.value;
  return !!store.meta.id && ready;
});

/** 保存按钮不可用的原因：挂在按钮 title 上，避免出现「点了没反应」的错觉 */
const saveBlockReason = computed(() => {
  const busy = booting.value || store.saving;
  const projectId = store.meta.projectId;
  const sceneCode = store.meta.sceneCode;
  const sceneName = store.meta.sceneName;
  if (!canvas) return t("scada.edWaitReady");
  if (busy) return t("scada.edWaitReady");
  if (!projectId) return t("scada.edNoProject");
  if (!sceneCode) return t("scada.edNeedScene");
  if (!isValidSceneKey(sceneCode)) return t("scada.edBadCodeFix");
  if (!sceneName) return t("scada.edNeedName");
  return "";
});

/** 发布按钮不可用的原因：新画面还没有 id，必须先保存一次 */
const publishBlockReason = computed(() => {
  const id = store.meta.id;
  if (!id) return t("scada.edPublishFirst");
  return saveBlockReason.value;
});

/* ============================ 装载 ============================ */

onMounted(async () => {
  // 全局键盘快捷键 + 关页提醒
  window.addEventListener("keydown", onKeydown);
  window.addEventListener("beforeunload", onBeforeUnload);
  await boot();
});

onBeforeUnmount(() => {
  // 卸页时解绑全局监听，避免泄漏
  window.removeEventListener("keydown", onKeydown);
  window.removeEventListener("beforeunload", onBeforeUnload);
});

/** 画布 ready 回调：拿实例并兑现 Promise */
function onReady(instance: ScadaCanvas): void {
  canvas = instance;
  resolveReady?.(instance);
  resolveReady = null;
}

/** 启动流程：等画布就绪 → 按路由参数取内容或新建 → 装载画布 → 初始化历史栈与派生状态 */
async function boot(): Promise<void> {
  booting.value = true;
  bootError.value = "";
  try {
    await nextTick();
    canvas = await withTimeout(readyPromise, 5000);

    // 画面标识走路径参数（/scada/edit/:target）：纯数字按 id，否则按编码；
    // 标签 path 因此唯一，lay-tag 才能按 params 严格匹配出当前高亮的那个。
    // 旧链接把标识放在 query 里，一并兼容。
    const target = (
      String(route.params.target ?? "") ||
      String(route.query.id ?? "") ||
      String(route.query.sceneCode ?? route.query.code ?? "")
    ).trim();
    const id = /^\d+$/.test(target) ? Number(target) : 0;
    const sceneCode = id > 0 ? "" : target;
    const projectId = Number(route.query.projectId ?? 0);
    let created = false;

    if (id > 0) {
      try {
        applyContent(await fetchContent({ id }));
      } catch (e) {
        // 编码允许纯数字（如 "2024"）：按 id 取不到就把 target 当编码再试一次
        const byCode = await fetchContent({ sceneCode: target }).catch(() => null);
        if (!byCode) throw e;
        applyContent(byCode);
      }
    } else if (sceneCode) {
      try {
        applyContent(await fetchContent({ sceneCode }));
      } catch (e) {
        // 取不到就按"新建"处理：编码/名称/尺寸由管理页带过来
        if (!projectId) throw e;
        created = true;
        store.resetScene({
          projectId,
          projectCode: String(route.query.projectCode ?? ""),
          sceneCode,
          sceneName: String(route.query.sceneName ?? sceneCode),
          stage: {
            width: Number(route.query.width ?? 0) || DEFAULT_STAGE.width,
            height: Number(route.query.height ?? 0) || DEFAULT_STAGE.height,
            bgColor: DEFAULT_STAGE.bgColor
          }
        });
        pendingSvg = "";
      }
    } else {
      throw new Error(t("scada.edNeedScene"));
    }

    canvas.load(store.stage, pendingSvg);
    store.setElementIds(canvas.getIds());
    store.setSelection(canvas.selectionInfo());
    syncForm();
    history.reset(collectSnapshot());
    syncHistory();
    syncToolState();
    if (!created) store.markClean();
    canvas.fit();
    syncEditorTabTitle();
  } catch (e: any) {
    bootError.value = e?.message ?? String(e);
  } finally {
    booting.value = false;
  }
}

/**
 * 标签标题：{画面名}-编辑。
 * 从画面管理进来时列表已经建好标签（每个画面一条）；刷新后标签是按路由 meta
 * 重建的（标题只有“编辑组态”），这里用真实画面名补回来。
 */
function syncEditorTabTitle(): void {
  const name = store.meta.sceneName || store.meta.sceneCode;
  if (!name) return;
  setSceneTabTitle(route.path, sceneTabTitle(name, t("scada.actionEdit")));
}

// 画面设置里改名、回滚版本换内容，都会反映到 meta.sceneName，标签跟着走
watch(() => store.meta.sceneName, syncEditorTabTitle);

/** 拉取画面内容（预览模式，可拿未发布内容），无内容则报错 */
async function fetchContent(params: { id?: number; sceneCode?: string }): Promise<ScadaSceneContent> {
  const res: any = await scadaApi.scene.content({ ...params, preview: true });
  const content: ScadaSceneContent | undefined = res?.Data;
  if (!content) throw new Error(t("scada.emptyContent"));
  return content;
}

/** 把服务端内容写入 store，并暂存 SVG 原文供随后装载 */
function applyContent(content: ScadaSceneContent): void {
  store.applyScene(content);
  pendingSvg = content.svgXml ?? "";
}

/**
 * 非法编码的补救：code 建后不可改，但新画面还没入库，允许在保存时改成合法值。
 * 这里只改 store（连同 binding.sceneCode），**不动地址栏**：路径参数一变
 * 组件会重挂，而调用方（save）手上还拿着未提交的画布。
 * 已入库的画面上游建行时已校验，走不到这里；真碰到只能回列表重建。
 */
async function ensureSceneCode(): Promise<string | null> {
  const current = store.meta.sceneCode.trim();
  if (isValidSceneKey(current)) return current;
  if (store.meta.id) {
    ElMessage.error(t("scada.edBadCode"));
    return null;
  }
  let next = "";
  try {
    const res = await ElMessageBox.prompt(t("scada.edCodePrompt", { code: current }), t("scada.edCodePromptTitle"), {
      inputValue: suggestSceneKey(store.meta.sceneName || current),
      inputPattern: /^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/,
      inputErrorMessage: t("scada.codeRule"),
      confirmButtonText: t("scada.actionSave"),
      cancelButtonText: t("common.cancel")
    });
    next = String(res.value ?? "").trim();
  } catch {
    return null;
  }
  if (!isValidSceneKey(next)) return null;
  store.setMeta({ sceneCode: next });
  store.binding.sceneCode = next;
  return next;
}

/** 通用超时包装：超时则 reject，避免 boot 永久卡在等待画布 */
function withTimeout<T>(promise: Promise<T>, ms: number): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    const timer = window.setTimeout(() => reject(new Error(t("scada.noContainer"))), ms);
    promise.then(
      value => {
        window.clearTimeout(timer);
        resolve(value);
      },
      error => {
        window.clearTimeout(timer);
        reject(error);
      }
    );
  });
}

/* ============================ 快照与历史 ============================ */

/** 当前编辑器快照：画布序列化 SVG + 绑定数据深拷贝（防后续修改污染历史） */
function collectSnapshot(): EditorSnapshot {
  return {
    svg: canvas?.serialize() ?? pendingSvg,
    binding: JSON.parse(JSON.stringify(store.binding))
  };
}

/** 把历史栈可用性/标签同步到 store，驱动工具栏按钮 */
function syncHistory(): void {
  store.setHistoryState({
    canUndo: history.canUndo,
    canRedo: history.canRedo,
    undoLabel: history.undoLabel(),
    redoLabel: history.redoLabel()
  });
}

/** 同步「可粘贴」等画布派生状态 */
function syncToolState(): void {
  canPaste.value = canvas?.canPaste ?? false;
}

/** 一次操作结束：压一条快照（指纹相同自动丢弃），并刷新派生状态 */
function onCommit(label: string): void {
  store.syncPointRefs();
  if (history.push(label, collectSnapshot())) {
    store.markDirty();
    syncHistory();
  }
  if (canvas) store.setElementIds(canvas.getIds());
  syncToolState();
}

/** 无参数变更（画布已自行提交）时的标记：只标脏 + 刷新工具状态 */
function onChange(): void {
  store.markDirty();
  syncToolState();
}

/** 应用一份历史快照：整幅重新装载画布与绑定，再同步选中/历史/工具状态 */
function applySnapshot(snap: EditorSnapshot): void {
  if (!canvas) return;
  canvas.load(store.stage, snap.svg);
  store.replaceBindingFile(snap.binding);
  store.setElementIds(canvas.getIds());
  store.setSelection(canvas.selectionInfo());
  store.markDirty();
  syncHistory();
  syncToolState();
}

/** 撤销：弹出一条历史并应用 */
function undo(): void {
  const snap = history.undo();
  if (snap) applySnapshot(snap);
}

/** 重做：重放一条历史并应用 */
function redo(): void {
  const snap = history.redo();
  if (snap) applySnapshot(snap);
}

/* ============================ 画布回调 ============================ */

/** 画布选中变化：同步到 store 供右侧面板渲染 */
function onSelection(info: SelectionInfo): void {
  store.setSelection(info);
}

/** 面板修改属性：转交画布写入（commit=true 时才压历史） */
function onAttr(prop: string, value: string, commit: boolean): void {
  const id = store.selection.baseId;
  if (!canvas || !id) return;
  canvas.setAttr(id, prop, value, commit);
}

/** 面板修改标题（text 内容）：转交画布写入 */
function onTitle(value: string, commit: boolean): void {
  const id = store.selection.baseId;
  if (!canvas || !id) return;
  canvas.setTitle(id, value, commit);
}

/** 删除图元：连带清掉绑定与事件（随后 canvas 的 commit 会拍下清理后的快照） */
function onRemoveElements(ids: string[]): void {
  store.removeElementBindings(ids);
}

/** 复制图元后：把绑定与事件一并复制到新 id */
function onDuplicateElements(copies: Array<{ from: string; to: string }>): void {
  store.duplicateElementBindings(copies);
}

/** 画布背景色变更：写回 store */
function onBackgroundColor(color: string): void {
  store.setStage({ bgColor: color });
}

/** 工具箱添加图元：包围盒左上角统一落在画布 (0,0)，方便从原点开始摆放 */
function onAddShape(type: ShapeType): void {
  if (!canvas) return;
  canvas.addShape(type, 0, 0);
  syncToolState();
}

/** 复制选中图元到剪贴板（Ctrl+C） */
function onCopy(): void {
  canvas?.copySelected();
  syncToolState();
}

/** 粘贴剪贴板图元（Ctrl+V） */
function onPaste(): void {
  canvas?.paste();
  syncToolState();
}

/** 原地复制选中图元（Ctrl+D） */
function onDuplicate(): void {
  canvas?.duplicateSelected();
}

/** 删除选中图元（Delete） */
function onRemove(): void {
  canvas?.removeSelected();
}

/** 全选（Ctrl+A） */
function onSelectAll(): void {
  canvas?.selectAll();
}

/** 对齐选中图元（左/中/右/上/中/下） */
function onAlign(mode: AlignMode): void {
  canvas?.align(mode);
}

/** 等宽/等高/等尺寸 */
function onEqualSize(mode: SizeMode): void {
  canvas?.equalSize(mode);
}

/** 水平/垂直等间距分布 */
function onDistribute(mode: DistributeMode): void {
  canvas?.distribute(mode);
}

/** 层级调整：置顶/上移一层/下移一层/置底 */
function onOrder(op: "front" | "forward" | "backward" | "back"): void {
  canvas?.order(op);
}

/** 清空画布：除背景外全选后删除，删除前二次确认 */
async function clearCanvas(): Promise<void> {
  if (!canvas) return;
  const ids = canvas.getIds().filter(id => id !== BACKGROUND_ID);
  if (!ids.length) return;
  try {
    await ElMessageBox.confirm(t("scada.edClearConfirm", { n: ids.length }), t("common.warning"), {
      type: "warning",
      confirmButtonText: t("common.confirm"),
      cancelButtonText: t("common.cancel")
    });
  } catch {
    return;
  }
  canvas.setSelection(ids, ids[ids.length - 1]);
  canvas.removeSelected();
}

/* ============================ 画面设置 ============================ */

/** 打开画面设置气泡（先同步当前值到表单） */
function openInfoPop(): void {
  syncForm();
  infoPop.value = true;
}

/** 把 store 中的画面元信息与画布参数回填到设置表单 */
function syncForm(): void {
  form.sceneName = store.meta.sceneName;
  form.width = store.stage.width;
  form.height = store.stage.height;
  form.bgColor = store.stage.bgColor;
}

/** 应用画面设置：名称写回 meta，宽高/背景色写回 stage 与画布，并压一条历史 */
function applySceneSetting(): void {
  if (!canvas) return;
  const width = Math.max(320, Math.round(form.width || DEFAULT_STAGE.width));
  const height = Math.max(240, Math.round(form.height || DEFAULT_STAGE.height));
  store.setMeta({ sceneName: form.sceneName.trim() || store.meta.sceneName });
  store.setStage({ width, height, bgColor: form.bgColor });
  canvas.setStage({ ...store.stage });
  infoPop.value = false;
  onCommit(t("scada.edSceneSetting"));
}

/* ============================ 保存 / 发布 ============================ */

/** 保存画面（silent=true 时不弹成功提示）；返回是否成功，供发布/预览复用 */
async function save(silent = false): Promise<boolean> {
  if (!canvas) return false;
  if (!store.meta.sceneCode) {
    ElMessage.error(t("scada.edNeedScene"));
    return false;
  }
  if (!store.meta.sceneName.trim()) {
    ElMessage.error(t("scada.edNeedName"));
    return false;
  }
  // 后端 scadaCheckKey 会拒掉中文/空格等非法编码；新画面允许在这里改一次，不丢已画内容
  const prevTarget = String(route.params.target ?? "");
  const fixedCode = await ensureSceneCode();
  if (fixedCode == null) return false;
  if (store.errorCount > 0) {
    issueDrawer.value = true;
    ElMessage.error(t("scada.edBlockSave", { n: store.errorCount }));
    return false;
  }

  store.syncPointRefs();
  store.saving = true;
  try {
    const res: any = await scadaApi.scene.save({
      id: store.meta.id || undefined,
      projectId: store.meta.projectId,
      sceneCode: store.meta.sceneCode,
      sceneName: store.meta.sceneName.trim(),
      stageWidth: store.stage.width,
      stageHeight: store.stage.height,
      bgColor: store.stage.bgColor,
      svgXml: canvas.serialize(),
      binding: JSON.parse(JSON.stringify(store.binding)),
      changeNote: changeNote.value.trim() || undefined
    });
    const data = res?.Data ?? {};
    store.setMeta({
      id: Number(data.id ?? store.meta.id),
      sceneCode: data.sceneCode ?? store.meta.sceneCode,
      versionNo: Number(data.versionNo ?? store.meta.versionNo),
      status: data.created ? "draft" : store.meta.status
    });
    store.markClean();
    history.push(t("scada.actionSave"), collectSnapshot());
    syncHistory();
    changeNote.value = "";
    if (!silent) ElMessage.success(t("scada.edSaveOk", { v: store.meta.versionNo }));

    // 路径里带的是编码且编码刚被纠正过：把这一条标签和地址栏一起挪到新路径。
    // 放在保存之后做，因为路径一变组件会重挂，而此时内容已落库，重挂拉回来的就是刚存的。
    // （新建不再把 id 写回地址栏：用编码作为 target 同样能稳定回到这一幅）
    if (prevTarget && !/^\d+$/.test(prevTarget) && prevTarget !== store.meta.sceneCode) {
      retargetSceneEditor(
        router,
        route.path,
        store.meta.sceneCode,
        store.meta.sceneName,
        t("scada.actionEdit"),
        route.query
      );
    }
    return true;
  } catch (e: any) {
    ElMessage.error(e?.message ?? t("scada.edSaveFailed"));
    return false;
  } finally {
    store.saving = false;
  }
}

/** 发布：有未保存修改先保存，确认后生成新版本并刷新状态 */
async function publish(): Promise<void> {
  if (!store.meta.id || store.dirty) {
    const ok = await save(true);
    if (!ok) return;
  }
  if (!store.meta.id) return;

  try {
    await ElMessageBox.confirm(t("scada.publishConfirm", { name: store.meta.sceneName }), t("common.warning"), {
      type: "warning",
      confirmButtonText: t("common.confirm"),
      cancelButtonText: t("common.cancel")
    });
  } catch {
    return;
  }

  publishing.value = true;
  try {
    const res: any = await scadaApi.scene.publish({
      id: store.meta.id,
      changeNote: changeNote.value.trim() || undefined
    });
    const data = res?.Data ?? {};
    store.setMeta({
      status: "published",
      versionNo: Number(data.versionNo ?? store.meta.versionNo),
      publishedAt: nowText()
    });
    changeNote.value = "";
    ElMessage.success(t("scada.publishOk", { version: store.meta.versionNo }));
  } catch (e: any) {
    ElMessage.error(e?.message ?? t("scada.publishFailed"));
  } finally {
    publishing.value = false;
  }
}

/** 生成当前时间的 yyyy-MM-dd HH:mm:ss 文本（用于发布后页头展示） */
function nowText(): string {
  const d = new Date();
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}

/* ============================ 版本历史 ============================ */

/** 打开版本历史抽屉并拉取版本列表 */
async function openVersions(): Promise<void> {
  if (!store.meta.id) return;
  versionDrawer.value = true;
  versionLoading.value = true;
  try {
    const res: any = await scadaApi.scene.versions(store.meta.id);
    versions.value = Array.isArray(res?.Data?.list) ? res.Data.list : [];
  } catch (e: any) {
    versions.value = [];
    ElMessage.error(e?.message ?? t("scada.publishFailed"));
  } finally {
    versionLoading.value = false;
  }
}

/** 回滚到指定版本：确认后调接口，成功后重新拉取画面内容 */
async function rollback(row: ScadaSceneVersion): Promise<void> {
  try {
    await ElMessageBox.confirm(
      t("scada.rollbackConfirm", { name: store.meta.sceneName, v: row.versionNo }),
      t("common.warning"),
      {
        type: "warning",
        confirmButtonText: t("common.confirm"),
        cancelButtonText: t("common.cancel")
      }
    );
  } catch {
    return;
  }
  try {
    const res: any = await scadaApi.scene.rollback({ id: store.meta.id, versionNo: row.versionNo });
    const data = res?.Data ?? {};
    store.setMeta({ versionNo: Number(data.versionNo ?? store.meta.versionNo) });
    versionDrawer.value = false;
    await reloadContent();
    ElMessage.success(t("scada.rollbackSuccess"));
  } catch (e: any) {
    ElMessage.error(e?.message ?? t("scada.publishFailed"));
  }
}

/** 回滚/重新加载：回到服务端当前内容，历史栈重新起底 */
async function reloadContent(): Promise<void> {
  if (!canvas || !store.meta.id) return;
  try {
    applyContent(await fetchContent({ id: store.meta.id }));
    canvas.load(store.stage, pendingSvg);
    store.setElementIds(canvas.getIds());
    store.setSelection(canvas.selectionInfo());
    syncForm();
    history.reset(collectSnapshot());
    syncHistory();
    syncToolState();
    store.markClean();
  } catch (e: any) {
    ElMessage.error(e?.message ?? t("scada.emptyContent"));
  }
}

/* ============================ 预览 / 导入导出 ============================ */

/**
 * 预览：有改动先保存，再在框架标签栏里打开预览页。
 * 编辑标签是在画面管理列表里就建好的（标题「画面名-编辑」），
 * 跳走之后点那个标签就能回来，这里不再重复钉标签。
 */
async function openPreview(): Promise<void> {
  // 预览读的是已保存草稿：有改动或新画面还没入库时先存一次，顺带兜住非法编码
  if (store.dirty || !store.meta.id) {
    const ok = await save(true);
    if (!ok) return;
  }
  openScenePreview(router, store.meta.sceneCode, store.meta.sceneName, t("scada.edPreview"));
}

/** 导出 SVG 文件：导出前把媒体引用换成绝对地址，保证换机器打开可见 */
async function exportSvg(): Promise<void> {
  if (!canvas) return;
  // 导出文件可能被带走：先把媒体地址换成带完整 origin 的直读地址再落盘，
  // 否则拿到别的机器打开时图片全是空白。补 origin 失败也不拦导出（有多少写多少）
  const xml = await canvas.exportXml();
  const blob = new Blob([xml], { type: "image/svg+xml;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = `${store.meta.sceneCode || "scene"}.svg`;
  a.click();
  URL.revokeObjectURL(url);
}

/** 「导入」按钮：转去点击隐藏的文件选择框 */
function pickImport(): void {
  fileRef.value?.click();
}

/** 导入 SVG 文件：把图元追加到当前画布，提示导入数量 */
async function onImportFile(evt: Event): Promise<void> {
  const input = evt.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = "";
  if (!file || !canvas) return;
  try {
    const text = await file.text();
    const ids = canvas.importSvg(text);
    if (!ids.length) ElMessage.warning(t("scada.edImportEmpty"));
    else ElMessage.success(t("scada.edImportOk", { n: ids.length }));
  } catch (e: any) {
    ElMessage.error(e?.message ?? t("scada.edImportFailed"));
  }
}

/* ============================ 快捷键 / 离开守卫 ============================ */

/** 判断事件目标是否在输入类控件内（在里面不处理画布快捷键） */
function isTyping(target: EventTarget | null): boolean {
  const el = target as HTMLElement | null;
  if (!el || typeof el.closest !== "function") return false;
  return !!el.closest("input, textarea, select, [contenteditable='true']");
}

/** 全局快捷键：Ctrl+S/Z/Y/C/V/D/A/0、Delete/Backspace、Esc、方向键微调 */
function onKeydown(evt: KeyboardEvent): void {
  if (evt.isComposing || bootError.value) return;
  const mod = evt.ctrlKey || evt.metaKey;
  const key = evt.key.toLowerCase();

  // 保存不挑焦点：在输入框里按 Ctrl+S 也应该存
  if (mod && key === "s") {
    evt.preventDefault();
    void save();
    return;
  }
  if (isTyping(evt.target)) return;

  if (mod && key === "z") {
    evt.preventDefault();
    if (evt.shiftKey) redo();
    else undo();
    return;
  }
  if (mod && key === "y") {
    evt.preventDefault();
    redo();
    return;
  }
  if (mod && key === "c") {
    evt.preventDefault();
    onCopy();
    return;
  }
  if (mod && key === "v") {
    evt.preventDefault();
    canvas?.paste();
    return;
  }
  if (mod && key === "d") {
    evt.preventDefault();
    canvas?.duplicateSelected();
    return;
  }
  if (mod && key === "a") {
    evt.preventDefault();
    canvas?.selectAll();
    return;
  }
  if (mod && key === "0") {
    evt.preventDefault();
    canvas?.fit();
    return;
  }
  if (evt.key === "Delete" || evt.key === "Backspace") {
    evt.preventDefault();
    canvas?.removeSelected();
    return;
  }
  if (evt.key === "Escape") {
    canvas?.clearSelection();
    return;
  }

  const step = evt.shiftKey ? 10 : 1;
  if (evt.key === "ArrowLeft") {
    evt.preventDefault();
    canvas?.nudge(-step, 0);
  } else if (evt.key === "ArrowRight") {
    evt.preventDefault();
    canvas?.nudge(step, 0);
  } else if (evt.key === "ArrowUp") {
    evt.preventDefault();
    canvas?.nudge(0, -step);
  } else if (evt.key === "ArrowDown") {
    evt.preventDefault();
    canvas?.nudge(0, step);
  }
}

/** 关页提醒：有未保存修改时弹出浏览器原生确认框 */
function onBeforeUnload(evt: BeforeUnloadEvent): void {
  if (!store.dirty) return;
  evt.preventDefault();
  evt.returnValue = "";
}

/** 路由离开守卫：有未保存修改时让用户选「保存并离开/放弃/留页」 */
onBeforeRouteLeave(async () => {
  if (!store.dirty) return true;
  // 弹框结果先落到 action，再单独处理保存：save() 失败只返回 false 而不抛错，
  // 若和弹框写在同一个 try 里会被 catch 当成「关闭弹框」，静默放弃跳转——
  // 表现就是点菜单没反应、页面像打不开，所以这里必须把两条路径分开。
  let action = "close";
  try {
    await ElMessageBox.confirm(t("scada.edLeaveConfirm"), t("common.warning"), {
      type: "warning",
      confirmButtonText: t("scada.edLeaveSave"),
      cancelButtonText: t("scada.edLeaveDiscard"),
      distinguishCancelAndClose: true
    });
    action = "confirm";
  } catch (e) {
    // 只有「放弃修改」放行；右上角关闭留在当前页
    action = e === "cancel" ? "cancel" : "close";
  }
  if (action === "cancel") return true;
  if (action === "close") return false;
  const saved = await save(true);
  if (!saved) ElMessage.warning(t("scada.edLeaveBlocked"));
  return saved;
});

/** 返回画面列表页 */
function goList(): void {
  void router.push("/scada/screen");
}
</script>

<style scoped lang="scss">
/* 编辑器根容器：纵向铺满视口，禁止外层滚动 */
.scada-editor {
  display: flex;
  flex-direction: column;
  height: calc(100vh - 110px);
  overflow: hidden;
  background: var(--el-bg-color);
}

/* 启动失败占位：居中 */
.ed-fatal {
  display: flex;
  flex: 1;
  align-items: center;
  justify-content: center;
}

/* ---------------------------- 顶栏 ---------------------------- */

/* 顶栏：左右两端对齐 */
.ed-top {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
  justify-content: space-between;
  padding: 6px 12px;
  background: var(--el-bg-color-overlay);
  border-bottom: 1px solid var(--el-border-color-lighter);
}

/* 顶栏左右分组 */
.top-left,
.top-right {
  display: flex;
  gap: 6px;
  align-items: center;
  min-width: 0;
}

/* 画面名称/画布尺寸按钮：无边框按钮样式 */
.scene-name,
.stage-btn {
  display: inline-flex;
  gap: 4px;
  align-items: center;
  padding: 2px 6px;
  font-size: 13px;
  color: var(--el-text-color-primary);
  cursor: pointer;
  background: transparent;
  border: none;
  border-radius: 4px;

  &:hover {
    background: var(--el-fill-color-light);
  }
}

/* 画面名称：超长省略 */
.scene-name {
  max-width: 260px;
  overflow: hidden;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 画布尺寸：等宽字体小号 */
.stage-btn {
  font-family: var(--el-font-family-mono, monospace);
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

/* 脏标记黄点 */
.ed-dirty {
  font-size: 10px;
  color: var(--el-color-warning);
}

/* 问题角标可点击 */
.issue-chip {
  cursor: pointer;
}

/* 变更备注输入框宽度 */
.note-input {
  width: 160px;
}

/* 隐藏的文件选择框 */
.hidden-file {
  display: none;
}

/* 画面设置气泡内的表单行 */
.scene-form {
  .sf-row {
    display: flex;
    gap: 8px;
    align-items: center;
    margin-bottom: 8px;
  }

  .sf-label {
    flex: 0 0 64px;
    font-size: 12px;
    color: var(--el-text-color-regular);
    text-align: right;
  }

  .sf-foot {
    text-align: right;
  }
}

/* ---------------------------- 工作区 ---------------------------- */

/* 工作区：占满剩余高度 */
.ed-main {
  flex: 1;
  min-height: 0;

  /* 面板自己管滚动，避免 splitter 面板再套一层滚动条 */
  :deep(.el-splitter-panel) {
    overflow: hidden;
  }

  /* 分隔条自带 16px 拖拽热区，补上左右拖拽光标提示 */
  :deep(.el-splitter-bar__dragger) {
    cursor: col-resize;
  }
}

/* 中栏：工具栏 + 画布纵向排列 */
.ed-center {
  display: flex;
  width: 100%;
  height: 100%;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
}

/* 右栏：属性面板，内部纵向滚动 */
.ed-side {
  display: flex;
  width: 100%;
  height: 100%;
  flex-direction: column;
  min-height: 0;
  overflow-y: auto;
  background: var(--el-bg-color-overlay);
  border-left: 1px solid var(--el-border-color-lighter);
}

/* 版本抽屉内容最小高度 */
.version-body {
  min-height: 200px;
}
</style>

<template>
  <div class="scada-edit">
    <div class="edit-toolbar">
      <div class="toolbar-left">
        <el-select
          v-model="picked"
          filterable
          class="screen-pick"
          :placeholder="t('scada.editPick')"
          :loading="optionsLoading"
          @change="reload"
        >
          <el-option
            v-for="s in screens"
            :key="s.screenKey"
            :label="`${s.name}（${s.screenKey}）`"
            :value="s.screenKey"
          />
        </el-select>
        <el-tag v-if="meta.version" size="small" effect="plain">v{{ meta.version }}</el-tag>
        <el-tag v-if="meta.isDraft" size="small" type="warning" effect="plain">{{ t("scada.hasDraft") }}</el-tag>
        <el-tag v-if="!symbolsOk" size="small" type="danger" effect="plain">{{ t("scada.symbolFailed") }}</el-tag>
        <el-popover v-model:visible="sizePop" placement="bottom-start" :width="300" trigger="click">
          <template #reference>
            <el-button size="small" :icon="Crop" class="size-btn">{{ canvasSize.width }} × {{ canvasSize.height }}</el-button>
          </template>
          <div class="size-pop">
            <div class="size-pop-title">{{ t("scada.canvasSize") }}</div>
            <div class="size-presets">
              <button
                v-for="p in CANVAS_PRESETS"
                :key="`${p.width}x${p.height}`"
                type="button"
                class="size-preset"
                :class="{ on: canvasSize.width === p.width && canvasSize.height === p.height }"
                @click="applyCanvasSize(p.width, p.height)"
              >
                {{ p.width }}×{{ p.height }}
              </button>
            </div>
            <div class="size-inputs">
              <span>{{ t("scada.canvasWidth") }}</span>
              <el-input-number
                v-model="canvasSize.width"
                size="small"
                :min="CANVAS_LIMIT.min"
                :max="CANVAS_LIMIT.max"
                controls-position="right"
                @change="applyCanvasSize(canvasSize.width, canvasSize.height)"
              />
              <span>{{ t("scada.canvasHeight") }}</span>
              <el-input-number
                v-model="canvasSize.height"
                size="small"
                :min="CANVAS_LIMIT.min"
                :max="CANVAS_LIMIT.max"
                controls-position="right"
                @change="applyCanvasSize(canvasSize.width, canvasSize.height)"
              />
            </div>
            <el-checkbox v-model="guideVisible" size="small">{{ t("scada.canvasGuide") }}</el-checkbox>
            <div class="size-foot">
              <span class="size-pop-note">{{ t("scada.canvasSizeHint") }}</span>
              <el-button size="small" text :icon="FullScreen" @click="fitView">{{ t("scada.canvasFit") }}</el-button>
            </div>
          </div>
        </el-popover>
      </div>
      <div class="toolbar-right">
        <el-input v-model="remark" size="small" class="remark-input" :placeholder="t('scada.versionRemark')" maxlength="200" />
        <el-button size="small" :icon="Upload" @click="pickFile">{{ t("scada.importSvg") }}</el-button>
        <input ref="fileEl" type="file" accept=".svg,image/svg+xml" class="hidden-file" @change="onPickFile" />
        <el-button size="small" :icon="Refresh" :disabled="!picked" @click="reload">{{ t("scada.reload") }}</el-button>
        <el-button size="small" :icon="Tickets" @click="checkVisible = true">
          {{ t("scada.issues") }}
          <el-badge v-if="issueErrors" :value="issueErrors" type="danger" class="issue-badge" />
        </el-button>
        <el-button
          size="small"
          :type="propsVisible ? 'primary' : 'default'"
          plain
          :icon="Setting"
          @click="togglePropsPanel"
        >
          {{ t("scada.propsPanel") }}
        </el-button>
        <el-button size="small" :type="panelVisible ? 'primary' : 'default'" plain :icon="Operation" @click="panelVisible = !panelVisible">
          {{ t("scada.rules") }}
        </el-button>
        <el-button size="small" :icon="View" :disabled="!picked || !canContent" @click="goView">
          {{ t("scada.actionView") }}
        </el-button>
        <el-button size="small" type="primary" :icon="Check" :loading="saving" :disabled="!picked || !canSave" @click="save">
          {{ t("scada.actionSave") }}
        </el-button>
        <el-button size="small" type="success" :icon="Promotion" :loading="publishing" :disabled="!picked || !canPublish" @click="publish">
          {{ t("scada.actionPublish") }}
        </el-button>
        <el-button v-if="canDraft" size="small" type="danger" plain :icon="Delete" :disabled="!picked || !meta.isDraft" @click="dropDraft">
          {{ t("scada.actionDropDraft") }}
        </el-button>
      </div>
    </div>

    <!-- 编辑器拿不到内部 store 时，保存只能靠它自己的保存按钮，这件事必须先说清楚 -->
    <el-alert
      v-if="ready && !storeOk"
      :title="t('scada.editorStoreMissing')"
      type="warning"
      show-icon
      :closable="false"
      class="edit-tip"
    />

    <div v-loading="loading" class="edit-body">
      <div class="palette">
        <div class="palette-title">{{ t("scada.library") }}</div>
        <button
          v-for="c in SCADA_LIBRARY"
          :key="c.name"
          type="button"
          class="palette-item"
          :disabled="!ready"
          :title="t('scada.paletteAddHint')"
          @click="addFromLibrary(c)"
        >
          <svg viewBox="0 0 100 100" class="palette-svg" v-html="c.preview ?? c.body" />
          <span class="palette-name">{{ t(c.titleKey) }}</span>
        </button>
        <div class="palette-note">{{ t("scada.paletteNote") }}</div>
        <div class="palette-tools">
          <el-button size="small" :disabled="!hasSelection" :title="t('scada.propResetHint')" @click="resetSelectedProps">
            {{ t("scada.propReset") }}
          </el-button>
          <el-button size="small" :disabled="!hasSelection" :title="t('scada.applyToSameHint')" @click="applyPropsToSame">
            {{ t("scada.applyToSame") }}
          </el-button>
        </div>
      </div>

      <div class="canvas-wrap">
        <!--
          多选编排条。基准永远是主选中项（最后点的那个）：对齐/等尺寸都以它为参照，
          等间距只要求 ≥ 3 项；图元自己的属性仍然走右侧属性面板。
        -->
        <div class="arrange-bar">
          <div class="arrange-info">
            <span class="arrange-count">{{ selCount ? t("scada.arrangeCount", { n: selCount }) : t("scada.arrangeEmpty") }}</span>
            <el-tag v-if="selPrimaryLabel" size="small" effect="plain">{{ t("scada.arrangePrimary", { name: selPrimaryLabel }) }}</el-tag>
            <span v-else class="arrange-hint">{{ t("scada.arrangeHint") }}</span>
            <el-tag v-if="selGroupName" size="small" type="success" effect="plain">{{ selGroupName }}</el-tag>
          </div>
          <div class="arrange-tools">
            <el-tooltip :content="t('scada.undoTip')" placement="top" :show-after="400">
              <button type="button" class="arrange-btn" :disabled="!canUndoNow" @click="doUndo">
                <el-icon class="arrange-glyph"><RefreshLeft /></el-icon>
              </button>
            </el-tooltip>
            <el-tooltip :content="t('scada.redoTip')" placement="top" :show-after="400">
              <button type="button" class="arrange-btn" :disabled="!canRedoNow" @click="doRedo">
                <el-icon class="arrange-glyph"><RefreshRight /></el-icon>
              </button>
            </el-tooltip>
            <span class="arrange-sep" />
            <el-tooltip v-for="a in ALIGN_ACTIONS" :key="a.key" :content="t(a.label)" placement="top" :show-after="400">
              <button type="button" class="arrange-btn" :disabled="!canArrange" @click="doAlign(a.key)">
                <svg viewBox="0 0 16 16" class="arrange-icon" aria-hidden="true">
                  <path v-for="(d, i) in a.paths" :key="i" :d="d" />
                </svg>
              </button>
            </el-tooltip>
            <span class="arrange-sep" />
            <el-tooltip v-for="a in SIZE_ACTIONS" :key="a.key" :content="t(a.label)" placement="top" :show-after="400">
              <button type="button" class="arrange-btn" :disabled="!canArrange" @click="doMatchSize(a.key)">
                <svg viewBox="0 0 16 16" class="arrange-icon" aria-hidden="true">
                  <path v-for="(d, i) in a.paths" :key="i" :d="d" />
                </svg>
              </button>
            </el-tooltip>
            <span class="arrange-sep" />
            <el-tooltip v-for="a in DIST_ACTIONS" :key="a.key" :content="t(a.label)" placement="top" :show-after="400">
              <button type="button" class="arrange-btn" :disabled="!canDistribute" @click="doDistribute(a.key)">
                <svg viewBox="0 0 16 16" class="arrange-icon" aria-hidden="true">
                  <path v-for="(d, i) in a.paths" :key="i" :d="d" />
                </svg>
              </button>
            </el-tooltip>
            <span class="arrange-sep" />
            <el-tooltip v-for="a in LAYER_ACTIONS" :key="a.key" :content="t(a.label)" placement="top" :show-after="400">
              <button type="button" class="arrange-btn" :disabled="!selCount" @click="doLayer(a.key)">
                <svg viewBox="0 0 16 16" class="arrange-icon" aria-hidden="true">
                  <path v-for="(d, i) in a.paths" :key="i" :d="d" />
                </svg>
              </button>
            </el-tooltip>
            <span class="arrange-sep" />
            <el-button size="small" text :disabled="!canArrange" @click="doGroup">{{ t("scada.groupMake") }}</el-button>
            <el-button size="small" text :disabled="!selGroupIds.length" @click="doUngroup">{{ t("scada.groupBreak") }}</el-button>
            <el-popover v-model:visible="groupPop" placement="bottom-end" :width="308" trigger="click">
              <template #reference>
                <el-button size="small" text :disabled="!groupList.length" @click="openGroupPop">{{ t("scada.groupProps") }}</el-button>
              </template>
              <div v-if="groupPick" class="group-pop">
                <div class="group-row">
                  <span class="group-label">{{ t("scada.groupPick") }}</span>
                  <el-select v-model="groupPick" size="small" class="group-select" @change="syncGroupForm">
                    <el-option v-for="g in groupList" :key="g.id" :label="g.name" :value="g.id" />
                  </el-select>
                </div>
                <div class="group-row">
                  <span class="group-label">{{ t("scada.groupName") }}</span>
                  <el-input v-model="groupName" size="small" maxlength="40" @change="applyGroupName" />
                </div>
                <div class="group-row">
                  <span class="group-label">{{ t("scada.groupVisible") }}</span>
                  <el-switch v-model="groupVisible" size="small" @change="applyGroupVisible" />
                  <span class="group-note">{{ t("scada.groupMembers", { n: groupMemberCount }) }}</span>
                </div>
                <div class="group-grid">
                  <span class="group-label">X</span>
                  <el-input-number v-model="groupGeo.x" size="small" :controls="false" @change="applyGroupGeo" />
                  <span class="group-label">Y</span>
                  <el-input-number v-model="groupGeo.y" size="small" :controls="false" @change="applyGroupGeo" />
                  <span class="group-label">{{ t("scada.groupW") }}</span>
                  <el-input-number v-model="groupGeo.w" size="small" :controls="false" :min="1" @change="applyGroupGeo" />
                  <span class="group-label">{{ t("scada.groupH") }}</span>
                  <el-input-number v-model="groupGeo.h" size="small" :controls="false" :min="1" @change="applyGroupGeo" />
                </div>
                <div class="group-foot">
                  <el-button size="small" text @click="pickGroupMembers">{{ t("scada.groupPickMembers") }}</el-button>
                  <el-button size="small" text type="danger" @click="ungroup(groupPick)">{{ t("scada.groupBreak") }}</el-button>
                </div>
              </div>
              <el-empty v-else :image-size="48" :description="t('scada.groupNone')" />
            </el-popover>
          </div>
        </div>

        <div ref="canvasEl" class="canvas" :style="canvasStyle" @mousedown.capture="onCanvasCapture">
          <el-empty v-if="!picked" :description="t('scada.editPick')" />
          <!-- 挂载时机必须晚于 screen/edit 返回：dataModel 只在 onMounted 读一次，之后改它无效 -->
          <WebtopoSvgEdit
            v-else-if="ready"
            :key="editorKey"
            ref="editorRef"
            :data-model="modelJson"
            @on-save="onEditorModel"
            @on-preview="onEditorModel"
          />
          <!-- 画布边界：编辑器本身没有尺寸概念，这层把 viewBox 基准换算成屏幕像素描出来 -->
          <div v-if="guideRect" class="canvas-guide" :style="guideStyle">
            <span class="canvas-guide-tag">{{ canvasSize.width }} × {{ canvasSize.height }}</span>
            <span class="canvas-guide-origin">0,0</span>
          </div>
          <!-- 多选辅助框：主项由编辑器自己画控制点，这里只补其余成员与整块包围盒 -->
          <div v-for="b in auxBoxes" :key="b.id" class="sel-box" :class="{ union: b.union }" :style="b.style" />
        </div>
      </div>

      <div v-if="panelVisible" class="rules">
        <RulePanel
          v-model="rules"
          :uids="uidOptions"
          :tags="tags"
          :tag-collector="tagCollector"
          :can-add-tag="canAddTag"
          :screens="screens"
          :disabled="!canSave"
          @change="dirty = true"
          @point-picked="onPointPicked"
          @points-picked="onPointsPicked"
        />
      </div>
    </div>

    <!-- 自研属性面板：补编辑器右侧面板缺的分组/宽高/旋转/权限字典/逐属性默认值 -->
    <PropsPanel
      v-model="propsVisible"
      :item="selected"
      :all-items="items"
      :same-items="sameNameItems"
      :disabled="!canSave"
      @change="dirty = true"
      @rename="onRename"
      @open-rules="panelVisible = true"
      @reset-all="resetSelectedProps"
    />

    <el-drawer v-model="checkVisible" :title="t('scada.checkTitle')" size="620px">
      <el-tabs v-model="checkTab">
        <el-tab-pane :label="`${t('scada.convertIssues')} (${convIssues.length})`" name="convert">
          <el-table :data="convIssues" border size="small" max-height="calc(100vh - 240px)">
            <el-table-column :label="t('scada.level')" width="80" align="center">
              <template #default="s">
                <el-tag :type="s.row.level === 'error' ? 'danger' : 'warning'" size="small">
                  {{ s.row.level === "error" ? t("scada.levelError") : t("scada.levelWarn") }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column :label="t('scada.uid')" prop="uid" width="150" show-overflow-tooltip />
            <el-table-column :label="t('scada.message')" prop="msg" min-width="200" show-overflow-tooltip />
          </el-table>
        </el-tab-pane>
        <el-tab-pane :label="`${t('scada.backendErrors')} (${check?.errors?.length ?? 0})`" name="error">
          <el-table :data="check?.errors ?? []" border size="small" max-height="calc(100vh - 240px)">
            <el-table-column :label="t('scada.field')" prop="field" width="180" show-overflow-tooltip />
            <el-table-column :label="t('scada.uid')" prop="uid" width="140" show-overflow-tooltip />
            <el-table-column :label="t('scada.message')" prop="msg" min-width="200" show-overflow-tooltip />
          </el-table>
        </el-tab-pane>
        <el-tab-pane :label="`${t('scada.backendWarns')} (${check?.warns?.length ?? 0})`" name="warn">
          <el-table :data="check?.warns ?? []" border size="small" max-height="calc(100vh - 240px)">
            <el-table-column :label="t('scada.field')" prop="field" width="180" show-overflow-tooltip />
            <el-table-column :label="t('scada.uid')" prop="uid" width="140" show-overflow-tooltip />
            <el-table-column :label="t('scada.message')" prop="msg" min-width="200" show-overflow-tooltip />
          </el-table>
        </el-tab-pane>
        <el-tab-pane :label="`${t('scada.unusedUids')} (${check?.unused?.length ?? 0})`" name="unused">
          <el-tag v-for="u in check?.unused ?? []" :key="u" class="unused-tag" size="small" effect="plain">{{ u }}</el-tag>
          <el-empty v-if="!check?.unused?.length" :image-size="60" />
        </el-tab-pane>
      </el-tabs>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
/**
 * 编辑组态：编辑器画布 + 自研调色板 + 规则面板 + 转换器。
 *
 * 三块内容各归各位，别混着用：
 *   screen.svg ← 由 done_json 与内置图元文本重新拼装（转换器产物，运行时唯一的渲染骨架）
 *   bind.json  ← 规则面板就地维护的数组
 *   edit.json  ← 编辑器工程，只服务"再次编辑"，运行时永远不读它
 * 保存只落草稿，发布才推进运行时；两者都会经过后端一致性校验，errors 在发布时阻断。
 *
 * 编辑器（webtopo-svg-edit）本身很重（实测分包 3.17MB / gzip 820KB），因此本页面
 * 只被路由懒加载引用，不挂到公共入口上。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";
import { ElMessage, ElMessageBox } from "element-plus";
import {
  Check,
  Crop,
  Delete,
  FullScreen,
  Operation,
  Promotion,
  Refresh,
  RefreshLeft,
  RefreshRight,
  Setting,
  Tickets,
  Upload,
  View
} from "@element-plus/icons-vue";
import { WebtopoSvgEdit } from "webtopo-svg-edit";
import type { WebtopoDataModel, WebtopoDoneJsonItem } from "webtopo-svg-edit";
import "webtopo-svg-edit/dist/style.css";
import { hasPerms } from "@/utils/auth";
import { scadaApi } from "@/api/config";
import type { ScadaCheck, ScadaScreen, ScadaTag } from "@/api/config";
import type { PickedPoint } from "@/components/RePointSelector/types";
import type { BindRule } from "../runtime/bind-types";
import { IMAGE_NAME, SCADA_ICON_VIEWBOX, SCADA_LIBRARY, componentOf, defaultPropsOf, injectEditorSymbols, isTextItem, newInstance } from "./library";
import type { ScadaComponent } from "./library";
import type { ConvertIssue } from "./converter";
import { normalizeImportedSvg, toSpecSvg, toSpecUid } from "./converter";
import { isValidUid, nextNaming, splitSerial } from "./naming";
import type { CanvasSize } from "./canvas-size";
import { CANVAS_MAX, CANVAS_MIN, DEFAULT_CANVAS_SIZE, normalizeCanvasSize, readCanvasSize } from "./canvas-size";
import { canvasOrigin, canvasViewport, computeGuide } from "./canvas-guide";
import {
  alignItems,
  distributeItems,
  geoOf,
  matchSize,
  moveGroup,
  moveLayer,
  newGroupId,
  resizeGroup,
  unionGeo
} from "./arrange";
import type { AlignKind, DistributeKind, Geo, LayerKind, SizeKind } from "./arrange";
import {
  baseItem,
  beginGroupDrag,
  endGroupDrag,
  groupKeyOf,
  groupMembersOf,
  muteEditorEcho,
  pressAt,
  primaryItem,
  pruneSelection,
  selectGroup,
  selectedItems,
  selectionState,
  setPrimary,
  setSelection,
  watchEditorSelection,
  watchGroupDrag
} from "./selection";
import {
  appendItem,
  canRedo,
  canUndo,
  canvasView,
  collapseLibraryNav,
  commitHistory,
  editorStoreReady,
  fitCanvasView,
  historyStep,
  liveItems,
  removeGroupMeta,
  reselectItem,
  resetHistory,
  scadaGroups,
  screenDefaultsFor,
  selectedItem,
  setCanvasSize,
  setGroupMeta,
  setHistoryDepth,
  snapshotModel
} from "./store";
import RulePanel from "./rules.vue";
import PropsPanel from "./props-panel.vue";

defineOptions({ name: "ScadaEdit" });

const { t } = useI18n();
const route = useRoute();
const router = useRouter();

const canSave = computed(() => hasPerms("scada:screen:save"));
const canPublish = computed(() => hasPerms("scada:screen:publish"));
const canContent = computed(() => hasPerms("scada:screen:content"));
const canDraft = computed(() => hasPerms("scada:screen:draft"));
/** 选中的点位能落进字典才需要 tag:add；没有也允许绑，只是运行时回落到默认采集器 */
const canAddTag = computed(() => hasPerms("scada:tag:add"));

const editorRef = ref<any>(null);
const fileEl = ref<HTMLInputElement>();
const screens = ref<ScadaScreen[]>([]);
const tags = ref<string[]>([]);
/** tag → 采集器实例：规则面板打开选点器时按它定位到已登记的那台 */
const tagCollector = ref<Record<string, string>>({});
const picked = ref("");
const loading = ref(false);
const optionsLoading = ref(false);
const ready = ref(false);
const editorKey = ref(0);
const modelJson = ref("");
const panelVisible = ref(true);
const propsVisible = ref(false);

/**
 * 图元属性抽屉的开关。按钮不能按“有无选中”置灰——选中会因点画布空白而丢掉，
 * 按钮变灰后用户会以为功能坏了（实测反馈“不能点击”）。没选中也允许打开，
 * 抽屉里显空状态，同时弹一条“先选中图元”的提示。
 */
function togglePropsPanel(): void {
  if (!propsVisible.value && !hasSelection.value) {
    ElMessage.info(t("scada.propsEmpty"));
  }
  propsVisible.value = !propsVisible.value;
}
const dirty = ref(false);
const saving = ref(false);
const publishing = ref(false);
const remark = ref("");
const storeOk = ref(true);
const symbolsOk = ref(false);
const convIssues = ref<ConvertIssue[]>([]);
const check = ref<ScadaCheck | null>(null);
const checkVisible = ref(false);
const checkTab = ref("convert");
const meta = reactive({ version: 0, isDraft: false });
const rules = ref<BindRule[]>([]);
/** 导入通路：没有 edit.json 时（老画面或外部 SVG），画面骨架直接沿用这份文本 */
const imported = ref("");
const importedUids = ref<string[]>([]);

// ======== 画布尺寸 ========

/** 与 canvas-size.ts 里的硬限一致，input-number 的 min/max 也拿它 */
const CANVAS_LIMIT = { min: CANVAS_MIN, max: CANVAS_MAX };
const CANVAS_PRESETS: CanvasSize[] = [
  { width: 1920, height: 1080 },
  { width: 2560, height: 1440 },
  { width: 1280, height: 720 },
  { width: 1080, height: 1920 },
  { width: 800, height: 600 }
];

const canvasEl = ref<HTMLElement>();
const canvasSize = ref<CanvasSize>({ ...DEFAULT_CANVAS_SIZE });
/** 一个开关管两件事：画出边框，同时裁掉画板外（关掉它才能找回框外那块可视区） */
const guideVisible = ref(true);
const sizePop = ref(false);
/** 容器尺寸变了要重新量一次边框：ResizeObserver 只推进这个数字，让 computed 重算 */
const layoutTick = ref(0);
let sizeObserver: ResizeObserver | null = null;

function bumpLayout() {
  layoutTick.value += 1;
}

/**
 * 画板几何：边框在 .canvas 坐标系里的位置，以及画板外要裁掉的 clip-path。
 * canvasView() 读的是 config-store / layout-store 的响应式值，所以平移、缩放、拖标尺
 * 都会直接带动这里重算；layoutTick 负责容器尺寸与滚动那两类非响应式变动。
 */
const guide = computed(() => {
  void layoutTick.value;
  if (!guideVisible.value || !ready.value || !picked.value) return null;
  return computeGuide(canvasEl.value ?? null, canvasSize.value, canvasView());
});

const guideRect = computed(() => guide.value?.rect ?? null);

const guideStyle = computed(() => {
  const r = guideRect.value;
  if (!r) return {};
  return { left: `${Math.round(r.left)}px`, top: `${Math.round(r.top)}px`, width: `${Math.round(r.width)}px`, height: `${Math.round(r.height)}px` };
});

/**
 * 画板外一律不显示：裁剪值靠 CSS 变量下发给 ruler 内容区，不去改编辑器 DOM。
 * 关掉“只显示画布大小”（或上游结构变了算不出 clip）就退回 none，整块可视区照常可用。
 */
const canvasStyle = computed(() => ({ "--canvas-clip": guide.value?.clip ?? "none" }));

// ======== 多选编排 ========

/**
 * 多选是叠在编辑器单选之上的概念（selection.ts）：集合负责批量动作，主选中项负责
 * 基准。这里只做三件事——画布 mousedown 捕获阶段算集合、工具条动作、辅助框定位。
 * 选择习惯照抄上位机：点空白取消，Ctrl/Shift 点加选或减选，点已选中的图元直接
 * 拖就是拖整组；组内任意一个成员被点中等于选中整组。
 */
const selState = selectionState();
const selCount = computed(() => selState.ids.length);
const canArrange = computed(() => selCount.value >= 2);
const canDistribute = computed(() => selCount.value >= 3);

/**
 * 撤销/重做。历史栈在编辑器的私有 store 里（store.ts 的 historyStep），
 * 与它顶栏那两个图标、画布上的 Ctrl+Z 共用同一份。画面没装载完时 store 还不存在，
 * 所以用 historyTick 当「重新求值」的信号（reload 完成时 +1）。
 */
const historyTick = ref(0);
const canUndoNow = computed(() => {
  void historyTick.value;
  return canUndo();
});
const canRedoNow = computed(() => {
  void historyTick.value;
  return canRedo();
});

/** 回放换的是整份新建数组：集合里被撤掉的图元要摘掉，组属性弹层也要重新对齐 */
function applyHistory(dir: "undo" | "redo"): boolean {
  if (!historyStep(dir)) return false;
  pruneSelection();
  if (groupPop.value) syncGroupForm();
  dirty.value = true;
  historyTick.value += 1;
  return true;
}

function doUndo(): boolean {
  return applyHistory("undo");
}

function doRedo(): boolean {
  return applyHistory("redo");
}

const selPrimaryLabel = computed(() => {
  if (selCount.value < 2) return "";
  const it = primaryItem();
  return it ? String(it.title || it.name || it.id) : "";
});

/** 选中集合涉及的组：刚好一个组才给「组属性」，跨组时不给，避免误改别的组 */
const selGroupIds = computed(() => {
  void selState.ids.length;
  const set = new Set(selectedItems().map(it => groupKeyOf(it)));
  set.delete("");
  return [...set];
});
const selGroupId = computed(() => (selGroupIds.value.length === 1 ? selGroupIds.value[0] : ""));

const groupMeta = computed(() => scadaGroups());
const selGroupName = computed(() => (selGroupId.value ? String(groupMeta.value[selGroupId.value]?.name ?? "") : ""));

/** 画面上现存的所有组（隐藏的也在：要能从组属性里把可见性改回来） */
const groupList = computed(() => {
  void selState.ids.length;
  const meta = groupMeta.value;
  const ids = new Set<string>();
  for (const it of liveItems()) {
    const gid = groupKeyOf(it);
    if (gid) ids.add(gid);
  }
  // 名字可能被撤销掉了（取消组合会删元数据，撤销只恢复实例上的 group），
  // 缺名字时按序号补一个默认名，别把内部 id 显给用户
  return [...ids].map((gid, i) => ({
    id: gid,
    name: String(meta[gid]?.name ?? "") || t("scada.groupDefaultName", { n: i + 1 })
  }));
});

const groupPop = ref(false);
const groupPick = ref("");
const groupName = ref("");
const groupVisible = ref(true);
const groupGeo = reactive({ x: 0, y: 0, w: 100, h: 100 });
const groupMemberCount = computed(() => groupMembersOf(groupPick.value).length);

/** 把选定组的当前状态回填到弹层表单（开弹层、切组、改完几何都调） */
function syncGroupForm() {
  const gid = groupPick.value;
  const members = groupMembersOf(gid);
  groupName.value = String(groupMeta.value[gid]?.name ?? "");
  groupVisible.value = members.some(it => it.display !== false);
  const box = unionGeo(members);
  groupGeo.x = box ? Math.round(box.x) : 0;
  groupGeo.y = box ? Math.round(box.y) : 0;
  groupGeo.w = box ? Math.round(box.w) : 0;
  groupGeo.h = box ? Math.round(box.h) : 0;
}

function openGroupPop() {
  groupPick.value = selGroupId.value || groupList.value[0]?.id || "";
  if (groupPick.value) syncGroupForm();
}

/**
 * 工具条动作统一收尾：标脏 + 推一笔编辑器历史。
 * 图层重排会把 handle_svg_info.index 弄错位，commitHistory 重建数组时会按 id
 * 把单选重新绑回去，编辑器自己的置顶/删除按钮就不会错位到邻居。
 */
function afterArrange(): void {
  dirty.value = true;
  commitHistory();
  if (groupPop.value) syncGroupForm();
}

function doAlign(kind: AlignKind | "center"): void {
  const base = baseItem();
  if (!base || !canArrange.value) return;
  const targets = selectedItems().filter(it => it.id !== base.id);
  const at = geoOf(base);
  if (kind === "center") {
    alignItems(targets, at, "hcenter");
    alignItems(targets, at, "vcenter");
  } else {
    alignItems(targets, at, kind);
  }
  afterArrange();
}

function doMatchSize(kind: SizeKind): void {
  const base = baseItem();
  if (!base || !canArrange.value) return;
  matchSize(
    selectedItems().filter(it => it.id !== base.id),
    geoOf(base),
    kind
  );
  afterArrange();
}

function doDistribute(kind: DistributeKind): void {
  if (!canDistribute.value) return;
  distributeItems(selectedItems(), kind);
  afterArrange();
}

function doLayer(kind: LayerKind): void {
  if (!selCount.value) return;
  moveLayer(liveItems(), selectedItems(), kind);
  afterArrange();
}

/** 组名默认值：组合1、组合2…（已用过的名字跳号，重命名过的组也算占用） */
function nextGroupName(): string {
  const used = new Set(groupList.value.map(g => g.name));
  let n = groupList.value.length + 1;
  while (used.has(t("scada.groupDefaultName", { n }))) n += 1;
  return t("scada.groupDefaultName", { n });
}

/** 成员不足两个的组自动解散（取消一部分、被并入新组都可能出现） */
function cleanupGroup(gid: string): void {
  const members = groupMembersOf(gid);
  if (members.length >= 2) return;
  for (const it of members) delete it.group;
  removeGroupMeta(gid);
}

function doGroup(): void {
  if (!canArrange.value) return;
  const list = selectedItems();
  const before = new Set(list.map(it => groupKeyOf(it)).filter(Boolean));
  const gid = newGroupId();
  for (const it of list) it.group = gid;
  setGroupMeta(gid, { name: nextGroupName() });
  for (const old of before) cleanupGroup(old);
  dirty.value = true;
  groupPick.value = gid;
  syncGroupForm();
  commitHistory();
  ElMessage.success(t("scada.groupDone", { n: list.length }));
}

function ungroup(gid: string): void {
  if (!gid) return;
  const members = groupMembersOf(gid);
  for (const it of members) delete it.group;
  removeGroupMeta(gid);
  dirty.value = true;
  if (groupPick.value === gid) groupPick.value = groupList.value[0]?.id ?? "";
  syncGroupForm();
  commitHistory();
  ElMessage.success(t("scada.ungroupDone", { n: members.length }));
}

function doUngroup(): void {
  if (!selGroupIds.value.length) return;
  const n = selectedItems().filter(it => groupKeyOf(it)).length;
  for (const gid of [...selGroupIds.value]) {
    for (const it of groupMembersOf(gid)) delete it.group;
    removeGroupMeta(gid);
  }
  dirty.value = true;
  syncGroupForm();
  commitHistory();
  ElMessage.success(t("scada.ungroupDone", { n }));
}

function applyGroupName(value: string): void {
  const gid = groupPick.value;
  const name = String(value ?? "").trim();
  if (!gid || !name) {
    syncGroupForm();
    return;
  }
  setGroupMeta(gid, { ...(groupMeta.value[gid] ?? {}), name });
  dirty.value = true;
}

/** 可见性落到成员自己的 display 上（编辑器渲染层用 v-show 读的就是它） */
function applyGroupVisible(value: string | number | boolean): void {
  const show = Boolean(value);
  for (const it of groupMembersOf(groupPick.value)) it.display = show;
  dirty.value = true;
  commitHistory();
}

/** 整组几何：X/Y 平移，宽/高按并集包围盒同比缩放，左上角不动 */
function applyGroupGeo(): void {
  const members = groupMembersOf(groupPick.value);
  const box = unionGeo(members);
  if (!box) return;
  const nx = Number(groupGeo.x);
  const ny = Number(groupGeo.y);
  if (Number.isFinite(nx) && Number.isFinite(ny)) moveGroup(members, nx - box.x, ny - box.y);
  const nw = Number(groupGeo.w);
  const nh = Number(groupGeo.h);
  if (Number.isFinite(nw) && nw > 0 && Math.abs(nw - box.w) > 0.5) resizeGroup(members, nw, null);
  if (Number.isFinite(nh) && nh > 0 && Math.abs(nh - box.h) > 0.5) resizeGroup(members, null, nh);
  dirty.value = true;
  commitHistory();
  syncGroupForm();
}

function pickGroupMembers(): void {
  if (!groupPick.value) return;
  selectGroup(groupPick.value);
  const p = primaryItem();
  if (p) reselectItem(p);
}

/**
 * 命中测试：图元的根元素都带 id（<use>/<g>、透明命中框 rect{id}、外框的
 * foreign-object{id}），从事件目标往上找第一个能对上已加载图元的 id 即可。
 */
function hitItemId(ev: MouseEvent): string | null {
  const host = canvasEl.value;
  if (!host) return null;
  const known = new Set(liveItems().map(it => it.id));
  let node = ev.target as Element | null;
  while (node && node !== host) {
    const raw = node.getAttribute?.("id") ?? "";
    if (raw) {
      if (known.has(raw)) return raw;
      const cut = raw.startsWith("rect") ? raw.slice(4) : raw.startsWith("foreign-object") ? raw.slice(14) : "";
      if (cut && known.has(cut)) return cut;
    }
    node = node.parentElement;
  }
  return null;
}

/** 控制点/旋转柄：编辑器要靠这次 mousedown 拉框，不能动选中集合 */
function isEditorHandle(el: Element | null): boolean {
  return !!el?.closest?.("#resize_tl,#resize_tc,#resize_tr,#resize_l,#resize_r,#resize_bl,#resize_bc,#resize_br,.rotate-circle");
}

let pressStart: { x: number; y: number; collapse: string } | null = null;

/**
 * 画布 mousedown 捕获阶段算集合：编辑器的 onSvgMouseDown 会 stopPropagation，
 * 冒泡阶段收不到，但捕获阶段永远在它之前。
 */
function onCanvasCapture(ev: MouseEvent): void {
  if (ev.button !== 0 && ev.button !== 2) return;
  const target = ev.target as Element | null;
  // 右键菜单本身就是编辑器的 DOM，点它不能把选中清掉
  if (target?.closest?.(".contextMenu")) return;
  /*
   * 只有落在绘图区（编辑器内层 .canvas 那块 svg 容器）上的按下才算画布点击。
   * 右侧「样式/动画/事件」属性面板与编辑器顶栏都在同一个外层容器里，
   * 点它们不能当成“点空白”：否则一碰样式 tab 就把选中清掉，面板内容靠
   * handle_svg_info 渲染，会跟着整个消失（“点样式样式就关了”）。
   * 外层容器也叫 .canvas，所以用最近命中是不是自己来区分。
   */
  const surface = target?.closest?.(".canvas");
  if (!surface || surface === canvasEl.value) return;
  if (isEditorHandle(target)) return;
  const id = hitItemId(ev);
  const additive = ev.ctrlKey || ev.metaKey || ev.shiftKey;
  muteEditorEcho();
  pressStart = { x: ev.clientX, y: ev.clientY, collapse: "" };
  if (id && !additive && selCount.value > 1 && selState.ids.includes(id)) {
    // 点的是已选中的图元：先保住多选（可能要拖整组），松手没移动再收成单选
    setPrimary(id);
    pressStart.collapse = id;
  } else {
    pressAt(id, additive);
  }
  const p = primaryItem();
  if (p && selectedItem()?.id !== p.id) reselectItem(p);
  if (!id && !additive) reselectItem(null);
  if (ev.button === 0) beginGroupDrag();
}

function onWindowMouseUp(ev: MouseEvent): void {
  const start = pressStart;
  pressStart = null;
  endGroupDrag();
  if (!start?.collapse) return;
  // 拖动超过 3px 就当“拖整组”，否则按普通点击收成单选
  if (Math.abs(ev.clientX - start.x) + Math.abs(ev.clientY - start.y) > 3) return;
  const it = liveItems().find(x => x.id === start.collapse) ?? null;
  if (it) setSelection([it], it.id);
}

/**
 * 撤销/重做快捷键。编辑器自己只在画布（tabindex=0）上听 Ctrl+Z，点过工具条按钮后
 * 焦点不在画布上就失效，这里补一条页面级兜底：画布已处理（defaultPrevented）
 * 或正在输入框 / 下拉里打字时不抢。
 */
function onHistoryKey(ev: KeyboardEvent): void {
  if (!ev.ctrlKey && !ev.metaKey) return;
  if (ev.defaultPrevented) return;
  const el = ev.target as HTMLElement | null;
  const tag = el?.tagName ?? "";
  if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || el?.isContentEditable) return;
  const key = ev.key.toLowerCase();
  if (key === "z" && !ev.shiftKey) {
    if (!doUndo()) return;
  } else if (key === "y" || (key === "z" && ev.shiftKey)) {
    if (!doRedo()) return;
  } else {
    return;
  }
  ev.preventDefault();
}

/**
 * 多选辅助框。编辑器只给主选中项画控制点，其余成员用细虚线框标出来，
 * 再给整个选区画一圈外框。坐标换算与画板边框同源：svg 在 .canvas 里的偏移
 * + 视口平移 + 缩放。
 */
const auxBoxes = computed<Array<{ id: string; union: boolean; style: Record<string, string> }>>(() => {
  void canvasTick.value;
  void layoutTick.value;
  if (selCount.value < 2) return [];
  const view = canvasView();
  const origin = canvasOrigin(canvasEl.value ?? null);
  if (!view || !origin) return [];
  const px = (v: number) => `${Math.round(v)}px`;
  const at = (g: Geo) => ({
    left: px(origin.left + view.ox + g.x * view.scale),
    top: px(origin.top + view.oy + g.y * view.scale),
    width: px(g.w * view.scale),
    height: px(g.h * view.scale)
  });
  const list = selectedItems();
  const boxes = list
    .filter(it => it.id !== selState.primaryId)
    .map(it => ({ id: `item-${it.id}`, union: false, style: at(geoOf(it)) }));
  const box = unionGeo(list);
  if (box) boxes.push({ id: "union", union: true, style: at(box) });
  return boxes;
});

/** 工具条图标：16 格手画路径（这些形状 Element Plus 没有现成图标） */
interface ArrangeAction<K extends string> {
  key: K;
  label: string;
  paths: string[];
}

const ALIGN_ACTIONS: Array<ArrangeAction<AlignKind | "center">> = [
  { key: "left", label: "scada.alignLeft", paths: ["M3 2v12", "M3 4.5h9", "M3 9.5h6"] },
  { key: "hcenter", label: "scada.alignHCenter", paths: ["M8 2v12", "M3.5 4.5h9", "M5 9.5h6"] },
  { key: "right", label: "scada.alignRight", paths: ["M13 2v12", "M4 4.5h9", "M7 9.5h6"] },
  { key: "top", label: "scada.alignTop", paths: ["M2 3h12", "M4.5 3v9", "M9.5 3v6"] },
  { key: "vcenter", label: "scada.alignVCenter", paths: ["M2 8h12", "M4.5 3.5v9", "M9.5 5v6"] },
  { key: "bottom", label: "scada.alignBottom", paths: ["M2 13h12", "M4.5 4v9", "M9.5 7v6"] },
  { key: "center", label: "scada.alignCenter", paths: ["M8 2v12", "M2 8h12", "M5.5 5.5h5v5h-5z"] }
];

const SIZE_ACTIONS: Array<ArrangeAction<SizeKind>> = [
  { key: "width", label: "scada.sizeWidth", paths: ["M3 3h10v4H3z", "M3 9h10v4H3z"] },
  { key: "height", label: "scada.sizeHeight", paths: ["M3 3h4v10H3z", "M9 3h4v10H9z"] },
  { key: "both", label: "scada.sizeBoth", paths: ["M2 2h6v6H2z", "M8 8h6v6H8z"] }
];

const DIST_ACTIONS: Array<ArrangeAction<DistributeKind>> = [
  { key: "h", label: "scada.distributeH", paths: ["M2 2v12", "M14 2v12", "M6.5 4.5h3v7h-3z"] },
  { key: "v", label: "scada.distributeV", paths: ["M2 2h12", "M2 14h12", "M4.5 6.5h7v3h-7z"] }
];

const LAYER_ACTIONS: Array<ArrangeAction<LayerKind>> = [
  { key: "top", label: "scada.layerTop", paths: ["M3 2h10", "M8 14V6", "M5 9l3-3 3 3"] },
  { key: "up", label: "scada.layerUp", paths: ["M8 14V6", "M5 9l3-3 3 3"] },
  { key: "down", label: "scada.layerDown", paths: ["M8 2v8", "M5 7l3 3 3-3"] },
  { key: "bottom", label: "scada.layerBottom", paths: ["M3 14h10", "M8 2v8", "M5 7l3 3 3-3"] }
];

// 页面级单例 watcher：集合跟随编辑器选中变化，整组拖动补其余成员的位移
watchEditorSelection();
watchGroupDrag();


/** 用户改尺寸：归一后既存页面也写回 config-store，并把视口拉回左上角对齐 */
function applyCanvasSize(w: number, h: number) {
  const next = normalizeCanvasSize({ width: w, height: h }) ?? { ...DEFAULT_CANVAS_SIZE };
  canvasSize.value = next;
  setCanvasSize(next);
  // 尺寸一改，旧视口很可能正对着新画板的边界外，不重新适配就成了“白屏”
  fitView();
  dirty.value = true;
}

/** 把视口缩放到整块画布可见（按钮文案叫“适应窗口”）：画布左上角对齐可视区左上角 */
function fitView() {
  fitCanvasView(canvasSize.value, canvasViewport(canvasEl.value ?? null) ?? { width: 0, height: 0 });
  layoutTick.value += 1;
}

/**
 * 装载时决定用哪个尺寸：工程里存过的 > 面板自带的宽高（panel 本来就是小浮层，
 * 给它 1920×1080 会把内容缩得看不清）> 规范默认的 1920×1080。
 */
function loadedCanvasSize(edit: WebtopoDataModel | undefined): CanvasSize {
  const saved = readCanvasSize(edit);
  if (saved) return saved;
  const rec = screens.value.find(s => s.screenKey === picked.value);
  if (rec?.screenType === "panel") {
    const panel = normalizeCanvasSize({ width: rec.panelWidth, height: rec.panelHeight });
    if (panel) return panel;
  }
  return { ...DEFAULT_CANVAS_SIZE };
}

/**
 * 画布实例列表。pickStore 从 pinia._s 里取第三方 store，这一步不是响应式的：
 * 编辑器挂载前求值会拿到空数组并永久缓存，所以用 canvasTick 在「画面加载完 /
 * 新增实例」时强制重算；就绪之后数组本身是响应式的，读一次 length 就能
 * 让 push/splice 继续触发刷新。
 */
const canvasTick = ref(0);
const items = computed(() => {
  void canvasTick.value;
  const list = liveItems();
  void list.length;
  return list;
});
const uidOptions = computed(() => {
  if (items.value.length) {
    return items.value.map(i => {
      const uid = toSpecUid(i.id, "node");
      return { uid, label: `${i.title || i.name || ""} · ${uid}` };
    });
  }
  return importedUids.value.map(uid => ({ uid, label: uid }));
});
const issueErrors = computed(() => (check.value?.errors?.length ?? 0) + convIssues.value.filter(i => i.level === "error").length);

// ======== 候选数据 ========

async function loadOptions() {
  optionsLoading.value = true;
  try {
    const [sc, tg] = await Promise.all([
      scadaApi.screen.query({ page: 0, pageSize: 0 }) as any,
      scadaApi.tag.query({ page: 0, pageSize: 0 }) as any
    ]);
    screens.value = sc?.Data?.list ?? [];
    setTagRows(tg?.Data?.list ?? []);
  } catch {
    screens.value = [];
    tags.value = [];
    tagCollector.value = {};
  } finally {
    optionsLoading.value = false;
  }
}

/** 候选列表同时维护 tag→实例 映射，二者必须一起换，否则选点器会定位到旧实例 */
function setTagRows(rows: ScadaTag[]) {
  tags.value = rows.map(x => x.tagKey);
  tagCollector.value = Object.fromEntries(rows.filter(x => x.collectorId).map(x => [x.tagKey, x.collectorId]));
}

async function refreshTags() {
  try {
    const tg: any = await scadaApi.tag.query({ page: 0, pageSize: 0 });
    setTagRows(tg?.Data?.list ?? []);
  } catch {
    /* 拦截器已提示 */
  }
}

/**
 * 选点回写：把采集器点位登记进 t_tag。已登记的直接跳过（下拉里已经有了）；
 * 没有 scada:tag:add 时不硬塞 —— 点位照样能绑，只是运行时落到默认采集器。
 */
async function registerPoints(points: PickedPoint[]) {
  // 同名点位已在别台实例下登记：不静默改归属（会改变运行期取数的那台），只提示
  const conflict = points.filter(
    p => p.tag && p.collectorId && tagCollector.value[p.tag] && tagCollector.value[p.tag] !== p.collectorId
  );
  if (conflict.length) ElMessage.warning(t("scada.pointOtherCollector", { tag: conflict.map(p => p.tag).join(", ") }));
  const fresh = points.filter(p => p.tag && !tags.value.includes(p.tag));
  if (!fresh.length) return;
  if (!canAddTag.value) {
    ElMessage.warning(t("scada.pointNoPerm", { tag: fresh.map(p => p.tag).join(", ") }));
    return;
  }
  let ok = 0;
  const failed: string[] = [];
  for (const p of fresh) {
    try {
      await scadaApi.tag.add({
        tagKey: p.tag,
        collectorId: p.collectorId,
        name: p.name ?? "",
        unit: p.unit ?? "",
        dataType: p.dataType ?? "",
        accessMode: p.accessMode || "read",
        remark: ""
      });
      ok += 1;
    } catch {
      // 409 重复（别处刚登记过）也走这里，刷新后再看它是否其实已存在
      failed.push(p.tag);
    }
  }
  await refreshTags();
  if (ok) ElMessage.success(t("scada.pickSuccess", { n: ok }));
  const missing = failed.filter(tag => !tags.value.includes(tag));
  if (missing.length) ElMessage.warning(t("scada.pickPartialFail", { n: missing.length }));
}

function onPointPicked(p: PickedPoint) {
  void registerPoints([p]);
}

function onPointsPicked(ps: PickedPoint[]) {
  void registerPoints(ps);
}

// ======== 装载工程 ========

/** 注入 symbol：容器的具体时机取决于包内模块初始化，给两次短延迟重试即可，不必轮询 */
async function ensureSymbols(): Promise<boolean> {
  for (let i = 0; i < 3; i += 1) {
    if (injectEditorSymbols()) return true;
    await new Promise(resolve => window.setTimeout(resolve, 150));
  }
  return false;
}

/**
 * 老工程把画布中心当原点（图元 x/y 常为负），现行约定是画布左上角 (0,0)。
 * 缺 config.scada_origin 标记的工程整体平移 +W/2、+H/2 并打标；
 * 返回 true 表示迁移过，调用方要重新适配视口，否则旧视角正对着画布外。
 */
function migrateOrigin(model: WebtopoDataModel): boolean {
  if (model.config?.scada_origin === "top-left") return false;
  const dx = canvasSize.value.width / 2;
  const dy = canvasSize.value.height / 2;
  for (const it of model.done_json ?? []) {
    it.x = (Number(it.x) || 0) + dx;
    it.y = (Number(it.y) || 0) + dy;
  }
  if (model.config) model.config.scada_origin = "top-left";
  return true;
}

/**
 * 图元交互开关归一化。老工程里存的是 config.have_anchor=true，鼠标悬停会在四条边
 * 中点画出锚点圆点（拉连线用），正好盖住同一位置的缩放手柄；本平台不用图元连线，
 * 统一压成 false，顺带补齐可能缺失的 can_zoom / actual_rect（缺 config 画布不重绘）。
 */
function normalizeItemConfig(model: WebtopoDataModel): void {
  for (const it of model.done_json ?? []) {
    const cfg = (it.config ??= { can_zoom: true, have_anchor: false, actual_rect: true });
    cfg.have_anchor = false;
    cfg.can_zoom ??= true;
    cfg.actual_rect ??= true;
    // 老工程里 actual_bound 可能是全 0（上游的 getBBox 回填没跑成功），
    // 宽高为 0 会让属性面板量不出尺寸、导出的 JSON 缺宽高，缩放还会拿它当除数。
    // 本平台图元的盒子恒为 100×100，缺了就在这里补齐。
    const ab = (it.actual_bound ??= { x: 0, y: 0, width: SCADA_ICON_VIEWBOX, height: SCADA_ICON_VIEWBOX });
    if (!Number(ab.width)) ab.width = SCADA_ICON_VIEWBOX;
    if (!Number(ab.height)) ab.height = SCADA_ICON_VIEWBOX;
    // 字体统一交给浏览器默认：历史画面里存的 fontFamily 读进来就丢掉，
    // 否则编辑器自带样式面板还会留一个改了不生效的字体下拉。
    if (isTextItem(it) && it.props) delete it.props.fontFamily;
  }
}

/**
 * 透明度口径迁移：老工程的 props.opacity 存的是 SVG 原生 0–1（1=不透明），
 * 面板现在改成 0–100 的“透明度”（0=不透明、100=全透明），按 1-v 折成百分比。
 * 0 和 1 在新旧两种口径里都合法，只能靠 config.scada_opacity 打标区分，
 * 否则重复加载会把 1%（全透明）再折一次变成 99%。
 */
function migrateOpacity(model: WebtopoDataModel): void {
  const cfg = model.config;
  if (!cfg || cfg.scada_opacity === "percent") return;
  const toPercent = (v: unknown): number | null => {
    const n = Number(v);
    return Number.isFinite(n) && n >= 0 && n <= 1 ? Math.round((1 - n) * 100) : null;
  };
  for (const it of model.done_json ?? []) {
    const p = it.props?.opacity;
    const pct = toPercent(p?.val);
    if (!p || pct === null) continue;
    p.val = pct;
    // 自带“样式”面板直接渲染这个标题，老工程写的是“不透明度”，不改会反向误读
    p.title = t("scada.prop.opacity");
    p.min = 0;
    p.max = 100;
  }
  for (const one of Object.values(cfg.scada_defaults ?? {})) {
    const pct = toPercent(one?.opacity);
    if (pct !== null) one.opacity = pct;
  }
  cfg.scada_opacity = "percent";
}

async function reload() {
  ready.value = false;
  rules.value = [];
  // 先按“没存过”算一遍（panel 会拿到自己的宽高），拿到工程再覆成工程里的值
  canvasSize.value = loadedCanvasSize(undefined);
  imported.value = "";
  importedUids.value = [];
  convIssues.value = [];
  check.value = null;
  remark.value = "";
  if (!picked.value) return;
  loading.value = true;
  try {
    let model = "";
    let hadEdit = false;
    let migrated = false;
    try {
      const res: any = await scadaApi.screen.edit(picked.value);
      const d = res?.Data;
      meta.version = d?.version ?? 0;
      meta.isDraft = !!d?.isDraft;
      rules.value = Array.isArray(d?.bind) ? (d.bind as BindRule[]) : [];
      canvasSize.value = loadedCanvasSize(d?.edit as WebtopoDataModel | undefined);
      if (d?.edit && typeof d.edit === "object") {
        hadEdit = true;
        migrated = migrateOrigin(d.edit as WebtopoDataModel);
        migrateOpacity(d.edit as WebtopoDataModel);
        normalizeItemConfig(d.edit as WebtopoDataModel);
        model = JSON.stringify(d.edit);
      } else if (d?.svg) {
        // 没有编辑器工程：把已保存的规范 SVG 当底图，uid 至少能对上既有规则
        const n = normalizeImportedSvg(String(d.svg));
        imported.value = n.svg;
        importedUids.value = n.uids;
      }
    } catch (e: any) {
      // 404 = 这画面还没保存过内容，空画布开工；其余错误才真的要把人挡住
      if (e?.response?.status !== 404 && e?.message) ElMessage.warning(e.message);
    }
    modelJson.value = model;
    // 历史栈跟着画面走：不清的话在新画面上按撤销会把上一张画面的内容倒回来
    resetHistory();
    editorKey.value += 1;
    ready.value = true;
    await nextTick();
    symbolsOk.value = await ensureSymbols();
    // 编辑器自带的 260px 组件库与本页调色板重复，收起来把宽度还给画布
    collapseLibraryNav();
    // 上面那次 nextTick 里编辑器才跑完 onMounted，它会把 configStore.svg 整对象换成工程里的 config，
    // 尺寸只能在这之后补写，先写会被那次赋值冲掉
    setCanvasSize(canvasSize.value);
    // 批量编排一次能吃掉好几步，10 步不够退；快照是整份深拷贝，30 步够用也不费
    setHistoryDepth(30);
    layoutTick.value += 1;
    // 没有工程可恢复（或只有导入底图）、以及老工程刚迁移过坐标系，都要重新适配：
    // 上游 position_center 默认是它 demo 里硬写的 {-333,-113}，不重置就看不见画布
    if (!hadEdit || migrated) fitView();
    storeOk.value = editorStoreReady();
    // 上一步之前 store 可能还没注册，items 缓存的可能是空数组
    canvasTick.value += 1;
    // 历史栈也是挂载后才存在，让撤销/重做按钮的可用性重算一次
    historyTick.value += 1;
    dirty.value = false;
  } finally {
    loading.value = false;
  }
}

/** 编辑器自带保存/预览按钮的载荷：拿不到 store 时的唯一工程来源 */
const fallbackModel = ref<WebtopoDataModel | null>(null);
function onEditorModel(model: WebtopoDataModel) {
  fallbackModel.value = JSON.parse(JSON.stringify(model ?? null));
  dirty.value = true;
}

function currentModel(): WebtopoDataModel | null {
  return snapshotModel() ?? fallbackModel.value;
}

// ======== 调色板 ========

/** 图片占位框：选图前是空框，属性面板首次选图时会按原比例重算 */
const IMAGE_DEFAULT_W = 160;
const IMAGE_DEFAULT_H = 120;

function addFromLibrary(c: ScadaComponent) {
  // 图片不再强制先选文件：调色板只落一个带占位框的实例，
  // 来源（本地文件 / 媒体库）交给属性面板，避免“取消选文件就什么都不加”
  const isImage = c.name === IMAGE_NAME;
  // 新图元左上角落在画布 (0,0)。item.x/y 就是图元 100×100 盒子的左上角（编辑器渲染是
  // translate(item.x,item.y) + <use width=100 height=100>，转换器同款），而设计坐标
  // 原点就是画布左上角，所以直接摆 0,0。代价是连着点会完全重叠，需要拖开或从实例列表里挑。
  const defaults = screenDefaultsFor(c.name);
  // 必须直接读实时数组：computed 在编辑器挂载前可能缓存过空列表
  const all = liveItems();
  // uid 与名称都按「类型 + 自增序号」生成，并把规则里残留的 uid 也算进占用 ——
  // 否则新建的节点会“复活”一条指向已删图元的旧规则
  const naming = nextNaming(
    c,
    t,
    [...all.map(i => toSpecUid(i.id, "node")), ...rules.value.map(r => (r.uid ?? "").trim())],
    all.map(i => String(i.title ?? ""))
  );
  const item = newInstance(c, 0, 0, t, defaults, naming);
  if (isImage) applyImageBox(item, IMAGE_DEFAULT_W, IMAGE_DEFAULT_H);
  const how = appendItem(item, payload => editorRef.value?.setGraphNodeJson(payload));
  if (how === "none") {
    ElMessage.error(t("scada.editorStoreMissing"));
    return;
  }
  dirty.value = true;
  // 让依赖画布的 computed（uid 下拉、属性面板查重）立刻看到新实例
  canvasTick.value += 1;
  // 新增即选中：编辑器右侧「样式」tab 只在有选中时渲染，图片的选图入口
  // （媒体库 / 本地文件 / 清除）就在那一栏里；不选中，用户加了图也看不到入口。
  void nextTick(() => {
    const fresh = liveItems().find(x => x.id === item.id) ?? null;
    if (fresh) reselectItem(fresh);
  });
  // 长/宽/旋转的画面默认值要等编辑器量完 bbox 才能换算成 scale，所以放到下一帧补写
  if ("geoW" in defaults || "geoH" in defaults || "geoRotate" in defaults) {
    void nextTick(() => applyGeoDefaults(item.id, defaults));
  }
}

/**
 * 图片按给定尺寸落画布。编辑器是绕 100×100 包围盒中心缩放的，
 * 所以 x/y 要补半个差值，视觉左上角才在 (0,0)。
 */
function applyImageBox(item: WebtopoDoneJsonItem, w: number, h: number): void {
  const width = Math.max(1, Math.round(w));
  const height = Math.max(1, Math.round(h));
  item.scale_x = width / SCADA_ICON_VIEWBOX;
  item.scale_y = height / SCADA_ICON_VIEWBOX;
  item.x = (width - SCADA_ICON_VIEWBOX) / 2;
  item.y = (height - SCADA_ICON_VIEWBOX) / 2;
  item.client = { x: item.x, y: item.y };
}

/** 把画面默认的长/宽/旋转落到新实例：换算方式与属性面板一致，左上角保持不动 */
function applyGeoDefaults(id: string, defs: Record<string, unknown>): void {
  const it = liveItems().find(x => x.id === id);
  if (!it) return;
  const ab = it.actual_bound;
  const bw = Number(ab?.width) || 100;
  const bh = Number(ab?.height) || 100;
  const sx = Number(it.scale_x) || 1;
  const sy = Number(it.scale_y) || 1;
  const rot = Number(defs.geoRotate);
  const w = Number(defs.geoW);
  const h = Number(defs.geoH);
  if (Number.isFinite(rot)) it.rotate = rot;
  if (Number.isFinite(w) && w > 0) {
    it.x = (Number(it.x) || 0) + (w - bw * sx) / 2;
    it.scale_x = w / bw;
  }
  if (Number.isFinite(h) && h > 0) {
    it.y = (Number(it.y) || 0) + (h - bh * sy) / 2;
    it.scale_y = h / bh;
  }
}

// ======== 属性快捷操作（当前选中实例） ========

/** 右侧属性面板已经是编辑器自带的了，这里只补它没有的两个批量动作 */
const selected = computed(() => selectedItem());
const hasSelection = computed(() => !!selected.value);

/** 同名实例（除当前选中）：属性面板「应用到同类」的作用对象 */
const sameNameItems = computed(() => {
  const it = selected.value;
  return it ? liveItems().filter(x => x.name === it.name && x.id !== it.id) : [];
});

/** 恢复默认：画面默认值 > 图元默认值 > schema 出厂默认值 */
function resetSelectedProps() {
  const it = selected.value;
  const comp = componentOf(it?.name);
  if (!it || !comp) return;
  it.props = defaultPropsOf(comp, screenDefaultsFor(comp.name), t);
  dirty.value = true;
  ElMessage.success(t("scada.propResetDone"));
}

/**
 * 属性面板改 uid / 名称。uid 是规则里引用的字符串，改名必须同步改规则，
 * 否则保存后整片“ID 断链”；selector 写成 #旧uid 的一起换。
 */
function onRename(p: { uid?: string; title?: string }): void {
  const it = selected.value;
  if (!it) return;
  if (p.uid && p.uid !== it.id) {
    const oldRaw = String(it.id ?? "").trim();
    const oldSpec = toSpecUid(oldRaw, "node");
    it.id = p.uid;
    let n = 0;
    for (const r of rules.value) {
      const uid = (r.uid ?? "").trim();
      if (uid && (uid === oldRaw || uid === oldSpec)) {
        r.uid = p.uid;
        n += 1;
      }
      const sel = (r.selector ?? "").trim();
      if (sel === `#${oldRaw}` || sel === `#${oldSpec}`) {
        r.selector = `#${p.uid}`;
        n += 1;
      }
    }
    dirty.value = true;
    ElMessage.success(n ? t("scada.uidRuleSynced", { name: p.uid, n }) : t("scada.renameOk", { name: p.uid }));
    return;
  }
  if (p.title && p.title !== it.title) {
    it.title = p.title;
    dirty.value = true;
    ElMessage.success(t("scada.renameOk", { name: p.title }));
  }
}

/** 保存前兜底：uid 必须已是合法 ASCII，且 uid/名称画面内唯一（自带面板也能改标题，守不住） */
function namingIssue(model: WebtopoDataModel | null): string | null {
  const ids = new Set<string>();
  const titles = new Set<string>();
  for (const it of model?.done_json ?? []) {
    const raw = String(it.id ?? "").trim();
    const uid = toSpecUid(raw, "node");
    if (uid !== raw || !isValidUid(uid)) return t("scada.uidInvalidName", { uid: raw || "-" });
    if (ids.has(uid)) return t("scada.uidDup", { uid });
    ids.add(uid);
    const title = String(it.title ?? "").trim();
    if (!title) continue;
    if (titles.has(title)) return t("scada.titleDup", { title });
    titles.add(title);
  }
  return null;
}

/**
 * 名称重名自动补序号（阀门 → 阀门1 → 阀门2…）。
 * 老画面的 title 就是纯类型名，同类图元必然重名；不能因此把保存卡死。
 * 改的是画布对象本体，所以面板、规则下拉与落库内容三边一致。
 */
function dedupeTitles(list: WebtopoDoneJsonItem[]): number {
  const used = new Set<string>();
  let fixed = 0;
  for (const it of list) {
    const base = String(it.title ?? "").trim();
    if (!base) continue;
    if (!used.has(base)) {
      used.add(base);
      continue;
    }
    // 末尾已经带数字就接着往上加（阀门1 → 阀门2），没有就从 1 开始
    const { root, serial } = splitSerial(base);
    let n = Math.max(serial, 0) + 1;
    while (used.has(`${root}${n}`)) n += 1;
    it.title = `${root}${n}`;
    used.add(it.title);
    fixed += 1;
  }
  return fixed;
}

/** 应用到同类：把本实例的呈现属性刷到同画面同名图元（"改一次配色要改 20 个灯"的解） */
async function applyPropsToSame() {
  const it = selected.value;
  if (!it) return;
  const same = liveItems().filter(x => x.name === it.name && x.id !== it.id);
  if (!same.length) {
    ElMessage.info(t("scada.applyToSameNone"));
    return;
  }
  try {
    await ElMessageBox.confirm(
      t("scada.applyToSameConfirm", { n: same.length, name: it.title || it.name || "" }),
      t("scada.applyToSame"),
      { type: "warning" }
    );
  } catch {
    return;
  }
  for (const x of same) x.props = JSON.parse(JSON.stringify(it.props ?? {}));
  dirty.value = true;
  ElMessage.success(t("scada.applyToSameDone", { n: same.length }));
}

async function pickFile() {
  fileEl.value?.click();
}

async function onPickFile(ev: Event) {
  const input = ev.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = "";
  if (!file) return;
  try {
    const n = normalizeImportedSvg(await file.text());
    imported.value = n.svg;
    importedUids.value = n.uids;
    dirty.value = true;
    ElMessage.success(t("scada.importOk", { count: n.renamed, uids: n.uids.length }));
  } catch (e: any) {
    ElMessage.error(e?.message ?? t("scada.importFailed"));
  }
}

// ======== 保存与发布 ========

interface Composed {
  svg: string;
  model: WebtopoDataModel | null;
}

/**
 * 组出要落库的 screen.svg。
 * 画布上有东西就一律以转换器结果为准；只有画布为空才沿用导入的 SVG ——
 * 两者同时存在时静默二选一会让人排查半天，所以补一条告警。
 */
function compose(): Composed | null {
  const model = currentModel();
  if (model?.done_json?.length) {
    const done = toSpecSvg(model, rules.value, canvasSize.value);
    // 画布与导入底图同时存在：以转换器结果为准，但必须留下话，
    // 否则人会以为导入的那张图还在，找一个不存在的 uid 找到天黑
    convIssues.value = imported.value
      ? [{ level: "warn", uid: "", msg: t("scada.importOverridden") }, ...done.issues]
      : done.issues;
    return { svg: done.svg, model };
  }
  convIssues.value = [];
  if (imported.value) return { svg: imported.value, model: model ?? null };
  return null;
}

async function save(): Promise<boolean> {
  if (!picked.value) return false;
  // 存量画面里同类图元可能都叫“阀门”：保存前先给重名的补序号，而不是把保存卡死
  const fixed = dedupeTitles(liveItems());
  if (fixed) ElMessage.info(t("scada.titleAutoFixed", { n: fixed }));
  const composed = compose();
  if (!composed) {
    ElMessage.warning(t("scada.nothingToSave"));
    return false;
  }
  // 重名/非法 uid 会在转换时被静默改名，规则跟着断链；宁可当面拦住
  const namingErr = namingIssue(composed.model);
  if (namingErr) {
    ElMessage.error(namingErr);
    return false;
  }
  saving.value = true;
  try {
    const res: any = await scadaApi.screen.save({
      screenKey: picked.value,
      svg: composed.svg,
      bind: rules.value,
      edit: composed.model ?? undefined,
      remark: remark.value.trim()
    });
    check.value = res?.Data?.check ?? null;
    meta.version = res?.Data?.version ?? meta.version;
    meta.isDraft = true;
    dirty.value = false;
    ElMessage.success(t("scada.saveOk", { version: res?.Data?.version }));
    if ((check.value?.errors?.length ?? 0) || convIssues.value.length) checkTab.value = "convert";
    else checkTab.value = "warn";
    if (check.value?.errors?.length || check.value?.warns?.length || convIssues.value.length) checkVisible.value = true;
    return true;
  } catch {
    return false;
  } finally {
    saving.value = false;
  }
}

async function publish() {
  if (!picked.value) return;
  // 发布读的是库里已存的草稿，所以有未保存改动必须先落一次，否则发出去的是上一版
  if (dirty.value && !(await save())) return;
  publishing.value = true;
  try {
    const res: any = await scadaApi.screen.publish(picked.value);
    check.value = res?.Data?.check ?? check.value;
    meta.version = res?.Data?.version ?? meta.version;
    meta.isDraft = false;
    ElMessage.success(t("scada.publishOk", { version: res?.Data?.version }));
    checkTab.value = "warn";
    if (check.value?.warns?.length) checkVisible.value = true;
  } catch (e: any) {
    const data = e?.response?.data?.Data as ScadaCheck | undefined;
    if (data?.errors?.length) {
      check.value = data;
      checkTab.value = "error";
      checkVisible.value = true;
    }
  } finally {
    publishing.value = false;
  }
}

async function dropDraft() {
  if (!picked.value) return;
  try {
    await ElMessageBox.confirm(t("scada.draftDropConfirm", { key: picked.value }), t("common.warning"), {
      type: "warning",
      confirmButtonText: t("common.confirm"),
      cancelButtonText: t("common.cancel")
    });
  } catch {
    return;
  }
  try {
    await scadaApi.screen.dropDraft(picked.value);
    ElMessage.success(t("scada.draftDropped"));
    await reload();
  } catch {
    /* 拦截器已弹错 */
  }
}

function goView() {
  router.push({ path: "/scada/view", query: { screenKey: picked.value } });
}

function onBeforeUnload(e: BeforeUnloadEvent) {
  if (!dirty.value) return;
  e.preventDefault();
  e.returnValue = "";
}

onMounted(async () => {
  await loadOptions();
  const q = String(route.query.screenKey ?? "");
  if (q) picked.value = q;
  else if (screens.value.length === 1) picked.value = screens.value[0].screenKey;
  await reload();
  window.addEventListener("beforeunload", onBeforeUnload);
  // 边框位置靠现量，容器变形与内部滚动都得提醒它重算一次
  if (typeof ResizeObserver !== "undefined" && canvasEl.value) {
    sizeObserver = new ResizeObserver(bumpLayout);
    sizeObserver.observe(canvasEl.value);
  }
  canvasEl.value?.addEventListener("scroll", bumpLayout, true);
  // 松手时收掉整组拖动快照；点已选中的图元而没拖动，就把它收成单选
  window.addEventListener("mouseup", onWindowMouseUp);
  window.addEventListener("keydown", onHistoryKey);
});

onBeforeUnmount(() => {
  window.removeEventListener("beforeunload", onBeforeUnload);
  sizeObserver?.disconnect();
  sizeObserver = null;
  canvasEl.value?.removeEventListener("scroll", bumpLayout, true);
  window.removeEventListener("mouseup", onWindowMouseUp);
  window.removeEventListener("keydown", onHistoryKey);
});
</script>

<style lang="scss" scoped>
.scada-edit {
  display: flex;
  flex-direction: column;
  height: calc(100vh - 130px);
  padding: 10px 12px 12px;

  .edit-toolbar {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 8px;

    .toolbar-left,
    .toolbar-right {
      display: flex;
      gap: 6px;
      align-items: center;
    }

    .screen-pick {
      width: 260px;
    }

    .remark-input {
      width: 180px;
    }

    .issue-badge {
      margin-left: 6px;
    }

    .hidden-file {
      display: none;
    }
  }

  .edit-tip {
    margin-bottom: 8px;
  }

  .edit-body {
    display: flex;
    flex: 1;
    gap: 8px;
    min-height: 0;
    overflow: hidden;

    .palette {
      display: flex;
      flex: none;
      flex-direction: column;
      gap: 6px;
      width: 132px;
      padding: 8px;
      overflow: auto;
      background: var(--el-bg-color);
      border: 1px solid var(--el-border-color-lighter);
      border-radius: 6px;

      .palette-title {
        font-size: 12px;
        font-weight: 600;
        color: var(--el-text-color-secondary);
      }

      .palette-item {
        display: flex;
        flex-direction: column;
        gap: 2px;
        align-items: center;
        padding: 6px 4px;
        cursor: pointer;
        background: var(--el-fill-color-lighter);
        border: 1px solid var(--el-border-color-lighter);
        border-radius: 4px;
        transition: all 0.2s;

        &:hover:not(:disabled) {
          border-color: var(--el-color-primary);
        }

        &:disabled {
          cursor: not-allowed;
          opacity: 0.5;
        }

        .palette-svg {
          width: 44px;
          height: 44px;
          color: var(--el-color-primary);
          fill: currentcolor;
        }

        .palette-name {
          font-size: 12px;
          color: var(--el-text-color-regular);
        }
      }

      .palette-note {
        font-size: 11px;
        line-height: 1.5;
        color: var(--el-text-color-secondary);
      }

      .palette-tools {
        display: flex;
        flex-direction: column;
        gap: 4px;
        padding-top: 6px;
        border-top: 1px dashed var(--el-border-color-lighter);

        .el-button {
          width: 100%;
          margin-left: 0;
        }
      }
    }

    /*
     * 画布 + 上方的多选编排条。编排条不能放进 .canvas 里：那块盒子要完整交给
     * 编辑器（它的 height:100% 链和 ResizeObserver 都按整块算）。
     */
    .canvas-wrap {
      display: flex;
      flex: 1;
      flex-direction: column;
      gap: 6px;
      min-width: 0;
      min-height: 0;

      .arrange-bar {
        display: flex;
        flex: none;
        gap: 8px;
        align-items: center;
        padding: 4px 8px;
        overflow-x: auto;
        white-space: nowrap;
        background: var(--el-bg-color);
        border: 1px solid var(--el-border-color-lighter);
        border-radius: 6px;
      }

      .arrange-info {
        display: flex;
        flex: none;
        gap: 6px;
        align-items: center;
        font-size: 12px;
        color: var(--el-text-color-regular);
      }

      .arrange-hint {
        color: var(--el-text-color-placeholder);
      }

      .arrange-tools {
        display: flex;
        flex: none;
        gap: 2px;
        align-items: center;
        margin-left: auto;
      }

      /* 图标按钮：16 格的线描图形，靠 currentcolor 跟着主题走 */
      .arrange-btn {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        width: 26px;
        height: 26px;
        padding: 0;
        color: var(--el-text-color-regular);
        cursor: pointer;
        background: none;
        border: 1px solid transparent;
        border-radius: 4px;

        &:hover:not(:disabled) {
          color: var(--el-color-primary);
          background: var(--el-fill-color-light);
        }

        &:disabled {
          color: var(--el-text-color-disabled);
          cursor: not-allowed;
        }
      }

      /* 撤销/重做用 Element Plus 的圆形箭头，字号对齐 16 格手画图标 */
      .arrange-glyph {
        font-size: 15px;
      }

      .arrange-icon {
        width: 16px;
        height: 16px;
        fill: none;
        stroke: currentcolor;
        stroke-width: 1.4;
        stroke-linecap: round;
        stroke-linejoin: round;
      }

      .arrange-sep {
        flex: none;
        width: 1px;
        height: 16px;
        margin: 0 4px;
        background: var(--el-border-color-lighter);
      }
    }

    .canvas {
      position: relative; /* 画布边界覆盖层的定位基准 */
      display: flex;
      flex: 1;
      min-width: 0;
      min-height: 0;
      overflow: hidden;
      background: var(--el-bg-color-page);
      border: 1px solid var(--el-border-color-lighter);
      border-radius: 6px;

      /*
       * webtopo-svg-edit 的 scoped 样式是照它自己 demo 页写死的：.middle 与 .elscrooll-pc
       * 都固定成 calc(100vh - 100px)，而 .middle 还套了两层（外层 ElContainer 与内层 ElMain）。
       * 塞进本页面这个盒子（可用高度 = 100vh - 130px 再减顶栏）会高出近 200px，被上面的
       * overflow:hidden 直接裁掉——底部那条缩放/对齐工具栏看不见就是这个原因。整链改回流式填充。
       * 选择器都带 .canvas 前缀，特异性已高于它的“类名 + [data-v-xxx]”，不必用 !important。
       */
      > div:not(.canvas-guide):not(.sel-box) {
        flex: 1;
        min-width: 0;
        height: 100%;
      }

      :deep(> div > .el-container) {
        height: 100%;
      }

      :deep(.el-container.middle) {
        flex: 1;
        height: auto;
        min-height: 0;
      }

      :deep(.el-main.middle) {
        height: auto;
        min-height: 0;
      }

      :deep(.elscrooll-pc) {
        height: 100%;
        min-height: 0;
      }

      /*
       * 顶部栏最左那块 220px 是编辑器自己的招牌（“vue-webtopo-svgeditor”）+ 左侧库折叠按钮：
       * 组件库已由本页调色板替代，left_nav 在加载时就被收起了，这块只剩个占位的名字，去掉；
       * 中间工具条原本按“左右各留 220px”写死 calc(100% - 440px)，补回让出的宽度才能铺满。
       */
      :deep(.top-el-header > div > div:first-child) {
        display: none;
      }

      :deep(.top-el-header > div > div:nth-child(2)) {
        width: calc(100% - 220px) !important;
      }

      /*
       * 中间块右半段那组【返回 / 保存 / 预览】也去掉：页面顶栏已经有返回、保存草稿、发布，
       * 这两个按钮调的是编辑器自己的 onReturn / onSave 回调（它自己的 JSON 预览与落库逻辑），
       * 留着既重复又容易让人点错。只摘右半段，左半段的撤销/重做/清空/导入导出照旧。
       */
      :deep(.top-el-header > div > div:nth-child(2) > div:last-child) {
        display: none;
      }

      /* 左侧 260px 组件库同样不用（见 store.ts 的 collapseLibraryNav），
         收成 0 宽后 .side-nav 的 box-shadow 还会在画布左缘留一道细线，直接不渲染 */
      :deep(.middle > aside:first-child) {
        display: none;
      }

      /* 上游给画布外围强行刷了 #fff 还留 5px 外边距，深色皮肤下就是一大片死白；同层兼当画板外
         那圈底色，所以用页面级 bg（比卡片 bg 暗一档，能把画板“顶”出来）；
         画布本体（configStore.svg.background_color）不动，那本来就该是白的 */
      :deep(.middle.main) {
        margin: 0;
        background-color: var(--el-bg-color-page);
      }

      /*
       * 画板外不显示：裁剪加在 ruler 内容区（dist 实测它自己没有底色），裁掉后露出上面那层
       * 页面底色，标尺是它的同级元素、不受影响。不直接裁 svg：那样只会裁掉图形，底色还在。
       */
      :deep(.vue-ruler-content) {
        clip-path: var(--canvas-clip, none);
      }

      /* 底部栏上方那 10px 外边距纯粹是空隙 */
      :deep(.bottom-el-footer) {
        margin-top: 0;
      }

      /*
       * 画板边框。z-index 要盖过标尺工具那些 997/998/999，但不加遮罩：
       * 遮罩会把标尺一起糊住，画板外靠上面那条 clip-path 裁，不靠这层。
       */
      .canvas-guide {
        position: absolute;
        z-index: 1000;
        pointer-events: none;
        border: 1px dashed var(--el-color-primary);
      }

      .canvas-guide-origin {
        position: absolute;
        top: 2px;
        left: 3px;
        font-size: 10px;
        line-height: 12px;
        color: var(--el-color-primary);
        opacity: 0.7;
      }

      .canvas-guide-tag {
        position: absolute;
        top: -19px;
        left: 0;
        padding: 0 4px;
        font-size: 11px;
        line-height: 16px;
        color: var(--el-color-primary);
        white-space: nowrap;
        background: var(--el-bg-color);
        border-radius: 3px;
      }

      /* 多选辅助框：主项靠编辑器的控制点认，这里只框其余成员和整块选区 */
      .sel-box {
        position: absolute;
        z-index: 1001;
        pointer-events: none;
        border: 1px dashed rgba(64, 158, 255, 0.55);
        background: rgba(64, 158, 255, 0.04);
      }

      .sel-box.union {
        z-index: 1002;
        background: transparent;
        border-color: rgba(64, 158, 255, 0.9);
      }
    }

    .rules {
      flex: none;
      width: min(420px, 32vw);
      overflow: hidden;
      background: var(--el-bg-color);
      border: 1px solid var(--el-border-color-lighter);
      border-radius: 6px;
    }
  }

  .unused-tag {
    margin: 0 6px 6px 0;
  }
}

/*
 * 尺寸弹层的内容会被 el-popover teleport 到 body，缩在 .scada-edit 里就选不中了，
 * 所以这批规则放在顶层（元素带着本组件的 scope id，不会串到别的页面）。
 */
.size-btn {
  font-variant-numeric: tabular-nums;
}

.size-pop {
  display: flex;
  flex-direction: column;
  gap: 8px;

  .size-pop-title {
    font-size: 12px;
    font-weight: 600;
    color: var(--el-text-color-primary);
  }

  .size-presets {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .size-preset {
    padding: 2px 8px;
    font-size: 12px;
    color: var(--el-text-color-regular);
    cursor: pointer;
    background: var(--el-fill-color-light);
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 4px;

    &:hover,
    &.on {
      color: var(--el-color-primary);
      border-color: var(--el-color-primary);
    }
  }

  .size-inputs {
    display: flex;
    gap: 6px;
    align-items: center;

    span {
      font-size: 12px;
      color: var(--el-text-color-regular);
    }

    .el-input-number {
      width: 104px;
    }
  }

  .size-foot {
    display: flex;
    gap: 8px;
    align-items: center;
    justify-content: space-between;
  }

  .size-pop-note {
    flex: 1;
    font-size: 11px;
    line-height: 1.5;
    color: var(--el-text-color-secondary);
  }
}

/* 组属性弹层同样被 teleport 到 body，跟着上面那批放顶层 */
.group-pop {
  display: flex;
  flex-direction: column;
  gap: 8px;

  .group-row {
    display: flex;
    gap: 8px;
    align-items: center;
  }

  .group-label {
    flex: none;
    width: 52px;
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }

  .group-select {
    flex: 1;
  }

  .group-note {
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }

  .group-grid {
    display: grid;
    grid-template-columns: auto 1fr auto 1fr;
    gap: 6px 8px;
    align-items: center;

    .group-label {
      width: auto;
    }

    .el-input-number {
      width: 100%;
    }
  }

  .group-foot {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding-top: 6px;
    border-top: 1px dashed var(--el-border-color-lighter);
  }
}
</style>

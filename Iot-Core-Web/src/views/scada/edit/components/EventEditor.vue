<!--
  日期 2026-12-05
  作者：范范zwf
  作用：【编辑组态】事件区块：触发方式、动作列表、选点与目标画面
-->
<template>
  <div class="event-editor">
    <!-- 未选中/选中背景：与绑定规则保持同一套空态 -->
    <el-empty v-if="!info.baseId" :image-size="40" :description="t('scada.edNoSelection')" />
    <el-empty v-else-if="info.isBackground" :image-size="40" :description="t('scada.edBackgroundEventHint')" />
    <template v-else>
      <!-- 有事件才有悬停反馈：手型光标固定，颜色默认变深、可自定义罩染色 -->
      <div v-if="events.length" class="ev-hover">
        <div class="ev-hover-head">
          <el-tag size="small" effect="plain">{{ t("scada.edHoverTitle") }}</el-tag>
          <span class="ev-hint">{{ t("scada.edHoverCursor") }}</span>
        </div>
        <div class="ev-row">
          <label class="ev-label">{{ t("scada.edHoverColor") }}</label>
          <div class="ev-control ev-inline">
            <el-switch :model-value="hoverEnabled" size="small" @change="value => toggleHover(!!value)" />
            <el-color-picker
              v-if="hoverEnabled"
              :model-value="hoverColor"
              size="small"
              :show-alpha="false"
              @change="onHoverColor"
            />
            <span class="ev-hint">{{ hoverEnabled ? t("scada.edHoverCustomHint") : t("scada.edHoverDefault") }}</span>
          </div>
        </div>
      </div>

      <!-- 一个事件 = 一种触发方式；动作按数组顺序执行 -->
      <div v-for="ev in events" :key="ev.event" class="ev-card">
        <div class="ev-head">
          <el-tag size="small" effect="plain">{{ eventLabel(ev.event) }}</el-tag>
          <span class="ev-count">{{ ev.actions.length }}</span>
          <el-button link size="small" type="danger" class="ev-del" @click="removeEvent(ev)">
            {{ t("scada.edDelete") }}
          </el-button>
        </div>

        <!-- 该事件自身的校验问题（只读点位、缺参、参数越界等） -->
        <el-alert
          v-for="issue in issuesOf(ev)"
          :key="issue.msg"
          :title="issue.msg"
          :type="issue.level === 'error' ? 'error' : 'warning'"
          :closable="false"
          show-icon
          class="ev-issue"
        />

        <div v-for="(act, index) in ev.actions" :key="index" class="ev-action">
          <div class="ev-action-head">
            <span class="ev-action-no">{{ t("scada.edActionNo", { n: index + 1 }) }}</span>
            <el-button-group>
              <el-button
                size="small"
                :icon="ArrowUp"
                :disabled="index === 0"
                :title="t('scada.edMoveUp')"
                @click="moveAction(ev, index, -1)"
              />
              <el-button
                size="small"
                :icon="ArrowDown"
                :disabled="index === ev.actions.length - 1"
                :title="t('scada.edMoveDown')"
                @click="moveAction(ev, index, 1)"
              />
            </el-button-group>
            <el-button link size="small" type="danger" @click="removeAction(ev, index)">
              {{ t("scada.edDelete") }}
            </el-button>
          </div>

          <!-- 动作类型：写数据 / 弹窗画面 / 切换画面 / 关闭弹窗 -->
          <div class="ev-row">
            <label class="ev-label">{{ t("scada.edActionKind") }}</label>
            <el-select
              :model-value="kindOf(act)"
              size="small"
              class="ev-control"
              @change="kind => changeKind(ev, index, kind as ActionKind)"
            >
              <el-option value="write" :label="t('scada.edActionWrite')" />
              <el-option value="popupPanel" :label="t('scada.edActionPopup')" />
              <el-option value="openScreen" :label="t('scada.edActionScreen')" />
              <el-option value="openUrl" :label="t('scada.edActionUrl')" />
              <el-option value="closePanel" :label="t('scada.edActionClose')" />
            </el-select>
          </div>

          <!-- 写数据：点位 + 按类型自动决定写入方式 -->
          <template v-if="kindOf(act) === 'write'">
            <div class="ev-row">
              <label class="ev-label">{{ t("scada.edPoint") }}</label>
              <el-select
                :model-value="act.tag ?? ''"
                size="small"
                filterable
                clearable
                allow-create
                default-first-option
                class="ev-control"
                :placeholder="t('scada.edPointPick')"
                @change="value => setWriteTag(ev, index, value)"
              >
                <el-option v-for="item in points" :key="item.tag" :label="item.label" :value="item.tag">
                  <div class="point-option">
                    <span class="point-name">{{ item.name || item.tag }}</span>
                    <span v-if="item.name" class="point-tag">{{ item.tag }}</span>
                    <span class="point-meta">{{ item.dataType }}{{ item.unit ? ` · ${item.unit}` : "" }}</span>
                  </div>
                </el-option>
              </el-select>
              <el-button size="small" :icon="Aim" class="ev-pick" @click="openPicker(ev, index)">
                {{ t("scada.edPickPoint") }}
              </el-button>
            </div>

            <el-alert
              v-if="pointReadonly(act)"
              :title="t('scada.edWriteReadonly')"
              type="error"
              :closable="false"
              show-icon
              class="ev-issue"
            />
            <el-alert
              v-if="act.tag && !pointTypeOf(act)"
              :title="t('scada.edWriteNoMeta')"
              type="warning"
              :closable="false"
              show-icon
              class="ev-issue"
            />

            <!-- 还没选点位：先别铺一堆空控件 -->
            <div v-if="!act.tag" class="ev-hint">{{ t("scada.edEventPointFirst") }}</div>

            <!-- bool：固定写 1 / 写 0；可切成确认后写 -->
            <template v-else-if="pointTypeOf(act) === 'bool' && isFixedAction(act)">
              <div class="ev-row">
                <label class="ev-label">{{ t("scada.edWriteBool") }}</label>
                <div class="ev-control ev-inline">
                  <el-radio-group :model-value="boolValue(act)" size="small" @change="value => setBoolValue(ev, index, !!value)">
                    <el-radio-button :value="true">{{ t("scada.edWriteOne") }}</el-radio-button>
                    <el-radio-button :value="false">{{ t("scada.edWriteZero") }}</el-radio-button>
                  </el-radio-group>
                  <el-switch
                    :model-value="act.type === 'confirmWrite'"
                    size="small"
                    :active-text="t('scada.edWriteConfirm')"
                    @change="value => setConfirm(ev, index, !!value)"
                  />
                </div>
              </div>
            </template>

            <!-- int/float 点击后输入：输入框参数全部可选 -->
            <template v-else-if="act.type === 'promptWrite'">
              <div class="ev-row">
                <label class="ev-label">{{ t("scada.edWriteBool") }}</label>
                <span class="ev-control ev-mode">{{ t("scada.edWriteInput") }}</span>
              </div>
              <div class="ev-row">
                <label class="ev-label">{{ t("scada.edPromptTitle") }}</label>
                <el-input
                  :model-value="act.prompt?.title ?? ''"
                  size="small"
                  class="ev-control"
                  maxlength="40"
                  :placeholder="t('scada.edPromptTitleHint')"
                  @update:model-value="value => patchPrompt(ev, index, { title: String(value ?? '') }, false)"
                  @change="emit('commit')"
                />
              </div>
              <div class="ev-row">
                <label class="ev-label">{{ t("scada.edPromptPlaceholder") }}</label>
                <el-input
                  :model-value="act.prompt?.placeholder ?? ''"
                  size="small"
                  class="ev-control"
                  maxlength="60"
                  @update:model-value="value => patchPrompt(ev, index, { placeholder: String(value ?? '') }, false)"
                  @change="emit('commit')"
                />
              </div>
              <div class="ev-row">
                <label class="ev-label">{{ t("scada.edPromptMin") }}</label>
                <el-input-number
                  :model-value="act.prompt?.min"
                  size="small"
                  :controls="false"
                  class="ev-control"
                  @update:model-value="value => patchPrompt(ev, index, { min: value ?? undefined }, false)"
                  @change="emit('commit')"
                />
              </div>
              <div class="ev-row">
                <label class="ev-label">{{ t("scada.edPromptMax") }}</label>
                <el-input-number
                  :model-value="act.prompt?.max"
                  size="small"
                  :controls="false"
                  class="ev-control"
                  @update:model-value="value => patchPrompt(ev, index, { max: value ?? undefined }, false)"
                  @change="emit('commit')"
                />
              </div>
              <div class="ev-row">
                <label class="ev-label">{{ t("scada.edPromptPrecision") }}</label>
                <el-input-number
                  :model-value="act.prompt?.precision"
                  size="small"
                  :min="0"
                  :max="4"
                  :step="1"
                  class="ev-control"
                  @update:model-value="value => patchPrompt(ev, index, { precision: value ?? undefined }, false)"
                  @change="emit('commit')"
                />
              </div>
              <div class="ev-row">
                <label class="ev-label">{{ t("scada.edPromptDefault") }}</label>
                <el-input-number
                  :model-value="act.prompt?.defaultValue"
                  size="small"
                  :controls="false"
                  class="ev-control"
                  @update:model-value="value => patchPrompt(ev, index, { defaultValue: value ?? undefined }, false)"
                  @change="emit('commit')"
                />
              </div>
            </template>

            <!-- 固定值：int/float 的历史配置仍可编辑；string 明确提示暂不支持 -->
            <template v-else-if="isFixedAction(act)">
              <div v-if="pointTypeOf(act) === 'string'" class="ev-hint">{{ t("scada.edWriteStringUnsupported") }}</div>
              <div v-else-if="pointTypeOf(act) === 'int' || pointTypeOf(act) === 'float'" class="ev-row">
                <label class="ev-label">{{ t("scada.edWriteValue") }}</label>
                <el-input-number
                  :model-value="Number(act.value ?? 0)"
                  size="small"
                  :controls="false"
                  class="ev-control"
                  @update:model-value="value => patchAction(ev, index, { ...act, value: value ?? 0 }, false)"
                  @change="emit('commit')"
                />
              </div>
              <div v-else class="ev-row">
                <label class="ev-label">{{ t("scada.edWriteValue") }}</label>
                <el-input
                  :model-value="String(act.value ?? '')"
                  size="small"
                  class="ev-control"
                  @update:model-value="value => patchAction(ev, index, { ...act, value: String(value ?? '') }, false)"
                  @change="emit('commit')"
                />
              </div>
            </template>
          </template>

          <!-- 弹窗画面 / 切换画面：目标画面下拉 + 弹窗预览 -->
          <template v-else-if="kindOf(act) === 'popupPanel' || kindOf(act) === 'openScreen'">
            <div class="ev-row">
              <label class="ev-label">{{ t("scada.edEventTarget") }}</label>
              <el-select
                :model-value="act.code ?? ''"
                size="small"
                filterable
                clearable
                allow-create
                default-first-option
                class="ev-control"
                :loading="scenesLoading"
                :placeholder="t('scada.edEventTargetPick')"
                @change="value => patchAction(ev, index, { ...act, code: String(value ?? '') })"
              >
                <el-option v-for="scene in scenes" :key="scene.sceneCode" :label="scene.sceneName || scene.sceneCode" :value="scene.sceneCode">
                  <div class="scene-option">
                    <span class="scene-name">{{ scene.sceneName || scene.sceneCode }}</span>
                    <span class="scene-code">{{ scene.sceneCode }}</span>
                    <span class="scene-status">{{ sceneStatus(scene) }}</span>
                  </div>
                </el-option>
              </el-select>
              <el-button
                v-if="kindOf(act) === 'popupPanel'"
                size="small"
                :loading="previewing === act.code"
                :disabled="!act.code"
                @click="previewTarget(act)"
              >
                {{ t("scada.edEventTargetPreview") }}
              </el-button>
            </div>
            <!-- 目标是 3D 画面时：可指定要聚焦的节点，运行时相机对准它 -->
            <div v-if="kindOf(act) === 'openScreen'" class="ev-row">
              <label class="ev-label">{{ t("scada.edEventFocus") }}</label>
              <el-input
                :model-value="act.focus ?? ''"
                size="small"
                class="ev-control"
                maxlength="64"
                :placeholder="t('scada.edEventFocusHint')"
                @update:model-value="value => patchAction(ev, index, { ...act, focus: String(value ?? '') }, false)"
                @change="emit('commit')"
              />
            </div>
            <div v-if="sceneWarning(act)" class="ev-hint">{{ sceneWarning(act) }}</div>
            <div v-if="scenesFailed" class="ev-hint">{{ t("scada.edEventSceneFailed") }}</div>
          </template>

          <!-- 打开链接：只允许站内路径，2D/3D/弹窗运行时共用同一实现 -->
          <template v-else-if="kindOf(act) === 'openUrl'">
            <div class="ev-row">
              <label class="ev-label">{{ t("scada.edEventUrl") }}</label>
              <el-input
                :model-value="act.url ?? ''"
                size="small"
                class="ev-control"
                maxlength="512"
                :placeholder="t('scada.edEventUrlHint')"
                @update:model-value="value => patchAction(ev, index, { ...act, url: String(value ?? '') }, false)"
                @change="emit('commit')"
              />
            </div>
            <div class="ev-hint">{{ t("scada.edEventUrlHint") }}</div>
          </template>

          <!-- 关闭弹窗：只在弹窗自己触发的动作里有意义 -->
          <div v-else class="ev-hint">{{ t("scada.edActionCloseHint") }}</div>
        </div>

        <el-button link size="small" :icon="Plus" @click="addAction(ev)">
          {{ t("scada.edActionAdd") }}
        </el-button>
      </div>

      <!-- 一种触发方式只允许一条；三种都配了就隐藏下拉 -->
      <el-empty v-if="!events.length" :image-size="40" :description="t('scada.edEventEmpty')" />
      <el-select
        v-if="addableEvents.length"
        :model-value="''"
        size="small"
        class="ev-add"
        :placeholder="t('scada.edEventAdd')"
        @change="addEvent"
      >
        <el-option v-for="type in addableEvents" :key="type" :label="eventLabel(type)" :value="type" />
      </el-select>
    </template>

    <!-- 选点弹窗：与绑定规则共用，回填带 `[采集器]` 前缀的规范 tag -->
    <RePointSelector
      v-model:visible="pickerVisible"
      :multiple="false"
      :default-collector-id="pickerCollectorId"
      @confirm="onPicked"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { Aim, ArrowDown, ArrowUp, Plus } from "@element-plus/icons-vue";
import { scadaApi } from "@/api/config";
import type {
  PointDataType,
  ScadaAction,
  ScadaEventBinding,
  ScadaEventType
} from "../../types/view-config";
import type { BindingIssue } from "../../utils/validator";
import type { SelectionInfo } from "../canvas";
import { useScadaEditorStore } from "../store";
import RePointSelector from "@/components/RePointSelector";
import { bareScadaTag, scadaTagCollector } from "@/utils/scadaTag";
import type { ScadaPickedPoint } from "@/utils/scadaTag";
import { openScadaPopup } from "../../runtime/popup-service";

interface PointOption {
  tag: string;
  label: string;
  name: string;
  dataType: string;
  unit: string;
}

interface SceneOption {
  sceneCode: string;
  sceneName: string;
  status: string;
  versionNo: number;
}

type ActionKind = "write" | "popupPanel" | "openScreen" | "closePanel" | "openUrl";

/** 打开自定义悬停色时的初始值（Element Plus 主题蓝） */
const DEFAULT_HOVER_COLOR = "#409eff";

const props = defineProps<{
  info: SelectionInfo;
  points: PointOption[];
  issues: BindingIssue[];
}>();

const emit = defineEmits<{ commit: [] }>();
const { t } = useI18n();
const store = useScadaEditorStore();

/** 支持的事件类型：与 binding-runner 的 EVENT_TYPES 一致 */
const EVENT_TYPES: ScadaEventType[] = ["click", "dblclick", "contextmenu"];
/** 事件类型 → i18n 文案 */
const EVENT_LABEL: Record<ScadaEventType, string> = {
  click: "scada.edEventClick",
  dblclick: "scada.edEventDblclick",
  contextmenu: "scada.edEventContextmenu"
};

/** 当前元素的全部事件（store 已按 elementId 过滤） */
const events = computed<ScadaEventBinding[]>(() => store.selectionEvents);
/** 还没配置的触发方式 */
const addableEvents = computed(() => EVENT_TYPES.filter(type => !events.value.some(ev => ev.event === type)));

/** 悬停罩染色：空串 = 默认整图变深 */
const hoverColor = computed(() => store.selectionHoverColor);
const hoverEnabled = computed(() => !!hoverColor.value);

/** 开关只用两态：关 = 默认变深，开 = 用取色器选中的颜色 */
function toggleHover(enabled: boolean): void {
  store.setHoverColor(props.info.baseId, enabled ? DEFAULT_HOVER_COLOR : "");
  emit("commit");
}

/** 取色器变更；清空时落回主题蓝，避免“开着开关却没有颜色” */
function onHoverColor(value: string | null): void {
  store.setHoverColor(props.info.baseId, value || DEFAULT_HOVER_COLOR);
  emit("commit");
}

/* ------------------------------ 目标画面 ------------------------------ */

const scenes = ref<SceneOption[]>([]);
const scenesLoading = ref(false);
const scenesFailed = ref(false);
const previewing = ref("");

/** 拉取画面列表：编辑期允许选草稿，是否已发布在目标行下方提示，运行期再拦 */
async function loadScenes(): Promise<void> {
  scenesLoading.value = true;
  scenesFailed.value = false;
  try {
    const res: any = await scadaApi.scene.list({ projectId: store.meta.projectId || undefined });
    scenes.value = Array.isArray(res?.Data?.list) ? res.Data.list : [];
  } catch {
    scenes.value = [];
    scenesFailed.value = true;
  } finally {
    scenesLoading.value = false;
  }
}

onMounted(loadScenes);

/** 目标画面状态标签：已发布显示版本号，其余显示草稿/下线 */
function sceneStatus(scene: SceneOption): string {
  if (scene.status === "published") return `v${scene.versionNo}`;
  if (scene.status === "offline") return t("scada.statusOffline");
  return t("scada.vDraft");
}

/** 目标画面提示：自引用/未找到/未发布 */
function sceneWarning(act: ScadaAction): string {
  const code = String(act.code ?? "").trim();
  if (!code) return "";
  if (code === store.meta.sceneCode) return t("scada.edEventSelf");
  const scene = scenes.value.find(item => item.sceneCode === code);
  if (!scene) return t("scada.edEventSceneUnknown");
  if (scene.status !== "published") return t("scada.edEventUnpublished");
  return "";
}

/** 编辑器里预览弹窗目标：走全局宿主读草稿，不跳标签、不动当前编辑现场 */
async function previewTarget(act: ScadaAction): Promise<void> {
  const code = String(act.code ?? "").trim();
  if (!code || previewing.value) return;
  previewing.value = code;
  try {
    await openScadaPopup({ code, preview: true });
  } finally {
    previewing.value = "";
  }
}

/* ------------------------------ 事件/动作增删 ------------------------------ */

function eventLabel(type: ScadaEventType): string {
  return t(EVENT_LABEL[type]);
}

function issuesOf(ev: ScadaEventBinding): BindingIssue[] {
  return props.issues.filter(issue => issue.elementId === ev.elementId && issue.prop === ev.event);
}

/** 新增一种触发方式 */
function addEvent(type: ScadaEventType): void {
  if (!props.info.baseId) return;
  store.addEvent(props.info.baseId, type);
  emit("commit");
}

/** 删除一种触发方式（连同其全部动作） */
function removeEvent(ev: ScadaEventBinding): void {
  store.removeEvent(ev.elementId, ev.event);
  emit("commit");
}

/** 新增动作：写数据默认布尔固定值，目标类动作默认空编码 */
function addAction(ev: ScadaEventBinding): void {
  store.addEventAction(ev.elementId, ev.event, { type: "writeTag", tag: "", value: true });
  emit("commit");
}

/** 替换动作；输入期 commit=false，失焦/选择时再压历史 */
function patchAction(ev: ScadaEventBinding, index: number, action: ScadaAction, commit = true): void {
  store.updateEventAction(ev.elementId, ev.event, index, action);
  if (commit) emit("commit");
}

/** 删除动作 */
function removeAction(ev: ScadaEventBinding, index: number): void {
  store.removeEventAction(ev.elementId, ev.event, index);
  emit("commit");
}

/** 上移/下移动作（决定执行顺序） */
function moveAction(ev: ScadaEventBinding, index: number, dir: -1 | 1): void {
  store.moveEventAction(ev.elementId, ev.event, index, dir);
  emit("commit");
}

/* ------------------------------ 写数据表单 ------------------------------ */

function kindOf(action: ScadaAction): ActionKind {
  if (action.type === "writeTag" || action.type === "confirmWrite" || action.type === "promptWrite") return "write";
  return action.type;
}

function isFixedAction(action: ScadaAction): boolean {
  return action.type === "writeTag" || action.type === "confirmWrite";
}

/** 按 tag 查点位粗类型：字典 key 恒为裸 tag */
function pointTypeByTag(tag: string | undefined): PointDataType | undefined {
  return tag ? store.pointDict[bareScadaTag(tag)]?.dataType : undefined;
}

function pointTypeOf(action: ScadaAction): PointDataType | undefined {
  return pointTypeByTag(action.tag);
}

/** 点位是否可写：未登记按只读处理，与运行期一致 */
function pointReadonly(action: ScadaAction): boolean {
  const meta = action.tag ? store.pointDict[bareScadaTag(action.tag)] : undefined;
  if (!meta) return false;
  return meta.accessMode !== "write" && meta.accessMode !== "readwrite";
}

function boolValue(action: ScadaAction): boolean {
  if (typeof action.value === "boolean") return action.value;
  return String(action.value ?? "").toLowerCase() === "true" || action.value === 1 || action.value === "1";
}

/** 动作类型下拉切换：保留可复用的 tag/code，其余参数重建 */
function changeKind(ev: ScadaEventBinding, index: number, kind: ActionKind): void {
  const cur = ev.actions[index];
  let next: ScadaAction;
  switch (kind) {
    case "write": {
      // 已有 tag 时按点位类型直接给出正确的写入形态，避免 boolean 被写到数值点位上
      const dataType = pointTypeByTag(cur.tag);
      next =
        dataType === "int" || dataType === "float"
          ? { type: "promptWrite", tag: cur.tag ?? "", prompt: cur.prompt ?? {} }
          : { type: "writeTag", tag: cur.tag ?? "", value: true };
      break;
    }
    case "popupPanel":
      next = { type: "popupPanel", code: cur.code ?? "" };
      break;
    case "openScreen":
      next = { type: "openScreen", code: cur.code ?? "" };
      break;
    case "openUrl":
      next = { type: "openUrl", url: cur.url ?? "" };
      break;
    default:
      next = { type: "closePanel" };
  }
  patchAction(ev, index, next);
}

/**
 * 选点后按类型定写入方式：
 * bool → 固定值（写 1/写 0）；int/float → 点击后输入；string/未知 → 落回固定值交给校验提示。
 */
function setWriteTag(ev: ScadaEventBinding, index: number, rawTag: unknown): void {
  const tag = store.boundTag(String(rawTag ?? ""));
  const cur = ev.actions[index];
  const dataType = pointTypeByTag(tag);
  const message = cur.message ? { message: cur.message } : {};
  let next: ScadaAction;
  if (dataType === "int" || dataType === "float") {
    next = { type: "promptWrite", tag, prompt: cur.prompt ?? {} };
  } else if (dataType === "bool") {
    next = {
      type: cur.type === "confirmWrite" ? "confirmWrite" : "writeTag",
      tag,
      value: typeof cur.value === "boolean" ? cur.value : true,
      ...message
    };
  } else if (dataType === "string") {
    // 文本点位暂不支持事件写入：落成固定值，由校验器提示只读/类型问题
    next = { type: "writeTag", tag, value: typeof cur.value === "string" ? cur.value : "" };
  } else {
    // 元信息缺失：保留原有写入形态，运行期再按实际类型归一
    next = { ...cur, tag };
  }
  patchAction(ev, index, next);
}

function setBoolValue(ev: ScadaEventBinding, index: number, value: boolean): void {
  const cur = ev.actions[index];
  patchAction(ev, index, { ...cur, value });
}

/** bool 固定值的「二次确认」开关 */
function setConfirm(ev: ScadaEventBinding, index: number, confirm: boolean): void {
  const cur = ev.actions[index];
  patchAction(ev, index, { ...cur, type: confirm ? "confirmWrite" : "writeTag" });
}

/** 修改 prompt 参数；空值删除键，避免存一堆 undefined */
function patchPrompt(ev: ScadaEventBinding, index: number, patch: Partial<NonNullable<ScadaAction["prompt"]>>, commit = true): void {
  const cur = ev.actions[index];
  const prompt = { ...(cur.prompt ?? {}), ...patch };
  for (const key of Object.keys(prompt) as Array<keyof typeof prompt>) {
    if (prompt[key] === undefined) delete prompt[key];
  }
  patchAction(ev, index, { ...cur, prompt }, commit);
}

/* ------------------------------ 选点 ------------------------------ */

const pickerVisible = ref(false);
const pickerCollectorId = ref("");
/** 待回填动作：elementId#event#index，弹窗开着时切图元也不会写错行 */
const pickingKey = ref("");

function openPicker(ev: ScadaEventBinding, index: number): void {
  const action = ev.actions[index];
  pickingKey.value = `${ev.elementId}#${ev.event}#${index}`;
  pickerCollectorId.value = scadaTagCollector(action.tag) || "";
  pickerVisible.value = true;
}

/** 选点回调：并入元信息（类型/读写性/单位），再按类型切换写入方式 */
function onPicked(list: ScadaPickedPoint[]): void {
  const picked = list[0];
  const key = pickingKey.value;
  pickingKey.value = "";
  if (!picked || !key) return;
  const [elementId, event, indexText] = key.split("#");
  const ev = events.value.find(item => item.elementId === elementId && item.event === event);
  const index = Number(indexText);
  if (!ev || !Number.isInteger(index) || !ev.actions[index]) return;

  store.upsertPointMeta({
    tag: picked.remoteTag,
    pointName: picked.name || picked.remoteTag,
    dataType: (picked.dataType || "string") as PointDataType,
    unit: picked.unit,
    group: "",
    collectorId: picked.collectorId,
    accessMode: (picked.accessMode || "read") as "read" | "write" | "readwrite"
  });
  setWriteTag(ev, index, picked.tag);
}
</script>

<style scoped lang="scss">
.event-editor {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

/* 一个触发方式一张卡片 */
.ev-card {
  padding: 8px;
  margin-bottom: 4px;
  background: var(--el-fill-color-blank);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 6px;
}

/* 悬停反馈：与事件卡片同级的设置块 */
.ev-hover {
  padding: 8px;
  margin-bottom: 4px;
  background: var(--el-fill-color-blank);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 6px;
}

.ev-hover-head {
  display: flex;
  gap: 6px;
  align-items: center;
  margin-bottom: 4px;
}

/* 卡片头：触发方式 + 动作数 + 删除 */
.ev-head {
  display: flex;
  gap: 6px;
  align-items: center;
  margin-bottom: 4px;
}

.ev-count {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.ev-del {
  margin-left: auto;
}

.ev-issue {
  margin-bottom: 4px;
}

/* 单条动作：浅色内嵌块，和绑定卡片区分层级 */
.ev-action {
  padding: 6px;
  margin-bottom: 6px;
  background: var(--el-fill-color-lighter);
  border-radius: 4px;
}

.ev-action-head {
  display: flex;
  gap: 6px;
  align-items: center;
  margin-bottom: 4px;

  .el-button:last-child {
    margin-left: auto;
  }
}

.ev-action-no {
  font-size: 12px;
  font-weight: 600;
  color: var(--el-text-color-regular);
}

.ev-row {
  display: flex;
  gap: 6px;
  align-items: center;
  margin-bottom: 4px;
}

.ev-label {
  flex: 0 0 62px;
  font-size: 12px;
  color: var(--el-text-color-regular);
  text-align: right;
}

.ev-control {
  flex: 1;
  min-width: 0;
}

.ev-pick {
  flex-shrink: 0;
}

.ev-inline {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
}

.ev-mode {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.ev-hint {
  padding: 2px 0;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.ev-add {
  width: 100%;
}

/* 点位下拉选项：与绑定规则一致 */
.point-option {
  display: flex;
  gap: 8px;
  align-items: center;

  .point-name {
    max-width: 130px;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .point-tag {
    font-size: 11px;
    color: var(--el-text-color-secondary);
  }

  .point-meta {
    margin-left: auto;
    font-size: 11px;
    color: var(--el-text-color-secondary);
  }
}

/* 目标画面选项：名称 / 编码 / 状态 */
.scene-option {
  display: flex;
  gap: 8px;
  align-items: center;

  .scene-name {
    max-width: 150px;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .scene-code {
    font-size: 11px;
    color: var(--el-text-color-secondary);
  }

  .scene-status {
    margin-left: auto;
    font-size: 11px;
    color: var(--el-text-color-secondary);
  }
}
</style>

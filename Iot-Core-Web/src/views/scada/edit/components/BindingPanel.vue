<!--
  日期 2026-11-29
  作者：范范zwf
  作用：【编辑组态】属性绑定面板：点位选择、条件规则、兜底值、事件动作
-->
<template>
  <!-- 右侧属性/绑定面板：上方静态属性，下方绑定规则，纵向排列 -->
  <div class="binding-panel">
    <!-- ① 静态属性（可折叠）：外观值与绑定开关放在同一个面板里，右侧不再分三栏 -->
    <section class="bp-section">
      <!-- 折叠标题：箭头旋转表示展开态 -->
      <button type="button" class="bp-caption" @click="propsOpen = !propsOpen">
        <el-icon class="bp-caret" :class="{ open: propsOpen }"><ArrowRight /></el-icon>
        <span>{{ t("scada.edStaticProps") }}</span>
        <el-tag v-if="info.baseId && !info.isBackground" size="small" effect="plain">{{ t("scada.edBindHint") }}</el-tag>
      </button>
      <!-- 折叠内容：复用静态属性面板（属性修改向上抛给页面） -->
      <div v-show="propsOpen" class="bp-props">
        <PropertyPanel
          :info="info"
          @attr="(prop, value, commit) => emit('attr', prop, value, commit)"
          @title="(value, commit) => emit('title', value, commit)"
          @commit="emit('commit')"
        />
      </div>
    </section>

    <!-- ② 绑定规则：一条绑定只改一个属性 -->
    <section class="bp-section bp-bind">
      <!-- 区块标题：图标 + 名称 + 当前绑定条数 -->
      <div class="bp-caption static">
        <el-icon><Link /></el-icon>
        <span>{{ t("scada.edBindSection") }}</span>
        <el-tag size="small" type="info">{{ entries.length }}</el-tag>
      </div>

      <!-- 未选中/选中背景图元时的空态提示 -->
      <el-empty v-if="!info.baseId" :image-size="40" :description="t('scada.edNoSelection')" />
      <el-empty v-else-if="info.isBackground" :image-size="40" :description="t('scada.edBackgroundBindHint')" />
      <template v-else>
        <!-- 一张卡片 = 一个属性的绑定：点位 + 计算 + 条件 + 兜底/无效 + 开关 -->
        <div v-for="entry in entries" :key="entry.prop" class="bind-card">
          <!-- 卡片头：属性名 + 结果类型 + 删除（即关闭该属性的绑定） -->
          <div class="bind-card-head">
            <span class="bind-prop">{{ propLabel(entry.prop) }}</span>
            <el-tag size="small" effect="plain">{{ typeLabel(entry.targetType) }}</el-tag>
            <el-button link size="small" type="danger" class="bind-del" @click="removeBinding(entry)">
              {{ t("scada.edDelete") }}
            </el-button>
          </div>

          <!-- 该绑定的校验问题（错误红 / 告警黄） -->
          <el-alert
            v-for="issue in issuesOf(entry)"
            :key="issue.msg"
            :title="issue.msg"
            :type="issue.level === 'error' ? 'error' : 'warning'"
            :closable="false"
            show-icon
            class="bind-issue"
          />

          <!-- 第一行：绑定点位下拉（可搜索/可手输正常 tag）+ 选点按钮 -->
          <div class="bind-row">
            <label class="bind-label">{{ t("scada.edPoint") }}</label>
            <el-select
              :model-value="entry.tag ?? ''"
              size="small"
              filterable
              clearable
              allow-create
              default-first-option
              class="bind-control"
              :placeholder="t('scada.edPointPick')"
              @change="value => patch(entry, { tag: store.boundTag(String(value ?? '')) })"
            >
              <!-- 选项显示：点位名称 + 规范 tag + 类型/单位 -->
              <el-option v-for="item in points" :key="item.tag" :label="item.label" :value="item.tag">
                <div class="point-option">
                  <span class="point-name">{{ item.name || item.tag }}</span>
                  <span v-if="item.name" class="point-tag">{{ item.tag }}</span>
                  <span class="point-meta">{{ item.dataType }}{{ item.unit ? ` · ${item.unit}` : "" }}</span>
                </div>
              </el-option>
            </el-select>
            <el-button size="small" :icon="Aim" class="bind-pick" @click="openPicker(entry)">
              {{ t("scada.edPickPoint") }}
            </el-button>
          </div>

          <!-- 第二行：计算表达式（可选，对原始值做算术/函数加工） -->
          <div class="bind-row">
            <label class="bind-label">{{ t("scada.edCalc") }}</label>
            <el-input
              :model-value="entry.calc ?? ''"
              size="small"
              class="bind-control"
              :placeholder="t('scada.edCalcHint')"
              @update:model-value="value => patch(entry, { calc: String(value ?? '') }, false)"
              @change="emit('commit')"
            />
          </div>

          <!-- 条件规则区：按顺序匹配，命中后输出对应结果值 -->
          <div class="bind-cond">
            <div class="bind-cond-head">
              <span>{{ t("scada.edConditions") }}</span>
              <el-button link size="small" :icon="Plus" @click="addRule(entry)">{{ t("scada.edConditionAdd") }}</el-button>
            </div>
            <div v-if="entry.conditions.length" class="bind-hint">{{ t("scada.edConditionHint") }}</div>
            <!-- 每条规则一行（可上下移动/删除） -->
            <ConditionalRow
              v-for="(rule, index) in entry.conditions"
              :key="index"
              :rule="rule"
              :target-type="entry.targetType"
              :prop="entry.prop"
              :point-type="pointTypeOf(entry)"
              :index="index"
              :total="entry.conditions.length"
              @update:rule="next => updateRule(entry, index, next)"
              @commit="emit('commit')"
              @remove="removeRule(entry, index)"
              @move="dir => moveRule(entry, index, dir)"
            />
            <div v-if="!entry.conditions.length" class="bind-hint">{{ t("scada.edConditionEmpty") }}</div>
          </div>

          <!-- 兜底值：无点位值/无规则命中时使用（图片地址用选图器） -->
          <div class="bind-row">
            <label class="bind-label">{{ t("scada.edDefault") }}</label>
            <div class="bind-control">
              <ImageValueEditor
                v-if="isImageHrefProp(entry.prop)"
                :model-value="entry.default"
                @update:model-value="value => patch(entry, { default: value }, false)"
                @commit="emit('commit')"
              />
              <ValueEditor
                v-else
                :model-value="entry.default"
                :target-type="entry.targetType"
                :prop="entry.prop"
                :placeholder="t('scada.edDefault')"
                @update:model-value="value => patch(entry, { default: value }, false)"
                @commit="emit('commit')"
              />
            </div>
          </div>

          <!-- 无效值：类型不符/转换失败时使用，可清空回退到兜底值 -->
          <div class="bind-row">
            <label class="bind-label">{{ t("scada.edInvalid") }}</label>
            <div class="bind-control bind-invalid">
              <ImageValueEditor
                v-if="isImageHrefProp(entry.prop)"
                :model-value="entry.invalid ?? entry.default"
                @update:model-value="value => patch(entry, { invalid: value }, false)"
                @commit="emit('commit')"
              />
              <ValueEditor
                v-else
                :model-value="entry.invalid ?? entry.default"
                :target-type="entry.targetType"
                :prop="entry.prop"
                :placeholder="t('scada.edInvalidHint')"
                @update:model-value="value => patch(entry, { invalid: value }, false)"
                @commit="emit('commit')"
              />
              <el-button link size="small" :disabled="entry.invalid === undefined" @click="patch(entry, { invalid: undefined })">
                {{ t("scada.edClear") }}
              </el-button>
            </div>
          </div>

          <!-- 该绑定总开关：关闭后运行时不求值、不写属性 -->
          <div class="bind-row">
            <label class="bind-label">{{ t("scada.edEnabled") }}</label>
            <el-switch
              :model-value="entry.enabled !== false"
              size="small"
              @change="value => patch(entry, { enabled: !!value })"
            />
          </div>

          <!-- 备注：方便多人维护时说明这条绑定的用途 -->
          <div class="bind-row">
            <label class="bind-label">{{ t("scada.remark") }}</label>
            <el-input
              :model-value="entry.remark ?? ''"
              size="small"
              class="bind-control"
              maxlength="100"
              @update:model-value="value => patch(entry, { remark: String(value ?? '') }, false)"
              @change="emit('commit')"
            />
          </div>
        </div>

        <!-- 添加属性绑定下拉：只在还有可绑属性时出现 -->
        <el-select
          v-if="addableProps.length"
          :model-value="''"
          size="small"
          filterable
          class="bind-add"
          :placeholder="t('scada.edBindAdd')"
          @change="addBinding"
        >
          <el-option v-for="meta in addableProps" :key="meta.prop" :label="`${meta.label}（${meta.prop}）`" :value="meta.prop" />
        </el-select>
      </template>
    </section>

    <!-- ③ 事件：触发方式 → 动作列表（写数据 / 弹窗 / 切画面 / 关弹窗） -->
    <section class="bp-section bp-event">
      <!-- 区块标题：图标 + 名称 + 当前动作总数 -->
      <button type="button" class="bp-caption" @click="eventsOpen = !eventsOpen">
        <el-icon class="bp-caret" :class="{ open: eventsOpen }"><ArrowRight /></el-icon>
        <span>{{ t("scada.edEventSection") }}</span>
        <el-tag size="small" type="info">{{ eventActionCount }}</el-tag>
      </button>
      <!-- 折叠内容：事件编辑器自行读写 store，只把改动通知抛给页面压历史 -->
      <div v-show="eventsOpen">
        <EventEditor :info="info" :points="points" :issues="issues" @commit="emit('commit')" />
      </div>
    </section>

    <!-- ④ 选点弹窗：直连采集器读驱动/点位，回填带 `[采集器]` 前缀的规范 tag -->
    <RePointSelector
      v-model:visible="pickerVisible"
      :multiple="false"
      :default-collector-id="pickerCollectorId"
      @confirm="onPicked"
    />
  </div>
</template>

<script setup lang="ts">
/**
 * 绑定面板（文档 §9.9）：属性 → 点位 → calc → 条件规则 → 兜底值。
 *
 * 与静态属性的关系：外观值在顶部可折叠区块里改（PropertyPanel），
 * 这里只列"已开启绑定"的属性，避免把 40 多个可绑定属性铺成一屏开关。
 * 开关的语义没丢：底部"添加属性绑定"就是开启，卡片右上角"删除"就是关闭。
 */
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import { Aim, ArrowRight, Link, Plus } from "@element-plus/icons-vue";
import type {
  BindingValue,
  ConditionRule,
  PointDataType,
  PointItem,
  PropBindingEntry,
  PropValueType
} from "../../types/view-config";
import { bindablePropsOf, isImageHrefProp, PROP_META } from "../../utils/prop-meta";
import type { BindingIssue } from "../../utils/validator";
import type { SelectionInfo } from "../canvas";
import { useScadaEditorStore } from "../store";
import PropertyPanel from "./PropertyPanel.vue";
import ConditionalRow from "./ConditionalRow.vue";
import EventEditor from "./EventEditor.vue";
import ValueEditor from "./ValueEditor.vue";
import ImageValueEditor from "./ImageValueEditor.vue";
import RePointSelector from "@/components/RePointSelector";
import { bareScadaTag, scadaTagCollector } from "@/utils/scadaTag";
import type { ScadaPickedPoint } from "@/utils/scadaTag";

interface PointOption {
  tag: string;
  label: string;
  name: string;
  dataType: string;
  unit: string;
}

const props = defineProps<{
  info: SelectionInfo;
  points: PointOption[];
  issues: BindingIssue[];
}>();

const emit = defineEmits<{
  attr: [prop: string, value: string, commit: boolean];
  title: [value: string, commit: boolean];
  commit: [];
}>();

const { t } = useI18n();
/** 编辑器 store：绑定数据、点位字典、tag 规范化均由此读写 */
const store = useScadaEditorStore();
/** 静态属性区块是否展开 */
const propsOpen = ref(true);
/** 事件区块是否展开 */
const eventsOpen = ref(true);

/** 当前选中图元的动作总数（折叠状态下也能看出配了多少） */
const eventActionCount = computed(() => store.selectionEvents.reduce((sum, ev) => sum + ev.actions.length, 0));

/** 结果类型 → i18n 文案 key */
const TYPE_LABEL: Record<PropValueType, string> = {
  number: "scada.edTypeNumber",
  boolean: "scada.edTypeBoolean",
  string: "scada.edTypeString",
  color: "scada.edTypeColor",
  "enum-svg": "scada.edTypeEnum"
};

/** 当前选中图元的全部绑定条目 */
const entries = computed<PropBindingEntry[]>(() => {
  const base = props.info.baseId;
  if (!base) return [];
  return store.binding.bindings.filter(entry => entry.elementId === base);
});

/** 已被绑定的属性名集合（用于过滤可添加列表） */
const usedProps = computed(() => new Set(entries.value.map(entry => entry.prop)));

/** 还没绑定的属性：类型限定内、且未出现在卡片里 */
const addableProps = computed(() => {
  if (!props.info.type || props.info.isBackground) return [];
  return bindablePropsOf(props.info.type).filter(meta => !usedProps.value.has(meta.prop));
});

/** 属性名 → 中文标签（未登记的属性直接显示原 prop） */
function propLabel(prop: string): string {
  return PROP_META[prop]?.label ?? prop;
}

/** 结果类型 → 本地化文案 */
function typeLabel(type: PropValueType): string {
  return t(TYPE_LABEL[type] ?? "scada.edTypeString");
}

/** 查当前绑定点位的数据类型（决定条件对比值怎么存） */
function pointTypeOf(entry: PropBindingEntry): PointDataType | undefined {
  // 字典 key 恒为裸 tag：绑定值带 `[采集器]` 前缀时先剥掉再查
  return entry.tag ? store.pointDict[bareScadaTag(entry.tag)]?.dataType : undefined;
}

/* ------------------------------ 选点弹窗 ------------------------------ */

const pickerVisible = ref(false);
/** 选点弹窗默认定位的采集器（从已有 tag 前缀推导） */
const pickerCollectorId = ref("");
/** 待回填的绑定：用 elementId#prop 定位，弹窗开着时切图元也不会写错行 */
const pickingKey = ref("");

/** 打开选点弹窗：记住目标绑定（elementId#prop）与默认采集器 */
function openPicker(entry: PropBindingEntry): void {
  pickingKey.value = `${entry.elementId}#${entry.prop}`;
  pickerCollectorId.value = scadaTagCollector(entry.tag) || "";
  pickerVisible.value = true;
}

/** 选点回调：并入点位元信息，并把规范 tag 回填到目标绑定 */
async function onPicked(list: ScadaPickedPoint[]): Promise<void> {
  const picked = list[0];
  const key = pickingKey.value;
  pickingKey.value = "";
  const entry = entries.value.find(item => `${item.elementId}#${item.prop}` === key);
  if (!picked || !entry) return;

  // 元信息并入本地副本：保存时随 binding.points 落库，类型适配与运行前校验立刻可用
  store.upsertPointMeta({
    tag: picked.remoteTag,
    pointName: picked.name || picked.remoteTag,
    dataType: (picked.dataType || "string") as PointDataType,
    unit: picked.unit,
    group: "",
    collectorId: picked.collectorId,
    accessMode: (picked.accessMode || "read") as PointItem["accessMode"]
  });
  patch(entry, { tag: picked.tag });
}

/** 取该绑定自身的校验问题列表 */
function issuesOf(entry: PropBindingEntry): BindingIssue[] {
  return props.issues.filter(issue => issue.elementId === entry.elementId && issue.prop === entry.prop);
}

/** 修改绑定条目：合并后写回 store；commit=true 时同时压历史 */
function patch(entry: PropBindingEntry, next: Partial<PropBindingEntry>, commit = true): void {
  store.upsertEntry({ ...entry, ...next });
  if (commit) emit("commit");
}

/** 新增一条属性绑定（类型由属性元数据决定） */
function addBinding(prop: string): void {
  const meta = PROP_META[prop];
  if (!meta || !props.info.baseId) return;
  store.ensureEntry(props.info.baseId, prop, meta.targetType);
  emit("commit");
}

/** 删除一条属性绑定（即关闭该属性的数据驱动） */
function removeBinding(entry: PropBindingEntry): void {
  store.removeEntry(entry.elementId, entry.prop);
  emit("commit");
}

/**
 * 新建条件的初始结果：留空，不预设 0/false。
 * 留空表示"未配置"——运行期命中后数值属性跳过写入、保留画面原值；
 * 预填 false 会被用户当成"已经配了命中后置假"，反而误导。
 */
function defaultResult(): BindingValue {
  return "";
}

/** 新增一条条件规则（默认 eq + 空对比值 + 空结果） */
function addRule(entry: PropBindingEntry): void {
  const rule: ConditionRule = { op: "eq", val: "", result: defaultResult() };
  patch(entry, { conditions: [...entry.conditions, rule] });
}

/** 更新某条规则（输入期不压历史） */
function updateRule(entry: PropBindingEntry, index: number, rule: ConditionRule): void {
  const next = [...entry.conditions];
  next[index] = rule;
  patch(entry, { conditions: next }, false);
}

/** 删除某条规则 */
function removeRule(entry: PropBindingEntry, index: number): void {
  patch(entry, { conditions: entry.conditions.filter((_, i) => i !== index) });
}

/** 上移/下移某条规则（决定匹配优先级） */
function moveRule(entry: PropBindingEntry, index: number, dir: -1 | 1): void {
  const target = index + dir;
  if (target < 0 || target >= entry.conditions.length) return;
  const next = [...entry.conditions];
  const [item] = next.splice(index, 1);
  next.splice(target, 0, item);
  patch(entry, { conditions: next });
}
</script>

<style scoped lang="scss">
/* 面板容器：三个区块共用一个纵向滚动容器，避免嵌套滚动打架 */
.binding-panel {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
  overflow-y: auto;
}

/* 区块通用内边距 */
.bp-section {
  padding: 8px 12px;
}

/* 绑定区块/事件区块：横向分隔线，滚动交给面板容器 */
.bp-bind,
.bp-event {
  border-top: 1px solid var(--el-border-color-lighter);
}

/* 区块标题：可点击折叠 */
.bp-caption {
  display: flex;
  gap: 6px;
  align-items: center;
  width: 100%;
  padding: 2px 0 6px;
  font-size: 13px;
  font-weight: 600;
  color: var(--el-text-color-primary);
  cursor: pointer;
  background: none;
  border: none;

  &.static {
    cursor: default;
  }

  .bp-caret {
    transition: transform 0.15s;

    &.open {
      transform: rotate(90deg);
    }
  }
}

/* 静态属性折叠内容 */
.bp-props {
  padding-left: 2px;
}

/* 单个属性的绑定卡片 */
.bind-card {
  padding: 8px;
  margin-bottom: 8px;
  background: var(--el-fill-color-blank);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 6px;
}

/* 卡片头：属性名 + 类型 + 删除 */
.bind-card-head {
  display: flex;
  gap: 6px;
  align-items: center;
  margin-bottom: 4px;
}

/* 卡片头属性名 */
.bind-prop {
  font-size: 13px;
  font-weight: 600;
}

/* 删除按钮靠右 */
.bind-del {
  margin-left: auto;
}

/* 校验问题提示条 */
.bind-issue {
  margin-bottom: 4px;
}

/* 一行表单项 */
.bind-row {
  display: flex;
  gap: 6px;
  align-items: center;
  margin-bottom: 4px;
}

/* 表单项标签 */
.bind-label {
  flex: 0 0 62px;
  font-size: 12px;
  color: var(--el-text-color-regular);
  text-align: right;
}

/* 表单项控件占满剩余宽度 */
.bind-control {
  flex: 1;
  min-width: 0;
}

/* 选点按钮不伸缩 */
.bind-pick {
  flex-shrink: 0;
}

/* 无效值行：控件 + 清空按钮 */
.bind-invalid {
  display: flex;
  gap: 2px;
  align-items: center;
}

/* 条件规则区：上下虚线分隔 */
.bind-cond {
  padding: 4px 0;
  margin: 4px 0;
  border-top: 1px dashed var(--el-border-color-lighter);
  border-bottom: 1px dashed var(--el-border-color-lighter);
}

/* 条件区标题行：标题 + 添加按钮 */
.bind-cond-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 12px;
  color: var(--el-text-color-regular);

  .el-button {
    padding: 0;
  }
}

/* 条件区辅助提示 */
.bind-hint {
  padding: 2px 0;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

/* 添加绑定下拉 */
.bind-add {
  width: 100%;
}

/* 点位下拉选项：名称 / tag / 类型·单位 */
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
</style>

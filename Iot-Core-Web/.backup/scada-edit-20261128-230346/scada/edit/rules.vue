<template>
  <div class="rule-panel">
    <div class="rule-head">
      <span class="rule-title">{{ t("scada.rules") }}</span>
      <el-tag size="small" type="info" round>{{ list.length }}</el-tag>
      <el-button size="small" :icon="Plus" :disabled="disabled" @click="addRule">
        {{ t("scada.ruleAdd") }}
      </el-button>
      <el-button
        size="small"
        :icon="Aim"
        :disabled="disabled || !canAddTag"
        :title="canAddTag ? t('scada.pickFromCollector') : t('scada.pointNoPermHint')"
        @click="bulkVisible = true"
      >
        {{ t("scada.pickFromCollector") }}
      </el-button>
    </div>

    <el-alert v-if="!uids.length" :title="t('scada.ruleNoUids')" type="info" :closable="false" show-icon class="rule-tip" />

    <div class="rule-body">
      <el-empty v-if="!list.length" :description="t('scada.ruleEmpty')" :image-size="60" />
      <el-collapse v-else v-model="opened">
        <el-collapse-item v-for="(r, i) in list" :key="i" :name="i">
          <template #title>
            <div class="rule-item-title">
              <span class="mono">{{ r.uid || r.selector || t("scada.ruleUnnamed") }}</span>
              <span class="rule-summary">{{ summary(r) }}</span>
              <el-button
                link
                type="danger"
                size="small"
                :icon="Delete"
                :disabled="disabled"
                @click.stop="removeRule(i)"
              />
            </div>
          </template>

          <div class="rule-fields">
            <!-- 定位：uid 优先，selector 是退路（规范 §5.2） -->
            <el-form-item :label="t('scada.ruleUid')">
              <el-select
                :model-value="r.uid"
                filterable
                allow-create
                default-first-option
                size="small"
                :disabled="disabled"
                :placeholder="t('scada.ruleUidPick')"
                class="w-full"
                @update:model-value="(v: string) => patch(r, 'uid', v)"
              >
                <el-option v-for="u in uids" :key="u.uid" :label="u.label" :value="u.uid" />
              </el-select>
            </el-form-item>
            <el-form-item :label="t('scada.ruleSelector')">
              <el-input
                :model-value="r.selector"
                size="small"
                clearable
                :disabled="disabled"
                :placeholder="t('scada.ruleSelectorPh')"
                @update:model-value="(v: string) => patch(r, 'selector', v)"
              />
            </el-form-item>

            <el-form-item :label="t('scada.ruleReadTag')">
              <div class="tag-row">
                <el-select
                  :model-value="readTagOf(r)"
                  filterable
                  allow-create
                  default-first-option
                  clearable
                  size="small"
                  :disabled="disabled"
                  class="tag-select"
                  @update:model-value="(v: string) => setRef(r, 'read', v)"
                >
                  <el-option v-for="tag in tags" :key="tag" :label="tag" :value="tag" />
                </el-select>
                <el-button
                  class="tag-pick"
                  size="small"
                  :icon="Aim"
                  :disabled="disabled"
                  :title="t('scada.pickFromCollector')"
                  @click="openPicker(r, 'read', readTagOf(r))"
                />
              </div>
            </el-form-item>
            <el-form-item :label="t('scada.ruleWriteTag')">
              <div class="tag-row">
                <el-select
                  :model-value="writeTagOf(r)"
                  filterable
                  allow-create
                  default-first-option
                  clearable
                  size="small"
                  :disabled="disabled"
                  class="tag-select"
                  @update:model-value="(v: string) => setRef(r, 'write', v)"
                >
                  <el-option v-for="tag in tags" :key="tag" :label="tag" :value="tag" />
                </el-select>
                <el-button
                  class="tag-pick"
                  size="small"
                  :icon="Aim"
                  :disabled="disabled"
                  :title="t('scada.pickFromCollector')"
                  @click="openPicker(r, 'write', writeTagOf(r))"
                />
              </div>
            </el-form-item>

            <!-- 样式映射：属性名 → 条件列表 -->
            <div class="section">
              <div class="section-head">
                <span>{{ t("scada.ruleStyle") }}</span>
                <el-button link type="primary" size="small" :icon="Plus" :disabled="disabled" @click="addStyle(r)">
                  {{ t("scada.ruleAddProp") }}
                </el-button>
              </div>
              <div v-for="entry in styleEntries(r)" :key="entry.prop" class="prop-block">
                <div class="prop-line">
                  <el-select
                    :model-value="entry.prop"
                    filterable
                    allow-create
                    size="small"
                    :disabled="disabled"
                    class="prop-name"
                    @update:model-value="(v: string) => renameStyleTo(r, entry, v)"
                  >
                    <el-option v-for="p in STYLE_PROPS" :key="p" :label="p" :value="p" />
                  </el-select>
                  <el-button link type="danger" size="small" :icon="Delete" :disabled="disabled" @click="removeStyle(r, entry.prop)" />
                </div>
                <div v-for="(c, ci) in entry.conds" :key="ci" class="cond-line">
                  <el-input
                    :model-value="condText(c.when)"
                    size="small"
                    :disabled="disabled"
                    :placeholder="t('scada.ruleWhenPh')"
                    class="cond-when"
                    @update:model-value="(v: string) => setCond(c, 'when', v)"
                  />
                  <el-input
                    :model-value="condText(c.set)"
                    size="small"
                    :disabled="disabled"
                    :placeholder="t('scada.ruleSetPh')"
                    class="cond-set"
                    @update:model-value="(v: string) => setCond(c, 'set', v)"
                  />
                  <el-button link type="danger" size="small" :icon="Close" :disabled="disabled" @click="delCond(r, entry.prop, ci)" />
                  <el-button v-if="ci === entry.conds.length - 1" link type="primary" size="small" :icon="Plus" :disabled="disabled" @click="addCond(r, entry.prop)" />
                </div>
                <div v-if="condError(entry.conds)" class="cond-error">{{ condError(entry.conds) }}</div>
              </div>
            </div>

            <!-- 文本映射 -->
            <div class="section">
              <div class="section-head">
                <span>{{ t("scada.ruleText") }}</span>
                <el-button
                  v-if="!r.textMapping"
                  link
                  type="primary"
                  size="small"
                  :icon="Plus"
                  :disabled="disabled"
                  @click="addText(r)"
                >
                  {{ t("scada.ruleEnable") }}
                </el-button>
                <el-button v-else link type="danger" size="small" :icon="Delete" :disabled="disabled" @click="dropKey(r, 'textMapping')" />
              </div>
              <template v-if="r.textMapping">
                <el-form-item :label="t('scada.ruleTextTag')">
                  <div class="tag-row">
                    <el-select
                      :model-value="r.textMapping.tag"
                      filterable
                      allow-create
                      clearable
                      size="small"
                      :disabled="disabled"
                      class="tag-select"
                      @update:model-value="(v: string) => setText(r, 'tag', v)"
                    >
                      <el-option v-for="tag in tags" :key="tag" :label="tag" :value="tag" />
                    </el-select>
                    <el-button
                      class="tag-pick"
                      size="small"
                      :icon="Aim"
                      :disabled="disabled"
                      :title="t('scada.pickFromCollector')"
                      @click="openPicker(r, 'text', r.textMapping.tag || '')"
                    />
                  </div>
                </el-form-item>
                <el-form-item :label="t('scada.ruleFormat')">
                  <el-input
                    :model-value="r.textMapping.format"
                    size="small"
                    :disabled="disabled"
                    placeholder="{value:.1f} ℃"
                    @update:model-value="(v: string) => setText(r, 'format', v)"
                  />
                  <div v-if="r.textMapping.format && fmtError(r.textMapping.format)" class="cond-error">
                    {{ fmtError(r.textMapping.format) }}
                  </div>
                </el-form-item>
                <el-form-item :label="t('scada.ruleTarget')">
                  <el-input
                    :model-value="r.textMapping.target"
                    size="small"
                    clearable
                    :disabled="disabled"
                    placeholder="text"
                    @update:model-value="(v: string) => setText(r, 'target', v)"
                  />
                </el-form-item>
              </template>
            </div>

            <!-- 图片映射：点位值 → <image> 的 href（媒体库 key 或直接地址） -->
            <div class="section">
              <div class="section-head">
                <span>{{ t("scada.ruleSrc") }}</span>
                <el-button
                  v-if="!r.srcMapping"
                  link
                  type="primary"
                  size="small"
                  :icon="Plus"
                  :disabled="disabled"
                  @click="addSrc(r)"
                >
                  {{ t("scada.ruleEnable") }}
                </el-button>
                <el-button v-else link type="danger" size="small" :icon="Delete" :disabled="disabled" @click="dropKey(r, 'srcMapping')" />
              </div>
              <template v-if="r.srcMapping">
                <el-form-item :label="t('scada.ruleSrcTag')">
                  <div class="tag-row">
                    <el-select
                      :model-value="r.srcMapping.tag"
                      filterable
                      allow-create
                      clearable
                      size="small"
                      :disabled="disabled"
                      class="tag-select"
                      @update:model-value="(v: string) => setSrc(r, 'tag', v)"
                    >
                      <el-option v-for="tag in tags" :key="tag" :label="tag" :value="tag" />
                    </el-select>
                    <el-button
                      class="tag-pick"
                      size="small"
                      :icon="Aim"
                      :disabled="disabled"
                      :title="t('scada.pickFromCollector')"
                      @click="openPicker(r, 'src', r.srcMapping.tag || '')"
                    />
                  </div>
                </el-form-item>
                <el-form-item :label="t('scada.ruleSrcTarget')">
                  <el-input
                    :model-value="r.srcMapping.target"
                    size="small"
                    clearable
                    :disabled="disabled"
                    placeholder="image"
                    @update:model-value="(v: string) => setSrc(r, 'target', v)"
                  />
                </el-form-item>
                <div class="section-hint">{{ t("scada.ruleSrcHint") }}</div>
              </template>
            </div>

            <!-- 显隐 -->
            <div class="section">
              <div class="section-head">
                <span>{{ t("scada.ruleVisibility") }}</span>
                <el-button
                  v-if="!r.visibility"
                  link
                  type="primary"
                  size="small"
                  :icon="Plus"
                  :disabled="disabled"
                  @click="addVis(r)"
                >
                  {{ t("scada.ruleEnable") }}
                </el-button>
                <el-button v-else link type="danger" size="small" :icon="Delete" :disabled="disabled" @click="dropKey(r, 'visibility')" />
              </div>
              <template v-if="r.visibility">
                <el-form-item :label="t('scada.ruleVisTag')">
                  <div class="tag-row">
                    <el-select
                      :model-value="r.visibility.tag"
                      filterable
                      allow-create
                      clearable
                      size="small"
                      :disabled="disabled"
                      class="tag-select"
                      @update:model-value="(v: string) => setVis(r, 'tag', v)"
                    >
                      <el-option v-for="tag in tags" :key="tag" :label="tag" :value="tag" />
                    </el-select>
                    <el-button
                      class="tag-pick"
                      size="small"
                      :icon="Aim"
                      :disabled="disabled"
                      :title="t('scada.pickFromCollector')"
                      @click="openPicker(r, 'visibility', r.visibility.tag || '')"
                    />
                  </div>
                </el-form-item>
                <el-form-item :label="t('scada.ruleShowWhen')">
                  <el-input
                    :model-value="r.visibility.showWhen"
                    size="small"
                    :disabled="disabled"
                    placeholder="value == 1"
                    @update:model-value="(v: string) => setVis(r, 'showWhen', v)"
                  />
                  <div v-if="r.visibility.showWhen && whenError(r.visibility.showWhen)" class="cond-error">
                    {{ whenError(r.visibility.showWhen) }}
                  </div>
                </el-form-item>
                <el-form-item :label="t('scada.ruleHiddenDisplay')">
                  <el-select
                    :model-value="r.visibility.hiddenDisplay ?? 'hidden'"
                    size="small"
                    :disabled="disabled"
                    class="w-full"
                    @update:model-value="(v: string) => setVis(r, 'hiddenDisplay', v)"
                  >
                    <el-option :label="t('scada.hiddenDisplayNone')" value="hidden" />
                    <el-option :label="t('scada.hiddenDisplayCollapse')" value="collapse" />
                  </el-select>
                </el-form-item>
              </template>
            </div>

            <!-- 事件动作 -->
            <div class="section">
              <div class="section-head"><span>{{ t("scada.ruleEvents") }}</span></div>
              <div v-for="name in EVENT_NAMES" :key="name" class="event-block">
                <el-select
                  :model-value="eventOf(r, name).type"
                  clearable
                  size="small"
                  :disabled="disabled"
                  class="event-name"
                  @update:model-value="(v: string) => setEventType(r, name, v)"
                >
                  <el-option v-for="a in ACTION_TYPES" :key="a" :label="t(`scada.action.${a}`)" :value="a" />
                </el-select>
                <template v-if="eventOf(r, name).type">
                  <el-select
                    v-if="needs(r, name, 'tag')"
                    :model-value="payloadOf(r, name).tag"
                    filterable
                    allow-create
                    size="small"
                    :disabled="disabled"
                    class="event-field"
                    @update:model-value="(v: string) => setPayload(r, name, 'tag', v)"
                  >
                    <el-option v-for="tag in tags" :key="tag" :label="tag" :value="tag" />
                  </el-select>
                  <el-button
                    v-if="needs(r, name, 'tag')"
                    class="tag-pick"
                    size="small"
                    :icon="Aim"
                    :disabled="disabled"
                    :title="t('scada.pickFromCollector')"
                    @click="openPicker(r, 'event', payloadOf(r, name).tag || '', name)"
                  />
                  <el-input
                    v-if="needs(r, name, 'value')"
                    :model-value="scalarText(payloadOf(r, name).value)"
                    size="small"
                    :disabled="disabled"
                    class="event-field"
                    :placeholder="t('scada.ruleValuePh')"
                    @update:model-value="(v: string) => setPayload(r, name, 'value', parseScalar(v))"
                  />
                  <el-select
                    v-if="needs(r, name, 'screen')"
                    :model-value="payloadOf(r, name).screenId"
                    filterable
                    allow-create
                    size="small"
                    :disabled="disabled"
                    class="event-field"
                    :placeholder="t('scada.ruleScreenPh')"
                    @update:model-value="(v: string) => setPayload(r, name, 'screenId', v)"
                  >
                    <el-option
                      v-for="s in screens"
                      :key="s.screenKey"
                      :label="`${s.name}（${s.code || s.screenKey}）`"
                      :value="s.code || s.screenKey"
                    />
                  </el-select>
                  <el-select
                    v-if="needs(r, name, 'panel')"
                    :model-value="payloadOf(r, name).panelId"
                    filterable
                    allow-create
                    size="small"
                    :disabled="disabled"
                    class="event-field"
                    :placeholder="t('scada.rulePanelPh')"
                    @update:model-value="(v: string) => setPayload(r, name, 'panelId', v)"
                  >
                    <el-option
                      v-for="s in panels"
                      :key="s.screenKey"
                      :label="`${s.name}（${s.code || s.screenKey}）`"
                      :value="s.code || s.screenKey"
                    />
                  </el-select>
                  <el-input
                    v-if="needs(r, name, 'message')"
                    :model-value="payloadOf(r, name).message"
                    size="small"
                    :disabled="disabled"
                    class="event-field"
                    :placeholder="t('scada.ruleMessagePh')"
                    @update:model-value="(v: string) => setPayload(r, name, 'message', v)"
                  />
                </template>
              </div>
            </div>
          </div>
        </el-collapse-item>
      </el-collapse>
    </div>

    <!-- 处处点位输入共用：单选回填当前字段，多选只负责把点位登记进字典 -->
    <RePointSelector
      v-model:visible="picker.visible"
      :multiple="false"
      :default-collector-id="pickCollector"
      @confirm="onSinglePicked"
    />
    <RePointSelector v-model:visible="bulkVisible" multiple @confirm="onBulkPicked" />
  </div>
</template>

<script setup lang="ts">
/**
 * bind.json 的规则面板。
 *
 * 三条刻意的设计，改动前先读：
 * 1) 与页面共享同一份规则数组（不是副本）。面板就地改，改完 emit("change") 让页面置脏；
 *    页面保存时直接把这份数组序列化给后端。做成副本的话，画布与规则来回切换必然丢一边。
 * 2) when / format 用运行时同一份解析器即时校验（condition.ts），报错文案与后端一字不差。
 *    编辑期看得见、发布期被 409 挡下，两边判定必须同源，否则"能存不能发"无从解释。
 * 3) 空字段一律 delete 掉键而不是留 null。规范里"没有文本映射"和"文本映射的 tag 为空"
 *    是两件事，落一堆 null 会让后端把半填的对象当成有效映射去校验。
 */
import { computed, reactive, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { Aim, Close, Delete, Plus } from "@element-plus/icons-vue";
import RePointSelector from "@/components/RePointSelector";
import type { PickedPoint } from "@/components/RePointSelector/types";
import type { BindAction, BindActionPayload, BindCondition, BindRule } from "../runtime/bind-types";
import { validateFormat, validateWhen } from "../runtime/condition";

defineOptions({ name: "ScadaRulePanel" });

const props = defineProps<{
  modelValue: BindRule[];
  /** 画布上的实例：uid + 人类可读名，由页面从编辑器 store 实时取 */
  uids: { uid: string; label: string }[];
  /** 点位字典里的全部 tag */
  tags: string[];
  /** 可跳转的整屏与可弹出的面板 */
  screens: { screenKey: string; name: string; code: string; screenType: string }[];
  /** 点位 → 归属采集器实例，打开选点器时定位到已登记的那台 */
  tagCollector?: Record<string, string>;
  /** 有 scada:tag:add 才允许把选中的点位落进字典 */
  canAddTag?: boolean;
  disabled?: boolean;
}>();

const emit = defineEmits<{
  (e: "update:modelValue", v: BindRule[]): void;
  (e: "change"): void;
  /** 单个点位选回某个字段：父级负责落 t_tag（已登记则忽略） */
  (e: "point-picked", p: PickedPoint): void;
  /** 批量选点：只登记字典，不回填字段 */
  (e: "points-picked", ps: PickedPoint[]): void;
}>();

const { t } = useI18n();

/** 后端只挂载这三个事件，其余写了也无效（runtime/index.ts 的 SUPPORTED_EVENTS 同源） */
const EVENT_NAMES = ["click", "dblclick", "contextmenu"] as const;
const ACTION_TYPES = ["writeTag", "confirmWrite", "openScreen", "popupPanel", "closePanel"] as const;
/**
 * 常用 SVG 表现属性；面板允许自填，因为后端只限字符集不限白名单。
 * 属性名与 runtime applyStyles 的 setAttribute 直通，属性面板里能改的
 * 颜色/线宽/线型/字体/显隐都在这里可绑（几何按设计不做数据绑定）。
 * font-family 不在列：字体统一用浏览器默认，面板已不再提供字体选择。
 */
const STYLE_PROPS = [
  "fill",
  "stroke",
  "stroke-width",
  "stroke-dasharray",
  "stroke-linecap",
  "opacity",
  "fill-opacity",
  "stroke-opacity",
  "display",
  "visibility",
  "font-size",
  "font-weight",
  "font-style",
  "text-decoration",
  "writing-mode",
  "text-anchor",
  "dominant-baseline"
];

const list = ref<BindRule[]>([]);
const opened = ref<number[]>([]);

// 同引用就不替换，避免父组件重渲染把就地改的数组换掉
watch(
  () => props.modelValue,
  v => {
    if (v !== list.value) list.value = v ?? [];
  },
  { immediate: true }
);
watch(list, v => emit("update:modelValue", v), { deep: false });

const panels = computed(() => props.screens.filter(s => s.screenType === "panel"));

function changed() {
  emit("change");
}

// ======== 整条规则 ========

function addRule() {
  list.value.push({ uid: props.uids[0]?.uid ?? "" });
  opened.value = [list.value.length - 1];
  changed();
}

function removeRule(i: number) {
  list.value.splice(i, 1);
  opened.value = opened.value.filter(n => n !== i).map(n => (n > i ? n - 1 : n));
  changed();
}

function patch(r: BindRule, key: "uid" | "selector", v: string) {
  const val = (v ?? "").trim();
  if (val) r[key] = val;
  else delete r[key];
  changed();
}

function dropKey<K extends "textMapping" | "srcMapping" | "visibility" | "binding" | "styleMapping" | "events">(r: BindRule, key: K) {
  delete r[key];
  changed();
}

function summary(r: BindRule): string {
  const bits: string[] = [];
  if (r.binding?.read?.tag) bits.push(t("scada.sumRead"));
  if (r.binding?.write?.tag) bits.push(t("scada.sumWrite"));
  const styleCount = Object.keys(r.styleMapping ?? {}).length;
  if (styleCount) bits.push(t("scada.sumStyle", { n: styleCount }));
  if (r.textMapping) bits.push(t("scada.sumText"));
  if (r.srcMapping) bits.push(t("scada.sumSrc"));
  if (r.visibility) bits.push(t("scada.sumVis"));
  const acts = Object.values(r.events ?? {}).filter(a => a?.type).length;
  if (acts) bits.push(t("scada.sumEvents", { n: acts }));
  return bits.join(" · ");
}

// ======== 选点器 ========

/**
 * 六处点位输入共用一台选点器：openPicker 记住“哪条规则的哪个字段”，选中后走已有的
 * setter 写回 —— 落盘格式与手输完全一致，不存在第二套写法。
 */
type PickKind = "read" | "write" | "text" | "src" | "visibility" | "event";

const picker = reactive({
  visible: false,
  kind: "read" as PickKind,
  rule: null as BindRule | null,
  event: ""
});
/** 批量选点：不绑定具体字段，只把点位登记进字典供下拉候选使用 */
const bulkVisible = ref(false);
/** 打开时定位到当前 tag 已登记的采集器；未登记就交给选点器挑第一台 */
const pickCollector = ref("");

function openPicker(r: BindRule, kind: PickKind, current: string, eventName = "") {
  picker.rule = r;
  picker.kind = kind;
  picker.event = eventName;
  pickCollector.value = (current && props.tagCollector?.[current]) || "";
  picker.visible = true;
}

function onSinglePicked(points: PickedPoint[]) {
  const p = points[0];
  const r = picker.rule;
  if (!p || !r) return;
  if (picker.kind === "read") setRef(r, "read", p.tag);
  else if (picker.kind === "write") setRef(r, "write", p.tag);
  else if (picker.kind === "text") setText(r, "tag", p.tag);
  else if (picker.kind === "src") setSrc(r, "tag", p.tag);
  else if (picker.kind === "visibility") setVis(r, "tag", p.tag);
  else if (picker.event) setPayload(r, picker.event, "tag", p.tag);
  picker.rule = null;
  emit("point-picked", p);
}

function onBulkPicked(points: PickedPoint[]) {
  if (points.length) emit("points-picked", points);
}

// ======== 点位引用 ========

function readTagOf(r: BindRule): string {
  return r.binding?.read?.tag ?? "";
}

function writeTagOf(r: BindRule): string {
  return r.binding?.write?.tag ?? "";
}

function setRef(r: BindRule, which: "read" | "write", v: string) {
  const tag = (v ?? "").trim();
  if (!r.binding) r.binding = {};
  if (tag) r.binding[which] = { tag };
  else delete r.binding[which];
  if (!r.binding.read && !r.binding.write) delete r.binding;
  changed();
}

// ======== 样式映射 ========

interface StyleRow {
  prop: string;
  conds: BindCondition[];
}

/**
 * 属性名的"当前值"记在 conds 数组上：对象键被改名后旧键已不存在，
 * 而数组引用从头到尾没变，所以拿它当身份比记住旧键名可靠。
 */
const propKeys = new WeakMap<BindCondition[], string>();

function styleEntries(r: BindRule): StyleRow[] {
  return Object.entries(r.styleMapping ?? {}).map(([prop, raw]) => {
    const conds = (Array.isArray(raw) ? raw : [raw ?? {}]) as BindCondition[];
    if (!propKeys.has(conds)) propKeys.set(conds, prop);
    return { prop, conds };
  });
}

function addStyle(r: BindRule) {
  const used = new Set(Object.keys(r.styleMapping ?? {}));
  const prop = STYLE_PROPS.find(p => !used.has(p)) ?? "fill";
  const conds: BindCondition[] = [{ when: "default", set: "" }];
  propKeys.set(conds, prop);
  r.styleMapping = { ...(r.styleMapping ?? {}), [prop]: conds };
  changed();
}

function renameStyleTo(r: BindRule, row: StyleRow, next: string) {
  const key = (next ?? "").trim();
  const prev = propKeys.get(row.conds) ?? row.prop;
  if (!r.styleMapping || prev === key) return;
  const keep = r.styleMapping[prev];
  delete r.styleMapping[prev];
  if (key) {
    propKeys.set(row.conds, key);
    r.styleMapping[key] = keep ?? row.conds;
  }
  changed();
}

function removeStyle(r: BindRule, prop: string) {
  if (!r.styleMapping) return;
  delete r.styleMapping[prop];
  if (!Object.keys(r.styleMapping).length) delete r.styleMapping;
  changed();
}

function addCond(r: BindRule, prop: string) {
  const conds = r.styleMapping?.[prop];
  if (!conds) return;
  (Array.isArray(conds) ? conds : [conds]).push({ when: "", set: "" });
  changed();
}

function delCond(r: BindRule, prop: string, i: number) {
  const conds = r.styleMapping?.[prop];
  if (!Array.isArray(conds)) return;
  conds.splice(i, 1);
  if (!conds.length) removeStyle(r, prop);
  else changed();
}

/** 只报第一条语法错：一行一屏，多条一起刷会把输入框挤没 */
function condText(v: unknown): string {
  return v === null || v === undefined ? "" : String(v);
}

/**
 * when / set 在规范里允许字符串、数字、布尔，el-input 只吃 string，
 * 所以读取时统一转字符串、写入时只存字符串（除 default 外的字面量后端都按字符串重解）。
 */
function setCond(c: BindCondition, key: "when" | "set", v: string) {
  const s = (v ?? "").trim();
  if (s === "") delete c[key];
  else c[key] = s;
  changed();
}

function condError(conds: BindCondition[]): string {
  for (const c of conds) {
    const raw = String(c.when ?? "").trim();
    if (!raw) continue; // 空条件由后端按"缺 when"提示，编辑期别抢着报错
    const msg = validateWhen(raw);
    if (msg) return msg;
  }
  return "";
}

function whenError(expr: string): string {
  return validateWhen(expr) ?? "";
}

function fmtError(format: string): string {
  return validateFormat(format) ?? "";
}

// ======== 文本 / 显隐 ========

function addText(r: BindRule) {
  r.textMapping = { tag: readTagOf(r), format: "{value}" };
  changed();
}

function setText(r: BindRule, key: "tag" | "format" | "target", v: string) {
  if (!r.textMapping) return;
  const val = (v ?? "").trim();
  if (val) r.textMapping[key] = val;
  else delete r.textMapping[key];
  changed();
}

function addSrc(r: BindRule) {
  r.srcMapping = { tag: readTagOf(r), target: "image" };
  changed();
}

function setSrc(r: BindRule, key: "tag" | "target", v: string) {
  if (!r.srcMapping) return;
  const val = (v ?? "").trim();
  if (val) r.srcMapping[key] = val;
  else delete r.srcMapping[key];
  changed();
}

function addVis(r: BindRule) {
  r.visibility = { tag: readTagOf(r), showWhen: "value == 1", hiddenDisplay: "hidden" };
  changed();
}

function setVis(r: BindRule, key: "tag" | "showWhen" | "hiddenDisplay", v: string) {
  if (!r.visibility) return;
  const val = (v ?? "").trim();
  if (val) (r.visibility as Record<string, unknown>)[key] = val;
  else delete (r.visibility as Record<string, unknown>)[key];
  changed();
}

// ======== 事件动作 ========

/** 每个动作必填的字段集合，决定面板显示哪几个输入框 */
const REQUIRED: Record<string, string[]> = {
  writeTag: ["tag", "value"],
  confirmWrite: ["tag", "value", "message"],
  openScreen: ["screen"],
  popupPanel: ["panel"],
  closePanel: []
};

function needs(r: BindRule, name: string, field: string): boolean {
  return REQUIRED[eventOf(r, name).type ?? ""]?.includes(field) ?? false;
}

function eventOf(r: BindRule, name: string): BindAction {
  return r.events?.[name] ?? { type: "" };
}

function payloadOf(r: BindRule, name: string): BindActionPayload {
  return eventOf(r, name).payload ?? {};
}

function setEventType(r: BindRule, name: string, type: string) {
  if (!r.events) r.events = {};
  const kind = (type ?? "").trim();
  if (!kind) {
    delete r.events[name];
    if (!Object.keys(r.events).length) delete r.events;
    changed();
    return;
  }
  const payload: BindActionPayload = {};
  if (kind === "writeTag" || kind === "confirmWrite") {
    payload.tag = writeTagOf(r) || readTagOf(r);
    // 下发值给 1 作起点：现场最常见的动作就是“置 1”，留空反而每颗按钮都要重填
    payload.value = 1;
  }
  if (kind === "confirmWrite") payload.message = "";
  r.events[name] = { type: kind, payload };
  changed();
}

function setPayload(r: BindRule, name: string, key: keyof BindActionPayload, v: unknown) {
  const act = r.events?.[name];
  if (!act) return;
  if (!act.payload) act.payload = {};
  const val = typeof v === "string" ? v.trim() : v;
  if (val === "" || val === undefined || val === null) delete act.payload[key];
  else (act.payload as Record<string, unknown>)[key] = val;
  changed();
}

/** payload.value 是 unknown：面板只暴露标量，数字/布尔自动转，其余当字符串 */
function parseScalar(text: string): unknown {
  const s = (text ?? "").trim();
  if (s === "") return undefined;
  if (s === "true") return true;
  if (s === "false") return false;
  // 只对纯数字字面量转 number：否则 "08" 会变成 8，把台账号这类"看起来像数字的字符串"写坏
  if (/^-?\d+(\.\d+)?$/.test(s)) {
    const n = Number(s);
    if (Number.isFinite(n)) return n;
  }
  return s;
}

function scalarText(v: unknown): string {
  if (v === null || v === undefined) return "";
  return String(v);
}
</script>

<style lang="scss" scoped>
.rule-panel {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;

  .rule-head {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    align-items: center;
    padding: 8px 10px;
    border-bottom: 1px solid var(--el-border-color-lighter);

    .rule-title {
      font-size: 14px;
      font-weight: 600;
      color: var(--el-text-color-primary);
    }
  }

  .rule-tip {
    margin: 8px 10px 0;
  }

  .rule-body {
    flex: 1;
    min-height: 0;
    padding: 0 10px 12px;
    overflow: auto;
  }

  .rule-item-title {
    display: flex;
    flex: 1;
    gap: 8px;
    align-items: center;
    min-width: 0;

    .mono {
      font-family: var(--el-font-family-mono, monospace);
      font-size: 13px;
      color: var(--el-color-primary);
    }

    .rule-summary {
      flex: 1;
      min-width: 0;
      overflow: hidden;
      font-size: 12px;
      color: var(--el-text-color-secondary);
      text-overflow: ellipsis;
      white-space: nowrap;
    }
  }

  .rule-fields {
    :deep(.el-form-item) {
      margin-bottom: 10px;
    }

    :deep(.el-form-item__label) {
      padding-bottom: 2px;
      font-size: 12px;
      line-height: 20px;
      color: var(--el-text-color-secondary);
    }
  }

  .section {
    padding: 6px 8px;
    margin-bottom: 8px;
    background: var(--el-fill-color-lighter);
    border-radius: 4px;

    .section-head {
      display: flex;
      align-items: center;
      justify-content: space-between;
      margin-bottom: 4px;
      font-size: 12px;
      font-weight: 600;
      color: var(--el-text-color-regular);
    }
  }

  .prop-block {
    padding: 4px 0;
    border-top: 1px dashed var(--el-border-color-lighter);

    .prop-line {
      display: flex;
      gap: 6px;
      align-items: center;
      margin-bottom: 4px;
    }

    .prop-name {
      flex: 1;
    }
  }

  .cond-line {
    display: flex;
    gap: 4px;
    align-items: center;
    margin-bottom: 4px;

    .cond-when {
      flex: 1.4;
    }

    .cond-set {
      flex: 1;
    }
  }

  .event-block {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    align-items: center;
    margin-bottom: 6px;

    .event-name {
      width: 130px;
    }

    .event-field {
      flex: 1;
      min-width: 110px;
    }
  }

  .cond-error {
    font-size: 12px;
    line-height: 18px;
    color: var(--el-color-danger);
  }

  .section-hint {
    font-size: 12px;
    line-height: 18px;
    color: var(--el-text-color-secondary);
  }

  .tag-row {
    display: flex;
    gap: 6px;
    align-items: center;
    width: 100%;

    .tag-select {
      flex: 1;
      min-width: 0;
    }
  }

  .tag-pick {
    flex: none;
  }

  .w-full {
    width: 100%;
  }
}
</style>

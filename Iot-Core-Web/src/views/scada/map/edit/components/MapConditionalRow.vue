<!--
  日期 2026-12-20
  作者：范范zwf
  作用：【编辑地图】单条条件规则行：算子 + 对比值 + 结果值（结果支持几何类型）。
-->
<template>
  <div class="cond-row">
    <!-- 算子：与 2D 同一算子集 -->
    <el-select :model-value="rule.op" size="small" class="c-op" @change="onOpChange">
      <el-option v-for="op in OPS" :key="op" :label="t(`scada.condOp.${op}`)" :value="op" />
    </el-select>

    <!-- 对比值：控件随算子变化 -->
    <div class="c-val">
      <template v-if="opNeedsRange(rule.op)">
        <el-input
          :model-value="rangeValue(0)"
          size="small"
          class="c-range"
          :placeholder="t('scada.edMin')"
          @update:model-value="value => onRange(0, value)"
          @change="emit('commit')"
        />
        <span class="c-tilde">~</span>
        <el-input
          :model-value="rangeValue(1)"
          size="small"
          class="c-range"
          :placeholder="t('scada.edMax')"
          @update:model-value="value => onRange(1, value)"
          @change="emit('commit')"
        />
      </template>
      <el-input
        v-else-if="opNeedsList(rule.op)"
        :model-value="listText"
        size="small"
        :placeholder="t('scada.edListHint')"
        @update:model-value="onListInput"
        @change="onListCommit()"
      />
      <el-input
        v-else-if="opNeedsVal(rule.op)"
        :model-value="scalarText"
        size="small"
        :placeholder="t('scada.edVal')"
        @update:model-value="onScalarInput"
        @change="onScalarCommit()"
      />
      <span v-else class="c-na">—</span>
    </div>

    <!-- 结果值：按 targetType 换控件（几何类型给 JSON/坐标文本输入） -->
    <div class="c-result">
      <MapValueEditor
        :model-value="rule.result"
        :target-type="targetType"
        :overlay-type="overlayType"
        :prop="prop"
        :placeholder="t('scada.edResult')"
        @update:model-value="value => patch({ result: value })"
        @commit="emit('commit')"
      />
    </div>

    <!-- 行操作 -->
    <div class="c-actions">
      <el-button
        link
        size="small"
        :icon="Top"
        :disabled="index === 0"
        :title="t('scada.edMoveUp')"
        @click="emit('move', -1)"
      />
      <el-button
        link
        size="small"
        :icon="Bottom"
        :disabled="index >= total - 1"
        :title="t('scada.edMoveDown')"
        @click="emit('move', 1)"
      />
      <el-button link size="small" type="danger" :icon="Delete" :title="t('scada.edDelete')" @click="emit('remove')" />
    </div>
  </div>
</template>

<script setup lang="ts">
/**
 * 一条条件规则（地图版）：与 2D 的 ConditionalRow 同算子集、同草稿机制，
 * 差别是不再有「图片地址属性」特例（地图的图标/图片地址走 string 属性 + 媒体库地址），
 * 结果值统一交给 MapValueEditor（它认识 lnglat/point/array/bounds）。
 */
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { Bottom, Delete, Top } from "@element-plus/icons-vue";
import type { ConditionOp, PointDataType } from "../../../types/view-config";
import { opNeedsList, opNeedsRange, opNeedsVal } from "../../../utils/validator";
import type { MapConditionRule, MapOverlayType, MapTargetType } from "../../types";
import MapValueEditor from "./MapValueEditor.vue";

const props = defineProps<{
  rule: MapConditionRule;
  targetType: MapTargetType;
  overlayType: MapOverlayType;
  prop: string;
  /** 绑定点位的数据类型，决定对比值怎么存 */
  pointType?: PointDataType;
  index: number;
  total: number;
}>();

const emit = defineEmits<{
  "update:rule": [rule: MapConditionRule];
  commit: [];
  remove: [];
  move: [dir: -1 | 1];
}>();

const { t } = useI18n();

const OPS: ConditionOp[] = [
  "eq",
  "ne",
  "gt",
  "gte",
  "lt",
  "lte",
  "between",
  "in",
  "nin",
  "isNull",
  "notNull",
  "regex",
  "always"
];

/** 区间上下界：原样保留用户输入，类型转换交给保存校验 */
const range = computed<[string, string]>(() => {
  const val = props.rule.val;
  if (Array.isArray(val) && val.length >= 2) return [String(val[0] ?? ""), String(val[1] ?? "")];
  return ["", ""];
});

const rangeValue = (index: 0 | 1): string => range.value[index];

/** 键入期草稿：避免小数/负号/逗号在输入过程中被吃掉 */
const scalarDraft = ref<string | null>(null);
const listDraft = ref<string | null>(null);

const listText = computed(() => {
  if (listDraft.value !== null) return listDraft.value;
  const val = props.rule.val;
  return Array.isArray(val) ? val.join(",") : String(val ?? "");
});

const scalarText = computed(() => {
  if (scalarDraft.value !== null) return scalarDraft.value;
  const val = props.rule.val;
  return val === undefined || val === null || Array.isArray(val) ? "" : String(val);
});

watch(
  () => [props.prop, props.rule.op, props.pointType],
  () => {
    scalarDraft.value = null;
    listDraft.value = null;
  }
);

function patch(next: Partial<MapConditionRule>): void {
  emit("update:rule", { ...props.rule, ...next });
}

/** 换算子：清空旧对比值，换成新算子对应的空结构 */
function onOpChange(op: ConditionOp): void {
  let val: MapConditionRule["val"];
  if (opNeedsRange(op)) val = ["", ""];
  else if (opNeedsList(op)) val = [];
  else if (opNeedsVal(op)) val = "";
  patch({ op, val });
  emit("commit");
}

/** 布尔字面量：大小写不敏感 */
const TRUE_LITERALS = new Set(["true", "1", "yes", "on"]);
const FALSE_LITERALS = new Set(["false", "0", "no", "off"]);

/** 文本 → number/boolean/string（按点位数据类型） */
function castScalar(raw: string): number | string | boolean {
  const text = raw.trim();
  if (!text) return "";
  if (props.pointType === "bool") {
    const lower = text.toLowerCase();
    if (TRUE_LITERALS.has(lower)) return true;
    if (FALSE_LITERALS.has(lower)) return false;
    return raw;
  }
  if (props.pointType === "int" || props.pointType === "float") {
    const num = Number(text);
    return Number.isFinite(num) ? num : text;
  }
  if (props.pointType === "string") return raw;
  const num = Number(text);
  return Number.isFinite(num) ? num : raw;
}

function onScalarInput(value: string | number): void {
  scalarDraft.value = String(value ?? "");
}

function onScalarCommit(): void {
  if (scalarDraft.value !== null) {
    patch({ val: castScalar(scalarDraft.value) });
    scalarDraft.value = null;
  }
  emit("commit");
}

function onRange(index: 0 | 1, value: string | number): void {
  const next: [string, string] = [range.value[0], range.value[1]];
  next[index] = String(value ?? "");
  patch({ val: next });
}

function onListInput(value: string | number): void {
  listDraft.value = String(value ?? "");
}

function onListCommit(): void {
  if (listDraft.value !== null) {
    const parts = listDraft.value
      .split(/[,，]/)
      .map(item => item.trim())
      .filter(Boolean);
    patch({ val: parts.map(item => castScalar(item)) });
    listDraft.value = null;
  }
  emit("commit");
}
</script>

<style scoped lang="scss">
/* 单行放「算子 值 结果」，操作按钮单独一行靠右（与 2D 的 ConditionalRow 同布局） */
.cond-row {
  display: grid;
  grid-template-columns: 84px minmax(32px, 1fr) 104px;
  gap: 2px 3px;
  align-items: center;
  padding: 4px 0;
}

.c-op {
  width: 100%;
}

.c-val {
  display: flex;
  gap: 2px;
  align-items: center;
  min-width: 0;
}

.c-range {
  flex: 1 1 0;
  width: auto;
  min-width: 0;
}

.c-tilde {
  color: var(--el-text-color-secondary);
}

.c-na {
  color: var(--el-text-color-placeholder);
}

.c-result {
  min-width: 0;
}

.c-actions {
  display: flex;
  grid-column: 1 / -1;
  gap: 0;
  justify-content: flex-end;

  :deep(.el-button) {
    padding: 0 2px;
  }

  :deep(.el-button + .el-button) {
    margin-left: 0;
  }
}
</style>

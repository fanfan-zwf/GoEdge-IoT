<!--
  日期 2026-11-29
  作者：范范zwf
  作用：【编辑组态】单条条件规则编辑行：算子 + 对比值 + 结果值
-->
<template>
  <!-- 一条条件规则：算子下拉 + 对比值 + 箭头 + 结果值 + 行操作 -->
  <div class="cond-row">
    <!-- 左侧：比较算子（等于/不等于/大于/between/in/regex 等），文案跟随当前语言 -->
    <el-select :model-value="rule.op" size="small" class="c-op" @change="onOpChange">
      <el-option v-for="op in OPS" :key="op" :label="t(`scada.condOp.${op}`)" :value="op" />
    </el-select>

    <!-- 中间：对比值输入区，控件随算子变化 -->
    <div class="c-val">
      <!-- 区间算子（between）：上下界两个输入框 -->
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
      <!-- 列表算子（in/nin）：逗号分隔的多个值 -->
      <el-input
        v-else-if="opNeedsList(rule.op)"
        :model-value="listText"
        size="small"
        :placeholder="t('scada.edListHint')"
        @update:model-value="onListInput"
        @change="onListCommit()"
      />
      <!-- 普通比较：单个对比值 -->
      <el-input
        v-else-if="opNeedsVal(rule.op)"
        :model-value="scalarText"
        size="small"
        :placeholder="t('scada.edVal')"
        @update:model-value="onScalarInput"
        @change="onScalarCommit()"
      />
      <!-- 无需对比值的算子（isNull/always 等）显示破折号 -->
      <span v-else class="c-na">—</span>
    </div>

    <!-- 右侧：条件成立时写入的属性值 -->
    <div class="c-result">
      <!-- 图片地址属性用缩略图选图器 -->
      <ImageValueEditor
        v-if="isImage"
        :model-value="rule.result"
        @update:model-value="value => patch({ result: value })"
        @commit="emit('commit')"
      />
      <!-- 其余类型按 targetType 用对应控件 -->
      <ValueEditor
        v-else
        :model-value="rule.result"
        :target-type="targetType"
        :prop="prop"
        :placeholder="t('scada.edResult')"
        @update:model-value="value => patch({ result: value })"
        @commit="emit('commit')"
      />
    </div>

    <!-- 行操作：上移 / 下移 / 删除这条规则 -->
    <div class="c-actions">
      <el-button link size="small" :icon="Top" :disabled="index === 0" :title="t('scada.edMoveUp')" @click="emit('move', -1)" />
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
 * 一条条件规则：算子 + 对比值 + 结果值。
 *
 * 对比值的类型由点位数据类型决定（运行时按 dataType 归一后比较）：
 * 数字点位存 number（"12" 与 12 视为同值）、布尔点位存 boolean（兼容 "true"/"false"）、
 * 文本点位存 string（允许任意字符值）。没有选点位时按"像数字就转数字"兜底。
 */
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { Bottom, Delete, Top } from "@element-plus/icons-vue";
import type { BindingValue, ConditionOp, ConditionRule, PointDataType, PropValueType } from "../../types/view-config";
import { opNeedsList, opNeedsRange, opNeedsVal } from "../../utils/validator";
import { isImageHrefProp } from "../../utils/prop-meta";
import ValueEditor from "./ValueEditor.vue";
import ImageValueEditor from "./ImageValueEditor.vue";

const props = defineProps<{
  rule: ConditionRule;
  targetType: PropValueType;
  prop: string;
  /** 绑定点位的数据类型，决定对比值怎么存 */
  pointType?: PointDataType;
  index: number;
  total: number;
}>();

const emit = defineEmits<{
  "update:rule": [rule: ConditionRule];
  commit: [];
  remove: [];
  move: [dir: -1 | 1];
}>();

const { t } = useI18n();

/** 图片地址的结果用缩略图 + 选图弹窗，不能给通用文本框 */
const isImage = computed(() => isImageHrefProp(props.prop));

const OPS: ConditionOp[] = ["eq", "ne", "gt", "gte", "lt", "lte", "between", "in", "nin", "isNull", "notNull", "regex", "always"];

/**
 * 区间上下界：原样保留用户输入（含空值），编辑期不强制转数字，
 * 能不能比较交给保存校验提示（区间仍要求上下界为数字）
 */
const range = computed<[string, string]>(() => {
  const val = props.rule.val;
  if (Array.isArray(val) && val.length >= 2) return [String(val[0] ?? ""), String(val[1] ?? "")];
  return ["", ""];
});

/** 读第 0/1 个区间值（空值保持空串） */
const rangeValue = (index: 0 | 1): string => range.value[index];

/** 编辑草稿：键入期间存原始文本，失焦时才做类型推断 */
const scalarDraft = ref<string | null>(null);
const listDraft = ref<string | null>(null);

/** 列表文本的显示值：编辑期优先用草稿，否則用已存入的数组 */
const listText = computed(() => {
  if (listDraft.value !== null) return listDraft.value;
  const val = props.rule.val;
  return Array.isArray(val) ? val.join(",") : String(val ?? "");
});

/** 单值文本的显示值：编辑期优先用草稿，否則用已存入的值 */
const scalarText = computed(() => {
  if (scalarDraft.value !== null) return scalarDraft.value;
  const val = props.rule.val;
  return val === undefined || val === null || Array.isArray(val) ? "" : String(val);
});

// 换了算子或绑定点位类型时丢掉草稿，避免旧文本盖住新规则
watch(
  () => [props.prop, props.rule.op, props.pointType],
  () => {
    scalarDraft.value = null;
    listDraft.value = null;
  }
);

/** 修改规则：基于当前规则浅合并后向上抛出 */
function patch(next: Partial<ConditionRule>): void {
  emit("update:rule", { ...props.rule, ...next });
}

/** 切换算子：清空旧对比值，换成新算子对应的空结构 */
function onOpChange(op: ConditionOp): void {
  // 换算子时把不合适的对比值清掉，避免"切到区间还留着旧标量"；
  // 区间/标量都从空开始，不预设 0
  let val: ConditionRule["val"];
  if (opNeedsRange(op)) val = ["", ""];
  else if (opNeedsList(op)) val = [];
  else if (opNeedsVal(op)) val = "";
  patch({ op, val });
  emit("commit");
}

/** 布尔字面量：大小写不敏感，避免用户输 "True" 被当成 false */
const TRUE_LITERALS = new Set(["true", "1", "yes", "on"]);
const FALSE_LITERALS = new Set(["false", "0", "no", "off"]);

/** 把用户输入的文本按点位数据类型转成 number/boolean/string */
function castScalar(raw: string): number | string | boolean {
  const text = raw.trim();
  if (!text) return "";
  if (props.pointType === "bool") {
    const lower = text.toLowerCase();
    if (TRUE_LITERALS.has(lower)) return true;
    if (FALSE_LITERALS.has(lower)) return false;
    // 认不出的写法原样保留，不静默变成 false——用户能看到自己输的是什么
    return raw;
  }
  if (props.pointType === "int" || props.pointType === "float") {
    const num = Number(text);
    return Number.isFinite(num) ? num : text;
  }
  if (props.pointType === "string") return raw;
  // 没选点位：能转数字就转，转不了保留字符串
  const num = Number(text);
  return Number.isFinite(num) ? num : raw;
}

/** 单值键入：仅记草稿，不发出去（保证小数/负号能正常输入） */
function onScalarInput(value: string | number): void {
  scalarDraft.value = String(value ?? "");
}

/** 失焦/回车时才落地：此时才把文本按点位类型转成 number/boolean/string */
function onScalarCommit(): void {
  if (scalarDraft.value !== null) {
    patch({ val: castScalar(scalarDraft.value) });
    scalarDraft.value = null;
  }
  emit("commit");
}

/** 区间某一边变更：原样写入字符串，不强制转数字 */
function onRange(index: 0 | 1, value: string | number): void {
  // 不把空值折成 0：留空就是留空，用户才能看出"这头没填"
  const next: [string, string] = [range.value[0], range.value[1]];
  next[index] = String(value ?? "");
  patch({ val: next });
}

/** 列表键入：仅记草稿，避免逗号在输入过程中被立即拆开 */
function onListInput(value: string | number): void {
  listDraft.value = String(value ?? "");
}

/** 失焦/回车时才拆分成数组，避免输入过程中逗号被立即吃掉 */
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
/* 单行放「算子 值 结果」，操作按钮单独一行靠右：面板最窄 280px 时
   「值」输入框也不会被压没，最小保留 32px */
.cond-row {
  display: grid;
  grid-template-columns: 88px minmax(32px, 1fr) 100px;
  gap: 2px 3px;
  align-items: center;
  padding: 4px 0;
}

/* 算子下拉 */
.c-op {
  width: 100%;
}

/* 对比值输入区 */
.c-val {
  display: flex;
  gap: 2px;
  align-items: center;
  min-width: 0;
}

/* 区间输入框：两边均分 */
.c-range {
  flex: 1 1 0;
  width: auto;
  min-width: 0;
}

/* 区间分隔符 */
.c-tilde {
  color: var(--el-text-color-secondary);
}

/* 无对比值时的破折号 */
.c-na {
  color: var(--el-text-color-placeholder);
}

/* 结果值区 */
.c-result {
  min-width: 0;
}

/* 行操作按钮：跨满整行、靠右 */
.c-actions {
  display: flex;
  grid-column: 1 / -1;
  gap: 0;
  justify-content: flex-end;

  /* Element Plus 给相邻按钮默认加 12px 间距，这里收紧成图标按钮 */
  :deep(.el-button) {
    padding: 0 2px;
  }

  :deep(.el-button + .el-button) {
    margin-left: 0;
  }
}
</style>

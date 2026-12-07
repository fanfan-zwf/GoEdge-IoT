<template>
  <div class="prop-row">
    <span class="prop-label" :title="defaultHint">{{ label || t(spec.labelKey) }}</span>
    <div class="prop-ctl">
      <!-- 颜色：面板色块 + 文本框，none / 命名色这类非 hex 值必须能直接写 -->
      <template v-if="spec.type === 'Color'">
        <el-color-picker
          :model-value="picker"
          :disabled="disabled"
          show-alpha
          @change="onPick"
        />
        <el-input
          class="color-text"
          size="small"
          :model-value="text"
          :disabled="disabled"
          @change="onColorText"
        />
        <el-button link size="small" :disabled="disabled" class="none-btn" @click="toggleNone">
          {{ isNone ? t("scada.propColorOn") : t("scada.propColorNone") }}
        </el-button>
      </template>

      <template v-else-if="spec.type === 'InputNumber'">
        <el-input-number
          :model-value="numberValue"
          size="small"
          :min="spec.min"
          :max="spec.max"
          :step="1"
          :precision="precision"
          controls-position="right"
          :disabled="disabled"
          @change="onNumber"
        />
        <span v-if="spec.unit" class="prop-unit">{{ spec.unit }}</span>
      </template>

      <el-switch
        v-else-if="spec.type === 'Switch'"
        :model-value="value === true"
        :disabled="disabled"
        @change="v => emit('update', v)"
      />

      <el-select
        v-else-if="spec.type === 'Select'"
        :model-value="String(value ?? '')"
        size="small"
        filterable
        :disabled="disabled"
        @change="v => emit('update', v)"
      >
        <el-option
          v-for="o in spec.options ?? []"
          :key="o.value"
          :label="o.labelKey ? t(o.labelKey) : o.label ?? o.value"
          :value="o.value"
        />
      </el-select>

      <el-input
        v-else-if="spec.type === 'JsonEdit'"
        v-model="jsonText"
        type="textarea"
        :rows="3"
        size="small"
        spellcheck="false"
        :disabled="disabled"
        @change="onJson"
      />

      <el-input
        v-else
        :model-value="String(value ?? '')"
        size="small"
        :disabled="disabled"
        @change="v => emit('update', v)"
      />
    </div>

    <div class="prop-ops">
      <el-button
        link
        size="small"
        :icon="RefreshLeft"
        :disabled="disabled"
        :title="t('scada.propResetOne')"
        @click="emit('reset')"
      />
      <el-button
        link
        size="small"
        :icon="CopyDocument"
        :disabled="disabled || !hasSame"
        :title="t('scada.propApplyAttr')"
        @click="emit('apply')"
      />
      <el-button
        link
        size="small"
        :icon="Star"
        :disabled="disabled"
        :title="t('scada.propSetDefault')"
        @click="emit('set-default')"
      />
    </div>
    <div v-if="spec.hintKey" class="prop-hint">{{ t(spec.hintKey) }}</div>
  </div>
</template>

<script setup lang="ts">
/**
 * 属性面板里的一行：按 prop-schema 的控件类型渲染，值本身不做缓存，
 * 改完把新值交给父组件（父组件统一 normalize 后写回 item.props）。
 *
 * 三个操作按钮：恢复默认 / 应用到同类 / 设为画面默认。
 * 颜色项允许 none（直线/文本都要"无边框/无填充"），因此不能只用 ColorPicker。
 */
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { ElMessage } from "element-plus";
import { CopyDocument, RefreshLeft, Star } from "@element-plus/icons-vue";
import type { PropSpec } from "./prop-schema";

defineOptions({ name: "ScadaPropField" });

const props = defineProps<{
  spec: PropSpec;
  /** 覆盖默认标签（文本图元的 fill/stroke 要说“文字颜色/文字描边”） */
  label?: string;
  value: unknown;
  defaultValue: unknown;
  disabled?: boolean;
  hasSame?: boolean;
}>();

const emit = defineEmits<{
  (e: "update", v: unknown): void;
  (e: "reset"): void;
  (e: "apply"): void;
  (e: "set-default"): void;
}>();

const { t } = useI18n();

const text = computed(() => String(props.value ?? ""));
const isNone = computed(() => text.value.trim() === "none");
const picker = computed(() => (/^#([0-9a-fA-F]{3,8})$/.test(text.value.trim()) ? text.value.trim() : ""));

const defaultHint = computed(() => {
  const v = props.defaultValue;
  const shown = v !== null && typeof v === "object" ? JSON.stringify(v) : String(v ?? "");
  return t("scada.propDefaultHint", { v: shown });
});

const numberValue = computed(() => {
  const n = Number(props.value);
  return Number.isFinite(n) ? n : 0;
});

const precision = computed(() => (props.spec.key === "fontSize" || props.spec.key === "opacity" ? 0 : 2));

function onPick(v: string | null): void {
  emit("update", v || "none");
}

function onColorText(v: string): void {
  emit("update", v.trim() || "none");
}

function toggleNone(): void {
  const fallback = String(props.defaultValue ?? "#303133");
  emit("update", isNone.value ? (fallback === "none" ? "#303133" : fallback) : "none");
}

function onNumber(v: number | undefined): void {
  if (v !== undefined) emit("update", v);
}

// JsonEdit 的草稿只在本地；change 时才解析，避免用户打到一半就被判非法
const jsonText = ref("");
watch(
  () => props.value,
  v => {
    jsonText.value = JSON.stringify(v ?? null, null, 2);
  },
  { immediate: true }
);

function onJson(v: string): void {
  try {
    emit("update", JSON.parse(v));
  } catch {
    ElMessage.error(t("scada.propJsonInvalid"));
    jsonText.value = JSON.stringify(props.value ?? null, null, 2);
  }
}
</script>

<style scoped lang="scss">
.prop-row {
  display: grid;
  grid-template-columns: 76px 1fr auto;
  gap: 6px;
  align-items: center;
  padding: 3px 0;

  .prop-label {
    overflow: hidden;
    font-size: 12px;
    color: var(--el-text-color-regular);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .prop-ctl {
    display: flex;
    gap: 4px;
    align-items: center;
    min-width: 0;

    :deep(.el-input-number),
    :deep(.el-select) {
      width: 100%;
    }

    .color-text {
      flex: 1;
      min-width: 0;
    }

    .none-btn {
      flex: none;
      font-size: 12px;
    }

    .prop-unit {
      flex: none;
      font-size: 12px;
      color: var(--el-text-color-secondary);
    }
  }

  /* 口径提示单独占一整行，不挤占右侧三个小按钮 */
  .prop-hint {
    grid-column: 1 / -1;
    margin-top: -2px;
    font-size: 11px;
    line-height: 15px;
    color: var(--el-text-color-secondary);
  }

  .prop-ops {
    display: flex;
    flex: none;
    gap: 0;

    .el-button {
      margin-left: 2px;
      color: var(--el-text-color-secondary);
    }
  }
}
</style>
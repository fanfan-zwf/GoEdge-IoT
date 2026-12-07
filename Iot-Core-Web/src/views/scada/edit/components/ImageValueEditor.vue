<!--
  日期 2026-11-29
  作者：范范zwf
  作用：【编辑组态】图片类属性值编辑器：缩略图预览 + 更换图片
-->
<template>
  <!-- 紧凑图片地址按钮：有图显示缩略图，无图显示图片图标 + 提示文字 -->
  <el-button class="image-value" size="small" :title="t('scada.edImageHint')" @click="open = true">
    <img v-if="preview" :src="preview" alt="" class="iv-thumb" />
    <el-icon v-else class="iv-icon"><Picture /></el-icon>
    <span class="iv-label">{{ preview ? t("scada.edImageChange") : t("scada.edImagePick") }}</span>
  </el-button>

  <!-- 选图弹窗：内嵌完整 ImagePicker（手动填地址 + 从媒体库选） -->
  <el-dialog v-model="open" :title="t('scada.edImagePick')" width="460px" append-to-body>
    <ImagePicker :model-value="text" @update:model-value="onInput" @commit="emit('commit')" />
    <template #footer>
      <el-button size="small" @click="open = false">{{ t("scada.edDone") }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
/**
 * 图片地址值的紧凑编辑器：按钮显示缩略图，点开弹窗复用 ImagePicker。
 *
 * 绑定规则里的「图片地址」结果、兜底值、无效值都用它——箭头右边必须是最终
 * href（http(s) / data:image / 站内路径），不能让用户对着通用文本框猜。
 */
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { Picture } from "@element-plus/icons-vue";
import type { BindingValue } from "../../types/view-config";
import { IMAGE_PLACEHOLDER } from "../factory";
import { loadMediaUrl, mediaKeyOf } from "../../utils/media-url";
import ImagePicker from "./ImagePicker.vue";

const props = defineProps<{ modelValue?: BindingValue }>();

const emit = defineEmits<{
  "update:modelValue": [value: string];
  commit: [];
}>();

const { t } = useI18n();
/** 选图弹窗开关 */
const open = ref(false);

/** 当前绑定值的字符串形式 */
const text = computed(() =>
  props.modelValue === undefined || props.modelValue === null ? "" : String(props.modelValue)
);

/** 缩略图可用的 URL（空串表示无图/占位地址） */
const preview = ref("");
/** 预览解析序号：防止旧请求晚到覆盖新图 */
let previewSeq = 0;

/** 地址变化时重新解析缩略图：媒体库 key 走 blob，外链 / data: 直接用 */
watch(
  text,
  async raw => {
    const seq = ++previewSeq;
    const value = raw.trim();
    if (!value || value === IMAGE_PLACEHOLDER) {
      preview.value = "";
      return;
    }
    const key = mediaKeyOf(value);
    if (!key) {
      // 只有浏览器能原生取的地址才直接给 <img>；/download 需要令牌，原生取只会 401
      preview.value = /^(https?:|data:|blob:)/i.test(value) ? value : "";
      return;
    }
    // 缩略图也走全局 axios 拉 blob：`<img>` 带不了请求头，原生取 /download 只会 401
    try {
      const url = await loadMediaUrl(key);
      if (seq === previewSeq) preview.value = url;
    } catch {
      if (seq === previewSeq) preview.value = "";
    }
  },
  { immediate: true }
);

/** 图片地址变更：向上抛出，父组件写入绑定值 */
function onInput(value: string): void {
  emit("update:modelValue", String(value ?? ""));
}
</script>

<style scoped lang="scss">
/* 图片按钮：横向缩略图 + 文字，占满宽度 */
.image-value {
  display: inline-flex;
  gap: 4px;
  align-items: center;
  width: 100%;
  min-width: 0;
  overflow: hidden;
}

/* 小缩略图 */
.iv-thumb {
  flex: none;
  width: 18px;
  height: 18px;
  object-fit: contain;
  background: var(--el-fill-color-lighter);
  border-radius: 2px;
}

/* 无图时的图标 */
.iv-icon {
  flex: none;
}

/* 按钮文字超长省略 */
.iv-label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>

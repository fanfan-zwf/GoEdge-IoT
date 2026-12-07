<!--
  日期 2026-11-29
  作者：范范zwf
  作用：【编辑组态】图片地址选择器：地址输入 + 媒体库选图
-->
<template>
  <!-- 图片选择器：左侧预览图 + 右侧地址输入与操作按钮 -->
  <div class="image-picker">
    <div class="ip-body">
      <!-- 左侧预览区：有图显示缩略图，无图显示「暂无图片」 -->
      <div class="ip-preview">
        <img v-if="previewUrl" :src="previewUrl" alt="" />
        <span v-else class="ip-empty">{{ t("scada.edImageEmpty") }}</span>
      </div>
      <div class="ip-tools">
        <!-- 图片地址输入框：支持手填 http(s)/data:/站内路径，失焦时提交 -->
        <el-input
          :model-value="modelValue"
          size="small"
          :placeholder="t('scada.edImageHint')"
          @update:model-value="value => emit('update:modelValue', String(value ?? ''))"
          @change="emit('commit')"
        />
        <div class="ip-actions">
          <!-- 从媒体库选图（无权限时提示） -->
          <el-button size="small" :icon="Picture" @click="pickFromMedia">
            {{ previewUrl ? t("scada.edImageChange") : t("scada.edImagePick") }}
          </el-button>
          <!-- 清除图片地址，回退到占位图 -->
          <el-button size="small" text :disabled="!modelValue" @click="clear">{{ t("scada.edImageClear") }}</el-button>
        </div>
      </div>
    </div>
    <!-- 媒体库选择弹窗：选中对象 key 后回写下载地址 -->
    <MediaPicker v-model="pickerVisible" @select="onPicked" />
  </div>
</template>

<script setup lang="ts">
/**
 * 图片选择器（GUIDE §7.5）：只存可原生请求的地址，不把二进制塞进组态配置。
 *
 * 图片只有一个来源：【文件列表】（media 媒体库）弹窗选一个对象 key——编辑期不
 * 提供上传，避免绕过媒体库产生没人管的孤儿对象。
 * 选中后写一张「获取文件」地址（`/config/media/download?Path=<key>`）：
 * 面板输入框、画布、缩略图都立刻能出图；入库时统一收成相对路径。
 * `<image>` 带不了请求头，显示由全局 axios 取回字节后转 blob URL 完成鉴权。
 * 手输的 http(s) / data: 地址原样保留。
 */
import { ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { ElMessage } from "element-plus";
import { Picture } from "@element-plus/icons-vue";
import { hasPerms } from "@/utils/auth";
import MediaPicker from "./MediaPicker.vue";
import { loadMediaUrl, mediaHrefOf, mediaKeyOf, parseMediaHref } from "../../utils/media-url";
import { IMAGE_PLACEHOLDER } from "../factory";

const props = defineProps<{ modelValue: string }>();

const emit = defineEmits<{
  "update:modelValue": [value: string];
  commit: [];
}>();

const { t } = useI18n();
/** 媒体库选图弹窗开关 */
const pickerVisible = ref(false);
/** 当前地址解析出的预览 URL */
const previewUrl = ref("");
/** 预览加载序号：快速切换图元时，旧的请求不许覆盖新图 */
let previewSeq = 0;

/** 地址变化时重新解析预览：媒体库 key 走 blob 加载，普通 URL 直接用 */
watch(
  () => props.modelValue,
  value => {
    const seq = ++previewSeq;
    const text = (value ?? "").trim();
    if (!text || text === IMAGE_PLACEHOLDER) {
      previewUrl.value = "";
      return;
    }
    const key = mediaKeyOf(text);
    if (!key) {
      // 只有浏览器能原生取的地址才直接给 <img>；/download 需要令牌，原生取只会 401
      previewUrl.value = /^(https?:|data:|blob:)/i.test(text) ? parseMediaHref(text) : "";
      return;
    }
    // 预览也走全局 axios 拉 blob：`<img>` 带不了请求头，靠 Cookie 会随令牌过期失效
    void loadMediaUrl(key)
      .then(url => {
        if (seq === previewSeq) previewUrl.value = url;
      })
      .catch(() => {
        if (seq === previewSeq) previewUrl.value = "";
      });
  },
  { immediate: true }
);

/** 打开媒体库选图（需 config:media:query 权限） */
function pickFromMedia(): void {
  if (!hasPerms("config:media:query")) {
    ElMessage.warning(t("scada.edMediaNoPerm"));
    return;
  }
  pickerVisible.value = true;
}

/**
 * 弹窗选中一个媒体库 key：直接写「获取文件」地址（`/download?Path=<key>`），
 * 面板与画布立刻可见；入库时由 storeMediaHrefs 收成相对路径。
 */
function onPicked(key: string): void {
  if (!key) return;
  // 写媒体库地址（可入库），画布侧由 writeMediaHref / loadMediaImages 换成 blob 显图
  emit("update:modelValue", mediaHrefOf(key));
  emit("commit");
  ElMessage.success(t("scada.edImagePicked"));
}

/** 清空地址：写回占位图常量，画布回到「无图」状态 */
function clear(): void {
  emit("update:modelValue", IMAGE_PLACEHOLDER);
  emit("commit");
}
</script>

<style scoped lang="scss">
/* 选择器主体：占满父级宽度 */
.image-picker {
  flex: 1;
  min-width: 0;
}

/* 左预览 + 右工具横排 */
.ip-body {
  display: flex;
  gap: 8px;
  align-items: flex-start;
}

/* 左侧 56×56 预览框 */
.ip-preview {
  display: flex;
  flex: 0 0 56px;
  align-items: center;
  justify-content: center;
  width: 56px;
  height: 56px;
  overflow: hidden;
  background: var(--el-fill-color-lighter);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 4px;

  img {
    max-width: 100%;
    max-height: 100%;
    object-fit: contain;
  }

  .ip-empty {
    font-size: 11px;
    color: var(--el-text-color-placeholder);
  }
}

/* 右侧：输入框 + 按钮列 */
.ip-tools {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

/* 按钮行 */
.ip-actions {
  display: flex;
  gap: 4px;
  align-items: center;
}
</style>

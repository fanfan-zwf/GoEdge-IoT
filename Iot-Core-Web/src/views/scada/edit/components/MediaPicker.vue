<!--
  日期 2026-11-29
  作者：范范zwf
  作用：【编辑组态】媒体库选图弹窗：分页浏览、缩略图选择
-->
<template>
  <!-- 媒体库选图弹窗：打开时自动拉取文件列表 -->
  <el-dialog v-model="visible" :title="t('scada.edMediaTitle')" width="720px" append-to-body @open="onOpen">
    <!-- 无查询权限时只显示告警，不渲染列表 -->
    <el-alert v-if="!canQuery" :title="t('scada.edMediaNoPerm')" type="warning" :closable="false" show-icon />

    <template v-else>
      <!-- 顶部：说明文案 + 刷新按钮 -->
      <div class="mp-bar">
        <span class="mp-tip">{{ t("scada.edMediaTip") }}</span>
        <el-button size="small" :icon="Refresh" :loading="loading" @click="reload">
          {{ t("scada.edMediaRefresh") }}
        </el-button>
      </div>

      <!-- 图片网格：四列卡片，点击选中并关闭弹窗 -->
      <div v-loading="loading" class="mp-grid">
        <button
          v-for="item in images"
          :key="item.key"
          type="button"
          class="mp-item"
          :title="item.key"
          @click="choose(item)"
        >
          <!-- 缩略图（已异步加载）；未加载完显示占位图标 -->
          <img v-if="urls[item.key]" :src="urls[item.key]" :alt="item.name" />
          <el-icon v-else class="mp-icon"><Picture /></el-icon>
          <!-- 文件名 -->
          <span class="mp-name">{{ item.name }}</span>
        </button>
        <!-- 空数据占位 -->
        <el-empty v-if="!loading && !images.length" :image-size="56" :description="t('scada.edMediaEmpty')" />
      </div>

      <!-- 分页：总条数超过一页才显示 -->
      <el-pagination
        v-if="total > pageSize"
        class="mp-page"
        layout="total, prev, pager, next, jumper"
        :total="total"
        :page-size="pageSize"
        :current-page="page"
        @current-change="onPage"
      />
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
/**
 * 媒体库选图弹窗：只负责「列出文件列表里的图片 → 选中一个 key」，不碰二进制。
 *
 * 与媒体管理页同一套接口（`mediaApi.query` 列桶）。列表缩略图走「获取文件」接口
 * （`media.go` 的 `/download`）：由全局 axios 带着 `F-User-accountToken` 拉回字节再转
 * blob URL，`<img>` 带不了请求头，不能靠浏览器原生请求。
 * 弹窗只回传媒体库 key，真正写进画面的地址由调用方（ImagePicker）组装。
 */
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import { Picture, Refresh } from "@element-plus/icons-vue";
import { mediaApi, type MediaObject } from "@/api/config";
import { hasPerms } from "@/utils/auth";
import { loadMediaUrl } from "../../utils/media-url";

const visible = defineModel<boolean>({ default: false });
const emit = defineEmits<{ select: [key: string] }>();

const { t } = useI18n();
/** 是否有媒体查询权限 */
const canQuery = computed(() => hasPerms("config:media:query"));

/** 列表加载开关 */
const loading = ref(false);
/** 后端分页（列桶），前端再按 content type / 扩展名过滤出图片 */
const page = ref(1);
/** 每页条数（固定 48，四列网格整页铺满） */
const pageSize = 48;
/** 文件总数（分页器使用） */
const total = ref(0);
/** 当前页的文件列表（含文件夹） */
const rows = ref<MediaObject[]>([]);
/** key → 预签名预览地址（仅弹窗生命周期内有效） */
const urls = ref<Record<string, string>>({});
/** 缩略图批次序号：翻页/刷新后，旧批次的异步结果不许落到新列表上 */
let urlsSeq = 0;

/** 图片扩展名兜底正则（部分对象没有 contentType） */
const IMAGE_EXT = /\.(png|jpe?g|gif|webp|svg|bmp|ico|avif|apng)$/i;

/** 判断一个媒体对象是否为图片：优先 contentType，其次扩展名 */
function isImage(item: MediaObject): boolean {
  return item.contentType?.startsWith("image/") || IMAGE_EXT.test(item.name);
}

/** 过滤出当前页的图片（排除文件夹与非图片文件） */
const images = computed(() => rows.value.filter(item => !item.isDir && isImage(item)));

/** 弹窗打开：回到第一页并重新拉列表 */
function onOpen(): void {
  page.value = 1;
  void reload();
}

/** 翻页：切换页码并重新拉列表 */
function onPage(next: number): void {
  page.value = next;
  void reload();
}

/** 拉取文件列表（列桶）：更新数据、总数，并异步加载图片缩略图 */
async function reload(): Promise<void> {
  if (!canQuery.value) return;
  loading.value = true;
  try {
    const res: any = await mediaApi.query({ prefix: "", recursive: true, page: page.value, pageSize });
    const data = res?.Data ?? {};
    const objects: MediaObject[] = Array.isArray(data.objects) ? data.objects : [];
    rows.value = objects;
    total.value = Number(data.total ?? objects.length);
    loadUrls(objects.filter(item => !item.isDir && isImage(item)));
  } catch {
    // 拦截器已按 Code 弹过提示，这里只保证弹窗不残留旧数据
    rows.value = [];
    total.value = 0;
    urls.value = {};
  } finally {
    loading.value = false;
  }
}

/** 缩略图地址：与画面共用同一份 blob 缓存，同一张图不重复拉 */
function loadUrls(items: MediaObject[]): void {
  // 必须通过 urls.value（响应式代理）赋值：直接改局部原始对象不触发模板更新，
  // 之前写成 next[key] = url 导致弹窗里缩略图全部不显示（只剩占位图标）。
  const seq = ++urlsSeq;
  urls.value = {};
  for (const item of items) {
    void loadMediaUrl(item.key)
      .then(url => {
        if (seq === urlsSeq) urls.value[item.key] = url;
      })
      .catch(() => undefined);
  }
}

/** 选中一张图片：向上抛出媒体库 key 并关闭弹窗 */
function choose(item: MediaObject): void {
  emit("select", item.key);
  visible.value = false;
}
</script>

<style scoped lang="scss">
/* 顶部工具条 */
.mp-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 8px;
}

/* 说明文案 */
.mp-tip {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

/* 图片网格：四列、可纵向滚动 */
.mp-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 10px;
  align-content: start;
  min-height: 180px;
  max-height: 420px;
  overflow-y: auto;

  :deep(.el-empty) {
    grid-column: 1 / -1;
  }
}

/* 单个图片卡片 */
.mp-item {
  display: flex;
  flex-direction: column;
  gap: 4px;
  align-items: center;
  justify-content: center;
  padding: 8px;
  cursor: pointer;
  background: var(--el-fill-color-lighter);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 6px;
  transition: border-color 0.15s;

  &:hover {
    border-color: var(--el-color-primary);
  }

  img {
    width: 100%;
    height: 96px;
    object-fit: contain;
    background: #fff;
    border-radius: 4px;
  }

  .mp-icon {
    width: 96px;
    height: 96px;
    font-size: 28px;
    color: var(--el-text-color-placeholder);
  }

  .mp-name {
    width: 100%;
    overflow: hidden;
    font-size: 12px;
    color: var(--el-text-color-regular);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}

/* 分页器 */
.mp-page {
  justify-content: flex-end;
  margin-top: 10px;
}
</style>

<!--
  日期 2026-12-05
  作者：范范zwf
  作用：3D 模型选择弹窗：从文件列表里挑 .glb，只回传媒体库 key。
  只支持 GLB：贴图与动画必须内嵌在同一个文件里，gltf + 外部 bin/贴图在浏览器里
  带不了登录头，拿不到资源。
  与 2D 的 MediaPicker 同构（同一条 /download 链路），区别是按模型扩展名过滤、不出缩略图。
-->
<template>
  <el-dialog v-model="visible" :title="t('scada.ed3dModelFile')" width="640px" append-to-body @open="onOpen">
    <el-alert v-if="!canQuery" :title="t('scada.edMediaNoPerm')" type="warning" :closable="false" show-icon />
    <div v-else class="mp-bar">
      <span class="mp-tip">{{ t("scada.ed3dNoGlb") }}</span>
      <el-button :icon="Refresh" size="small" :loading="loading" @click="reload">{{ t("scada.reload") }}</el-button>
    </div>

    <div v-loading="loading" class="mp-list">
      <el-empty v-if="!loading && !models.length" :description="t('scada.ed3dNoGlb')" :image-size="60" />
      <button v-for="item in models" :key="item.key" type="button" class="mp-item" @click="choose(item)">
        <el-icon class="mp-icon"><Box /></el-icon>
        <span class="mp-name" :title="item.name">{{ item.name }}</span>
        <span class="mp-size">{{ formatSize(item.size) }}</span>
      </button>
    </div>

    <el-pagination
      v-if="total > pageSize"
      class="mp-pager"
      :current-page="page"
      :page-size="pageSize"
      :total="total"
      layout="prev, pager, next"
      @current-change="onPage"
    />
  </el-dialog>
</template>

<script setup lang="ts">
/**
 * 模型选择弹窗：只做「列文件 + 过滤 + 回传 key」。
 * 地址组装（相对 /download 地址）由调用方用 mediaStoredHref 完成，和 2D 图片口径一致。
 */
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import { Box, Refresh } from "@element-plus/icons-vue";
import { mediaApi, type MediaObject } from "@/api/config";
import { hasPerms } from "@/utils/auth";

const visible = defineModel<boolean>({ default: false });
const emit = defineEmits<{ select: [key: string] }>();

const { t } = useI18n();
/** 是否有媒体查询权限 */
const canQuery = computed(() => hasPerms("config:media:query"));

const loading = ref(false);
const page = ref(1);
const pageSize = 100;
const total = ref(0);
const rows = ref<MediaObject[]>([]);

/** 模型扩展名：只收 glb（自包含贴图与动画） */
const MODEL_EXT = /\.glb$/i;

/** 过滤出当前页的模型文件（排除文件夹与非模型） */
const models = computed(() => rows.value.filter(item => !item.isDir && MODEL_EXT.test(item.name)));

/** 打开弹窗：回到第一页重新拉列表 */
function onOpen(): void {
  page.value = 1;
  void reload();
}

function onPage(next: number): void {
  page.value = next;
  void reload();
}

/** 拉文件列表：所有模型页共用一个接口，前端按扩展名筛 */
async function reload(): Promise<void> {
  if (!canQuery.value) return;
  loading.value = true;
  try {
    const res: any = await mediaApi.query({ prefix: "", recursive: true, page: page.value, pageSize });
    const data = res?.Data ?? {};
    rows.value = Array.isArray(data.objects) ? data.objects : [];
    total.value = Number(data.total ?? rows.value.length);
  } catch {
    rows.value = [];
    total.value = 0;
  } finally {
    loading.value = false;
  }
}

/** 选中一个模型：抛出媒体库 key 并关闭 */
function choose(item: MediaObject): void {
  emit("select", item.key);
  visible.value = false;
}

/** 文件大小：MB 保留一位，KB 取整 */
function formatSize(size?: number): string {
  const bytes = Number(size ?? 0);
  if (!bytes) return "";
  if (bytes >= 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  return `${Math.max(1, Math.round(bytes / 1024))} KB`;
}
</script>

<style scoped lang="scss">
/* 顶部工具条：提示 + 刷新 */
.mp-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 8px;

  .mp-tip {
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }
}

/* 列表：单列大行，模型文件名通常较长 */
.mp-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-height: 160px;
  max-height: 420px;
  overflow: auto;
}

/* 一行模型文件 */
.mp-item {
  display: flex;
  gap: 10px;
  align-items: center;
  width: 100%;
  padding: 8px 10px;
  font-size: 13px;
  text-align: left;
  cursor: pointer;
  background: var(--el-fill-color-blank);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 6px;

  &:hover {
    border-color: var(--el-color-primary);
  }

  .mp-icon {
    color: var(--el-color-primary);
  }

  .mp-name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .mp-size {
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }
}

/* 分页器：靠右 */
.mp-pager {
  justify-content: flex-end;
  margin-top: 10px;
}
</style>

<template>
  <el-dialog
    :model-value="modelValue"
    :title="t('scada.mediaPickTitle')"
    width="860px"
    class="scada-media-picker"
    append-to-body
    @update:model-value="v => emit('update:modelValue', v)"
    @open="onOpen"
  >
    <!-- 顶部：根目录快捷键 + 当前路径 + 刷新 -->
    <div class="picker-bar">
      <el-button size="small" :icon="HomeFilled" :disabled="loading" @click="openDir(rootPrefix)">
        {{ t("scada.mediaPickRoot") }}
      </el-button>
      <span class="picker-path" :title="relOf(activePath) || '/'">{{ relOf(activePath) || "/" }}</span>
      <el-button size="small" :icon="Refresh" :loading="loading" @click="reload">
        {{ t("scada.mediaPickRefresh") }}
      </el-button>
    </div>

    <div class="picker-layout">
      <!-- 左侧：目录树（按 / 分层，点目录换右侧列表） -->
      <div class="picker-tree">
        <div class="picker-tree-title">{{ t("scada.mediaPickDirs") }}</div>
        <el-scrollbar height="352px">
          <el-tree
            v-if="rootPrefix"
            :key="treeKey"
            :load="loadNode"
            lazy
            node-key="key"
            :props="treeProps"
            highlight-current
            :expand-on-click-node="false"
            @node-click="onDirClick"
          >
            <template #default="{ data }">
              <span class="tree-node" :title="relOf(data.key)">
                <el-icon class="node-icon"><Folder /></el-icon>
                <span class="node-label">{{ data.name }}</span>
              </span>
            </template>
          </el-tree>
        </el-scrollbar>
      </div>

      <!-- 右侧：搜索 + 文件列表 -->
      <div class="picker-list">
        <div class="picker-search">
          <el-input
            v-model="keyword"
            size="small"
            clearable
            :prefix-icon="Search"
            :placeholder="t('scada.mediaPickSearchPh')"
            @keyup.enter="doSearch"
            @clear="clearSearch"
          />
          <el-button size="small" type="primary" @click="doSearch">
            {{ t("common.search") }}
          </el-button>
        </div>

        <div ref="bodyRef" v-loading="loading" class="picker-body" :class="{ 'is-empty': !loading && !files.length }">
          <el-empty v-if="!loading && !files.length" :description="emptyHint" :image-size="56" />
          <div v-else class="picker-grid">
            <button
              v-for="f in files"
              :key="f.key"
              type="button"
              class="picker-item"
              :class="{ 'is-active': picked?.key === f.key }"
              :title="f.relPath || f.key"
              @click="picked = f"
              @dblclick="pick(f)"
            >
              <img v-if="thumbs[f.key]" :src="thumbs[f.key]" :alt="f.name" loading="lazy" />
              <span v-else class="picker-noimg">{{ t("scada.mediaPickBroken") }}</span>
              <span class="picker-name">{{ f.name }}</span>
              <span v-if="activeKeyword" class="picker-sub">{{ f.relPath }}</span>
            </button>
          </div>
        </div>

        <div v-if="total > pageSize" class="picker-page">
          <el-pagination
            v-model:current-page="page"
            :page-size="pageSize"
            :total="total"
            :pager-count="5"
            layout="prev, pager, next"
            small
            @current-change="loadThumbs"
          />
        </div>
      </div>
    </div>

    <!-- 已选：切目录/翻页都不丢 -->
    <div class="picker-selected">
      <span class="picker-selected-label">{{ t("scada.mediaPickSelected") }}</span>
      <template v-if="picked">
        <img v-if="thumbs[picked.key]" :src="thumbs[picked.key]" class="picked-thumb" alt="" />
        <el-tag closable size="small" @close="picked = null">{{ picked.name }}</el-tag>
        <span class="picked-path" :title="picked.relPath">{{ picked.relPath }}</span>
      </template>
      <span v-else class="picker-selected-empty">{{ t("scada.mediaPickNone") }}</span>
    </div>

    <template #footer>
      <div class="picker-foot">
        <span class="picker-count">{{ t("scada.mediaPickCount", { n: total }) }}</span>
        <div>
          <el-button @click="close">{{ t("common.cancel") }}</el-button>
          <el-button type="primary" :loading="importing" :disabled="!picked" @click="picked && pick(picked)">
            {{ t("common.confirm") }}
          </el-button>
        </div>
      </div>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
/**
 * 媒体库选图对话框：左侧目录树 + 右侧图片列表，交互与点位选择器一致。
 *
 * 列桶接口本来就支持「非递归」分层返回，目录条目带 isDir：
 * 展开树和列当前目录的图片用同一个请求，一次拿两样，不额外扫桶。
 *
 * 为什么不在图元里存媒体 key / 预签名地址：
 * - 预签名地址会过期，画面放几天图就没了；
 * - 存 key 就得让运行时依赖媒体库权限与网络，导出 SVG 也不再自包含。
 * 编辑期一次性内联，之后画面与媒体库彻底解耦（换图 = 重新选一次）。
 */
import { computed, reactive, ref } from "vue";
import { useI18n } from "vue-i18n";
import { ElMessage } from "element-plus";
import { Folder, HomeFilled, Refresh, Search } from "@element-plus/icons-vue";
import { mediaApi } from "@/api/config";
import type { MediaInline, MediaObject, MediaPage } from "@/api/config";
import { ImagePickError, imageErrorKey, inlineImage } from "./image-utils";

defineOptions({ name: "ScadaMediaPicker" });

defineProps<{ modelValue: boolean }>();
const emit = defineEmits<{
  (e: "update:modelValue", v: boolean): void;
  (e: "picked", p: { key: string; name: string; dataUrl: string; width: number; height: number }): void;
}>();

const { t } = useI18n();

/** 目录下的一层内容：子目录进树，图片进右侧列表 */
interface DirData {
  dirs: MediaObject[];
  files: MediaObject[];
}

const loading = ref(false);
const importing = ref(false);
/** 受管根前缀（如 media/）：树与列表都只在它之下活动 */
const rootPrefix = ref("");
/** 当前目录（完整 key，带尾斜杠）；等于 rootPrefix 表示根目录 */
const activePath = ref("");
/** 搜索框输入 */
const keyword = ref("");
/** 已生效的搜索前缀（非空 = 展示搜索结果，而非当前目录） */
const activeKeyword = ref("");
const treeKey = ref(0);
const picked = ref<MediaObject | null>(null);
const thumbs = reactive<Record<string, string>>({});
const bodyRef = ref<HTMLElement | null>(null);

/** 当前展示的完整列表（当前目录图片 或 搜索结果） */
const all = ref<MediaObject[]>([]);
const page = ref(1);
const pageSize = 24;
const fetchSize = 1000;

const total = computed(() => all.value.length);
const files = computed(() => all.value.slice((page.value - 1) * pageSize, page.value * pageSize));
const emptyHint = computed(() => {
  if (activeKeyword.value) return t("scada.mediaPickSearchEmpty");
  return activePath.value === rootPrefix.value ? t("scada.mediaPickEmpty") : t("scada.mediaPickDirEmpty");
});

// 按路径缓存：树展开与右侧列表共用同一个请求结果
const dirCache = new Map<string, DirData>();
const inflight = new Map<string, Promise<DirData>>();

const treeProps = {
  label: "name",
  isLeaf: (d: MediaObject) => !d.isDir
};

/** 后端列桶只给 key/size，Content-Type 得按扩展名判断（object key 的末段） */
const IMAGE_EXT_RE = /\.(png|jpe?g|gif|webp|svg|bmp|ico|avif|apng)$/i;

function isImage(o: MediaObject): boolean {
  if (o.isDir) return false;
  return String(o.contentType ?? "").startsWith("image/") || IMAGE_EXT_RE.test(o.key);
}

function relOf(key: string): string {
  const p = rootPrefix.value;
  return p && key.startsWith(p) ? key.slice(p.length) : key;
}

function close(): void {
  emit("update:modelValue", false);
}

/** 列一个目录：子目录 + 直属图片。force 跳过缓存（刷新/重新打开） */
function loadDir(path: string, force = false): Promise<DirData> {
  const hit = dirCache.get(path);
  if (!force && hit) return Promise.resolve(hit);
  const running = inflight.get(path);
  if (running) return running;

  const task = (async (): Promise<DirData> => {
    const res: any = await mediaApi.query({ prefix: path, recursive: false, page: 1, pageSize: fetchSize });
    const objs: MediaObject[] = res?.Data?.objects ?? [];
    const data: DirData = {
      dirs: objs.filter(o => o.isDir),
      files: objs.filter(o => isImage(o))
    };
    dirCache.set(path, data);
    return data;
  })();
  inflight.set(path, task);
  void task.finally(() => inflight.delete(path));
  return task;
}

/** el-tree 懒加载：根层列受管根下的目录 */
async function loadNode(node: any, resolve: (data: MediaObject[]) => void): Promise<void> {
  const path = node.level === 0 ? rootPrefix.value : String(node.data?.key ?? "");
  try {
    const d = await loadDir(path);
    resolve(d.dirs);
  } catch (e: any) {
    ElMessage.error(e?.message ?? t("scada.mediaPickFailed"));
    resolve([]);
  }
}

/** 切目录：清掉搜索，右侧换成该目录直属图片 */
async function openDir(path: string): Promise<void> {
  activePath.value = path;
  keyword.value = "";
  activeKeyword.value = "";
  page.value = 1;
  loading.value = true;
  try {
    const d = await loadDir(path);
    all.value = d.files;
    if (bodyRef.value) bodyRef.value.scrollTop = 0;
    void loadThumbs();
  } catch (e: any) {
    all.value = [];
    ElMessage.error(e?.message ?? t("scada.mediaPickFailed"));
  } finally {
    loading.value = false;
  }
}

function onDirClick(data: MediaObject): void {
  void openDir(data.key);
}

/** 搜索走「相对路径前缀」：后端只支持前缀，输入 icon 即列出 media/icon 下所有图片 */
async function doSearch(): Promise<void> {
  const kw = keyword.value.trim();
  if (!kw) {
    clearSearch();
    return;
  }
  // 用户填的是相对受管根的路径；已带根前缀的原样用，避免变成 media/media/...
  const full = rootPrefix.value && !kw.startsWith(rootPrefix.value) ? rootPrefix.value + kw.replace(/^\/+/, "") : kw;
  loading.value = true;
  try {
    const res: any = await mediaApi.query({ prefix: full, recursive: true, page: 1, pageSize: fetchSize });
    const objs: MediaObject[] = res?.Data?.objects ?? [];
    all.value = objs.filter(o => isImage(o));
    activeKeyword.value = full;
    page.value = 1;
    if (bodyRef.value) bodyRef.value.scrollTop = 0;
    void loadThumbs();
  } catch (e: any) {
    all.value = [];
    ElMessage.error(e?.message ?? t("scada.mediaPickFailed"));
  } finally {
    loading.value = false;
  }
}

function clearSearch(): void {
  keyword.value = "";
  if (activeKeyword.value) void openDir(activePath.value);
}

function reload(): void {
  dirCache.clear();
  treeKey.value += 1;
  if (activeKeyword.value) void doSearch();
  else void openDir(activePath.value);
}

/** 缩略图统一走预签名地址交给原生的 <img>，不经 axios（与媒体管理页同一套路） */
async function loadThumbs(): Promise<void> {
  // 一页 24 张并发签，串行签会把对话框的缩略图拖成十几秒
  await Promise.all(
    files.value
      .filter(f => !thumbs[f.key])
      .map(async f => {
        try {
          const res: any = await mediaApi.url({ key: f.key });
          const url = res?.Data?.url;
          if (url) thumbs[f.key] = url;
        } catch {
          /* 单张预览失败不影响选择，选中后还会走 inline 读取 */
        }
      })
  );
}

async function onOpen(): Promise<void> {
  // 每次打开都重新列：媒体管理页可能刚传/删过文件
  dirCache.clear();
  picked.value = null;
  page.value = 1;
  keyword.value = "";
  activeKeyword.value = "";
  loading.value = true;
  try {
    if (!rootPrefix.value) {
      // 只取受管根前缀：空 prefix 拿一页元数据，objects 不展示
      const res: any = await mediaApi.query({ prefix: "", recursive: false, page: 1, pageSize: 1 });
      rootPrefix.value = String(res?.Data?.rootPrefix ?? "").trim();
      if (!rootPrefix.value) throw new Error(t("scada.mediaPickFailed"));
    }
    activePath.value = rootPrefix.value;
    treeKey.value += 1;
    await openDir(rootPrefix.value);
  } catch (e: any) {
    all.value = [];
    ElMessage.error(e?.message ?? t("scada.mediaPickFailed"));
  } finally {
    loading.value = false;
  }
}

async function pick(f: MediaObject): Promise<void> {
  if (importing.value) return;
  importing.value = true;
  try {
    const res: any = await mediaApi.url({ key: f.key, inline: true });
    const data: MediaInline = res?.Data;
    if (!data?.dataUrl) throw new Error(t("scada.mediaPickFailed"));
    // 与本地选图同一条策略：位图过大/过长边转 WebP，GIF、SVG 原样内联
    const img = await inlineImage(data.dataUrl, data.size, f.name);
    emit("picked", { key: f.key, name: f.name, dataUrl: img.dataUrl, width: img.width, height: img.height });
    close();
  } catch (e: any) {
    ElMessage.error(e instanceof ImagePickError ? t(imageErrorKey(e)) : (e?.message ?? t("scada.mediaPickFailed")));
  } finally {
    importing.value = false;
  }
}
</script>

<style scoped lang="scss">
.picker-bar {
  display: flex;
  gap: 8px;
  align-items: center;
  margin-bottom: 10px;
}

.picker-path {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  font-size: 12px;
  color: var(--el-text-color-secondary);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.picker-layout {
  display: flex;
  gap: 12px;
}

.picker-tree {
  flex-shrink: 0;
  width: 220px;
  padding: 4px 0;
  border: 1px solid var(--el-border-color);
  border-radius: 4px;
}

.picker-tree-title {
  padding: 2px 10px 6px;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.picker-list {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}

.picker-search {
  display: flex;
  gap: 8px;
  margin-bottom: 8px;
}

.picker-body {
  min-height: 316px;
  max-height: 316px;
  overflow: auto;
  border: 1px solid var(--el-border-color);
  border-radius: 4px;

  &.is-empty {
    display: flex;
    align-items: center;
    justify-content: center;
  }
}

.picker-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(114px, 1fr));
  gap: 8px;
  padding: 8px;
}

.picker-item {
  display: flex;
  flex-direction: column;
  gap: 3px;
  align-items: center;
  padding: 6px;
  cursor: pointer;
  background: var(--el-fill-color-lighter);
  border: 1px solid transparent;
  border-radius: 6px;

  &:hover {
    border-color: var(--el-color-primary-light-5);
  }

  &.is-active {
    border-color: var(--el-color-primary);
    box-shadow: 0 0 0 1px var(--el-color-primary-light-7) inset;
  }

  img {
    width: 100%;
    height: 76px;
    object-fit: contain;
    background: var(--el-bg-color);
    border-radius: 4px;
  }
}

.picker-noimg {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: 76px;
  font-size: 12px;
  color: var(--el-text-color-placeholder);
  background: var(--el-bg-color);
  border-radius: 4px;
}

.picker-name {
  width: 100%;
  overflow: hidden;
  font-size: 12px;
  color: var(--el-text-color-regular);
  text-align: center;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.picker-sub {
  width: 100%;
  overflow: hidden;
  font-size: 11px;
  color: var(--el-text-color-placeholder);
  text-align: center;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.picker-page {
  display: flex;
  justify-content: flex-end;
  padding-top: 8px;
}

.picker-selected {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  align-items: center;
  padding-top: 10px;
  margin-top: 10px;
  border-top: 1px dashed var(--el-border-color-lighter);
}

.picker-selected-label {
  font-size: 13px;
  color: var(--el-text-color-regular);
}

.picker-selected-empty {
  font-size: 12px;
  color: var(--el-text-color-placeholder);
}

.picked-thumb {
  width: 28px;
  height: 28px;
  object-fit: contain;
  background: var(--el-fill-color-lighter);
  border-radius: 4px;
}

.picked-path {
  max-width: 420px;
  overflow: hidden;
  font-size: 12px;
  color: var(--el-text-color-secondary);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.picker-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.picker-count {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.tree-node {
  display: flex;
  align-items: center;
  font-size: 13px;
}

.node-icon {
  margin-right: 4px;
}

.node-label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>

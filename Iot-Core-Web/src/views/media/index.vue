<template>
  <div class="media-page">
    <div class="media-layout">
      <!-- 左侧：文件夹树（懒加载；点节点切到该目录，右侧表格跟着变） -->
      <div v-if="canQuery" class="tree-col">
        <el-card shadow="never" class="tree-card">
          <template #header>
            <div class="card-header">
              <span class="card-title">{{ t("media.folders") }}</span>
              <el-button link type="primary" :icon="Refresh" @click="refreshTree">
                {{ t("media.treeRefresh") }}
              </el-button>
            </div>
          </template>
          <el-scrollbar class="tree-box">
            <el-tree
              ref="treeRef"
              :key="treeKey"
              lazy
              node-key="key"
              :props="treeProps"
              :load="loadNode"
              :current-node-key="currentTreeKey"
              highlight-current
              :expand-on-click-node="false"
              :default-expanded-keys="[TREE_ROOT_KEY]"
              @node-click="onTreeClick"
            >
              <template #default="{ data }">
                <span class="tree-node" :class="{ 'tree-node--root': data.isRoot }">
                  <el-icon class="node-icon">
                    <HomeFilled v-if="data.isRoot" />
                    <FolderIcon v-else />
                  </el-icon>
                  <span class="node-label">{{ data.name }}</span>
                </span>
              </template>
            </el-tree>
          </el-scrollbar>
        </el-card>
      </div>

      <el-card class="box-card main-col" shadow="never">
        <div class="page-toolbar">
          <div class="toolbar-left">
            <el-icon class="toolbar-icon"><component :is="FolderIcon" /></el-icon>
            <span class="toolbar-title">{{ t("menus.pureMedia") }}</span>
            <el-tag type="info" round size="small" class="ml-2">{{ t("common.total") }}: {{ total }}</el-tag>
            <el-tag v-if="truncated" type="warning" round size="small" class="ml-2">
              {{ t("media.truncated") }}
            </el-tag>
          </div>
          <div class="toolbar-right">
            <el-switch
              v-model="recursive"
              :active-text="t('media.flat')"
              :inactive-text="t('media.tree')"
              inline-prompt
              @change="onFilterChange"
            />
            <el-input
              v-if="canQuery"
              v-model="prefix"
              :placeholder="t('media.prefixPlaceholder')"
              :prefix-icon="SearchIcon"
              clearable
              class="search-input"
              @keyup.enter="onFilterChange"
              @clear="onFilterChange"
            />
            <el-button v-if="canQuery" :icon="Refresh" circle @click="loadData" />
            <el-button v-if="canAdd" :icon="RefreshRight" :loading="syncing" @click="handleSync">
              {{ t("media.syncStorage") }}
            </el-button>
            <el-button v-if="canAdd" type="primary" :icon="FolderAddIcon" @click="openMkdir">
              {{ t("media.newFolder") }}
            </el-button>
            <el-button
              v-perms="'config:media:del'"
              type="danger"
              :icon="DeleteIcon"
              :disabled="selection.length === 0"
              @click="handleBatchDel"
            >
              {{ t("media.batchDel") }}
            </el-button>
          </div>
        </div>

        <el-alert :title="t('media.pageTip')" type="info" :closable="false" class="page-tip" show-icon />

        <!-- 路径导航：点目录进来后靠它回上级，免得用户只能清空搜索框 -->
        <div v-if="canQuery && breadcrumbs.length" class="media-crumbs">
          <el-button size="small" :icon="BackIcon" @click="goUp">{{ t("media.upOneLevel") }}</el-button>
          <el-breadcrumb separator="/">
            <el-breadcrumb-item>
              <el-link type="primary" :underline="false" @click="jumpTo(rootPrefix)">
                {{ t("media.rootDir") }}
              </el-link>
            </el-breadcrumb-item>
            <el-breadcrumb-item v-for="(c, i) in breadcrumbs" :key="c.key">
              <span v-if="i === breadcrumbs.length - 1" class="crumb-current">{{ c.name }}</span>
              <el-link v-else type="primary" :underline="false" @click="jumpTo(c.key)">{{ c.name }}</el-link>
            </el-breadcrumb-item>
          </el-breadcrumb>
        </div>

        <!-- 上传区：只在有上传权限时出现；文件不经后端，拿到预签名地址后由浏览器直传存储 -->
        <div v-if="canAdd" class="upload-zone">
          <el-upload drag multiple :show-file-list="false" :http-request="customUpload" :before-upload="beforeUpload">
            <el-icon class="upload-icon"><component :is="UploadIcon" /></el-icon>
            <div class="upload-text">
              {{ t("media.dropHint") }}
              <span class="upload-limit">{{ sizeLimitText }}</span>
            </div>
          </el-upload>
        </div>

        <!-- 传输中：逐条显示进度，可单独取消 -->
        <div v-if="uploads.length" class="uploading-list">
          <div v-for="(up, idx) in uploads" :key="up.name + idx" class="uploading-item">
            <span class="uploading-name" :title="up.name">{{ up.name }}</span>
            <el-progress
              :percentage="up.percent"
              :status="up.error ? 'exception' : up.done ? 'success' : undefined"
              :stroke-width="8"
              class="uploading-bar"
            />
            <el-button v-if="!up.done && !up.error" size="small" text type="danger" @click="up.abort()">
              {{ t("media.cancelUpload") }}
            </el-button>
            <el-button v-else size="small" text @click="removeUpload(idx)">
              {{ t("media.dismiss") }}
            </el-button>
          </div>
          <div v-if="uploadingCount" class="uploading-hint">{{ t("media.uploadingHint", { n: uploadingCount }) }}</div>
        </div>

        <!-- 无浏览权限时不发请求，避免后端 403 弹错后还是一张空表 -->
        <el-empty v-if="!canQuery" :description="t('media.noQueryPerm')" />

        <el-table
          v-if="canQuery"
          v-loading="loading"
          :data="rows"
          border
          stripe
          highlight-current-row
          class="data-table"
          @selection-change="onSelectionChange"
          @sort-change="onSortChange"
        >
          <el-table-column type="selection" width="46" align="center" />
          <el-table-column :label="t('media.name')" prop="name" sortable="custom" min-width="260" show-overflow-tooltip>
            <template #default="s">
              <el-link
                v-if="s.row.isDir"
                type="primary"
                :underline="false"
                :icon="FolderOpenedIcon"
                @click="enterDir(s.row)"
              >
                {{ s.row.name }}
              </el-link>
              <span v-else class="file-name">
                <el-icon class="file-icon"><component :is="fileIcon(s.row.contentType)" /></el-icon>
                {{ s.row.name }}
              </span>
            </template>
          </el-table-column>
          <el-table-column
            :label="t('media.path')"
            prop="prefix"
            sortable="custom"
            min-width="180"
            show-overflow-tooltip
          >
            <template #default="s">
              <span class="text-muted">{{ displayPath(s.row) }}</span>
            </template>
          </el-table-column>
          <el-table-column :label="t('media.size')" prop="size" sortable="custom" width="120" align="right">
            <template #default="s">{{ s.row.isDir ? "-" : formatSize(s.row.size) }}</template>
          </el-table-column>
          <el-table-column
            :label="t('media.type')"
            prop="contentType"
            sortable="custom"
            width="140"
            align="center"
            show-overflow-tooltip
          >
            <template #default="s">
              <span class="text-muted">{{ s.row.isDir ? t("media.dir") : s.row.contentType || "-" }}</span>
            </template>
          </el-table-column>
          <el-table-column
            :label="t('media.modified')"
            prop="lastModified"
            sortable="custom"
            width="180"
            align="center"
          />
          <el-table-column :label="t('common.operation')" width="230" align="center" fixed="right">
            <template #default="s">
              <div class="op-btns">
                <el-button
                  v-if="!s.row.isDir"
                  v-perms="'config:media:url'"
                  size="small"
                  type="primary"
                  plain
                  :icon="ViewIcon"
                  @click="handlePreview(s.row)"
                >
                  {{ t("media.preview") }}
                </el-button>
                <el-button
                  v-if="!s.row.isDir"
                  v-perms="'config:media:url'"
                  size="small"
                  type="success"
                  plain
                  :icon="DownloadIcon"
                  @click="handleDownload(s.row)"
                >
                  {{ t("media.download") }}
                </el-button>
                <el-button
                  v-perms="'config:media:del'"
                  size="small"
                  type="danger"
                  plain
                  :icon="DeleteIcon"
                  @click="handleDel(s.row)"
                >
                  {{ t("common.del") }}
                </el-button>
              </div>
            </template>
          </el-table-column>
          <template #empty>
            <el-empty :description="t('media.noData')" />
          </template>
        </el-table>

        <el-pagination
          v-if="canQuery"
          v-model:current-page="pg.page"
          v-model:page-size="pg.pageSize"
          :total="total"
          :page-sizes="[10, 20, 50, 100]"
          :layout="pagerLayout"
          class="page-pagination"
          @size-change="onSizeChange"
          @current-change="loadData"
        />
      </el-card>
    </div>

    <!-- 新建文件夹：建在当前浏览前缀下；S3 无目录，后端落目录占位对象 -->
    <el-dialog v-model="mkdir.visible" :title="t('media.newFolder')" width="420px" @closed="resetMkdir">
      <el-form label-position="top" @submit.prevent>
        <el-form-item :label="t('media.folderParent')">
          <el-text type="info">{{ mkdir.parent || t("media.rootDir") }}</el-text>
        </el-form-item>
        <el-form-item :label="t('media.folderName')" required>
          <el-input
            v-model="mkdir.name"
            :placeholder="t('media.folderNamePlaceholder')"
            maxlength="64"
            show-word-limit
            @keyup.enter="submitMkdir"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="mkdir.visible = false">{{ t("common.cancel") }}</el-button>
        <el-button type="primary" :loading="mkdir.loading" @click="submitMkdir">
          {{ t("common.confirm") }}
        </el-button>
      </template>
    </el-dialog>

    <!-- 预览：与下载同一条链路（带令牌 GET → 302 → XHR 取 Blob），object URL 交给原生标签渲染 -->
    <el-dialog v-model="preview.visible" :title="preview.name" width="760px" @closed="clearPreview">
      <div v-loading="preview.loading" class="preview-body">
        <img v-if="preview.kind === 'image'" :src="preview.url" class="preview-image" :alt="preview.name" />
        <video v-else-if="preview.kind === 'video'" :src="preview.url" controls class="preview-video" />
        <audio v-else-if="preview.kind === 'audio'" :src="preview.url" controls class="preview-audio" />
        <iframe v-else-if="preview.kind === 'embed'" :src="preview.url" class="preview-frame" frameborder="0" />
        <el-empty v-else :description="t('media.previewNotSupport')">
          <el-button type="primary" :icon="DownloadIcon" @click="downloadCurrent">
            {{ t("media.download") }}
          </el-button>
        </el-empty>
      </div>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { useI18n } from "vue-i18n";
import { ElMessage, ElMessageBox } from "element-plus";
import {
  Refresh,
  RefreshRight,
  Search as SearchIcon,
  Back as BackIcon,
  Delete as DeleteIcon,
  Download as DownloadIcon,
  View as ViewIcon,
  Upload as UploadIcon,
  Folder as FolderIcon,
  FolderOpened as FolderOpenedIcon,
  FolderAdd as FolderAddIcon,
  HomeFilled,
  Document,
  Picture,
  VideoCamera,
  Headset
} from "@element-plus/icons-vue";
import { hasPerms } from "@/utils/auth";
import type { UploadRequestOptions } from "element-plus";
import { mediaApi, presignPutUpload, type MediaPage } from "@/api/config";

defineOptions({ name: "MediaManage" });

const { t } = useI18n();

const loading = ref(false);
const rows = ref<any[]>([]);
const total = ref(0);
const truncated = ref(false);
const selection = ref<any[]>([]);
const pg = reactive({ page: 1, pageSize: 20 });
// 排序：后端对整桶扫描结果排序后再分页，前端只记录字段与方向；
// by 为空表示按存储自然顺序（key 升序）
const sortState = reactive<{ by: string; order: "" | "asc" | "desc" }>({ by: "", order: "" });

// 前缀过滤与浏览模式：recursive=true 平铺全部对象（整个前缀下所有层级），
// false 时按 / 分层、只列当前层，可点进目录。默认分层，符合"我在根目录只看到根层内容"的直觉
const prefix = ref("");
const recursive = ref(false);
// 受管根前缀（列桶响应回传），面包屑从它之后开始算，不把 "media/" 这类内部前缀暴露给用户
const rootPrefix = ref("");

// ===== 左侧文件夹树 =====
// 树的节点只有目录：S3 没有真目录，靠非递归列举拿子前缀（CommonPrefixes）。
// 懒加载——展开哪层才列哪层，不会为了画树把整桶扫一遍
const TREE_ROOT_KEY = "__root__";
const treeRef = ref<any>();
// key 变了 el-tree 会整体重建，用于刷新和建目录后重载
const treeKey = ref(0);
const treeProps = { label: "name", children: "children", isLeaf: "isLeaf" };

interface FolderNode {
  key: string;
  name: string;
  isRoot?: boolean;
  isLeaf?: boolean;
}

// 受管根前缀要等列表首次返回才知道，树的根必须等它就绪再加载：
// prefix 配成 "media/" 时，从整桶顶层列会把内部前缀当成文件夹显示出来
let markRootReady: () => void = () => {};
const rootReady = new Promise<void>(resolve => {
  markRootReady = resolve;
});

// loadNode 懒加载：level 0 只给虚拟根，展开时才列该目录的下一层子目录
async function loadNode(node: any, resolve: (data: FolderNode[]) => void) {
  if (node.level === 0) {
    resolve([{ key: TREE_ROOT_KEY, name: t("media.rootDir"), isRoot: true }]);
    return;
  }
  if (node.data.isLeaf) {
    resolve([]);
    return;
  }
  await rootReady;
  const dir = node.data.isRoot ? rootPrefix.value : node.data.key;
  try {
    const res: any = await mediaApi.query({
      prefix: dir,
      recursive: false,
      page: 1,
      pageSize: 1000, // 单层目录数上限，同后端 MaxListPage
      sortBy: "name",
      sortOrder: "asc"
    });
    const data: MediaPage = res?.Data || { objects: [] };
    const folders = (data.objects || [])
      // 占位对象自身的 key 等于当前前缀，不算子目录
      .filter((o: any) => o.isDir && o.key !== dir)
      .map((o: any) => ({ key: o.key, name: o.name, isLeaf: false }));
    resolve(folders);
  } catch {
    /* 拦截器已提示，树这一层先留空 */
    resolve([]);
  }
}

// 树里选中的节点：当前前缀就是受管根时高亮根节点
const currentTreeKey = computed(() => (prefix.value.trim() === rootPrefix.value ? TREE_ROOT_KEY : prefix.value.trim()));

// onTreeClick 点树节点 = 切到该目录，右侧表格与面包屑跟着变
function onTreeClick(data: FolderNode) {
  jumpTo(data.isRoot ? rootPrefix.value : data.key);
}

// refreshTree 重建树并同步刷新列表
function refreshTree() {
  treeKey.value += 1;
  loadData();
}

// 同步存储：全量扫描桶把索引对齐（外部直接写桶 / 确认失败残留都靠它补登记）
const syncing = ref(false);
async function handleSync() {
  syncing.value = true;
  try {
    const res: any = await mediaApi.sync();
    const d = res?.Data || {};
    ElMessage.success(t("media.syncDone", { scanned: d.scanned ?? 0, added: d.added ?? 0, removed: d.removed ?? 0 }));
    treeKey.value += 1;
    pg.page = 1;
    await loadData();
  } catch {
    /* 拦截器已提示 */
  } finally {
    syncing.value = false;
  }
}

// 单文件上限来自后端列桶响应（配置项），拿不到时按 0 处理即不前端拦截
const maxUploadSize = ref(0);

// 上传权限决定上传区是否渲染；按钮级权限交给 v-perms
const canAdd = computed(() => hasPerms("config:media:add"));
// 浏览权限决定要不要取数：没权限就根本不该发这个请求
const canQuery = computed(() => hasPerms("config:media:query"));

// 后端只给本次扫描到的条目数（没有元数据表可 COUNT），触到扫描上限时它不是桶内真实总量，
// 此时隐掉 total 文案，不让用户把它当成文件总数
const pagerLayout = computed(() =>
  truncated.value ? "sizes, prev, pager, next, jumper" : "total, sizes, prev, pager, next, jumper"
);

const sizeLimitText = computed(() =>
  maxUploadSize.value > 0 ? t("media.sizeLimit", { size: formatSize(maxUploadSize.value) }) : ""
);

const preview = reactive({
  visible: false,
  loading: false,
  url: "",
  name: "",
  key: "",
  kind: "none" as "image" | "video" | "audio" | "embed" | "text" | "none"
});

// 新建文件夹：parent 是当前浏览前缀，根目录时为空串
const mkdir = reactive({ visible: false, loading: false, name: "", parent: "" });

interface UploadItem {
  name: string;
  percent: number;
  done: boolean;
  error: string;
  abort: () => void;
}
const uploads = reactive<UploadItem[]>([]);

// 还在传输中的条数，用于提示“还有 N 个文件在传”
const uploadingCount = computed(() => uploads.filter(u => !u.done && !u.error).length);

function removeUpload(idx: number) {
  uploads.splice(idx, 1);
}

// formatSize 字节数转可读大小；存储只给字节，前端不显示 1024 进制原值
function formatSize(n: number): string {
  if (!n || n <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let v = n;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${i === 0 ? v : v.toFixed(1)} ${units[i]}`;
}

// displayPath 优先用后端给的相对路径（去掉受管根前缀），根外对象退回完整 key
function displayPath(row: any): string {
  return row.relPath || row.prefix || row.key;
}

function fileIcon(contentType: string) {
  const ct = (contentType || "").toLowerCase();
  if (ct.startsWith("image/")) return Picture;
  if (ct.startsWith("video/")) return VideoCamera;
  if (ct.startsWith("audio/")) return Headset;
  return Document;
}

// previewKind 决定用哪个原生标签渲染；无法内联的类型交给下载
function previewKind(contentType: string): string {
  const ct = (contentType || "").toLowerCase();
  if (ct.startsWith("image/")) return "image";
  if (ct.startsWith("video/")) return "video";
  if (ct.startsWith("audio/")) return "audio";
  if (ct === "application/pdf" || ct.startsWith("text/")) return "embed";
  return "none";
}

async function loadData() {
  loading.value = true;
  try {
    const res: any = await mediaApi.query({
      prefix: prefix.value.trim(),
      recursive: recursive.value,
      page: pg.page,
      pageSize: pg.pageSize,
      sortBy: sortState.by,
      sortOrder: sortState.order
    });
    const data: MediaPage = res?.Data || {
      objects: [],
      total: 0,
      hasMore: false,
      truncated: false,
      rootPrefix: "",
      maxUploadSize: 0
    };
    rows.value = data.objects || [];
    truncated.value = !!data.truncated;
    total.value = data.total || 0;
    rootPrefix.value = data.rootPrefix || "";
    if (data.maxUploadSize) maxUploadSize.value = data.maxUploadSize;
  } catch {
    /* 拦截器已按 Code 弹提示，这里只保证表格不残留旧数据 */
    rows.value = [];
    total.value = 0;
  } finally {
    loading.value = false;
    // 列表首次返回（或失败）后树的根才能开始加载，见 rootReady
    markRootReady();
  }
}

function onFilterChange() {
  pg.page = 1;
  loadData();
}

function onSizeChange() {
  pg.page = 1;
  loadData();
}

// onSortChange 表头排序：order 为 ascending/descending/null，取消排序时把字段置空，
// 让后端回到 key 自然顺序；排序变了页码必须回第一页，否则会看到错位的“下一页”
function onSortChange({ prop, order }: { prop?: string; order?: string | null }) {
  sortState.by = order ? prop || "" : "";
  sortState.order = order === "ascending" ? "asc" : order === "descending" ? "desc" : "";
  pg.page = 1;
  loadData();
}

function onSelectionChange(list: any[]) {
  selection.value = list;
}

// enterDir 进入目录：把该目录 key 作为前缀重新列一页
function enterDir(row: any) {
  jumpTo(row.key);
}

// breadcrumbs 把当前前缀拆成可点击的层级；rootPrefix 之后的段才是用户可理解的名字
const breadcrumbs = computed(() => {
  const full = prefix.value.trim();
  if (!full) return [];
  const root = rootPrefix.value && full.startsWith(rootPrefix.value) ? rootPrefix.value : "";
  const out: { name: string; key: string }[] = [];
  let acc = root;
  for (const p of full.slice(root.length).split("/")) {
    if (!p) continue;
    acc += p + "/";
    out.push({ name: p, key: acc });
  }
  return out;
});

// jumpTo 切到指定前缀：空串即回到根（受管根非空时回到受管根）；
// 同时同步树选中，但不重建树
function jumpTo(key: string) {
  if (prefix.value !== key) {
    prefix.value = key;
    pg.page = 1;
    // 树 / 面包屑 / 双击目录都是导航动作，统一回到分层模式（只列当前层）
    recursive.value = false;
    loadData();
  }
  // 节点可能还没加载出来，setCurrentKey 对未知 key 只是清空选中，不会报错
  treeRef.value?.setCurrentKey(key === rootPrefix.value ? TREE_ROOT_KEY : key);
}

// goUp 回上一级：已经在一级目录时回根
function goUp() {
  const list = breadcrumbs.value;
  jumpTo(list.length >= 2 ? list[list.length - 2].key : rootPrefix.value);
}

// validFolderName 与后端 BuildDirKey 的白名单一致：
// 文字（含中文）/数字/空格与 . _ -，且不能以 . 开头或结尾
function validFolderName(name: string) {
  return name.length > 0 && !name.startsWith(".") && !name.endsWith(".") && !/[^\p{L}\p{N}._\- ]/u.test(name);
}

function openMkdir() {
  mkdir.parent = prefix.value.trim();
  mkdir.name = "";
  mkdir.loading = false;
  mkdir.visible = true;
}

function resetMkdir() {
  mkdir.name = "";
  mkdir.loading = false;
}

// submitMkdir 建在当前浏览前缀下；成功后回第一页重取，与上传后的刷新策略保持一致
async function submitMkdir() {
  const name = mkdir.name.trim();
  if (!name) {
    ElMessage.warning(t("media.folderNameRequired"));
    return;
  }
  if (!validFolderName(name)) {
    ElMessage.warning(t("media.folderNameInvalid"));
    return;
  }

  mkdir.loading = true;
  try {
    await mediaApi.mkdir({ dir: mkdir.parent, name });
    ElMessage.success(t("media.folderCreated", { name }));
    mkdir.visible = false;
    // 新目录要出现在树里；懒加载节点已缓存，只能重建整棵树
    treeKey.value += 1;
    pg.page = 1;
    await loadData();
  } catch {
    /* 拦截器已提示（含后端返回的“文件夹已存在”） */
  } finally {
    mkdir.loading = false;
  }
}

function beforeUpload(file: File) {
  if (maxUploadSize.value > 0 && file.size > maxUploadSize.value) {
    ElMessage.warning(t("media.overSize", { size: formatSize(maxUploadSize.value) }));
    return false;
  }
  return true;
}

// customUpload 两步直传：先找后端换预签名地址，再把文件 PUT 给存储。
// 分两步是因为凭证只由后端持有，浏览器永远拿不到 AK/SK。
async function customUpload(options: UploadRequestOptions) {
  const file = options.file as File;
  const up: UploadItem = { name: file.name, percent: 0, done: false, error: "", abort: () => {} };
  uploads.push(up);

  try {
    const res: any = await mediaApi.uploadTicket({
      fileName: file.name,
      // 传到当前正在浏览的目录下，未过滤时落在根
      dir: prefix.value.trim(),
      contentType: file.type || "",
      size: file.size
    });
    const pre = res?.Data;
    if (!pre?.url) throw new Error(t("media.noTicket"));

    const { promise, abort } = presignPutUpload({
      url: pre.url,
      file,
      contentType: pre.contentType,
      onProgress: p => (up.percent = p)
    });
    up.abort = abort;
    await promise;

    // PUT 已落地，回写索引（大小 / ETag）；确认失败不回滚文件，只提示，
    // 后面点“同步存储”会把这条补登记
    try {
      await mediaApi.confirm(pre.key);
    } catch {
      ElMessage.warning(t("media.confirmFailed", { name: file.name }));
    }

    up.done = true;
    up.percent = 100;
    ElMessage.success(t("media.uploadSuccess", { name: file.name }));
    // 新对象按 key 排序可能不在当前页，统一回第一页重取
    pg.page = 1;
    await loadData();
  } catch (err: any) {
    up.error = err?.message || t("media.uploadFailed");
    ElMessage.error(up.error);
  }
}

async function handlePreview(row: any) {
  const kind = previewKind(row.contentType);
  if (kind === "none") {
    await handleDownload(row);
    return;
  }
  preview.visible = true;
  preview.loading = true;
  preview.kind = kind as any;
  preview.name = row.name;
  preview.key = row.key;
  preview.url = "";
  try {
    // 预览也走 download（没有单独的预览地址接口）：后端鉴权 + 存在性校验后 302，
    // XHR 跟随拿到字节，object URL 交给 <img>/<video>/<iframe> 渲染
    const blob = await mediaApi.download(row.key);
    preview.url = URL.createObjectURL(blob);
  } catch {
    preview.visible = false;
  } finally {
    preview.loading = false;
  }
}

function clearPreview() {
  // Blob 地址要显式释放，否则预览过的文件会一直占着内存
  if (preview.url.startsWith("blob:")) URL.revokeObjectURL(preview.url);
  preview.url = "";
  preview.key = "";
  preview.kind = "none";
  preview.name = "";
}

async function handleDownload(row: any) {
  await saveDownload(row.key, row.name);
}

function downloadCurrent() {
  if (!preview.key) return;
  saveDownload(preview.key, preview.name);
}

// saveDownload 统一走带令牌 XHR：后端校验权限与存在性后 302 到存储，
// 拿到 Blob 再 createObjectURL 触发另存为。不用 iframe 导航——导航带不了
// F-User-accountToken，而 Cookie 这条隐式通道已在前后端一并移除。
async function saveDownload(key: string, fileName?: string) {
  try {
    const blob = await mediaApi.download(key);
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = fileName || key.split("/").pop() || "download";
    a.rel = "noopener";
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    // 立即 revoke 在部分浏览器会中断写入，留一个 tick
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  } catch {
    /* 拦截器已提示 */
  }
}

async function handleDel(row: any) {
  // 删除目录会递归删掉其中的全部文件，文案必须说清楚
  const msg = row.isDir ? t("media.delDirConfirm", { name: row.name }) : t("media.delConfirm", { name: row.name });
  try {
    await ElMessageBox.confirm(msg, t("common.warning"), {
      type: "warning",
      confirmButtonText: t("common.confirm"),
      cancelButtonText: t("common.cancel")
    });
  } catch {
    return;
  }
  await doDel([row.key]);
}

async function handleBatchDel() {
  if (!selection.value.length) {
    ElMessage.warning(t("media.noSelection"));
    return;
  }
  const keys = selection.value.map(r => r.key);
  const hasDir = selection.value.some(r => r.isDir);
  // 选中项含目录时，目录里的文件会一并被删，提示要比纯文件更重
  const msg = hasDir
    ? t("media.batchDelDirConfirm", { n: keys.length })
    : t("media.batchDelConfirm", { n: keys.length });
  try {
    await ElMessageBox.confirm(msg, t("common.warning"), {
      type: "warning",
      confirmButtonText: t("common.confirm"),
      cancelButtonText: t("common.cancel")
    });
  } catch {
    return;
  }
  await doDel(keys);
}

// doDel 删除后按后端逐条结果反馈：部分失败时明确列出失败原因，不让用户以为全删了
async function doDel(keys: string[]) {
  try {
    const res: any = await mediaApi.del(keys);
    const data = res?.Data || {};
    const failed = data.failed || [];
    if (failed.length) {
      ElMessage.warning(t("media.partialFailed", { n: failed.length, reason: failed[0]?.error || "" }));
    } else {
      ElMessage.success(t("common.deleteSuccess"));
    }
    selection.value = [];
    // 删完当前页可能空掉，往前收一页
    if (keys.length >= rows.value.length && pg.page > 1) pg.page -= 1;
    // 删掉目录后左侧树里的节点也要消失
    treeKey.value += 1;
    await loadData();
  } catch {
    /* 拦截器已提示 */
  }
}

onMounted(() => {
  if (canQuery.value) loadData();
});
</script>

<style lang="scss" scoped>
.media-page {
  padding: 12px;

  .media-layout {
    display: flex;
    gap: 12px;
    align-items: flex-start;
  }

  .tree-col {
    flex: 0 0 260px;
    width: 260px;
  }

  .main-col {
    flex: 1 1 auto;
    min-width: 0;
  }

  .tree-card {
    :deep(.el-card__body) {
      padding-top: 8px;
    }

    .card-header {
      display: flex;
      gap: 8px;
      align-items: center;
      justify-content: space-between;
    }

    .card-title {
      font-size: 15px;
      font-weight: 600;
    }
  }

  .tree-box {
    height: calc(100vh - 300px);
    min-height: 240px;

    :deep(.el-scrollbar__wrap) {
      height: 100%;
    }
  }

  .tree-node {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .tree-node--root .node-label {
    font-weight: 600;
  }

  .node-icon {
    color: var(--el-color-primary);
  }

  .node-label {
    overflow: hidden;
    text-overflow: ellipsis;
    font-size: 14px;
    white-space: nowrap;
  }

  .page-toolbar {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 12px;

    .toolbar-left,
    .toolbar-right {
      display: flex;
      gap: 8px;
      align-items: center;
    }

    .toolbar-icon {
      font-size: 18px;
    }

    .toolbar-title {
      font-size: 15px;
      font-weight: 600;
    }

    .search-input {
      width: 240px;
    }
  }

  .page-tip {
    margin-bottom: 12px;
  }

  .media-crumbs {
    display: flex;
    gap: 10px;
    align-items: center;
    margin-bottom: 12px;

    .crumb-current {
      font-weight: 600;
    }
  }

  .upload-zone {
    margin-bottom: 12px;

    .upload-icon {
      font-size: 42px;
      color: var(--el-text-color-secondary);
    }

    .upload-text {
      margin-top: 8px;
      font-size: 13px;

      .upload-limit {
        margin-left: 8px;
        color: var(--el-text-color-secondary);
      }
    }
  }

  .uploading-list {
    padding: 8px 12px;
    margin-bottom: 12px;
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 6px;

    .uploading-item {
      display: flex;
      gap: 12px;
      align-items: center;
      padding: 4px 0;
    }

    .uploading-name {
      width: 200px;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }

    .uploading-bar {
      flex: 1;
    }

    .uploading-hint {
      font-size: 12px;
      color: var(--el-text-color-secondary);
    }
  }

  .file-name {
    display: inline-flex;
    gap: 6px;
    align-items: center;

    .file-icon {
      color: var(--el-text-color-secondary);
    }
  }

  .text-muted {
    color: var(--el-text-color-secondary);
  }

  .op-btns {
    display: flex;
    gap: 6px;
    justify-content: center;
  }

  .data-table {
    margin-bottom: 12px;
  }

  .page-pagination {
    justify-content: flex-end;
  }

  .preview-body {
    min-height: 200px;

    .preview-image {
      max-width: 100%;
      max-height: 60vh;
      margin: auto;
      display: block;
    }

    .preview-video {
      width: 100%;
      max-height: 60vh;
    }

    .preview-audio {
      width: 100%;
    }

    .preview-frame {
      width: 100%;
      height: 60vh;
      border: none;
    }
  }

  /* 窄屏回单列：表格列多，双列会把表格挤成横向滚动，树改成顶部小块面板 */
  @media (max-width: 1400px) {
    .media-layout {
      flex-direction: column;
    }

    .tree-col {
      width: 100%;
      flex-basis: auto;
    }

    .tree-box {
      height: auto;
      max-height: 260px;
      min-height: 120px;
    }
  }
}
</style>

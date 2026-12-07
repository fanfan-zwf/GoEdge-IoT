<script setup lang="ts">
import { ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { ElMessage } from "element-plus";
import { Search, Folder, Document } from "@element-plus/icons-vue";
import { collectorPool } from "@/utils/collectorPool";
import type { ScadaCollectorOption } from "@/api/config";
import { buildScadaTag } from "@/utils/scadaTag";
import type { ScadaPickedPoint } from "@/utils/scadaTag";

/**
 * 采集器点位选择器。
 *
 * 数据来源不是 Core（Core 没有 tagtree/point 路由），而是"选一台采集器 →
 * 经 collectorPool 用 Core 代持的短令牌直连该采集器"读驱动/点位。
 * 令牌缓存、401 强制重取都在 collectorPool 里，本组件不碰任何凭据。
 *
 * 回传的 `tag` 是规范形态 `[采集器]裸tag`：绑定/事件直接用它，
 * 运行期不再靠外部元数据反查归属；`remoteTag` 是采集器裸 tag，落 binding.points 的元信息用。
 * dataType/accessMode 由采集器的 Value_Type/RW_Cancel 码值映射成 Core 的口径。
 */

/** 采集器 tag_tree 节点（Tag_Tree_node_type 的 JSON 口径） */
interface TreeNode {
  id: number;
  name: string;
  path: string;
  nodeType: number;
  hasChildren: number;
  pointId?: number;
}

/** 采集器点位行（Point_Config_type 无 json tag，字段名沿用 Go 导出名） */
interface PointRow {
  Id: number;
  Drive_Id?: number;
  Tag: string;
  Description?: string;
  Config?: string;
  Value_Type?: number;
  RW_Cancel?: number;
  [key: string]: any;
}

/** 采集器驱动行（Drive_Config_type） */
interface DriveRow {
  Id: number;
  Type?: string;
  Name?: string;
  Points_Length?: number;
  [key: string]: any;
}

const props = withDefaults(
  defineProps<{
    visible: boolean;
    /** 是否多选（画面点位库回填恒为多选，绑定面板传 false） */
    multiple?: boolean;
    /** 打开时默认选中的采集器（一般传上一次选点用的采集器） */
    defaultCollectorId?: string;
  }>(),
  {
    multiple: true,
    defaultCollectorId: ""
  }
);

const emit = defineEmits<{
  (e: "update:visible", val: boolean): void;
  (e: "confirm", points: ScadaPickedPoint[]): void;
}>();

const { t } = useI18n();

// 采集器 Value_Type 码 → 类型名（列表展示用细粒度）
const VALUE_TYPE_NAMES = [
  "",
  "bool",
  "int8",
  "uint8",
  "int16",
  "uint16",
  "int32",
  "uint32",
  "int64",
  "uint64",
  "int",
  "uint",
  "float32",
  "float64",
  "float",
  "string"
];

// 采集器 RW_Cancel 码 → Core accessMode：2=只读 3=只写 4=读写，其余（含 1=禁止）按只读兜底
function mapAccessMode(code?: number): string {
  if (code === 3) return "write";
  if (code === 4) return "readwrite";
  return "read";
}

/** 列表展示用：保留 int32/float64 这类采集器原始粒度 */
function valueTypeName(code?: number): string {
  return code && code > 0 && code < VALUE_TYPE_NAMES.length ? VALUE_TYPE_NAMES[code] : "";
}

/**
 * 回传用：归一成 Core 的粗粒度类型（int/float/bool/string）。
 * binding.points 的 dataType 只认这四类，int32/float64 等细粒度在这里就丢掉，
 * 避免落库后回读类型与本地不一致。
 */
function mapDataType(code?: number): string {
  const name = valueTypeName(code);
  if (!name) return "";
  if (name === "bool" || name === "string") return name;
  return name.startsWith("int") || name.startsWith("uint") ? "int" : "float";
}

// ---- 采集器列表 ----
const collectors = ref<ScadaCollectorOption[]>([]);
const collectorId = ref("");

// ---- 驱动列表（选驱动 → 按 driveId 拉点位，与左树互斥） ----
const drives = ref<DriveRow[]>([]);
/** 0 = 全部驱动：只做过滤，不主动拉列表（避免一次刷出上万行） */
const driveId = ref(0);

// ---- 左树 ----
const treeKey = ref(0);
const treeProps = {
  label: "name",
  isLeaf: (data: TreeNode) => data.hasChildren !== 1
};

const loadNode = async (node: any, resolve: (data: TreeNode[]) => void) => {
  if (!collectorId.value) {
    resolve([]);
    return;
  }
  const tagPath = node.level === 0 ? "" : node.data.path;
  try {
    const { folders, files } = await collectorPool.listTagTree(collectorId.value, tagPath);
    const merged = new Map<number, TreeNode>();
    for (const n of [...folders, ...files] as TreeNode[]) merged.set(n.id, n);
    resolve([...merged.values()]);
  } catch (e: any) {
    ElMessage.error(e?.message || t("pointSelector.loadTreeFailed"));
    resolve([]);
  }
};

const activeTreePath = ref("");

const handleTreeNodeClick = async (data: TreeNode) => {
  activeTreePath.value = activeTreePath.value === data.path ? "" : data.path;
  await loadPointsByTree();
};

// ---- 右侧列表（树联动 / 搜索二选一，搜索优先） ----
const searchKeyword = ref("");
const loading = ref(false);
const pointList = ref<PointRow[]>([]);

const loadPointsByTree = async () => {
  searchKeyword.value = "";
  driveId.value = 0;
  if (!activeTreePath.value || !collectorId.value) {
    pointList.value = [];
    return;
  }
  loading.value = true;
  try {
    pointList.value = await collectorPool.listPointsUnderPath(collectorId.value, activeTreePath.value);
  } catch (e: any) {
    ElMessage.error(e?.message || t("pointSelector.loadPointsFailed"));
    pointList.value = [];
  } finally {
    loading.value = false;
  }
};

/** 选驱动：清掉树路径与搜索词，列表改按 driveId 拉取 */
const loadPointsByDrive = async () => {
  if (!driveId.value || !collectorId.value) {
    pointList.value = [];
    return;
  }
  activeTreePath.value = "";
  searchKeyword.value = "";
  loading.value = true;
  try {
    pointList.value = await collectorPool.queryPoints(collectorId.value, [driveId.value]);
  } catch (e: any) {
    ElMessage.error(e?.message || t("pointSelector.loadPointsFailed"));
    pointList.value = [];
  } finally {
    loading.value = false;
  }
};

const handleDriveChange = async (value: number) => {
  if (value) await loadPointsByDrive();
  else pointList.value = [];
};

const handleSearch = async () => {
  const kw = searchKeyword.value.trim();
  if (!kw || !collectorId.value) {
    pointList.value = [];
    return;
  }
  activeTreePath.value = "";
  driveId.value = 0;
  loading.value = true;
  try {
    pointList.value = await collectorPool.searchPoints(collectorId.value, kw);
  } catch (e: any) {
    ElMessage.error(e?.message || t("pointSelector.searchFailed"));
    pointList.value = [];
  } finally {
    loading.value = false;
  }
};

// ---- 选择 ----
const selectedPoints = ref<PointRow[]>([]);

const isPointSelected = (row: PointRow) => selectedPoints.value.some(p => p.Tag === row.Tag);

const toggleSelect = (row: PointRow) => {
  if (props.multiple) {
    const idx = selectedPoints.value.findIndex(p => p.Tag === row.Tag);
    if (idx >= 0) selectedPoints.value.splice(idx, 1);
    else selectedPoints.value.push(row);
  } else {
    selectedPoints.value = [row];
  }
};

const removeSelected = (tag: string) => {
  selectedPoints.value = selectedPoints.value.filter(p => p.Tag !== tag);
};

// ---- 采集器切换：换实例即清空树/驱动/列表/已选，避免跨采集器的点位混在一起 ----
watch(collectorId, async (next, prev) => {
  activeTreePath.value = "";
  searchKeyword.value = "";
  pointList.value = [];
  selectedPoints.value = [];
  drives.value = [];
  driveId.value = 0;
  treeKey.value += 1;
  if (!next) return;
  try {
    drives.value = await collectorPool.listDrives(next);
  } catch {
    drives.value = []; // 无权或无驱动：下拉给出提示，不影响左树
  }
  if (prev !== undefined) treeKey.value += 1;
});

// ---- 打开对话框：拉采集器列表并定位默认实例 ----
watch(
  () => props.visible,
  async val => {
    if (!val) return;
    pointList.value = [];
    selectedPoints.value = [];
    activeTreePath.value = "";
    searchKeyword.value = "";
    if (!collectors.value.length) {
      try {
        collectors.value = await collectorPool.collectors();
      } catch {
        collectors.value = [];
      }
    }
    if (!collectors.value.length) {
      collectorId.value = "";
      ElMessage.warning(t("pointSelector.noCollectorHint"));
      return;
    }
    collectorId.value =
      collectors.value.find(c => c.id === props.defaultCollectorId)?.id ?? collectors.value[0].id;
    treeKey.value += 1;
  }
);

// ---- 确认 / 关闭 ----
const handleConfirm = () => {
  const out: ScadaPickedPoint[] = selectedPoints.value.map(p => ({
    tag: buildScadaTag(collectorId.value, p.Tag),
    remoteTag: p.Tag,
    name: (p.Description || p.Config || "").trim(),
    unit: "",
    dataType: mapDataType(p.Value_Type),
    accessMode: mapAccessMode(p.RW_Cancel),
    collectorId: collectorId.value
  }));
  emit("confirm", out);
  close();
};

const close = () => emit("update:visible", false);

const pointLabel = (p: PointRow) => p.Tag || p.Config || `#${p.Id}`;

/** 驱动下拉的显示名：采集器里 Type 是协议、Name 是驱动名（一般等于 tag 路径中间段） */
const driveLabel = (d: DriveRow) =>
  [d.Name || `#${d.Id}`, d.Type, typeof d.Points_Length === "number" ? `${d.Points_Length} 点` : ""]
    .filter(Boolean)
    .join(" · ");
</script>

<template>
  <el-dialog
    :model-value="visible"
    :title="t('pointSelector.title')"
    width="820px"
    destroy-on-close
    @update:model-value="emit('update:visible', $event)"
    @close="close"
  >
    <!-- 顶部：先选采集器，再选驱动；树/搜索都打在它身上 -->
    <div class="ps-collector">
      <span class="ps-collector-label">{{ t("pointSelector.collectorPick") }}</span>
      <el-select
        v-model="collectorId"
        :placeholder="t('pointSelector.noCollectorHint')"
        class="ps-collector-select"
        :disabled="!collectors.length"
      >
        <el-option v-for="c in collectors" :key="c.id" :label="`${c.name || c.id}（${c.id}）`" :value="c.id" />
      </el-select>
      <span class="ps-collector-label">{{ t("pointSelector.drivePick") }}</span>
      <el-select
        v-model="driveId"
        :placeholder="t('pointSelector.driveAll')"
        class="ps-drive-select"
        :disabled="!collectorId || drives.length === 0"
        filterable
        @change="handleDriveChange"
      >
        <el-option :label="t('pointSelector.driveAll')" :value="0" />
        <el-option
          v-for="d in drives"
          :key="d.Id"
          :label="driveLabel(d)"
          :value="d.Id"
        />
      </el-select>
    </div>

    <div class="ps-layout">
      <!-- 左侧：tag 路径树 -->
      <div class="ps-tree">
        <el-scrollbar height="360px">
          <el-tree
            :key="treeKey"
            :load="loadNode"
            lazy
            node-key="id"
            :props="treeProps"
            highlight-current
            :expand-on-click-node="false"
            @node-click="handleTreeNodeClick"
          >
            <template #default="{ data }">
              <span class="tree-node">
                <el-icon class="node-icon">
                  <Folder v-if="data.nodeType !== 2" />
                  <Document v-else />
                </el-icon>
                <span class="node-label">{{ data.name }}</span>
              </span>
            </template>
          </el-tree>
        </el-scrollbar>
      </div>

      <!-- 右侧：搜索 + 列表 -->
      <div class="ps-list">
        <div class="ps-search">
          <el-input
            v-model="searchKeyword"
            :placeholder="t('pointSelector.searchPlaceholder')"
            clearable
            :disabled="!collectorId"
            @keyup.enter="handleSearch"
          >
            <template #prefix>
              <el-icon><Search /></el-icon>
            </template>
          </el-input>
          <el-button type="primary" :disabled="!collectorId" @click="handleSearch">
            {{ t("common.search") }}
          </el-button>
        </div>

        <el-scrollbar v-loading="loading" height="310px" class="ps-table-wrap">
          <div v-if="pointList.length === 0" class="ps-empty">
            {{ collectorId ? t("pointSelector.emptyHint") : t("pointSelector.noCollectorHint") }}
          </div>
          <div
            v-for="row in pointList"
            :key="row.Tag"
            :class="['ps-item', { 'is-selected': isPointSelected(row) }]"
            @click="toggleSelect(row)"
          >
            <el-checkbox
              v-if="multiple"
              :model-value="isPointSelected(row)"
              @click.stop
              @change="toggleSelect(row)"
            />
            <el-radio v-else :model-value="selectedPoints[0]?.Tag" :value="row.Tag" @click.stop="toggleSelect(row)">
              <span />
            </el-radio>
            <span class="ps-item-label">{{ pointLabel(row) }}</span>
            <span v-if="valueTypeName(row.Value_Type)" class="ps-item-type">{{ valueTypeName(row.Value_Type) }}</span>
          </div>
        </el-scrollbar>
      </div>
    </div>

    <!-- 已选区域 -->
    <div v-if="selectedPoints.length > 0" class="ps-selected">
      <span class="ps-selected-label">{{ t("pointSelector.selected") }} ({{ selectedPoints.length }}):</span>
      <el-tag
        v-for="p in selectedPoints"
        :key="p.Tag"
        closable
        size="small"
        class="ps-selected-tag"
        @close="removeSelected(p.Tag)"
      >
        {{ p.Tag }}
      </el-tag>
    </div>

    <template #footer>
      <el-button @click="close">{{ t("common.cancel") }}</el-button>
      <el-button type="primary" :disabled="selectedPoints.length === 0" @click="handleConfirm">
        {{ t("common.confirm") }}
      </el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.ps-collector {
  display: flex;
  gap: 8px;
  align-items: center;
  margin-bottom: 12px;
}

.ps-collector-label {
  font-size: 13px;
  color: var(--el-text-color-regular);
}

.ps-collector-select {
  width: 240px;
}

.ps-drive-select {
  width: 200px;
}

.ps-layout {
  display: flex;
  gap: 12px;
}

.ps-tree {
  flex-shrink: 0;
  width: 240px;
  border: 1px solid var(--el-border-color);
  border-radius: 4px;
}

.ps-list {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}

.ps-search {
  display: flex;
  gap: 8px;
  margin-bottom: 8px;
}

.ps-table-wrap {
  border: 1px solid var(--el-border-color);
  border-radius: 4px;
}

.ps-empty {
  padding: 24px;
  font-size: 13px;
  color: var(--el-text-color-secondary);
  text-align: center;
}

.ps-item {
  display: flex;
  gap: 8px;
  align-items: center;
  padding: 6px 12px;
  cursor: pointer;
  transition: background 0.15s;
}

.ps-item:hover {
  background: var(--el-fill-color-light);
}

.ps-item.is-selected {
  color: var(--el-color-primary);
  background: var(--el-color-primary-light-9);
}

.ps-item-label {
  flex: 1;
  min-width: 0;
  font-size: 13px;
  color: var(--el-text-color-primary);
}

.ps-item.is-selected .ps-item-label {
  color: var(--el-color-primary);
}

.ps-item-type {
  flex-shrink: 0;
  padding: 0 6px;
  font-size: 12px;
  color: var(--el-text-color-secondary);
  background: var(--el-fill-color-light);
  border-radius: 3px;
}

.ps-selected {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  align-items: center;
  padding-top: 10px;
  margin-top: 10px;
  border-top: 1px dashed var(--el-border-color-lighter);
}

.ps-selected-label {
  font-size: 13px;
  color: var(--el-text-color-regular);
}

.ps-selected-tag {
  max-width: 200px;
  overflow: hidden;
  text-overflow: ellipsis;
}

.tree-node {
  display: flex;
  align-items: center;
  font-size: 13px;
}

.node-icon {
  margin-right: 4px;
}
</style>

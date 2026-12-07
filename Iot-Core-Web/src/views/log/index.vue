<template>
  <div class="log-page">
    <el-card class="box-card" shadow="never">
      <div class="page-toolbar">
        <div class="toolbar-left">
          <el-icon class="toolbar-icon"><component :is="DocumentIcon" /></el-icon>
          <span class="toolbar-title">{{ t("menus.pureOperationLog") }}</span>
          <el-tag type="info" round size="small" class="ml-2">{{ t("log.total") }}: {{ total }}</el-tag>
        </div>
        <div class="toolbar-right">
          <el-button :icon="Refresh" circle @click="loadData" />
          <el-button
            v-perms="'config:log:del'"
            type="danger"
            plain
            :icon="DeleteIcon"
            :disabled="selected.length === 0"
            @click="handleBatchDel"
          >
            {{ t("log.batchDel") }}{{ selected.length ? ` (${selected.length})` : "" }}
          </el-button>
        </div>
      </div>

      <el-alert :title="t('log.pageTip')" type="info" :closable="false" class="page-tip" show-icon />

      <div class="filter-bar">
        <el-select
          v-model="filters.types"
          multiple
          collapse-tags
          collapse-tags-tooltip
          clearable
          :placeholder="t('log.typeFilter')"
          class="filter-item"
        >
          <el-option v-for="opt in typeOptions" :key="opt.value" :label="opt.label" :value="opt.value" />
        </el-select>
        <el-select
          v-model="filters.operates"
          multiple
          collapse-tags
          collapse-tags-tooltip
          clearable
          :placeholder="t('log.operateFilter')"
          class="filter-item"
        >
          <el-option v-for="opt in operateOptions" :key="opt.value" :label="opt.label" :value="opt.value" />
        </el-select>
        <el-input
          v-model="filters.keyword"
          :placeholder="t('log.keywordPlaceholder')"
          :prefix-icon="SearchIcon"
          clearable
          class="filter-item filter-keyword"
          @keyup.enter="handleSearch"
        />
        <el-date-picker
          v-model="timeRange"
          type="datetimerange"
          value-format="YYYY-MM-DD HH:mm:ss"
          :start-placeholder="t('log.startPlaceholder')"
          :end-placeholder="t('log.endPlaceholder')"
          class="filter-item filter-time"
        />
        <el-button type="primary" :icon="SearchIcon" @click="handleSearch">{{ t("log.search") }}</el-button>
        <el-button :icon="RefreshLeft" @click="handleReset">{{ t("log.reset") }}</el-button>
      </div>

      <el-table
        v-loading="loading"
        :data="rows"
        border
        stripe
        highlight-current-row
        class="data-table"
        @selection-change="onSelectionChange"
      >
        <el-table-column type="selection" width="46" align="center" />
        <el-table-column prop="id" label="ID" width="72" align="center" />
        <el-table-column :label="t('log.time')" width="170" align="center">
          <template #default="scope">{{ formatTime(scope.row.create_time) }}</template>
        </el-table-column>
        <el-table-column :label="t('log.type')" width="110" align="center">
          <template #default="scope">
            <el-tag size="small" effect="light">{{ scope.row.type_name || scope.row.type }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('log.operate')" width="90" align="center">
          <template #default="scope">
            <el-tag size="small" :type="operateTag(scope.row.operate)" effect="plain">
              {{ scope.row.operate_name || scope.row.operate }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="operator" :label="t('log.operator')" width="120" align="center" show-overflow-tooltip />
        <el-table-column prop="ip" :label="t('log.ip')" width="130" align="center" />
        <el-table-column prop="channel" :label="t('log.channel')" width="90" align="center" />
        <el-table-column :label="t('log.content')" min-width="240" show-overflow-tooltip>
          <template #default="scope">
            <span class="content-preview">{{ summarize(scope.row.content) }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('common.operation')" width="130" align="center" fixed="right">
          <template #default="scope">
            <div class="op-btns">
              <el-button link type="primary" size="small" @click="openDetail(scope.row as LogRow)">{{ t("log.detail") }}</el-button>
              <el-button v-perms="'config:log:del'" link type="danger" size="small" @click="handleDel(scope.row as LogRow)">
                {{ t("log.del") }}
              </el-button>
            </div>
          </template>
        </el-table-column>
        <template #empty>
          <el-empty :description="t('log.noData')" />
        </template>
      </el-table>

      <el-pagination
        v-model:current-page="pg.page"
        v-model:page-size="pg.pageSize"
        :total="total"
        :page-sizes="[10, 20, 50, 100]"
        layout="total, sizes, prev, pager, next, jumper"
        class="page-pagination"
        @current-change="loadData"
        @size-change="onSizeChange"
      />
    </el-card>

    <el-dialog v-model="detailVisible" :title="t('log.detailTitle')" width="760px">
      <template v-if="detailRow">
        <el-descriptions :column="2" border size="small" :title="t('log.basic')">
          <el-descriptions-item label="ID">{{ detailRow.id }}</el-descriptions-item>
          <el-descriptions-item :label="t('log.time')">{{ formatTime(detailRow.create_time) }}</el-descriptions-item>
          <el-descriptions-item :label="t('log.type')">{{ detailRow.type_name || detailRow.type }}</el-descriptions-item>
          <el-descriptions-item :label="t('log.operate')">{{ detailRow.operate_name || detailRow.operate }}</el-descriptions-item>
          <el-descriptions-item :label="t('log.operator')">{{ detailRow.operator }}</el-descriptions-item>
          <el-descriptions-item :label="t('log.ip')">{{ detailRow.ip || "-" }}</el-descriptions-item>
          <el-descriptions-item :label="t('log.channel')" :span="2">{{ detailRow.channel || "-" }}</el-descriptions-item>
        </el-descriptions>
        <div class="content-title">{{ t("log.content") }}</div>
        <pre class="content-json">{{ detailJson }}</pre>
      </template>
      <template #footer>
        <el-button @click="detailVisible = false">{{ t("log.close") }}</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { logApi } from "@/api/config";
import { ElMessage, ElMessageBox } from "element-plus";
import { computed, onMounted, reactive, ref } from "vue";
import { useI18n } from "vue-i18n";
import {
  Refresh,
  RefreshLeft,
  Search as SearchIcon,
  Delete as DeleteIcon,
  Document as DocumentIcon
} from "@element-plus/icons-vue";

const { t } = useI18n();
defineOptions({ name: "SystemLog" });

interface LogRow {
  id: number;
  type: string;
  type_name: string;
  operate: string;
  operate_name: string;
  operator: string;
  channel?: string;
  content: string;
  ip: string;
  create_time: string;
}

// 与后端 mysql.Log_Type / mysql.Log_Operate 的字符串常量一一对应
const TYPE_VALUES = ["all", "log", "account", "system", "media", "scada", "ezviz"];
const OPERATE_VALUES = ["add", "del", "update", "query", "login", "logout"];

const loading = ref(false);
const rows = ref<LogRow[]>([]);
const total = ref(0);
const selected = ref<LogRow[]>([]);

const typeOptions = computed(() => TYPE_VALUES.map(v => ({ value: v, label: t(`log.types.${v}`) })));
const operateOptions = computed(() => OPERATE_VALUES.map(v => ({ value: v, label: t(`log.operates.${v}`) })));

const filters = reactive({
  types: [] as string[],
  operates: [] as string[],
  keyword: ""
});
const timeRange = ref<[string, string] | null>(null);
const pg = reactive({ page: 1, pageSize: 20 });

const buildParams = () => {
  const params: Record<string, any> = {
    types: filters.types,
    operates: filters.operates,
    keyword: filters.keyword.trim(),
    page: pg.page,
    pageSize: pg.pageSize
  };
  if (timeRange.value && timeRange.value.length === 2) {
    params.start = timeRange.value[0];
    params.end = timeRange.value[1];
  }
  return params;
};

const loadData = async () => {
  loading.value = true;
  try {
    const params = buildParams();
    const [listRes, countRes]: any[] = await Promise.all([
      logApi.query(params),
      logApi.count({ ...params, page: 0, pageSize: 0 })
    ]);
    rows.value = listRes?.Data || [];
    total.value = countRes?.Data || 0;
  } finally {
    loading.value = false;
  }
};

const handleSearch = () => {
  pg.page = 1;
  loadData();
};

const handleReset = () => {
  filters.types = [];
  filters.operates = [];
  filters.keyword = "";
  timeRange.value = null;
  pg.page = 1;
  loadData();
};

const onSizeChange = () => {
  pg.page = 1;
  loadData();
};

const onSelectionChange = (list: LogRow[]) => {
  selected.value = list;
};

const formatTime = (value?: string) => {
  if (!value) return "";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return value;
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
};

const operateTag = (op: string) => {
  if (op === "del") return "danger";
  if (op === "add") return "success";
  if (op === "update") return "warning";
  return "info";
};

// 列表摘要优先展示业务详情（Content.detail），没有则截断整段 JSON
const summarize = (content: string) => {
  if (!content) return "";
  const clip = (s: string) => (s.length > 140 ? `${s.slice(0, 140)}…` : s);
  try {
    const parsed = JSON.parse(content);
    const detail = parsed?.detail;
    if (detail !== undefined && detail !== null) {
      return clip(typeof detail === "string" ? detail : JSON.stringify(detail));
    }
  } catch {
    /* 非 JSON 原样截断 */
  }
  return clip(content);
};

const detailVisible = ref(false);
const detailRow = ref<LogRow | null>(null);
const detailJson = computed(() => {
  const content = detailRow.value?.content || "";
  try {
    return JSON.stringify(JSON.parse(content), null, 2);
  } catch {
    return content || "-";
  }
});

const openDetail = (row: LogRow) => {
  detailRow.value = row;
  detailVisible.value = true;
};

const handleDel = async (row: LogRow) => {
  try {
    await ElMessageBox.confirm(t("log.delConfirm"), t("log.detailTitle"), { type: "warning" });
  } catch {
    return;
  }
  try {
    await logApi.del([row.id]);
    ElMessage.success(t("log.delSuccess"));
    await loadData();
  } catch {
    /* 拦截器已提示 */
  }
};

const handleBatchDel = async () => {
  if (selected.value.length === 0) return;
  try {
    await ElMessageBox.confirm(t("log.batchDelConfirm", { n: selected.value.length }), t("log.detailTitle"), {
      type: "warning"
    });
  } catch {
    return;
  }
  try {
    await logApi.del(selected.value.map(r => r.id));
    ElMessage.success(t("log.delSuccess"));
    await loadData();
  } catch {
    /* 拦截器已提示 */
  }
};

onMounted(loadData);
</script>

<style lang="scss" scoped>
.log-page {
  padding: 12px;
}

.page-toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;

  .toolbar-left {
    display: flex;
    align-items: center;

    .toolbar-icon {
      margin-right: 8px;
      font-size: 20px;
      color: var(--el-color-primary);
    }

    .toolbar-title {
      font-size: 16px;
      font-weight: 600;
    }
  }

  .toolbar-right {
    display: flex;
    gap: 8px;
    align-items: center;
  }
}

.page-tip {
  margin-bottom: 12px;
}

.filter-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
  margin-bottom: 12px;

  .filter-item {
    width: 180px;
  }

  .filter-keyword {
    width: 220px;
  }

  .filter-time {
    width: 360px;
  }
}

.data-table {
  width: 100%;
}

.content-preview {
  color: var(--el-text-color-regular);
}

.op-btns {
  display: flex;
  flex-wrap: nowrap;
  gap: 8px;
  align-items: center;
  justify-content: center;
  white-space: nowrap;

  :deep(.el-button + .el-button) {
    margin-left: 0;
  }
}

.page-pagination {
  justify-content: flex-end;
  margin-top: 14px;
}

.content-title {
  margin: 14px 0 8px;
  font-size: 14px;
  font-weight: 600;
}

.content-json {
  max-height: 360px;
  padding: 12px;
  overflow: auto;
  font-family: Menlo, Consolas, monospace;
  font-size: 12px;
  line-height: 1.6;
  color: var(--el-text-color-primary);
  white-space: pre-wrap;
  word-break: break-all;
  background: var(--el-fill-color-light);
  border-radius: 6px;
}

.ml-2 {
  margin-left: 8px;
}
</style>

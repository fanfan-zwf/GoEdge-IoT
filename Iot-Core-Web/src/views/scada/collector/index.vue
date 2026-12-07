<!--
  日期 2026-11-26
  作者：范范zwf
  作用：【采集器管理】采集器实例列表页：增删改查、启停、测试连接
-->
<template>
  <!-- 采集器实例管理页根容器 -->
  <div class="scada-page">
    <!-- 主体卡片：顶部工具栏 + 提示条 + 数据表 + 分页 -->
    <el-card shadow="never" class="box-card">
      <!-- 工具栏：左侧标题/总数，右侧搜索/状态筛选/刷新/新增/批量删除 -->
      <div class="page-toolbar">
        <div class="toolbar-left">
          <!-- 页面标题图标与文字 -->
          <el-icon class="toolbar-icon">
            <Connection />
          </el-icon>
          <span class="toolbar-title">{{ t("menus.pureScadaCollector") }}</span>
          <!-- 当前筛选条件下的采集器总数 -->
          <el-tag type="info" round size="small">{{ t("common.total") }}: {{ total }}</el-tag>
        </div>
        <div class="toolbar-right">
          <!-- 关键字搜索：按采集器编码/名称模糊匹配，回车或清空即查询 -->
          <el-input v-model="query.keyword" :placeholder="t('scada.collectorKeyword')" :prefix-icon="Search" clearable
            class="search-input" @keyup.enter="onFilterChange" @clear="onFilterChange" />
          <!-- 状态筛选：0=全部，1=启用，2=禁用；切换即查询 -->
          <el-select v-model="query.status" class="status-select" @change="onFilterChange">
            <el-option :label="t('scada.statusAll')" :value="0" />
            <el-option :label="t('scada.statusEnabled')" :value="1" />
            <el-option :label="t('scada.statusDisabled')" :value="2" />
          </el-select>
          <!-- 手动刷新当前列表 -->
          <el-button :icon="Refresh" circle @click="loadData" />
          <!-- 新增采集器实例（需 scada:collector:add 权限） -->
          <el-button v-perms="'scada:collector:add'" type="primary" :icon="Plus" @click="openAdd">
            {{ t("common.add") }}
          </el-button>
          <!-- 批量删除：未勾选任何行时禁用 -->
          <el-button v-perms="'scada:collector:del'" type="danger" :icon="Delete" :disabled="!selection.length"
            @click="handleBatchDel">
            {{ t("scada.batchDel") }}
          </el-button>
        </div>
      </div>

      <!-- 页面说明条：解释采集器与 Core 的 AK/SK 代持关系 -->
      <el-alert :title="t('scada.collectorTip')" type="info" :closable="false" show-icon class="page-tip" />

      <!-- 数据表：无查询权限时整表不渲染，改为显示无权限占位 -->
      <el-table v-if="canQuery" v-loading="loading" :data="rows" border stripe max-height="calc(100vh - 360px)"
        class="data-table" @selection-change="s => (selection = s)">
        <!-- 多选列：用于批量删除 -->
        <el-table-column type="selection" width="46" align="center" />
        <!-- 列：采集器标识（唯一，建后不可改，点位表靠它引用） -->
        <el-table-column :label="t('scada.collectorKey')" prop="collectorKey" min-width="150" sortable
          show-overflow-tooltip />
        <!-- 列：采集器显示名称 -->
        <el-table-column :label="t('scada.collectorName')" prop="name" min-width="140" show-overflow-tooltip />
        <!-- 列：采集器 HTTP 基础地址（Core 后台调用其接口用） -->
        <el-table-column :label="t('scada.baseUrl')" prop="baseUrl" min-width="200" show-overflow-tooltip />
        <!-- 列：采集器 WebSocket 地址（运行页订阅实时数据用） -->
        <el-table-column :label="t('scada.wsUrl')" prop="wsUrl" min-width="200" show-overflow-tooltip />
        <!-- 列：启用状态标签（启用绿 / 禁用灰） -->
        <el-table-column :label="t('scada.statusLabel')" width="100" align="center">
          <template #default="s">
            <el-tag :type="s.row.status === 1 ? 'success' : 'info'" size="small">
              {{ s.row.status === 1 ? t("scada.statusEnabled") : t("scada.statusDisabled") }}
            </el-tag>
          </template>
        </el-table-column>
        <!-- 列：备注 -->
        <el-table-column :label="t('scada.remark')" prop="remark" min-width="140" show-overflow-tooltip />
        <!-- 操作列（右侧固定）：编辑 / 删除 -->
        <el-table-column :label="t('common.operation')" width="150" align="center" fixed="right">
          <template #default="s">
            <div class="op-btns">
              <!-- 编辑当前采集器配置（密钥不回显） -->
              <el-button v-perms="'scada:collector:update'" size="small" type="primary" plain :icon="Edit"
                @click="openEdit(s.row)">
                {{ t("common.edit") }}
              </el-button>
              <!-- 删除单个采集器（仍被点位引用时后端会拒绝） -->
              <el-button v-perms="'scada:collector:del'" size="small" type="danger" plain :icon="Delete"
                @click="handleDel(s.row)">
                {{ t("common.del") }}
              </el-button>
            </div>
          </template>
        </el-table-column>
        <!-- 空数据占位 -->
        <template #empty>
          <el-empty :description="t('scada.noData')" />
        </template>
      </el-table>
      <el-empty v-else :description="t('scada.noQueryPerm')" />

      <!-- 分页器：翻页/切换每页条数重新加载 -->
      <el-pagination v-if="canQuery" v-model:current-page="pg.page" v-model:page-size="pg.pageSize" :total="total"
        :page-sizes="[10, 20, 50, 100]" layout="total, sizes, prev, pager, next, jumper" class="page-pagination"
        @size-change="onSizeChange" @current-change="loadData" />
    </el-card>

    <!-- 新增/编辑弹窗：一个表单两用，由 form.isEdit 区分标题与提交接口 -->
    <el-dialog v-model="form.visible" :title="form.title" width="620px" @closed="resetForm">
      <el-form ref="formRef" :model="form.data" :rules="rules" label-width="120px">
        <!-- 采集器标识：新建时手填，编辑时禁用 -->
        <el-form-item :label="t('scada.collectorKey')" prop="collectorKey">
          <!-- 标识既是 t_tag.collector_id 的引用目标又是令牌池 key 的一段，建成后不可改 -->
          <el-input v-model="form.data.collectorKey" :disabled="form.isEdit"
            :placeholder="t('scada.collectorKeyPlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('scada.collectorName')">
          <!-- 采集器显示名称，供列表与绑定面板选择时辨认 -->
          <el-input v-model="form.data.name" maxlength="128" />
        </el-form-item>
        <!-- Core 通过该 HTTP 地址向采集器请求令牌与点位数据 -->
        <el-form-item :label="t('scada.baseUrl')" prop="baseUrl">
          <el-input v-model="form.data.baseUrl" :placeholder="t('scada.baseUrlPlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('scada.wsUrl')">
          <!-- 留空时后端按 baseUrl 自动推导 http→ws / https→wss -->
          <el-input v-model="form.data.wsUrl" :placeholder="t('scada.wsUrlPlaceholder')" />
        </el-form-item>
        <!-- 凭据分区：AK/SK 用于向采集器换取短时访问令牌 -->
        <el-divider content-position="left">{{ t("scada.credentialSection") }}</el-divider>
        <el-form-item :label="t('scada.accessKey')" prop="accessKey">
          <el-input v-model="form.data.accessKey" :placeholder="t('scada.accessKeyPlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('scada.secretKey')" :prop="form.isEdit ? '' : 'secretKey'">
          <!-- 编辑留空=保持库中原值；密钥永不回显，列表也拿不到 -->
          <el-input v-model="form.data.secretKey" type="password" show-password
            :placeholder="form.isEdit ? t('scada.secretKeyKeepHint') : t('scada.secretKeyPlaceholder')" />
        </el-form-item>
        <!-- 令牌/TTL 参数一行三列：访问令牌有效期、刷新令牌有效期、请求超时 -->
        <el-row :gutter="12">
          <el-col :span="8">
            <el-form-item :label="t('scada.accessTtl')" label-width="90px">
              <el-input v-model="form.data.accessTtl" :placeholder="t('scada.accessTtlDefault')" />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item :label="t('scada.refreshTtl')" label-width="90px">
              <el-input v-model="form.data.refreshTtl" :placeholder="t('scada.refreshTtlDefault')" />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item :label="t('scada.timeout')" label-width="80px">
              <el-input v-model="form.data.timeout" :placeholder="t('scada.timeoutDefault')" />
            </el-form-item>
          </el-col>
        </el-row>
        <!-- 启用开关：1=启用，0=禁用（禁用后运行页不再向该采集器订阅） -->
        <el-form-item :label="t('scada.statusLabel')">
          <el-switch v-model="form.data.status" :active-value="1" :inactive-value="0" />
        </el-form-item>
        <el-form-item :label="t('scada.remark')">
          <!-- 备注：带字数统计，最多 255 字 -->
          <el-input v-model="form.data.remark" type="textarea" :rows="2" maxlength="255" show-word-limit />
        </el-form-item>
      </el-form>
      <template #footer>
        <!-- 测试连接：用当前表单值试换一次令牌，验证地址与 AK/SK 是否可用 -->
        <el-button :loading="form.testing" @click="handleTest">{{ t("scada.testConnection") }}</el-button>
        <el-button @click="form.visible = false">{{ t("common.cancel") }}</el-button>
        <el-button type="primary" :loading="form.saving" @click="submit">
          {{ t("common.confirm") }}
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { useI18n } from "vue-i18n";
import { ElMessage, ElMessageBox } from "element-plus";
import type { FormInstance, FormRules } from "element-plus";
import { Connection, Delete, Edit, Plus, Refresh, Search } from "@element-plus/icons-vue";
import { hasPerms } from "@/utils/auth";
import { scadaApi, type ScadaCollectorAdmin, type ScadaCollectorSavePayload } from "@/api/config";

defineOptions({ name: "ScadaCollector" });

const { t } = useI18n();

/* ---------------- 列表状态 ---------------- */
/** 表格 loading 开关 */
const loading = ref(false);
/** 当前页采集器数据 */
const rows = ref<ScadaCollectorAdmin[]>([]);
/** 总数（供分页与标题统计） */
const total = ref(0);
/** 表格勾选行，供批量删除使用 */
const selection = ref<ScadaCollectorAdmin[]>([]);
/** 分页参数 */
const pg = reactive({ page: 1, pageSize: 20 });
/** 筛选条件：关键字 + 状态（0=全部/1=启用/2=禁用） */
const query = reactive({ keyword: "", status: 0 });

/** 是否有查询权限：无权限时整表隐藏，避免发无用请求 */
const canQuery = computed(() => hasPerms("scada:collector:query"));

/** 表单数据类型：保存载荷 + 单独回显的 secretKey 字段 */
type CollectorForm = ScadaCollectorSavePayload & { secretKey: string };

/** 弹窗状态机：visible 开关、isEdit 区分新增/编辑、saving/testing 按钮 loading、title 标题、data 表单值 */
const form = reactive({
  visible: false,
  isEdit: false,
  saving: false,
  testing: false,
  title: "",
  data: emptyCollector()
});
/** 表单实例：用于触发校验与清空校验 */
const formRef = ref<FormInstance>();

/** 表单校验规则：标识/地址/AK 必填；新增时 secretKey 也必填（编辑留空表示不修改） */
const rules: FormRules = {
  collectorKey: [{ required: true, message: t("scada.collectorKeyRequired"), trigger: "blur" }],
  baseUrl: [{ required: true, message: t("scada.baseUrlRequired"), trigger: "blur" }],
  accessKey: [{ required: true, message: t("scada.accessKeyRequired"), trigger: "blur" }],
  secretKey: [{ required: true, message: t("scada.secretKeyRequired"), trigger: "blur" }]
};

/** 生成一份空表单默认值（默认启用） */
function emptyCollector(): CollectorForm {
  return {
    collectorKey: "",
    name: "",
    baseUrl: "",
    wsUrl: "",
    accessKey: "",
    secretKey: "",
    accessTtl: "",
    refreshTtl: "",
    timeout: "",
    status: 1,
    remark: ""
  };
}

/** 按当前筛选与分页拉取采集器列表 */
async function loadData() {
  loading.value = true;
  try {
    const res: any = await scadaApi.collector.query({
      keyword: query.keyword.trim(),
      status: query.status,
      page: pg.page,
      pageSize: pg.pageSize
    });
    rows.value = res?.Data?.list ?? [];
    total.value = res?.Data?.total ?? 0;
  } catch {
    /* 拦截器已按 Code 弹提示 */
    rows.value = [];
    total.value = 0;
  } finally {
    loading.value = false;
  }
}

/** 关键字/状态变化：回到第一页重新查询 */
function onFilterChange() {
  pg.page = 1;
  loadData();
}

/** 切换每页条数：回到第一页重新查询 */
function onSizeChange() {
  pg.page = 1;
  loadData();
}

/** 打开新增弹窗：重置为空表单 */
function openAdd() {
  form.isEdit = false;
  form.title = t("scada.collectorAdd");
  form.data = emptyCollector();
  form.visible = true;
}

// 表格插槽给的是 DefaultRow，与业务类型对不上；沿用 tag 页做法按 any 取行
/** 打开编辑弹窗：回填行数据，secretKey 故意留空（后端不回显密钥） */
function openEdit(row: any) {
  form.isEdit = true;
  form.title = `${t("scada.collectorEdit")} · ${row.collectorKey}`;
  // secret_key 列表里没有、也不回填：留空即保持原值
  form.data = {
    collectorKey: row.collectorKey,
    name: row.name ?? "",
    baseUrl: row.baseUrl ?? "",
    wsUrl: row.wsUrl ?? "",
    accessKey: row.accessKey ?? "",
    secretKey: "",
    accessTtl: row.accessTtl ?? "",
    refreshTtl: row.refreshTtl ?? "",
    timeout: row.timeout ?? "",
    status: row.status,
    remark: row.remark ?? ""
  };
  form.visible = true;
}

/** 弹窗关闭后：清空表单数据与校验状态 */
function resetForm() {
  form.data = emptyCollector();
  formRef.value?.clearValidate();
}

/** 把表单值组装成后端保存载荷（字符串字段做 trim） */
function buildPayload(): ScadaCollectorSavePayload {
  const d = form.data;
  return {
    collectorKey: d.collectorKey.trim(),
    name: d.name ?? "",
    baseUrl: d.baseUrl.trim(),
    wsUrl: d.wsUrl ?? "",
    accessKey: d.accessKey.trim(),
    secretKey: d.secretKey ?? "",
    accessTtl: d.accessTtl ?? "",
    refreshTtl: d.refreshTtl ?? "",
    timeout: d.timeout ?? "",
    status: d.status,
    remark: d.remark ?? ""
  };
}

/** 提交表单：先校验，再按 isEdit 调更新或新增，成功后关闭弹窗并刷新列表 */
async function submit() {
  const ok = await formRef.value?.validate().catch(() => false);
  if (!ok) return;
  form.saving = true;
  const payload = buildPayload();
  try {
    if (form.isEdit) await scadaApi.collector.update(payload);
    else await scadaApi.collector.add(payload);
    ElMessage.success(t("common.saveSuccess"));
    form.visible = false;
    await loadData();
  } catch {
    /* 拦截器已提示（重名 409 / 校验 400 等） */
  } finally {
    form.saving = false;
  }
}

// 测试连接：拿当前表单（可含未保存的改动）试换一次短令牌；编辑态 secretKey 留空时后端回库取原值。
/** 测试连接按钮的处理：字段齐备后调测试接口，成功提示令牌有效期 */
async function handleTest() {
  if (!form.data.baseUrl.trim() || !form.data.accessKey.trim()) {
    ElMessage.warning(t("scada.testNeedFields"));
    return;
  }
  form.testing = true;
  try {
    const res: any = await scadaApi.collector.test(buildPayload());
    ElMessage.success(t("scada.testOk", { n: res?.Data?.accessExpiresIn ?? 0 }));
  } catch {
    /* 502/400 由拦截器按 Msg 弹出采集器侧原因，这里不重复提示 */
  } finally {
    form.testing = false;
  }
}

/** 删除单个采集器：二次确认后复用批量删除逻辑 */
async function handleDel(row: any) {
  try {
    await ElMessageBox.confirm(t("scada.collectorDelConfirm", { key: row.collectorKey }), t("common.warning"), {
      type: "warning",
      confirmButtonText: t("common.confirm"),
      cancelButtonText: t("common.cancel")
    });
  } catch {
    return;
  }
  await doDel([row.collectorKey]);
}

/** 批量删除：取勾选行的标识，二次确认后统一删除 */
async function handleBatchDel() {
  if (!selection.value.length) {
    ElMessage.warning(t("scada.noSelection"));
    return;
  }
  const keys = selection.value.map(r => r.collectorKey);
  try {
    await ElMessageBox.confirm(t("scada.batchDelConfirm", { n: keys.length }), t("common.warning"), {
      type: "warning",
      confirmButtonText: t("common.confirm"),
      cancelButtonText: t("common.cancel")
    });
  } catch {
    return;
  }
  await doDel(keys);
}

/** 执行删除：成功后清空勾选，删光当前页则回退一页再刷新 */
async function doDel(keys: string[]) {
  try {
    await scadaApi.collector.del(keys);
    ElMessage.success(t("common.deleteSuccess"));
    selection.value = [];
    if (keys.length >= rows.value.length && pg.page > 1) pg.page -= 1;
    await loadData();
  } catch {
    /* 拦截器已提示（仍被点位引用会 409） */
  }
}

/** 页面初始化：有查询权限才自动加载列表 */
onMounted(() => {
  if (canQuery.value) loadData();
});
</script>

<style lang="scss" scoped>
/* 页面根容器：外边距 12px */
.scada-page {
  padding: 12px;

  /* 顶部工具栏：左右两端对齐，可换行 */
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
      width: 200px;
    }

    .status-select {
      width: 120px;
    }
  }

  /* 说明提示条下间距 */
  .page-tip {
    margin-bottom: 12px;
  }

  /* 操作列按钮：居中横排 */
  .op-btns {
    display: flex;
    gap: 6px;
    justify-content: center;
  }

  /* 数据表与分页之间留白 */
  .data-table {
    margin-bottom: 12px;
  }

  /* 分页器靠右 */
  .page-pagination {
    justify-content: flex-end;
  }
}
</style>

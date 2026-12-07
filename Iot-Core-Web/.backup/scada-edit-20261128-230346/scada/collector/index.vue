<template>
  <div class="scada-page">
    <el-card shadow="never" class="box-card">
      <div class="page-toolbar">
        <div class="toolbar-left">
          <el-icon class="toolbar-icon"><Connection /></el-icon>
          <span class="toolbar-title">{{ t("menus.pureScadaCollector") }}</span>
          <el-tag type="info" round size="small">{{ t("common.total") }}: {{ total }}</el-tag>
        </div>
        <div class="toolbar-right">
          <el-input
            v-model="query.keyword"
            :placeholder="t('scada.collectorKeyword')"
            :prefix-icon="Search"
            clearable
            class="search-input"
            @keyup.enter="onFilterChange"
            @clear="onFilterChange"
          />
          <el-select v-model="query.status" class="status-select" @change="onFilterChange">
            <el-option :label="t('scada.statusAll')" :value="0" />
            <el-option :label="t('scada.statusEnabled')" :value="1" />
            <el-option :label="t('scada.statusDisabled')" :value="2" />
          </el-select>
          <el-button :icon="Refresh" circle @click="loadData" />
          <el-button v-perms="'scada:collector:add'" type="primary" :icon="Plus" @click="openAdd">
            {{ t("common.add") }}
          </el-button>
          <el-button
            v-perms="'scada:collector:del'"
            type="danger"
            :icon="Delete"
            :disabled="!selection.length"
            @click="handleBatchDel"
          >
            {{ t("scada.batchDel") }}
          </el-button>
        </div>
      </div>

      <el-alert :title="t('scada.collectorTip')" type="info" :closable="false" show-icon class="page-tip" />

      <el-table
        v-if="canQuery"
        v-loading="loading"
        :data="rows"
        border
        stripe
        max-height="calc(100vh - 360px)"
        class="data-table"
        @selection-change="s => (selection = s)"
      >
        <el-table-column type="selection" width="46" align="center" />
        <el-table-column
          :label="t('scada.collectorKey')"
          prop="collectorKey"
          min-width="150"
          sortable
          show-overflow-tooltip
        />
        <el-table-column :label="t('scada.collectorName')" prop="name" min-width="140" show-overflow-tooltip />
        <el-table-column :label="t('scada.baseUrl')" prop="baseUrl" min-width="200" show-overflow-tooltip />
        <el-table-column :label="t('scada.wsUrl')" prop="wsUrl" min-width="200" show-overflow-tooltip />
        <el-table-column :label="t('scada.statusLabel')" width="100" align="center">
          <template #default="s">
            <el-tag :type="s.row.status === 1 ? 'success' : 'info'" size="small">
              {{ s.row.status === 1 ? t("scada.statusEnabled") : t("scada.statusDisabled") }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('scada.remark')" prop="remark" min-width="140" show-overflow-tooltip />
        <el-table-column :label="t('common.operation')" width="150" align="center" fixed="right">
          <template #default="s">
            <div class="op-btns">
              <el-button
                v-perms="'scada:collector:update'"
                size="small"
                type="primary"
                plain
                :icon="Edit"
                @click="openEdit(s.row)"
              >
                {{ t("common.edit") }}
              </el-button>
              <el-button
                v-perms="'scada:collector:del'"
                size="small"
                type="danger"
                plain
                :icon="Delete"
                @click="handleDel(s.row)"
              >
                {{ t("common.del") }}
              </el-button>
            </div>
          </template>
        </el-table-column>
        <template #empty>
          <el-empty :description="t('scada.noData')" />
        </template>
      </el-table>
      <el-empty v-else :description="t('scada.noQueryPerm')" />

      <el-pagination
        v-if="canQuery"
        v-model:current-page="pg.page"
        v-model:page-size="pg.pageSize"
        :total="total"
        :page-sizes="[10, 20, 50, 100]"
        layout="total, sizes, prev, pager, next, jumper"
        class="page-pagination"
        @size-change="onSizeChange"
        @current-change="loadData"
      />
    </el-card>

    <el-dialog v-model="form.visible" :title="form.title" width="620px" @closed="resetForm">
      <el-form ref="formRef" :model="form.data" :rules="rules" label-width="120px">
        <el-form-item :label="t('scada.collectorKey')" prop="collectorKey">
          <!-- 标识既是 t_tag.collector_id 的引用目标又是令牌池 key 的一段，建成后不可改 -->
          <el-input
            v-model="form.data.collectorKey"
            :disabled="form.isEdit"
            :placeholder="t('scada.collectorKeyPlaceholder')"
          />
        </el-form-item>
        <el-form-item :label="t('scada.collectorName')">
          <el-input v-model="form.data.name" maxlength="128" />
        </el-form-item>
        <el-form-item :label="t('scada.baseUrl')" prop="baseUrl">
          <el-input v-model="form.data.baseUrl" :placeholder="t('scada.baseUrlPlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('scada.wsUrl')">
          <!-- 留空时后端按 baseUrl 自动推导 http→ws / https→wss -->
          <el-input v-model="form.data.wsUrl" :placeholder="t('scada.wsUrlPlaceholder')" />
        </el-form-item>
        <el-divider content-position="left">{{ t("scada.credentialSection") }}</el-divider>
        <el-form-item :label="t('scada.accessKey')" prop="accessKey">
          <el-input v-model="form.data.accessKey" :placeholder="t('scada.accessKeyPlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('scada.secretKey')" :prop="form.isEdit ? '' : 'secretKey'">
          <!-- 编辑留空=保持库中原值；密钥永不回显，列表也拿不到 -->
          <el-input
            v-model="form.data.secretKey"
            type="password"
            show-password
            :placeholder="form.isEdit ? t('scada.secretKeyKeepHint') : t('scada.secretKeyPlaceholder')"
          />
        </el-form-item>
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
        <el-form-item :label="t('scada.statusLabel')">
          <el-switch v-model="form.data.status" :active-value="1" :inactive-value="0" />
        </el-form-item>
        <el-form-item :label="t('scada.remark')">
          <el-input v-model="form.data.remark" type="textarea" :rows="2" maxlength="255" show-word-limit />
        </el-form-item>
      </el-form>
      <template #footer>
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

const loading = ref(false);
const rows = ref<ScadaCollectorAdmin[]>([]);
const total = ref(0);
const selection = ref<ScadaCollectorAdmin[]>([]);
const pg = reactive({ page: 1, pageSize: 20 });
const query = reactive({ keyword: "", status: 0 });

const canQuery = computed(() => hasPerms("scada:collector:query"));

type CollectorForm = ScadaCollectorSavePayload & { secretKey: string };

const form = reactive({
  visible: false,
  isEdit: false,
  saving: false,
  testing: false,
  title: "",
  data: emptyCollector()
});
const formRef = ref<FormInstance>();

const rules: FormRules = {
  collectorKey: [{ required: true, message: t("scada.collectorKeyRequired"), trigger: "blur" }],
  baseUrl: [{ required: true, message: t("scada.baseUrlRequired"), trigger: "blur" }],
  accessKey: [{ required: true, message: t("scada.accessKeyRequired"), trigger: "blur" }],
  secretKey: [{ required: true, message: t("scada.secretKeyRequired"), trigger: "blur" }]
};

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

function onFilterChange() {
  pg.page = 1;
  loadData();
}

function onSizeChange() {
  pg.page = 1;
  loadData();
}

function openAdd() {
  form.isEdit = false;
  form.title = t("scada.collectorAdd");
  form.data = emptyCollector();
  form.visible = true;
}

// 表格插槽给的是 DefaultRow，与业务类型对不上；沿用 tag 页做法按 any 取行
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

function resetForm() {
  form.data = emptyCollector();
  formRef.value?.clearValidate();
}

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

onMounted(() => {
  if (canQuery.value) loadData();
});
</script>

<style lang="scss" scoped>
.scada-page {
  padding: 12px;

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

  .page-tip {
    margin-bottom: 12px;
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
}
</style>

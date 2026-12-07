<template>
  <div class="scada-page">
    <el-card shadow="never" class="box-card">
      <div class="page-toolbar">
        <div class="toolbar-left">
          <el-icon class="toolbar-icon"><CollectionTag /></el-icon>
          <span class="toolbar-title">{{ t("menus.pureScadaTag") }}</span>
          <el-tag type="info" round size="small">{{ t("common.total") }}: {{ total }}</el-tag>
        </div>
        <div class="toolbar-right">
          <el-input
            v-model="query.keyword"
            :placeholder="t('scada.tagKeyword')"
            :prefix-icon="Search"
            clearable
            class="search-input"
            @keyup.enter="onFilterChange"
            @clear="onFilterChange"
          />
          <el-select
            v-model="query.collectorId"
            :placeholder="t('scada.collector')"
            clearable
            class="collector-select"
            @change="onFilterChange"
          >
            <el-option v-for="c in collectors" :key="c.id" :label="c.name || c.id" :value="c.id" />
          </el-select>
          <el-button :icon="Refresh" circle @click="loadData" />
          <el-button
            v-perms="'scada:tag:add'"
            type="success"
            plain
            :icon="Plus"
            :disabled="!collectors.length"
            @click="openSelector"
          >
            {{ t("scada.pickFromCollector") }}
          </el-button>
          <el-button v-perms="'scada:tag:add'" type="primary" :icon="Plus" @click="openAdd">
            {{ t("common.add") }}
          </el-button>
          <el-button
            v-perms="'scada:tag:del'"
            type="danger"
            :icon="Delete"
            :disabled="!selection.length"
            @click="handleBatchDel"
          >
            {{ t("scada.batchDel") }}
          </el-button>
        </div>
      </div>

      <!-- 字典同时承担 tag → 采集器实例的路由：画面里绑了没登记的点位，运行时会归到默认实例并提示 -->
      <el-alert :title="t('scada.tagTip')" type="info" :closable="false" show-icon class="page-tip" />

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
        <el-table-column :label="t('scada.tagKey')" prop="tagKey" min-width="200" sortable show-overflow-tooltip />
        <el-table-column :label="t('scada.collector')" min-width="140" show-overflow-tooltip>
          <template #default="s">
            <span :class="{ 'text-muted': !s.row.collectorId }">
              {{ collectorName(s.row.collectorId) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column :label="t('scada.tagName')" prop="name" min-width="140" show-overflow-tooltip />
        <el-table-column :label="t('scada.unit')" prop="unit" width="90" align="center" />
        <el-table-column :label="t('scada.dataType')" prop="dataType" width="110" align="center" />
        <el-table-column :label="t('scada.accessMode')" width="110" align="center">
          <template #default="s">
            <el-tag :type="modeTag(s.row.accessMode)" size="small">{{ modeText(s.row.accessMode) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('scada.remark')" prop="remark" min-width="140" show-overflow-tooltip />
        <el-table-column :label="t('common.operation')" width="150" align="center" fixed="right">
          <template #default="s">
            <div class="op-btns">
              <el-button
                v-perms="'scada:tag:update'"
                size="small"
                type="primary"
                plain
                :icon="Edit"
                @click="openEdit(s.row)"
              >
                {{ t("common.edit") }}
              </el-button>
              <el-button
                v-perms="'scada:tag:del'"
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

    <el-dialog v-model="form.visible" :title="form.title" width="560px" @closed="resetForm">
      <el-form ref="formRef" :model="form.data" :rules="rules" label-width="110px">
        <el-form-item :label="t('scada.tagKey')" prop="tagKey">
          <!-- 口径由采集器定（如 //0001//AI01），Core 只当不透明字符串存，所以这里不校验格式 -->
          <el-input
            v-model="form.data.tagKey"
            :disabled="form.isEdit"
            :placeholder="t('scada.tagKeyPlaceholder')"
          />
        </el-form-item>
        <el-form-item :label="t('scada.collector')" prop="collectorId">
          <el-select v-model="form.data.collectorId" class="full" :placeholder="t('scada.collectorPick')">
            <el-option v-for="c in collectors" :key="c.id" :label="`${c.name || c.id}（${c.id}）`" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('scada.tagName')">
          <el-input v-model="form.data.name" maxlength="100" />
        </el-form-item>
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item :label="t('scada.unit')">
              <el-input v-model="form.data.unit" maxlength="20" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item :label="t('scada.dataType')">
              <el-select v-model="form.data.dataType" class="full" clearable :placeholder="t('scada.dataTypePick')">
                <el-option v-for="t2 in dataTypeOptions" :key="t2" :label="t2" :value="t2" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item :label="t('scada.accessMode')" prop="accessMode">
          <el-radio-group v-model="form.data.accessMode">
            <el-radio value="read">{{ t("scada.modeRead") }}</el-radio>
            <el-radio value="write">{{ t("scada.modeWrite") }}</el-radio>
            <el-radio value="readwrite">{{ t("scada.modeReadwrite") }}</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item :label="t('scada.remark')">
          <el-input v-model="form.data.remark" type="textarea" :rows="2" maxlength="200" show-word-limit />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="form.visible = false">{{ t("common.cancel") }}</el-button>
        <el-button type="primary" :loading="form.saving" @click="submit">
          {{ t("common.confirm") }}
        </el-button>
      </template>
    </el-dialog>

    <!-- 从采集器选点位：选中后经 Core 逐条落 t_tag -->
    <RePointSelector
      v-model:visible="selector.visible"
      multiple
      :default-collector-id="query.collectorId"
      @confirm="onPointsPicked"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { useI18n } from "vue-i18n";
import { ElMessage, ElMessageBox } from "element-plus";
import type { FormInstance, FormRules } from "element-plus";
import { CollectionTag, Delete, Edit, Plus, Refresh, Search } from "@element-plus/icons-vue";
import { hasPerms } from "@/utils/auth";
import { scadaApi, type ScadaCollectorOption } from "@/api/config";
import { WRITE_VALUE_TYPES, collectorPool } from "@/utils/collectorPool";
import RePointSelector from "@/components/RePointSelector";
import type { PickedPoint } from "@/components/RePointSelector/types";

defineOptions({ name: "ScadaTag" });

const { t } = useI18n();

const loading = ref(false);
// 表格插槽给的是 DefaultRow，与业务类型对不上；沿用既有页面做法按 any 取行
const rows = ref<any[]>([]);
const total = ref(0);
const selection = ref<any[]>([]);
const pg = reactive({ page: 1, pageSize: 20 });
const query = reactive({ keyword: "", collectorId: "" });
const collectors = ref<ScadaCollectorOption[]>([]);

const canQuery = computed(() => hasPerms("scada:tag:query"));
// 值类型候选直接用与采集器同列表的常量：写错类型名下发必被 417 拒掉
const dataTypeOptions = [...WRITE_VALUE_TYPES];

const form = reactive({
  visible: false,
  isEdit: false,
  saving: false,
  title: "",
  data: emptyTag()
});
const formRef = ref<FormInstance>();

// 选点器弹窗可见性
const selector = reactive({ visible: false });

const rules: FormRules = {
  tagKey: [{ required: true, message: t("scada.tagKeyRequired"), trigger: "blur" }],
  collectorId: [{ required: true, message: t("scada.collectorRequired"), trigger: "change" }],
  accessMode: [{ required: true, message: t("scada.accessModeRequired"), trigger: "change" }]
};

type TagForm = {
  tagKey: string;
  collectorId: string;
  name: string;
  unit: string;
  dataType: string;
  accessMode: string;
  remark: string;
};

function emptyTag(): TagForm {
  return { tagKey: "", collectorId: "", name: "", unit: "", dataType: "", accessMode: "read", remark: "" };
}

function collectorName(id: string): string {
  const hit = collectors.value.find(c => c.id === id);
  return hit ? hit.name || hit.id : id || t("scada.unassigned");
}

function modeText(mode: string): string {
  if (mode === "write") return t("scada.modeWrite");
  if (mode === "readwrite") return t("scada.modeReadwrite");
  return t("scada.modeRead");
}

function modeTag(mode: string): "success" | "warning" | "info" {
  if (mode === "write") return "warning";
  if (mode === "readwrite") return "success";
  return "info";
}

async function loadData() {
  loading.value = true;
  try {
    const res: any = await scadaApi.tag.query({
      keyword: query.keyword.trim(),
      collectorId: query.collectorId,
      page: pg.page,
      pageSize: pg.pageSize
    });
    rows.value = res?.Data?.list ?? [];
    total.value = res?.Data?.total ?? 0;
  } catch {
    /* 拦截器已按 Code 弹提示，这里只保证不残留旧数据 */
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
  form.title = t("scada.tagAdd");
  form.data = emptyTag();
  // 只有一台采集器时直接选中，多数边缘部署就一台，省一次点击
  if (collectors.value.length === 1) form.data.collectorId = collectors.value[0].id;
  form.visible = true;
}

function openEdit(row: any) {
  form.isEdit = true;
  form.title = `${t("scada.tagEdit")} · ${row.tagKey}`;
  form.data = { ...row };
  form.visible = true;
}

function resetForm() {
  form.data = emptyTag();
  formRef.value?.clearValidate();
}

async function submit() {
  const ok = await formRef.value?.validate().catch(() => false);
  if (!ok) return;
  form.saving = true;
  const d = form.data;
  const payload = {
    tagKey: d.tagKey.trim(),
    collectorId: d.collectorId,
    name: d.name ?? "",
    unit: d.unit ?? "",
    dataType: d.dataType ?? "",
    accessMode: d.accessMode,
    remark: d.remark ?? ""
  };
  try {
    if (form.isEdit) await scadaApi.tag.update(payload);
    else await scadaApi.tag.add(payload);
    ElMessage.success(t("common.saveSuccess"));
    form.visible = false;
    await loadData();
  } catch {
    /* 拦截器已提示 */
  } finally {
    form.saving = false;
  }
}

function openSelector() {
  if (!collectors.value.length) {
    ElMessage.warning(t("scada.noCollector"));
    return;
  }
  selector.visible = true;
}

// 选点回写：逐条调 tag.add 落 t_tag（tagKey=采集器点位标识，collectorId=选中时所在实例）
async function onPointsPicked(points: PickedPoint[]) {
  if (!points.length) return;
  let ok = 0;
  const failed: string[] = [];
  for (const p of points) {
    try {
      await scadaApi.tag.add({
        tagKey: p.tag,
        collectorId: p.collectorId,
        name: p.name ?? "",
        unit: p.unit ?? "",
        dataType: p.dataType ?? "",
        accessMode: p.accessMode ?? "read",
        remark: ""
      });
      ok += 1;
    } catch {
      /* 拦截器已按 Code 弹错（重复 tagKey 会到这里） */
      failed.push(p.tag);
    }
  }
  if (ok) ElMessage.success(t("scada.pickSuccess", { n: ok }));
  if (failed.length) ElMessage.warning(t("scada.pickPartialFail", { n: failed.length }));
  await loadData();
}

async function handleDel(row: any) {
  try {
    await ElMessageBox.confirm(t("scada.tagDelConfirm", { key: row.tagKey }), t("common.warning"), {
      type: "warning",
      confirmButtonText: t("common.confirm"),
      cancelButtonText: t("common.cancel")
    });
  } catch {
    return;
  }
  await doDel([row.tagKey]);
}

async function handleBatchDel() {
  if (!selection.value.length) {
    ElMessage.warning(t("scada.noSelection"));
    return;
  }
  const keys = selection.value.map(r => r.tagKey);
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
    await scadaApi.tag.del(keys);
    ElMessage.success(t("common.deleteSuccess"));
    selection.value = [];
    if (keys.length >= rows.value.length && pg.page > 1) pg.page -= 1;
    await loadData();
  } catch {
    /* 拦截器已提示 */
  }
}

onMounted(async () => {
  try {
    // 复用接入池的实例缓存：字典页与运行时要的是同一份"可用采集器"口径
    collectors.value = await collectorPool.collectors();
    if (!collectors.value.length) ElMessage.warning(t("scada.noCollector"));
  } catch {
    collectors.value = [];
  }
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

    .collector-select {
      width: 170px;
    }
  }

  .page-tip {
    margin-bottom: 12px;
  }

  .full {
    width: 100%;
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
}
</style>

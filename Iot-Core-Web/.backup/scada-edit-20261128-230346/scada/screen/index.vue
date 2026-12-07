<template>
  <div class="scada-page">
    <el-card shadow="never" class="box-card">
      <div class="page-toolbar">
        <div class="toolbar-left">
          <el-icon class="toolbar-icon"><Grid /></el-icon>
          <span class="toolbar-title">{{ t("menus.pureScadaScreen") }}</span>
          <el-tag type="info" round size="small">{{ t("common.total") }}: {{ total }}</el-tag>
        </div>
        <div class="toolbar-right">
          <el-select v-model="query.projectKey" :placeholder="t('scada.project')" clearable class="pick" @change="onFilterChange">
            <el-option v-for="p in projects" :key="p.projectKey" :label="p.name || p.projectKey" :value="p.projectKey" />
          </el-select>
          <el-select v-model="query.screenType" :placeholder="t('scada.screenType')" clearable class="pick-sm" @change="onFilterChange">
            <el-option :label="t('scada.typeScreen')" value="screen" />
            <el-option :label="t('scada.typePanel')" value="panel" />
          </el-select>
          <el-input
            v-model="query.keyword"
            :placeholder="t('scada.screenKeyword')"
            :prefix-icon="Search"
            clearable
            class="search-input"
            @keyup.enter="onFilterChange"
            @clear="onFilterChange"
          />
          <el-button :icon="Refresh" circle @click="loadData" />
          <el-button v-perms="'scada:project:query'" :icon="Setting" @click="projectVisible = true">
            {{ t("scada.projectManage") }}
          </el-button>
          <el-button v-perms="'scada:screen:add'" type="primary" :icon="Plus" @click="openAdd">
            {{ t("scada.screenAdd") }}
          </el-button>
        </div>
      </div>

      <!-- 发布是版本推进的唯一入口：保存只落草稿，运行时永远读 current_version -->
      <el-alert :title="t('scada.screenTip')" type="info" :closable="false" show-icon class="page-tip" />

      <el-table
        v-if="canQuery"
        v-loading="loading"
        :data="rows"
        border
        stripe
        max-height="calc(100vh - 360px)"
        class="data-table"
      >
        <el-table-column :label="t('scada.screenName')" min-width="180" show-overflow-tooltip>
          <template #default="s">
            <div class="name-cell">
              <span>{{ s.row.name }}</span>
              <el-tag v-if="s.row.draftId" type="warning" size="small" effect="plain">
                {{ t("scada.hasDraft") }}
              </el-tag>
            </div>
          </template>
        </el-table-column>
        <el-table-column :label="t('scada.screenKey')" prop="screenKey" min-width="160" show-overflow-tooltip />
        <el-table-column :label="t('scada.screenType')" width="90" align="center">
          <template #default="s">
            <el-tag :type="s.row.screenType === 'panel' ? 'success' : 'primary'" size="small">
              {{ s.row.screenType === "panel" ? t("scada.typePanel") : t("scada.typeScreen") }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('scada.code')" prop="code" width="120" show-overflow-tooltip />
        <el-table-column :label="t('scada.version')" width="100" align="center">
          <template #default="s">
            <span v-if="s.row.currentVersion" class="mono">v{{ s.row.currentVersion }}</span>
            <span v-else class="text-muted">{{ t("scada.neverPublished") }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('scada.status')" width="90" align="center">
          <template #default="s">
            <el-tag :type="s.row.status === 1 ? 'success' : 'info'" size="small">
              {{ s.row.status === 1 ? t("scada.statusOn") : t("scada.statusOff") }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('scada.updateTime')" prop="updateTime" width="170" align="center" />
        <el-table-column :label="t('common.operation')" width="330" align="center" fixed="right">
          <template #default="s">
            <div class="op-btns">
              <el-button v-perms="'scada:screen:edit'" size="small" type="primary" plain :icon="EditPen" @click="goEdit(s.row)">
                {{ t("scada.actionEdit") }}
              </el-button>
              <el-button
                v-perms="'scada:screen:content'"
                size="small"
                type="success"
                plain
                :icon="View"
                :disabled="!s.row.currentVersion"
                @click="goView(s.row)"
              >
                {{ t("scada.actionView") }}
              </el-button>
              <el-button v-perms="'scada:screen:versions'" size="small" plain :icon="Clock" @click="openVersions(s.row)">
                {{ t("scada.versions") }}
              </el-button>
              <el-dropdown trigger="click" @command="onMore">
                <el-button size="small" plain :icon="More" class="op-more">
                  {{ t("scada.actionMore") }}
                </el-button>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item v-if="canUpdate" :command="{ act: 'info', row: s.row }">
                      {{ t("scada.actionInfo") }}
                    </el-dropdown-item>
                    <el-dropdown-item
                      v-if="canPublish"
                      :command="{ act: 'publish', row: s.row }"
                      :disabled="!s.row.draftId"
                    >
                      {{ t("scada.actionPublish") }}
                    </el-dropdown-item>
                    <el-dropdown-item
                      v-if="canDropDraft"
                      :command="{ act: 'draft', row: s.row }"
                      :disabled="!s.row.draftId"
                    >
                      {{ t("scada.actionDropDraft") }}
                    </el-dropdown-item>
                    <el-dropdown-item v-if="canDel" :command="{ act: 'del', row: s.row }" divided>
                      {{ t("common.del") }}
                    </el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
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

    <!-- 画面基本信息：标识不可改，与工程字典同口径 -->
    <el-dialog v-model="form.visible" :title="form.title" width="560px" @closed="resetForm">
      <el-form ref="formRef" :model="form.data" :rules="rules" label-width="110px">
        <el-form-item :label="t('scada.project')" prop="projectKey">
          <el-select v-model="form.data.projectKey" :disabled="form.isEdit" class="full">
            <el-option v-for="p in projects" :key="p.projectKey" :label="`${p.name || p.projectKey}（${p.projectKey}）`" :value="p.projectKey" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('scada.screenKey')" prop="screenKey">
          <el-input v-model="form.data.screenKey" :disabled="form.isEdit" :placeholder="t('scada.keyPlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('scada.screenName')" prop="name">
          <el-input v-model="form.data.name" maxlength="100" />
        </el-form-item>
        <el-form-item :label="t('scada.screenType')" prop="screenType">
          <el-radio-group v-model="form.data.screenType" :disabled="form.isEdit">
            <el-radio value="screen">{{ t("scada.typeScreen") }}</el-radio>
            <el-radio value="panel">{{ t("scada.typePanel") }}</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item :label="t('scada.code')">
          <el-input v-model="form.data.code" maxlength="60" :placeholder="t('scada.codePlaceholder')" />
        </el-form-item>
        <template v-if="form.data.screenType === 'panel'">
          <el-row :gutter="12">
            <el-col :span="12">
              <el-form-item :label="t('scada.panelWidth')">
                <el-input-number v-model="form.data.panelWidth" :min="0" :max="4096" class="full" />
              </el-form-item>
            </el-col>
            <el-col :span="12">
              <el-form-item :label="t('scada.panelHeight')">
                <el-input-number v-model="form.data.panelHeight" :min="0" :max="4096" class="full" />
              </el-form-item>
            </el-col>
          </el-row>
          <el-form-item :label="t('scada.panelModal')">
            <el-switch v-model="form.data.panelModal" :active-value="1" :inactive-value="0" />
          </el-form-item>
        </template>
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item :label="t('scada.status')">
              <el-switch v-model="form.data.status" :active-value="1" :inactive-value="0" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item :label="t('scada.sortNo')">
              <el-input-number v-model="form.data.sortNo" :min="0" :max="9999" class="full" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item :label="t('scada.remark')">
          <el-input v-model="form.data.remark" type="textarea" :rows="2" maxlength="200" show-word-limit />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="form.visible = false">{{ t("common.cancel") }}</el-button>
        <el-button type="primary" :loading="form.saving" @click="submit">{{ t("common.confirm") }}</el-button>
      </template>
    </el-dialog>

    <!-- 版本流水：回滚是把 current_version 与四个 key 整体指向目标版，禁止跨版本混搭 -->
    <el-drawer v-model="versionDrawer.visible" :title="versionDrawer.title" size="640px">
      <el-table v-loading="versionDrawer.loading" :data="versionDrawer.rows" border size="small">
        <el-table-column :label="t('scada.version')" width="80" align="center">
          <template #default="s">v{{ s.row.version }}</template>
        </el-table-column>
        <el-table-column :label="t('scada.state')" width="100" align="center">
          <template #default="s">
            <el-tag v-if="s.row.isCurrent" type="success" size="small">{{ t("scada.vCurrent") }}</el-tag>
            <el-tag v-else-if="s.row.isDraft" type="warning" size="small">{{ t("scada.vDraft") }}</el-tag>
            <el-tag v-else type="info" size="small">{{ t("scada.vHistory") }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('scada.remark')" prop="remark" min-width="140" show-overflow-tooltip />
        <el-table-column :label="t('scada.createdBy')" prop="createdBy" width="110" show-overflow-tooltip />
        <el-table-column :label="t('scada.createTime')" prop="createTime" width="160" />
        <el-table-column :label="t('common.operation')" width="90" align="center">
          <template #default="s">
            <el-button
              v-perms="'scada:screen:rollback'"
              size="small"
              type="warning"
              plain
              :disabled="!s.row.rollbackAble"
              @click="doRollback(s.row)"
            >
              {{ t("scada.actionRollback") }}
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-drawer>

    <!-- 工程字典：数据量小，一个弹窗内解决 -->
    <el-dialog v-model="projectVisible" :title="t('scada.projectManage')" width="760px">
      <div class="proj-toolbar">
        <el-input v-model="projectQuery.keyword" :placeholder="t('scada.projectKeyword')" clearable class="search-input" @keyup.enter="loadProjects(true)">
          <template #append>
            <el-button :icon="Search" @click="loadProjects(true)" />
          </template>
        </el-input>
        <el-button v-perms="'scada:project:add'" type="primary" :icon="Plus" @click="openProjectAdd">
          {{ t("scada.projectAdd") }}
        </el-button>
      </div>
      <el-table v-loading="projectLoading" :data="projectRows" border size="small" max-height="420px">
        <el-table-column :label="t('scada.projectKey')" prop="projectKey" min-width="140" show-overflow-tooltip />
        <el-table-column :label="t('scada.projectName')" prop="name" min-width="130" show-overflow-tooltip />
        <el-table-column :label="t('scada.description')" prop="description" min-width="150" show-overflow-tooltip />
        <el-table-column :label="t('scada.status')" width="80" align="center">
          <template #default="s">
            <el-tag :type="s.row.status === 1 ? 'success' : 'info'" size="small">
              {{ s.row.status === 1 ? t("scada.statusOn") : t("scada.statusOff") }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('common.operation')" width="130" align="center">
          <template #default="s">
            <el-button v-perms="'scada:project:update'" size="small" text type="primary" @click="openProjectEdit(s.row)">
              {{ t("common.edit") }}
            </el-button>
            <el-button v-perms="'scada:project:del'" size="small" text type="danger" @click="doProjectDel(s.row)">
              {{ t("common.del") }}
            </el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-pagination
        v-model:current-page="projectPg.page"
        v-model:page-size="projectPg.pageSize"
        :total="projectTotal"
        :page-sizes="[10, 20, 50]"
        layout="total, sizes, prev, pager, next"
        class="page-pagination"
        @current-change="() => loadProjects()"
      />
    </el-dialog>

    <el-dialog v-model="projectForm.visible" :title="projectForm.title" width="480px">
      <el-form ref="projectFormRef" :model="projectForm.data" :rules="projectRules" label-width="90px">
        <el-form-item :label="t('scada.projectKey')" prop="projectKey">
          <el-input v-model="projectForm.data.projectKey" :disabled="projectForm.isEdit" :placeholder="t('scada.keyPlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('scada.projectName')" prop="name">
          <el-input v-model="projectForm.data.name" maxlength="100" />
        </el-form-item>
        <el-form-item :label="t('scada.description')">
          <el-input v-model="projectForm.data.description" type="textarea" :rows="2" maxlength="200" show-word-limit />
        </el-form-item>
        <el-form-item :label="t('scada.status')">
          <el-switch v-model="projectForm.data.status" :active-value="1" :inactive-value="0" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="projectForm.visible = false">{{ t("common.cancel") }}</el-button>
        <el-button type="primary" :loading="projectForm.saving" @click="submitProject">
          {{ t("common.confirm") }}
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { useI18n } from "vue-i18n";
import { useRouter } from "vue-router";
import { ElMessage, ElMessageBox } from "element-plus";
import type { FormInstance, FormRules } from "element-plus";
import { Clock, EditPen, Grid, More, Plus, Refresh, Search, Setting, View } from "@element-plus/icons-vue";
import { hasPerms } from "@/utils/auth";
import { scadaApi } from "@/api/config";
import type { ScadaProject, ScadaVersion } from "@/api/config";

defineOptions({ name: "ScadaScreen" });

const { t } = useI18n();
const router = useRouter();

const canQuery = computed(() => hasPerms("scada:screen:query"));
// 下拉菜单项不能靠 v-perms：它移除 DOM 后 el-dropdown 仍可能由键盘选中并带出 command，
// 所以用 computed 把每一项的权限先算好，模板里 v-if 掉整项
const canUpdate = computed(() => hasPerms("scada:screen:update"));
const canPublish = computed(() => hasPerms("scada:screen:publish"));
const canDropDraft = computed(() => hasPerms("scada:screen:draft"));
const canDel = computed(() => hasPerms("scada:screen:del"));

const loading = ref(false);
const rows = ref<any[]>([]);
const total = ref(0);
const pg = reactive({ page: 1, pageSize: 20 });
const query = reactive({ projectKey: "", screenType: "", keyword: "" });

const projects = ref<ScadaProject[]>([]);

// ======== 画面列表 ========

async function loadData() {
  loading.value = true;
  try {
    const res: any = await scadaApi.screen.query({
      projectKey: query.projectKey,
      screenType: query.screenType,
      keyword: query.keyword.trim(),
      page: pg.page,
      pageSize: pg.pageSize
    });
    rows.value = res?.Data?.list ?? [];
    total.value = res?.Data?.total ?? 0;
  } catch {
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

function goEdit(row: any) {
  router.push({ path: "/scada/edit", query: { screenKey: row.screenKey } });
}

function goView(row: any) {
  router.push({ path: "/scada/view", query: { screenKey: row.screenKey } });
}

// ======== 画面新增 / 基本信息 ========

type ScreenForm = {
  screenKey: string;
  projectKey: string;
  screenType: string;
  name: string;
  code: string;
  panelWidth: number;
  panelHeight: number;
  panelModal: number;
  status: number;
  sortNo: number;
  remark: string;
};

const form = reactive({ visible: false, isEdit: false, saving: false, title: "", data: emptyScreen() });
const formRef = ref<FormInstance>();

const rules: FormRules = {
  projectKey: [{ required: true, message: t("scada.projectRequired"), trigger: "change" }],
  screenKey: [
    { required: true, message: t("scada.keyRequired"), trigger: "blur" },
    { pattern: /^[A-Za-z0-9_-]{2,64}$/, message: t("scada.keyPattern"), trigger: "blur" }
  ],
  name: [{ required: true, message: t("scada.nameRequired"), trigger: "blur" }]
};

function emptyScreen(): ScreenForm {
  return {
    screenKey: "",
    projectKey: query.projectKey || "",
    screenType: "screen",
    name: "",
    code: "",
    panelWidth: 480,
    panelHeight: 320,
    panelModal: 0,
    status: 1,
    sortNo: 0,
    remark: ""
  };
}

function openAdd() {
  if (!projects.value.length) {
    ElMessage.warning(t("scada.needProjectFirst"));
    return;
  }
  form.isEdit = false;
  form.title = t("scada.screenAdd");
  form.data = emptyScreen();
  form.visible = true;
}

function openInfo(row: any) {
  form.isEdit = true;
  form.title = `${t("scada.actionInfo")} · ${row.name}`;
  form.data = {
    screenKey: row.screenKey,
    projectKey: row.projectKey,
    screenType: row.screenType,
    name: row.name ?? "",
    code: row.code ?? "",
    panelWidth: row.panelWidth ?? 0,
    panelHeight: row.panelHeight ?? 0,
    panelModal: row.panelModal ?? 0,
    status: row.status ?? 1,
    sortNo: row.sortNo ?? 0,
    remark: row.remark ?? ""
  };
  form.visible = true;
}

function resetForm() {
  form.data = emptyScreen();
  formRef.value?.clearValidate();
}

async function submit() {
  const ok = await formRef.value?.validate().catch(() => false);
  if (!ok) return;
  form.saving = true;
  const d = form.data;
  try {
    if (form.isEdit) {
      await scadaApi.screen.update({
        screenKey: d.screenKey,
        name: d.name,
        code: d.code,
        panelWidth: d.panelWidth,
        panelHeight: d.panelHeight,
        panelModal: d.panelModal,
        status: d.status,
        sortNo: d.sortNo,
        remark: d.remark
      });
    } else {
      await scadaApi.screen.add({
        projectKey: d.projectKey,
        screenKey: d.screenKey.trim(),
        screenType: d.screenType,
        name: d.name,
        code: d.code,
        panelWidth: d.panelWidth,
        panelHeight: d.panelHeight,
        panelModal: d.panelModal,
        status: d.status,
        sortNo: d.sortNo,
        remark: d.remark
      });
    }
    ElMessage.success(t("common.saveSuccess"));
    form.visible = false;
    await loadData();
  } catch {
    /* 拦截器已提示 */
  } finally {
    form.saving = false;
  }
}

// ======== 更多操作（发布 / 丢草稿 / 删除）========

async function onMore(payload: { act: string; row: any }) {
  const { act, row } = payload;
  if (act === "info") return openInfo(row);
  if (act === "publish") return doPublish(row);
  if (act === "draft") return doDropDraft(row);
  if (act === "del") return doDel(row);
}

async function doPublish(row: any) {
  try {
    await ElMessageBox.confirm(t("scada.publishConfirm", { name: row.name }), t("common.warning"), {
      type: "warning",
      confirmButtonText: t("common.confirm"),
      cancelButtonText: t("common.cancel")
    });
  } catch {
    return;
  }
  try {
    await scadaApi.screen.publish(row.screenKey);
    ElMessage.success(t("scada.publishSuccess"));
    await loadData();
  } catch {
    /* 一致性校验不通过时后端返回 409，拦截器已带原文案 */
  }
}

async function doDropDraft(row: any) {
  try {
    await ElMessageBox.confirm(t("scada.dropDraftConfirm", { name: row.name }), t("common.warning"), {
      type: "warning",
      confirmButtonText: t("common.confirm"),
      cancelButtonText: t("common.cancel")
    });
  } catch {
    return;
  }
  try {
    await scadaApi.screen.dropDraft(row.screenKey);
    ElMessage.success(t("scada.dropDraftSuccess"));
    await loadData();
  } catch {
    /* 拦截器已提示 */
  }
}

async function doDel(row: any) {
  try {
    await ElMessageBox.confirm(t("scada.screenDelConfirm", { name: row.name }), t("common.warning"), {
      type: "warning",
      confirmButtonText: t("common.confirm"),
      cancelButtonText: t("common.cancel")
    });
  } catch {
    return;
  }
  try {
    await scadaApi.screen.del([row.screenKey]);
    ElMessage.success(t("common.deleteSuccess"));
    await loadData();
  } catch {
    /* 拦截器已提示 */
  }
}

// ======== 版本流水 ========

const versionDrawer = reactive({ visible: false, loading: false, title: "", rows: [] as ScadaVersion[], key: "" });

async function openVersions(row: any) {
  versionDrawer.visible = true;
  versionDrawer.loading = true;
  versionDrawer.title = `${t("scada.versions")} · ${row.name}`;
  versionDrawer.key = row.screenKey;
  try {
    const res: any = await scadaApi.screen.versions(row.screenKey, 50);
    versionDrawer.rows = res?.Data?.list ?? res?.Data ?? [];
  } catch {
    versionDrawer.rows = [];
  } finally {
    versionDrawer.loading = false;
  }
}

async function doRollback(row: any) {
  try {
    await ElMessageBox.confirm(
      t("scada.rollbackConfirm", { v: row.version, name: versionDrawer.title }),
      t("common.warning"),
      { type: "warning", confirmButtonText: t("common.confirm"), cancelButtonText: t("common.cancel") }
    );
  } catch {
    return;
  }
  try {
    await scadaApi.screen.rollback(versionDrawer.key, row.version);
    ElMessage.success(t("scada.rollbackSuccess"));
    versionDrawer.visible = false;
    await loadData();
  } catch {
    /* 拦截器已提示 */
  }
}

// ======== 工程字典 ========

const projectVisible = ref(false);
const projectLoading = ref(false);
const projectRows = ref<ScadaProject[]>([]);
const projectTotal = ref(0);
const projectPg = reactive({ page: 1, pageSize: 10 });
const projectQuery = reactive({ keyword: "" });

const projectForm = reactive({
  visible: false,
  isEdit: false,
  saving: false,
  title: "",
  data: { projectKey: "", name: "", description: "", status: 1 }
});
const projectFormRef = ref<FormInstance>();

const projectRules: FormRules = {
  projectKey: [
    { required: true, message: t("scada.keyRequired"), trigger: "blur" },
    { pattern: /^[A-Za-z0-9_-]{2,64}$/, message: t("scada.keyPattern"), trigger: "blur" }
  ],
  name: [{ required: true, message: t("scada.nameRequired"), trigger: "blur" }]
};

// full=true 时只取前 200 条填下拉：page=0 在后端是"不分页取全量"，
// 列表弹窗则要按页取，两种口径不能混用一个函数
async function loadProjects(full = false) {
  projectLoading.value = true;
  try {
    const params = full
      ? { keyword: projectQuery.keyword.trim(), page: 0, pageSize: 0 }
      : { keyword: projectQuery.keyword.trim(), page: projectPg.page, pageSize: projectPg.pageSize };
    const res: any = await scadaApi.project.query(params);
    const list: ScadaProject[] = res?.Data?.list ?? [];
    if (full) {
      projectRows.value = list;
      projectTotal.value = res?.Data?.total ?? list.length;
    } else {
      projects.value = list;
    }
  } catch {
    if (full) {
      projectRows.value = [];
      projectTotal.value = 0;
    } else {
      projects.value = [];
    }
  } finally {
    projectLoading.value = false;
  }
}

function openProjectAdd() {
  projectForm.isEdit = false;
  projectForm.title = t("scada.projectAdd");
  projectForm.data = { projectKey: "", name: "", description: "", status: 1 };
  projectForm.visible = true;
}

function openProjectEdit(row: any) {
  projectForm.isEdit = true;
  projectForm.title = `${t("scada.projectEdit")} · ${row.name}`;
  projectForm.data = {
    projectKey: row.projectKey,
    name: row.name ?? "",
    description: row.description ?? "",
    status: row.status ?? 1
  };
  projectForm.visible = true;
}

async function submitProject() {
  const ok = await projectFormRef.value?.validate().catch(() => false);
  if (!ok) return;
  projectForm.saving = true;
  const d = projectForm.data;
  try {
    if (projectForm.isEdit) await scadaApi.project.update(d);
    else await scadaApi.project.add(d);
    ElMessage.success(t("common.saveSuccess"));
    projectForm.visible = false;
    await loadProjects(true);
    // 下拉那份也要跟着刷新，否则新建工程后建画面时选不到
    await loadProjects();
  } catch {
    /* 拦截器已提示 */
  } finally {
    projectForm.saving = false;
  }
}

async function doProjectDel(row: any) {
  try {
    await ElMessageBox.confirm(t("scada.projectDelConfirm", { name: row.name }), t("common.warning"), {
      type: "warning",
      confirmButtonText: t("common.confirm"),
      cancelButtonText: t("common.cancel")
    });
  } catch {
    return;
  }
  try {
    await scadaApi.project.del([row.projectKey]);
    ElMessage.success(t("common.deleteSuccess"));
    await loadProjects(true);
    await loadProjects();
  } catch {
    /* 工程下还有画面时后端拒删，文案已由拦截器弹出 */
  }
}

onMounted(async () => {
  await loadProjects();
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
      width: 190px;
    }

    .pick {
      width: 190px;
    }

    .pick-sm {
      width: 120px;
    }
  }

  .page-tip {
    margin-bottom: 12px;
  }

  .full {
    width: 100%;
  }

  .name-cell {
    display: flex;
    gap: 6px;
    align-items: center;
  }

  .mono {
    font-family: var(--el-font-family-mono, monospace);
  }

  .text-muted {
    color: var(--el-text-color-secondary);
  }

  .op-btns {
    display: flex;
    gap: 6px;
    align-items: center;
    justify-content: center;

    .op-more {
      padding: 4px 8px;
    }
  }

  .data-table {
    margin-bottom: 12px;
  }

  .page-pagination {
    justify-content: flex-end;
  }

  .proj-toolbar {
    display: flex;
    gap: 8px;
    justify-content: space-between;
    margin-bottom: 10px;
  }
}
</style>

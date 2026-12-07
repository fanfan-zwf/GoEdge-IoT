<template>
  <div class="acc-panel">
    <div class="acc-toolbar">
      <el-input
        v-model="keyword"
        :placeholder="t('ezviz.keywordPlaceholder')"
        size="small"
        clearable
        class="acc-search"
        :prefix-icon="SearchIcon"
        @keyup.enter="loadAccounts"
        @clear="loadAccounts"
      />
      <el-checkbox v-model="includeDisabled" size="small" @change="loadAccounts">
        {{ t("ezviz.includeDisabled") }}
      </el-checkbox>
      <div class="spacer" />
      <el-button v-perms="'ezviz:account:del'" size="small" :icon="Delete" :disabled="!selection.length" @click="delSelected">
        {{ t("ezviz.delBatchConfirm", { n: selection.length }) }}
      </el-button>
      <el-button size="small" :icon="Refresh" @click="loadAccounts">{{ t("ezviz.refresh") }}</el-button>
      <el-button v-perms="'ezviz:account:save'" size="small" type="primary" :icon="Plus" @click="openForm()">
        {{ t("ezviz.accountAdd") }}
      </el-button>
    </div>

    <div v-if="!canList" class="acc-tip">{{ t("ezviz.noQueryPerm") }}</div>
    <div v-else class="acc-table">
      <el-table :data="rows" size="small" height="100%" @selection-change="onSelectionChange">
        <el-table-column type="selection" width="42" />
        <el-table-column :label="t('ezviz.accountName')" min-width="150">
          <template #default="{ row }">
            <div class="acc-name">{{ row.accountName }}</div>
            <div v-if="row.remark" class="acc-remark" :title="row.remark">{{ row.remark }}</div>
          </template>
        </el-table-column>
        <el-table-column prop="appKey" :label="t('ezviz.appKey')" min-width="150" show-overflow-tooltip />
        <el-table-column prop="platformDomain" :label="t('ezviz.platformDomain')" min-width="150" show-overflow-tooltip />
        <el-table-column :label="t('ezviz.enabled')" width="86" align="center">
          <template #default="{ row }">
            <el-switch
              v-model="row.enabled"
              v-perms="'ezviz:account:status'"
              size="small"
              :disabled="!canStatus"
              @change="toggleStatus(row as EzvizAccount)"
            />
          </template>
        </el-table-column>
        <el-table-column :label="t('ezviz.lastSync')" min-width="150">
          <template #default="{ row }">
            <div v-if="row.lastSyncTime" class="acc-sync">{{ row.lastSyncTime }}</div>
            <div v-else class="acc-sync acc-sync--empty">{{ t("ezviz.treeNeverSync") }}</div>
            <el-tooltip v-if="row.lastError?.msg" placement="top" :content="row.lastError.msg">
              <div class="acc-err">
                <el-icon><WarningFilled /></el-icon>
                {{ row.lastError.code || t("ezviz.lastError") }}
              </div>
            </el-tooltip>
          </template>
        </el-table-column>
        <el-table-column :label="t('common.operation')" width="170" fixed="right" align="center">
          <template #default="{ row }">
            <el-button
              v-perms="'ezviz:account:test'"
              link
              type="primary"
              size="small"
              :loading="!!testing[row.accountId]"
              @click="testAccount(row as EzvizAccount)"
            >
              {{ t("ezviz.test") }}
            </el-button>
            <el-button v-perms="'ezviz:account:save'" link type="primary" size="small" @click="openForm(row as EzvizAccount)">
              {{ t("common.edit") }}
            </el-button>
            <el-button v-perms="'ezviz:account:del'" link type="danger" size="small" @click="delAccount(row as EzvizAccount)">
              {{ t("common.del") }}
            </el-button>
          </template>
        </el-table-column>
        <template #empty>
          <span class="acc-tip">{{ t("ezviz.empty") }}</span>
        </template>
      </el-table>
    </div>

    <!-- 新增 / 编辑：appSecret 只进不出，编辑留空表示不改 -->
    <el-dialog
      v-model="formVisible"
      :title="form.id ? t('ezviz.accountEdit') : t('ezviz.accountAdd')"
      width="540px"
      append-to-body
      destroy-on-close
    >
      <el-form ref="formRef" :model="form" :rules="rules" label-width="100px">
        <el-form-item :label="t('ezviz.accountName')" prop="accountName">
          <el-input v-model="form.accountName" maxlength="100" show-word-limit :placeholder="t('ezviz.accountNamePlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('ezviz.appKey')" prop="appKey">
          <el-input v-model="form.appKey" maxlength="128" :placeholder="t('ezviz.appKeyPlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('ezviz.appSecret')" prop="appSecret">
          <el-input
            v-model="form.appSecret"
            type="password"
            show-password
            maxlength="128"
            :placeholder="form.id ? t('ezviz.appSecretPlaceholder') : ''"
          />
        </el-form-item>
        <el-form-item :label="t('ezviz.platformDomain')" prop="platformDomain">
          <el-input v-model="form.platformDomain" maxlength="128" :placeholder="t('ezviz.platformDomainPlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('ezviz.enabled')">
          <el-switch v-model="form.enabled" />
        </el-form-item>
        <el-form-item :label="t('ezviz.remark')">
          <el-input v-model="form.remark" type="textarea" :rows="2" maxlength="500" show-word-limit />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button size="small" @click="formVisible = false">{{ t("common.cancel") }}</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="submitForm">{{ t("common.confirm") }}</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { useI18n } from "vue-i18n";
import { ElMessageBox, type FormInstance, type FormRules } from "element-plus";
import { Delete, Plus, Refresh, Search as SearchIcon, WarningFilled } from "@element-plus/icons-vue";
import { hasPerms } from "@/utils/auth";
import { message } from "@/utils/message";
import { ezvizApi, type EzvizAccount, type EzvizAccountSavePayload } from "@/api/config";

defineOptions({ name: "EzvizAccountPanel" });

const emit = defineEmits<{
  (e: "changed"): void;
}>();

const { t } = useI18n();

const loading = ref(false);
const saving = ref(false);
const rows = ref<EzvizAccount[]>([]);
const selection = ref<EzvizAccount[]>([]);
const keyword = ref("");
const includeDisabled = ref(true);
const testing = reactive<Record<number, boolean>>({});

const canList = computed(() => hasPerms("ezviz:account:list"));
const canStatus = computed(() => hasPerms("ezviz:account:status"));

type FormModel = EzvizAccountSavePayload & { id?: number };

const formVisible = ref(false);
const formRef = ref<FormInstance>();
const form = reactive<FormModel>({
  id: undefined,
  accountName: "",
  appKey: "",
  appSecret: "",
  platformDomain: "https://open.ys7.com",
  enabled: true,
  remark: ""
});

function validateDomain(_rule: any, value: string, callback: (err?: Error) => void) {
  const v = (value || "").trim();
  if (!v) return callback();
  try {
    const u = new URL(v);
    if (u.protocol !== "https:" || !u.hostname) return callback(new Error(t("ezviz.platformDomainInvalid")));
  } catch {
    return callback(new Error(t("ezviz.platformDomainInvalid")));
  }
  callback();
}

const rules: FormRules = {
  accountName: [{ required: true, message: t("ezviz.accountNameRequired"), trigger: "blur" }],
  appKey: [{ required: true, message: t("ezviz.appKeyRequired"), trigger: "blur" }],
  appSecret: [
    {
      validator: (_rule: any, value: string, callback: (err?: Error) => void) => {
        // 新增必填；编辑留空表示沿用原密文（后端不会下发旧 secret）
        if (!form.id && !String(value || "").trim()) return callback(new Error(t("ezviz.appSecretRequired")));
        callback();
      },
      trigger: "blur"
    }
  ],
  platformDomain: [{ validator: validateDomain, trigger: "blur" }]
};

async function loadAccounts() {
  if (!canList.value) return;
  loading.value = true;
  try {
    const res = await ezvizApi.account.list({ keyword: keyword.value.trim(), includeDisabled: includeDisabled.value });
    rows.value = res.Data?.list || [];
  } catch {
    rows.value = [];
  } finally {
    loading.value = false;
  }
}

function onSelectionChange(list: EzvizAccount[]) {
  selection.value = list;
}

function openForm(row?: EzvizAccount) {
  form.id = row?.accountId;
  form.accountName = row?.accountName || "";
  form.appKey = row?.appKey || "";
  form.appSecret = "";
  form.platformDomain = row?.platformDomain || "https://open.ys7.com";
  form.enabled = row ? row.enabled : true;
  form.remark = row?.remark || "";
  formVisible.value = true;
}

async function submitForm() {
  if (!formRef.value) return;
  const ok = await formRef.value.validate().catch(() => false);
  if (!ok) return;
  saving.value = true;
  try {
    await ezvizApi.account.save({
      id: form.id,
      accountName: form.accountName.trim(),
      appKey: form.appKey.trim(),
      appSecret: form.appSecret?.trim() || undefined,
      platformDomain: form.platformDomain?.trim() || undefined,
      enabled: form.enabled,
      remark: form.remark
    });
    message(t("ezviz.saved"), { type: "success" });
    formVisible.value = false;
    await loadAccounts();
    emit("changed");
  } finally {
    saving.value = false;
  }
}

async function toggleStatus(row: EzvizAccount) {
  const next = row.enabled;
  try {
    await ezvizApi.account.status(row.accountId, next);
    message(`${row.accountName} ${next ? t("ezviz.statusOn") : t("ezviz.statusOff")}`, { type: "success" });
    emit("changed");
  } catch {
    // 失败回滚开关（错误提示由 http 拦截器统一弹出）
    row.enabled = !next;
  }
}

async function testAccount(row: EzvizAccount) {
  testing[row.accountId] = true;
  try {
    const res = await ezvizApi.account.test(row.accountId);
    const d = res.Data;
    if (d?.ok) {
      const time = d.expireTime ? new Date(d.expireTime).toLocaleString() : "-";
      message(t("ezviz.testOk", { time }), { type: "success" });
      emit("changed");
    } else {
      message(t("ezviz.testFail", { msg: d?.msg || "-" }), { type: "error" });
    }
  } catch {
    /* 拦截器已提示 */
  } finally {
    testing[row.accountId] = false;
  }
}

async function delAccount(row: EzvizAccount) {
  try {
    await ElMessageBox.confirm(t("ezviz.delConfirm", { name: row.accountName }), t("ezviz.accountTitle"), {
      type: "warning"
    });
  } catch {
    return;
  }
  await ezvizApi.account.del([row.accountId]);
  message(t("ezviz.deleted"), { type: "success" });
  await loadAccounts();
  emit("changed");
}

async function delSelected() {
  if (!selection.value.length) {
    message(t("ezviz.noSelection"), { type: "warning" });
    return;
  }
  try {
    await ElMessageBox.confirm(t("ezviz.delBatchConfirm", { n: selection.value.length }), t("ezviz.accountTitle"), {
      type: "warning"
    });
  } catch {
    return;
  }
  await ezvizApi.account.del(selection.value.map(r => r.accountId));
  message(t("ezviz.deleted"), { type: "success" });
  await loadAccounts();
  emit("changed");
}

// 页签首次切换进来才挂载（el-tab-pane lazy），挂载即取数
onMounted(loadAccounts);
</script>

<style lang="scss" scoped>
.acc-panel {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
}

.acc-toolbar {
  display: flex;
  flex: none;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
  padding-bottom: 10px;

  .acc-search {
    width: 220px;
  }

  .spacer {
    flex: 1 1 auto;
  }
}

.acc-table {
  flex: 1 1 auto;
  min-height: 0;
}

.acc-name {
  font-size: 13px;
  font-weight: 600;
}

.acc-remark {
  overflow: hidden;
  font-size: 11px;
  color: var(--el-text-color-secondary);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.acc-sync {
  font-size: 12px;

  &--empty {
    color: var(--el-text-color-placeholder);
  }
}

.acc-err {
  display: flex;
  gap: 4px;
  align-items: center;
  font-size: 11px;
  color: var(--el-color-danger);
}

.acc-tip {
  padding: 24px 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
  text-align: center;
}
</style>

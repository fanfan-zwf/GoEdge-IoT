<template>
  <div class="ezviz-page">
    <el-card class="box-card" shadow="never">
      <div class="page-toolbar">
        <div class="toolbar-left">
          <el-icon class="toolbar-icon"><VideoCamera /></el-icon>
          <span class="toolbar-title">{{ t("ezviz.title") }}</span>
        </div>
      </div>

      <el-tabs v-model="activeTab" class="ezviz-tabs">
        <!-- 两个子页各自独立成文件；lazy 保证首次切到才挂载，切走不销毁（播放器不被中断） -->
        <el-tab-pane :label="t('ezviz.tabMonitor')" name="monitor" lazy>
          <MonitorPanel @manage-accounts="activeTab = 'account'" />
        </el-tab-pane>
        <el-tab-pane :label="t('ezviz.tabAccount')" name="account" lazy>
          <AccountPanel @changed="onAccountChanged" />
        </el-tab-pane>
      </el-tabs>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { ref } from "vue";
import { useRoute } from "vue-router";
import { useI18n } from "vue-i18n";
import { VideoCamera } from "@element-plus/icons-vue";
import AccountPanel from "./components/AccountPanel.vue";
import MonitorPanel from "./components/MonitorPanel.vue";
import { useEzvizStore } from "./store/ezviz";

defineOptions({ name: "VideoEzviz" });

const { t } = useI18n();
const route = useRoute();
const store = useEzvizStore();

// 默认落在「视频监控」；允许 /video/ezviz?tab=account 直达账号管理
const activeTab = ref(route.query.tab === "account" ? "account" : "monitor");

/** 账号增删改 / 启停 / 测试后重拉树：后端已清 token 与设备缓存，这里强制跳过后端缓存 */
function onAccountChanged() {
  void store.loadTree({ refresh: true });
}
</script>

<style lang="scss" scoped>
.ezviz-page {
  box-sizing: border-box;
  display: flex;
  flex-direction: column;
  height: calc(100vh - 130px);
  padding: 12px;

  .box-card {
    display: flex;
    flex: 1 1 auto;
    flex-direction: column;
    min-height: 0;

    :deep(.el-card__body) {
      display: flex;
      flex: 1 1 auto;
      flex-direction: column;
      min-height: 0;
      padding: 12px;
    }
  }

  .page-toolbar {
    display: flex;
    flex: none;
    flex-wrap: wrap;
    gap: 10px;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 8px;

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
  }

  .ezviz-tabs {
    display: flex;
    flex: 1 1 auto;
    flex-direction: column;
    min-height: 0;

    :deep(.el-tabs__content) {
      flex: 1 1 auto;
      min-height: 0;
    }

    :deep(.el-tab-pane) {
      height: 100%;
    }
  }
}
</style>

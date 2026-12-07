<template>
  <!-- 左右两栏可拖拽改宽：设备树默认 300px，播放区自适应；分隔条自带拖拽热区 -->
  <el-splitter class="monitor-panel">
    <el-splitter-panel size="300px" min="220px" max="50%">
      <!-- 左：账号 → 设备 → 通道树 -->
      <el-card shadow="never" class="tree-card">
        <template #header>
          <div class="card-header">
            <span class="card-title">{{ t("ezviz.treeTitle") }}</span>
            <el-button
              v-if="canTree"
              link
              type="primary"
              size="small"
              :icon="Refresh"
              :loading="store.loadingTree"
              @click="refreshTree"
            >
              {{ t("ezviz.refresh") }}
            </el-button>
          </div>
        </template>
        <EzvizTree v-if="canTree" ref="treeRef" />
        <div v-else class="no-perm">{{ t("ezviz.treeNoPerm") }}</div>
      </el-card>
    </el-splitter-panel>

    <el-splitter-panel min="420px">
      <!-- 右：工具栏 + 网格 + 云台 -->
      <el-card shadow="never" class="play-card">
        <div class="page-toolbar">
          <div class="toolbar-left">
            <el-tag size="small" round type="info">{{ store.playingCount }} / {{ store.gridMode }}</el-tag>
            <el-tag v-if="store.channelTotal > store.lazyLoadThreshold" size="small" round type="warning">
              {{ store.channelTotal }}
            </el-tag>
          </div>
          <div class="toolbar-right">
            <el-radio-group :model-value="store.gridMode" size="small" @change="onGridChange">
              <el-radio-button :value="1">{{ t("ezviz.grid1") }}</el-radio-button>
              <el-radio-button :value="4">{{ t("ezviz.grid4") }}</el-radio-button>
            </el-radio-group>
            <el-button size="small" :icon="Refresh" :loading="store.loadingTree" @click="refreshTree">
              {{ t("ezviz.refresh") }}
            </el-button>
            <!-- 账号管理不再用侧边抽屉，切到页签内部的账号管理面板 -->
            <el-button v-if="canAccount" size="small" type="primary" :icon="Setting" @click="emit('manage-accounts')">
              {{ t("ezviz.accountManage") }}
            </el-button>
          </div>
        </div>

        <div class="play-body">
          <VideoGrid class="grid-wrap" />
          <PtzControlPanel />
        </div>
      </el-card>
    </el-splitter-panel>
  </el-splitter>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue";
import { useRoute } from "vue-router";
import { useI18n } from "vue-i18n";
import { Refresh, Setting } from "@element-plus/icons-vue";
import { hasPerms } from "@/utils/auth";
import { message } from "@/utils/message";
import EzvizTree from "./EzvizTree.vue";
import PtzControlPanel from "./PtzControlPanel.vue";
import VideoGrid from "./VideoGrid.vue";
import { useEzvizStore, type EzvizGridMode } from "../store/ezviz";

defineOptions({ name: "EzvizMonitorPanel" });

const emit = defineEmits<{
  (e: "manage-accounts"): void;
}>();

const { t } = useI18n();
const route = useRoute();
const store = useEzvizStore();

const treeRef = ref<InstanceType<typeof EzvizTree> | null>(null);

const canTree = hasPerms("ezviz:tree");
/** 账号管理页签至少要有账号列表权限才给入口 */
const canAccount = hasPerms("ezviz:account:list");

async function refreshTree() {
  await store.loadTree({ refresh: true });
  if (!store.treeError) message(t("ezviz.treeRefreshDone"), { type: "success" });
}

function onGridChange(value: string | number | boolean) {
  store.setGridMode(Number(value) as EzvizGridMode);
}

/**
 * 组态 / 菜单带参进入：/video/ezviz?accountId=&deviceSerial=&channelNo=
 * 参数缺失按普通监控页进入；通道不存在只提示不清屏。
 */
function applyRouteQuery() {
  const accountId = Number(route.query.accountId || 0);
  const deviceSerial = String(route.query.deviceSerial || "");
  const channelNo = Number(route.query.channelNo || 0);
  if (!accountId || !deviceSerial || !channelNo) return;

  const acc = store.accounts.find(a => a.accountId === accountId);
  const dev = acc?.devices?.find(d => d.deviceSerial === deviceSerial);
  const ch = dev?.channels?.find(c => c.channelNo === channelNo);
  if (!acc || !dev || !ch) {
    message(t("ezviz.routeChannelMissing"), { type: "warning" });
    return;
  }
  treeRef.value?.locateChannel(accountId, deviceSerial, channelNo);
  if (ch.status !== 1) {
    message(ch.status === 0 ? t("ezviz.channelClickOffline") : t("ezviz.channelClickOmitted"), {
      type: "warning"
    });
    return;
  }
  store.selectChannel(accountId, ch);
}

onMounted(async () => {
  if (!canTree) return;
  await store.loadTree();
  applyRouteQuery();
});

// 离开页面：销毁全部播放器（stop + destroy），云台 stop 由面板自行补发
onBeforeUnmount(() => {
  store.releaseAll();
});
</script>

<style lang="scss" scoped>
.monitor-panel {
  height: 100%;
  min-height: 0;

  /* 面板自己管滚动，避免 splitter 面板再套一层滚动条 */
  :deep(.el-splitter-panel) {
    overflow: hidden;
  }

  /* 分隔条自带 16px 拖拽热区，补上左右拖拽光标提示 */
  :deep(.el-splitter-bar__dragger) {
    cursor: col-resize;
  }

  .tree-card {
    display: flex;
    flex-direction: column;
    height: 100%;
    min-height: 0;

    :deep(.el-card__header) {
      padding: 8px 12px;
    }

    :deep(.el-card__body) {
      flex: 1 1 auto;
      min-height: 0;
      padding: 10px;
    }

    .card-header {
      display: flex;
      gap: 8px;
      align-items: center;
      justify-content: space-between;
    }

    .card-title {
      font-size: 14px;
      font-weight: 600;
    }

    .no-perm {
      padding: 24px 0;
      font-size: 13px;
      color: var(--el-text-color-secondary);
      text-align: center;
    }
  }

  .play-card {
    display: flex;
    flex-direction: column;
    height: 100%;
    min-height: 0;

    :deep(.el-card__body) {
      display: flex;
      flex: 1 1 auto;
      flex-direction: column;
      min-height: 0;
      padding: 10px;
    }
  }

  .page-toolbar {
    display: flex;
    flex: none;
    flex-wrap: wrap;
    gap: 8px;
    align-items: center;
    justify-content: space-between;
    padding-bottom: 10px;

    .toolbar-left {
      display: flex;
      gap: 8px;
      align-items: center;
    }

    .toolbar-right {
      display: flex;
      gap: 8px;
      align-items: center;
    }
  }

  .play-body {
    display: flex;
    flex: 1 1 auto;
    gap: 10px;
    align-items: stretch;
    min-height: 0;

    .grid-wrap {
      flex: 1 1 auto;
      min-width: 0;
    }
  }
}
</style>

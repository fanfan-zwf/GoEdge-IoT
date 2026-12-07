<template>
  <div class="ezviz-tree">
    <div class="tree-toolbar">
      <el-input
        v-model="store.keyword"
        :placeholder="t('ezviz.treePlaceholder')"
        size="small"
        clearable
        :prefix-icon="SearchIcon"
      />
    </div>

    <el-scrollbar class="tree-box">
      <div v-if="store.loadingTree" class="tree-tip">
        <el-icon class="is-loading"><Loading /></el-icon>
        <span>{{ t("ezviz.slotLoading") }}</span>
      </div>
      <div v-else-if="store.treeError" class="tree-tip tree-tip--error">
        <span>{{ store.treeError }}</span>
      </div>
      <div v-else-if="!store.accounts.length" class="tree-tip">
        <span>{{ t("ezviz.treeEmpty") }}</span>
      </div>
      <el-tree
        v-else
        :key="treeKey"
        ref="treeRef"
        :data="treeNodes"
        node-key="key"
        :props="{ label: 'label', children: 'children' }"
        :default-expanded-keys="expandedKeys"
        :current-node-key="currentKey"
        highlight-current
        :expand-on-click-node="true"
        @node-click="onNodeClick"
      >
        <template #default="{ data }">
          <!-- 账号 -->
          <span v-if="data.type === 'account'" class="node node--account">
            <el-icon class="node-icon"><OfficeBuilding /></el-icon>
            <span class="node-label" :title="data.label">{{ data.label }}</span>
            <el-tooltip v-if="data.account.error || data.account.lastError?.msg" placement="top">
              <template #content>
                <div class="tip-block">{{ data.account.error || data.account.lastError.msg }}</div>
              </template>
              <span class="node-badge node-badge--error">
                <el-icon><WarningFilled /></el-icon>
                {{ t("ezviz.treeErrorBadge") }}
              </span>
            </el-tooltip>
            <span v-else class="node-meta">
              {{ data.account.lastSyncTime ? t("ezviz.treeLastSync", { time: data.account.lastSyncTime }) : t("ezviz.treeNeverSync") }}
            </span>
          </span>

          <!-- 设备：只展开 / 折叠，不触发播放 -->
          <span v-else-if="data.type === 'device'" class="node node--device">
            <span class="dot" :class="data.device.status === 1 ? 'dot--online' : 'dot--offline'" />
            <el-icon class="node-icon"><VideoCamera /></el-icon>
            <span class="node-label" :title="data.label">{{ data.label }}</span>
            <span v-if="data.device.deviceType" class="node-meta">{{ data.device.deviceType }}</span>
            <el-button
              link
              type="primary"
              size="small"
              class="node-refresh"
              :loading="!!refreshing[data.key]"
              :title="t('ezviz.treeRefresh')"
              @click.stop="refreshDevice(data)"
            >
              <el-icon><Refresh /></el-icon>
            </el-button>
          </span>

          <!-- 通道：在线可播；离线 / 未上报置灰并拦截 -->
          <span v-else class="node node--channel" :class="{ 'node--offline': data.channel.status !== 1 }">
            <span class="dot" :class="data.channel.status === 1 ? 'dot--online' : 'dot--offline'" />
            <el-icon v-if="data.channel.isEncrypt === 1" class="node-lock"><Lock /></el-icon>
            <span class="node-label" :title="data.label">{{ data.label }}</span>
            <img v-if="data.channel.picUrl" class="node-pic" :src="data.channel.picUrl" alt="" loading="lazy" />
          </span>
        </template>
      </el-tree>
    </el-scrollbar>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import {
  Loading,
  Lock,
  OfficeBuilding,
  Refresh,
  Search as SearchIcon,
  VideoCamera,
  WarningFilled
} from "@element-plus/icons-vue";
import { message } from "@/utils/message";
import type { EzvizChannel, EzvizDevice, EzvizTreeAccount } from "@/api/config";
import { useEzvizStore } from "../store/ezviz";

defineOptions({ name: "EzvizTree" });

const { t } = useI18n();
const store = useEzvizStore();

interface TreeNode {
  key: string;
  label: string;
  type: "account" | "device" | "channel";
  accountId: number;
  account?: EzvizTreeAccount;
  device?: EzvizDevice;
  channel?: EzvizChannel;
  children?: TreeNode[];
}

const treeKey = ref(0);
const currentKey = ref("");
/** 单设备刷新中标记（key = device:{serial}） */
const refreshing = reactive<Record<string, boolean>>({});

/** 搜索命中展开的分支；无关键字时只展开账号层 */
const expandedKeys = ref<string[]>([]);

function channelLabel(ch: EzvizChannel) {
  return ch.channelName || t("ezviz.channelDefaultName", { no: ch.channelNo });
}

/** 本地过滤组树：账号命中 → 全留；设备命中 → 全通道；否则按通道名 / 通道号命中 */
function buildTree(keyword: string): TreeNode[] {
  const low = keyword.trim().toLowerCase();
  const nodes: TreeNode[] = [];
  for (const acc of store.accounts) {
    const accHit =
      !low || [acc.accountName, acc.appKey].some(v => String(v || "").toLowerCase().includes(low));
    const devNodes: TreeNode[] = [];
    for (const dev of acc.devices || []) {
      const devHit =
        !low || [dev.deviceName, dev.deviceSerial].some(v => String(v || "").toLowerCase().includes(low));
      const chNodes: TreeNode[] = [];
      for (const ch of dev.channels || []) {
        const chHit =
          accHit ||
          devHit ||
          [ch.channelName, `通道${ch.channelNo}`, String(ch.channelNo)].some(v =>
            String(v || "").toLowerCase().includes(low)
          );
        if (!chHit) continue;
        chNodes.push({
          key: `channel:${acc.accountId}:${dev.deviceSerial}:${ch.channelNo}`,
          label: channelLabel(ch),
          type: "channel",
          accountId: acc.accountId,
          account: acc,
          device: dev,
          channel: ch
        });
      }
      if (!devHit && !chNodes.length) continue;
      devNodes.push({
        key: `device:${acc.accountId}:${dev.deviceSerial}`,
        label: dev.deviceName || dev.deviceSerial,
        type: "device",
        accountId: acc.accountId,
        account: acc,
        device: dev,
        children: chNodes
      });
    }
    if (!accHit && !devNodes.length) continue;
    nodes.push({
      key: `account:${acc.accountId}`,
      label: acc.accountName,
      type: "account",
      accountId: acc.accountId,
      account: acc,
      children: devNodes
    });
  }
  return nodes;
}

const treeNodes = computed(() => buildTree(store.keyword));

/** 关键字变化：收集命中分支的全部父节点 key 并重建树（el-tree 默认展开只认初始化） */
watch(
  () => store.keyword,
  () => {
    const keys: string[] = [];
    const walk = (list: TreeNode[]) => {
      list.forEach(n => {
        if (n.children?.length) {
          keys.push(n.key);
          walk(n.children);
        }
      });
    };
    walk(treeNodes.value);
    expandedKeys.value = keys;
    treeKey.value++;
  }
);

// 树数据刷新：保持展开状态；搜索中同样重建以套用新数据
watch(
  () => store.accounts,
  () => {
    if (!store.keyword) {
      expandedKeys.value = store.accounts.map(acc => `account:${acc.accountId}`);
      treeKey.value++;
    }
  }
);

async function refreshDevice(node: TreeNode) {
  if (!node.device) return;
  refreshing[node.key] = true;
  try {
    await store.refreshDeviceChannels(node.accountId, node.device.deviceSerial);
    message(t("ezviz.treeRefreshDone"), { type: "success" });
  } catch {
    /* 错误已由 http 拦截器统一提示 */
  } finally {
    refreshing[node.key] = false;
  }
}

function onNodeClick(node: TreeNode) {
  if (node.type === "account") {
    store.activeAccountId = node.accountId;
    return;
  }
  // 设备节点只负责展开 / 折叠
  if (node.type === "device") return;
  const ch = node.channel;
  if (!ch) return;
  if (ch.status !== 1) {
    message(ch.status === 0 ? t("ezviz.channelClickOffline") : t("ezviz.channelClickOmitted"), {
      type: "warning"
    });
    return;
  }
  currentKey.value = node.key;
  store.selectChannel(node.accountId, ch);
}

/** 供父页面：按外部给定通道定位高亮（组态跳转带参进入时用） */
function locateChannel(accountId: number, deviceSerial: string, channelNo: number) {
  currentKey.value = `channel:${accountId}:${deviceSerial}:${channelNo}`;
}

defineExpose({ locateChannel });
</script>

<style lang="scss" scoped>
.ezviz-tree {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;

  .tree-toolbar {
    padding: 0 0 8px;
  }

  .tree-box {
    flex: 1 1 auto;
    min-height: 0;
  }

  .tree-tip {
    display: flex;
    flex-direction: column;
    gap: 8px;
    align-items: center;
    justify-content: center;
    padding: 28px 8px;
    font-size: 13px;
    color: var(--el-text-color-secondary);
    text-align: center;

    &--error {
      color: var(--el-color-danger);
    }
  }

  :deep(.el-tree-node__content) {
    height: 30px;
  }
}

.node {
  display: flex;
  flex: 1 1 auto;
  gap: 5px;
  align-items: center;
  min-width: 0;
  padding-right: 4px;
  font-size: 13px;

  .node-icon {
    flex: none;
    color: var(--el-text-color-secondary);
  }

  .node-label {
    flex: 1 1 auto;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .node-meta {
    flex: none;
    font-size: 11px;
    color: var(--el-text-color-placeholder);
  }

  &--account {
    font-weight: 600;
  }

  &--channel {
    font-weight: 400;
  }

  &--offline {
    color: var(--el-text-color-placeholder);
  }

  .node-lock {
    flex: none;
    font-size: 12px;
    color: var(--el-color-warning);
  }

  .node-pic {
    flex: none;
    width: 32px;
    height: 18px;
    object-fit: cover;
    background: var(--el-fill-color);
    border-radius: 2px;
  }

  .node-refresh {
    flex: none;
    padding: 0 2px;
    opacity: 0.65;

    &:hover {
      opacity: 1;
    }
  }
}

.node-badge {
  display: inline-flex;
  flex: none;
  gap: 2px;
  align-items: center;
  font-size: 11px;
  font-weight: 400;

  &--error {
    color: var(--el-color-danger);
  }
}

.dot {
  flex: none;
  width: 7px;
  height: 7px;
  border-radius: 50%;

  &--online {
    background: #35c46a;
  }

  &--offline {
    background: var(--el-text-color-placeholder);
  }
}

.tip-block {
  max-width: 320px;
  word-break: break-all;
}
</style>

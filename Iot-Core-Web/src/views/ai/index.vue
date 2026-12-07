<!--
  AI 智能问答页（/ai/chat）：左侧会话列表 + 右侧聊天区。
  能否使用由 ai:* 权限码决定（无 ai:chat 时输入框禁用），菜单本身对所有登录用户可见。
-->
<template>
  <div class="ai-page">
    <el-splitter class="ai-page__splitter">
      <!-- 左栏：会话列表（无 ai:conversation:query 权限时整栏不渲染） -->
      <el-splitter-panel
        v-if="canQuery && !isNarrow"
        v-model:size="sideWidth"
        :min="240"
        :max="560"
        class="ai-page__pane ai-page__pane--side"
      >
        <aside class="ai-side">
          <div class="ai-side__head">
            <span class="ai-side__title">{{ t("ai.conversations") }}</span>
            <el-button v-if="canChat" link type="primary" :icon="Plus" @click="startNew">
              {{ t("ai.newChat") }}
            </el-button>
          </div>
          <el-input
            v-model="keyword"
            clearable
            :prefix-icon="Search"
            class="ai-side__search"
            :placeholder="t('ai.searchPlaceholder')"
            @keyup.enter="reload"
            @clear="reload"
          />
          <el-scrollbar v-loading="loadingList" class="ai-side__body">
            <div
              v-for="c in conversations"
              :key="c.conversationKey"
              class="ai-conv"
              :class="{ 'is-active': c.conversationKey === activeKey }"
              @click="openConversation(c.conversationKey)"
            >
              <div class="ai-conv__body">
                <div class="ai-conv__title">{{ c.title || t("ai.newChat") }}</div>
                <div class="ai-conv__meta">
                  <span>{{ c.updatedAt }}</span>
                  <span>{{ t("ai.messageCount", { n: c.msgCount }) }}</span>
                </div>
              </div>
              <!-- 操作收进「…」：鼠标不在时不再摆一排图标；点击展开继续/分享/删除 -->
              <span
                v-if="canFork || canShare || canDel"
                class="ai-conv__more"
                @click.stop
              >
                <el-dropdown
                  trigger="click"
                  placement="bottom-end"
                  @command="cmd => onConvCommand(cmd, c)"
                >
                  <el-button link :icon="MoreFilled" :title="t('ai.more')" />
                  <template #dropdown>
                    <el-dropdown-menu>
                      <el-dropdown-item v-if="canFork" command="fork" :icon="ChatLineSquare">
                        {{ t("ai.continueInNew") }}
                      </el-dropdown-item>
                      <el-dropdown-item v-if="canShare" command="share" :icon="Share">
                        {{ t("ai.share") }}
                      </el-dropdown-item>
                      <el-dropdown-item v-if="canDel" command="delete" :icon="Delete" divided>
                        {{ t("ai.deleteChat") }}
                      </el-dropdown-item>
                    </el-dropdown-menu>
                  </template>
                </el-dropdown>
              </span>
            </div>
            <el-empty
              v-if="!loadingList && !conversations.length"
              :description="t('ai.noConversation')"
              :image-size="56"
            />
            <div v-if="hasMore" class="ai-side__more">
              <el-button link type="primary" :loading="loadingList" @click="loadMore">
                {{ t("ai.loadMore") }}
              </el-button>
            </div>
          </el-scrollbar>
        </aside>
      </el-splitter-panel>

      <!-- 右栏：聊天面板 -->
      <el-splitter-panel class="ai-page__pane ai-page__pane--main">
        <section class="ai-main">
          <header class="ai-main__head">
            <el-icon class="ai-main__icon"><ChatDotRound /></el-icon>
            <span class="ai-main__title">{{ t("ai.title") }}</span>
            <el-tag v-if="activeTitle" size="small" effect="plain" class="ai-main__tag">{{ activeTitle }}</el-tag>
            <div class="ai-main__actions">
              <el-button
                v-if="canShare && activeKey"
                :icon="Share"
                circle
                :title="t('ai.share')"
                @click="openShare()"
              />
              <el-button
                v-if="canFork && activeKey"
                :icon="ChatLineSquare"
                circle
                :title="t('ai.continueInNew')"
                :loading="forking === activeKey"
                @click="forkActive()"
              />
              <!-- 宽屏只保留左栏「新对话」，不在右栏重复；窄屏左栏不渲染，此处兜底 -->
              <el-button v-if="canChat && isNarrow" :icon="Plus" circle :title="t('ai.newChat')" @click="startNew" />
            </div>
          </header>
          <AiChatPanel ref="chatRef" class="ai-main__panel" @created="onCreated" @finished="onFinished" />
        </section>
      </el-splitter-panel>
    </el-splitter>

    <ShareDialog
      v-model="shareVisible"
      :conversation-key="shareTarget?.conversationKey || ''"
      :share-key="shareTarget?.shareKey"
      :share-expire-at="shareTarget?.shareExpireAt"
      @updated="onShareUpdated"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useMediaQuery } from "@vueuse/core";
import { useI18n } from "vue-i18n";
import { ElMessage, ElMessageBox } from "element-plus";
import { ChatDotRound, ChatLineSquare, Delete, MoreFilled, Plus, Search, Share } from "@element-plus/icons-vue";
import { aiApi } from "@/api/ai";
import type { AiConversationItem } from "@/api/ai";
import { hasPerms } from "@/utils/auth";
import AiChatPanel from "./components/AiChatPanel.vue";
import ShareDialog from "./components/ShareDialog.vue";

defineOptions({ name: "AiChat" });

const { t } = useI18n();

const canChat = computed(() => hasPerms("ai:chat"));
const canQuery = computed(() => hasPerms("ai:conversation:query"));
const canDel = computed(() => hasPerms("ai:conversation:del"));
const canFork = computed(() => hasPerms("ai:conversation:fork"));
const canShare = computed(() => hasPerms("ai:conversation:share"));

const chatRef = ref<InstanceType<typeof AiChatPanel>>();

const conversations = ref<AiConversationItem[]>([]);
const loadingList = ref(false);
const keyword = ref("");
const page = ref(1);
const total = ref(0);
const activeKey = ref("");
const PAGE_SIZE = 30;

const hasMore = computed(() => conversations.value.length < total.value);
const activeTitle = computed(() => conversations.value.find(c => c.conversationKey === activeKey.value)?.title || "");
/** 当前会话在列表中的条目（分享弹窗回显 shareKey / 过期时间） */
const activeItem = computed(() => conversations.value.find(c => c.conversationKey === activeKey.value));

/** 左栏宽度：el-splitter 拖拽后持久化，刷新保持；范围与面板 min/max 一致 */
const SIDE_WIDTH_KEY = "ai-side-width-v2";
const SIDE_WIDTH_MIN = 240;
const SIDE_WIDTH_MAX = 560;
function readSideWidth(): number {
  const saved = Number(localStorage.getItem(SIDE_WIDTH_KEY));
  return Number.isFinite(saved) && saved >= SIDE_WIDTH_MIN && saved <= SIDE_WIDTH_MAX ? saved : 340;
}
const sideWidth = ref(readSideWidth());
watch(sideWidth, v => {
  const w = Math.round(Number(v));
  if (Number.isFinite(w)) localStorage.setItem(SIDE_WIDTH_KEY, String(w));
});

/** 窄屏（手机）不渲染左栏面板，避免 splitter 把聊天区挤没 */
const isNarrow = useMediaQuery("(max-width: 768px)");

/** 分享弹窗可见性 / 当前分享目标 / 正在 fork 的会话 key */
const shareVisible = ref(false);
const shareTarget = ref<AiConversationItem | null>(null);
const forking = ref("");

/** 打开分享弹窗：默认分享当前会话，也可从会话列表项直接发起 */
function openShare(item?: AiConversationItem) {
  const target = item || activeItem.value;
  if (!target) return;
  shareTarget.value = target;
  shareVisible.value = true;
}

/** 拉会话列表；reset=true 时从头加载（搜索/刷新） */
async function load(reset = false) {
  if (!canQuery.value) return;
  if (reset) page.value = 1;
  loadingList.value = true;
  try {
    const res = await aiApi.conversationQuery({ page: page.value, pageSize: PAGE_SIZE, keyword: keyword.value.trim() });
    const data = res?.Data;
    const list = data?.list || [];
    conversations.value = reset ? list : [...conversations.value, ...list];
    total.value = data?.total || 0;
  } catch {
    if (reset) {
      conversations.value = [];
      total.value = 0;
    }
  } finally {
    loadingList.value = false;
  }
}

function reload() {
  void load(true);
}

function loadMore() {
  page.value += 1;
  void load();
}

function openConversation(key: string) {
  activeKey.value = key;
  void chatRef.value?.openConversation(key);
}

function startNew() {
  activeKey.value = "";
  chatRef.value?.startNew();
}

/** 新建会话成功（收到 meta）：先占位插到顶部，再拉一次真实标题 */
function onCreated(key: string) {
  activeKey.value = key;
  conversations.value.unshift({
    conversationKey: key,
    title: t("ai.newChat"),
    msgCount: 2,
    lastTag: "",
    updatedAt: new Date().toLocaleString("zh-CN", { hour12: false })
  });
  total.value += 1;
  // 标题是首条用户消息前 20 字，服务端落库后异步刷新一次即可
  window.setTimeout(reload, 600);
}

/** 一轮问答结束：更新排序与消息条数 */
function onFinished() {
  reload();
}

/** 头部「继续」：以当前打开的会话为源 */
function forkActive() {
  if (activeItem.value) void forkConversation(activeItem.value);
}

/** 在新对话中继续：复制全部历史消息（含思考过程）到新会话，刷新列表并直接打开 */
async function forkConversation(item: AiConversationItem) {
  if (forking.value) return;
  forking.value = item.conversationKey;
  try {
    const res = await aiApi.conversationFork({ conversationKey: item.conversationKey });
    const data = res?.Data;
    if (!data?.conversationKey) return;
    await load(true);
    openConversation(data.conversationKey);
    ElMessage.success(t("ai.continueSuccess"));
  } catch {
    /* 拦截器已提示 */
  } finally {
    forking.value = "";
  }
}

/** 会话项「…」菜单：继续 / 分享 / 删除 */
function onConvCommand(cmd: string, item: AiConversationItem) {
  if (cmd === "fork") void forkConversation(item);
  else if (cmd === "share") openShare(item);
  else if (cmd === "delete") void removeConversation(item);
}

/** 分享弹窗变更：就地更新目标会话的分享状态，避免整页重载 */
function onShareUpdated(payload: { shareKey: string; shareExpireAt: string } | null) {
  const target = shareTarget.value;
  if (!target) return;
  target.shareKey = payload?.shareKey || "";
  target.shareExpireAt = payload?.shareExpireAt || "";
}

async function removeConversation(item: AiConversationItem) {
  try {
    await ElMessageBox.confirm(t("ai.deleteConfirm"), t("ai.deleteChat"), {
      type: "warning",
      confirmButtonText: t("ai.submit"),
      cancelButtonText: t("ai.cancel")
    });
  } catch {
    return; // 用户取消
  }
  try {
    await aiApi.conversationDel([item.conversationKey]);
    conversations.value = conversations.value.filter(c => c.conversationKey !== item.conversationKey);
    total.value = Math.max(0, total.value - 1);
    // 删的是当前会话：清空右侧，避免继续往已删除会话里发消息
    if (activeKey.value === item.conversationKey) startNew();
    ElMessage.success(t("ai.deleteSuccess"));
  } catch {
    /* 拦截器已提示 */
  }
}

onMounted(reload);
</script>

<style scoped lang="scss">
.ai-page {
  box-sizing: border-box;
  height: calc(100vh - 190px);
  min-height: 460px;
  /* 整体一个外框：避免左右两张卡片边框 + 拖拽区看起来“两条边挤在一起” */
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 8px;
  background: var(--el-bg-color);
  overflow: hidden;
}

/* 左栏（会话记录）/ 右栏可拖拽；宽度由 el-splitter 管理并持久化 */
.ai-page__splitter {
  height: 100%;

  :deep(.el-splitter-bar__dragger) {
    cursor: col-resize;
  }
}

.ai-page__pane {
  height: 100%;
  min-width: 0;
  overflow: hidden;
}

.ai-side {
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
  height: 100%;
  min-height: 0;
  padding: 12px;
  background: var(--el-fill-color-lighter);

  &__head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 8px;
  }

  &__title {
    font-size: 15px;
    font-weight: 600;
  }

  &__search {
    margin-bottom: 8px;
  }

  &__body {
    flex: 1;
    min-height: 0;
  }

  &__more {
    padding: 6px 0;
    text-align: center;
  }
}

.ai-conv {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 8px 4px 8px 10px;
  border-radius: 6px;
  cursor: pointer;
  transition: background-color 0.15s;

  &:hover {
    background: var(--el-fill-color);
  }

  &.is-active {
    background: var(--el-color-primary-light-9);
  }

  /* 左侧文字区：宽度自适应，超出省略，不与右侧操作图标抢位置 */
  &__body {
    flex: 1;
    min-width: 0;
  }

  &__title {
    font-size: 13px;
    line-height: 18px;
    color: var(--el-text-color-primary);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  &__meta {
    display: flex;
    flex-wrap: wrap;
    gap: 0 8px;
    margin-top: 2px;
    font-size: 12px;
    line-height: 16px;
    color: var(--el-text-color-secondary);
  }

  /* 右侧「…」：默认淡显占位，点开才是完整菜单 */
  &__more {
    flex: none;
    display: flex;
    align-items: center;
    opacity: 0.6;
    transition: opacity 0.15s;

    :deep(.el-button) {
      margin-left: 0;
      padding: 2px 4px;
      height: auto;
      font-size: 15px;
      color: var(--el-text-color-secondary);
    }

    &:hover {
      opacity: 1;
    }
  }

  &.is-active &__more {
    opacity: 1;
  }
}

.ai-main {
  box-sizing: border-box;
  height: 100%;
  min-width: 0;
  display: flex;
  flex-direction: column;
  min-height: 0;
  background: var(--el-bg-color);
  overflow: hidden;

  &__head {
    flex: none;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 14px;
    border-bottom: 1px solid var(--el-border-color-lighter);
  }

  &__icon {
    color: var(--el-color-primary);
  }

  &__title {
    font-size: 15px;
    font-weight: 600;
  }

  &__tag {
    max-width: 320px;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  &__actions {
    margin-left: auto;
    display: flex;
    align-items: center;
    gap: 6px;
  }

  &__panel {
    flex: 1;
    min-height: 0;
  }
}

</style>

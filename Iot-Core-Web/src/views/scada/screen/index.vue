<!--
  日期 2026-11-22
  作者：范范zwf
  作用：【组态画面】画面列表管理页：项目筛选、新建/复制/删除
  编辑与预览都在框架标签栏里打开（utils/open-tab.ts），不在侧边栏菜单。
-->
<template>
  <!-- 页面根容器：上方筛选工具条 + 下方画面表格，纵向排列 -->
  <div class="scada-screen">
    <!-- 筛选工具条：项目筛选、项目维护入口、关键字/状态检索、新建画面 -->
    <el-card shadow="never" class="tool-card">
      <div class="tools">
        <!-- 项目下拉：选中后只显示该项目下的画面；可清空表示全部项目。选项显示「项目名（项目编码）」 -->
        <el-select
          v-model="projectId"
          clearable
          filterable
          class="project-pick"
          :placeholder="t('scada.allProjects')"
          @change="onProjectChange"
        >
          <el-option v-for="p in projects" :key="p.id" :label="`${p.projectName}（${p.projectCode}）`" :value="p.id" />
        </el-select>
        <!-- 打开右侧抽屉，维护项目（新增/编辑/删除） -->
        <el-button :icon="FolderOpened" @click="openProjects">{{ t("scada.projectManage") }}</el-button>

        <!-- 画面关键字搜索框：回车或点「查询」生效，清空即重新加载 -->
        <el-input
          v-model="keyword"
          class="kw"
          clearable
          :placeholder="t('scada.screenKeyword')"
          @keyup.enter="reload"
          @clear="reload"
        />
        <!-- 状态筛选：草稿 / 已发布 / 已下线，清空为全部 -->
        <el-select v-model="status" clearable class="st" :placeholder="t('scada.statusAll')">
          <el-option :label="t('scada.vDraft')" value="draft" />
          <el-option :label="t('scada.statusOn')" value="published" />
          <el-option :label="t('scada.statusOffline')" value="offline" />
        </el-select>
        <!-- 类型筛选：2D 组态 / 3D 场景；清空为全部类型（hybrid 暂未开放，不出选项） -->
        <el-select v-model="sceneType" clearable class="st" :placeholder="t('scada.typeAll')" @change="reload">
          <el-option :label="t('scada.type2d')" value="2d" />
          <el-option :label="t('scada.type3d')" value="3d" />
        </el-select>
        <!-- 按当前筛选条件重新查询（回到第一页） -->
        <el-button :icon="Search" @click="reload">{{ t("common.search") }}</el-button>
        <!-- 清空关键字/状态并恢复默认分页后重新加载 -->
        <el-button :icon="Refresh" @click="resetQuery">{{ t("common.reset") }}</el-button>

        <div class="grow" />
        <!-- 新建画面：未选项目时禁用（画面必须挂在某个项目下）；点击弹出元信息表单 -->
        <el-button v-perms="'scada:scene:save'" type="primary" :icon="Plus" :disabled="!projectId" @click="openCreate">
          {{ t("scada.screenAdd") }}
        </el-button>
      </div>
    </el-card>

    <!-- 画面数据表：展示当前筛选结果，固定表头 + 超出滚动，底部带分页 -->
    <el-card shadow="never" class="table-card">
      <el-table v-loading="loading" :data="rows" border size="small" :max-height="tableHeight" class="scene-table">
        <!-- 列：画面编码（唯一标识，后端接口按它定位画面） -->
        <el-table-column :label="t('scada.code')" prop="sceneCode" width="160" show-overflow-tooltip />
        <!-- 列：画面名称，点击文字直接进入编辑器 -->
        <el-table-column :label="t('scada.screenName')" prop="sceneName" min-width="160" show-overflow-tooltip>
          <template #default="s">
            <span class="scene-link" @click="edit(s.row as ScadaScene)">{{ s.row.sceneName }}</span>
          </template>
        </el-table-column>
        <!-- 列：画面类型，2D 走 SVG 组态编辑器，3D 走 three.js 场景编辑器 -->
        <el-table-column :label="t('scada.screenType')" width="92" align="center">
          <template #default="s">
            <el-tag :type="s.row.sceneType === '3d' ? 'success' : 'info'" size="small" effect="plain">
              {{ typeLabel(s.row.sceneType as ScadaSceneType) }}
            </el-tag>
          </template>
        </el-table-column>
        <!-- 列：所属项目名称 -->
        <el-table-column :label="t('scada.project')" prop="projectName" width="130" show-overflow-tooltip />
        <!-- 列：画布尺寸，显示为「宽 × 高」像素 -->
        <el-table-column :label="t('scada.canvasSize')" width="110" align="center">
          <template #default="s">{{ s.row.stageWidth }} × {{ s.row.stageHeight }}</template>
        </el-table-column>
        <!-- 列：状态标签（草稿黄 / 已发布绿 / 已下线灰） -->
        <el-table-column :label="t('scada.status')" width="90" align="center">
          <template #default="s">
            <el-tag :type="STATUS_TYPE[s.row.status as ScadaSceneStatus]" size="small" effect="plain">
              {{ statusLabel(s.row.status) }}
            </el-tag>
          </template>
        </el-table-column>
        <!-- 列：当前发布版本号，未发布过显示「—」 -->
        <el-table-column :label="t('scada.version')" width="72" align="center">
          <template #default="s">{{ s.row.versionNo ? `v${s.row.versionNo}` : "—" }}</template>
        </el-table-column>
        <!-- 列：最后更新时间 -->
        <el-table-column :label="t('scada.updateTime')" prop="updateTime" width="160" />

        <!-- 操作列（固定在右侧）：编辑 / 预览 / 「更多」下拉（复制、发布、下线、删除） -->
        <el-table-column :label="t('common.operation')" width="214" fixed="right">
          <template #default="s">
            <div class="op-btns">
              <!-- 进入组态编辑器编辑该画面 -->
              <el-button link type="primary" size="small" @click="edit(s.row as ScadaScene)">
                {{ t("scada.actionEdit") }}
              </el-button>
              <!-- 在框架标签页打开运行页预览（实时数据） -->
              <el-button link size="small" @click="preview(s.row as ScadaScene)">{{ t("scada.edPreview") }}</el-button>
              <el-dropdown trigger="click" @command="(cmd: string) => onCommand(cmd, s.row as ScadaScene)">
                <el-button link size="small">
                  {{ t("scada.actionMore") }}
                  <el-icon><ArrowDown /></el-icon>
                </el-button>
                <!-- 下拉菜单项按权限码控制可用性；下线额外要求当前状态为「已发布」 -->
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item command="copy" :disabled="!hasPerms('scada:scene:copy')">
                      {{ t("scada.actionCopy") }}
                    </el-dropdown-item>
                    <el-dropdown-item command="publish" :disabled="!hasPerms('scada:scene:publish')">
                      {{ t("scada.actionPublish") }}
                    </el-dropdown-item>
                    <el-dropdown-item
                      command="offline"
                      :disabled="!hasPerms('scada:scene:offline') || s.row.status !== 'published'"
                    >
                      {{ t("scada.actionOffline") }}
                    </el-dropdown-item>
                    <el-dropdown-item command="del" divided :disabled="!hasPerms('scada:scene:del')">
                      {{ t("common.del") }}
                    </el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
            </div>
          </template>
        </el-table-column>
      </el-table>

      <!-- 分页器：切换每页条数或页码时重新请求列表 -->
      <el-pagination
        v-model:current-page="pg.page"
        v-model:page-size="pg.pageSize"
        class="pager"
        :page-sizes="[10, 20, 50, 100]"
        :total="total"
        layout="total, sizes, prev, pager, next, jumper"
        @size-change="onSizeChange"
        @current-change="load"
      />
    </el-card>

    <!-- 新建画面：只收元信息，内容交给编辑器首次保存时创建 -->
    <el-dialog v-model="createVisible" :title="t('scada.screenAdd')" width="460px" append-to-body>
      <el-form label-width="96px">
        <el-form-item :label="t('scada.code')" :error="createCodeError">
          <el-input
            v-model="createForm.sceneCode"
            maxlength="64"
            :placeholder="t('scada.codePlaceholder')"
            @input="codeTouched = true"
          >
            <template #append>
              <el-button :disabled="!createForm.sceneName.trim()" @click="fillCode">
                {{ t("scada.codeAuto") }}
              </el-button>
            </template>
          </el-input>
        </el-form-item>
        <el-form-item :label="t('scada.screenName')" required>
          <el-input v-model="createForm.sceneName" maxlength="60" />
        </el-form-item>
        <!-- 画面类型：2D 组态（SVG）/ 3D 场景（three.js + GLB）；建立后不可修改 -->
        <el-form-item :label="t('scada.screenType')">
          <el-radio-group v-model="createForm.sceneType">
            <el-radio-button value="2d">{{ t("scada.type2d") }}</el-radio-button>
            <el-radio-button value="3d">{{ t("scada.type3d") }}</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item :label="t('scada.canvasWidth')">
          <el-input-number v-model="createForm.width" :min="320" :max="7680" :controls="false" />
        </el-form-item>
        <el-form-item :label="t('scada.canvasHeight')">
          <el-input-number v-model="createForm.height" :min="240" :max="4320" :controls="false" />
        </el-form-item>
        <el-form-item :label="t('scada.edBackground')">
          <el-color-picker v-model="createForm.bgColor" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createVisible = false">{{ t("common.cancel") }}</el-button>
        <el-button type="primary" @click="doCreate">{{ t("scada.createAndEdit") }}</el-button>
      </template>
    </el-dialog>

    <!-- 复制画面弹窗：为副本填写新的编码/名称，后端连同画面正文一起克隆 -->
    <el-dialog v-model="copyVisible" :title="t('scada.copySceneTitle')" width="440px" append-to-body>
      <el-alert :title="t('scada.copyTip')" type="info" :closable="false" show-icon class="copy-tip" />
      <el-form label-width="96px">
        <el-form-item :label="t('scada.newCode')" required :error="copyCodeError">
          <el-input v-model="copyForm.sceneCode" maxlength="64" />
        </el-form-item>
        <el-form-item :label="t('scada.newName')" required>
          <el-input v-model="copyForm.sceneName" maxlength="60" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="copyVisible = false">{{ t("common.cancel") }}</el-button>
        <el-button type="primary" @click="doCopy">{{ t("common.confirm") }}</el-button>
      </template>
    </el-dialog>

    <!-- 项目管理抽屉：从右侧滑出，列出全部项目并支持新增/编辑/删除 -->
    <el-drawer v-model="projectDrawer" :title="t('scada.projectManage')" size="560px">
      <div class="drawer-tools">
        <!-- 新增项目按钮（需 scada:project:save 权限） -->
        <el-button v-perms="'scada:project:save'" type="primary" size="small" :icon="Plus" @click="openProjectForm()">
          {{ t("scada.projectAdd") }}
        </el-button>
      </div>
      <!-- 项目列表表格：编码 / 名称 / 排序号 / 操作 -->
      <el-table :data="projects" border size="small">
        <el-table-column :label="t('scada.projectKey')" prop="projectCode" width="140" show-overflow-tooltip />
        <el-table-column :label="t('scada.projectName')" prop="projectName" min-width="130" show-overflow-tooltip />
        <el-table-column :label="t('scada.sortNo')" prop="sort" width="70" align="center" />
        <el-table-column :label="t('common.operation')" width="130" align="center">
          <template #default="s">
            <div class="op-btns">
              <el-button
                v-perms="'scada:project:save'"
                link
                size="small"
                type="primary"
                @click="openProjectForm(s.row as ScadaProject)"
              >
                {{ t("common.edit") }}
              </el-button>
              <el-button
                v-perms="'scada:project:del'"
                link
                size="small"
                type="danger"
                @click="delProject(s.row as ScadaProject)"
              >
                {{ t("common.del") }}
              </el-button>
            </div>
          </template>
        </el-table-column>
      </el-table>
    </el-drawer>

    <!-- 项目新增/编辑弹窗：有 id 为编辑（编码不可改），无 id 为新增 -->
    <el-dialog
      v-model="projectFormVisible"
      :title="projectForm.id ? t('scada.projectEdit') : t('scada.projectAdd')"
      width="440px"
      append-to-body
    >
      <el-form label-width="96px">
        <el-form-item :label="t('scada.projectKey')" required>
          <el-input v-model="projectForm.projectCode" maxlength="64" :disabled="!!projectForm.id" />
        </el-form-item>
        <el-form-item :label="t('scada.projectName')" required>
          <el-input v-model="projectForm.projectName" maxlength="60" />
        </el-form-item>
        <el-form-item :label="t('scada.remark')">
          <el-input v-model="projectForm.description" type="textarea" :rows="2" maxlength="200" />
        </el-form-item>
        <el-form-item :label="t('scada.sortNo')">
          <el-input-number v-model="projectForm.sort" :min="0" :max="9999" :controls="false" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="projectFormVisible = false">{{ t("common.cancel") }}</el-button>
        <el-button type="primary" @click="saveProject">{{ t("common.confirm") }}</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
/**
 * 画面列表（文档 §8.1）：项目筛选 + 画面检索/分页 + 新建/编辑/复制/发布/下线/删除。
 *
 * 画面正文只在编辑器里写：这里新建只收编码/名称/画布参数，然后把它们带到
 * 编辑器（/scada/edit/:target），由编辑器首次保存时真正建行。单一写入口
 * 避免两边字段口径漂移。编辑/预览都在框架标签栏里打开，见 utils/open-tab.ts。
 */
import { computed, onMounted, reactive, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRouter } from "vue-router";
import { ElMessage, ElMessageBox } from "element-plus";
import { ArrowDown, FolderOpened, Plus, Refresh, Search } from "@element-plus/icons-vue";
import { scadaApi } from "@/api/config";
import type { ScadaProject, ScadaScene, ScadaSceneStatus, ScadaSceneType } from "@/api/config";
import { openSceneEditor, openSceneEditor3D, openScenePreview, openScenePreview3D } from "../utils/open-tab";
import { hasPerms } from "@/utils/auth";
import { isValidSceneKey, suggestSceneKey } from "../utils/scene-key";

defineOptions({ name: "ScadaScreen" });

const { t } = useI18n();
const router = useRouter();

/* ---------------- 列表查询状态 ---------------- */
/** 项目下拉的可选项（全量项目） */
const projects = ref<ScadaProject[]>([]);
/** 当前选中的项目 ID，undefined = 不限项目 */
const projectId = ref<number>();
/** 当前页的画面列表数据 */
const rows = ref<ScadaScene[]>([]);
/** 筛选结果总条数，供分页器使用 */
const total = ref(0);
/** 表格 loading 遮罩开关 */
const loading = ref(false);
/** 画面名称/编码模糊搜索关键字 */
const keyword = ref("");
/** 状态筛选值，空串 = 全部状态 */
const status = ref<ScadaSceneStatus | "">("");
/** 类型筛选值，空串 = 全部类型（2d | 3d） */
const sceneType = ref<ScadaSceneType | "">("");
/** 分页参数（页码 + 每页条数） */
const pg = reactive({ page: 1, pageSize: 20 });

/* ---------------- 新建画面 ---------------- */
/** 新建画面弹窗开关 */
const createVisible = ref(false);
/** 新建表单：编码、名称、类型、画布宽高、背景色（默认 2D 1920×1080 白底） */
const createForm = reactive({
  sceneCode: "",
  sceneName: "",
  sceneType: "2d" as ScadaSceneType,
  width: 1920,
  height: 1080,
  bgColor: "#ffffff"
});
/** 编码是否被手改过：没改过就跟着名称走，中文名自动转拼音 */
const codeTouched = ref(false);

/** 新建编码的实时校验提示：为空不提示，不合法则显示规则说明 */
const createCodeError = computed(() => {
  const code = createForm.sceneCode.trim();
  if (!code) return "";
  return isValidSceneKey(code) ? "" : t("scada.codeRule");
});

/** 未手动改过编码时，随名称输入自动生成拼音编码 */
watch(
  () => createForm.sceneName,
  name => {
    if (codeTouched.value) return;
    createForm.sceneCode = name.trim() ? suggestSceneKey(name) : "";
  }
);

/** 「自动编码」按钮：强制按名称重新生成一次编码（并标记为已手改） */
function fillCode(): void {
  codeTouched.value = true;
  createForm.sceneCode = suggestSceneKey(createForm.sceneName);
}

/* ---------------- 复制画面 ---------------- */
/** 复制弹窗开关 */
const copyVisible = ref(false);
/** 复制表单：源画面 id + 新编码 + 新名称 */
const copyForm = reactive({ id: 0, sceneCode: "", sceneName: "" });

/** 复制弹窗中新编码的实时校验提示 */
const copyCodeError = computed(() => {
  const code = copyForm.sceneCode.trim();
  if (!code) return "";
  return isValidSceneKey(code) ? "" : t("scada.codeRule");
});

/* ---------------- 项目管理 ---------------- */
/** 项目抽屉（右侧）开关 */
const projectDrawer = ref(false);
/** 项目新增/编辑弹窗开关 */
const projectFormVisible = ref(false);
/** 项目表单：id=0 时为新增，否则为编辑 */
const projectForm = reactive({ id: 0, projectCode: "", projectName: "", description: "", sort: 0 });

/** 状态 → Element Tag 颜色映射：草稿警告黄、已发布成功绿、已下线信息灰 */
const STATUS_TYPE: Record<ScadaSceneStatus, "warning" | "success" | "info"> = {
  draft: "warning",
  published: "success",
  offline: "info"
};

/** 表格最大高度：随视口高度自适应，预留工具条/分页占位，保证表头固定 */
const tableHeight = computed(() => "calc(100vh - 330px)");

/** 把后端画面类型翻译成短标签：2d→2D / 3d→3D / hybrid→3D+2D */
function typeLabel(value: ScadaSceneType): string {
  if (value === "3d") return "3D";
  if (value === "hybrid") return "3D+2D";
  return "2D";
}

/** 把后端状态码翻译成当前语言的状态文案 */
function statusLabel(value: ScadaSceneStatus): string {
  if (value === "published") return t("scada.statusOn");
  if (value === "offline") return t("scada.statusOffline");
  return t("scada.vDraft");
}

/* ---------------------------- 列表 ---------------------------- */

/** 拉取全量项目（pageSize=0 表示不分页），填充项目下拉与项目抽屉 */
async function loadProjects(): Promise<void> {
  try {
    const res: any = await scadaApi.project.list({ page: 0, pageSize: 0 });
    projects.value = Array.isArray(res?.Data?.list) ? res.Data.list : [];
  } catch {
    projects.value = [];
  }
}

/** 按当前筛选条件（项目/关键字/状态/分页）拉取画面列表 */
async function load(): Promise<void> {
  loading.value = true;
  try {
    const res: any = await scadaApi.scene.list({
      projectId: projectId.value || undefined,
      keyword: keyword.value.trim() || undefined,
      status: status.value || undefined,
      sceneType: sceneType.value || undefined,
      page: pg.page,
      pageSize: pg.pageSize
    });
    rows.value = Array.isArray(res?.Data?.list) ? res.Data.list : [];
    total.value = Number(res?.Data?.total ?? 0);
  } catch {
    rows.value = [];
    total.value = 0;
  } finally {
    loading.value = false;
  }
}

/** 查询按钮/回车：回到第一页后重新加载 */
function reload(): void {
  pg.page = 1;
  void load();
}

/** 重置按钮：清空筛选条件、恢复默认分页并重新加载 */
function resetQuery(): void {
  keyword.value = "";
  status.value = "";
  sceneType.value = "";
  pg.page = 1;
  pg.pageSize = 20;
  void load();
}

/** 切换项目：重新查询列表（回到第一页） */
function onProjectChange(): void {
  reload();
}

/** 修改每页条数：回到第一页重新加载 */
function onSizeChange(): void {
  pg.page = 1;
  void load();
}

/* ---------------------------- 行操作 ---------------------------- */

/** 编辑：按画面类型打开对应编辑器（2D SVG 组态 / 3D three.js 场景），不同画面各一条标签 */
function edit(row: ScadaScene): void {
  if (row.sceneType === "3d") {
    openSceneEditor3D(router, String(row.id), row.sceneName, t("scada.actionEdit"));
    return;
  }
  openSceneEditor(router, String(row.id), row.sceneName, t("scada.actionEdit"));
}

/** 预览：按画面类型打开对应运行页，每个画面一个标签（同画面复用） */
function preview(row: ScadaScene): void {
  if (row.sceneType === "3d") {
    openScenePreview3D(router, row.sceneCode, row.sceneName, t("scada.edPreview"));
    return;
  }
  openScenePreview(router, row.sceneCode, row.sceneName, t("scada.edPreview"));
}

/** 「更多」下拉的命令分发：复制 / 发布 / 下线 / 删除 */
function onCommand(cmd: string, row: ScadaScene): void {
  if (cmd === "copy") openCopy(row);
  else if (cmd === "publish") void publish(row);
  else if (cmd === "offline") void offline(row);
  else if (cmd === "del") void remove(row);
}

/** 打开新建弹窗：必须已选项目；清空上次输入并重置编码跟随标记 */
function openCreate(): void {
  if (!projectId.value) {
    ElMessage.warning(t("scada.pickProject"));
    return;
  }
  createForm.sceneCode = "";
  createForm.sceneName = "";
  createForm.sceneType = "2d";
  codeTouched.value = false;
  createVisible.value = true;
}

/** 确认新建：校验名称必填、编码合法；只带元信息跳编辑器，由编辑器首次保存时真正建行 */
function doCreate(): void {
  const name = createForm.sceneName.trim();
  if (!name) return void ElMessage.error(t("scada.nameRequired"));
  // 编码留空就按名称生成（中文转拼音）；不合法先把输入改成建议值，让用户确认后再点
  let code = createForm.sceneCode.trim() || suggestSceneKey(name);
  if (!isValidSceneKey(code)) {
    const fixed = suggestSceneKey(code);
    createForm.sceneCode = fixed;
    ElMessage.warning(t("scada.codeFixed", { code, fixed }));
    return;
  }
  createForm.sceneCode = code;
  const project = projects.value.find(item => item.id === projectId.value);
  createVisible.value = false;
  // 画面编码做路径参数；query 里再留一份，因为点标签时 lay-tag 的 tagOnClick
  // 只按 {name, query} 导航（带 query 的标签会丢 params），编辑器得能从 query 取回编码
  const query = {
    projectId: String(projectId.value),
    projectCode: project?.projectCode ?? "",
    sceneCode: code,
    sceneName: name,
    sceneType: createForm.sceneType,
    width: String(createForm.width),
    height: String(createForm.height)
  };
  // 3D 场景与 2D 组态同一个 scene 表、同一套版本/发布流程，只是编辑器不同
  if (createForm.sceneType === "3d") {
    openSceneEditor3D(router, code, name, t("scada.actionEdit"), query);
    return;
  }
  openSceneEditor(router, code, name, t("scada.actionEdit"), query);
}

/** 打开复制弹窗：默认新编码加 "-copy" 后缀、新名称加「副本」 */
function openCopy(row: ScadaScene): void {
  copyForm.id = row.id;
  copyForm.sceneCode = `${row.sceneCode}-copy`;
  copyForm.sceneName = `${row.sceneName} 副本`;
  copyVisible.value = true;
}

/** 确认复制：校验编码后调用复制接口，成功后刷新列表 */
async function doCopy(): Promise<void> {
  const name = copyForm.sceneName.trim();
  if (!name) return void ElMessage.error(t("scada.nameRequired"));
  const code = copyForm.sceneCode.trim() || suggestSceneKey(name);
  if (!isValidSceneKey(code)) {
    const fixed = suggestSceneKey(code);
    copyForm.sceneCode = fixed;
    ElMessage.warning(t("scada.codeFixed", { code, fixed }));
    return;
  }
  copyForm.sceneCode = code;
  try {
    await scadaApi.scene.copy({ id: copyForm.id, sceneCode: code, sceneName: name });
    copyVisible.value = false;
    ElMessage.success(t("scada.copyOk"));
    await load();
  } catch (e: any) {
    ElMessage.error(e?.message ?? t("scada.copyOk"));
  }
}

/** 发布：二次确认后调用发布接口，生成新版本号并刷新列表 */
async function publish(row: ScadaScene): Promise<void> {
  try {
    await ElMessageBox.confirm(t("scada.publishConfirm", { name: row.sceneName }), t("common.warning"), {
      type: "warning",
      confirmButtonText: t("common.confirm"),
      cancelButtonText: t("common.cancel")
    });
  } catch {
    return;
  }
  try {
    const res: any = await scadaApi.scene.publish({ id: row.id });
    ElMessage.success(t("scada.publishOk", { version: res?.Data?.versionNo ?? row.versionNo }));
    await load();
  } catch (e: any) {
    ElMessage.error(e?.message ?? t("scada.publishFailed"));
  }
}

/** 下线：二次确认后把已发布画面切回下线状态，运行页将无法再打开 */
async function offline(row: ScadaScene): Promise<void> {
  try {
    await ElMessageBox.confirm(t("scada.offlineConfirm", { name: row.sceneName }), t("common.warning"), {
      type: "warning",
      confirmButtonText: t("common.confirm"),
      cancelButtonText: t("common.cancel")
    });
  } catch {
    return;
  }
  try {
    await scadaApi.scene.offline(row.id);
    ElMessage.success(t("scada.offlineOk"));
    await load();
  } catch (e: any) {
    ElMessage.error(e?.message ?? t("scada.publishFailed"));
  }
}

/** 删除画面：二次确认后删除；若删的是当前页最后一条则自动回退一页 */
async function remove(row: ScadaScene): Promise<void> {
  try {
    await ElMessageBox.confirm(t("scada.delSceneConfirm", { name: row.sceneName }), t("common.warning"), {
      type: "warning",
      confirmButtonText: t("common.confirm"),
      cancelButtonText: t("common.cancel")
    });
  } catch {
    return;
  }
  try {
    await scadaApi.scene.del([row.id]);
    ElMessage.success(t("common.deleteSuccess"));
    if (rows.value.length === 1 && pg.page > 1) pg.page -= 1;
    await load();
  } catch (e: any) {
    ElMessage.error(e?.message ?? t("common.deleteSuccess"));
  }
}

/* ---------------------------- 项目管理 ---------------------------- */

/** 打开项目抽屉并刷新项目数据 */
function openProjects(): void {
  projectDrawer.value = true;
  void loadProjects();
}

/** 打开项目表单：传 row 为编辑并回填，不传为新增 */
function openProjectForm(row?: ScadaProject): void {
  projectForm.id = row?.id ?? 0;
  projectForm.projectCode = row?.projectCode ?? "";
  projectForm.projectName = row?.projectName ?? "";
  projectForm.description = row?.description ?? "";
  projectForm.sort = row?.sort ?? 0;
  projectFormVisible.value = true;
}

/** 保存项目：校验编码/名称必填，成功后刷新项目下拉与画面列表 */
async function saveProject(): Promise<void> {
  const code = projectForm.projectCode.trim();
  const name = projectForm.projectName.trim();
  if (!code) return void ElMessage.error(t("scada.projectRequired"));
  if (!name) return void ElMessage.error(t("scada.nameRequired"));
  try {
    await scadaApi.project.save({
      id: projectForm.id || undefined,
      projectCode: code,
      projectName: name,
      description: projectForm.description.trim(),
      sort: projectForm.sort
    });
    projectFormVisible.value = false;
    ElMessage.success(t("common.saveSuccess"));
    await loadProjects();
    await load();
  } catch (e: any) {
    ElMessage.error(e?.message ?? t("common.saveSuccess"));
  }
}

/** 删除项目：二次确认后删除；若删的是当前筛选项则清空筛选，再刷新两边数据 */
async function delProject(row: ScadaProject): Promise<void> {
  try {
    await ElMessageBox.confirm(t("scada.projectDelConfirm", { name: row.projectName }), t("common.warning"), {
      type: "warning",
      confirmButtonText: t("common.confirm"),
      cancelButtonText: t("common.cancel")
    });
  } catch {
    return;
  }
  try {
    await scadaApi.project.del([row.id]);
    ElMessage.success(t("common.deleteSuccess"));
    if (projectId.value === row.id) projectId.value = undefined;
    await loadProjects();
    await load();
  } catch (e: any) {
    ElMessage.error(e?.message ?? t("common.deleteSuccess"));
  }
}

/** 页面初始化：先加载项目，若只有一个项目则自动选中，再加载画面列表 */
onMounted(async () => {
  await loadProjects();
  if (projects.value.length === 1) projectId.value = projects.value[0].id;
  await load();
});
</script>

<style scoped lang="scss">
/* 页面根容器：纵向排列工具条与表格 */
.scada-screen {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
}

/* 工具条与表格卡片：压缩内部留白 */
.tool-card,
.table-card {
  :deep(.el-card__body) {
    padding: 10px 12px;
  }
}

/* 筛选工具条：横向排列、可换行 */
.tools {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;

  .project-pick {
    width: 220px;
  }

  .kw {
    width: 220px;
  }

  .st {
    width: 130px;
  }

  .grow {
    flex: 1;
  }
}

/* 画面名称链接：主题色 + 悬浮下划线，点击进编辑器 */
.scene-link {
  color: var(--el-color-primary);
  cursor: pointer;

  &:hover {
    text-decoration: underline;
  }
}

/* 操作列按钮组：横向不换行 */
.op-btns {
  display: flex;
  flex-wrap: nowrap;
  gap: 8px;
  align-items: center;
  white-space: nowrap;

  :deep(.el-button + .el-button) {
    margin-left: 0;
  }
}

/* 分页器：靠右显示 */
.pager {
  display: flex;
  justify-content: flex-end;
  margin-top: 10px;
}

/* 项目抽屉顶部工具栏：右对齐放「新增」按钮 */
.drawer-tools {
  margin-bottom: 10px;
  text-align: right;
}

/* 复制弹窗顶部提示条间距 */
.copy-tip {
  margin-bottom: 12px;
}
</style>

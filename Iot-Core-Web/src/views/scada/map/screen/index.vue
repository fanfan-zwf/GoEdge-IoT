<!--
  日期 2026-12-20
  作者：范范zwf
  作用：【地图管理】天地图项目列表：筛选、新建、编辑、预览、发布/下线、删除。
  预览与 2D/3D 画面一致：列表只留「预览」一个入口（读草稿、带实时数据），
  正式运行页 /scada/map/view?code= 作为隐藏路由留给外部投屏。
-->
<template>
  <div class="scada-map-screen">
    <!-- 筛选工具条：项目名（可输入/可选已有项目）、关键字、状态 -->
    <el-card shadow="never" class="tool-card">
      <div class="tools">
        <el-select
          v-model="projectName"
          clearable
          filterable
          allow-create
          default-first-option
          class="project-pick"
          placeholder="全部项目"
          @change="reload"
        >
          <el-option v-for="name in projectOptions" :key="name" :label="name" :value="name" />
        </el-select>
        <el-input
          v-model="keyword"
          class="kw"
          clearable
          placeholder="地图名称 / 编码"
          @keyup.enter="reload"
          @clear="reload"
        />
        <el-select v-model="status" clearable class="st" placeholder="全部状态">
          <el-option label="草稿" value="draft" />
          <el-option label="已发布" value="published" />
          <el-option label="已下线" value="offline" />
        </el-select>
        <el-button :icon="Search" @click="reload">查询</el-button>
        <el-button :icon="Refresh" @click="resetQuery">重置</el-button>

        <div class="grow" />
        <el-button v-perms="'scada:map:save'" type="primary" :icon="Plus" @click="openCreate">新建地图</el-button>
      </div>
    </el-card>

    <!-- 地图列表 -->
    <el-card shadow="never" class="table-card">
      <el-table v-loading="loading" :data="rows" border size="small" :max-height="tableHeight">
        <el-table-column label="地图编码" prop="mapCode" width="170" show-overflow-tooltip />
        <el-table-column label="地图名称" prop="mapName" min-width="160" show-overflow-tooltip>
          <template #default="s">
            <span class="map-link" @click="edit(s.row as MapScene)">{{ s.row.mapName }}</span>
          </template>
        </el-table-column>
        <el-table-column label="所属项目" prop="projectName" width="130" show-overflow-tooltip />
        <el-table-column label="底图" width="110" align="center">
          <template #default="s">{{ baseTypeLabel(s.row.baseMapType) }}</template>
        </el-table-column>
        <el-table-column label="中心点" width="180" align="center">
          <template #default="s">{{ centerText(s.row as MapScene) }}</template>
        </el-table-column>
        <el-table-column label="覆盖物" prop="overlayCount" width="86" align="center" />
        <el-table-column label="状态" width="90" align="center">
          <template #default="s">
            <el-tag :type="STATUS_TYPE[s.row.status as MapStatus]" size="small" effect="plain">
              {{ statusLabel(s.row.status) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="更新时间" prop="updateTime" width="160" />

        <el-table-column label="操作" width="214" fixed="right">
          <template #default="s">
            <div class="op-btns">
              <el-button link type="primary" size="small" @click="edit(s.row as MapScene)">编辑</el-button>
              <el-button link size="small" @click="preview(s.row as MapScene)">预览</el-button>
              <el-dropdown trigger="click" @command="(cmd: string) => onCommand(cmd, s.row as MapScene)">
                <el-button link size="small">
                  更多
                  <el-icon><ArrowDown /></el-icon>
                </el-button>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item command="publish" :disabled="!hasPerms('scada:map:publish')">
                      发布
                    </el-dropdown-item>
                    <el-dropdown-item
                      command="offline"
                      :disabled="!hasPerms('scada:map:offline') || s.row.status !== 'published'"
                    >
                      下线
                    </el-dropdown-item>
                    <el-dropdown-item command="del" divided :disabled="!hasPerms('scada:map:del')">
                      删除
                    </el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
            </div>
          </template>
        </el-table-column>
      </el-table>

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

    <!-- 新建地图：先落一行地图配置（覆盖物保存需要 mapId），再进编辑器 -->
    <el-dialog v-model="createVisible" title="新建地图" width="480px" append-to-body>
      <el-form label-width="100px">
        <el-form-item label="地图编码" :error="createCodeError" required>
          <el-input
            v-model="createForm.mapCode"
            maxlength="64"
            placeholder="字母数字下划线中划线"
            @input="codeTouched = true"
          >
            <template #append>
              <el-button :disabled="!createForm.mapName.trim()" @click="fillCode">自动编码</el-button>
            </template>
          </el-input>
        </el-form-item>
        <el-form-item label="地图名称" required>
          <el-input v-model="createForm.mapName" maxlength="60" />
        </el-form-item>
        <el-form-item label="所属项目">
          <el-select
            v-model="createForm.projectName"
            filterable
            allow-create
            default-first-option
            clearable
            class="full"
          >
            <el-option v-for="name in projectOptions" :key="name" :label="name" :value="name" />
          </el-select>
        </el-form-item>
        <el-form-item label="底图">
          <el-select v-model="createForm.baseMapType" class="full">
            <el-option v-for="item in MAP_BASE_TYPES" :key="item.value" :label="item.label" :value="item.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="初始缩放">
          <el-input-number v-model="createForm.initZoom" :min="1" :max="22" :controls="false" />
          <span class="hint">缩放 1-22，默认 12</span>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createVisible = false">取消</el-button>
        <el-button type="primary" @click="doCreate">创建并编辑</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
/**
 * 地图列表（设计文档 §8.1 的天地图版本）。
 *
 * 与 2D/3D 画面列表的差别：地图是独立表（map_scene / map_overlay），
 * 没有 project_id 外键，项目只是一个名字，所以筛选走「可输入可选中」的下拉。
 * 新建必须真正落库（map/save）后才进编辑器 —— 覆盖物保存接口需要 mapId。
 */
import { computed, onMounted, reactive, ref, watch } from "vue";
import { useRouter } from "vue-router";
import { ElMessage, ElMessageBox } from "element-plus";
import { ArrowDown, Plus, Refresh, Search } from "@element-plus/icons-vue";
import { mapApi, scadaApi } from "@/api/config";
import type { MapScene, MapStatus } from "@/api/config";
import type { ScadaProject } from "@/api/config";
import { hasPerms } from "@/utils/auth";
import { isValidSceneKey, suggestSceneKey } from "../../utils/scene-key";
import { MAP_BASE_TYPES } from "../types";
import { openMapEditor, openMapPreview } from "../utils/open-tab";

defineOptions({ name: "ScadaMapScreen" });

const router = useRouter();

/* ---------------- 列表查询 ---------------- */
const rows = ref<MapScene[]>([]);
const total = ref(0);
const loading = ref(false);
const keyword = ref("");
const projectName = ref<string>("");
const status = ref<MapStatus | "">("");
const pg = reactive({ page: 1, pageSize: 20 });
/** 项目名候选：复用 2D/3D 的项目档案，避免同一个项目两种写法 */
const projectOptions = ref<string[]>([]);

const STATUS_TYPE: Record<MapStatus, "warning" | "success" | "info"> = {
  draft: "warning",
  published: "success",
  offline: "info"
};

/** 表格高度随视口自适应（留出工具条与分页） */
const tableHeight = computed(() => "calc(100vh - 320px)");

function statusLabel(value: MapStatus): string {
  if (value === "published") return "已发布";
  if (value === "offline") return "已下线";
  return "草稿";
}

function baseTypeLabel(value: string): string {
  return MAP_BASE_TYPES.find(item => item.value === value)?.label ?? value ?? "-";
}

function centerText(row: MapScene): string {
  const lng = Number(row.center?.lng);
  const lat = Number(row.center?.lat);
  if (!Number.isFinite(lng) || !Number.isFinite(lat)) return "-";
  return `${lng.toFixed(6)}, ${lat.toFixed(6)}`;
}

/** 项目下拉候选：项目档案 + 已出现在地图里的项目名 */
async function loadProjects(): Promise<void> {
  try {
    const res: any = await scadaApi.project.list({ page: 0, pageSize: 0 });
    const list: ScadaProject[] = Array.isArray(res?.Data?.list) ? res.Data.list : [];
    projectOptions.value = list.map(item => item.projectName).filter(Boolean);
  } catch {
    projectOptions.value = [];
  }
}

async function load(): Promise<void> {
  loading.value = true;
  try {
    const res: any = await mapApi.list({
      keyword: keyword.value.trim() || undefined,
      projectName: projectName.value || undefined,
      status: status.value || undefined,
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

function reload(): void {
  pg.page = 1;
  void load();
}

function resetQuery(): void {
  keyword.value = "";
  projectName.value = "";
  status.value = "";
  pg.page = 1;
  pg.pageSize = 20;
  void load();
}

function onSizeChange(): void {
  pg.page = 1;
  void load();
}

/* ---------------- 新建 ---------------- */
const createVisible = ref(false);
const createForm = reactive({
  mapCode: "",
  mapName: "",
  projectName: "",
  baseMapType: "TMAP_NORMAL_MAP",
  initZoom: 12
});
const codeTouched = ref(false);

const createCodeError = computed(() => {
  const code = createForm.mapCode.trim();
  if (!code) return "";
  return isValidSceneKey(code) ? "" : "编码只能包含字母、数字、下划线、中划线，且以字母或数字开头";
});

/** 未手改过编码时跟随名称（中文转拼音，与画面编码同一套规则） */
watch(
  () => createForm.mapName,
  name => {
    if (codeTouched.value) return;
    createForm.mapCode = name.trim() ? suggestSceneKey(name) : "";
  }
);

function fillCode(): void {
  codeTouched.value = true;
  createForm.mapCode = suggestSceneKey(createForm.mapName);
}

function openCreate(): void {
  createForm.mapCode = "";
  createForm.mapName = "";
  createForm.projectName = projectName.value || "";
  createForm.baseMapType = "TMAP_NORMAL_MAP";
  createForm.initZoom = 12;
  codeTouched.value = false;
  createVisible.value = true;
}

/** 创建：先保存地图配置，成功后直接进入编辑器继续画覆盖物 */
async function doCreate(): Promise<void> {
  const name = createForm.mapName.trim();
  if (!name) return void ElMessage.error("请填写地图名称");
  let code = createForm.mapCode.trim() || suggestSceneKey(name);
  if (!isValidSceneKey(code)) {
    const fixed = suggestSceneKey(code);
    createForm.mapCode = fixed;
    ElMessage.warning(`编码 ${code} 不合法，已改为 ${fixed}`);
    return;
  }
  code = code.trim();
  try {
    const res: any = await mapApi.save({
      mapCode: code,
      mapName: name,
      projectName: createForm.projectName.trim(),
      baseMapType: createForm.baseMapType,
      initZoom: createForm.initZoom,
      minZoom: 4,
      maxZoom: 18
    });
    const id = Number(res?.Data?.id ?? 0);
    createVisible.value = false;
    ElMessage.success("地图已创建");
    await load();
    // 用数字 id 作 target：编辑器改编码后标签不会失效
    openMapEditor(router, String(id || code), name, "编辑");
  } catch (e: any) {
    ElMessage.error(e?.message ?? "创建失败");
  }
}

/* ---------------- 行操作 ---------------- */

function edit(row: MapScene): void {
  openMapEditor(router, String(row.id), row.mapName, "编辑");
}

function preview(row: MapScene): void {
  openMapPreview(router, row.mapCode, row.mapName, "预览");
}

function onCommand(cmd: string, row: MapScene): void {
  if (cmd === "publish") void publish(row);
  else if (cmd === "offline") void offline(row);
  else if (cmd === "del") void remove(row);
}

/** 发布：后端会重算全部覆盖物校验，有 error 直接 409 并把第一条原因带回来 */
async function publish(row: MapScene): Promise<void> {
  try {
    await ElMessageBox.confirm(`确认发布地图「${row.mapName}」？发布后运行页即可访问。`, "提示", {
      type: "warning",
      confirmButtonText: "发布",
      cancelButtonText: "取消"
    });
  } catch {
    return;
  }
  try {
    await mapApi.publish(row.id);
    ElMessage.success("发布成功");
    await load();
  } catch (e: any) {
    ElMessage.error(e?.message ?? "发布失败");
  }
}

async function offline(row: MapScene): Promise<void> {
  try {
    await ElMessageBox.confirm(`确认下线地图「${row.mapName}」？下线后运行页不可访问，历史配置保留。`, "提示", {
      type: "warning",
      confirmButtonText: "下线",
      cancelButtonText: "取消"
    });
  } catch {
    return;
  }
  try {
    await mapApi.offline(row.id);
    ElMessage.success("已下线");
    await load();
  } catch (e: any) {
    ElMessage.error(e?.message ?? "下线失败");
  }
}

/** 删除：已发布的必须先下线（后端同样拦截），前端先给明确提示少跑一趟 */
async function remove(row: MapScene): Promise<void> {
  if (row.status === "published") {
    ElMessage.warning("地图已发布，请先下线再删除");
    return;
  }
  try {
    await ElMessageBox.confirm(`确认删除地图「${row.mapName}」？其覆盖物会一并删除。`, "警告", {
      type: "warning",
      confirmButtonText: "删除",
      cancelButtonText: "取消"
    });
  } catch {
    return;
  }
  try {
    await mapApi.del([row.id]);
    ElMessage.success("删除成功");
    if (rows.value.length === 1 && pg.page > 1) pg.page -= 1;
    await load();
  } catch (e: any) {
    ElMessage.error(e?.message ?? "删除失败");
  }
}

onMounted(async () => {
  await loadProjects();
  await load();
});
</script>

<style scoped lang="scss">
.scada-map-screen {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
}

.tool-card,
.table-card {
  :deep(.el-card__body) {
    padding: 10px 12px;
  }
}

.tools {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;

  .project-pick {
    width: 200px;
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

/* 地图名称链接：主题色 + 悬浮下划线，点击进编辑器 */
.map-link {
  color: var(--el-color-primary);
  cursor: pointer;

  &:hover {
    text-decoration: underline;
  }
}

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

.pager {
  display: flex;
  justify-content: flex-end;
  margin-top: 10px;
}

.full {
  width: 100%;
}

.hint {
  margin-left: 10px;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
</style>

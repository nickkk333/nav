<template>
  <el-card shadow="never" class="admin-card">
    <template #header>
      <div class="card-header">
        <div class="card-header-left">
          <span class="card-header-title">{{ `当前共 ${allTools.length} 条` }}</span>
          <span class="card-header-tip">
            {{ isAdmin
              ? '你新建的工具 / 分类默认只有自己可见，在操作列点「共享」后归属变为「共享」、所有用户可见；点「不共享」收回。「隐藏」控制普通用户是否能看到共享卡片'
              : '共享内容是管理员维护的，只能设置「默认页显示」；自己添加的内容可以修改、删除' }}
          </span>
          <template v-if="selectedRows.length">
            <el-popconfirm title="确定删除这些吗？只能删除自己添加的（管理员可以删除全部）" @confirm="handleBulkDelete">
              <template #reference>
                <el-button link type="danger">删除</el-button>
              </template>
            </el-popconfirm>
            <el-popconfirm title="确定重置这些的图标吗？（清空图标网址与图片名后按网址重新抓取网站图标，抓不到时显示默认图片）" @confirm="handleBulkResetLogo">
              <template #reference>
                <el-button link type="primary" :loading="bulkLoading">重置默认图标</el-button>
              </template>
            </el-popconfirm>
            <el-popconfirm title="确定重新获取这些的图标吗？（会按工具网址重新抓取图标并下载到数据目录，抓不到时显示默认图片）" @confirm="handleBulkCacheLogo">
              <template #reference>
                <el-button link type="primary" :loading="bulkLoading">重置缓存图标</el-button>
              </template>
            </el-popconfirm>
          </template>
        </div>
        <div class="card-header-right">
          <el-select v-model="ownerFilter" class="filter-select" placeholder="归属筛选" clearable>
            <el-option v-for="opt in ownerFilterOptions" :key="opt.value" :label="opt.label" :value="opt.value" />
          </el-select>
          <el-select v-model="catelogName" class="filter-select" placeholder="分类筛选" clearable>
            <el-option v-for="name in catelogFilterOptions" :key="name" :label="name" :value="name" />
          </el-select>
          <el-input v-model="searchString" class="filter-input" placeholder="搜索名称/描述" clearable />
          <el-button type="primary" :icon="Plus" @click="openAdd">添加</el-button>
          <el-button :icon="Refresh" @click="reload">刷新</el-button>
          <el-tooltip content="导入备份文件：只能导入自己导出的数据（管理员只能导入管理员导出的）；相同的数据跳过，只新增备份里没有的内容" placement="top">
            <el-upload accept=".json" :show-file-list="false" :before-upload="handleImportFile">
              <el-button :icon="Upload" :loading="importLoading">导入</el-button>
            </el-upload>
          </el-tooltip>
          <el-tooltip content="导出当前用户的数据：管理员导出所有用户与共享的工具/分类/搜索引擎，普通用户只导出自己的（不含共享）；图标只导出图标网址" placement="top">
            <el-button :icon="Download" @click="handleExport">导出</el-button>
          </el-tooltip>
          <TableColumnSettings table-key="tools" :columns="toolColumns" />
        </div>
      </div>
    </template>

    <el-table
      ref="tableRef"
      v-loading="loading"
      :data="pagedData"
      :row-class-name="rowClassName"
      row-key="id"
      @selection-change="onSelectionChange"
    >
      <el-table-column type="selection" width="46" />
      <el-table-column v-if="isCol('sort')" width="92" align="center">
        <template #header>
          <span class="column-with-tip">
            排序
            <el-tooltip
              content="序号是分类内的顺序；列表先按分类顺序、再按分类内的顺序排列，与首页默认栏一致。同一分类内可以拖动排序，跨分类不能拖动，只改你自己的顺序，不影响其他用户"
              placement="top"
            >
              <el-icon><QuestionFilled /></el-icon>
            </el-tooltip>
          </span>
        </template>
        <template #default="{ row }">
          <div class="sort-cell">
            <el-icon v-if="canReorderRow(row)" class="drag-handle"><Rank /></el-icon>
            <span class="sort-value">{{ rowOrderMap.get(row.id) }}</span>
          </div>
        </template>
      </el-table-column>
      <el-table-column v-if="isCol('name')" label="名称" min-width="160">
        <template #default="{ row }">
          <div class="tool-name-cell">
            <!-- 有图片名时读数据目录里的本地图片，其次按图标网址显示；两者都没有时显示名称首字符占位图 -->
            <LogoFallback v-if="!hasToolLogo(row)" class="tool-logo" :name="row.name" />
            <!-- 地址带版本号并作为 key：logo 图片重新下载时文件名不变（覆盖同名文件），靠版本号强制重新取图 -->
            <el-image v-else :key="logoCellUrl(row)" class="tool-logo" :src="logoCellUrl(row)" fit="cover" lazy>
              <template #error>
                <LogoFallback class="tool-logo-error" :name="row.name" />
              </template>
            </el-image>
            <el-input v-model="row.name" placeholder="请输入名称" :disabled="!canEditRow(row)" @change="saveRow(row)" />
          </div>
        </template>
      </el-table-column>
      <el-table-column v-if="isCol('catelog')" label="分类" width="150">
        <template #default="{ row }">
          <el-select
            :model-value="row.catelogId || undefined"
            placeholder="未分类"
            clearable
            style="width: 100%"
            :disabled="!canEditRow(row)"
            @update:model-value="(value: number | undefined) => onCatelogChange(row, value)"
          >
            <el-option v-for="opt in catelogOptionsForRow(row)" :key="opt.value" :label="opt.label" :value="opt.value" />
          </el-select>
        </template>
      </el-table-column>
      <el-table-column v-if="isAdmin && isCol('owner')" label="归属" width="110">
        <template #default="{ row }">
          <el-tag v-if="row.ownerId === 0" size="small" type="success" effect="plain">共享</el-tag>
          <el-tag v-else size="small" effect="plain">{{ row.ownerName || `用户 ${row.ownerId}` }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isCol('url')" label="网址" min-width="190">
        <template #header>
          <span class="column-with-tip">
            网址
            <el-tooltip content="工具网址由添加时填写，这里只读展示，不能直接修改" placement="top">
              <el-icon><QuestionFilled /></el-icon>
            </el-tooltip>
          </span>
        </template>
        <template #default="{ row }">
          <span class="readonly-cell" :class="{ 'is-empty': !row.url }" :title="row.url || ''">
            {{ row.url || '-' }}
          </span>
        </template>
      </el-table-column>
      <el-table-column v-if="isCol('internalUrl')" label="内网网址" min-width="180">
        <template #header>
          <span class="column-with-tip">
            内网网址
            <el-tooltip
              content="选填，留空表示没有内网地址。首页点击卡片时先检测该地址是否可达：可达就打开内网网址，不通（超时/连不上）则回退到外网网址"
              placement="top"
            >
              <el-icon><QuestionFilled /></el-icon>
            </el-tooltip>
          </span>
        </template>
        <template #default="{ row }">
          <el-input
            v-model="row.internalUrl"
            placeholder="选填，留空表示没有内网地址"
            :disabled="!canEditRow(row)"
            @change="saveRow(row)"
          />
        </template>
      </el-table-column>
      <el-table-column v-if="isCol('desc')" label="描述" min-width="150">
        <template #default="{ row }">
          <el-input v-model="row.desc" placeholder="请输入描述" :disabled="!canEditRow(row)" @change="saveRow(row)" />
        </template>
      </el-table-column>
      <el-table-column v-if="isCol('logo')" label="logo 网址" min-width="170">
        <template #header>
          <span class="column-with-tip">
            logo 网址
            <el-tooltip
              content="图标网址：修改后保存时会重新获取图标。都拿不到时两个字段都置空，前台显示默认图片"
              placement="top"
            >
              <el-icon><QuestionFilled /></el-icon>
            </el-tooltip>
          </span>
        </template>
        <template #default="{ row }">
          <el-input
            v-model="row.logo"
            placeholder="修改后会重新获取图标（图片外链优先下载该图片）"
            :disabled="!canEditRow(row)"
            @change="saveRow(row)"
          />
        </template>
      </el-table-column>
      <el-table-column v-if="isCol('logoName')" label="logo 图片名" min-width="150">
        <template #header>
          <span class="column-with-tip">
            logo 图片名
            <el-tooltip
              content="图标图片保存到用户数据目录（images）后的文件名，由 logo 网址下载图片或上传图片时自动生成，这里只读展示；前台优先按它读本地图片"
              placement="top"
            >
              <el-icon><QuestionFilled /></el-icon>
            </el-tooltip>
          </span>
        </template>
        <template #default="{ row }">
          <span v-if="row.logoName" class="readonly-cell" :title="row.logoName">{{ row.logoName }}</span>
          <!-- 还没有本地图标图片（抓取不到图标）的行可以直接上传一张 -->
          <el-upload
            v-else-if="canEditRow(row)"
            class="logo-upload"
            accept=".png,.jpg,.jpeg,.webp,.gif,.svg,.ico"
            :show-file-list="false"
            :before-upload="(file: UploadRawFile) => handleUploadLogo(row, file)"
          >
            <el-tooltip content="这一行还没有本地图标图片，可以上传一张（按工具名称命名保存到数据目录，保存后自动更新图标）" placement="top">
              <el-button link type="primary" :loading="isUploadingLogo(row)">上传图片</el-button>
            </el-tooltip>
          </el-upload>
          <span v-else class="readonly-cell is-empty">-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isCol('showInDefault')" width="96" align="center">
        <template #header>
          <span class="column-with-tip">
            默认页显示
            <el-tooltip
              content="显示的是你自己首页的实际状态（个人设置优先，和首页右键「从默认页移除」是同一份设置）。管理员改的是共享卡片对所有用户的默认值；普通用户改的只对自己生效"
              placement="top"
            >
              <el-icon><QuestionFilled /></el-icon>
            </el-tooltip>
          </span>
        </template>
        <template #default="{ row }">
          <el-switch
            v-model="row.showInDefault"
            inline-prompt
            active-text="显"
            inactive-text="隐"
            @change="handleToggleShowInDefault(row)"
          />
        </template>
      </el-table-column>
      <el-table-column v-if="isAdmin && isCol('hide')" width="76" align="center">
        <template #header>
          <span class="column-with-tip">
            隐藏
            <el-tooltip content="只有管理员能设置：开启后普通用户的首页与管理页都看不到这张共享卡片（管理员自己仍可在后台管理）" placement="top">
              <el-icon><QuestionFilled /></el-icon>
            </el-tooltip>
          </span>
        </template>
        <template #default="{ row }">
          <el-switch v-model="row.hide" inline-prompt active-text="开" inactive-text="关" @change="saveRow(row)" />
        </template>
      </el-table-column>
      <el-table-column label="操作" width="190" :fixed="isMobile ? false : 'right'">
        <template #default="{ row }">
          <span v-if="isSaving(row)" class="cell-status">保存中…</span>
          <template v-else-if="isDirty(row)">
            <el-button link type="primary" @click="saveRow(row)">保存</el-button>
            <el-button link type="info" @click="revertRow(row)">撤销</el-button>
          </template>
          <el-button
            v-if="canToggleShared(row)"
            link
            :type="row.ownerId === 0 ? 'warning' : 'primary'"
            @click="handleToggleShared(row)"
          >
            {{ row.ownerId === 0 ? '不共享' : '共享' }}
          </el-button>
          <el-popconfirm
            v-if="canEditRow(row)"
            :title="`确定要删除 ${row.name} 吗？删除后不可恢复`"
            @confirm="handleDelete(row.id)"
          >
            <template #reference>
              <el-button link type="danger">删除</el-button>
            </template>
          </el-popconfirm>
          <span v-else class="readonly-cell is-empty">共享</span>
        </template>
      </el-table-column>
    </el-table>

    <el-pagination
      v-model:current-page="page"
      v-model:page-size="pageSize"
      class="table-pagination"
      background
      :page-sizes="[10, 20, 50, 100]"
      :total="filteredTools.length"
      layout="total, sizes, prev, pager, next, jumper"
    />
  </el-card>

  <el-dialog v-model="showAdd" title="新建工具" width="560px" destroy-on-close>
    <el-form ref="addFormRef" :model="addForm" :rules="toolRules" label-width="90px">
      <el-form-item label="网址" prop="url">
        <div class="url-field">
          <el-input
            v-model="addForm.url"
            placeholder="请输入完整 URL（以 http:// 或 https:// 开头）"
            @change="autoFillFromUrl()"
          >
            <template #suffix>
              <el-icon v-if="urlInfoLoading" class="is-loading"><Loading /></el-icon>
            </template>
          </el-input>
          <div class="form-tip">
            <span>输入网址后会自动获取名称、描述和图标</span>
            <el-button
              link
              type="primary"
              :disabled="!addForm.url"
              :loading="urlInfoLoading"
              @click="autoFillFromUrl()"
            >
              重新获取
            </el-button>
          </div>
        </div>
      </el-form-item>
      <el-form-item label="内网网址" prop="internalUrl">
        <el-input v-model="addForm.internalUrl" placeholder="选填，内网地址（以 http:// 或 https:// 开头），留空表示没有" />
        <div class="form-tip">
          <span>选填：首页点击卡片时优先访问内网网址，检测不通时自动回退到上面的外网网址</span>
        </div>
      </el-form-item>
      <el-form-item label="名称" prop="name">
        <el-input v-model="addForm.name" placeholder="请输入工具名称" />
      </el-form-item>
      <el-form-item label="logo 网址" prop="logo">
        <el-input v-model="addForm.logo" placeholder="留空或填外链都会按网址获取网站图标并下载到数据目录" />
      </el-form-item>
      <el-form-item label="分类" prop="catelogId">
        <el-select v-model="addForm.catelogId" placeholder="请选择分类" style="width: 100%">
          <el-option v-for="opt in myCatelogOptions" :key="opt.value" :label="opt.label" :value="opt.value" />
        </el-select>
      </el-form-item>
      <el-form-item label="描述" prop="desc">
        <el-input v-model="addForm.desc" placeholder="选填，可自动获取" />
      </el-form-item>
      <el-form-item label="排序" prop="sort">
        <el-tooltip
          content="-1（默认）排到最后；0 或留空排到最前；正数插入到该序号位置；保存后所有排序值会重排为 1、2、3…"
          placement="top"
        >
          <el-input-number v-model="addForm.sort" :min="-1" :step="1" controls-position="right" />
        </el-tooltip>
      </el-form-item>
      <el-form-item label="默认页显示">
        <el-tooltip content="开启后这张卡片会出现在首页的「默认」分类里" placement="top">
          <el-switch v-model="addForm.showInDefault" inline-prompt active-text="显" inactive-text="隐" />
        </el-tooltip>
      </el-form-item>
      <el-form-item v-if="isAdmin" label="隐藏">
        <el-tooltip content="只有管理员能设置：开启后普通用户的首页与管理页都看不到这张共享卡片" placement="top">
          <el-switch v-model="addForm.hide" inline-prompt active-text="开" inactive-text="关" />
        </el-tooltip>
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="showAdd = false">取消</el-button>
      <el-button type="primary" :loading="requestLoading" @click="handleCreate">确定</el-button>
    </template>
  </el-dialog>

</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { Download, Loading, Plus, QuestionFilled, Rank, Refresh, Upload } from '@element-plus/icons-vue'
import type { FormInstance, FormRules, UploadRawFile } from 'element-plus'
import {
  fetchAddTool,
  fetchDeleteTool,
  fetchExportAll,
  fetchGetUrlInfo,
  fetchImportAll,
  fetchSetToolShared,
  fetchSetToolShowInDefault,
  fetchUpdateTool,
  fetchUpdateUserToolsSort,
  fetchUploadToolLogo,
  showApiError,
  showApiWarning,
} from '../../api'
import { useAdminStore } from '../../stores/admin'
import { useAuthStore } from '../../stores/auth'
import { useTableColumnsStore } from '../../stores/tableColumns'
import type { TableColumnOption } from '../../stores/tableColumns'
import { useIsMobile } from '../../composables/useIsMobile'
import { useTableSortable } from '../../composables/useTableSortable'
import LogoFallback from '../../components/LogoFallback.vue'
import TableColumnSettings from '../../components/TableColumnSettings.vue'
import { multiSearch, pinyinReady } from '../../utils/match'
import { getToolLogoUrl, hasToolLogo } from '../../utils/check'
import { clearSearchEngineCache } from '../../utils/searchEngine'
import type { BackupData, Catelog, Tool } from '../../types'

interface ToolForm {
  id?: number
  name: string
  url: string
  /** 内网网址：选填，留空表示没有内网地址 */
  internalUrl: string
  /** 图标网址：可以下载到图片的 url 地址 */
  logo: string
  /** 图标图片名：图片保存到数据目录（images）后的文件名 */
  logoName: string
  /** 所属分类 id（0 表示未分类） */
  catelogId: number
  catelog: string
  desc: string
  sort: number
  showInDefault: boolean
  hide: boolean
}

const createEmptyForm = (): ToolForm => ({
  name: '',
  url: '',
  internalUrl: '',
  logo: '',
  logoName: '',
  catelogId: 0,
  catelog: '',
  desc: '',
  // -1 表示新增后自动排到最后；0 或留空表示排到最前；正数表示插入到该序号位置
  sort: -1,
  showInDefault: true,
  hide: false,
})

/** 工具管理表格可隐藏的列；多选列与操作列固定保留 */
const toolColumns = computed<TableColumnOption[]>(() => {
  const list: TableColumnOption[] = [
    { key: 'sort', label: '排序' },
    { key: 'name', label: '名称' },
    { key: 'catelog', label: '分类' },
  ]
  if (isAdmin.value) {
    list.push({ key: 'owner', label: '归属' })
  }
  list.push(
    { key: 'url', label: '网址' },
    { key: 'internalUrl', label: '内网网址' },
    { key: 'desc', label: '描述' },
    { key: 'logo', label: 'logo 网址' },
    { key: 'logoName', label: 'logo 图片名' },
    { key: 'showInDefault', label: '默认页显示' }
  )
  if (isAdmin.value) {
    list.push({ key: 'hide', label: '隐藏' })
  }
  return list
})
const cols = useTableColumnsStore()
/** 绑定工具表的列可见性判断：v-if="isCol('name')" */
const isCol = (key: string) => cols.isVisible('tools', key)

const adminStore = useAdminStore()
const auth = useAuthStore()
const isAdmin = computed(() => auth.isAdmin)
const store = computed(() => adminStore.store)
const loading = computed(() => adminStore.loading)
const allTools = computed<Tool[]>(() => store.value.tools ?? [])
const catelogs = computed<Catelog[]>(() => store.value.catelogs ?? [])
/** 当前用户可用的分类：共享分类 + 自己的分类（新建工具时的分类可选项，与后端允许使用的范围一致） */
const myCatelogOptions = computed(() =>
  catelogs.value
    .filter((item) => item.ownerId === 0 || item.ownerId === auth.user?.id)
    .map((item) => ({ label: item.name, value: item.id }))
)

/**
 * 某一行可选的分类：共享分类 + 该工具归属者的分类。
 * 管理员编辑其他用户的工具时不会把它挪到自己的私有分类下
 */
const catelogOptionsForRow = (row: Tool) => {
  const ownerID = row.ownerId || auth.user?.id || 0
  return catelogs.value
    .filter((item) => item.ownerId === 0 || item.ownerId === ownerID)
    .map((item) => ({ label: item.name, value: item.id }))
}

/** 某一行是否可编辑 / 删除：管理员可以管理全部，普通用户只能管理自己的（共享内容是只读的） */
const canEditRow = (row: Tool) => auth.canManage(row.ownerId)

/** 某一行是否可以切换「共享 / 不共享」：只有管理员，且只能是自己维护的内容（共享的或归自己的） */
const canToggleShared = (row: Tool) => isAdmin.value && (row.ownerId === 0 || row.ownerId === auth.user?.id)

/** 某一行是否可以排进个人顺序：共享工具 + 自己的工具（管理员的表格里其他人的工具保持默认顺序） */
const canReorderRow = (row: Tool) => row.ownerId === 0 || row.ownerId === auth.user?.id

/** 是否已经设置过个人顺序 */
const hasUserSort = (row: Tool) => (row.userSort ?? 0) > 0

/** 手机布局：操作列不再固定到右侧（固定列会遮住窄屏里本就不多的内容） */
const isMobile = useIsMobile()

const tableRef = ref()
const addFormRef = ref<FormInstance>()
const addForm = reactive<ToolForm>(createEmptyForm())

const searchString = ref('')
const catelogName = ref('')
const ownerFilter = ref('')
const selectedRows = ref<Tool[]>([])
const requestLoading = ref(false)
// 批量重置/获取图标时逐个请求（每个都要抓取并下载图标），用 loading 避免重复点击
const bulkLoading = ref(false)
const showAdd = ref(false)
const page = ref(1)
const pageSize = ref(100)
/** 添加工具时是否正在抓取网址信息 */
const urlInfoLoading = ref(false)
/** 导入备份时是否正在请求 */
const importLoading = ref(false)

/** 每行「服务端已保存」的快照，用于判断是否被改动 / 撤销 */
const snapshotMap = reactive<Record<number, Tool>>({})
/** 每行是否正在保存 */
const savingMap = reactive<Record<number, boolean>>({})

/** 每行图标地址的版本号：logo 图片重新下载时文件名不变（覆盖同名文件），靠它给图标地址加 ?v= 强制重新取图 */
const logoVersionMap = reactive<Record<number, number>>({})

/** 表格里的图标地址：带版本号后地址会变，<el-image> 的 key 也跟着变，会重新加载一次图片 */
const logoCellUrl = (row: Tool) => {
  const url = getToolLogoUrl(row)
  const version = logoVersionMap[row.id] ?? 0
  return version ? `${url}${url.includes('?') ? '&' : '?'}v=${version}` : url
}

/** 图标可能被重新下载（同名文件被覆盖）时调用：版本号 +1，表格里的图标会立刻重新取图 */
const bumpLogoVersion = (id: number) => {
  logoVersionMap[id] = (logoVersionMap[id] ?? 0) + 1
}

const toolRules: FormRules = {
  name: [{ required: true, message: '请填写名称', trigger: 'blur' }],
  url: [
    { required: true, message: '请填写网址', trigger: 'blur' },
    { pattern: /^https?:\/\//, message: '网址必须以 http:// 或 https:// 开头', trigger: 'blur' },
  ],
  catelogId: [{ required: true, message: '请选择分类', trigger: 'change' }],
  // 内网网址选填：留空不校验，填了就必须是 http(s) 地址
  internalUrl: [
    {
      validator: (_rule: unknown, value: string, callback: (error?: Error) => void) => {
        const text = String(value ?? '').trim()
        if (text && !/^https?:\/\//i.test(text)) {
          callback(new Error('内网网址必须以 http:// 或 https:// 开头，留空表示没有'))
          return
        }
        callback()
      },
      trigger: 'blur',
    },
  ],
}

/**
 * 分类在表格里的先后：与首页默认栏的分类顺序一致（后端已按当前用户的分类个人顺序返回）。
 * 不在分类列表里的工具（未分类、分类已删除或对当前用户隐藏）归到最后的「未分类」块。
 */
const catelogRankMap = computed(() => {
  const map = new Map<number, number>()
  catelogs.value.forEach((item, index) => map.set(item.id, index))
  return map
})

const catelogRank = (row: Tool) => catelogRankMap.value.get(row.catelogId ?? 0) ?? Number.MAX_SAFE_INTEGER

/** 两个工具是否属于同一分类（未分类也算一类，用于限制只能在同一分类内拖动） */
const sameCatelog = (a: Tool, b: Tool) => (a.catelogId ?? 0) === (b.catelogId ?? 0)

/**
 * 表格数据：先按分类顺序把同一分类的工具排在一起（与首页默认栏一致），
 * 同一分类内再按当前用户的个人顺序（没排过的工具、管理员视角下其他用户的工具按默认顺序追加在后面）。
 * 与后端 applyUserToolOrder 的规则一致，只是多了一层「先按分类分组」。
 */
const sortedTools = computed(() =>
  [...allTools.value].sort((a, b) => {
    const cateOrder = catelogRank(a) - catelogRank(b)
    if (cateOrder !== 0) {
      return cateOrder
    }
    const rankA = hasUserSort(a) ? 0 : 1
    const rankB = hasUserSort(b) ? 0 : 1
    if (rankA !== rankB) {
      return rankA - rankB
    }
    if (rankA === 0 && a.userSort !== b.userSort) {
      return (a.userSort ?? 0) - (b.userSort ?? 0)
    }
    return (a.sort ?? 0) - (b.sort ?? 0) || a.id - b.id
  })
)

/** 排序列显示「分类内序号」：同一分类里从 1 开始，和首页默认栏里该分类的卡片顺序对应 */
const rowOrderMap = computed(() => {
  const map = new Map<number, number>()
  const counters = new Map<number, number>()
  sortedTools.value.forEach((row) => {
    const key = row.catelogId ?? 0
    const next = (counters.get(key) ?? 0) + 1
    counters.set(key, next)
    map.set(row.id, next)
  })
  return map
})

/** 行是否匹配搜索词 */
const matchSearch = (item: Tool) =>
  !searchString.value.trim() ||
  multiSearch(item.name, searchString.value) ||
  multiSearch(item.desc, searchString.value)

/** 行是否匹配归属筛选 */
const matchOwner = (item: Tool) =>
  !ownerFilter.value ||
  (ownerFilter.value === 'shared' ? item.ownerId === 0 : String(item.ownerId) === ownerFilter.value)

/** 行是否匹配分类筛选（按分类名称：不同用户下的同名分类会一起显示） */
const matchCatelog = (item: Tool) => !catelogName.value || item.catelog === catelogName.value

/** 搜索后的结果：两个筛选的可选项都从这批结果里取 */
const searchMatchedTools = computed(() =>
  // 订阅拼音分包就绪状态：分包加载完自动重算，补上拼音匹配结果（见 utils/match.ts）
  (void pinyinReady.value, sortedTools.value.filter(matchSearch))
)

/** 归属筛选后的结果：分类筛选项从这里取（选中归属后，分类只显示这批结果里的） */
const ownerMatchedTools = computed(() => searchMatchedTools.value.filter(matchOwner))

/** 分类筛选后的结果：归属筛选项从这里取（选中分类后，归属只显示这批结果里的） */
const catelogMatchedTools = computed(() => searchMatchedTools.value.filter(matchCatelog))

/**
 * 分类筛选的可选项：按分类名称去重（不同用户下可能有重名分类，只显示一次），
 * 只列出当前归属筛选结果里出现过的分类
 */
const catelogFilterOptions = computed(() => {
  const names = new Set<string>()
  ownerMatchedTools.value.forEach((item) => {
    const name = String(item.catelog ?? '').trim()
    if (name) {
      names.add(name)
    }
  })
  return [...names]
})

/**
 * 归属筛选的可选项：从当前分类筛选结果里取，共享在前，之后按用户 id 排列。
 * 管理员可以筛选「共享 + 自己 + 其他用户」；普通用户只有「共享 + 自己」。
 */
const ownerFilterOptions = computed(() => {
  const owners = new Map<number, string>()
  let hasShared = false
  catelogMatchedTools.value.forEach((item) => {
    if (item.ownerId === 0) {
      hasShared = true
      return
    }
    // 普通用户只能筛选共享和自己的数据（后端下发的也只有这两类）
    if (!isAdmin.value && item.ownerId !== auth.user?.id) {
      return
    }
    if (!owners.has(item.ownerId)) {
      owners.set(item.ownerId, item.ownerName || `用户 ${item.ownerId}`)
    }
  })
  const options: { label: string; value: string }[] = []
  if (hasShared) {
    options.push({ label: '共享', value: 'shared' })
  }
  ;[...owners.entries()]
    .sort((a, b) => a[0] - b[0])
    .forEach(([id, name]) => options.push({ label: name, value: String(id) }))
  return options
})

const filteredTools = computed(() =>
  searchMatchedTools.value.filter((item) => matchOwner(item) && matchCatelog(item))
)

// 选中一个筛选后，另一个只从已筛选的结果里选：原来选中的值不在新选项里时清掉，避免出现空列表
watch(ownerFilterOptions, (options) => {
  if (ownerFilter.value && !options.some((opt) => opt.value === ownerFilter.value)) {
    ownerFilter.value = ''
  }
})
watch(catelogFilterOptions, (options) => {
  if (catelogName.value && !options.includes(catelogName.value)) {
    catelogName.value = ''
  }
})

const pagedData = computed(() => {
  const start = (page.value - 1) * pageSize.value
  return filteredTools.value.slice(start, start + pageSize.value)
})

watch([searchString, catelogName, ownerFilter, pageSize], () => {
  page.value = 1
})

const loadData = async (force = false) => {
  try {
    await adminStore.load(force)
  } catch (error) {
    showApiError(error, '加载数据失败')
  }
}

const reload = () => loadData(true)

// ==================== 拖拽排序 ====================

/**
 * 把个人顺序重写成 1..n：按表格当前的分组顺序（分类顺序 + 分类内顺序）编号，
 * 所以首页各分类里的卡片相对顺序与这里完全一致；其他用户的工具不参与（保持追加在后面）。
 */
const buildSortUpdates = (list: Tool[]) => {
  const updates: { id: number; sort: number }[] = []
  let index = 0
  list.forEach((item) => {
    if (!canReorderRow(item)) {
      return
    }
    index += 1
    item.userSort = index
    updates.push({ id: item.id, sort: index })
  })
  return updates
}

const persistSort = async (movedId: number, targetId: number) => {
  const list = [...sortedTools.value]
  const from = list.findIndex((item) => item.id === movedId)
  const to = list.findIndex((item) => item.id === targetId)
  if (from < 0 || to < 0) {
    return
  }
  const moved = list[from]
  // 只能拖动共享工具和自己的工具（其他人的工具不在当前用户的个人顺序里）
  if (!canReorderRow(moved)) {
    return
  }
  // 双保险：跨分类不允许拖动（拖动过程中 canMove 已拦截）
  if (!sameCatelog(moved, list[to])) {
    return
  }
  list.splice(from, 1)
  list.splice(to, 0, moved)
  // 先写回本地，表格立即按新顺序刷新；保存的是当前用户的个人顺序，不影响其他人
  const updates = buildSortUpdates(list)
  try {
    await fetchUpdateUserToolsSort(updates)
    ElMessage({ message: '排序已更新', type: 'success', grouping: true, duration: 1200 })
  } catch (error) {
    showApiError(error, '排序更新失败')
    // 失败时以服务端数据为准
    await reload()
  }
}

useTableSortable({
  tableRef,
  rows: pagedData,
  draggable: '.row-personal',
  // 只能在同一分类内拖动：拖到别的分类（含未分类）的位置时不接收
  canMove: (dragged, related) => {
    const moved = toolOfRow(dragged)
    const target = toolOfRow(related)
    if (!moved || !target) {
      return true
    }
    return canReorderRow(moved) && sameCatelog(moved, target)
  },
  onEnd: (oldIndex, newIndex) => {
    const moved = pagedData.value[oldIndex]
    const target = pagedData.value[newIndex]
    if (!moved || !target) {
      return
    }
    persistSort(moved.id, target.id)
  },
})

// ==================== 行内编辑（点击单元格直接修改） ====================

/** 取出一行的可编辑字段（用于快照比对） */
const pickRow = (row: Tool): Tool => ({
  id: row.id,
  name: row.name,
  url: row.url,
  internalUrl: row.internalUrl,
  logo: row.logo,
  logoName: row.logoName,
  catelog: row.catelog,
  catelogId: row.catelogId,
  desc: row.desc,
  sort: row.sort,
  hide: row.hide,
  ownerId: row.ownerId,
  ownerName: row.ownerName,
  showInDefault: row.showInDefault,
})

/** 切换分类：同时更新分类 id 与名称（名称用于兼容旧接口与浏览器扩展） */
const onCatelogChange = (row: Tool, value: number | undefined) => {
  const id = Number(value) || 0
  const cate = catelogs.value.find((item) => item.id === id)
  row.catelogId = id
  row.catelog = cate?.name ?? ''
  void saveRow(row)
}

/** 数据（重新）加载后重建快照 */
const seedSnapshots = () => {
  Object.keys(snapshotMap).forEach((key) => delete snapshotMap[Number(key)])
  allTools.value.forEach((row) => {
    snapshotMap[row.id] = pickRow(row)
  })
}

watch(allTools, seedSnapshots, { immediate: true })

const isDirty = (row: Tool) => {
  const snap = snapshotMap[row.id]
  if (!snap) {
    return false
  }
  return (
    row.name !== snap.name ||
    row.url !== snap.url ||
    row.internalUrl !== snap.internalUrl ||
    row.logo !== snap.logo ||
    row.logoName !== snap.logoName ||
    row.catelog !== snap.catelog ||
    row.catelogId !== snap.catelogId ||
    row.desc !== snap.desc ||
    row.sort !== snap.sort ||
    Boolean(row.hide) !== Boolean(snap.hide) ||
    Boolean(row.showInDefault) !== Boolean(snap.showInDefault)
  )
}

const isSaving = (row: Tool) => savingMap[row.id] === true

/** 表格行样式：脏行、可拖拽行、分类分隔（每个分类的第一行加一条淡分隔线），并带上工具 id 供拖动校验用 */
const rowClassName = ({ row, rowIndex }: { row: Tool; rowIndex: number }) => {
  const prev = rowIndex > 0 ? pagedData.value[rowIndex - 1] : undefined
  const cateStart = !prev || !sameCatelog(prev, row)
  return [
    `tool-row-${row.id}`,
    isDirty(row) ? 'row-dirty' : '',
    canReorderRow(row) ? 'row-personal' : 'row-locked',
    cateStart ? 'row-cate-start' : '',
  ]
    .filter(Boolean)
    .join(' ')
}

/** 行元素对应的工具（行 class 里带了 tool-row-<id>，拖动过程中按元素查数据比按下标可靠） */
const toolOfRow = (el: HTMLElement) => {
  const match = el.className.match(/(?:^|\s)tool-row-(\d+)(?:\s|$)/)
  return match ? allTools.value.find((item) => item.id === Number(match[1])) : undefined
}

/** 行内保存前的校验（分类、描述允许留空，避免历史数据无法保存） */
const validateRow = (row: Tool) => {
  if (!row.name || !String(row.name).trim()) {
    return '名称不能为空'
  }
  if (!row.url || !String(row.url).trim()) {
    return '网址不能为空'
  }
  if (!/^https?:\/\//.test(String(row.url).trim())) {
    return '网址必须以 http:// 或 https:// 开头'
  }
  // 内网网址选填：留空表示没有内网地址
  const internalUrl = String(row.internalUrl ?? '').trim()
  if (internalUrl && !/^https?:\/\//i.test(internalUrl)) {
    return '内网网址必须以 http:// 或 https:// 开头，留空表示没有'
  }
  return ''
}

/** 保存单行（输入框失焦/回车、选择器与开关变化时自动触发） */
const saveRow = async (row: Tool) => {
  if (isSaving(row) || !canEditRow(row)) {
    return
  }
  const errorMessage = validateRow(row)
  if (errorMessage) {
    ElMessage.warning(errorMessage)
    return
  }
  const logo = String(row.logo ?? '').trim()
  const logoName = String(row.logoName ?? '').trim()
  const before = snapshotMap[row.id]
  const logoChanged =
    !before || logo !== String(before.logo ?? '').trim() || logoName !== String(before.logoName ?? '').trim()
  savingMap[row.id] = true
  try {
    // 内网网址选填：去空格后写回该行，留空即没有内网地址
    row.internalUrl = String(row.internalUrl ?? '').trim()
    const res = await fetchUpdateTool({
      ...pickRow(row),
      name: String(row.name).trim(),
      url: String(row.url).trim(),
      desc: String(row.desc ?? '').trim(),
    })
    if (res.success === false) {
      ElMessage.warning(res.errorMessage || '更新失败')
      return
    }
    snapshotMap[row.id] = pickRow(row)
    ElMessage({ message: '已保存', type: 'success', grouping: true, duration: 1500 })
    // logo 网址/图片名被改动时后端会重新获取图标，重新拉一次列表把最终值更新到表格
    if (logoChanged) {
      bumpLogoVersion(row.id)
      await reload()
    }
  } catch (error) {
    showApiWarning(error, '更新失败')
  } finally {
    savingMap[row.id] = false
  }
}

/** 切换「是否在默认页显示」：管理员改的是共享卡片的默认值，普通用户只改自己的（后端按身份处理） */
const handleToggleShowInDefault = async (row: Tool) => {
  const next = Boolean(row.showInDefault)
  try {
    await fetchSetToolShowInDefault(row.id, next)
    const snapshot = snapshotMap[row.id]
    if (snapshot) {
      snapshot.showInDefault = next
    }
    ElMessage({ message: next ? '已设为在默认页显示' : '已从默认页移除', type: 'success', grouping: true, duration: 1500 })
  } catch (error) {
    row.showInDefault = !next
    showApiWarning(error, '操作失败')
  }
}

/** 撤销该行未保存的修改 */
const revertRow = (row: Tool) => {
  const snap = snapshotMap[row.id]
  if (!snap) {
    return
  }
  Object.assign(row, pickRow(snap))
  ElMessage.info('已撤销未保存的修改')
}

// ==================== 上传图标（没有本地图标图片的行） ====================

/** 每行是否正在上传图标（上传期间按钮显示 loading，避免重复上传） */
const logoUploadingMap = reactive<Record<number, boolean>>({})

const isUploadingLogo = (row: Tool) => logoUploadingMap[row.id] === true

/**
 * 给该行上传一张本地图片当图标：图片按工具名称命名保存到所属用户的数据目录（images），
 * 与按网址自动抓取的图标命名一致，后端同时更新该行的图标网址与 logo 图片名
 */
const handleUploadLogo = async (row: Tool, file: UploadRawFile) => {
  if (logoUploadingMap[row.id] || !canEditRow(row)) {
    return false
  }
  logoUploadingMap[row.id] = true
  try {
    const saved = await fetchUploadToolLogo(row.id, file)
    bumpLogoVersion(row.id)
    ElMessage.success(saved.name ? `图片已保存到数据目录：${saved.name}` : '图片已保存到数据目录')
    await reload()
  } catch (error) {
    showApiWarning(error, '上传图片失败')
  } finally {
    logoUploadingMap[row.id] = false
  }
  // 交给 before-upload 返回 false：不让 el-upload 自己发请求，由上面的接口上传
  return false
}

// ==================== 增删改 ====================

const openAdd = () => {
  Object.assign(addForm, createEmptyForm())
  showAdd.value = true
}

/**
 * 根据填写的网址抓取信息：先清空名称/描述/图标网址/图标图片名，再填入抓取到的内容
 * 名称直接用接口返回的 title
 */
const autoFillFromUrl = async () => {
  const target = addForm.url.trim()
  if (!target) {
    return
  }
  if (!/^https?:\/\//.test(target)) {
    ElMessage.warning('网址必须以 http:// 或 https:// 开头')
    return
  }
  // 网址变了就先把上一次抓来的内容全部清掉，避免残留旧信息
  addForm.name = ''
  addForm.desc = ''
  addForm.logo = ''
  addForm.logoName = ''
  urlInfoLoading.value = true
  try {
    const info = (await fetchGetUrlInfo(target)) ?? { name: '', title: '', description: '', logo: '' }
    const filled: string[] = []
    // 名称直接用接口返回的 title
    const name = (info.title || '').trim()
    if (name) {
      addForm.name = name
      filled.push('名称')
    }
    const desc = (info.description || '').trim()
    if (desc) {
      addForm.desc = desc
      filled.push('描述')
    }
    const logo = (info.logo || '').trim()
    if (logo) {
      addForm.logo = logo
      filled.push('图标')
    }
    if (filled.length) {
      ElMessage.success(`已自动填充：${filled.join('、')}`)
    } else {
      ElMessage.warning('没能读取到网站信息，请手动填写')
    }
  } catch (error) {
    showApiWarning(error, '获取网址信息失败')
  } finally {
    urlInfoLoading.value = false
  }
}

const validateForm = async (formRef?: FormInstance) => {
  if (!formRef) {
    return false
  }
  return Boolean(await formRef.validate().catch(() => false))
}

const handleCreate = async () => {
  if (!(await validateForm(addFormRef.value))) {
    return
  }
  requestLoading.value = true
  try {
    // 排序落点（-1/负数排到最后、0 或留空排到最前、正数插入到该序号）与全表排序值重排
    // 统一由后端 /admin/tool 处理，前端只负责提交表单
    const cate = catelogs.value.find((item) => item.id === addForm.catelogId)
    const res = await fetchAddTool({
      ...addForm,
      catelog: cate?.name ?? '',
      internalUrl: String(addForm.internalUrl ?? '').trim(),
    })
    if (res.success === false) {
      ElMessage.warning(res.errorMessage || '添加失败')
      return
    }
    showAdd.value = false
    // 图标是后端后台抓的（不阻塞接口），这里等一小会儿再刷新列表，让图标尽量出现在本次结果里
    if (res.data?.logoFetching) {
      ElMessage.success('添加成功，图标稍后自动补上')
      setTimeout(() => reload(), 1500)
      return
    }
    ElMessage.success('添加成功!')
    await reload()
  } catch (error) {
    showApiWarning(error, '添加失败')
  } finally {
    requestLoading.value = false
  }
}

const handleDelete = async (id: number) => {
  try {
    await fetchDeleteTool(id)
    ElMessage.success('删除成功!')
  } catch (error) {
    showApiWarning(error, '删除失败')
  } finally {
    await reload()
  }
}

/** 共享 / 不共享：共享后归属变为「共享」、所有用户可见；不共享后归属回到自己，普通用户看不到 */
const handleToggleShared = async (row: Tool) => {
  const shared = row.ownerId !== 0
  try {
    await fetchSetToolShared(row.id, shared)
    ElMessage.success(shared ? '已共享，所有用户可见' : '已取消共享，只有你自己可见')
  } catch (error) {
    showApiWarning(error, '设置共享失败')
  } finally {
    await reload()
  }
}

const onSelectionChange = (rows: Tool[]) => {
  selectedRows.value = rows
}

const handleBulkDelete = async () => {
  let forbidden = 0
  for (const each of selectedRows.value) {
    try {
      await fetchDeleteTool(each.id)
    } catch (error) {
      forbidden++
      console.error(error)
    }
  }
  if (forbidden) {
    ElMessage.warning('部分共享卡片不能删除，已跳过')
  }
  ElMessage.success('删除成功!')
  await reload()
}

const handleBulkResetLogo = async () => {
  bulkLoading.value = true
  try {
    for (const each of selectedRows.value) {
      if (!canEditRow(each)) continue
      try {
        // 图标网址与图片名都传空：后端会按工具网址重新抓取图标，抓不到则都置空（前台显示默认图标）
        await fetchUpdateTool({ ...each, logo: '', logoName: '' })
        bumpLogoVersion(each.id)
      } catch (error) {
        console.error(error)
      }
    }
    ElMessage.success('重置成功!')
    await reload()
  } finally {
    bulkLoading.value = false
  }
}

const handleBulkCacheLogo = async () => {
  bulkLoading.value = true
  try {
    for (const each of selectedRows.value) {
      if (!canEditRow(each)) continue
      try {
        // 图片名传空：强制按工具网址重新抓取图标并下载到数据目录
        await fetchUpdateTool({ ...each, logoName: '' })
        bumpLogoVersion(each.id)
      } catch (error) {
        console.error(error)
      }
    }
    ElMessage.success('获取成功!')
    await reload()
  } finally {
    bulkLoading.value = false
  }
}

// ==================== 导入导出 ====================

/** 把导入的文件内容整理成备份结构，兼容旧版只有工具数组的导出文件 */
const normalizeBackup = (raw: unknown): BackupData | null => {
  if (Array.isArray(raw)) {
    return { version: 1, tools: raw as Tool[], catelogs: [], searchEngines: [] }
  }
  if (!raw || typeof raw !== 'object') {
    return null
  }
  const data = raw as Partial<BackupData>
  const backup: BackupData = {
    version: data.version ?? 1,
    // 导出者标识：后端据此校验只能导入自己（普通用户）或管理员导出的数据，必须原样带回
    exportedBy: data.exportedBy,
    exportedByRole: data.exportedByRole,
    exportedAt: data.exportedAt,
    tools: Array.isArray(data.tools) ? data.tools : [],
    catelogs: Array.isArray(data.catelogs) ? data.catelogs : [],
    searchEngines: Array.isArray(data.searchEngines) ? data.searchEngines : [],
  }
  if (!backup.tools.length && !backup.catelogs.length && !backup.searchEngines.length) {
    return null
  }
  return backup
}

const handleImportFile = (file: UploadRawFile) => {
  const reader = new FileReader()
  reader.readAsText(file)
  reader.onload = async (result) => {
    const content = result?.target?.result
    if (!content) {
      return
    }
    let payload: BackupData | null = null
    try {
      payload = normalizeBackup(JSON.parse(content as string))
    } catch (error) {
      console.error(error)
    }
    if (!payload) {
      ElMessage.warning('文件内容不是合法的备份数据')
      return
    }
    importLoading.value = true
    try {
      const res = await fetchImportAll(payload)
      const counts = res.data
      ElMessage.success(
        `导入成功：新增工具 ${counts?.tools ?? 0} 条、分类 ${counts?.catelogs ?? 0} 条、搜索引擎 ${counts?.searchEngines ?? 0} 条，跳过已有数据 ${counts?.skipped ?? 0} 条；图标会在后台按网址重新抓取并保存到数据目录`
      )
    } catch (error) {
      showApiWarning(error, '导入失败')
    } finally {
      importLoading.value = false
      clearSearchEngineCache()
      await reload()
    }
  }
  return false
}

/** 导出文件名用的时间戳，例如 20261001-1530 */
const exportStamp = () => {
  const now = new Date()
  const pad = (value: number) => `${value}`.padStart(2, '0')
  return `${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}-${pad(now.getHours())}${pad(now.getMinutes())}`
}

const handleExport = async () => {
  try {
    const data = await fetchExportAll()
    // 图标只导出图标网址，这里格式化后导出，方便查看与手工调整
    const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `nav-backup-${exportStamp()}.json`
    document.body.appendChild(a)
    a.click()
    document.body.removeChild(a)
    URL.revokeObjectURL(url)
    ElMessage.success('导出成功！')
  } catch (error) {
    showApiWarning(error, '导出失败')
  }
}

onMounted(async () => {
  await auth.load()
  // 每次进入都强制刷新：首页拖动过卡片顺序、分类页调整过分类顺序后，这里的顺序要跟着变
  loadData(true)
})
</script>

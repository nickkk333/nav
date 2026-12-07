<template>
  <el-card shadow="never" class="admin-card">
    <template #header>
      <div class="card-header">
        <div class="card-header-left">
          <span class="card-header-title">{{ `当前共 ${catelogs.length} 条` }}</span>
          <span class="card-header-tip">
            {{ isAdmin
              ? '你新建的分类默认只有自己可见，在操作列点「共享」后归属变为「共享」、所有用户可见；点「不共享」收回。「隐藏」控制普通用户是否能看到共享分类'
              : '共享分类由管理员维护，只有自己添加的分类可以修改、删除' }}
          </span>
        </div>
        <div class="card-header-right">
          <el-button type="primary" :icon="Plus" @click="openAdd">添加</el-button>
          <el-button :icon="Refresh" @click="reload">刷新</el-button>
          <TableColumnSettings table-key="categories" :columns="catelogColumns" />
        </div>
      </div>
    </template>

    <el-table
      ref="tableRef"
      v-loading="loading"
      :data="sortedCatelogs"
      :row-class-name="rowClassName"
      row-key="id"
    >
      <el-table-column v-if="isCol('sort')" width="92" align="center">
        <template #header>
          <span class="column-with-tip">
            排序
            <el-tooltip
              content="拖动只改你自己的顺序：共享分类和自己的分类可以混排，不影响其他用户"
              placement="top"
            >
              <el-icon><QuestionFilled /></el-icon>
            </el-tooltip>
          </span>
        </template>
        <template #default="{ row }">
          <div class="sort-cell">
            <el-icon v-if="canReorderRow(row)" class="drag-handle"><Rank /></el-icon>
            <span class="sort-value">{{ row.userSort || row.sort }}</span>
          </div>
        </template>
      </el-table-column>
      <el-table-column v-if="isCol('name')" label="名称" min-width="180">
        <template #default="{ row }">
          <el-input
            v-model="row.name"
            placeholder="请输入分类名称"
            :disabled="!canEditRow(row)"
            @change="saveRow(row)"
          />
        </template>
      </el-table-column>
      <el-table-column v-if="isAdmin && isCol('owner')" label="归属" width="110">
        <template #default="{ row }">
          <el-tag v-if="row.ownerId === 0" size="small" type="success" effect="plain">共享</el-tag>
          <el-tag v-else size="small" effect="plain">{{ row.ownerName || `用户 ${row.ownerId}` }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isAdmin && isCol('hide')" width="76" align="center">
        <template #header>
          <span class="column-with-tip">
            隐藏
            <el-tooltip content="只有管理员能设置：开启后普通用户的首页与管理页都看不到这个共享分类及其下的共享工具；普通用户自己的私有工具不会消失" placement="top">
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
            :title="`确定要删除分类 ${row.name} 及其下的卡片吗？其他用户放在这个分类里的卡片会变成未分类`"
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
  </el-card>

  <el-dialog v-model="showAdd" title="新建分类" width="480px" destroy-on-close>
    <el-form ref="addFormRef" :model="addForm" :rules="rules" label-width="80px">
      <el-form-item label="名称" prop="name">
        <el-input v-model="addForm.name" placeholder="请输入分类名称" />
      </el-form-item>
      <el-form-item label="排序" prop="sort">
        <el-tooltip
          content="-1（默认）排到最后；0 或留空排到最前；正数插入到该序号位置；保存后所有排序值会重排为 1、2、3…"
          placement="top"
        >
          <el-input-number v-model="addForm.sort" :min="-1" :step="1" controls-position="right" />
        </el-tooltip>
      </el-form-item>
      <el-form-item v-if="isAdmin" label="隐藏">
        <el-tooltip content="只有管理员能设置：开启后普通用户的首页与管理页都看不到这个共享分类及其下的共享工具" placement="top">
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
import { Plus, QuestionFilled, Rank, Refresh } from '@element-plus/icons-vue'
import type { FormInstance, FormRules } from 'element-plus'
import {
  fetchAddCateLog,
  fetchDeleteCatelog,
  fetchSetCatelogShared,
  fetchUpdateCateLog,
  fetchUpdateUserCatelogsSort,
  showApiError,
  showApiWarning,
} from '../../api'
import { useAdminStore } from '../../stores/admin'
import { useAuthStore } from '../../stores/auth'
import { useTableColumnsStore } from '../../stores/tableColumns'
import type { TableColumnOption } from '../../stores/tableColumns'
import { useIsMobile } from '../../composables/useIsMobile'
import { useTableSortable } from '../../composables/useTableSortable'
import TableColumnSettings from '../../components/TableColumnSettings.vue'
import type { Catelog } from '../../types'

interface CatelogForm {
  name: string
  sort: number
  hide: boolean
}

/** 新建分类：排序值默认 -1（排到最后） */
const createEmptyForm = (): CatelogForm => ({ name: '', sort: -1, hide: false })

const auth = useAuthStore()
const isAdmin = computed(() => auth.isAdmin)

/** 分类表格可隐藏的列 */
const catelogColumns = computed<TableColumnOption[]>(() => {
  const list: TableColumnOption[] = [
    { key: 'sort', label: '排序' },
    { key: 'name', label: '名称' },
  ]
  if (isAdmin.value) {
    list.push({ key: 'owner', label: '归属' }, { key: 'hide', label: '隐藏' })
  }
  return list
})
const cols = useTableColumnsStore()
const isCol = (key: string) => cols.isVisible('categories', key)

const adminStore = useAdminStore()
/** 手机布局：操作列不再固定到右侧（固定列会遮住窄屏里本就不多的内容） */
const isMobile = useIsMobile()
const loading = computed(() => adminStore.loading)
const catelogs = computed<Catelog[]>(() => adminStore.store.catelogs ?? [])
/**
 * 表格数据：设置了个人顺序的分类按 1..n 排在前面，其余（新加的分类、管理员视角下其他用户的分类）
 * 按后端默认顺序追加在后面。与后端 applyUserCatelogOrder 的规则一致。
 */
const hasUserSort = (row: Catelog) => (row.userSort ?? 0) > 0
const sortedCatelogs = computed<Catelog[]>(() =>
  [...catelogs.value].sort((a, b) => {
    const rankA = hasUserSort(a) ? 0 : 1
    const rankB = hasUserSort(b) ? 0 : 1
    if (rankA !== rankB) {
      return rankA - rankB
    }
    if (rankA === 0 && a.userSort !== b.userSort) {
      return (a.userSort ?? 0) - (b.userSort ?? 0)
    }
    // 其余保持后端默认顺序：共享分类在前，之后按归属用户、排序值
    return (
      (a.ownerId === 0 ? 0 : 1) - (b.ownerId === 0 ? 0 : 1) ||
      a.ownerId - b.ownerId ||
      (a.sort ?? 0) - (b.sort ?? 0) ||
      a.id - b.id
    )
  })
)

/** 某一行是否可编辑 / 删除：管理员可以管理全部，普通用户只能管理自己的 */
const canEditRow = (row: Catelog) => auth.canManage(row.ownerId)

/** 某一行是否可以切换「共享 / 不共享」：只有管理员，且只能是自己维护的内容（共享的或归自己的） */
const canToggleShared = (row: Catelog) =>
  isAdmin.value && (row.ownerId === 0 || row.ownerId === auth.user?.id)

/** 某一行是否可以排进个人顺序：共享分类 + 自己的分类（重命名/删除仍按 canEditRow 限制） */
const canReorderRow = (row: Catelog) =>
  row.ownerId === 0 || row.ownerId === auth.user?.id

const tableRef = ref<any>()
const addFormRef = ref<FormInstance>()
const addForm = reactive<CatelogForm>(createEmptyForm())
const showAdd = ref(false)
const requestLoading = ref(false)

/** 每行「服务端已保存」的快照，用于判断是否被改动 / 撤销 */
const snapshotMap = reactive<Record<number, Catelog>>({})
/** 每行是否正在保存 */
const savingMap = reactive<Record<number, boolean>>({})

const rules: FormRules = {
  name: [{ required: true, message: '请输入分类名称', trigger: 'blur' }],
  sort: [{ required: true, message: '请输入排序', trigger: 'change' }],
}

const reload = async () => {
  try {
    await adminStore.load(true)
  } catch (error) {
    showApiError(error, '加载数据失败')
  }
}

// ==================== 拖拽排序 ====================

/**
 * 把个人顺序重写成 1..n：共享分类和当前用户自己的分类都可以参与混排，
 * 管理员视角下其他人的分类不在个人顺序里，保持默认顺序追加在后面。
 */
const buildSortUpdates = (list: Catelog[]) => {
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
  const list = [...sortedCatelogs.value]
  const from = list.findIndex((item) => item.id === movedId)
  const to = list.findIndex((item) => item.id === targetId)
  if (from < 0 || to < 0) {
    return
  }
  const moved = list[from]
  // 只能拖动共享分类和自己的分类（其他人的分类不在当前用户的个人顺序里，只作为落点）
  if (!canReorderRow(moved)) {
    return
  }
  list.splice(from, 1)
  list.splice(to, 0, moved)
  // 先写回本地，表格立即按新顺序刷新；保存的是当前用户的个人顺序，不影响其他人
  const updates = buildSortUpdates(list)
  try {
    await fetchUpdateUserCatelogsSort(updates)
    ElMessage({ message: '排序已更新', type: 'success', grouping: true, duration: 1200 })
  } catch (error) {
    showApiError(error, '排序更新失败')
    await reload()
  }
}

useTableSortable({
  tableRef,
  rows: sortedCatelogs,
  draggable: '.row-personal',
  onEnd: (oldIndex, newIndex) => {
    const moved = sortedCatelogs.value[oldIndex]
    const target = sortedCatelogs.value[newIndex]
    if (!moved || !target) {
      return
    }
    persistSort(moved.id, target.id)
  },
})

// ==================== 行内编辑（点击单元格直接修改） ====================

/** 取出分类的可编辑字段（用于快照比对） */
const pickRow = (row: Catelog): Catelog => ({
  id: row.id,
  name: row.name,
  sort: row.sort,
  hide: row.hide,
  ownerId: row.ownerId,
  ownerName: row.ownerName,
})

/** 数据（重新）加载后重建快照 */
const seedSnapshots = () => {
  Object.keys(snapshotMap).forEach((key) => delete snapshotMap[Number(key)])
  catelogs.value.forEach((row) => {
    snapshotMap[row.id] = pickRow(row)
  })
}

watch(catelogs, seedSnapshots, { immediate: true })

const isDirty = (row: Catelog) => {
  const snap = snapshotMap[row.id]
  if (!snap) {
    return false
  }
  return (
    row.name !== snap.name ||
    (row.sort ?? 0) !== (snap.sort ?? 0) ||
    Boolean(row.hide) !== Boolean(snap.hide)
  )
}

const isSaving = (row: Catelog) => savingMap[row.id] === true

const rowClassName = ({ row }: { row: Catelog }) =>
  [isDirty(row) ? 'row-dirty' : '', canReorderRow(row) ? 'row-personal' : 'row-locked']
    .filter(Boolean)
    .join(' ')

/** 行内保存前的校验 */
const validateRow = (row: Catelog) => {
  if (!row.name || !String(row.name).trim()) {
    return '分类名称不能为空'
  }
  return ''
}

/** 保存单行（输入框失焦/回车、隐藏开关变化时自动触发） */
const saveRow = async (row: Catelog) => {
  if (isSaving(row) || !canEditRow(row)) {
    return
  }
  const errorMessage = validateRow(row)
  if (errorMessage) {
    ElMessage.warning(errorMessage)
    return
  }
  const newName = String(row.name).trim()
  savingMap[row.id] = true
  try {
    const res = await fetchUpdateCateLog({ ...pickRow(row), name: newName })
    if (res.success === false) {
      ElMessage.warning(res.errorMessage || '更新失败')
      return
    }
    row.name = newName
    // 改名 / 隐藏变化会影响该分类下的工具，重新拉一次数据保持一致
    snapshotMap[row.id] = pickRow(row)
    ElMessage({ message: '已保存', type: 'success', grouping: true, duration: 1500 })
  } catch (error) {
    showApiWarning(error, '更新失败')
    await reload()
  } finally {
    savingMap[row.id] = false
  }
}

/** 撤销该行未保存的修改 */
const revertRow = (row: Catelog) => {
  const snap = snapshotMap[row.id]
  if (!snap) {
    return
  }
  Object.assign(row, pickRow(snap))
  ElMessage.info('已撤销未保存的修改')
}

const openAdd = () => {
  Object.assign(addForm, createEmptyForm())
  showAdd.value = true
}

const handleCreate = async () => {
  const valid = await addFormRef.value?.validate().catch(() => false)
  if (!valid) {
    return
  }
  requestLoading.value = true
  try {
    const res = await fetchAddCateLog({ ...addForm })
    if (res.success === false) {
      ElMessage.warning(res.errorMessage || '添加失败')
      return
    }
    ElMessage.success('添加成功!')
    showAdd.value = false
  } catch (error) {
    showApiWarning(error, '添加失败')
  } finally {
    requestLoading.value = false
    await reload()
  }
}

const handleDelete = async (id: number) => {
  try {
    await fetchDeleteCatelog(id)
    ElMessage.success('删除分类成功')
  } catch (error) {
    showApiWarning(error, '删除分类失败')
  } finally {
    await reload()
  }
}

/** 共享 / 不共享：共享后归属变为「共享」、所有用户可见；不共享后归属回到自己，普通用户看不到 */
const handleToggleShared = async (row: Catelog) => {
  const shared = row.ownerId !== 0
  try {
    await fetchSetCatelogShared(row.id, shared)
    ElMessage.success(shared ? '已共享，所有用户可见' : '已取消共享，只有你自己可见')
  } catch (error) {
    showApiWarning(error, '设置共享失败')
  } finally {
    await reload()
  }
}

onMounted(async () => {
  await auth.load()
  adminStore.load().catch((error) => showApiError(error, '加载数据失败'))
})
</script>

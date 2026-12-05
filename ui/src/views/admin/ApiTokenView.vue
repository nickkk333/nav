<template>
  <el-card shadow="never" class="admin-card">
    <template #header>
      <div class="card-header">
        <div class="card-header-left">
          <span class="card-header-title">{{ `当前共 ${tokens.length} 条` }}</span>
          <span class="card-header-tip">
            {{ isAdmin
              ? '管理员可以为任意用户生成 Token 交给对方使用（例如在浏览器扩展里）；每个 Token 只能访问所属用户的数据'
              : 'Token 用于浏览器扩展等程序访问；只能创建、删除自己的 Token' }}
          </span>
        </div>
        <div class="card-header-right">
          <el-button type="primary" :icon="Plus" @click="openAdd">添加</el-button>
          <el-button :icon="Refresh" @click="reload">刷新</el-button>
          <TableColumnSettings table-key="apiToken" :columns="tokenColumns" />
        </div>
      </div>
    </template>

    <el-table v-loading="loading" :data="tokens" row-key="id">
      <el-table-column v-if="isCol('id')" prop="id" label="序号" width="90" />
      <el-table-column v-if="isCol('name')" prop="name" label="名称" width="180" />
      <el-table-column v-if="isAdmin && isCol('owner')" label="所属用户" width="140">
        <template #default="{ row }">
          <el-tag size="small" effect="plain">{{ row.ownerName || `用户 ${row.ownerId}` }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isCol('value')" label="值" min-width="320">
        <template #default="{ row }">
          <div class="token-value">
            <span class="token-text">{{ row.value }}</span>
            <el-tooltip content="复制" placement="top">
              <el-button link type="primary" :icon="CopyDocument" @click="copyToken(row.value)" />
            </el-tooltip>
          </div>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="120" :fixed="isMobile ? false : 'right'">
        <template #default="{ row }">
          <el-popconfirm :title="`确定要删除 Token ${row.name} 吗？`" @confirm="handleDelete(row.id)">
            <template #reference>
              <el-button link type="danger">删除</el-button>
            </template>
          </el-popconfirm>
        </template>
      </el-table-column>
    </el-table>
  </el-card>

  <el-dialog v-model="showAdd" title="新建 Token" width="480px" destroy-on-close>
    <el-form ref="formRef" :model="form" :rules="rules" label-width="90px">
      <el-form-item label="名称" prop="name">
        <el-input v-model="form.name" placeholder="请输入 API Token 名称" />
      </el-form-item>
      <el-form-item v-if="isAdmin" label="所属用户">
        <el-select v-model="form.ownerId" style="width: 100%">
          <el-option label="我自己（管理员）" :value="auth.user?.id ?? 0" />
          <el-option v-for="u in otherUsers" :key="u.id" :label="u.name" :value="u.id" />
        </el-select>
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="showAdd = false">取消</el-button>
      <el-button type="primary" :loading="requestLoading" @click="handleCreate">确定</el-button>
    </template>
  </el-dialog>

  <!-- 新建成功后展示一次 Token 的完整值，方便直接复制给使用方 -->
  <el-dialog v-model="createdToken.show" title="Token 已生成" width="560px">
    <p class="token-created-tip">
      请复制保存这个 Token，它只会完整显示这一次。在浏览器扩展的「扩展设置 → API Token」里填写即可；删除后需要重新生成。
    </p>
    <div class="token-created-box">
      <span class="token-created-value">{{ createdToken.value }}</span>
      <el-button type="primary" :icon="CopyDocument" @click="copyToken(createdToken.value)">复制</el-button>
    </div>
    <template #footer>
      <el-button type="primary" @click="createdToken.show = false">完成</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { CopyDocument, Plus, Refresh } from '@element-plus/icons-vue'
import type { FormInstance, FormRules } from 'element-plus'
import { fetchAddApiToken, fetchDeleteApiToken, showApiError, showApiWarning } from '../../api'
import { useAdminStore } from '../../stores/admin'
import { useAuthStore } from '../../stores/auth'
import { useTableColumnsStore } from '../../stores/tableColumns'
import type { TableColumnOption } from '../../stores/tableColumns'
import TableColumnSettings from '../../components/TableColumnSettings.vue'
import { useIsMobile } from '../../composables/useIsMobile'
import type { Token } from '../../types'

const auth = useAuthStore()
const isAdmin = computed(() => auth.isAdmin)

/** API Token 表格可隐藏的列 */
const tokenColumns = computed<TableColumnOption[]>(() => {
  const list: TableColumnOption[] = [
    { key: 'id', label: '序号' },
    { key: 'name', label: '名称' },
  ]
  if (isAdmin.value) {
    list.push({ key: 'owner', label: '所属用户' })
  }
  list.push({ key: 'value', label: '值' })
  return list
})
const cols = useTableColumnsStore()
const isCol = (key: string) => cols.isVisible('apiToken', key)

const adminStore = useAdminStore()
/** 手机布局：操作列不再固定到右侧（固定列会遮住窄屏里本就不多的内容） */
const isMobile = useIsMobile()
const loading = computed(() => adminStore.loading)
const tokens = computed<Token[]>(() => adminStore.store.tokens ?? [])
const otherUsers = computed(() => (adminStore.store.users ?? []).filter((u) => u.id !== auth.user?.id))

const formRef = ref<FormInstance>()
const showAdd = ref(false)
const requestLoading = ref(false)
const form = reactive<{ name: string; ownerId: number }>({ name: '', ownerId: 0 })
const createdToken = reactive({ show: false, value: '' })

const rules: FormRules = {
  name: [{ required: true, message: '请输入 API Token 名称', trigger: 'blur' }],
}

const reload = async () => {
  try {
    await adminStore.load(true)
  } catch (error) {
    showApiError(error, '加载数据失败')
  }
}

const openAdd = () => {
  form.name = ''
  form.ownerId = auth.user?.id ?? 0
  showAdd.value = true
}

const handleCreate = async () => {
  const valid = await formRef.value?.validate().catch(() => false)
  if (!valid) {
    return
  }
  requestLoading.value = true
  try {
    const res = await fetchAddApiToken({ name: form.name, ownerId: form.ownerId })
    const value = (res.data as { Value?: string } | undefined)?.Value ?? ''
    if (value) {
      createdToken.value = value
      createdToken.show = true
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
    await fetchDeleteApiToken(id)
    ElMessage.success('删除成功!')
  } catch (error) {
    showApiWarning(error, '删除失败')
  } finally {
    await reload()
  }
}

const copyToken = async (value: string) => {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(value)
    } else {
      const input = document.createElement('input')
      input.value = value
      document.body.appendChild(input)
      input.select()
      document.execCommand('copy')
      document.body.removeChild(input)
    }
    ElMessage.success('已复制到剪贴板')
  } catch (error) {
    ElMessage.warning('复制失败，请手动复制')
  }
}

onMounted(async () => {
  await auth.load()
  adminStore.load().catch((error) => showApiError(error, '加载数据失败'))
})
</script>

<style scoped>
.token-created-tip {
  margin: 0 0 12px;
  font-size: 13px;
  color: var(--text-secondary);
  line-height: 1.6;
}
.token-created-box {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border: 1px dashed var(--border-color);
  border-radius: 6px;
  background: var(--tag-bg);
}
.token-created-value {
  flex: 1;
  min-width: 0;
  font-family: Consolas, Monaco, monospace;
  font-size: 12px;
  word-break: break-all;
}
</style>

<template>
  <el-card shadow="never" class="admin-card">
    <template #header>
      <div class="card-header">
        <div class="card-header-left">
          <span class="card-header-title">{{ `当前共 ${users.length} 个用户` }}</span>
          <span class="card-header-tip">创建用户后把「用户名 + 唯一识别码」交给对方作为初始密码；识别码永久不变，可用于生成该用户的 API Token</span>
        </div>
        <div class="card-header-right">
          <el-button type="primary" :icon="Plus" @click="openCreate">创建用户</el-button>
          <el-button :icon="Refresh" @click="loadUsers">刷新</el-button>
        </div>
      </div>
    </template>

    <el-table v-loading="loading" :data="users" row-key="id">
      <el-table-column prop="id" label="ID" width="80" />
      <el-table-column prop="name" label="用户名" min-width="150" />
      <el-table-column label="角色" width="110">
        <template #default="{ row }">
          <el-tag :type="row.role === 'admin' ? 'danger' : 'info'" size="small">
            {{ row.role === 'admin' ? '管理员' : '普通用户' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="唯一识别码" min-width="200">
        <template #default="{ row }">
          <div class="code-cell">
            <span class="code-text">{{ row.uniqueCode || '—' }}</span>
            <el-tooltip v-if="row.uniqueCode" content="复制" placement="top">
              <el-button link type="primary" :icon="CopyDocument" @click="copyText(row.uniqueCode)" />
            </el-tooltip>
          </div>
        </template>
      </el-table-column>
      <el-table-column label="创建时间" width="180">
        <template #default="{ row }">
          <span>{{ formatTime(row.createdAt) }}</span>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="230" :fixed="isMobile ? false : 'right'">
        <template #default="{ row }">
          <el-button link type="primary" @click="openEdit(row)">修改</el-button>
          <el-button link type="primary" @click="openToken(row)">生成 Token</el-button>
        </template>
      </el-table-column>
    </el-table>
  </el-card>

  <!-- 创建用户：服务端生成唯一识别码作为初始密码 -->
  <el-dialog v-model="showCreate" title="创建用户" width="480px" destroy-on-close>
    <el-form ref="createFormRef" :model="createForm" :rules="rules" label-width="90px">
      <el-form-item label="用户名" prop="name">
        <el-input v-model="createForm.name" placeholder="请输入用户名" />
      </el-form-item>
      <el-form-item label="角色" prop="role">
        <el-select v-model="createForm.role" style="width: 100%">
          <el-option label="普通用户" value="user" />
          <el-option label="管理员" value="admin" />
        </el-select>
      </el-form-item>
      <div class="form-tip">
        创建成功后系统会生成唯一识别码，它与用户名一起作为初始密码；用户修改密码后识别码仍然保留。
      </div>
    </el-form>
    <template #footer>
      <el-button @click="showCreate = false">取消</el-button>
      <el-button type="primary" :loading="requestLoading" @click="handleCreate">确定</el-button>
    </template>
  </el-dialog>

  <!-- 创建成功：展示唯一识别码，并可立即为该用户生成 API Token -->
  <el-dialog v-model="showResult" title="用户创建成功" width="520px">
    <el-alert type="success" :closable="false" show-icon>
      <template #title>
        请把下面的用户名与唯一识别码交给新用户，作为首次登录的凭据。
      </template>
    </el-alert>
    <el-descriptions :column="1" border class="result-desc">
      <el-descriptions-item label="用户名">{{ createdUser?.name }}</el-descriptions-item>
      <el-descriptions-item label="唯一识别码">
        <div class="code-cell">
          <span class="code-text">{{ createdUser?.uniqueCode }}</span>
          <el-button link type="primary" :icon="CopyDocument" @click="copyText(createdUser?.uniqueCode || '')" />
        </div>
      </el-descriptions-item>
    </el-descriptions>
    <div v-if="createdToken" class="token-result">
      <div class="token-label">API Token（请复制给用户，用于浏览器扩展添加工具）</div>
      <div class="code-cell">
        <span class="token-text">{{ createdToken }}</span>
        <el-button link type="primary" :icon="CopyDocument" @click="copyText(createdToken)" />
      </div>
    </div>
    <template #footer>
      <el-button
        v-if="createdUser && !createdToken"
        :loading="tokenLoading"
        @click="generateTokenForCreated"
      >
        生成 API Token
      </el-button>
      <el-button type="primary" @click="showResult = false">完成</el-button>
    </template>
  </el-dialog>

  <!-- 修改用户：密码留空表示不修改，唯一识别码不可修改 -->
  <el-dialog v-model="showEdit" title="修改用户" width="480px" destroy-on-close>
    <el-form ref="editFormRef" :model="editForm" :rules="editRules" label-width="90px">
      <el-form-item label="用户名" prop="name">
        <el-input v-model="editForm.name" />
      </el-form-item>
      <el-form-item label="新密码" prop="password">
        <el-input v-model="editForm.password" type="password" show-password placeholder="留空表示不修改密码" />
      </el-form-item>
      <el-form-item label="角色" prop="role">
        <el-select v-model="editForm.role" style="width: 100%">
          <el-option label="普通用户" value="user" />
          <el-option label="管理员" value="admin" />
        </el-select>
      </el-form-item>
      <div class="form-tip">唯一识别码创建后不可修改；用户本人可以在「系统设置」里修改自己的密码。</div>
    </el-form>
    <template #footer>
      <el-button @click="showEdit = false">取消</el-button>
      <el-button type="primary" :loading="requestLoading" @click="handleUpdate">确定</el-button>
    </template>
  </el-dialog>

  <!-- 为某个用户生成 API Token -->
  <el-dialog v-model="showToken" title="生成 API Token" width="520px">
    <el-form label-width="90px">
      <el-form-item label="用户">
        <span>{{ tokenTarget?.name }}</span>
      </el-form-item>
      <el-form-item label="Token 名称">
        <el-input v-model="tokenName" placeholder="例如：浏览器扩展" />
      </el-form-item>
    </el-form>
    <div v-if="tokenResult" class="token-result">
      <div class="token-label">Token 已生成，请复制给用户</div>
      <div class="code-cell">
        <span class="token-text">{{ tokenResult }}</span>
        <el-button link type="primary" :icon="CopyDocument" @click="copyText(tokenResult)" />
      </div>
    </div>
    <template #footer>
      <el-button @click="showToken = false">关闭</el-button>
      <el-button type="primary" :loading="tokenLoading" @click="handleGenerateToken">生成</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { CopyDocument, Plus, Refresh } from '@element-plus/icons-vue'
import type { FormInstance, FormRules } from 'element-plus'
import {
  fetchAddApiToken,
  fetchAdminUpdateUser,
  fetchCreateUser,
  fetchGetUsers,
  showApiError,
  showApiWarning,
} from '../../api'
import { useAdminStore } from '../../stores/admin'
import { useIsMobile } from '../../composables/useIsMobile'
import type { User } from '../../types'

const adminStore = useAdminStore()
const isAdmin = computed(() => adminStore.isAdmin)
const isMobile = useIsMobile()

const users = ref<User[]>([])
const loading = ref(false)
const requestLoading = ref(false)
const tokenLoading = ref(false)

const showCreate = ref(false)
const showEdit = ref(false)
const showToken = ref(false)
const showResult = ref(false)
const createdUser = ref<User | null>(null)
const createdToken = ref('')
const tokenTarget = ref<User | null>(null)
const tokenName = ref('')
const tokenResult = ref('')

const createFormRef = ref<FormInstance>()
const editFormRef = ref<FormInstance>()
const createForm = reactive({ name: '', role: 'user' })
const editForm = reactive({ id: 0, name: '', password: '', role: 'user' })

const rules: FormRules = {
  name: [{ required: true, message: '请输入用户名', trigger: 'blur' }],
}
const editRules: FormRules = {
  name: [{ required: true, message: '请输入用户名', trigger: 'blur' }],
  password: [{ min: 4, message: '密码长度至少 4 位', trigger: 'blur' }],
}

const formatTime = (value?: number) => {
  if (!value) return '—'
  const date = new Date(value * 1000)
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(
    date.getDate()
  ).padStart(2, '0')} ${String(date.getHours()).padStart(2, '0')}:${String(date.getMinutes()).padStart(2, '0')}`
}

const copyText = async (text: string) => {
  if (!text) return
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
    } else {
      const input = document.createElement('input')
      input.value = text
      document.body.appendChild(input)
      input.select()
      document.execCommand('copy')
      document.body.removeChild(input)
    }
    ElMessage.success('已复制到剪贴板')
  } catch {
    ElMessage.warning('复制失败，请手动复制')
  }
}

const loadUsers = async () => {
  loading.value = true
  try {
    users.value = await fetchGetUsers()
  } catch (error) {
    showApiError(error, '加载用户失败')
  } finally {
    loading.value = false
  }
}

const openCreate = () => {
  createForm.name = ''
  createForm.role = 'user'
  createdUser.value = null
  createdToken.value = ''
  showCreate.value = true
}

const handleCreate = async () => {
  const valid = await createFormRef.value?.validate().catch(() => false)
  if (!valid) return
  requestLoading.value = true
  try {
    createdUser.value = await fetchCreateUser({ name: createForm.name, role: createForm.role })
    showCreate.value = false
    showResult.value = true
    await loadUsers()
    // 让 API Token 页的「所属用户」下拉立即看到新用户
    await adminStore.load(true)
  } catch (error) {
    showApiWarning(error, '创建用户失败')
  } finally {
    requestLoading.value = false
  }
}

const generateTokenForCreated = async () => {
  if (!createdUser.value) return
  tokenLoading.value = true
  try {
    const res = await fetchAddApiToken({
      name: `${createdUser.value.name}-extension`,
      ownerId: createdUser.value.role === 'admin' ? 0 : createdUser.value.id,
    })
    const data = res.data as { Value?: string } | undefined
    createdToken.value = data?.Value || ''
    if (!createdToken.value) {
      ElMessage.warning('Token 生成失败')
    }
  } catch (error) {
    showApiWarning(error, '生成 Token 失败')
  } finally {
    tokenLoading.value = false
  }
}

const openEdit = (row: User) => {
  editForm.id = row.id
  editForm.name = row.name
  editForm.password = ''
  editForm.role = row.role || 'user'
  showEdit.value = true
}

const handleUpdate = async () => {
  const valid = await editFormRef.value?.validate().catch(() => false)
  if (!valid) return
  requestLoading.value = true
  try {
    await fetchAdminUpdateUser(editForm.id, {
      name: editForm.name,
      password: editForm.password,
      role: editForm.role,
    })
    ElMessage.success('更新成功')
    showEdit.value = false
    await loadUsers()
    await adminStore.load(true)
  } catch (error) {
    showApiWarning(error, '更新失败')
  } finally {
    requestLoading.value = false
  }
}

const openToken = (row: User) => {
  tokenTarget.value = row
  tokenName.value = `${row.name}-extension`
  tokenResult.value = ''
  showToken.value = true
}

const handleGenerateToken = async () => {
  if (!tokenTarget.value) return
  tokenLoading.value = true
  try {
    const res = await fetchAddApiToken({
      name: tokenName.value || `${tokenTarget.value.name}-token`,
      ownerId: tokenTarget.value.role === 'admin' ? 0 : tokenTarget.value.id,
    })
    const data = res.data as { Value?: string } | undefined
    tokenResult.value = data?.Value || ''
    if (tokenResult.value) {
      ElMessage.success('Token 已生成')
    } else {
      ElMessage.warning('Token 生成失败')
    }
  } catch (error) {
    showApiWarning(error, '生成 Token 失败')
  } finally {
    tokenLoading.value = false
  }
}

onMounted(async () => {
  // 非管理员直接访问 /admin/users 时退回工具管理
  await adminStore.load()
  if (!isAdmin.value) {
    ElMessage.warning('仅管理员可访问用户管理')
    window.location.replace('/admin/tools')
    return
  }
  await loadUsers()
})
</script>

<style scoped>
.card-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.card-header-left {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}
.card-header-title {
  font-weight: 600;
}
.card-header-tip {
  color: var(--el-text-color-secondary);
  font-size: 12px;
}
.card-header-right {
  display: flex;
  align-items: center;
  gap: 8px;
}
.code-cell {
  display: flex;
  align-items: center;
  gap: 4px;
}
.code-text {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
}
.token-text {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  word-break: break-all;
}
.form-tip {
  color: var(--el-text-color-secondary);
  font-size: 12px;
  line-height: 1.6;
  margin-bottom: 12px;
}
.result-desc {
  margin-top: 16px;
}
.token-result {
  margin-top: 16px;
  padding: 12px;
  border-radius: 6px;
  background: var(--el-fill-color-light);
}
.token-label {
  font-size: 12px;
  color: var(--el-text-color-secondary);
  margin-bottom: 6px;
}
</style>

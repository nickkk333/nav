<template>
  <el-card shadow="never" class="admin-card">
    <template #header>
      <div class="card-header">
        <div class="card-header-left">
          <span class="card-header-title">{{ `当前共 ${users.length} 个用户` }}</span>
          <span class="card-header-tip">
            管理员把「用户名 + 唯一识别码」告诉新用户，用户即可用它登录；唯一识别码同时是初始密码，用户改密码后它保持不变
          </span>
        </div>
        <div class="card-header-right">
          <el-button type="primary" :icon="Plus" @click="openAdd">添加用户</el-button>
          <el-button :icon="Refresh" @click="reload">刷新</el-button>
        </div>
      </div>
    </template>

    <el-table v-loading="loading" :data="users" row-key="id">
      <el-table-column prop="id" label="序号" width="80" />
      <el-table-column prop="name" label="用户名" min-width="150" />
      <el-table-column label="角色" width="110">
        <template #default="{ row }">
          <el-tag v-if="row.role === 'admin'" size="small" type="success">管理员</el-tag>
          <el-tag v-else size="small" effect="plain">普通用户</el-tag>
        </template>
      </el-table-column>
      <el-table-column label="唯一识别码" min-width="220">
        <template #default="{ row }">
          <div v-if="row.uniqueCode" class="code-cell">
            <span class="code-text">{{ row.uniqueCode }}</span>
            <el-tooltip content="复制" placement="top">
              <el-button link type="primary" :icon="CopyDocument" @click="copyText(row.uniqueCode, '唯一识别码')" />
            </el-tooltip>
          </div>
          <span v-else class="readonly-cell is-empty">-</span>
        </template>
      </el-table-column>
      <el-table-column label="创建时间" width="180">
        <template #default="{ row }">
          {{ row.createdAt ? new Date(row.createdAt).toLocaleString() : '-' }}
        </template>
      </el-table-column>
      <el-table-column label="操作" width="260" :fixed="isMobile ? false : 'right'">
        <template #default="{ row }">
          <el-button link type="primary" @click="openToken(row)">生成 Token</el-button>
          <el-button v-if="row.role !== 'admin'" link type="warning" @click="resetPassword(row)">重置密码</el-button>
          <el-popconfirm
            v-if="row.role !== 'admin'"
            :title="`确定删除用户 ${row.name} 吗？他的私有工具、分类、便签、Token 与数据目录会一并删除，不可恢复`"
            @confirm="handleDelete(row)"
          >
            <template #reference>
              <el-button link type="danger">删除</el-button>
            </template>
          </el-popconfirm>
        </template>
      </el-table-column>
    </el-table>
  </el-card>

  <!-- 新建用户 -->
  <el-dialog v-model="showAdd" title="添加用户" width="460px" destroy-on-close>
    <el-form ref="addFormRef" :model="addForm" :rules="rules" label-width="80px" @submit.prevent>
      <el-form-item label="用户名" prop="name">
        <el-input v-model="addForm.name" placeholder="请输入用户名" @keyup.enter="handleCreate" />
      </el-form-item>
    </el-form>
    <p class="dialog-tip">创建后服务端会生成一个唯一识别码作为初始密码；请把它和用户名一起告诉新用户。</p>
    <template #footer>
      <el-button @click="showAdd = false">取消</el-button>
      <el-button type="primary" :loading="requestLoading" @click="handleCreate">创建</el-button>
    </template>
  </el-dialog>

  <!-- 创建成功后展示账号信息 -->
  <el-dialog v-model="created.show" title="用户创建成功" width="560px">
    <p class="dialog-tip">请把下面的用户名与唯一识别码告诉新用户（唯一识别码就是初始密码，用户登录后可以自己修改密码）。</p>
    <div class="created-row">
      <span class="created-label">用户名</span>
      <span class="created-value">{{ created.name }}</span>
      <el-button link type="primary" :icon="CopyDocument" @click="copyText(created.name, '用户名')" />
    </div>
    <div class="created-row">
      <span class="created-label">唯一识别码</span>
      <span class="created-value code-text">{{ created.uniqueCode }}</span>
      <el-button link type="primary" :icon="CopyDocument" @click="copyText(created.uniqueCode, '唯一识别码')" />
    </div>
    <template #footer>
      <el-button type="primary" plain :loading="tokenLoading" @click="createTokenForCreated">生成 API Token</el-button>
      <el-button @click="created.show = false">完成</el-button>
    </template>
  </el-dialog>

  <!-- Token 生成结果（只显示一次） -->
  <el-dialog v-model="createdToken.show" title="API Token 已生成" width="580px">
    <p class="dialog-tip">把 Token 复制给用户，在浏览器扩展的「扩展设置 → API Token」里填写即可；它只会完整显示这一次。</p>
    <div class="token-box">
      <span class="created-value">{{ createdToken.value }}</span>
      <el-button type="primary" :icon="CopyDocument" @click="copyText(createdToken.value, 'Token')">复制</el-button>
    </div>
    <template #footer>
      <el-button type="primary" @click="createdToken.show = false">完成</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { CopyDocument, Plus, Refresh } from '@element-plus/icons-vue'
import type { FormInstance, FormRules } from 'element-plus'
import {
  fetchAdminUpdateUser,
  fetchCreateUser,
  fetchCreateUserToken,
  fetchDeleteUser,
  fetchGetUsers,
  showApiError,
  showApiWarning,
} from '../../api'
import { useAuthStore } from '../../stores/auth'
import { useIsMobile } from '../../composables/useIsMobile'
import type { User } from '../../types'

const auth = useAuthStore()
const isMobile = useIsMobile()
const loading = ref(false)
const requestLoading = ref(false)
const tokenLoading = ref(false)
const users = ref<User[]>([])

const addFormRef = ref<FormInstance>()
const showAdd = ref(false)
const addForm = reactive({ name: '' })
const rules: FormRules = {
  name: [{ required: true, message: '请输入用户名', trigger: 'blur' }],
}

const created = reactive({ show: false, id: 0, name: '', uniqueCode: '' })
const createdToken = reactive({ show: false, value: '' })

const reload = async () => {
  loading.value = true
  try {
    users.value = await fetchGetUsers()
  } catch (error) {
    showApiError(error, '加载用户失败')
  } finally {
    loading.value = false
  }
}

const openAdd = () => {
  addForm.name = ''
  showAdd.value = true
}

const handleCreate = async () => {
  const valid = await addFormRef.value?.validate().catch(() => false)
  if (!valid) {
    return
  }
  requestLoading.value = true
  try {
    const user = await fetchCreateUser(addForm.name)
    showAdd.value = false
    created.id = user.id
    created.name = user.name
    created.uniqueCode = user.uniqueCode || ''
    created.show = true
    await reload()
  } catch (error) {
    showApiWarning(error, '创建用户失败')
  } finally {
    requestLoading.value = false
  }
}

/** 为刚创建的用户生成 API Token（可以直接复制给新用户配置浏览器扩展） */
const createTokenForCreated = async () => {
  if (!created.id) {
    return
  }
  tokenLoading.value = true
  try {
    const token = await fetchCreateUserToken(created.id, '浏览器扩展')
    createdToken.value = token.value
    createdToken.show = true
    ElMessage.success('Token 已生成，请复制给用户')
  } catch (error) {
    showApiWarning(error, '生成 Token 失败')
  } finally {
    tokenLoading.value = false
  }
}

const openToken = async (row: User) => {
  try {
    await ElMessageBox.confirm(
      `为「${row.name}」生成一个新的 API Token 吗？生成后请复制给对方，它只显示这一次。`,
      '生成 API Token',
      { type: 'info', confirmButtonText: '生成', cancelButtonText: '取消' }
    )
  } catch {
    return
  }
  try {
    const token = await fetchCreateUserToken(row.id, '浏览器扩展')
    createdToken.value = token.value
    createdToken.show = true
  } catch (error) {
    showApiWarning(error, '生成 Token 失败')
  }
}

/** 重置密码为唯一识别码（用户忘记密码时使用；唯一识别码本身不会变） */
const resetPassword = async (row: User) => {
  if (!row.uniqueCode) {
    return
  }
  try {
    await ElMessageBox.confirm(
      `把「${row.name}」的登录密码重置为唯一识别码吗？用户可以再用唯一识别码登录，之后可以自己改密码。`,
      '重置密码',
      { type: 'warning', confirmButtonText: '重置', cancelButtonText: '取消' }
    )
  } catch {
    return
  }
  try {
    await fetchAdminUpdateUser(row.id, { password: row.uniqueCode })
    ElMessage.success('密码已重置为唯一识别码')
  } catch (error) {
    showApiWarning(error, '重置失败')
  }
}

const handleDelete = async (row: User) => {
  try {
    await fetchDeleteUser(row.id)
    ElMessage.success('用户已删除')
  } catch (error) {
    showApiWarning(error, '删除失败')
  } finally {
    await reload()
  }
}

const copyText = async (value: string, label: string) => {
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
    ElMessage.success(`${label}已复制到剪贴板`)
  } catch {
    ElMessage.warning('复制失败，请手动复制')
  }
}

onMounted(async () => {
  await auth.load()
  await reload()
})
</script>

<style scoped>
.dialog-tip {
  margin: 0 0 12px;
  font-size: 13px;
  line-height: 1.6;
  color: var(--text-secondary);
}
.code-cell {
  display: flex;
  align-items: center;
  gap: 6px;
}
.code-text {
  font-family: Consolas, Monaco, monospace;
  letter-spacing: 1px;
}
.created-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
  margin-bottom: 8px;
  border: 1px dashed var(--border-color);
  border-radius: 6px;
  background: var(--tag-bg);
}
.created-label {
  width: 88px;
  flex-shrink: 0;
  font-size: 13px;
  color: var(--text-secondary);
}
.created-value {
  flex: 1;
  min-width: 0;
  font-size: 13px;
  word-break: break-all;
}
.token-box {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border: 1px dashed var(--border-color);
  border-radius: 6px;
  background: var(--tag-bg);
}
</style>

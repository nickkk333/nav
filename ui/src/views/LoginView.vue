<template>
  <div class="login-container">
    <el-card class="login-box" shadow="always">
      <h2 class="login-title">Nav 登录</h2>
      <el-form ref="formRef" :model="form" :rules="rules" label-position="top" @submit.prevent>
        <el-form-item prop="name">
          <el-input v-model="form.name" size="large" placeholder="用户名" :prefix-icon="User" />
        </el-form-item>
        <el-form-item prop="password">
          <el-input
            v-model="form.password"
            size="large"
            type="password"
            placeholder="密码"
            show-password
            :prefix-icon="Lock"
            @keyup.enter="handleSubmit"
          />
        </el-form-item>
        <div class="login-options">
          <el-checkbox v-model="form.remember">保持登录（7 天内免登录）</el-checkbox>
        </div>
        <el-button class="login-button" type="primary" size="large" :loading="loading" @click="handleSubmit">
          登录
        </el-button>
      </el-form>
      <p class="login-tip">本导航站所有页面都需要登录后访问；忘记密码请联系管理员。</p>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { Lock, User } from '@element-plus/icons-vue'
import type { FormInstance, FormRules } from 'element-plus'
import { login, resolveError } from '../api'
import { useAuthStore } from '../stores/auth'
import { useAdminStore } from '../stores/admin'

const router = useRouter()
const route = useRoute()
const auth = useAuthStore()

const formRef = ref<FormInstance>()
const loading = ref(false)
const form = reactive({
  name: '',
  password: '',
  remember: false,
})

const rules: FormRules = {
  name: [{ required: true, message: '请输入用户名', trigger: 'blur' }],
  password: [{ required: true, message: '请输入密码', trigger: 'blur' }],
}

/** 登录成功后的回跳地址：只接受站内路径，避免被利用跳到外部站点 */
const redirectTarget = () => {
  const raw = String(route.query.redirect || '')
  if (raw.startsWith('/') && !raw.startsWith('//')) {
    return raw
  }
  return '/'
}

const handleSubmit = async () => {
  if (!formRef.value) {
    return
  }
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) {
    return
  }
  loading.value = true
  try {
    const res = await login(form.name, form.password, form.remember)
    if (res.success && res.data?.token) {
      localStorage.setItem('_token', res.data.token)
      // 切换账号后清掉上一个用户的管理页缓存
      useAdminStore().reset()
      if (res.data.user) auth.setUser(res.data.user)
      ElMessage.success('登录成功')
      router.replace(redirectTarget())
    } else {
      ElMessage.error(res.errorMessage || res.message || '登录失败')
    }
  } catch (error) {
    ElMessage.error(resolveError(error, '登录失败'))
  } finally {
    loading.value = false
  }
}
</script>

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
          <el-checkbox v-model="form.remember">保持登录（7 天免登录）</el-checkbox>
        </div>
        <el-button class="login-button" type="primary" size="large" :loading="loading" @click="handleSubmit">
          登录
        </el-button>
      </el-form>
    </el-card>
    <!-- <div class="github-link">
      <a href="https://github.com/nickkk333/nav" target="_blank" rel="noopener noreferrer">
        <svg height="24" width="24" viewBox="0 0 16 16" aria-hidden="true">
          <path
            fill="currentColor"
            d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.013 8.013 0 0 0 16 8c0-4.42-3.58-8-8-8z"
          />
        </svg>
        <span>Nav</span>
      </a>
    </div> -->
  </div>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { Lock, User } from '@element-plus/icons-vue'
import type { FormInstance, FormRules } from 'element-plus'
import { login, resolveError } from '../api'
import { setAuthToken } from '../utils/auth'

const router = useRouter()
const route = useRoute()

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

/** 登录成功后的跳转地址：只接受站内路径，避免被 redirect 参数带到外部站点 */
const resolveRedirect = () => {
  const redirect = route.query.redirect
  return typeof redirect === 'string' && redirect.startsWith('/') && !redirect.startsWith('//') ? redirect : '/'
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
      setAuthToken(res.data.token, form.remember)
      ElMessage.success('登录成功')
      router.replace(resolveRedirect())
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
<template>
  <div class="setting-page">
    <el-card shadow="never" class="admin-card">
      <template #header>修改用户信息</template>
      <el-form ref="userFormRef" v-loading="loading" :model="userForm" :rules="userRules" label-width="140px">
        <el-form-item label="用户名" prop="name">
          <el-input v-model="userForm.name" :disabled="!isAdmin" placeholder="请输入新用户名" />
          <div v-if="!isAdmin" class="form-tip">用户名由管理员维护；忘记密码请联系管理员重置</div>
        </el-form-item>
        <el-form-item label="密码" prop="password">
          <el-input v-model="userForm.password" type="password" show-password placeholder="请输入新密码" />
          <div class="form-tip">修改密码不影响你的唯一识别码与已生成的 API Token；提交后会自动退出登录，请用新密码重新登录</div>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="requestLoading" @click="handleUpdateUser">提交</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never" class="admin-card">
      <template #header>修改网站信息</template>
      <el-form ref="settingFormRef" v-loading="loading" :model="settingForm" :rules="settingRules" label-width="140px">
        <el-form-item label="网站标题" prop="title">
          <el-input v-model="settingForm.title" placeholder="请输入网站标题" />
        </el-form-item>
        <el-form-item label="公信部备案" prop="govRecord">
          <el-input v-model="settingForm.govRecord" placeholder="请输入网站备案信息" />
        </el-form-item>
        <el-form-item label="网站 logo" prop="favicon">
          <ImageUploader
            v-model="settingForm.favicon"
            variant="card"
            placeholder="请输入在线图片网址"
            accept=".png,.svg,.ico"
            :previews="logoPreviews"
            hint="上传一张图片即可；支持 png / svg / ico，大小不超过 5MB"
            @uploaded="handleLogoUploaded"
          />
        </el-form-item>
        <el-form-item label="首页背景图" prop="backgroundImage">
          <ImageUploader
            v-model="settingForm.backgroundImage"
            variant="cover"
            placeholder="上传图片或输入图片地址，留空且开启「使用必应壁纸」时使用必应每日壁纸"
            hint="前台首页会作为全屏背景图；留空且开启「使用必应壁纸」时使用必应每日壁纸"
          />
        </el-form-item>
        <el-form-item label="使用必应壁纸">
          <el-tooltip
            content="只对你自己生效：开启且首页背景图留空时使用必应每日壁纸；关闭后背景图留空也不使用必应壁纸。壁纸由服务端全局只保存一份，所有用户共用"
            placement="top"
          >
            <el-switch v-model="settingForm.useBingWallpaper" inline-prompt active-text="开" inactive-text="关" />
          </el-tooltip>
        </el-form-item>
        <el-form-item label="无图标填充图" prop="defaultLogo">
          <ImageUploader
            v-model="settingForm.defaultLogo"
            variant="list"
            accept=".png,.svg,.webp"
            placeholder="上传图片或输入图片地址（推荐 png），留空则用名称首字符占位"
            hint="工具或搜索引擎没有自己的图标时用来填充的图片；留空则用名称首字符占位"
          />
        </el-form-item>
        <el-form-item label="主题配色">
          <el-tooltip content="配色只对你自己生效：自动按系统偏好与时间切换，浅色 / 深色为固定配色；保存后立即生效" placement="top">
            <el-segmented v-model="settingForm.colorTheme" :options="themeOptions" class="theme-segmented" />
          </el-tooltip>
        </el-form-item>
        <el-form-item label="默认跳转方式" prop="jumpTargetBlank">
          <el-tooltip content="选择点击卡片后默认的跳转方式" placement="top">
            <el-radio-group v-model="settingForm.jumpTargetBlank">
              <el-radio :value="false">原地跳转</el-radio>
              <el-radio :value="true">新标签页</el-radio>
            </el-radio-group>
          </el-tooltip>
        </el-form-item>
        <el-form-item label="默认搜索引擎">
          <el-tooltip content="回车无匹配卡片、或按 Ctrl+Enter 时使用的搜索引擎；选「自动」则用第一个启用的引擎" placement="top">
            <el-select v-model="settingForm.defaultSearchEngine" style="width: 100%">
              <el-option label="自动（第一个启用的引擎）" :value="0" />
              <el-option v-for="e in engines" :key="e.id" :label="e.name" :value="e.id" />
            </el-select>
          </el-tooltip>
        </el-form-item>
        <el-form-item label="卡片持续显示时间">
          <el-tooltip :content="`鼠标移动或滚动后卡片与分类名显示的秒数，可填 ${MIN_CARD_SHOW_DURATION}-${MAX_CARD_SHOW_DURATION}，默认 ${DEFAULT_CARD_SHOW_DURATION} 秒`" placement="top">
            <el-input-number
              v-model="settingForm.cardShowDuration"
              :min="MIN_CARD_SHOW_DURATION"
              :max="MAX_CARD_SHOW_DURATION"
              :step="1"
              controls-position="right"
            />
          </el-tooltip>
        </el-form-item>
        <el-form-item v-if="isAdmin" label="用户数据目录">
          <el-tooltip
            content="服务器级设置，只有管理员能修改：每个用户的数据（图片、便签附件、备份）保存在该目录下的 users/<用户id>，必应每日壁纸保存在该目录下的「每日壁纸」。可填相对路径或绝对路径；留空使用默认目录。修改后已有文件不会自动迁移"
            placement="top"
          >
            <el-input v-model="settingForm.memoFileDir" clearable placeholder="留空使用默认目录" />
          </el-tooltip>
        </el-form-item>
        <el-form-item v-if="isAdmin" label="保存必应壁纸">
          <el-tooltip
            content="服务器级设置，只有管理员能修改：开启后按日期保留每天的必应壁纸（历史只增不删）；关闭后不再保存历史，只保留固定文件名的「每日壁纸」"
            placement="top"
          >
            <el-switch v-model="settingForm.saveBingWallpaper" inline-prompt active-text="开" inactive-text="关" />
          </el-tooltip>
        </el-form-item>
        <el-form-item label="隐藏管理员后台卡片">
          <el-tooltip content="默认展示，开启后将在你的前台隐藏管理员卡片" placement="top">
            <el-switch v-model="settingForm.hideAdmin" inline-prompt active-text="开" inactive-text="关" />
          </el-tooltip>
        </el-form-item>
        <el-form-item label="隐藏 Github 按钮">
          <el-tooltip content="默认展示，开启后将在你的前台隐藏 Github 按钮" placement="top">
            <el-switch v-model="settingForm.hideGithub" inline-prompt active-text="开" inactive-text="关" />
          </el-tooltip>
        </el-form-item>
        <el-form-item label="隐藏便签入口">
          <el-tooltip content="开启后将在你的前台隐藏便签入口（便签内容仍然保存在服务端）" placement="top">
            <el-switch v-model="settingForm.hideMemo" inline-prompt active-text="开" inactive-text="关" />
          </el-tooltip>
        </el-form-item>
        <el-form-item label="隐藏分类导航">
          <el-tooltip content="默认展示，开启后你的前台首页不再显示顶部的分类标签栏" placement="top">
            <el-switch v-model="settingForm.hideCatelogNav" inline-prompt active-text="开" inactive-text="关" />
          </el-tooltip>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="requestLoading" @click="handleUpdateSetting">提交</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never" class="admin-card">
      <template #header>修改网站配置</template>
      <el-form v-loading="loading" :model="siteConfigForm" label-width="140px">
        <el-form-item label="无图模式">
          <el-tooltip content="开启后你的前台将不展示工具 logo 等图片" placement="top">
            <el-switch v-model="siteConfigForm.noImageMode" inline-prompt active-text="开" inactive-text="关" />
          </el-tooltip>
        </el-form-item>
        <el-form-item label="精简模式">
          <el-tooltip content="开启后卡片只显示标题和 logo，如果同时开启无图模式则只显示标题" placement="top">
            <el-switch v-model="siteConfigForm.compactMode" inline-prompt active-text="开" inactive-text="关" />
          </el-tooltip>
        </el-form-item>
        <el-form-item label="每行显示数量">
          <el-tooltip :content="`首页每行展示的网站数量，可填 1-${MAX_CARDS_PER_ROW}，默认 ${DEFAULT_CARDS_PER_ROW}`" placement="top">
            <el-input-number
              v-model="siteConfigForm.cardsPerRow"
              :min="1"
              :max="MAX_CARDS_PER_ROW"
              :step="1"
              controls-position="right"
            />
          </el-tooltip>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="requestLoading" @click="handleUpdateSiteConfig">提交</el-button>
        </el-form-item>
      </el-form>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import { fetchGetAllSearchEngines, fetchUpdateSetting, fetchUpdateSiteConfig, fetchUpdateUser, fetchUploadImage, logout, showApiError, showApiWarning } from '../../api'
import { useAdminStore } from '../../stores/admin'
import { useAuthStore } from '../../stores/auth'
import ImageUploader from '../../components/ImageUploader.vue'
import { createSquarePng } from '../../utils/image'
import { DEFAULT_CARDS_PER_ROW, MAX_CARDS_PER_ROW } from '../../utils/setting'
import { DEFAULT_CARD_SHOW_DURATION, MAX_CARD_SHOW_DURATION, MIN_CARD_SHOW_DURATION, setColorTheme } from '../../utils/theme'
import type { SearchEngine } from '../../types'

/** 主题配色的分段选项：自动跟随系统偏好与时间，浅色 / 深色为固定配色 */
const themeOptions = [
  { label: '自动', value: 'auto' },
  { label: '浅色', value: 'light' },
  { label: '深色', value: 'dark' },
]

/** 网站 logo 的默认图标（内置在 public/ 下）：清除 logo 或清空输入框时回落到这三个 */
const DEFAULT_LOGO_IMAGES = {
  favicon: 'favicon.ico',
  logo192: 'logo192.png',
  logo512: 'logo512.png',
}

const defaultSettingForm = () => ({
  favicon: DEFAULT_LOGO_IMAGES.favicon,
  title: 'Nav',
  govRecord: '',
  logo192: DEFAULT_LOGO_IMAGES.logo192,
  logo512: DEFAULT_LOGO_IMAGES.logo512,
  hideAdmin: false,
  hideGithub: false,
  hideMemo: false,
  hideCatelogNav: false,
  jumpTargetBlank: true,
  backgroundImage: '',
  useBingWallpaper: true,
  saveBingWallpaper: false,
  defaultLogo: '',
  defaultSearchEngine: 0,
  colorTheme: 'auto',
  cardShowDuration: DEFAULT_CARD_SHOW_DURATION,
  memoFileDir: '',
})

const auth = useAuthStore()
const router = useRouter()
const isAdmin = computed(() => auth.isAdmin)
const adminStore = useAdminStore()
const loading = computed(() => adminStore.loading)

const userFormRef = ref<FormInstance>()
const settingFormRef = ref<FormInstance>()
const requestLoading = ref(false)

const engines = ref<SearchEngine[]>([])
const loadEngines = async () => {
  try {
    const all = await fetchGetAllSearchEngines()
    // 默认搜索引擎下拉只列当前用户实际能用的：管理员用共享引擎，普通用户是共享的（启用的）加上自己的
    engines.value = all.filter((engine) => {
      if (engine.ownerId === 0) {
        return auth.isAdmin || engine.enabled
      }
      return engine.ownerId === auth.user?.id
    })
  } catch {
    engines.value = []
  }
}

const userForm = reactive({ name: '', password: '' })
const settingForm = reactive(defaultSettingForm())
const siteConfigForm = reactive({
  noImageMode: false,
  compactMode: false,
  cardsPerRow: DEFAULT_CARDS_PER_ROW,
})

/** 网站 logo 的右侧预览：favicon 用原图，192 / 512 用上传后自动生成的方形 PNG；
 *  字段为空（被清除）时显示内置默认图标，与前台实际回落的图标一致 */
const logoPreviews = computed(() => [
  { label: 'favicon.ico', url: settingForm.favicon || DEFAULT_LOGO_IMAGES.favicon, size: 32 },
  { label: '192x192', url: settingForm.logo192 || DEFAULT_LOGO_IMAGES.logo192, size: 80 },
  { label: '512x512', url: settingForm.logo512 || DEFAULT_LOGO_IMAGES.logo512, size: 120 },
])

/** 清除网站 logo（点「清除」或清空输入框）时把三个字段一起清空 */
watch(
  () => settingForm.favicon,
  (value) => {
    if (!value) {
      settingForm.logo192 = ''
      settingForm.logo512 = ''
    }
  }
)

/** 上传网站 logo 后，用同一张图生成 192 / 512 方形 PNG 再上传 */
const handleLogoUploaded = async (file: File) => {
  try {
    const [png192, png512] = await Promise.all([createSquarePng(file, 192), createSquarePng(file, 512)])
    const [url192, url512] = await Promise.all([fetchUploadImage(png192), fetchUploadImage(png512)])
    settingForm.logo192 = url192 || settingForm.favicon
    settingForm.logo512 = url512 || settingForm.favicon
  } catch {
    // 少数图片（比如没有固有尺寸的 svg）画不进 canvas，退回原图，避免图标缺失
    settingForm.logo192 = settingForm.favicon
    settingForm.logo512 = settingForm.favicon
  }
}

const userRules: FormRules = {
  name: [{ required: true, message: '请输入用户名', trigger: 'blur' }],
  password: [{ required: true, message: '请输入密码', trigger: 'blur' }],
}

const settingRules: FormRules = {
  title: [{ required: true, message: '请输入网站 title', trigger: 'blur' }],
  jumpTargetBlank: [{ required: true, message: '这是必填项', trigger: 'change' }],
}

const syncForms = () => {
  const store = adminStore.store
  userForm.name = store.user?.name ?? auth.user?.name ?? ''
  Object.assign(settingForm, defaultSettingForm(), store.setting ?? {})
  const siteConfig = store.siteConfig
  // 老数据可能没有 cardsPerRow 字段，回落到默认值
  const cardsPerRow = Number(siteConfig?.cardsPerRow)
  Object.assign(siteConfigForm, {
    noImageMode: siteConfig?.noImageMode ?? false,
    compactMode: siteConfig?.compactMode ?? false,
    cardsPerRow: cardsPerRow >= 1 ? cardsPerRow : DEFAULT_CARDS_PER_ROW,
  })
}

watch(() => adminStore.store, syncForms, { deep: true })
watch(() => auth.user, syncForms)

const reload = async () => {
  try {
    await adminStore.load(true)
    syncForms()
    await loadEngines()
  } catch (error) {
    showApiError(error, '加载数据失败')
  }
}

/** 退出登录并回到登录页：密码改了之后旧登录态不再代表用户的意思，统一要求重新登录 */
const logoutToLogin = async () => {
  try {
    // 让服务端清掉图片 / 附件鉴权用的 Cookie
    await logout()
  } catch {
    // 网络异常也照常清掉本地登录态
  }
  localStorage.removeItem('_token')
  localStorage.removeItem('_user')
  adminStore.reset()
  auth.reset()
  await router.replace('/login')
}

const handleUpdateUser = async () => {
  const valid = await userFormRef.value?.validate().catch(() => false)
  if (!valid) {
    return
  }
  requestLoading.value = true
  try {
    await fetchUpdateUser({
      id: adminStore.store.user?.id ?? auth.user?.id,
      name: userForm.name,
      password: userForm.password,
    })
    userForm.password = ''
    ElMessage.success('密码已修改，请用新密码重新登录')
    // 密码提交立即生效：直接退出当前登录态，回到登录页
    await logoutToLogin()
  } catch (error) {
    showApiWarning(error, '修改失败')
  } finally {
    requestLoading.value = false
  }
}

const handleUpdateSetting = async () => {
  const valid = await settingFormRef.value?.validate().catch(() => false)
  if (!valid) {
    return
  }
  requestLoading.value = true
  try {
    await fetchUpdateSetting({ ...settingForm })
    // 配色由当前用户的设置下发，保存后立即应用
    setColorTheme(settingForm.colorTheme)
    ElMessage.success('修改成功!')
  } catch (error) {
    showApiWarning(error, '修改失败')
  } finally {
    requestLoading.value = false
    await reload()
  }
}

const handleUpdateSiteConfig = async () => {
  requestLoading.value = true
  try {
    await fetchUpdateSiteConfig({ ...siteConfigForm })
    ElMessage.success('修改成功!')
  } catch (error) {
    showApiWarning(error, '修改失败')
  } finally {
    requestLoading.value = false
    await reload()
  }
}

onMounted(async () => {
  await auth.load()
  await reload()
})
</script>

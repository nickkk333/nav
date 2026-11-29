<template>
  <div class="image-uploader" :class="`image-uploader--${variant}`">
    <!-- 卡片式：方形图片框（点击/拖拽上传）+ 多尺寸预览，用于 logo、图标这类素材 -->
    <template v-if="variant === 'card'">
      <div class="image-uploader-card">
        <div class="image-uploader-card-main">
          <el-upload
            class="image-uploader-drop"
            drag
            :show-file-list="false"
            :accept="accept"
            :disabled="uploading"
            :http-request="handleUpload"
          >
            <div class="image-uploader-drop-inner">
              <img v-if="urlValue" :src="displaySrc" class="image-uploader-drop-img" alt="" />
              <div v-else class="image-uploader-drop-empty">
                <el-icon><Plus /></el-icon>
                <span>选择图片</span>
              </div>
              <div
                v-if="urlValue || uploading"
                class="image-uploader-drop-mask"
                :class="{ 'is-show': uploading }"
              >
                {{ uploading ? '上传中…' : '点击或拖拽替换' }}
              </div>
            </div>
          </el-upload>
        </div>
        <div class="image-uploader-card-side">
          <div class="image-uploader-previews">
            <span class="image-uploader-previews-title">预览</span>
            <div class="image-uploader-previews-list">
              <div v-for="item in previews" :key="item.label" class="image-uploader-preview-item">
                <div
                  class="image-uploader-preview-box"
                  :style="{ width: `${item.size}px`, height: `${item.size}px` }"
                >
                  <img v-if="item.url" :src="toSrc(item.url)" alt="" />
                </div>
                <span class="image-uploader-preview-label">{{ item.label }}</span>
              </div>
            </div>
          </div>
          <div class="image-uploader-row">
            <el-input v-model="urlValue" :placeholder="placeholder" clearable />
            <el-button v-if="urlValue" @click="urlValue = ''">清除</el-button>
          </div>
        </div>
      </div>
      <p v-if="hint" class="image-uploader-hint">{{ hint }}</p>
    </template>

    <!-- 封面式：上传按钮 + 缩略图卡片（可预览 / 删除），用于首页背景图这类大图 -->
    <template v-else-if="variant === 'cover'">
      <el-upload
        class="image-uploader-cover-upload"
        :show-file-list="false"
        :accept="accept"
        :disabled="uploading"
        :http-request="handleUpload"
      >
        <el-button type="primary" :loading="uploading">
          <el-icon><Upload /></el-icon>
          <span>上传图片</span>
        </el-button>
      </el-upload>
      <div v-if="urlValue" class="image-uploader-cover-card">
        <div class="image-uploader-cover-thumb" @click="viewerVisible = true">
          <img :src="displaySrc" alt="" />
        </div>
        <div class="image-uploader-cover-footer">
          <span class="image-uploader-cover-name" :title="urlValue">{{ fileName }}</span>
          <div class="image-uploader-cover-actions">
            <el-button link :icon="View" title="预览" @click="viewerVisible = true" />
            <el-button link :icon="Delete" title="删除" @click="urlValue = ''" />
          </div>
        </div>
      </div>
      <div v-else class="image-uploader-cover-empty">暂未设置图片</div>
      <div class="image-uploader-row">
        <el-input v-model="urlValue" :placeholder="placeholder" clearable />
      </div>
      <p v-if="hint" class="image-uploader-hint">{{ hint }}</p>
      <el-image-viewer
        v-if="viewerVisible"
        :url-list="[displaySrc]"
        teleported
        hide-on-click-modal
        @close="viewerVisible = false"
      />
    </template>

    <!-- 列表式：上传按钮 + 文件行（缩略图 / 文件名 / 删除），用于默认图标这类小图 -->
    <template v-else-if="variant === 'list'">
      <el-upload
        class="image-uploader-cover-upload"
        :show-file-list="false"
        :accept="accept"
        :disabled="uploading"
        :http-request="handleUpload"
      >
        <el-button type="primary" :loading="uploading">
          <el-icon><Upload /></el-icon>
          <span>上传图片</span>
        </el-button>
      </el-upload>
      <div v-if="urlValue" class="image-uploader-file" :class="{ 'is-error': imageError }">
        <div class="image-uploader-file-thumb">
          <img v-if="!imageError" :src="displaySrc" alt="" @load="imageError = false" @error="imageError = true" />
          <template v-else>
            <el-icon class="image-uploader-file-fail"><PictureRounded /></el-icon>
            <el-icon class="image-uploader-file-fail-badge"><CircleCloseFilled /></el-icon>
          </template>
        </div>
        <span class="image-uploader-file-name" :title="urlValue">{{ fileName }}</span>
        <el-button
          link
          class="image-uploader-file-delete"
          :icon="Delete"
          title="删除"
          @click="urlValue = ''"
        />
      </div>
      <div v-else class="image-uploader-file is-empty">暂未设置图片</div>
      <div class="image-uploader-row">
        <el-input v-model="urlValue" :placeholder="placeholder" clearable />
      </div>
      <p v-if="hint" class="image-uploader-hint">{{ hint }}</p>
    </template>

    <!-- 默认：地址输入框 + 上传/清除按钮 + 可选预览 -->
    <template v-else>
      <div class="image-uploader-row">
        <el-input v-model="urlValue" :placeholder="placeholder" clearable />
        <el-upload
          :show-file-list="false"
          :accept="accept"
          :disabled="uploading"
          :http-request="handleUpload"
        >
          <el-button :loading="uploading">上传图片</el-button>
        </el-upload>
        <el-button v-if="urlValue" @click="urlValue = ''">清除</el-button>
      </div>
      <div v-if="preview && urlValue" class="image-uploader-preview">
        <img :src="displaySrc" alt="预览" />
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import type { UploadRequestOptions } from 'element-plus'
import { CircleCloseFilled, Delete, PictureRounded, Plus, Upload, View } from '@element-plus/icons-vue'
import { fetchUploadImage, resolveError } from '../api'

/** 单张图片的大小上限，与后端 service.MaxUploadSize 保持一致 */
const MAX_UPLOAD_SIZE = 5 * 1024 * 1024

const props = withDefaults(
  defineProps<{
    /** 图片地址，支持直接填写外链或使用上传得到的地址 */
    modelValue: string
    placeholder?: string
    /** 文件选择框的 accept，默认放行常用图片格式 */
    accept?: string
    /** 是否展示预览图（背景图这类大图建议开启） */
    preview?: boolean
    /** row：输入框 + 按钮；card：方形图片框 + 多尺寸预览；cover：上传按钮 + 缩略图卡片；list：上传按钮 + 文件行 */
    variant?: 'row' | 'card' | 'cover' | 'list'
    /** card 模式下右侧的预览项（每项可指向不同的图片，比如自动生成的 192 / 512 图标） */
    previews?: { label: string; url: string; size: number }[]
    /** card 模式下图片框下方的说明文字 */
    hint?: string
  }>(),
  {
    placeholder: '请输入图片地址',
    accept: 'image/png,image/jpeg,image/webp,image/gif,image/svg+xml,image/x-icon',
    preview: false,
    variant: 'row',
    previews: () => [],
    hint: '',
  }
)

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  /** 上传成功（已回填地址）后抛出原文件，便于调用方做二次处理，比如生成多尺寸图标 */
  (e: 'uploaded', file: File): void
}>()

const uploading = ref(false)

const urlValue = computed({
  get: () => props.modelValue,
  set: (value: string) => emit('update:modelValue', value),
})

/** 设置里默认存的是相对文件名（favicon.ico 这种），在 /admin 下会解析成子路径，显示时补上根路径 */
const toSrc = (url: string) => (url && !/^(https?:|data:|\/)/i.test(url) ? `/${url}` : url)
const displaySrc = computed(() => toSrc(urlValue.value))

/** cover 模式的大图预览 */
const viewerVisible = ref(false)

/** 卡片上显示的文件名，取地址的最后一段（忽略查询串） */
const fileName = computed(() => {
  const path = urlValue.value.split('?')[0]
  return path.split('/').pop() || '图片'
})

/** 列表模式下图片加载失败（地址失效 / 不是图片）时切到错误态 */
const imageError = ref(false)
watch(
  () => props.modelValue,
  () => {
    imageError.value = false
  }
)

/** 覆盖 el-upload 的默认上传行为，走后端接口并回填地址 */
const handleUpload = async (options: UploadRequestOptions) => {
  const file = options.file
  if (file.size > MAX_UPLOAD_SIZE) {
    ElMessage.warning(`图片大小不能超过 ${MAX_UPLOAD_SIZE / 1024 / 1024} MB`)
    return
  }
  uploading.value = true
  try {
    const url = await fetchUploadImage(file)
    if (!url) {
      throw new Error('上传失败，请稍后重试')
    }
    urlValue.value = url
    emit('uploaded', file)
    ElMessage.success('上传成功，请点击提交保存')
  } catch (error) {
    ElMessage.warning(resolveError(error, '上传失败'))
  } finally {
    uploading.value = false
  }
}
</script>

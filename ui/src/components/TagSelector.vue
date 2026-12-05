<template>
  <div class="tag-selector">
    <div class="tag-selector-wrapper">
      <span
        v-for="tag in tags"
        :key="`tag-${tag.id}`"
        class="select-tag"
        :class="{ 'select-tag-active': currTag === tag.id }"
        @click="emit('change', tag.id)"
      >
        {{ displayCatelog(tag.name) }}
      </span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { displayCatelog } from '../utils/check'

defineProps<{
  /** 分类标签：id 为 0 的是「默认」栏 */
  tags: { id: number; name: string }[]
  /** 当前选中的分类 id（0 表示默认栏） */
  currTag: number
}>()

const emit = defineEmits<{ (e: 'change', tagId: number): void }>()
</script>

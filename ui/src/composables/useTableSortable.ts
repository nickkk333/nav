import { nextTick, onBeforeUnmount, onMounted, watch } from 'vue'
import type { Ref } from 'vue'
import Sortable from 'sortablejs'

interface UseTableSortableOptions {
  /** el-table 组件实例 */
  tableRef: Ref<any>
  /** 表格数据，用于数据变化后重新绑定拖拽 */
  rows: Ref<unknown[]>
  /** 拖拽结束回调 */
  onEnd: (oldIndex: number, newIndex: number) => void
  /** 拖拽手柄选择器 */
  handle?: string
  /** 可拖拽的行选择器（不传时所有行都可拖拽），用于锁定不允许排序的行 */
  draggable?: string
  /**
   * 拖动过程中判断某个位置是否允许插入：返回 false 时该位置不接收被拖动的行
   * （用于“只能在同一分类内排序”这类限制），参数是被拖动的行元素与当前指向的行元素
   */
  canMove?: (dragged: HTMLElement, related: HTMLElement) => boolean
  /** 按下多久后才开始拖拽（毫秒），默认 2 秒，避免一按下去就触发排序 */
  delay?: number
}

/**
 * 让 element-plus 的 el-table 支持行拖拽排序（基于 sortablejs）
 */
export const useTableSortable = (options: UseTableSortableOptions) => {
  const { tableRef, rows, onEnd, handle = '.drag-handle', draggable, canMove, delay = 2000 } = options
  let instance: Sortable | null = null

  const destroy = () => {
    instance?.destroy()
    instance = null
  }

  const mount = () => {
    const root: HTMLElement | undefined = tableRef.value?.$el ?? tableRef.value
    const tbody = root?.querySelector('.el-table__body-wrapper tbody') as HTMLElement | null
    if (!tbody) {
      return
    }
    destroy()
    instance = Sortable.create(tbody, {
      handle,
      draggable,
      animation: 150,
      // 触屏需长按 delay 毫秒后才进入拖拽状态，避免一按下就排序；
      // 鼠标仍按下即可拖动（鼠标长按过程中只要抖一下就会取消，体验很差）
      delay,
      delayOnTouchOnly: true,
      ghostClass: 'sortable-ghost',
      // 位置校验：不允许插入的位置直接拒绝（ghost 会停在原处，不会改动 DOM）。
      // 拖拽过程中行元素已经在 DOM 里移动过，下标不再对应数据顺序，所以按元素本身判断
      onMove: (evt) => {
        if (!canMove) {
          return true
        }
        const dragged = evt.dragged as HTMLElement
        const related = evt.related as HTMLElement
        if (!dragged || !related || related === tbody || !tbody.contains(related)) {
          return true
        }
        return canMove(dragged, related)
      },
      onEnd: (evt) => {
        const { oldIndex, newIndex } = evt
        if (oldIndex === undefined || newIndex === undefined || oldIndex === newIndex) {
          return
        }
        onEnd(oldIndex, newIndex)
      },
    })
  }

  onMounted(() => {
    nextTick(mount)
  })

  watch(rows, () => nextTick(mount), { flush: 'post' })

  onBeforeUnmount(destroy)

  return { mount, destroy }
}
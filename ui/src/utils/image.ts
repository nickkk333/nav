/** 读取图片，统一走对象地址 + crossOrigin，避免绘制到 canvas 时污染（污染后无法导出） */
const loadImage = (src: string) =>
  new Promise<HTMLImageElement>((resolve, reject) => {
    const img = new Image()
    img.crossOrigin = 'anonymous'
    img.onload = () => resolve(img)
    img.onerror = () => reject(new Error('图片加载失败'))
    img.src = src
  })

/**
 * 把图片等比缩放后居中绘制到 size×size 的透明画布上，导出 PNG 文件。
 * 用于从一张 logo 生成 PWA 需要的 192 / 512 方形图标。
 */
export const createSquarePng = async (file: File, size: number): Promise<File> => {
  const objectUrl = URL.createObjectURL(file)
  try {
    const img = await loadImage(objectUrl)
    const width = img.naturalWidth
    const height = img.naturalHeight
    if (!width || !height) {
      throw new Error('图片没有有效的宽高')
    }
    const canvas = document.createElement('canvas')
    canvas.width = size
    canvas.height = size
    const ctx = canvas.getContext('2d')
    if (!ctx) {
      throw new Error('当前浏览器不支持 canvas')
    }
    const scale = Math.min(size / width, size / height)
    const drawWidth = Math.max(1, Math.round(width * scale))
    const drawHeight = Math.max(1, Math.round(height * scale))
    ctx.drawImage(img, (size - drawWidth) / 2, (size - drawHeight) / 2, drawWidth, drawHeight)
    const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/png'))
    if (!blob) {
      throw new Error('生成 PNG 失败')
    }
    return new File([blob], `logo${size}.png`, { type: 'image/png' })
  } finally {
    URL.revokeObjectURL(objectUrl)
  }
}

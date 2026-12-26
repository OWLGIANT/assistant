import { test, expect } from '@playwright/test'

test.describe('本地验收 - 卡片布局检查', () => {
  test.use({ baseURL: 'http://localhost:5173' })

  test('验证卡片高度对齐（模拟数据）', async ({ page }) => {
    // 直接访问页面（会显示加载状态或错误，但布局应该存在）
    await page.goto('/usage')
    await page.waitForTimeout(2000)

    // 查找统计卡片
    const cards = page.locator('.usage-stat-card, .ant-card')
    const count = await cards.count()

    console.log(`找到 ${count} 个卡片`)

    if (count >= 4) {
      // 获取所有卡片的高度
      const heights: number[] = []
      for (let i = 0; i < 4; i++) {
        const box = await cards.nth(i).boundingBox()
        if (box) {
          heights.push(box.height)
          console.log(`卡片 ${i + 1} 高度: ${box.height}px`)
        }
      }

      // 检查高度差异
      if (heights.length === 4) {
        const minHeight = Math.min(...heights)
        const maxHeight = Math.max(...heights)
        const heightDiff = maxHeight - minHeight

        console.log(`\n高度统计:`)
        console.log(`最小: ${minHeight}px`)
        console.log(`最大: ${maxHeight}px`)
        console.log(`差值: ${heightDiff}px`)

        if (heightDiff <= 1) {
          console.log('\n✅ 卡片高度一致！')
        } else {
          console.log(`\n⚠️  卡片高度差值 ${heightDiff}px（应该 ≤1px）`)
        }

        expect(heightDiff).toBeLessThanOrEqual(1)
      }
    }

    // 截图
    await page.screenshot({
      path: 'tests/screenshots/local-cards-check.png',
      fullPage: true
    })
    console.log('\n截图已保存: tests/screenshots/local-cards-check.png')
  })
})

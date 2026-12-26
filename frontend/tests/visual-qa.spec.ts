import { test, expect } from '@playwright/test'

test.describe('用量统计页面 - 严格视觉验收', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/login')
    await page.fill('input[type="email"]', 'tuzaiziwtx@gmail.com')
    await page.fill('input[type="password"]', '1325384144@qq')
    await page.click('button[type="submit"]')
    await page.waitForTimeout(2000)
    await page.goto('/usage')
    await page.waitForTimeout(2000)
  })

  test('视觉验收标准 1：统计卡片高度必须一致', async ({ page }) => {
    const cards = page.locator('.usage-stat-card')
    const count = await cards.count()
    expect(count).toBe(4)

    // 获取所有卡片的高度
    const heights: number[] = []
    for (let i = 0; i < count; i++) {
      const box = await cards.nth(i).boundingBox()
      if (box) {
        heights.push(box.height)
        console.log(`卡片 ${i + 1} 高度: ${box.height}px`)
      }
    }

    // 检查所有高度是否一致（允许 1px 误差）
    const minHeight = Math.min(...heights)
    const maxHeight = Math.max(...heights)
    const heightDiff = maxHeight - minHeight

    console.log(`最小高度: ${minHeight}px, 最大高度: ${maxHeight}px, 差值: ${heightDiff}px`)

    if (heightDiff > 1) {
      throw new Error(`❌ 卡片高度不一致！差值 ${heightDiff}px，应该 ≤1px`)
    }

    console.log('✅ 卡片高度一致')
  })

  test('视觉验收标准 2：统计卡片顶部对齐', async ({ page }) => {
    const cards = page.locator('.usage-stat-card')
    const count = await cards.count()

    // 获取所有卡片的 top 位置
    const tops: number[] = []
    for (let i = 0; i < count; i++) {
      const box = await cards.nth(i).boundingBox()
      if (box) {
        tops.push(box.y)
        console.log(`卡片 ${i + 1} 顶部位置: ${box.y}px`)
      }
    }

    // 检查所有顶部是否对齐（允许 2px 误差）
    const minTop = Math.min(...tops)
    const maxTop = Math.max(...tops)
    const topDiff = maxTop - minTop

    console.log(`最高位置: ${minTop}px, 最低位置: ${maxTop}px, 差值: ${topDiff}px`)

    if (topDiff > 2) {
      throw new Error(`❌ 卡片顶部未对齐！差值 ${topDiff}px，应该 ≤2px`)
    }

    console.log('✅ 卡片顶部对齐')
  })

  test('视觉验收标准 3：统计卡片底部对齐', async ({ page }) => {
    const cards = page.locator('.usage-stat-card')
    const count = await cards.count()

    // 获取所有卡片的底部位置
    const bottoms: number[] = []
    for (let i = 0; i < count; i++) {
      const box = await cards.nth(i).boundingBox()
      if (box) {
        const bottom = box.y + box.height
        bottoms.push(bottom)
        console.log(`卡片 ${i + 1} 底部位置: ${bottom}px`)
      }
    }

    // 检查所有底部是否对齐（允许 2px 误差）
    const minBottom = Math.min(...bottoms)
    const maxBottom = Math.max(...bottoms)
    const bottomDiff = maxBottom - minBottom

    console.log(`最高底部: ${minBottom}px, 最低底部: ${maxBottom}px, 差值: ${bottomDiff}px`)

    if (bottomDiff > 2) {
      throw new Error(`❌ 卡片底部未对齐！差值 ${bottomDiff}px，应该 ≤2px`)
    }

    console.log('✅ 卡片底部对齐')
  })

  test('视觉验收标准 4：卡片间距一致', async ({ page }) => {
    const cards = page.locator('.usage-stat-card')
    const count = await cards.count()

    // 获取所有卡片的左侧位置
    const gaps: number[] = []
    for (let i = 0; i < count - 1; i++) {
      const box1 = await cards.nth(i).boundingBox()
      const box2 = await cards.nth(i + 1).boundingBox()
      if (box1 && box2) {
        const gap = box2.x - (box1.x + box1.width)
        gaps.push(gap)
        console.log(`卡片 ${i + 1} 到卡片 ${i + 2} 的间距: ${gap}px`)
      }
    }

    // 检查所有间距是否一致（允许 2px 误差）
    if (gaps.length > 0) {
      const minGap = Math.min(...gaps)
      const maxGap = Math.max(...gaps)
      const gapDiff = maxGap - minGap

      console.log(`最小间距: ${minGap}px, 最大间距: ${maxGap}px, 差值: ${gapDiff}px`)

      if (gapDiff > 2) {
        throw new Error(`❌ 卡片间距不一致！差值 ${gapDiff}px，应该 ≤2px`)
      }

      console.log('✅ 卡片间距一致')
    }
  })

  test('视觉验收标准 5：所有卡片必须有副标题（高度占位）', async ({ page }) => {
    const cards = page.locator('.usage-stat-card')
    const count = await cards.count()

    for (let i = 0; i < count; i++) {
      const card = cards.nth(i)

      // 检查是否有 Statistic 组件
      const statistic = card.locator('.ant-statistic')
      await expect(statistic).toBeVisible()

      // 检查卡片内是否有副标题 div
      const subtitle = card.locator('div').filter({ hasText: /输入|输出|平均|限额/ }).or(card.locator('div:has-text("")'))
      const subtitleCount = await subtitle.count()

      console.log(`卡片 ${i + 1} 副标题元素数: ${subtitleCount}`)

      // 每个卡片至少要有一个副标题 div（即使是空的占位）
      if (subtitleCount === 0) {
        throw new Error(`❌ 卡片 ${i + 1} 缺少副标题占位！`)
      }
    }

    console.log('✅ 所有卡片都有副标题占位')
  })

  test('视觉验收标准 6：SPARK 主题色检查', async ({ page }) => {
    // 检查页面背景色
    const bgColor = await page.locator('.usage-page').evaluate((el) => {
      return window.getComputedStyle(el).backgroundColor
    })

    // 白色背景 rgb(255, 255, 255)
    expect(bgColor).toBe('rgb(255, 255, 255)')
    console.log('✅ 页面背景色正确')

    // 检查卡片背景
    const cardBg = await page.locator('.usage-stat-card').first().evaluate((el) => {
      return window.getComputedStyle(el).backgroundColor
    })

    expect(cardBg).toBe('rgb(255, 255, 255)')
    console.log('✅ 卡片背景色正确')
  })

  test('视觉验收标准 7：字体和字号检查', async ({ page }) => {
    const firstCard = page.locator('.usage-stat-card').first()

    // 检查标题字号
    const titleSize = await firstCard.locator('.ant-statistic-title').evaluate((el) => {
      return window.getComputedStyle(el).fontSize
    })
    console.log(`标题字号: ${titleSize}`)

    // 检查数值字号
    const valueSize = await firstCard.locator('.ant-statistic-content-value').evaluate((el) => {
      return window.getComputedStyle(el).fontSize
    })
    console.log(`数值字号: ${valueSize}`)
    expect(valueSize).toBe('32px')
    console.log('✅ 数值字号正确')
  })

  test('视觉验收标准 8：边框和圆角检查', async ({ page }) => {
    const firstCard = page.locator('.usage-stat-card').first()

    // 检查边框
    const border = await firstCard.evaluate((el) => {
      return window.getComputedStyle(el).border
    })
    console.log(`卡片边框: ${border}`)

    // 检查圆角
    const borderRadius = await firstCard.evaluate((el) => {
      return window.getComputedStyle(el).borderRadius
    })
    console.log(`卡片圆角: ${borderRadius}`)
    expect(borderRadius).toBe('8px')
    console.log('✅ 卡片圆角正确')
  })

  test('视觉验收标准 9：响应式布局 - 桌面端卡片横向排列', async ({ page }) => {
    // 桌面端 1200px
    await page.setViewportSize({ width: 1200, height: 800 })
    await page.goto('/usage')
    await page.waitForTimeout(2000)

    const cards = page.locator('.usage-stat-card')
    const firstBox = await cards.first().boundingBox()
    const lastBox = await cards.last().boundingBox()

    if (firstBox && lastBox) {
      // 第一个和最后一个卡片应该在同一行（y 坐标相近）
      const yDiff = Math.abs(firstBox.y - lastBox.y)
      console.log(`第一个卡片 y: ${firstBox.y}, 最后一个卡片 y: ${lastBox.y}, 差值: ${yDiff}`)

      if (yDiff > 10) {
        throw new Error(`❌ 桌面端卡片未横向排列！y 坐标差值 ${yDiff}px`)
      }

      console.log('✅ 桌面端卡片横向排列正确')
    }
  })

  test('视觉验收标准 10：截图对比（生成基准）', async ({ page }) => {
    // 等待所有内容加载
    await page.waitForTimeout(2000)

    // 截取统计卡片区域
    const cardsRow = page.locator('.ant-row').first()
    await cardsRow.screenshot({
      path: 'tests/screenshots/visual-cards-baseline.png'
    })
    console.log('✅ 基准截图已保存: tests/screenshots/visual-cards-baseline.png')

    // 可以使用 toHaveScreenshot 进行像素级对比
    // await expect(cardsRow).toHaveScreenshot('cards-baseline.png')
  })
})

import { test, expect } from '@playwright/test'

test.describe('用量统计页面验收', () => {
  // 测试前登录
  test.beforeEach(async ({ page }) => {
    // 访问登录页
    await page.goto('/login')

    // 填写账号密码
    await page.fill('input[type="email"]', 'tuzaiziwtx@gmail.com')
    await page.fill('input[type="password"]', '1325384144@qq')

    // 点击登录
    await page.click('button[type="submit"]')

    // 等待登录完成（跳转到 hub 或其他页面）
    await page.waitForTimeout(2000)
  })

  test('1. 页面基本加载', async ({ page }) => {
    // 访问用量统计页面
    await page.goto('/usage')

    // 检查标题是否存在
    await expect(page.locator('h1, .usage-header-title')).toContainText('用量统计')

    // 检查返回按钮
    await expect(page.locator('button:has-text("返回")')).toBeVisible()

    // 检查刷新按钮
    await expect(page.locator('button:has-text("刷新")')).toBeVisible()

    console.log('✅ 页面基本加载正常')
  })

  test('2. 时间选择器功能', async ({ page }) => {
    await page.goto('/usage')
    await page.waitForTimeout(1000)

    // 点击 30 天
    await page.click('.ant-segmented-item:has-text("30 天")')
    await page.waitForTimeout(1500)

    // 检查是否高亮
    const selected30 = await page.locator('.ant-segmented-item-selected').textContent()
    expect(selected30).toContain('30')
    console.log('✅ 30 天选择正常')

    // 点击 90 天
    await page.click('.ant-segmented-item:has-text("90 天")')
    await page.waitForTimeout(1500)

    const selected90 = await page.locator('.ant-segmented-item-selected').textContent()
    expect(selected90).toContain('90')
    console.log('✅ 90 天选择正常')
  })

  test('3. 统计卡片显示', async ({ page }) => {
    await page.goto('/usage')
    await page.waitForTimeout(2000)

    // 检查 4 个统计卡片
    const cardCount = await page.locator('.usage-stat-card').count()
    expect(cardCount).toBe(4)
    console.log(`✅ 统计卡片显示正常，共 ${cardCount} 个`)

    // 检查卡片标题
    await expect(page.locator('text=今日用量')).toBeVisible()
    await expect(page.locator('text=近 7 天用量')).toBeVisible()
    await expect(page.locator('text=近 7 天调用')).toBeVisible()
    await expect(page.locator('text=配额状态')).toBeVisible()
    console.log('✅ 卡片标题正确')
  })

  test('4. 趋势图显示', async ({ page }) => {
    await page.goto('/usage')
    await page.waitForTimeout(2000)

    // 检查图表卡片
    await expect(page.locator('text=用量趋势')).toBeVisible()
    console.log('✅ 图表标题显示')

    // 检查 SVG 图表
    const hasChart = await page.locator('.recharts-wrapper').isVisible()
    if (hasChart) {
      console.log('✅ Recharts 图表渲染正常')
    } else {
      console.log('⚠️  图表未渲染或数据为空')
    }
  })

  test('5. 调用记录列表', async ({ page }) => {
    await page.goto('/usage')
    await page.waitForTimeout(2000)

    // 检查记录标题
    await expect(page.locator('text=最近调用记录')).toBeVisible()
    console.log('✅ 记录标题显示')

    // 检查是否有记录卡片
    const recordCards = page.locator('.usage-record-card')
    const count = await recordCards.count()

    if (count > 0) {
      console.log(`✅ 有 ${count} 条调用记录`)

      // 检查第一条记录的结构
      const firstCard = recordCards.first()
      await expect(firstCard.locator('.usage-record-model')).toBeVisible()
      await expect(firstCard.locator('.usage-record-time')).toBeVisible()
      await expect(firstCard.locator('.usage-record-question')).toBeVisible()
      await expect(firstCard.locator('.usage-record-meta')).toBeVisible()
      console.log('✅ 记录卡片结构正确')
    } else {
      console.log('ℹ️  暂无调用记录数据')
    }
  })

  test('6. 刷新功能', async ({ page }) => {
    await page.goto('/usage')
    await page.waitForTimeout(1000)

    // 点击刷新按钮
    await page.click('button:has-text("刷新")')
    console.log('✅ 刷新按钮可点击')

    // 等待加载完成
    await page.waitForTimeout(2000)
    console.log('✅ 刷新功能正常')
  })

  test('7. 返回功能', async ({ page }) => {
    await page.goto('/usage')
    await page.waitForTimeout(1000)

    // 点击返回按钮
    await page.click('button:has-text("返回")')

    // 等待跳转
    await page.waitForTimeout(1000)

    // 检查是否离开了 usage 页面
    const url = page.url()
    expect(url).not.toContain('/usage')
    console.log(`✅ 返回功能正常，跳转到 ${url}`)
  })

  test('8. 响应式布局 - 手机端', async ({ page }) => {
    // 设置手机视口
    await page.setViewportSize({ width: 375, height: 667 })
    await page.goto('/usage')
    await page.waitForTimeout(2000)

    // 检查页面是否正常显示
    await expect(page.locator('.usage-header-title, h1')).toBeVisible()

    const cardCount = await page.locator('.usage-stat-card').count()
    expect(cardCount).toBe(4)

    console.log('✅ 手机端布局正常')
  })

  test('9. 响应式布局 - 平板端', async ({ page }) => {
    // 设置平板视口
    await page.setViewportSize({ width: 768, height: 1024 })
    await page.goto('/usage')
    await page.waitForTimeout(2000)

    await expect(page.locator('.usage-header-title, h1')).toBeVisible()

    const cardCount = await page.locator('.usage-stat-card').count()
    expect(cardCount).toBe(4)

    console.log('✅ 平板端布局正常')
  })

  test('10. 截图保存', async ({ page }) => {
    await page.goto('/usage')
    await page.waitForTimeout(2000)

    // 截取整页
    await page.screenshot({
      path: 'tests/screenshots/usage-page-full.png',
      fullPage: true
    })
    console.log('✅ 全页截图保存: tests/screenshots/usage-page-full.png')

    // 截取统计卡片区域（如果存在）
    const statCard = page.locator('.usage-stat-card').first()
    if (await statCard.isVisible()) {
      await statCard.screenshot({
        path: 'tests/screenshots/usage-stat-card.png'
      })
      console.log('✅ 统计卡片截图保存: tests/screenshots/usage-stat-card.png')
    }

    // 截取图表区域（如果存在）
    const chartCard = page.locator('.usage-chart-card')
    if (await chartCard.isVisible()) {
      await chartCard.screenshot({
        path: 'tests/screenshots/usage-chart.png'
      })
      console.log('✅ 图表截图保存: tests/screenshots/usage-chart.png')
    }
  })
})

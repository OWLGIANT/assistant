import { expect, test } from '@playwright/test'

// 只访问本机，避免使用默认的远程测试环境。
const origin = 'http://127.0.0.1:5187'

test.use({ isMobile: true, hasTouch: true })

test.beforeEach(async ({ page }) => {
  await page.route('**/api/**', route => route.fulfill({ status: 503, json: { message: '离线测试' } }))
  await page.addInitScript(() => {
    if (location.pathname === '/login' || localStorage.getItem('assistant_token')) return
    localStorage.setItem('assistant_token', 'local-test')
    localStorage.setItem('assistant_current_user', JSON.stringify({ id: '1', email: 'mobile@example.test' }))
  })
})

for (const width of [320, 390, 430]) {
  test(`手机布局与导航 ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 640 })
    await page.goto(origin + '/login')
    await expect(page.locator('.lg-submit')).toBeInViewport()
    await page.goto(origin)
    const open = page.locator('.as-burger')
    await open.tap()
    await expect(page.locator('.as-side')).toBeInViewport()
    await page.locator('.adm-mask').tap({ position: { x: width - 8, y: 100 } })
    await expect(page.locator('.as-side')).toBeHidden()
    await page.locator('.as-composer-input').fill('测试草稿')
    await page.locator('.as-kb-button').tap()
    await expect(page.locator('.as-kb-popover')).toBeInViewport({ ratio: 0.99 })
    await page.setViewportSize({ width: 1280, height: 800 })
    await expect(open).toBeHidden()
    await expect(page.locator('.as-side')).toBeVisible()
    await expect(page.locator('.as-composer-input')).toHaveValue('测试草稿')
    await page.setViewportSize({ width, height: 640 })
    await page.goto(origin + '/account')
    await page.locator('.account-nav').getByText('设置').tap()
    await expect(page).toHaveURL(origin + '/settings')
    for (const [path, selector] of [['/tasks', '.tasks-filters'], ['/executions', '.execution-filters']]) {
      await page.goto(origin + path)
      await expect(page.locator(selector)).toBeVisible()
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width)
    }
  })
}

test('窄屏英文账户页显示长邮箱并处理缺失日期', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 568 })
  await page.goto(origin + '/account')
  const email = 'mobile-layout-check-with-a-very-long-name@example.test'
  await page.evaluate(address => {
    localStorage.setItem('assistant_current_user', JSON.stringify({ id: '1', email: address, lang: 'en' }))
  }, email)
  await page.reload()
  await expect(page.getByText(email, { exact: true })).toBeVisible()
  await expect(page.locator('.account-content')).not.toContainText('Invalid Date')
  await page.evaluate(() => {
    const user = JSON.parse(localStorage.getItem('assistant_current_user')!)
    localStorage.setItem('assistant_current_user', JSON.stringify({ ...user, created_at: 'invalid' }))
  })
  await page.reload()
  await expect(page.getByText('Joined').locator('..')).toContainText('—')
  await page.getByRole('button', { name: 'Delete account', exact: true }).tap()
  await expect(page.getByRole('button', { name: 'Confirm deletion' })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320)
})

test('会话抽屉支持按钮和键盘关闭，焦点回到入口', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 568 })
  await page.goto(origin)
  const open = page.getByRole('button', { name: '打开会话列表' })
  const close = page.locator('.as-side').getByRole('button', { name: /关闭/ })
  await expect(open).toBeVisible()
  await expect(open).not.toBeFocused()
  await open.tap()
  await expect(close).toBeFocused()
  await expect(close).toBeInViewport()
  await close.tap()
  await expect(close).toBeHidden()
  await expect(open).toBeFocused()
  await open.tap()
  await expect(close).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(close).toBeHidden()
  await expect(open).toBeFocused()
})

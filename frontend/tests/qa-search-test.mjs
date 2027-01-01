import { chromium } from '@playwright/test'
import fs from 'fs'
const ORIGIN = 'http://43.131.226.176:8000'
const TOKEN = fs.readFileSync('/tmp/real_token.txt', 'utf8').trim()
const browser = await chromium.launch()
const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } })
const page = await ctx.newPage()
page.addInitScript(tok => {
  localStorage.setItem('assistant_token', tok)
  localStorage.setItem('assistant_current_user', JSON.stringify({ id: 'real', email: 'tuzaiziwtx@gmail.com' }))
}, TOKEN)
await page.goto(ORIGIN + '/knowledge', { waitUntil: 'networkidle', timeout: 30000 })
await page.waitForTimeout(1500)
await page.getByText('检索测试', { exact: true }).first().click()
await page.waitForTimeout(1000)
const input = page.locator('textarea').first()
await input.fill('签收后七天还能退货吗？运费谁承担？')
await page.getByRole('button', { name: /测试检索/ }).click()
await page.waitForTimeout(6000)
await page.screenshot({ path: '.screenshots/qa-kb/search-result.png', fullPage: true })
console.log('DONE')
await browser.close()

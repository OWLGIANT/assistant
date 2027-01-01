import { chromium } from '@playwright/test'
import fs from 'fs'

const ORIGIN = 'http://43.131.226.176:8000'
const TOKEN = fs.readFileSync('/tmp/real_token.txt', 'utf8').trim()
const OUT = '.screenshots/qa-kb'
fs.mkdirSync(OUT, { recursive: true })

const tabs = ['检索测试', '测评集', '入库与检索设置']

const browser = await chromium.launch()
const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } })
const page = await ctx.newPage()
page.addInitScript(tok => {
  localStorage.setItem('assistant_token', tok)
  localStorage.setItem('assistant_current_user', JSON.stringify({ id: 'real', email: 'tuzaiziwtx@gmail.com' }))
}, TOKEN)

await page.goto(ORIGIN + '/knowledge', { waitUntil: 'networkidle', timeout: 30000 })
await page.waitForTimeout(1500)

for (const tab of tabs) {
  try {
    await page.getByText(tab, { exact: true }).first().click()
    await page.waitForTimeout(2000)
    await page.screenshot({ path: `${OUT}/kb-${tab}.png`, fullPage: true })
    console.log(`OK ${tab}`)
  } catch (e) {
    console.log(`FAIL ${tab}: ${String(e).slice(0, 100)}`)
  }
}
// 文档管理 tab 也全页截一张（含滚动）
await page.getByText('文档管理', { exact: true }).first().click()
await page.waitForTimeout(1500)
await page.screenshot({ path: `${OUT}/kb-docs-full.png`, fullPage: true })
console.log('OK 文档管理 full')
await browser.close()

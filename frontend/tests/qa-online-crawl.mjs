import { chromium } from '@playwright/test'
import fs from 'fs'

const ORIGIN = 'http://43.131.226.176:8000'
const TOKEN = process.env.QA_TOKEN || fs.readFileSync('/tmp/qa_token.txt', 'utf8').trim()
const OUT = process.env.QA_OUT || '.screenshots/qa-online'
fs.mkdirSync(OUT, { recursive: true })

const routes = [
  ['/', 'chat-assistant'],
  ['/knowledge', 'knowledge'],
  ['/hub', 'hub'],
  ['/tasks', 'tasks'],
  ['/executions', 'executions'],
  ['/usage', 'usage'],
  ['/models', 'models'],
  ['/tools', 'tools'],
  ['/trace', 'trace'],
  ['/memory', 'memory'],
  ['/notifications', 'notifications'],
  ['/settings', 'settings'],
  ['/account', 'account'],
  ['/login', 'login'],
]

const report = []

const browser = await chromium.launch()
const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } })
const page = await ctx.newPage()

const consoleMsgs = []
page.on('console', m => {
  if (['error', 'warning'].includes(m.type())) consoleMsgs.push(`[${m.type()}] ${m.text().slice(0, 300)}`)
})
page.on('response', r => {
  if (r.url().includes('/api/') && r.status() >= 400) {
    consoleMsgs.push(`[api ${r.status()}] ${r.request().method()} ${r.url().replace(ORIGIN, '')}`)
  }
})

for (const [path, name] of routes) {
  consoleMsgs.length = 0
  try {
    await page.addInitScript(tok => {
      localStorage.setItem('assistant_token', tok)
      localStorage.setItem('assistant_current_user', JSON.stringify({ id: 'qa', email: 'qa-test@owlgiant.local' }))
    }, TOKEN)
    await page.goto(ORIGIN + path, { waitUntil: 'networkidle', timeout: 30000 })
    await page.waitForTimeout(1500)
    const url = page.url()
    const title = await page.title()
    // 页面是否明显空壳
    const bodyText = (await page.locator('body').innerText().catch(() => '')).slice(0, 200)
    await page.screenshot({ path: `${OUT}/${name}.png`, fullPage: false })
    report.push({ path, redirectedTo: url, title, console: [...consoleMsgs], bodyPreview: bodyText })
    console.log(`OK ${path} → ${url}  console:${consoleMsgs.length}`)
  } catch (e) {
    report.push({ path, error: String(e).slice(0, 300), console: [...consoleMsgs] })
    console.log(`FAIL ${path}: ${String(e).slice(0, 120)}`)
  }
}

// 登录页未注入 token 的原始状态
try {
  const ctx2 = await browser.newContext({ viewport: { width: 1440, height: 900 } })
  const p2 = await ctx2.newPage()
  consoleMsgs.length = 0
  p2.on('console', m => { if (['error', 'warning'].includes(m.type())) consoleMsgs.push(m.text().slice(0, 200)) })
  await p2.goto(ORIGIN + '/login', { waitUntil: 'networkidle', timeout: 30000 })
  await p2.waitForTimeout(1000)
  await p2.screenshot({ path: `${OUT}/login-anon.png` })
  console.log('OK /login (anon)')
} catch (e) { console.log('FAIL login-anon') }

// 手机视口关键页
const mctx = await browser.newContext({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true })
const mp = await mctx.newPage()
mp.addInitScript(tok => localStorage.setItem('assistant_token', tok), TOKEN)
for (const [path, name] of [['/', 'm-chat'], ['/knowledge', 'm-knowledge'], ['/usage', 'm-usage']]) {
  try {
    await mp.goto(ORIGIN + path, { waitUntil: 'networkidle', timeout: 30000 })
    await mp.waitForTimeout(1200)
    const overflow = await mp.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)
    await mp.screenshot({ path: `${OUT}/${name}.png` })
    console.log(`OK(mobile) ${path} 横向溢出=${overflow}`)
    report.push({ path: 'mobile:' + path, horizontalOverflow: overflow })
  } catch (e) { console.log(`FAIL(mobile) ${path}`) }
}

fs.writeFileSync(`${OUT}/report.json`, JSON.stringify(report, null, 2))
await browser.close()
console.log('DONE')

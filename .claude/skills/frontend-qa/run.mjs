import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs'
import { measureLayout } from './measure.mjs'

const base = new URL(process.env.QA_BASE_URL || 'http://127.0.0.1:5173')
if (!['localhost', '127.0.0.1', '[::1]'].includes(base.hostname) ||
    !['http:', 'https:'].includes(base.protocol) || base.href !== base.origin + '/') {
  throw new Error('QA_BASE_URL 仅接受本地 HTTP(S) 服务根地址')
}
const paths = process.argv.slice(2)
const selfTest = paths.length === 1 && paths[0] === '--self-test'
if (!selfTest && (!paths.length || paths.some(p => !/^\/[a-zA-Z0-9_/-]*$/.test(p) || p.startsWith('//')))) {
  throw new Error('请提供本地页面路径，例如 /login 或 /knowledge')
}
const auth = !selfTest && paths.some(p => p !== '/login')
if (auth && !(process.env.QA_EMAIL && process.env.QA_PASSWORD)) throw new Error('受保护页面需要本地测试身份')
const frontend = new URL('../../../frontend/', import.meta.url)
const { chromium } = createRequire(new URL('package.json', frontend))('@playwright/test')
const browser = await chromium.launch()
const results = []
const problems = []
const views = [[1440, 900], [768, 1024], [375, 812]]
async function open(viewport, storageState) {
  const ctx = await browser.newContext({ baseURL: base.origin, viewport, storageState, serviceWorkers: 'block' })
  await ctx.route('**/*', route => {
    const url = new URL(route.request().url())
    return url.origin === base.origin || ['data:', 'blob:'].includes(url.protocol) ? route.continue() : route.abort()
  })
  return ctx
}
try {
  let state, output
  if (auth) {
    const ctx = await open({ width: 1440, height: 900 })
    const page = await ctx.newPage()
    await page.goto('/login')
    await page.locator('input[type=email]').fill(process.env.QA_EMAIL)
    await page.locator('input[type=password]').fill(process.env.QA_PASSWORD)
    await page.locator('button[type=submit]').click()
    await page.waitForURL(u => u.origin === base.origin && u.pathname !== '/login', { timeout: 20000 })
    state = await ctx.storageState()
    await ctx.close()
  }
  if (!selfTest) {
    const dir = fileURLToPath(new URL('qa-artifacts/', frontend))
    mkdirSync(dir, { recursive: true })
    output = mkdtempSync(dir + '/run-')
  }
  for (const [width, height] of views) {
    for (const path of paths) {
      const ctx = await open({ width, height }, path === '/login' ? undefined : state)
      const page = await ctx.newPage()
      const record = kind => problems.push({ width, path, kind })
      page.on('console', msg => { if (msg.type() === 'error') record('console') })
      page.on('pageerror', () => record('pageerror'))
      page.on('requestfailed', () => record('requestfailed'))
      page.on('response', res => { if (res.status() >= 400) record('HTTP ' + res.status()) })
      if (selfTest) {
        await page.setContent('<button style="width:12px;height:12px;padding:0">x</button>')
      } else {
        await page.goto(path, { waitUntil: 'domcontentloaded' })
        await page.locator('#root > *').first().waitFor({ state: 'visible' })
        await page.evaluate(() => document.fonts.ready.then(() => true))
        if (new URL(page.url()).pathname !== path) record('unexpected redirect')
        await page.screenshot({ path: output + '/' + results.length + '.png', fullPage: true, animations: 'disabled' })
      }
      const check = await page.evaluate(measureLayout, { minTarget: width === 375 ? 44 : 24 })
      if (selfTest && !check.issues.some(issue => issue.rule.startsWith('C2'))) throw new Error('小按钮未检出')
      results.push({ path, width, ...check })
      await ctx.close()
    }
  }
  if (selfTest) console.log('三档视口量测自检通过')
  else {
    writeFileSync(output + '/result.json', JSON.stringify({ problems, results }, null, 2), { mode: 0o600 })
    console.log(output)
    if (problems.length || results.some(r => r.summary.不通过)) process.exitCode = 1
  }
} finally {
  await browser.close()
}

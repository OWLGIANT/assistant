---
name: frontend-qa
description: 前端页面验收。需要登录线上或本地网页、用 Playwright 模拟用户操作、按可量化的验收标准（对齐、间距、溢出、控制台报错、请求失败、响应式、交互状态）自动排查问题并输出验收报告时使用。不用于编写新页面，也不直接修改被验收的页面。
agent_created: true
---

# 前端页面验收

## 原则

- **先量后看**：对齐、间距、溢出这类规整问题用脚本量出像素值再下结论，不凭"看起来差不多"。
- **截图是证据**：每个问题都要有截图或数值佐证；没有打开看过的页面写"未检查"，不写"正常"。
- **不放水**：检查项不通过就是不通过。阈值不适合当前页面时，在报告里说明并交给人判断，不自行放宽。
- **只验收不修改**：报告问题和修复建议；是否修复由用户决定。

## 验收标准

### A. 规整（硬性，逐条量测；任一项不通过，整页判定为不通过）

| 编号 | 标准 | 判定方式 |
|---|---|---|
| A1 | 同一行里的同类元素，顶边对齐 | 顶边坐标最大差值 ≤ 1px |
| A2 | 同一行里的同类元素，高度一致；三个及以上的等分卡片宽度一致 | 高度、宽度最大差值 ≤ 1px |
| A3 | 同类元素的内边距、圆角、阴影、字号、字重、行高、边框完全一致 | 计算样式逐项相等 |
| A4 | 同一行相邻元素的间距一致 | 间距最大差值 ≤ 1px |
| A5 | 纵向排列的同级内容块，左右边缘对齐 | 左边缘、右边缘各只有 1 个取值 |
| A6 | 间距取 4 的倍数 | 与最近的 4 的倍数相差 ≤ 1px |
| A7 | 无横向滚动、无元素超出视口、无元素重叠、无文字被裁切 | 页面宽度 ≤ 视口宽度；元素间重叠面积 < 20% |
| A8 | 桌面宽度下，标题、按钮、标签的文字不意外折行 | 元素高度 ≤ 1.6 倍行高 |
| A9 | 字号档位不超过 6 种 | 统计页面内不同的字号数量 |

"同类元素"指 class 完全相同的元素，例如同一行的 4 张统计卡片。

### B. 功能与状态

| 编号 | 标准 |
|---|---|
| B1 | 控制台无报错，无未捕获异常 |
| B2 | 无请求失败，无 4xx / 5xx 响应 |
| B3 | 主路径走得通：每个按钮、入口点击后都有预期反馈 |
| B4 | 加载中、空数据、请求失败三种状态都有可见提示，不出现空白区域 |
| B5 | 表单校验提示出现在对应字段旁，文案说明具体原因 |
| B6 | 超长文本不撑破布局；需要省略时有省略号或完整提示 |
| B7 | 操作完成后有成功或失败提示 |

### C. 响应式与可点性

| 编号 | 标准 | 判定方式 |
|---|---|---|
| C1 | 1440、768、375 三档宽度下都无横向滚动 | 三档分别量测 |
| C2 | 可点击区域足够大 | 最短边 < 24px 不通过；触屏下 < 44px 列为待确认 |
| C3 | 手机端不依赖悬停才能触达功能 | 目检 |
| C4 | 图片、图表随宽度缩放，不变形、不溢出 | 目检 |

### D. 目检（看截图判断）

| 编号 | 标准 |
|---|---|
| D1 | 视觉层次清楚：一屏之内主次分明，只有一个视觉重点 |
| D2 | 留白均匀，不拥挤，也没有大片无意义空白 |
| D3 | 图标风格统一，线条粗细、尺寸一致 |
| D4 | 正文文字与背景对比度足够（≥ 4.5:1） |
| D5 | 文案无错别字、无占位文案，中英文之间的空格用法一致 |

## 流程

### 1. 明确范围

开始前确认四项；用户没有说明时按默认值执行并在报告里注明。

- 地址：环境变量 `QA_BASE_URL`。
- 账号：环境变量 `QA_EMAIL`、`QA_PASSWORD`。
- 页面：用户指定的路径；未指定时验收全部需要登录的路由（见"项目约定"）。
- 写操作：默认只做浏览、切换、筛选这类不改变数据的操作。发送消息、上传、删除等会改动线上数据的操作，必须先得到用户明确同意；执行后记录新建的数据以便清理。

### 2. 登录

把下方"采集脚本"代码块保存为 `frontend/qa-artifacts/run.mjs`，"量测脚本"保存为 `frontend/qa-artifacts/measure.mjs`，在 `frontend/` 目录下执行：

```bash
QA_EMAIL=账号 QA_PASSWORD=密码 node qa-artifacts/run.mjs /usage /hub
```

脚本第一次会走登录表单，把登录态保存到 `qa-artifacts/.auth/state.json`，之后复用。登录态和密码都不得写进任何会被提交的文件。

### 3. 逐页采集

对每个页面、每档视口执行：

1. 打开页面，等网络空闲，再等入场动画结束。
2. 记录控制台报错、未捕获异常、失败请求和 4xx / 5xx 响应。
3. 截取整页截图。
4. 运行量测脚本，得到 A 类各项的数值结果。

### 4. 模拟操作

按页面的功能走主路径：点击按钮、切换选项卡、筛选、翻页、打开弹窗、提交表单（含非法输入以触发校验）。每完成一步操作，重复第 3 步的采集。另外主动制造三种状态：

- 空数据：用无结果的筛选条件。
- 请求失败：用 `page.route()` 把某个接口改成返回 500。
- 超长文本：用 `page.evaluate()` 把某段文案替换成 200 字。

### 5. 判定

- A 类以量测结果为准；量测标记为"待确认"的条目，结合截图判断后归入通过或不通过。
- B、C 类以控制台记录、请求记录和操作结果为准。
- D 类逐张查看截图后判定。

### 6. 报告

按以下结构输出，问题按严重度排序（阻断 → 明显 → 轻微）：

```markdown
# 验收报告：[页面名称]

## 结论
通过 / 有问题但可上线 / 不通过

## 标准逐项结果
| 编号 | 结果 | 说明 |
| A1 | 通过 | — |
| A2 | 不通过 | 4 张统计卡片高度 96 / 132 / 96 / 110px |

## 问题清单
### 1. [阻断] 同行统计卡片高度不一致
- 位置：/usage，统计卡片区
- 现象：卡片高度分别为 96、132、96、110px，最大差值 36px（标准 A2 要求 ≤ 1px）
- 证据：qa-artifacts/desktop-_usage.png
- 原因：卡片内容行数不同，容器未设置等高
- 建议：卡片容器使用 align-items: stretch，卡片内部用 flex 纵向布局

## 未检查项
- 说明原因（如：写操作未获授权，未验证删除功能）

## 证据
- 截图路径、量测输出路径
```

## 采集脚本

保存为 `frontend/qa-artifacts/run.mjs`。参数为要验收的路径。

```js
import { chromium } from 'playwright'
import { existsSync, mkdirSync, writeFileSync } from 'node:fs'
import { measureLayout } from './measure.mjs'

const base = (process.env.QA_BASE_URL || 'http://113.44.70.194:8000').replace(/\/$/, '')
const state = 'qa-artifacts/.auth/state.json'
const viewports = { desktop: { width: 1440, height: 900 }, tablet: { width: 768, height: 1024 }, mobile: { width: 375, height: 812 } }
const problems = []
const results = []

const browser = await chromium.launch()
mkdirSync('qa-artifacts/.auth', { recursive: true })

if (!existsSync(state)) {
  const ctx = await browser.newContext({ baseURL: base })
  const page = await ctx.newPage()
  await page.goto('/login')
  await page.fill('input[type="email"]', process.env.QA_EMAIL)
  await page.fill('input[type="password"]', process.env.QA_PASSWORD)
  await page.click('button[type="submit"]')
  await page.waitForURL((u) => !u.pathname.startsWith('/login'), { timeout: 20000 })
  await ctx.storageState({ path: state })
  await ctx.close()
}

for (const [name, viewport] of Object.entries(viewports)) {
  for (const path of process.argv.slice(2)) {
    const ctx = await browser.newContext({ baseURL: base, viewport, storageState: state })
    const page = await ctx.newPage()
    page.on('console', (m) => m.type() === 'error' && problems.push(`[控制台报错] ${name} ${path} ${m.text()}`))
    page.on('pageerror', (e) => problems.push(`[未捕获异常] ${name} ${path} ${e.message}`))
    page.on('response', (r) => r.status() >= 400 && problems.push(`[HTTP ${r.status()}] ${name} ${path} ${r.request().method()} ${r.url()}`))
    page.on('requestfailed', (r) => problems.push(`[请求失败] ${name} ${path} ${r.url()} ${r.failure()?.errorText}`))

    await page.goto(path, { waitUntil: 'load' })
    await page.waitForLoadState('networkidle', { timeout: 10000 }).catch(() => {})
    await page.waitForTimeout(500)

    if (page.url().includes('/login')) {
      problems.push(`[登录失效] ${name} ${path}`)
      await ctx.close()
      continue
    }

    const shot = `qa-artifacts/${name}-${path.replace(/\//g, '_') || 'home'}.png`
    await page.screenshot({ path: shot, fullPage: true })
    const { issues } = await page.evaluate(measureLayout, { minTarget: name === 'mobile' ? 44 : 24 })
    results.push({ viewport: name, path, shot, issues })
    await ctx.close()
  }
}

await browser.close()
writeFileSync('qa-artifacts/result.json', JSON.stringify({ problems, results }, null, 2))
console.log(JSON.stringify({ problems, results }, null, 2))
```

## 量测脚本

保存为 `frontend/qa-artifacts/measure.mjs`。在页面内运行，输出 A 类和 C1、C2 的数值结果。`level` 为 `不通过` 的条目直接判定不通过；为 `待确认` 的条目需要结合截图判断。

```js
export function measureLayout({ minTarget = 24 } = {}) {
  const TOL = 1, GRID = 4, MAX = 15
  const rd = (n) => Math.round(n * 10) / 10
  const spread = (ns) => rd(Math.max(...ns) - Math.min(...ns))
  const issues = []
  const add = (level, rule, at, msg) => {
    if (issues.filter((i) => i.rule === rule).length < MAX) issues.push({ level, rule, at, msg })
  }

  const scope = document.body
  const vw = document.documentElement.clientWidth
  const box = (el) => el.getBoundingClientRect()
  const style = (el) => getComputedStyle(el)
  const label = (el) => {
    const cls = [...el.classList].slice(0, 2).join('.')
    const text = (el.innerText || '').trim().replace(/\s+/g, ' ').slice(0, 8)
    return el.tagName.toLowerCase() + (el.id ? '#' + el.id : '') + (cls ? '.' + cls : '') + (text ? `「${text}」` : '')
  }
  const shown = (el) => {
    const b = box(el)
    return b.width >= 1 && b.height >= 1 && style(el).visibility === 'visible' && parseFloat(style(el).opacity) > 0
  }
  const outOfFlow = (el) => ['fixed', 'absolute'].includes(style(el).position)
  const inScroller = (el) => {
    for (let n = el.parentElement; n; n = n.parentElement) {
      if (/(auto|scroll)/.test(style(n).overflowX) && n.scrollWidth > n.clientWidth + TOL) return true
    }
    return false
  }
  const els = [...document.querySelectorAll('body *')].filter((el) => el instanceof HTMLElement && shown(el) && !el.closest('[aria-hidden="true"]'))
  const clustered = (ns) => {
    const groups = []
    for (const n of [...ns].sort((a, b) => a - b)) {
      if (!groups.length || n - groups[groups.length - 1][0] > TOL) groups.push([n])
    }
    return groups.length
  }

  // A7 横向滚动、元素超出视口
  if (document.documentElement.scrollWidth > vw + TOL) {
    add('不通过', 'A7 页面出现横向滚动', 'document', `页面宽 ${document.documentElement.scrollWidth}px，视口宽 ${vw}px`)
  }
  for (const el of els) {
    if (outOfFlow(el) || inScroller(el)) continue
    const b = box(el)
    if (b.left < -TOL || b.right > vw + TOL) {
      add('不通过', 'A7 元素超出视口', label(el), `left ${rd(b.left)}px，right ${rd(b.right)}px，视口宽 ${vw}px`)
    }
  }

  // A7 元素重叠、A5 边缘对齐
  for (const parent of els) {
    const ps = style(parent)
    const children = [...parent.children].filter((c) => c instanceof HTMLElement && shown(c) && !outOfFlow(c))
    if (children.length < 2) continue

    for (let i = 0; i < children.length; i++) {
      for (let j = i + 1; j < children.length; j++) {
        const a = box(children[i]), b = box(children[j])
        const overlap = Math.max(0, Math.min(a.right, b.right) - Math.max(a.left, b.left)) * Math.max(0, Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top))
        if (overlap >= 0.2 * Math.min(a.width * a.height, b.width * b.height)) {
          add('不通过', 'A7 元素重叠', `${label(children[i])} 与 ${label(children[j])}`, `重叠面积约 ${Math.round(overlap)}px²`)
        }
      }
    }

    const vertical = ps.display === 'block' || /column/.test(ps.flexDirection) || (ps.display === 'grid' && ps.gridTemplateColumns.split(' ').length === 1)
    if (vertical && children.length >= 2) {
      const lefts = children.map((c) => box(c).left), rights = children.map((c) => box(c).right)
      if (clustered(lefts) > 1 || clustered(rights) > 1) {
        add('待确认', 'A5 纵向内容块边缘未对齐', `${label(parent)} 的直接子元素`, `left ${lefts.map(rd).join(' / ')}，right ${rights.map(rd).join(' / ')}`)
      }
    }
  }

  // A1–A4、A6：按 class 分组，逐行比较
  const groups = new Map()
  for (const el of els) {
    if (outOfFlow(el)) continue
    const key = [...el.classList].sort().join(' ')
    if (!key || /^(ant-flex|ant-col|ant-row|ant-space-item|ant-typography)$/.test(key)) continue
    if (!groups.has(key)) groups.set(key, [])
    groups.get(key).push(el)
  }

  const props = ['paddingTop', 'paddingRight', 'paddingBottom', 'paddingLeft', 'borderTopLeftRadius', 'boxShadow', 'fontSize', 'fontWeight', 'lineHeight', 'borderTopWidth', 'borderTopColor', 'backgroundColor']
  const rowsOf = (list) => {
    const rows = []
    for (const el of [...list].sort((a, b) => box(a).top - box(b).top)) {
      const b = box(el)
      const row = rows.find((r) => Math.min(b.bottom, r.bottom) - Math.max(b.top, r.top) >= 0.5 * Math.min(b.height, r.bottom - r.top))
      if (row) {
        row.items.push(el)
        row.top = Math.min(row.top, b.top)
        row.bottom = Math.max(row.bottom, b.bottom)
      } else {
        rows.push({ items: [el], top: b.top, bottom: b.bottom })
      }
    }
    return rows.filter((r) => r.items.length >= 2).map((r) => r.items.sort((a, b) => box(a).left - box(b).left))
  }

  for (const [key, list] of groups) {
    const differing = props.filter((p) => new Set(list.map((el) => style(el)[p])).size > 1)
    if (differing.length) {
      add('不通过', 'A3 同类元素样式不一致', `.${key}`, `${list.length} 个元素，不一致的属性：${differing.join(', ')}`)
    }

    for (const row of rowsOf(list)) {
      const bs = row.map(box)
      const at = row.map(label).join(' | ')
      if (spread(bs.map((b) => b.top)) > TOL) add('不通过', 'A1 同行顶边未对齐', at, `top ${bs.map((b) => rd(b.top)).join(' / ')}px`)
      if (spread(bs.map((b) => b.height)) > TOL) add('不通过', 'A2 同行高度不一致', at, `高度 ${bs.map((b) => rd(b.height)).join(' / ')}px`)
      if (bs.length >= 3 && spread(bs.map((b) => b.width)) > TOL) add('不通过', 'A2 等分元素宽度不一致', at, `宽度 ${bs.map((b) => rd(b.width)).join(' / ')}px`)

      const gaps = bs.slice(1).map((b, i) => rd(b.left - bs[i].right))
      if (gaps.length >= 2 && spread(gaps) > TOL) add('不通过', 'A4 同行间距不一致', at, `间距 ${gaps.join(' / ')}px`)
      const offGrid = gaps.filter((g) => g > 0 && Math.abs(g - GRID * Math.round(g / GRID)) > TOL)
      if (offGrid.length) add('待确认', 'A6 间距不是 4 的倍数', at, `间距 ${offGrid.join(' / ')}px`)
    }
  }

  // A7 文字被裁切、A8 文字折行
  for (const el of els) {
    const s = style(el)
    const text = (el.innerText || '').trim()
    if (!text) continue
    const clippedX = /(hidden|clip)/.test(s.overflowX) && el.scrollWidth > el.clientWidth + TOL && s.textOverflow !== 'ellipsis'
    const clippedY = /(hidden|clip)/.test(s.overflowY) && el.scrollHeight > el.clientHeight + TOL
    if ((clippedX || clippedY) && text) add('待确认', 'A7 文字可能被裁切', label(el), `内容 ${el.scrollWidth}×${el.scrollHeight}px，可见 ${el.clientWidth}×${el.clientHeight}px`)

    const lh = parseFloat(s.lineHeight) || parseFloat(s.fontSize) * 1.4
    if (/^(H1|H2|H3|H4|BUTTON|LABEL|A)$/.test(el.tagName) && box(el).height > 1.6 * lh && el.innerText.trim().length < 30) {
      add('待确认', 'A8 文字可能意外折行', label(el), `高度 ${rd(box(el).height)}px，行高 ${rd(lh)}px`)
    }
  }

  // A9 字号档位
  const sizes = [...new Set(els.filter((el) => (el.innerText || '').trim()).map((el) => style(el).fontSize))]
  if (sizes.length > 6) add('待确认', 'A9 字号档位过多', '页面', `共 ${sizes.length} 种：${sizes.join(', ')}`)

  // C2 可点击区域
  const clickable = els.filter((el) => el.matches('button, [role="button"], input, select, textarea, .ant-select-selector, .ant-switch, a') && !(el.tagName === 'A' && style(el).display === 'inline'))
  for (const el of clickable) {
    const b = box(el), shortest = rd(Math.min(b.width, b.height))
    if (shortest < 24) add('不通过', 'C2 可点击区域过小', label(el), `尺寸 ${rd(b.width)}×${rd(b.height)}px，要求最短边 ≥ 24px`)
    else if (shortest < minTarget) add('待确认', 'C2 可点击区域偏小', label(el), `尺寸 ${rd(b.width)}×${rd(b.height)}px，触屏建议 ≥ ${minTarget}px`)
  }

  return {
    viewport: vw,
    summary: { 不通过: issues.filter((i) => i.level === '不通过').length, 待确认: issues.filter((i) => i.level === '待确认').length },
    issues,
  }
}
```

## 项目约定

- 技术栈：React 19、Ant Design 6、React Router；Playwright 已安装在 `frontend/node_modules`。
- 需要登录的路由：`/`、`/hub`、`/knowledge`、`/tools`、`/trace`、`/memory`、`/models`、`/usage`、`/account`。
- 登录页：邮箱 `input[type="email"]`，密码 `input[type="password"]`，提交 `button[type="submit"]`；登录成功后跳转离开 `/login`。
- 登录态保存在 localStorage 的 `assistant_token` 和 `assistant_current_user`（见 `frontend/src/store/authStore.ts`）。
- 接口统一走 `/api` 前缀；任一接口返回 401 时前端会清空登录态并跳回登录页。
- 修改过前端代码时，先在 `frontend/` 下执行 `npx tsc --noEmit`、`npm run lint`、`npm run build`，再做页面验收。

## 参考

以下同类 skill 中的做法被本文件采用：

- [luotiandong799-coder/AI-Skills · wb-ui-visual-qa](https://github.com/luotiandong799-coder/AI-Skills)：截图是证据；问题条目写明位置、现象、证据、严重度、建议。
- [mejba13/frontend-verification-gate](https://github.com/mejba13/frontend-verification-gate)：改完代码不等于界面可用；不为了通过而放宽检查项。
- [zokmi/bdd-skills · bdd-ui-design-spec](https://github.com/zokmi/bdd-skills)：验收条件写成可以量测的数值和容差。
- [paher-din/XunJie · component-design-review](https://github.com/paher-din/XunJie)：对齐判定使用中心差 ≤ 1px。
- [pinpols/batch-console · frontend-ui-ia-review](https://github.com/pinpols/batch-console)：先用脚本排查溢出、重叠，再看截图。
- [AlexL-z/dsh-wsw-design-skill](https://github.com/AlexL-z/dsh-wsw-design-skill)：把审美要求换成具体数值；三档宽度逐张看图不可省略。
- [anthropics/skills · webapp-testing](https://github.com/anthropics/skills)：通过条件写成"无控制台报错、无失败请求、无 4xx/5xx"；登录态文件不得提交。
- [davila7/claude-code-templates · senior-frontend](https://github.com/davila7/claude-code-templates)：列出加载、空、错误、超长内容等界面状态后逐一检查。
- [microsoft/playwright-cli](https://github.com/microsoft/playwright-cli)：已安装该工具时，可用命令行逐步操作浏览器并保存登录态。

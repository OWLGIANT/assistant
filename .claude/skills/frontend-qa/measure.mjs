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
    return el.tagName.toLowerCase() + (el.id ? '#' + el.id : '') + (cls ? '.' + cls : '')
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

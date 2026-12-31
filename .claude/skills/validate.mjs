// 从已安装的前端依赖解析 YAML 与 glob。离线检查，不调用模型或访问网络。
import assert from 'node:assert/strict'
import { readFileSync, readdirSync, existsSync } from 'node:fs'
import { dirname, join, resolve, basename } from 'node:path'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('../', import.meta.url))
const require = createRequire(new URL('../../frontend/package.json', import.meta.url))
const { load } = require('js-yaml')
const match = require('picomatch')
function read(file) {
  const text = readFileSync(file, 'utf8')
  for (const [,target] of text.matchAll(/\]\(([^)\s]+)\)/g)) {
    if (/^(?:https?:|#)/.test(target)) continue
    assert(existsSync(resolve(dirname(file), target.split('#')[0])), file + ' 链接失效 ' + target)
  }
  return text
}
function metadata(file) {
  const text = read(file)
  const part = /^---\r?\n([\s\S]+?)\r?\n---\s*\n/.exec(text)
  assert(part && text.slice(part[0].length).trim(), file + ' 缺少头部或正文')
  return load(part[1])
}
const rules = join(root, 'rules')
const entries = readdirSync(rules, { recursive: true }).filter(p => p.endsWith('.md'))
const scoped = new Map()
for (const entry of entries) {
  const file = join(rules, entry)
  if (entry === 'README.md') {
    assert(read(file).length < 1000, '全局说明过长')
    continue
  }
  const meta = metadata(file)
  assert.deepEqual(Object.keys(meta), ['paths'], file)
  assert(Array.isArray(meta.paths) && meta.paths.length && meta.paths.every(p => typeof p === 'string' && p.trim()), file)
  scoped.set(basename(entry, '.md'), match(meta.paths))
}
for (const [file, include, exclude] of [
  ['frontend/src/pages/knowledge/KnowledgePage.tsx', ['frontend','retrieval'], ['store','go-style-core']],
  ['backend/internal/store/knowledge.go', ['store','database-postgres','retrieval'], ['frontend','database-mysql','database-redis']],
  ['backend/pkg/runner/runner_test.go', ['go-testing','llm-tool-design'], ['frontend','store']],
  ['backend/pkg/prompt/templates/query_plan.txt', ['prompt-management'], ['go-style-core']],
  ['backend/docs/plan/07-general-rag.md', ['claude-document-output'], ['frontend','store']],
]) {
  assert(existsSync(resolve(root, '..', file)), file)
  for (const key of include) assert(scoped.get(key)(file), file + ' 未匹配 ' + key)
  for (const key of exclude) assert(!scoped.get(key)(file), file + ' 误匹配 ' + key)
}
const skills = join(root, 'skills')
const index = read(join(skills, 'README.md'))
let count = 0
for (const entry of readdirSync(skills, { withFileTypes: true })) {
  const name = entry.name
  if (!entry.isDirectory()) {
    assert(name === 'README.md' || !name.endsWith('.md'), '孤立的技能文件 ' + name)
    continue
  }
  const meta = metadata(join(skills, name, 'SKILL.md'))
  assert.equal(meta.name, name)
  assert(/^[a-z0-9-]+$/.test(name) && name.length <= 64, name)
  assert(typeof meta.description === 'string' && meta.description.trim().length > 0, name)
  if (['production-testing','performance-testing'].includes(name)) assert.equal(meta['disable-model-invocation'], true)
  assert(index.includes('(' + name + '/SKILL.md)'), '缺少技能索引 ' + name)
  count++
}
console.log('通过：' + entries.length + ' 份规则，' + count + ' 项技能，5 组路径样例')

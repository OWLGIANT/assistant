import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'
import { KnowledgeDocumentRow } from './KnowledgeDocumentRow'
import type { KnowledgeDocument } from '@/types/knowledge'

function doc(id: number, overrides: Partial<KnowledgeDocument> = {}): KnowledgeDocument {
  return { id, title: `文件${id}`, path: `${id}.md`, status: 'failed', has_source: true,
    chunk_count: 0, error_message: '向量接口返回错误', ...overrides } as KnowledgeDocument
}

it('只操作点击的文件，并在覆盖校对稿前确认', async () => {
  const user = userEvent.setup()
  const onReload = vi.fn(async () => {})
  const onRetry = vi.fn(async () => {})
  const onOpen = vi.fn()
  render(<>
    {[1, 2].map(id => <KnowledgeDocumentRow key={id} document={doc(id)} selected={false}
      canManage onReload={onReload} onRetry={onRetry} onOpen={onOpen} />)}
  </>)
  const row = within(screen.getByRole('group', { name: '文件2' }))
  await user.click(row.getByRole('button', { name: '重新索引' }))
  expect(onRetry).toHaveBeenCalledExactlyOnceWith(2)
  expect(onOpen).not.toHaveBeenCalled()
  await user.click(row.getByRole('button', { name: '从源文件重载' }))
  expect(onReload).not.toHaveBeenCalled()
  await user.click(row.getByRole('button', { name: '取消' }))
  expect(onReload).not.toHaveBeenCalled()
  await user.click(row.getByRole('button', { name: '从源文件重载' }))
  await user.click(row.getByRole('button', { name: '确认重载此文件' }))
  expect(onReload).toHaveBeenCalledExactlyOnceWith(2)
})

it('处理中禁用该文件操作，其他文件仍可操作', () => {
  const props = { selected: false, canManage: true, onRetry: vi.fn(), onReload: vi.fn(), onOpen: vi.fn() }
  render(<>
    <KnowledgeDocumentRow {...props} document={doc(1, { status: 'processing' })} />
    <KnowledgeDocumentRow {...props} document={doc(2)} />
  </>)
  expect(within(screen.getByRole('group', { name: '文件1' })).getByRole('button', { name: '重新索引' })).toBeDisabled()
  expect(within(screen.getByRole('group', { name: '文件2' })).getByRole('button', { name: '重新索引' })).toBeEnabled()
})

it('无源文件时保留重新索引，公开只读库隐藏写入操作', () => {
  const props = { selected: false, onRetry: vi.fn(), onReload: vi.fn(), onOpen: vi.fn() }
  render(<>
    <KnowledgeDocumentRow {...props} canManage document={doc(1, { has_source: false })} />
    <KnowledgeDocumentRow {...props} canManage={false} document={doc(2)} />
  </>)
  const first = within(screen.getByRole('group', { name: '文件1' }))
  expect(first.queryByRole('button', { name: '从源文件重载' })).not.toBeInTheDocument()
  expect(first.getByRole('button', { name: '重新索引' })).toBeEnabled()
  expect(first.getByRole('alert')).toHaveTextContent('向量接口返回错误')
  expect(within(screen.getByRole('group', { name: '文件2' })).queryByRole('button', { name: '重新索引' })).not.toBeInTheDocument()
})

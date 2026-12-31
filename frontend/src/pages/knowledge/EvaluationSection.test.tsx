import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'
import { EvaluationSection } from './EvaluationSection'
import { uploadEvaluationDataset } from '@/services/evaluation'

vi.mock('@/services/evaluation', () => ({
  listEvaluationDatasets: vi.fn(async () => ({ items: [] })),
  listEvaluationRuns: vi.fn(async () => ({ items: [] })),
  uploadEvaluationDataset: vi.fn(async () => ({ dataset: { id: 3, name: '路径', case_count: 1 } })),
}))

it('将人工确认的证据按顺序保存为一条多跳题', async () => {
  const user = userEvent.setup()
  const saved = vi.fn()
  render(<EvaluationSection userId="u" knowledgeBaseId={7} knowledgeBaseName="组织"
    samples={{ 部门: ['1:0'], 上级: ['2:0'] }} onRemove={vi.fn()} onSaved={saved} onTest={vi.fn()} canRun />)
  await user.click(screen.getByLabelText(/组合为一道多跳题/))
  await user.type(screen.getByLabelText('草稿名称'), '路径')
  const btn = screen.getByRole('button', { name: '保存测评集' })
  expect(btn).toBeDisabled()
  await user.type(screen.getByPlaceholderText(/查证的完整问题/), '负责人是谁')
  await user.click(btn)
  await waitFor(() => expect(saved).toHaveBeenCalledTimes(1))
  const req = vi.mocked(uploadEvaluationDataset).mock.calls[0][0]
  expect(req.knowledge_base_id).toBe(7)
  const reader = new FileReader()
  const content = new Promise<string>((resolve, reject) => {
    reader.onload = () => resolve(String(reader.result))
    reader.onerror = reject
  })
  reader.readAsText(req.file)
  expect(JSON.parse(await content)).toEqual({ query: '负责人是谁', hops: [
    { query: '部门', keys: ['1:0'] }, { query: '上级', keys: ['2:0'] },
  ] })
})

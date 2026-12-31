import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'
import TasksPage from './TasksPage'

afterEach(() => vi.unstubAllGlobals())

it('生成和修改代码以 JSON 对象提交，重新编辑后要再次预检', async () => {
  const user = userEvent.setup()
  const bodies: unknown[] = []
  vi.stubGlobal('fetch', async (url: string, options: RequestInit) => {
    if (options.body) bodies.push(JSON.parse(String(options.body)))
    const path = new URL(url, 'http://localhost').pathname
    if (path.endsWith('/templates')) return Response.json({ categories: { 示例: [{ id: 'demo', name: '示例模板' }] } })
    if (path.endsWith('/generate')) return Response.json({ id: '1', code: 'print(1)' })
    if (path.endsWith('/preflight')) return Response.json({ status: 'completed', exit_code: 0 })
    return Response.json({ items: [] })
  })
  render(<TasksPage />)
  await user.click(await screen.findByText('+ 新建任务'))
  await user.click(await screen.findByText('示例模板'))
  await user.type(screen.getByPlaceholderText(/回测一个双均线策略/), '输出数字')
  await user.click(screen.getByText(/生成代码$/))
  const editor = await screen.findByDisplayValue('print(1)')
  await user.clear(editor)
  await user.type(editor, 'print(2)')
  await user.click(screen.getByText(/试运行检查/))
  expect(await screen.findByText('预检通过')).toBeInTheDocument()
  expect(bodies).toEqual([
    expect.objectContaining({ template_id: 'demo', requirement: '输出数字' }),
    { code: 'print(2)' },
  ])
  expect(screen.getByText(/确认执行/)).toBeEnabled()
  await user.type(editor, ' ')
  expect(screen.getByText(/确认执行/)).toBeDisabled()
})

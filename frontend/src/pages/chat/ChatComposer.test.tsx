import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { MemoryRouter } from 'react-router-dom'
import { useChatStore } from '@/store/chatStore'
import type { ChatControl } from '@/types/chat'
import { ChatComposer } from './ChatComposer'

function Panel() {
  const active = useChatStore((s) => s.conversations[0])
  return (
    <MemoryRouter>
      <ChatComposer active={active} userId="owner" loading={false} providerKeys={[]} onProvider={() => {}} modelConfigs={[]} onModelConfig={() => {}} defaultModel={null} />
    </MemoryRouter>
  )
}

const question = {
  title: '要看哪些内容？', question_id: 'q1', description: '', selection_mode: 'multiple' as const,
  allow_custom: true, allow_skip: true, min_selections: 1, max_selections: 2, max_custom_length: 100,
  recommended_value: 'a', expires_at: null,
  options: [{ value: 'a', label: '路线', description: '' }, { value: 'b', label: '价格', description: '' }],
}
let state: ChatControl
let calls: Record<string, unknown>[]
let rejectAnswer: boolean
const event = (name: string, data: unknown) => `event: ${name}\r\ndata: ${JSON.stringify(data)}\r\n\r\n`

beforeEach(() => {
  useChatStore.setState({ conversations: [], activeConversationId: null })
  const store = useChatStore.getState()
  const id = store.createConversation()
  store.setBackendSessionId(id, 's')
  state = { status: 'waiting_input', run_id: 'r', question, queue: [], last_message_id: 5 }
  calls = []
  rejectAnswer = false
  vi.stubGlobal('fetch', async (url: string, options: RequestInit) => {
    if (url.endsWith('/state')) return Response.json(state)
    const body = JSON.parse(String(options.body))
    calls.push(body)
    if (url.endsWith('/queue')) {
      const item = { id: 1, message: body.message }
      state = { ...state, queue: [item] }
      return Response.json(item)
    }
    if (body.action === 'dequeue') {
      state = { ...state, queue: [] }
      return Response.json({})
    }
    if (body.action === 'withdraw') {
      state = { status: 'idle', queue: [] }
      return Response.json({ message: '原始提问' })
    }
    if (rejectAnswer) return Response.json({ detail: '请重新选择' }, { status: 422 })
    state = { status: 'idle', queue: state.queue, last_message_id: 5 }
    const start = event('RunStarted', { session_id: 's', run_id: 'r' })
    if (body.action === 'next') state.queue = []
    return new Response(start + event('RunContent', { delta: '已继续' }) + event('RunCompleted', { content: '已继续' }),
      { headers: { 'Content-Type': 'text/event-stream' } })
  })
})
afterEach(() => vi.unstubAllGlobals())

it('恢复待答问题，推荐不自动勾选，失败保留草稿，重试不重复答案', async () => {
  const user = userEvent.setup()
  render(<Panel />)
  expect(await screen.findByText('确认并继续')).toBeDisabled()
  await user.keyboard('12')
  await user.type(screen.getByLabelText('自定义回答'), '尽量精简')
  rejectAnswer = true
  await user.click(screen.getByText('确认并继续'))
  expect(await screen.findByRole('alert')).toHaveTextContent('请重新选择')
  expect(screen.getByLabelText('自定义回答')).toHaveValue('尽量精简')
  rejectAnswer = false
  await user.click(screen.getByText('重新提交'))
  await screen.findByPlaceholderText('输入消息，Enter 发送')
  expect(calls[1]).toMatchObject({ selected_values: ['a', 'b'], custom_text: '尽量精简', skipped: false })
  expect(useChatStore.getState().conversations[0].messages.filter((m) => m.role === 'user')).toHaveLength(1)
})

it('追问阻止出队，跳过后自动发送队首', async () => {
  const user = userEvent.setup()
  render(<Panel />)
  await user.click(await screen.findByText('排队提问'))
  await user.type(screen.getByRole('textbox'), '第二条{Enter}')
  expect(await screen.findByText('第二条')).toBeInTheDocument()
  expect(calls).toHaveLength(1)
  await user.click(screen.getByText('跳过'))
  await waitFor(() => expect(calls[2]).toMatchObject({ action: 'next', id: 1 }), { timeout: 2000 })
  expect(calls[1]).toMatchObject({ skipped: true, selected_values: [], custom_text: '' })
})

it('撤回队列和最近提问，保留原有草稿', async () => {
  const user = userEvent.setup()
  state = { status: 'idle', queue: [{ id: 1, message: '排队内容' }], last_message_id: 5, queue_paused: true }
  render(<Panel />)
  await user.click(await screen.findByLabelText('撤回第 1 条'))
  await screen.findByDisplayValue('排队内容')
  await user.click(screen.getByText('撤回提问'))
  await waitFor(() => expect(screen.getByRole('textbox')).toHaveValue('原始提问\n排队内容'))
  expect(calls.map((v) => v.action)).toEqual(['dequeue', 'withdraw'])
})

it('恢复暂停片段并接续输出到同一条消息', async () => {
  const user = userEvent.setup()
  state = { status: 'paused', partial: '上文', run_id: 'r', queue: [] }
  render(<Panel />)
  await user.click(await screen.findByText('继续生成'))
  await act(async () => { await Promise.resolve() })
  expect(calls[0]).toMatchObject({ action: 'resume', run_id: 'r' })
  expect(useChatStore.getState().conversations[0].messages.map((m) => m.content)).toEqual(['上文已继续'])
})

it('生成中撤回会先停止模型，再按服务端消息 ID 撤回', async () => {
  const user = userEvent.setup()
  state = { status: 'idle', queue: [] }
  let output: ReadableStreamDefaultController<Uint8Array>
  const bytes = new TextEncoder()
  vi.stubGlobal('fetch', async (url: string, options: RequestInit) => {
    if (url.endsWith('/state')) return Response.json(state)
    const body = JSON.parse(String(options.body))
    calls.push(body)
    if (url.endsWith('/run')) {
      state = { status: 'running', run_id: 'run', last_message_id: 12, queue: [] }
      return new Response(new ReadableStream({
        start(controller) {
          output = controller
          controller.enqueue(bytes.encode(event('RunStarted', { session_id: 's', run_id: 'run' }) +
            event('PromptSaved', { id: 12 }) + event('RunContent', { delta: '部分回复' })))
        },
      }))
    }
    if (body.action === 'stop') {
      output.enqueue(bytes.encode(event('RunStopped', { run_id: 'run' })))
      output.close()
      state = { status: 'idle', last_message_id: 12, queue: [] }
      return Response.json({})
    }
    state = { status: 'idle', queue: [] }
    return Response.json({ message: '原始问题' })
  })
  render(<Panel />)
  await user.type(screen.getByRole('textbox'), '原始问题{Enter}')
  await user.click(await screen.findByText('撤回提问'))
  await screen.findByDisplayValue('原始问题')
  expect(calls.slice(1)).toEqual([{ action: 'stop', run_id: 'run' }, { action: 'withdraw', id: 12 }])
  expect(useChatStore.getState().conversations[0].messages).toHaveLength(0)
})

it('过期的待答问题释放输入区，不自动提交答案', async () => {
  state = { ...state, question: { ...question, expires_at: new Date(0).toISOString() } }
  render(<Panel />)
  await waitFor(() => expect(useChatStore.getState().conversations[0].messages[0]?.question?.status).toBe('expired'))
  expect(screen.getByPlaceholderText('输入消息，Enter 发送')).toBeEnabled()
  expect(calls).toHaveLength(0)
})

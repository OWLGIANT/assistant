import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { AssistantPage } from '@/pages/chat/AssistantPage'
import { useAuthStore } from '@/store/authStore'
import { useChatStore } from '@/store/chatStore'
import {
  listChatMessages,
  listChatSessions,
  streamChat,
} from '@/services/chat'

vi.mock('@/services/chat', () => ({
  answerQuestionStream: vi.fn(),
  ChatRequestError: class ChatRequestError extends Error {},
  listChatMessages: vi.fn(),
  listChatSessions: vi.fn(),
  streamChat: vi.fn(),
}))

const sessions = [
  {
    id: 'sess_history',
    title: '历史天气会话',
    created_at: '2026-12-13T10:00:00Z',
    updated_at: '2026-12-13T10:01:00Z',
  },
]

function renderPage() {
  return render(
    <MemoryRouter>
      <AssistantPage />
    </MemoryRouter>,
  )
}

describe('AssistantPage history', () => {
  beforeEach(() => {
    localStorage.clear()
    useAuthStore.setState({
      user: {
        id: 'user_1',
        email: 'test@example.com',
        lang: 'zh',
        created_at: '',
        updated_at: '',
      },
    })
    useChatStore.setState({
      conversations: [],
      activeConversationId: null,
      isSending: false,
    })
    vi.mocked(listChatSessions).mockResolvedValue(sessions)
    vi.mocked(listChatMessages).mockResolvedValue([
      {
        id: 1,
        role: 'user',
        content: '历史问题',
        created_at: '2026-12-13T10:00:00Z',
      },
      {
        id: 2,
        role: 'assistant',
        content: '历史回答',
        created_at: '2026-12-13T10:01:00Z',
      },
    ])
  })

  it('loads backend sessions and opens historical messages', async () => {
    const user = userEvent.setup()
    renderPage()

    expect(await screen.findByText('历史天气会话')).toBeInTheDocument()
    expect(listChatSessions).toHaveBeenCalledWith('user_1')

    await user.click(screen.getByText('历史天气会话'))

    expect(await screen.findByText('历史问题')).toBeInTheDocument()
    expect(screen.getByText('历史回答')).toBeInTheDocument()
    expect(listChatMessages).toHaveBeenCalledWith('sess_history', 'user_1')
  })

  it('renders assistant Markdown instead of showing syntax as plain text', async () => {
    const user = userEvent.setup()
    vi.mocked(listChatMessages).mockResolvedValue([
      {
        id: 1,
        role: 'assistant',
        content: '**加粗内容**\n- 第一项\n- 第二项',
        created_at: '2026-12-13T10:01:00Z',
      },
    ])
    renderPage()

    await user.click(await screen.findByText('历史天气会话'))

    const strong = await screen.findByText('加粗内容')
    expect(strong.tagName).toBe('STRONG')
    expect(screen.getAllByRole('listitem')).toHaveLength(2)
    expect(screen.queryByText('**加粗内容**')).not.toBeInTheDocument()
  })

  it('keeps the session list stable while messages are loading', async () => {
    const user = userEvent.setup()
    let resolveMessages: (value: Awaited<ReturnType<typeof listChatMessages>>) => void = () => {}
    vi.mocked(listChatMessages).mockImplementation(
      () =>
        new Promise((resolve) => {
          resolveMessages = resolve
        }),
    )
    renderPage()

    const session = await screen.findByText('历史天气会话')
    await user.click(session)

    expect(screen.getByText('正在加载历史消息…')).toBeInTheDocument()
    expect(screen.queryByText('历史记录加载中…')).not.toBeInTheDocument()
    expect(screen.getByText('历史天气会话')).toBe(session)

    await act(async () => {
      resolveMessages([
        {
          id: 1,
          role: 'user',
          content: '历史问题',
          created_at: '2026-12-13T10:00:00Z',
        },
      ])
    })
    expect(await screen.findByText('历史问题')).toBeInTheDocument()
  })

  it('keeps loaded messages when the page is mounted again', async () => {
    const user = userEvent.setup()
    const firstPage = renderPage()

    await user.click(await screen.findByText('历史天气会话'))
    expect(await screen.findByText('历史回答')).toBeInTheDocument()
    expect(listChatMessages).toHaveBeenCalledOnce()

    firstPage.unmount()
    renderPage()

    expect(await screen.findByText('历史回答')).toBeInTheDocument()
    expect(listChatMessages).toHaveBeenCalledOnce()
  })

  it('reuses the backend session id when continuing a history conversation', async () => {
    const user = userEvent.setup()
    vi.mocked(streamChat).mockResolvedValue()
    renderPage()

    await user.click(await screen.findByText('历史天气会话'))
    await screen.findByText('历史回答')

    const input = screen.getByPlaceholderText('输入消息，Enter 发送')
    await user.type(input, '继续提问')
    await user.click(screen.getByRole('button', { name: '发送 ↑' }))

    await waitFor(() => expect(streamChat).toHaveBeenCalledOnce())
    expect(vi.mocked(streamChat).mock.calls[0][1]).toBe('sess_history')
    expect(vi.mocked(streamChat).mock.calls[0][3]).toBe('user_1')
  })
})

/** AI 助手对话页:左侧会话栏 + 主对话区 + 底部输入器(SPARK 风格)
 *
 * 对话状态走本地 chatStore(会话/消息暂存前端);后端 AI 对话接口接入后
 * 只需把 handleSend 里的占位回复替换为真实请求即可。
 */
import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useChatStore } from '@/store/chatStore'
import { useAuthStore } from '@/store/authStore'
import { answerQuestionStream, ChatRequestError, streamChat } from '@/services/chat'
import { createId } from '@/lib/id'
import { QuestionCard } from '@/pages/chat/QuestionCard'
import type { QuestionAnswer, QuestionState } from '@/types/question'
export function AssistantPage() {
  const {
    conversations,
    activeConversationId,
    createConversation,
    setActiveConversation,
    removeConversation,
    appendMessage,
    updateQuestion,
    setBackendSessionId,
  } = useChatStore()
  const { user, setUser } = useAuthStore()
  const navigate = useNavigate()

  const [input, setInput] = useState('')
  const [sending, setSending] = useState(false)
  const [toolHint, setToolHint] = useState('')
  const [sideOpen, setSideOpen] = useState(false)
  const [menuOpen, setMenuOpen] = useState(false)
  // 主题/语言:持久化到 localStorage,主题写入 <html data-theme> 驱动 CSS 变量
  const [theme, setTheme] = useState<'light' | 'dark'>(
    () => (localStorage.getItem('assistant_theme') as 'light' | 'dark') ?? 'light',
  )
  const [lang, setLang] = useState<'zh' | 'en'>(
    () => (localStorage.getItem('assistant_lang') as 'zh' | 'en') ?? 'zh',
  )
  const bottomRef = useRef<HTMLDivElement>(null)

  const active = conversations.find((c) => c.id === activeConversationId) ?? null
  const waitingQuestion = active?.messages.some((message) =>
    ['pending', 'failed'].includes(message.question?.status ?? ''),
  ) ?? false
  const composerLocked = sending || waitingQuestion

  // 未登录跳登录页
  useEffect(() => {
    if (!user) navigate('/login', { replace: true })
  }, [user, navigate])

  useEffect(() => {
    document.documentElement.dataset.theme = theme
    localStorage.setItem('assistant_theme', theme)
  }, [theme])

  useEffect(() => {
    localStorage.setItem('assistant_lang', lang)
  }, [lang])

  // 新消息自动滚到底
  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: 'smooth' })
  }, [active?.messages.length, sending])

  function handleNewChat() {
    createConversation()
    setSideOpen(false)
  }

  function handleLogout() {
    setUser(null)
    navigate('/login', { replace: true })
  }

  /** 把一条本地 assistant 消息绑定到 SSE:增量、工具、追问与完成状态。 */
  function buildStreamHandlers(conversationId: string, assistantId: string) {
    const appendDelta = (delta: string) => {
      const currentMessage = useChatStore
        .getState()
        .conversations.find((conversation) => conversation.id === conversationId)
        ?.messages.find((message) => message.id === assistantId)
      useChatStore.getState().updateMessage(conversationId, assistantId, {
        content: (currentMessage?.content ?? '') + delta,
      })
    }

    return {
      onStarted: ({ session_id }: { session_id: string }) => {
        setBackendSessionId(conversationId, session_id)
      },
      onDelta: appendDelta,
      onToolStarted: (info: { tool_name: string }) => {
        setToolHint(`正在调用工具 ${info.tool_name}…`)
      },
      onToolCompleted: () => setToolHint(''),
      onQuestion: ({ run_id, question }: { run_id: string; question: QuestionState['data'] }) => {
        setToolHint('')
        const questionState: QuestionState = {
          data: question,
          runId: run_id,
          status: 'pending',
          selectedValues: [],
          customText: '',
        }
        const current = useChatStore
          .getState()
          .conversations.find((conversation) => conversation.id === conversationId)
          ?.messages.find((message) => message.id === assistantId)

        if (current?.question) {
          // 续跑后再次提问:保留上一张已答卡片,另起一条助手消息承载新问题
          appendMessage(conversationId, {
            id: createId(),
            role: 'assistant',
            content: '',
            createdAt: new Date().toISOString(),
            status: 'completed',
            question: questionState,
          })
        } else {
          useChatStore.getState().updateMessage(conversationId, assistantId, {
            status: 'completed',
            question: questionState,
          })
        }
      },
      onError: ({ message }: { message: string }) => {
        useChatStore.getState().updateMessage(conversationId, assistantId, {
          status: 'error',
          error: message,
        })
      },
      onCompleted: () => {
        useChatStore.getState().updateMessage(conversationId, assistantId, {
          status: 'completed',
        })
      },
    }
  }

  async function handleSend(e: React.FormEvent) {
    e.preventDefault()
    const text = input.trim()
    if (text === '' || composerLocked) return

    const conversationId = activeConversationId ?? createConversation()
    const sessionId = useChatStore
      .getState()
      .conversations.find((conversation) => conversation.id === conversationId)
      ?.backendSessionId ?? ''
    setInput('')
    appendMessage(conversationId, {
      id: createId(),
      role: 'user',
      content: text,
      createdAt: new Date().toISOString(),
      status: 'completed',
    })

    // 流式对话:先建一条 assistant 消息,SSE 逐字增量写入
    setSending(true)
    setToolHint('')
    const assistantId = createId()
    appendMessage(conversationId, {
      id: assistantId,
      role: 'assistant',
      content: '',
      createdAt: new Date().toISOString(),
      status: 'streaming',
    })

    try {
      await streamChat(
        text,
        sessionId,
        buildStreamHandlers(conversationId, assistantId),
      )
    } catch {
      useChatStore
        .getState()
        .updateMessage(conversationId, assistantId, {
          status: 'error',
          error: '网络异常，请稍后重试',
        })
    } finally {
      setSending(false)
    }
  }

  /** 提交答案:先锁定原卡片,再新建一条 assistant 消息接收续跑结果。 */
  async function handleAnswer(
    conversationId: string,
    messageId: string,
    question: QuestionState,
    answer: QuestionAnswer,
  ) {
    if (sending || !['pending', 'failed'].includes(question.status)) return
    updateQuestion(conversationId, messageId, {
      status: 'submitting',
      error: undefined,
    })
    setSending(true)
    setToolHint('')

    const selectedLabels = answer.selected_values.map(
      (value) =>
        question.data.options.find((option) => option.value === value)?.label ?? value,
    )
    const answerText = answer.skipped
      ? '跳过问题'
      : [...selectedLabels, answer.custom_text].filter(Boolean).join('；')
    appendMessage(conversationId, {
      id: createId(),
      role: 'user',
      content: answerText,
      createdAt: new Date().toISOString(),
      status: 'completed',
    })

    const assistantId = createId()
    appendMessage(conversationId, {
      id: assistantId,
      role: 'assistant',
      content: '',
      createdAt: new Date().toISOString(),
      status: 'streaming',
    })

    try {
      await answerQuestionStream(
        question.data.question_id,
        answer,
        buildStreamHandlers(conversationId, assistantId),
      )
      const finalMessage = useChatStore
        .getState()
        .conversations.find((conversation) => conversation.id === conversationId)
        ?.messages.find((message) => message.id === assistantId)

      if (finalMessage?.status === 'error') {
        updateQuestion(conversationId, messageId, {
          status: 'expired',
          error: '答案已提交，但 Agent 续跑失败，请重新发起对话',
        })
        return
      }

      updateQuestion(conversationId, messageId, {
        status: answer.skipped ? 'skipped' : 'answered',
        selectedValues: answer.selected_values,
        customText: answer.custom_text,
        submittedAnswer: answer,
      })
      useChatStore.getState().updateMessage(conversationId, assistantId, {
        status: 'completed',
      })
    } catch (error) {
      const alreadyHandled =
        error instanceof ChatRequestError &&
        (error.status === 409 || error.status === 410 || error.status === 404)
      updateQuestion(conversationId, messageId, {
        status: alreadyHandled ? 'expired' : 'failed',
        error: error instanceof Error ? error.message : '提交失败，请重试',
      })
      useChatStore.getState().updateMessage(conversationId, assistantId, {
        status: 'error',
        error: '答案提交失败',
      })
    } finally {
      setSending(false)
    }
  }

  if (!user) return null

  return (
    <div className="as-root">
      {sideOpen && (
        <div className="as-mask" onClick={() => setSideOpen(false)} />
      )}

      {/* 左侧栏:新对话 + 会话列表 */}
      <aside className={`as-side${sideOpen ? ' as-side-open' : ''}`}>
        <button className="as-new" onClick={handleNewChat}>
          <span className="as-new-plus">💬</span>
          <span>新建对话</span>
        </button>
        <button className="as-new" onClick={() => navigate('/hub')}>
          <span className="as-new-plus">🤖</span>
          <span>能力中心</span>
        </button>

        <div className="as-side-head">
          <span className="as-side-title">历史会话</span>
        </div>

        <div className="as-session-scroll">
          {conversations.length === 0 && (
            <div className="as-session-empty">暂无历史会话</div>
          )}
          {conversations.map((s) => (
            <div
              key={s.id}
              className={`as-session${s.id === activeConversationId ? ' as-session-active' : ''}`}
              onClick={() => {
                setActiveConversation(s.id)
                setSideOpen(false)
              }}
            >
              <span className="as-session-title">{s.title}</span>
              <span
                className="as-session-del"
                onClick={(e) => {
                  e.stopPropagation()
                  removeConversation(s.id)
                }}
              >
                ×
              </span>
            </div>
          ))}
        </div>

        <div className="as-side-foot">
          {/* 点击用户卡片弹出菜单(Trae 风格):账户/消息/语言/主题/设置 + 退出登录 */}
          {menuOpen && (
            <div className="as-menu-mask" onClick={() => setMenuOpen(false)} />
          )}
          <div className={`as-menu${menuOpen ? ' as-menu-open' : ''}`}>
            <div className="as-menu-header">
              <span className="as-avatar">{user?.email.charAt(0).toUpperCase()}</span>
              <span className="as-user-email">{user?.email}</span>
              <span className="as-plan-badge">Pro</span>
            </div>

            <button className="as-menu-item" onClick={() => { setMenuOpen(false); navigate('/account') }}>
              <span className="as-menu-icon">👤</span>
              <span>我的账户</span>
              <span className="as-menu-arrow">›</span>
            </button>
            <button className="as-menu-item" onClick={() => setMenuOpen(false)}>
              <span className="as-menu-icon">🔔</span>
              <span>消息</span>
              <span className="as-menu-dot">1</span>
            </button>

            <div className="as-menu-divider" />

            <button
              className="as-menu-item"
              onClick={() => setLang(lang === 'zh' ? 'en' : 'zh')}
            >
              <span className="as-menu-icon">🌐</span>
              <span>语言</span>
              <span className="as-menu-value">{lang === 'zh' ? '简体中文' : 'English'}</span>
              <span className="as-menu-arrow">›</span>
            </button>
            <button
              className="as-menu-item"
              onClick={() => setTheme(theme === 'light' ? 'dark' : 'light')}
            >
              <span className="as-menu-icon">{theme === 'light' ? '☀️' : '🌙'}</span>
              <span>主题</span>
              <span className="as-menu-value">{theme === 'light' ? '亮色' : '暗色'}</span>
              <span className="as-menu-arrow">›</span>
            </button>
            <button className="as-menu-item" onClick={() => { setMenuOpen(false); navigate('/account') }}>
              <span className="as-menu-icon">⚙️</span>
              <span>设置</span>
              <span className="as-menu-arrow">›</span>
            </button>

            <div className="as-menu-divider" />

            <button className="as-menu-logout" onClick={handleLogout}>
              <span className="as-logout-icon">⏻</span>
              <span>退出登录</span>
            </button>
          </div>

          <button className="as-user" onClick={() => setMenuOpen(!menuOpen)}>
            <span className="as-avatar">{user?.email.charAt(0).toUpperCase()}</span>
            <span className="as-user-email">{user?.email}</span>
            <span className="as-plan-badge">Pro</span>
          </button>
        </div>
      </aside>

      {/* 主对话区 */}
      <main className="as-main">
        <header className="as-header">
          <button
            className="as-burger"
            onClick={() => setSideOpen(true)}
            aria-label="打开会话列表"
          >
            ☰
          </button>
          <span className="as-header-title">AI 助手</span>
        </header>

        <div className="as-scroll">
          <div className="as-content">
            {!active || active.messages.length === 0 ? (
              <div className="as-empty">
                <div className="as-empty-title-row">
                  <span className="as-empty-spark">✦</span>
                  <span className="as-empty-title">问问你的 Agent 助手</span>
                </div>
                <div className="as-empty-sub">
                  对话、数据分析、任务执行与定时调度。它随时待命，只等你开口。
                </div>
              </div>
            ) : (
              active.messages.map((m) => {
                // 思考状态直接挂在当前 assistant 消息内，避免额外出现第二个头像
                const showThinking =
                  m.role === 'assistant' &&
                  m.status === 'streaming' &&
                  !m.content &&
                  !m.question
                const showBubble =
                  m.role === 'user' ||
                  Boolean(m.content) ||
                  Boolean(m.error) ||
                  showThinking

                if (!showBubble && !m.question) return null

                return (
                  <div
                    key={m.id}
                    className={`as-msg${m.role === 'user' ? ' as-msg-user' : ''}`}
                  >
                    {/* assistant 左侧机器人头像;user 不显示 */}
                    {m.role === 'assistant' && (
                      <span className="as-bot-avatar" aria-label="AI 助手">
                        🤖
                      </span>
                    )}
                    <div className="as-msg-body">
                      {showBubble && (
                        <div
                          className={`as-bubble${m.role === 'user' ? ' as-bubble-user' : ''}${showThinking ? ' as-thinking' : ''}`}
                        >
                          {showThinking
                            ? toolHint || 'AI 思考中…'
                            : m.content || m.error || ''}
                        </div>
                      )}
                      {m.question && (
                        <QuestionCard
                          question={m.question}
                          disabled={sending}
                          onChange={(patch) => {
                            updateQuestion(active.id, m.id, patch)
                          }}
                          onSubmit={(answer) =>
                            handleAnswer(active.id, m.id, m.question!, answer)
                          }
                        />
                      )}
                    </div>
                  </div>
                )
              })
            )}

            <div ref={bottomRef} />
          </div>
        </div>

        <form className="as-composer" onSubmit={handleSend}>
          <input
            className="as-composer-input"
            value={input}
            onChange={(e) => setInput(e.target.value)}
            placeholder={waitingQuestion ? '请先在上方问题卡片中作答' : '输入消息，Enter 发送'}
            disabled={composerLocked}
          />
          <button
            className="as-composer-send"
            type="submit"
            disabled={composerLocked || input.trim() === ''}
          >
            发送 ↑
          </button>
        </form>
      </main>
    </div>
  )
}

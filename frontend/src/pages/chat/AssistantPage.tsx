/** AI 助手对话页:左侧会话栏 + 主对话区 + 底部输入器(SPARK 风格)
 *
 * 会话列表与历史消息从后端加载；当前对话的流式状态保存在本地 chatStore。
 */
import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { StickToBottom } from 'use-stick-to-bottom'
import { useChatStore } from '@/store/chatStore'
import { listLLMKeys } from '@/services/llmKey'
import type { LLMKeyItem } from '@/types/llmKey'
import { useAuthStore } from '@/store/authStore'
import { signOut } from '@/services/auth'
import {
  answerQuestionStream,
  ChatRequestError,
  deleteChatSession,
  deleteChatSessionsBatch,
  listChatMessages,
  listChatSessions,
  streamChat,
} from '@/services/chat'
import { createId } from '@/lib/id'
import {
  bindAgentKnowledgeBases,
  bindSessionKnowledgeBases,
  listAgentKnowledgeBases,
  listKnowledgeBases,
  listSessionKnowledgeBases,
} from '@/services/knowledge'
import { CitationList } from '@/pages/chat/CitationList'
import { QuestionCard } from '@/pages/chat/QuestionCard'
import { VersionBadge } from '@/components/VersionBadge'
import { MarkdownContent } from '@/components/MarkdownContent'
import { Logo } from '@/components/Logo'
import type { ChatCitation } from '@/types/chat'
import type { KnowledgeBase } from '@/types/knowledge'
import type { QuestionAnswer, QuestionState } from '@/types/question'
import {
  MessageSquarePlus,
  Bot,
  History,
  Trash2,
  CheckSquare,
  Square,
  X,
  Send,
  Settings,
  User,
  LogOut,
  Sun,
  Moon,
  Globe,
  Book,
  MoreVertical,
} from 'lucide-react'
export function AssistantPage() {
  const {
    conversations,
    activeConversationId,
    createConversation,
    setActiveConversation,
    removeConversation,
    removeConversations,
    appendMessage,
    updateQuestion,
    setBackendSessionId,
    setConversationKnowledgeBases,
    replaceConversationsFromBackend,
    setConversationMessages,
    markConversationHistoryLoaded,
  } = useChatStore()
  const { user } = useAuthStore()
  const navigate = useNavigate()

  const [input, setInput] = useState('')
  const [sending, setSending] = useState(false)
  const [toolHint, setToolHint] = useState('')
  const [sessionsLoading, setSessionsLoading] = useState(Boolean(user?.id))
  const [sessionsError, setSessionsError] = useState('')
  const [historyLoading, setHistoryLoading] = useState(false)
  const [historyError, setHistoryError] = useState('')
  const [scrollSettled, setScrollSettled] = useState(false)
  const [previousConversationId, setPreviousConversationId] = useState(
    activeConversationId,
  )
  const [sideOpen, setSideOpen] = useState(false)
  const [menuOpen, setMenuOpen] = useState(false)
  const [kbPickerOpen, setKbPickerOpen] = useState(false)
  const [knowledgeBases, setKnowledgeBases] = useState<KnowledgeBase[]>([])
  const [newChatKbIds, setNewChatKbIds] = useState<number[]>([])
  const [newChatBindingLoaded, setNewChatBindingLoaded] = useState(false)
  const [draftKbIds, setDraftKbIds] = useState<number[]>([])
  const [kbSaving, setKbSaving] = useState(false)
  const [kbNotice, setKbNotice] = useState('')
  // 批量删除状态
  const [batchMode, setBatchMode] = useState(false)
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set())
  const [deleting, setDeleting] = useState(false)
  // 主题/语言:持久化到 localStorage,主题写入 <html data-theme> 驱动 CSS 变量
  const [theme, setTheme] = useState<'light' | 'dark'>(
    () => (localStorage.getItem('assistant_theme') as 'light' | 'dark') ?? 'light',
  )
  const [lang, setLang] = useState<'zh' | 'en'>(
    () => (localStorage.getItem('assistant_lang') as 'zh' | 'en') ?? 'zh',
  )
  const historyRequestRef = useRef(0)

  const active = conversations.find((c) => c.id === activeConversationId) ?? null
  const selectedKbIds = active
    ? (active.knowledgeBaseIds ?? [])
    : newChatKbIds
  const kbSelectionReady = active
    ? (active.knowledgeBindingLoaded ?? false)
    : newChatBindingLoaded
  const [providerKeys, setProviderKeys] = useState<LLMKeyItem[]>([])
  const [providerKeyId, setProviderKeyId] = useState<number | undefined>(undefined)

  useEffect(() => {
    let cancelled = false
    listLLMKeys()
      .then((result) => {
        if (!cancelled) setProviderKeys(result.items)
      })
      .catch(() => {
        // 端点列表加载失败不影响默认对话
      })
    return () => {
      cancelled = true
    }
  }, [])
  if (activeConversationId !== previousConversationId) {
    setPreviousConversationId(activeConversationId)
    setScrollSettled(false)
  }
  const messagesReady = (active?.messages.length ?? 0) > 0 || !historyLoading
  const hideForScroll = messagesReady && !scrollSettled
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

  // 登录后从后端恢复会话列表；本地刚创建的会话会被保留。
  useEffect(() => {
    if (!user?.id) return
    let cancelled = false

    async function loadSessions() {
      setSessionsLoading(true)
      setSessionsError('')
      try {
        const sessions = await listChatSessions(user!.id)
        if (!cancelled) replaceConversationsFromBackend(sessions)
      } catch (error) {
        if (!cancelled) {
          setSessionsError(error instanceof Error ? error.message : '历史会话加载失败')
        }
      } finally {
        if (!cancelled) setSessionsLoading(false)
      }
    }

    void loadSessions()
    return () => {
      cancelled = true
    }
  }, [user?.id, replaceConversationsFromBackend])

  useEffect(() => {
    if (!user?.id) return
    void listKnowledgeBases(user.id).then(setKnowledgeBases).catch(() => undefined)
  }, [user?.id])

  // 尚无本地会话时，为首条消息预载 Agent 默认绑定。
  useEffect(() => {
    if (active || newChatBindingLoaded || !user?.id) return
    void listAgentKnowledgeBases(user.id, 'llm')
      .then((ids) => {
        setNewChatKbIds(ids)
        setNewChatBindingLoaded(true)
      })
      .catch(() => setNewChatBindingLoaded(true))
  }, [active, newChatBindingLoaded, user?.id])

  // 每个本地会话独立保存绑定；历史会话只在首次打开时读取一次。
  useEffect(() => {
    if (!active || active.knowledgeBindingLoaded || !user?.id) return
    const conversationId = active.id
    const sessionId = active.backendSessionId
    const load = sessionId
      ? listSessionKnowledgeBases(user.id, sessionId)
      : listAgentKnowledgeBases(user.id, 'llm')
    void load
      .then((ids) => setConversationKnowledgeBases(conversationId, ids))
      .catch(() => setConversationKnowledgeBases(conversationId, []))
  }, [
    active?.id,
    active?.backendSessionId,
    active?.knowledgeBindingLoaded,
    user?.id,
    setConversationKnowledgeBases,
  ])

  function openKnowledgePicker() {
    setDraftKbIds(selectedKbIds)
    setKbNotice('')
    setKbPickerOpen((open) => !open)
  }

  function toggleKbSelection(kbId: number) {
    setDraftKbIds((ids) => ids.includes(kbId)
      ? ids.filter((id) => id !== kbId)
      : [...ids, kbId])
  }

  async function saveKnowledgeBinding(asAgentDefault = false) {
    if (!user?.id) return
    const sessionId = active?.backendSessionId ?? ''
    if (!asAgentDefault && !sessionId) {
      if (activeConversationId) {
        setConversationKnowledgeBases(activeConversationId, draftKbIds)
      } else {
        setNewChatKbIds(draftKbIds)
      }
      setKbPickerOpen(false)
      return
    }
    setKbSaving(true)
    setKbNotice('')
    try {
      const ids = asAgentDefault
        ? await bindAgentKnowledgeBases(user.id, 'llm', draftKbIds)
        : await bindSessionKnowledgeBases(user.id, sessionId, draftKbIds)
      if (!asAgentDefault && activeConversationId) {
        setConversationKnowledgeBases(activeConversationId, ids)
      }
      setDraftKbIds(ids)
      setKbNotice(asAgentDefault ? '已保存为 Agent 默认知识库' : '当前会话知识库已更新')
      if (!asAgentDefault) setKbPickerOpen(false)
    } catch (error) {
      setKbNotice(error instanceof Error ? error.message : '保存失败')
    } finally {
      setKbSaving(false)
    }
  }

  // 首帧先完成会话切换后的贴底，再显示消息，避免从旧会话位置平滑滚动。
  useEffect(() => {
    if (scrollSettled || !messagesReady) return
    const raf = requestAnimationFrame(() => setScrollSettled(true))
    return () => cancelAnimationFrame(raf)
  }, [scrollSettled, messagesReady, activeConversationId])

  function handleNewChat() {
    historyRequestRef.current += 1
    const conversationId = createConversation()
    setConversationKnowledgeBases(conversationId, newChatKbIds)
    setHistoryLoading(false)
    setHistoryError('')
    setSideOpen(false)
  }

  // 切换批量删除模式
  function toggleBatchMode() {
    setBatchMode(!batchMode)
    setSelectedIds(new Set())
  }

  // 切换单个会话选择
  function toggleSelectSession(sessionId: string) {
    setSelectedIds((prev) => {
      const next = new Set(prev)
      if (next.has(sessionId)) {
        next.delete(sessionId)
      } else {
        next.add(sessionId)
      }
      return next
    })
  }

  // 全选/取消全选
  function toggleSelectAll() {
    if (selectedIds.size === conversations.length) {
      setSelectedIds(new Set())
    } else {
      setSelectedIds(new Set(conversations.map((c) => c.id)))
    }
  }

  // 删除单个会话
  async function handleDeleteSession(sessionId: string) {
    if (!user?.id) return
    if (!confirm('确认删除此会话？')) return

    const conversation = conversations.find((c) => c.id === sessionId)
    const backendSessionId = conversation?.backendSessionId

    // 立即从本地移除
    removeConversation(sessionId)

    // 如果有后端ID，同步删除
    if (backendSessionId) {
      try {
        await deleteChatSession(backendSessionId, user.id)
      } catch (error) {
        console.error('删除会话失败:', error)
      }
    }
  }

  // 批量删除选中的会话
  async function handleBatchDelete() {
    if (!user?.id || selectedIds.size === 0) return
    if (!confirm(`确认删除选中的 ${selectedIds.size} 个会话？`)) return

    setDeleting(true)
    try {
      const idsToDelete = Array.from(selectedIds)
      const backendIds = idsToDelete
        .map((id) => conversations.find((c) => c.id === id)?.backendSessionId)
        .filter((id): id is string => Boolean(id))

      // 立即从本地移除
      removeConversations(idsToDelete)

      // 如果有后端ID，同步删除
      if (backendIds.length > 0) {
        await deleteChatSessionsBatch(backendIds, user.id)
      }

      setSelectedIds(new Set())
      setBatchMode(false)
    } catch (error) {
      console.error('批量删除失败:', error)
      alert(error instanceof Error ? error.message : '批量删除失败')
    } finally {
      setDeleting(false)
    }
  }

  // 一键清空所有会话
  async function handleClearAll() {
    if (!user?.id || conversations.length === 0) return
    if (!confirm(`确认删除全部 ${conversations.length} 个会话？此操作不可恢复！`)) return

    setDeleting(true)
    try {
      const backendIds = conversations
        .map((c) => c.backendSessionId)
        .filter((id): id is string => Boolean(id))

      // 立即从本地移除
      removeConversations(conversations.map((c) => c.id))

      // 如果有后端ID，同步删除
      if (backendIds.length > 0) {
        await deleteChatSessionsBatch(backendIds, user.id)
      }

      setBatchMode(false)
      setSelectedIds(new Set())
    } catch (error) {
      console.error('清空会话失败:', error)
      alert(error instanceof Error ? error.message : '清空失败')
    } finally {
      setDeleting(false)
    }
  }

  /** 首次打开后端会话时加载消息；已加载或已开始新对话的会话不覆盖。 */
  async function openConversation(conversationId: string) {
    const requestId = ++historyRequestRef.current
    setActiveConversation(conversationId)
    setSideOpen(false)
    setHistoryLoading(false)
    setHistoryError('')

    const conversation = useChatStore
      .getState()
      .conversations.find((item) => item.id === conversationId)
    const sessionId = conversation?.backendSessionId
    if (!sessionId || conversation?.historyLoaded || !user?.id) return

    setHistoryLoading(true)
    try {
      const messages = await listChatMessages(sessionId, user.id)
      if (requestId !== historyRequestRef.current) return

      const latest = useChatStore
        .getState()
        .conversations.find((item) => item.id === conversationId)
      // 请求期间用户已经发送消息时，不使用旧快照覆盖当前对话。
      if (!latest || latest.messages.length > 0) {
        markConversationHistoryLoaded(conversationId)
        return
      }

      setConversationMessages(
        conversationId,
        messages.map((message) => ({
          id: `history-${message.id}`,
          role: message.role,
          content: message.content,
          createdAt: message.created_at,
          status: 'completed',
          citations: message.citations ?? [],
        })),
      )
    } catch (error) {
      if (requestId === historyRequestRef.current) {
        setHistoryError(error instanceof Error ? error.message : '历史消息加载失败')
      }
    } finally {
      if (requestId === historyRequestRef.current) setHistoryLoading(false)
    }
  }

  async function handleLogout() {
    await signOut()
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
      onCompleted: ({ citations }: { citations?: ChatCitation[] }) => {
        useChatStore.getState().updateMessage(conversationId, assistantId, {
          status: 'completed',
          citations: citations ?? [],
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
        user?.id ?? '',
        kbSelectionReady ? selectedKbIds : undefined,
        providerKeyId,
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
          <MessageSquarePlus size={18} className="as-new-plus" />
          <span>新建对话</span>
        </button>
        <button className="as-new" onClick={() => navigate('/hub')}>
          <Bot size={18} className="as-new-plus" />
          <span>能力中心</span>
        </button>

        <div className="as-side-head">
          <span className="as-side-title">
            <History size={12} style={{ display: 'inline-block', marginRight: '6px' }} />
            历史会话
          </span>
          {conversations.length > 0 && (
            <div className="as-side-actions">
              {batchMode ? (
                <>
                  <button
                    className="as-action-btn"
                    onClick={toggleSelectAll}
                    title={selectedIds.size === conversations.length ? '取消全选' : '全选'}
                  >
                    {selectedIds.size === conversations.length ? (
                      <CheckSquare size={12} style={{ marginRight: '4px' }} />
                    ) : (
                      <Square size={12} style={{ marginRight: '4px' }} />
                    )}
                    {selectedIds.size === conversations.length ? '取消' : '全选'}
                  </button>
                  <button
                    className="as-action-btn as-action-delete"
                    onClick={handleBatchDelete}
                    disabled={selectedIds.size === 0 || deleting}
                  >
                    <Trash2 size={12} style={{ marginRight: '4px' }} />
                    {deleting ? '删除中...' : `删除(${selectedIds.size})`}
                  </button>
                  <button
                    className="as-action-btn"
                    onClick={toggleBatchMode}
                  >
                    <X size={12} style={{ marginRight: '4px' }} />
                    取消
                  </button>
                </>
              ) : (
                <>
                  <button
                    className="as-action-btn"
                    onClick={toggleBatchMode}
                    title="批量管理"
                  >
                    <CheckSquare size={12} style={{ marginRight: '4px' }} />
                    管理
                  </button>
                  <button
                    className="as-action-btn as-action-clear"
                    onClick={handleClearAll}
                    disabled={deleting}
                    title="清空全部"
                  >
                    <Trash2 size={12} style={{ marginRight: '4px' }} />
                    清空
                  </button>
                </>
              )}
            </div>
          )}
        </div>

        <div className="as-session-scroll">
          {sessionsLoading && conversations.length === 0 && (
            <div className="as-session-empty">历史记录加载中…</div>
          )}
          {sessionsError && conversations.length === 0 && (
            <div className="as-session-empty">{sessionsError}</div>
          )}
          {!sessionsLoading && !sessionsError && conversations.length === 0 && (
            <div className="as-session-empty">暂无历史会话</div>
          )}
          {conversations.map((s) => (
            <div
              key={s.id}
              className={`as-session${s.id === activeConversationId ? ' as-session-active' : ''}${batchMode ? ' as-session-batch' : ''}`}
              onClick={() => {
                if (batchMode) {
                  toggleSelectSession(s.id)
                } else {
                  void openConversation(s.id)
                }
              }}
            >
              {batchMode && (
                <input
                  type="checkbox"
                  className="as-session-checkbox"
                  checked={selectedIds.has(s.id)}
                  onChange={() => toggleSelectSession(s.id)}
                  onClick={(e) => e.stopPropagation()}
                />
              )}
              <span className="as-session-title">{s.title}</span>
              {!batchMode && (
                <button
                  className="as-session-del"
                  onClick={(e) => {
                    e.stopPropagation()
                    void handleDeleteSession(s.id)
                  }}
                  title="删除会话"
                >
                  <X size={16} />
                </button>
              )}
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
              <span className="as-avatar">
                <User size={16} />
              </span>
              <span className="as-user-email">{user?.email}</span>
              <span className="as-plan-badge">Pro</span>
            </div>

            <button className="as-menu-item" onClick={() => { setMenuOpen(false); navigate('/account') }}>
              <User size={16} className="as-menu-icon" />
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
              <Globe size={16} className="as-menu-icon" />
              <span>语言</span>
              <span className="as-menu-value">{lang === 'zh' ? '简体中文' : 'English'}</span>
              <span className="as-menu-arrow">›</span>
            </button>
            <button
              className="as-menu-item"
              onClick={() => setTheme(theme === 'light' ? 'dark' : 'light')}
            >
              {theme === 'light' ? (
                <Sun size={16} className="as-menu-icon" />
              ) : (
                <Moon size={16} className="as-menu-icon" />
              )}
              <span>主题</span>
              <span className="as-menu-value">{theme === 'light' ? '亮色' : '暗色'}</span>
              <span className="as-menu-arrow">›</span>
            </button>
            <button className="as-menu-item" onClick={() => { setMenuOpen(false); navigate('/account') }}>
              <Settings size={16} className="as-menu-icon" />
              <span>设置</span>
              <span className="as-menu-arrow">›</span>
            </button>

            <div className="as-menu-divider" />

            <button className="as-menu-logout" onClick={handleLogout}>
              <LogOut size={16} className="as-logout-icon" />
              <span>退出登录</span>
            </button>
          </div>

          <button className="as-user" onClick={() => setMenuOpen(!menuOpen)}>
            <span className="as-avatar">
              <User size={16} />
            </span>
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
            <MoreVertical size={20} />
          </button>
          <Logo size={24} showText={true} />
          <VersionBadge />
          <div className="as-kb-picker">
            <button className="as-kb-button" type="button" onClick={openKnowledgePicker}>
              <Book size={14} style={{ marginRight: '4px' }} />
              知识库 {selectedKbIds.length > 0 ? `(${selectedKbIds.length})` : ''}
            </button>
            {kbPickerOpen && (
              <div className="as-kb-popover">
                <div className="as-kb-popover-title">当前会话可检索的知识库（可多选）</div>
                <div className="as-kb-options">
                  {knowledgeBases.length === 0 && (
                    <div className="as-kb-empty">还没有可用知识库，请先到知识库页面创建或上传。</div>
                  )}
                  {knowledgeBases.map((kb) => (
                    <label key={kb.id} className="as-kb-option">
                      <input
                        type="checkbox"
                        checked={draftKbIds.includes(kb.id)}
                        onChange={() => toggleKbSelection(kb.id)}
                      />
                      <span>{kb.name}</span>
                      <small>
                        {!kb.enabled ? '已停用' : kb.visibility === 'public' ? '公开' : '私有'}
                        {!kb.is_owner ? ' · 只读' : ''}
                      </small>
                    </label>
                  ))}
                </div>
                {kbNotice && <div className="as-kb-notice">{kbNotice}</div>}
                <div className="as-kb-actions">
                  <button
                    type="button"
                    className="as-kb-secondary"
                    disabled={kbSaving}
                    onClick={() => void saveKnowledgeBinding(true)}
                  >
                    存为 Agent 默认
                  </button>
                  <button
                    type="button"
                    className="as-kb-primary"
                    disabled={kbSaving}
                    onClick={() => void saveKnowledgeBinding(false)}
                  >
                    {kbSaving ? '保存中…' : '应用到当前会话'}
                  </button>
                </div>
              </div>
            )}
          </div>
        </header>

        <StickToBottom
          key={activeConversationId ?? 'new'}
          initial="instant"
          resize="instant"
          className={`as-scroll${hideForScroll ? ' as-scroll-settling' : ''}`}
        >
          <StickToBottom.Content
            className="as-content"
            scrollClassName="as-scroll-viewport"
          >
            {!active || active.messages.length === 0 ? (
              <div className="as-empty">
                <div className="as-empty-title-row">
                  <span className="as-empty-spark">✦</span>
                  <span className="as-empty-title">问问你的 Agent 助手</span>
                </div>
                <div className="as-empty-sub">
                  {historyError
                    ? historyError
                    : historyLoading
                      ? '正在加载历史消息…'
                      : '对话、数据分析、任务执行与定时调度。它随时待命，只等你开口。'}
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
                    {/* assistant 左侧猫头鹰头像;user 不显示 */}
                    {m.role === 'assistant' && (
                      <div className="as-bot-avatar" aria-label="Wise">
                        <img src="/favicon.svg" alt="Wise" style={{ width: '20px', height: '20px' }} />
                      </div>
                    )}
                    <div className="as-msg-body">
                      {showBubble && (
                        <div
                          className={`as-bubble${m.role === 'user' ? ' as-bubble-user' : ''}${showThinking ? ' as-thinking' : ''}`}
                        >
                          {showThinking ? (
                            toolHint || 'AI 思考中…'
                          ) : m.role === 'assistant' && m.content ? (
                            <MarkdownContent content={m.content} />
                          ) : (
                            m.content || m.error || ''
                          )}
                        </div>
                      )}
                      {m.role === 'assistant' && m.status === 'completed' && Boolean(m.content) && (
                        <CitationList citations={m.citations} />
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
          </StickToBottom.Content>
        </StickToBottom>

        <form className="as-composer" onSubmit={handleSend}>
          {providerKeys.length > 0 && (
            <select
              className="as-model-select"
              value={providerKeyId ?? ''}
              onChange={(e) => setProviderKeyId(e.target.value === '' ? undefined : Number(e.target.value))}
              title="选择模型服务"
            >
              <option value="">默认模型</option>
              {providerKeys.map((key) => (
                <option key={key.id} value={key.id}>
                  {key.name}（{key.model}）
                </option>
              ))}
            </select>
          )}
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
            aria-label="发送"
            title="发送消息"
          >
            <Send size={18} />
          </button>
        </form>
      </main>
    </div>
  )
}

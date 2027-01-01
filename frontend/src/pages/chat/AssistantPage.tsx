/** AI 助手对话页:左侧会话栏 + 主对话区 + 底部输入器(SPARK 风格)
 *
 * 会话列表与历史消息从后端加载；当前对话的流式状态保存在本地 chatStore。
 */
import { useEffect, useRef, useState } from 'react'
import Popup from 'antd-mobile/es/components/popup'
import { useMobile } from '@/lib/useMobile'
import { useNavigate } from 'react-router-dom'
import { StickToBottom } from 'use-stick-to-bottom'
import { useChatStore } from '@/store/chatStore'
import { listLLMKeys } from '@/services/llmKey'
import { listEnabledModels } from '@/services/models'
import { getUserConfig } from '@/services/auth'
import type { LLMKeyItem } from '@/types/llmKey'
import type { EnabledModelItem } from '@/types/models'
import type { UserConfig } from '@/types/user'
import { useAuthStore } from '@/store/authStore'
import { AccountMenu } from '@/components/AccountMenu'
import { useLanguage } from '@/services/preferences'
import {
  deleteChatSession,
  deleteChatSessionsBatch,
  listChatMessages,
  listChatSessions,
} from '@/services/chat'
import {
  bindAgentKnowledgeBases,
  bindSessionKnowledgeBases,
  listAgentKnowledgeBases,
  listKnowledgeBases,
  listSessionKnowledgeBases,
} from '@/services/knowledge'
import { CitationList } from '@/pages/chat/CitationList'
import { ChatComposer } from './ChatComposer'
import { VersionBadge } from '@/components/VersionBadge'
import { MarkdownContent } from '@/components/MarkdownContent'
import { Logo } from '@/components/Logo'
import type { KnowledgeBase } from '@/types/knowledge'
import {
  MessageSquarePlus,
  Bot,
  History,
  Trash2,
  CheckSquare,
  Square,
  X,
  Book,
  MoreVertical,
} from 'lucide-react'
// 空会话示例提示：点击直接填入输入框，降低新用户上手成本。
const SUGGESTED_PROMPTS = [
  { zh: '总结知识库里的重点内容', en: 'Summarize key points from my knowledge base' },
  { zh: '对比两款产品的差异', en: 'Compare two products' },
  { zh: '帮我写一份周报初稿', en: 'Draft a weekly report for me' },
  { zh: '创建一个定时任务', en: 'Create a scheduled task' },
]

export function AssistantPage() {
  const {
    conversations,
    activeConversationId,
    createConversation,
    setActiveConversation,
    patchConversation,
    removeConversation,
    removeConversations,
    setConversationKnowledgeBases,
    replaceConversationsFromBackend,
    setConversationMessages,
    markConversationHistoryLoaded,
  } = useChatStore()
  const { user } = useAuthStore()
  const navigate = useNavigate()
  const t = useLanguage()

  const [sessionsLoading, setSessionsLoading] = useState(Boolean(user?.id))
  const [sessionsError, setSessionsError] = useState('')
  const [historyLoading, setHistoryLoading] = useState(false)
  const [historyError, setHistoryError] = useState('')
  const [scrollSettled, setScrollSettled] = useState(false)
  const [previousConversationId, setPreviousConversationId] = useState(
    activeConversationId,
  )
  const mobile = useMobile()
  const [sideOpen, setSideOpen] = useState(false)
  const burgerRef = useRef<HTMLButtonElement>(null)
  const closeRef = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    if (!mobile) setSideOpen(false)
  }, [mobile])

  // Escape 键关闭抽屉
  useEffect(() => {
    if (!mobile || !sideOpen) return
    function handleEscape(e: KeyboardEvent) {
      if (e.key === 'Escape') {
        setSideOpen(false)
      }
    }
    document.addEventListener('keydown', handleEscape)
    return () => document.removeEventListener('keydown', handleEscape)
  }, [mobile, sideOpen])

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
  const historyRequestRef = useRef(0)

  const active = conversations.find((c) => c.id === activeConversationId) ?? null
  const selectedKbIds = active
    ? (active.knowledgeBaseIds ?? [])
    : newChatKbIds
  const kbSelectionReady = active
    ? (active.knowledgeBindingLoaded ?? false)
    : newChatBindingLoaded
  const [providerKeys, setProviderKeys] = useState<LLMKeyItem[]>([])
  const [modelOverride, setModelOverride] = useState<number | null>(null)
  const [enabledModels, setEnabledModels] = useState<EnabledModelItem[]>([])
  const [modelConfigOverride, setModelConfigOverride] = useState<number | null>(null)
  const [defaultModel, setDefaultModel] = useState<UserConfig['default_model'] | null>(null)
  const preferredModel = modelOverride ?? user?.default_model_id ?? 0
  const providerKeyId = providerKeys.some((key) => key.id === preferredModel) ? preferredModel : undefined

  useEffect(() => {
    let cancelled = false
    listLLMKeys()
      .then((result) => {
        if (!cancelled) setProviderKeys(result.items)
      })
      .catch(() => {
        // 端点列表加载失败不影响默认对话
      })
    listEnabledModels()
      .then((result) => {
        if (!cancelled) setEnabledModels(result.items)
      })
      .catch(() => {
        // 模型条目加载失败不影响默认对话
      })
    getUserConfig()
      .then((config) => {
        if (!cancelled) setDefaultModel(config.default_model ?? null)
      })
      .catch(() => {
        // 默认模型信息加载失败不影响默认对话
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
  // 未登录跳登录页
  useEffect(() => {
    if (!user) navigate('/login', { replace: true })
  }, [user, navigate])

  const userId = user?.id
  // 登录后从后端恢复会话列表；本地刚创建的会话会被保留。
  useEffect(() => {
    if (!userId) return
    let cancelled = false

    async function loadSessions(id: string) {
      setSessionsLoading(true)
      setSessionsError('')
      try {
        const sessions = await listChatSessions(id)
        if (!cancelled) replaceConversationsFromBackend(sessions)
      } catch (error) {
        if (!cancelled) {
          setSessionsError(error instanceof Error ? error.message : '历史会话加载失败')
        }
      } finally {
        if (!cancelled) setSessionsLoading(false)
      }
    }

    void loadSessions(userId)
    return () => {
      cancelled = true
    }
  }, [userId, replaceConversationsFromBackend])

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
      .catch(() => setKbNotice('无法读取默认知识库，将沿用服务端配置'))
  }, [active, newChatBindingLoaded, user?.id])

  // 每个本地会话独立保存绑定；历史会话只在首次打开时读取一次。
  const conversationId = active?.id
  const sessionId = active?.backendSessionId
  const bindingLoaded = active?.knowledgeBindingLoaded
  useEffect(() => {
    if (!conversationId || bindingLoaded || !userId) return
    let cancelled = false
    const load = sessionId
      ? listSessionKnowledgeBases(userId, sessionId)
      : listAgentKnowledgeBases(userId, 'llm')
    void load.then((ids) => {
      if (!cancelled) setConversationKnowledgeBases(conversationId, ids)
    }).catch(() => {
      if (!cancelled) setKbNotice('无法读取会话知识库，将沿用服务端配置')
    })
    return () => { cancelled = true }
  }, [conversationId, sessionId, bindingLoaded, userId, setConversationKnowledgeBases])

  function openKnowledgePicker() {
    setDraftKbIds(selectedKbIds)
    if (kbSelectionReady) setKbNotice('')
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
        setNewChatBindingLoaded(true)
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

  if (!user) return null

  const sidebar = (
      <aside className="as-side">
        {mobile && (
          <button
            ref={closeRef}
            className="as-side-close"
            onClick={() => setSideOpen(false)}
            aria-label={t('关闭侧栏', 'Close sidebar')}
          >
            <X size={20} />
          </button>
        )}
        <button className="as-new" onClick={handleNewChat}>
          <MessageSquarePlus size={18} className="as-new-plus" />
          <span>{t('新建对话', 'New chat')}</span>
        </button>
        <button className="as-new" onClick={() => navigate('/hub')}>
          <Bot size={18} className="as-new-plus" />
          <span>{t('能力中心', 'Capabilities')}</span>
        </button>

        <div className="as-side-head">
          <span className="as-side-title">
            <History size={12} style={{ display: 'inline-block', marginRight: '6px' }} />
            {t('历史会话', 'History')}
          </span>
          {conversations.length > 0 && (
            <div className="as-side-actions">
              {batchMode ? (
                <>
                  <button
                    className="as-action-btn"
                    onClick={toggleSelectAll}
                    title={selectedIds.size === conversations.length ? t('取消全选', 'Deselect all') : t('全选', 'Select all')}
                  >
                    {selectedIds.size === conversations.length ? (
                      <CheckSquare size={12} style={{ marginRight: '4px' }} />
                    ) : (
                      <Square size={12} style={{ marginRight: '4px' }} />
                    )}
                    {selectedIds.size === conversations.length ? t('取消', 'Deselect') : t('全选', 'Select all')}
                  </button>
                  <button
                    className="as-action-btn as-action-delete"
                    onClick={handleBatchDelete}
                    disabled={selectedIds.size === 0 || deleting}
                  >
                    <Trash2 size={12} style={{ marginRight: '4px' }} />
                    {deleting ? t('删除中...', 'Deleting…') : t(`删除(${selectedIds.size})`, `Delete (${selectedIds.size})`)}
                  </button>
                  <button
                    className="as-action-btn"
                    onClick={toggleBatchMode}
                  >
                    <X size={12} style={{ marginRight: '4px' }} />
                    {t('取消', 'Cancel')}
                  </button>
                </>
              ) : (
                <>
                  <button
                    className="as-action-btn"
                    onClick={toggleBatchMode}
                    title={t('批量管理', 'Manage chats')}
                  >
                    <CheckSquare size={12} style={{ marginRight: '4px' }} />
                    {t('管理', 'Manage')}
                  </button>
                  <button
                    className="as-action-btn as-action-clear"
                    onClick={handleClearAll}
                    disabled={deleting}
                    title={t('清空全部', 'Clear all')}
                  >
                    <Trash2 size={12} style={{ marginRight: '4px' }} />
                    {t('清空', 'Clear')}
                  </button>
                </>
              )}
            </div>
          )}
        </div>

        <div className="as-session-scroll">
          {sessionsLoading && conversations.length === 0 && (
            <div className="as-session-empty">{t('历史记录加载中…', 'Loading history…')}</div>
          )}
          {sessionsError && conversations.length === 0 && (
            <div className="as-session-empty">{sessionsError}</div>
          )}
          {!sessionsLoading && !sessionsError && conversations.length === 0 && (
            <div className="as-session-empty">{t('暂无历史会话', 'No chat history')}</div>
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
                  title={t('删除会话', 'Delete chat')}
                >
                  <X size={16} />
                </button>
              )}
            </div>
          ))}
        </div>

        <AccountMenu user={user} />
      </aside>
  )

  return (
    <div className="as-root">
      {mobile ? (
        <Popup position="left" visible={sideOpen} closeOnMaskClick
          afterShow={() => closeRef.current?.focus()}
          afterClose={() => burgerRef.current?.focus()}
          onClose={() => setSideOpen(false)} bodyStyle={{ width: 'min(85vw, 320px)' }}>
          {sidebar}
        </Popup>
      ) : sidebar}

      {/* 主对话区 */}
      <main className="as-main" inert={mobile && sideOpen}>
        <header className="as-header">
          {mobile && <button
            ref={burgerRef}
            aria-expanded={sideOpen}
            className="as-burger"
            onClick={() => setSideOpen(true)}
            aria-label={t('打开会话列表', 'Open chats')}
          >
            <MoreVertical size={20} />
          </button>}
          <Logo size={24} showText={true} />
          <VersionBadge />
          <div className="as-kb-picker">
            <button className="as-kb-button" type="button" onClick={openKnowledgePicker}>
              <Book size={14} style={{ marginRight: '4px' }} />
              {!kbSelectionReady ? t('沿用配置', 'Use defaults') : selectedKbIds.length ? t('知识库', 'Knowledge') : t('自动检索', 'Auto search')} {selectedKbIds.length > 0 ? `(${selectedKbIds.length})` : ''}
            </button>
            {kbPickerOpen && (
              <div className="as-kb-popover">
                <div className="as-kb-popover-title">{t('当前会话可检索的知识库（可多选）', 'Knowledge bases for this chat')}</div>
                <button type="button" className="as-kb-secondary" onClick={() => setDraftKbIds([])}>{t('自动检索所有可用知识库', 'Auto search all available bases')}</button>
                <div className="as-kb-options">
                  {knowledgeBases.length === 0 && (
                    <div className="as-kb-empty">{t('还没有可用知识库，请先到知识库页面创建或上传。', 'Create or upload a knowledge base first.')}</div>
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
                        {!kb.enabled ? t('已停用', 'Disabled') : kb.visibility === 'public' ? t('公开', 'Public') : t('私有', 'Private')}
                        {!kb.is_owner ? t(' · 只读', ' · Read-only') : ''}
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
                    {t('存为 Agent 默认', 'Save as default')}
                  </button>
                  <button
                    type="button"
                    className="as-kb-primary"
                    disabled={kbSaving}
                    onClick={() => void saveKnowledgeBinding(false)}
                  >
                    {kbSaving ? t('保存中…', 'Saving…') : t('应用到当前会话', 'Apply to chat')}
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
                  <span className="as-empty-title">{t('问问你的 Agent 助手', 'Ask your Agent')}</span>
                </div>
                <div className="as-empty-sub">
                  {historyError
                    ? historyError
                    : historyLoading
                      ? t('正在加载历史消息…', 'Loading messages…')
                      : t('对话、数据分析、任务执行与定时调度。它随时待命，只等你开口。', 'Chat, analyze data, and run or schedule tasks.')}
                </div>
                <div className="as-empty-suggest">
                  {(SUGGESTED_PROMPTS as Array<{ zh: string; en: string }>).map((p) => (
                    <button
                      key={p.en}
                      type="button"
                      className="as-empty-chip"
                      onClick={() => {
                        const id = activeConversationId ?? createConversation()
                        if (!activeConversationId) setActiveConversation(id)
                        patchConversation(id, { draft: t(p.zh, p.en) })
                      }}
                    >
                      {t(p.zh, p.en)}
                    </button>
                  ))}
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

                const showQuestion = m.question && ['answered', 'skipped', 'expired'].includes(m.question.status)
                if (!showBubble && !showQuestion && m.status !== 'stopped') return null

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
                            active.toolHint || t('AI 思考中…', 'Thinking…')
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
                      {showQuestion && m.question && (
                        <div className="as-question-result">
                          {m.question.data.title}
                          {m.question.status === 'expired' && <span> · {m.question.error || t('已失效', 'Expired')}</span>}
                        </div>
                      )}
                      {m.status === 'stopped' && <div className="as-question-result">{t('已停止生成', 'Generation stopped')}</div>}
                    </div>
                  </div>
                )
              })
            )}
          </StickToBottom.Content>
        </StickToBottom>

        <ChatComposer active={active} userId={user.id} loading={historyLoading}
          bases={!kbSelectionReady ? null : selectedKbIds.length ? selectedKbIds : undefined}
          providerKeys={providerKeys} provider={providerKeyId} onProvider={(value) => setModelOverride(value ?? 0)}
          modelConfigs={enabledModels} modelConfig={modelConfigOverride ?? undefined} onModelConfig={(value) => setModelConfigOverride(value ?? null)}
          defaultModel={defaultModel} />
      </main>
    </div>
  )
}

import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Dropdown } from 'antd'
import type { MenuProps } from 'antd'
import { ArrowUp, ChevronDown, ListPlus, Pause, Play, Square, Undo2, X } from 'lucide-react'
import type { Conversation, QueuedPrompt } from '@/types/chat'
import type { LLMKeyItem } from '@/types/llmKey'
import type { EnabledModelItem } from '@/types/models'
import type { UserConfig } from '@/types/user'
import { useAuthStore } from '@/store/authStore'
import { useLanguage } from '@/services/preferences'
import { useChatStore } from '@/store/chatStore'
import { control, enqueue } from '@/services/chatControl'
import { conversation, errorText, runChatTurn, syncControl, updateControl } from './chatRun'
import { QuestionCard } from './QuestionCard'

interface Props {
  active: Conversation | null
  userId: string
  bases?: number[] | null
  providerKeys: LLMKeyItem[]
  provider?: number
  onProvider: (value?: number) => void
  modelConfigs: EnabledModelItem[]
  modelConfig?: number
  onModelConfig: (value?: number) => void
  /** 服务端默认模型信息（LLM_PROVIDER/LLM_MODEL），用于展示"默认"项的真实模型名 */
  defaultModel?: UserConfig['default_model'] | null
  loading: boolean
}

/** 模型选择器：antd Dropdown 组件实现（portal / 外点关闭 / Esc / 定位翻转全部由组件处理），
 * 触发按钮保持 WorkBuddy 风格的胶囊样式。 */
function ModelPicker({ modelConfigs, providerKeys, modelConfig, provider, onModelConfig, onProvider, defaultModel }: Omit<Props, 'active' | 'userId' | 'loading' | 'bases'>) {
  const t = useLanguage()
  const navigate = useNavigate()

  const label = modelConfig
    ? modelConfigs.find((m) => m.id === modelConfig)?.display_name ?? `#${modelConfig}`
    : provider
      ? providerKeys.find((k) => k.id === provider)?.name ?? `#${provider}`
      : defaultModel?.configured && defaultModel.model
        ? defaultModel.model
        : t('默认模型', 'Default model')

  const defaultText = defaultModel?.configured && defaultModel.model
    ? `${t('默认', 'Default')}（${defaultModel.model}）`
    : t('默认模型', 'Default model')

  const selectedKeys = modelConfig ? [`m${modelConfig}`] : provider ? [`k${provider}`] : ['default']
  const items: MenuProps['items'] = [
    { key: 'default', label: defaultText },
    ...(modelConfigs.length > 0 ? [{
      type: 'group' as const,
      label: t('模型管理', 'Model library'),
      children: modelConfigs.map((m) => ({ key: `m${m.id}`, label: `${m.display_name}（${m.model_id}）` })),
    }] : []),
    ...(providerKeys.length > 0 ? [{
      type: 'group' as const,
      label: t('自带端点', 'BYOK'),
      children: providerKeys.map((key) => ({ key: `k${key.id}`, label: `${key.name}（${key.model}）` })),
    }] : []),
    { type: 'divider' as const },
    { key: 'manage', label: t('＋ 添加 / 管理模型', '＋ Add / manage models') },
  ]

  return (
    <Dropdown
      trigger={['click']}
      placement="topRight"
      menu={{
        items,
        selectedKeys,
        onClick: ({ key }) => {
          if (key === 'manage') {
            navigate('/models')
            return
          }
          if (key === 'default') {
            onModelConfig(undefined)
            onProvider(undefined)
          } else if (key.startsWith('m')) {
            onModelConfig(Number(key.slice(1)))
            onProvider(undefined)
          } else {
            onProvider(Number(key.slice(1)))
            onModelConfig(undefined)
          }
        },
      }}
    >
      <button type="button" className="as-model-trigger" title={t('选择模型', 'Select model')}>
        <span className="as-model-trigger-label">{label}</span>
        <ChevronDown size={13} />
      </button>
    </Dropdown>
  )
}

export function ChatComposer({ active, userId, bases, providerKeys, provider, onProvider, modelConfigs, modelConfig, onModelConfig, defaultModel, loading }: Props) {
  const t = useLanguage()
  const sendKey = useAuthStore((s) => s.user?.send_key ?? 'enter')
  const { createConversation, patchConversation, updateQuestion, setConversationMessages } = useChatStore()
  const [initialDraft, setInitialDraft] = useState('')
  const [busy, setBusy] = useState(false)
  const [queueMode, setQueueMode] = useState(false)
  const editor = useRef<HTMLTextAreaElement>(null)
  const id = active?.id
  const session = active?.backendSessionId
  const state = active?.control
  const queue = state?.queue ?? []
  const input = active ? active.draft ?? '' : initialDraft
  const running = active?.streaming || state?.status === 'running'
  const paused = state?.status === 'paused'
  const waiting = active?.messages.find((m) => m.question && ['pending', 'failed', 'submitting'].includes(m.question.status))
  const queued = Boolean(running || paused || waiting || queue.length)
  const first = queue[0]
  const held = state?.queue_paused || active?.queueHeld
  const ready = active?.historyLoaded && !loading
  const pendingId = waiting?.question?.data.question_id
  const expiresAt = waiting?.question?.data.expires_at
  const submitting = waiting?.question?.status === 'submitting'
  const waitingId = waiting?.id

  useEffect(() => {
    if (!id || !waitingId || !expiresAt || submitting) return
    const delay = Date.parse(expiresAt) - Date.now()
    if (!Number.isFinite(delay)) return
    const timer = window.setTimeout(() => {
      updateQuestion(id, waitingId, { status: 'expired', error: '问题已过期，可继续发送消息' })
      updateControl(id, { status: 'idle', question: undefined })
    }, Math.max(0, delay))
    return () => window.clearTimeout(timer)
  }, [id, waitingId, expiresAt, submitting, updateQuestion])

  useEffect(() => { setQueueMode(false) }, [id, pendingId])
  useEffect(() => {
    if (!id || !session || !ready || active?.streaming) return
    const refresh = () => void syncControl(id).catch((error) => patchConversation(id, { controlError: errorText(error) }))
    if (!state) refresh()
    if (state?.status !== 'running' && state?.status !== 'paused') return
    const timer = window.setInterval(refresh, state.status === 'paused' ? 15000 : 1500)
    return () => window.clearInterval(timer)
  }, [id, session, ready, active?.streaming, state, patchConversation])

  useEffect(() => {
    if (!id || !ready || busy || running || paused || waiting || held || !first) return
    // 给用户一个短暂的撤回窗口，清理函数同时避免 StrictMode 重复发送。
    const timer = window.setTimeout(() => void runChatTurn(id, { kind: 'next', item: first }), 550)
    return () => window.clearTimeout(timer)
  }, [id, ready, busy, running, paused, waiting, held, first])

  useEffect(() => {
    const field = editor.current
    if (field) {
      field.style.height = 'auto'
      field.style.height = Math.min(144, field.scrollHeight) + 'px'
    }
  }, [input, queueMode, pendingId])

  async function operate(fn: () => Promise<void>) {
    if (busy || !id) return
    setBusy(true)
    patchConversation(id, { controlError: '' })
    try {
      await fn()
    } catch (error) {
      patchConversation(id, { controlError: errorText(error), queueHeld: true })
    } finally {
      setBusy(false)
    }
  }

  const [deepResearch, setDeepResearch] = useState(false)
  function send() {
    const text = input.trim()
    if (busy || !text || loading) return
    if (queued) {
      if (!id || !session) return
      void operate(async () => {
        const item = await enqueue(session, text, bases, provider, modelConfig, deepResearch)
        const latest = conversation(id)
        if (latest?.draft === input) patchConversation(id, { draft: '' })
        const items = latest?.control?.queue ?? []
        if (!items.some((q) => q.id === item.id)) updateControl(id, { queue: [...items, item] })
        setQueueMode(false)
      })
      return
    }
    setInitialDraft('')
    void runChatTurn(id ?? createConversation(), { kind: 'send', text, bases, deepResearch, user: userId, provider, modelConfig })
  }

  async function toggleQueue(hold: boolean) {
    if (!session || !id) return
    await control(session, hold ? 'hold' : 'release')
    patchConversation(id, { queueHeld: false })
    updateControl(id, { queue_paused: hold })
  }

  function interrupt(action: 'pause' | 'stop') {
    if (!session || !id || !state?.run_id) return
    void operate(async () => {
      await control(session, action, state.run_id)
      if (action === 'stop') {
        const previous = conversation(id)?.messages.find((m) => m.status === 'paused')
        if (previous) useChatStore.getState().updateMessage(id, previous.id, { status: 'stopped' })
      }
      await syncControl(id)
    })
  }

  function withdraw(item?: QueuedPrompt) {
    if (!session || !id || !active) return
    void operate(async () => {
      if (!item && queue.length > 0) await toggleQueue(true)
      if (!item && (running || paused) && state?.run_id) {
        await control(session, 'stop', state.run_id)
      }
      const result = await control(session, item ? 'dequeue' : 'withdraw', undefined, item?.id ?? state?.last_message_id)
      const latest = conversation(id)
      if (!latest) return
      if (item) {
        updateControl(id, { queue: latest.control?.queue.filter((q) => q.id !== item.id) ?? [] })
      } else {
        const index = latest.messages.map((m) => m.role === 'user' && !m.isAnswer).lastIndexOf(true)
        if (index >= 0) setConversationMessages(id, latest.messages.slice(0, index))
        updateControl(id, { status: 'idle', run_id: undefined, last_message_id: undefined, question: undefined })
      }
      patchConversation(id, { draft: [item?.message ?? result.message, latest.draft].filter(Boolean).join('\n') })
      setQueueMode(Boolean(item && waiting))
      requestAnimationFrame(() => editor.current?.focus())
      await syncControl(id)
    })
  }

  const disabled = busy || loading || (queued && !session)
  return (
    <div className="as-dock">
      {queue.length > 0 && (
        <section className="as-queue" aria-label={t('待发送队列', 'Queue')}>
          <div className="as-dock-bar">
            <span>{t('待发送', 'Queued')} · {queue.length}</span>
            <button disabled={busy} onClick={() => void operate(() => toggleQueue(!held))}>
              {held ? t('继续队列', 'Resume queue') : t('暂停队列', 'Pause queue')}
            </button>
          </div>
          {queue.map((item, index) => (
            <div key={item.id} className="as-queue-row">
              <span>{index + 1}</span><span title={item.message}>{item.message}</span>
              <button disabled={busy} onClick={() => withdraw(item)} aria-label={t(`撤回第 ${index + 1} 条`, `Withdraw item ${index + 1}`)}><Undo2 size={14} />{t('撤回', 'Withdraw')}</button>
            </div>
          ))}
        </section>
      )}
      {active?.controlError && <div role="alert" className="as-dock-error">{active.controlError}
        <button aria-label={t('关闭提示', 'Dismiss')} onClick={() => patchConversation(active.id, { controlError: '' })}><X size={14} /></button>
      </div>}
      {(running || paused || waiting || state?.last_message_id) && (
        <div className="as-dock-bar">
          {paused ? <span>{t('已暂停 · 30 分钟内可继续', 'Paused · resume within 30 minutes')}</span> : running ? <span>{active?.toolHint || t('正在生成…', 'Generating…')}</span> : <span />}
          {waiting && <button onClick={() => setQueueMode(!queueMode)}>{queueMode ? t('返回回答', 'Back to question') : t('排队提问', 'Queue a prompt')}</button>}
          {running && !paused && !waiting && <button disabled={!state?.run_id || busy} onClick={() => interrupt('pause')}><Pause size={14} />{t('暂停', 'Pause')}</button>}
          {paused && <button disabled={busy || active?.streaming} onClick={() => void runChatTurn(id!, { kind: 'resume' })}><Play size={14} />{t('继续生成', 'Resume')}</button>}
          {(paused || running) && !waiting && <button disabled={!state?.run_id || busy} onClick={() => interrupt('stop')}><Square size={13} />{t('停止', 'Stop')}</button>}
          {state?.last_message_id && <button disabled={busy || waiting?.question?.status === 'submitting'} onClick={() => withdraw()} title={t('撤回最近一轮提问和回答，已执行的操作不会撤销', 'Withdraw the last turn; completed actions stay in effect')}><Undo2 size={14} />{t('撤回提问', 'Withdraw prompt')}</button>}
        </div>
      )}
      {waiting?.question && id && !queueMode ? (
        <QuestionCard key={pendingId} question={waiting.question} disabled={Boolean(running || busy)}
          onChange={(patch) => updateQuestion(id, waiting.id, patch)}
          onSubmit={(answer) => runChatTurn(id, { kind: 'answer', messageId: waiting.id, question: waiting.question!, answer })} />
      ) : (
        <form className="as-composer" onSubmit={(event) => { event.preventDefault(); send() }}>
          <textarea ref={editor} className="as-composer-input" rows={1} value={input}
            onChange={(e) => id ? patchConversation(id, { draft: e.target.value }) : setInitialDraft(e.target.value)}
            onKeyDown={(event) => {
              if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing && (sendKey === 'enter' ? !event.ctrlKey && !event.metaKey : event.ctrlKey || event.metaKey)) {
                event.preventDefault()
                send()
              }
            }}
            placeholder={sendKey === 'modifier'
              ? (queued ? t('输入下一条提问，Ctrl / ⌘ + Enter 加入队列', 'Next prompt, Ctrl / ⌘ + Enter to queue') : t('输入消息，Ctrl / ⌘ + Enter 发送', 'Message, Ctrl / ⌘ + Enter to send'))
              : (queued ? t('输入下一条提问，Enter 加入队列', 'Next prompt, Enter to queue') : t('输入消息，Enter 发送', 'Message, Enter to send'))} />
          <div className="as-composer-tools">
            <ModelPicker modelConfigs={modelConfigs} providerKeys={providerKeys}
              modelConfig={modelConfig} onModelConfig={onModelConfig}
              provider={provider} onProvider={onProvider} defaultModel={defaultModel} />
            <label style={{ fontSize: 12, whiteSpace: 'nowrap' }} title={t('最多检索六跳，可能增加费用和等待时间', 'Up to six searches, extra costs may apply')}>
              <input type="checkbox" checked={deepResearch} onChange={e => setDeepResearch(e.target.checked)} /> {t('深度研究', 'Deep research')}
            </label>
            <button type="submit" className="as-composer-send" disabled={disabled || !input.trim()}
              aria-label={queued ? t('加入队列', 'Queue') : t('发送', 'Send')} title={queued ? t('加入队列', 'Queue') : t('发送消息', 'Send message')}>
              {queued ? <ListPlus size={19} /> : <ArrowUp size={19} />}
            </button>
          </div>
        </form>
      )}
    </div>
  )
}

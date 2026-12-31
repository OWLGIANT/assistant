import { create } from 'zustand'
import { createId } from '@/lib/id'
import type {
  ChatMessage,
  ChatSessionSummary,
  Conversation,
} from '@/types/chat'
import type { QuestionState } from '@/types/question'

type MessagePatch = Partial<
  Pick<ChatMessage, 'content' | 'status' | 'error' | 'question' | 'citations'>
>

interface ChatState {
  conversations: Conversation[]
  activeConversationId: string | null
  isSending: boolean
  createConversation: () => string
  setActiveConversation: (conversationId: string) => void
  removeConversation: (conversationId: string) => void
  removeConversations: (conversationIds: string[]) => void
  replaceConversationsFromBackend: (sessions: ChatSessionSummary[]) => void
  patchConversation: (id: string, patch: Partial<Pick<Conversation,
    'draft' | 'control' | 'streaming' | 'toolHint' | 'queueHeld' | 'controlError'
  >>) => void
  setConversationMessages: (
    conversationId: string,
    messages: ChatMessage[],
  ) => void
  markConversationHistoryLoaded: (conversationId: string) => void
  setConversationKnowledgeBases: (
    conversationId: string,
    knowledgeBaseIds: number[],
  ) => void
  setBackendSessionId: (conversationId: string, sessionId: string) => void
  appendMessage: (conversationId: string, message: ChatMessage) => void
  updateMessage: (
    conversationId: string,
    messageId: string,
    patch: MessagePatch,
  ) => void
  updateQuestion: (
    conversationId: string,
    messageId: string,
    patch: Partial<QuestionState>,
  ) => void
  setSending: (isSending: boolean) => void
}

function now(): string {
  return new Date().toISOString()
}

export const useChatStore = create<ChatState>()((set) => ({
  conversations: [],
  activeConversationId: null,
  isSending: false,

  createConversation: () => {
    const id = createId()
    const timestamp = now()
    const conversation: Conversation = {
      id,
      title: '新会话',
      historyLoaded: true,
      messages: [],
      createdAt: timestamp,
      updatedAt: timestamp,
    }

    set((state) => ({
      conversations: [conversation, ...state.conversations],
      activeConversationId: id,
    }))
    return id
  },

  setActiveConversation: (conversationId) => {
    set({ activeConversationId: conversationId })
  },

  removeConversation: (conversationId) => {
    set((state) => {
      const conversations = state.conversations.filter(
        (conversation) => conversation.id !== conversationId,
      )
      const removingActive = state.activeConversationId === conversationId

      return {
        conversations,
        activeConversationId: removingActive
          ? (conversations[0]?.id ?? null)
          : state.activeConversationId,
      }
    })
  },

  removeConversations: (conversationIds) => {
    set((state) => {
      const idsToRemove = new Set(conversationIds)
      const conversations = state.conversations.filter(
        (conversation) => !idsToRemove.has(conversation.id),
      )
      const removingActive = state.activeConversationId
        ? idsToRemove.has(state.activeConversationId)
        : false

      return {
        conversations,
        activeConversationId: removingActive
          ? (conversations[0]?.id ?? null)
          : state.activeConversationId,
      }
    })
  },

  replaceConversationsFromBackend: (sessions) => {
    set((state) => {
      // 已加载的本地会话也必须保留；后端列表只补充尚未出现在 store 的会话。
      const localConversations = state.conversations
      const localSessionIds = new Set(
        localConversations
          .map((conversation) => conversation.backendSessionId)
          .filter((sessionId): sessionId is string => Boolean(sessionId)),
      )
      const backendConversations = sessions
        .filter((session) => !localSessionIds.has(session.id))
        .map<Conversation>((session) => ({
          id: session.id,
          backendSessionId: session.id,
          title: session.title,
          messages: [],
          createdAt: session.created_at,
          updatedAt: session.updated_at,
        }))

      // 本地新建但尚未产生 backendSessionId 的空会话保留在最前面，
      // 避免页面加载历史时把用户刚点击的“新对话”覆盖掉。
      const conversations = [...localConversations, ...backendConversations]
      const activeConversationId =
        state.activeConversationId &&
        conversations.some((item) => item.id === state.activeConversationId)
          ? state.activeConversationId
          : null

      return { conversations, activeConversationId }
    })
  },

  patchConversation: (id, patch) => set((state) => ({
    conversations: state.conversations.map((item) => item.id === id ? { ...item, ...patch } : item),
  })),

  setConversationMessages: (conversationId, messages) => {
    set((state) => ({
      conversations: state.conversations.map((conversation) =>
        conversation.id === conversationId
          ? { ...conversation, messages, historyLoaded: true }
          : conversation,
      ),
    }))
  },

  markConversationHistoryLoaded: (conversationId) => {
    set((state) => ({
      conversations: state.conversations.map((conversation) =>
        conversation.id === conversationId
          ? { ...conversation, historyLoaded: true }
          : conversation,
      ),
    }))
  },

  setConversationKnowledgeBases: (conversationId, knowledgeBaseIds) => {
    set((state) => ({
      conversations: state.conversations.map((conversation) =>
        conversation.id === conversationId
          ? {
              ...conversation,
              knowledgeBaseIds,
              knowledgeBindingLoaded: true,
            }
          : conversation,
      ),
    }))
  },

  setBackendSessionId: (conversationId, sessionId) => {
    set((state) => ({
      conversations: state.conversations.map((conversation) =>
        conversation.id === conversationId
          ? { ...conversation, backendSessionId: sessionId }
          : conversation,
      ),
    }))
  },

  appendMessage: (conversationId, message) => {
    set((state) => ({
      conversations: state.conversations.map((conversation) =>
        conversation.id === conversationId
          ? {
              ...conversation,
              title:
                conversation.messages.length === 0 && message.role === 'user'
                  ? message.content.slice(0, 24)
                  : conversation.title,
              messages: [...conversation.messages, message],
              updatedAt: now(),
            }
          : conversation,
      ),
    }))
  },

  updateMessage: (conversationId, messageId, patch) => {
    set((state) => ({
      conversations: state.conversations.map((conversation) =>
        conversation.id === conversationId
          ? {
              ...conversation,
              messages: conversation.messages.map((message) =>
                message.id === messageId ? { ...message, ...patch } : message,
              ),
              updatedAt: now(),
            }
          : conversation,
      ),
    }))
  },

  updateQuestion: (conversationId, messageId, patch) => {
    set((state) => ({
      conversations: state.conversations.map((conversation) =>
        conversation.id === conversationId
          ? {
              ...conversation,
              messages: conversation.messages.map((message) =>
                message.id === messageId && message.question
                  ? {
                      ...message,
                      question: { ...message.question, ...patch },
                    }
                  : message,
              ),
              updatedAt: now(),
            }
          : conversation,
      ),
    }))
  },

  setSending: (isSending) => set({ isSending }),
}))

/** 从当前 store 读取一条消息,避免异步回调闭包拿到旧状态。 */
export function getMessage(
  conversationId: string,
  messageId: string,
): ChatMessage | undefined {
  return useChatStore
    .getState()
    .conversations.find((conversation) => conversation.id === conversationId)
    ?.messages.find((message) => message.id === messageId)
}

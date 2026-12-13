import { create } from 'zustand'
import { createId } from '@/lib/id'
import type { ChatMessage, Conversation } from '@/types/chat'
import type { QuestionState } from '@/types/question'

type MessagePatch = Partial<
  Pick<ChatMessage, 'content' | 'status' | 'error' | 'question'>
>

interface ChatState {
  conversations: Conversation[]
  activeConversationId: string | null
  isSending: boolean
  createConversation: () => string
  setActiveConversation: (conversationId: string) => void
  removeConversation: (conversationId: string) => void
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

import { createBrowserRouter } from 'react-router-dom'
import type { ReactNode } from 'react'
import { RequireAuth } from '@/app/RequireAuth'
import { AssistantPage } from '@/pages/chat/AssistantPage'
import { LoginPage } from '@/pages/login/LoginPage'
import { AccountPage } from '@/pages/account/AccountPage'
import { HubPage } from '@/pages/hub/HubPage'
import { KnowledgePage } from '@/pages/knowledge/KnowledgePage'
import { ToolsPage } from '@/pages/tools/ToolsPage'
import { TracePage } from '@/pages/trace/TracePage'
import { MemoryPage } from '@/pages/memory/MemoryPage'
import { ModelsPage } from '@/pages/models/ModelsPage'
import { UsagePage } from '@/pages/usage/UsagePage'
import { ExecutionPage } from '@/pages/execution/ExecutionPage'
import TasksPage from '@/pages/tasks/TasksPage'

/** 除登录页外，所有页面都要求已登录（见 RequireAuth）。 */
function protectedPage(page: ReactNode) {
  return <RequireAuth>{page}</RequireAuth>
}

export const router = createBrowserRouter([
  { path: '/', element: protectedPage(<AssistantPage />) },
  { path: '/login', element: <LoginPage /> },
  { path: '/account', element: protectedPage(<AccountPage />) },
  { path: '/hub', element: protectedPage(<HubPage />) },
  { path: '/knowledge', element: protectedPage(<KnowledgePage />) },
  { path: '/tools', element: protectedPage(<ToolsPage />) },
  { path: '/trace', element: protectedPage(<TracePage />) },
  { path: '/memory', element: protectedPage(<MemoryPage />) },
  { path: '/models', element: protectedPage(<ModelsPage />) },
  { path: '/usage', element: protectedPage(<UsagePage />) },
  { path: '/executions', element: protectedPage(<ExecutionPage />) },
  { path: '/tasks', element: protectedPage(<TasksPage />) },
])

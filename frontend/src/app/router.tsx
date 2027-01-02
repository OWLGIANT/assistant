import { createBrowserRouter } from 'react-router-dom'
import { lazy, Suspense, type ReactNode } from 'react'
import { PageLoading } from '@/components/PageLoading'
import { RequireAuth } from '@/app/RequireAuth'
import { LoginPage } from '@/pages/login/LoginPage'

const AssistantPage = lazy(() => import('@/pages/chat/AssistantPage').then((m) => ({ default: m.AssistantPage })))
const AccountPage = lazy(() => import('@/pages/account/AccountPage').then((m) => ({ default: m.AccountPage })))
const SettingsPage = lazy(() => import('@/pages/settings/SettingsPage').then((m) => ({ default: m.SettingsPage })))
const NotificationsPage = lazy(() => import('@/pages/notifications/NotificationsPage').then((m) => ({ default: m.NotificationsPage })))
const HubPage = lazy(() => import('@/pages/hub/HubPage').then((m) => ({ default: m.HubPage })))
const KnowledgePage = lazy(() => import('@/pages/knowledge/KnowledgePage').then((m) => ({ default: m.KnowledgePage })))
const ToolsPage = lazy(() => import('@/pages/tools/ToolsPage').then((m) => ({ default: m.ToolsPage })))
const TracePage = lazy(() => import('@/pages/trace/TracePage').then((m) => ({ default: m.TracePage })))
const MemoryPage = lazy(() => import('@/pages/memory/MemoryPage').then((m) => ({ default: m.MemoryPage })))
const ModelsPage = lazy(() => import('@/pages/models/ModelsPage').then((m) => ({ default: m.ModelsPage })))
const UsageCenterPage = lazy(() => import('@/pages/usage/UsageCenterPage').then((m) => ({ default: m.UsageCenterPage })))
const TasksPage = lazy(() => import('@/pages/tasks/TasksPage'))

/** 除登录页外，所有页面都要求已登录（见 RequireAuth）。 */
function protectedPage(page: ReactNode) {
  return (
    <RequireAuth>
      <Suspense fallback={<PageLoading />}>{page}</Suspense>
    </RequireAuth>
  )
}

export const router = createBrowserRouter([
  { path: '/', element: protectedPage(<AssistantPage />) },
  { path: '/login', element: <LoginPage /> },
  { path: '/account', element: protectedPage(<AccountPage />) },
  { path: '/settings', element: protectedPage(<SettingsPage />) },
  { path: '/notifications', element: protectedPage(<NotificationsPage />) },
  { path: '/hub', element: protectedPage(<HubPage />) },
  { path: '/knowledge', element: protectedPage(<KnowledgePage />) },
  { path: '/tools', element: protectedPage(<ToolsPage />) },
  { path: '/trace', element: protectedPage(<TracePage />) },
  { path: '/memory', element: protectedPage(<MemoryPage />) },
  { path: '/models', element: protectedPage(<ModelsPage />) },
  { path: '/usage', element: protectedPage(<UsageCenterPage />) },
  // 旧入口重定向到合并后的用量与执行页（直接落在执行明细 Tab）
  { path: '/executions', element: protectedPage(<UsageCenterPage initialTab="executions" />) },
  { path: '/tasks', element: protectedPage(<TasksPage />) },
])

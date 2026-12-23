import { createBrowserRouter } from 'react-router-dom'
import { AssistantPage } from '@/pages/chat/AssistantPage'
import { LoginPage } from '@/pages/login/LoginPage'
import { AccountPage } from '@/pages/account/AccountPage'
import { HubPage } from '@/pages/hub/HubPage'
import { KnowledgePage } from '@/pages/knowledge/KnowledgePage'
import { ToolsPage } from '@/pages/tools/ToolsPage'
import { TracePage } from '@/pages/trace/TracePage'

export const router = createBrowserRouter([
  {
    path: '/',
    element: <AssistantPage />,
  },
  {
    path: '/login',
    element: <LoginPage />,
  },
  {
    path: '/account',
    element: <AccountPage />,
  },
  {
    path: '/hub',
    element: <HubPage />,
  },
  {
    path: '/knowledge',
    element: <KnowledgePage />,
  },
  {
    path: '/tools',
    element: <ToolsPage />,
  },
  {
    path: '/trace',
    element: <TracePage />,
  },
])

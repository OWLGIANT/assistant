import { createBrowserRouter } from 'react-router-dom'
import { AssistantPage } from '@/pages/chat/AssistantPage'
import { LoginPage } from '@/pages/login/LoginPage'
import { AccountPage } from '@/pages/account/AccountPage'
import { HubPage } from '@/pages/hub/HubPage'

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
])

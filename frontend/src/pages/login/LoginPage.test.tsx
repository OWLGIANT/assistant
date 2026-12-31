import { act, render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, expect, it, vi } from 'vitest'
import { useAuthStore } from '@/store/authStore'
import { LoginPage } from './LoginPage'

vi.mock('@/services/auth', () => ({
  getUserConfig: async () => ({ email_verification_enabled: false }),
}))

afterEach(() => useAuthStore.getState().clear())

it('登录页挂载后收到登录态时跳转到助手', async () => {
  render(
    <MemoryRouter initialEntries={['/login']}>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route path="/" element={<div>助手首页</div>} />
      </Routes>
    </MemoryRouter>,
  )
  expect(screen.getByPlaceholderText('you@example.com')).toBeInTheDocument()
  act(() => useAuthStore.getState().setSession({
    id: '1', email: 'a@example.com', lang: 'zh', created_at: '', updated_at: '',
  }, 'test'))
  expect(await screen.findByText('助手首页')).toBeInTheDocument()
})

/** 账户页:SPARK 风格。查看信息、改密码/语言、退出、注销。未登录跳登录页 */
import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { ApiError } from '@/services/http'
import {
  deleteCurrentUser,
  signOut,
  updateCurrentUser,
} from '@/services/auth'
import { useAuthStore } from '@/store/authStore'

export function AccountPage() {
  const { user, setUser, clear: clearSession } = useAuthStore()
  const navigate = useNavigate()

  const [newPassword, setNewPassword] = useState('')
  const [lang, setLang] = useState(user?.lang ?? 'zh')
  const [notice, setNotice] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)

  useEffect(() => {
    if (!user) navigate('/login', { replace: true })
  }, [user, navigate])

  if (!user) return null

  async function handleSave(e: React.FormEvent) {
    e.preventDefault()
    setNotice('')
    setError('')
    setLoading(true)
    try {
      const updated = await updateCurrentUser({
        password: newPassword || undefined,
        lang,
      })
      setUser(updated)
      setNewPassword('')
      setNotice('已保存')
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '网络异常，请稍后重试')
    } finally {
      setLoading(false)
    }
  }

  async function handleDelete() {
    setError('')
    setLoading(true)
    try {
      await deleteCurrentUser()
      clearSession()
      navigate('/login', { replace: true })
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '网络异常，请稍后重试')
      setLoading(false)
    }
  }

  async function handleLogout() {
    await signOut()
    navigate('/login', { replace: true })
  }

  return (
    <div className="lg-main">
      <div className="lg-form-wrap">
        <div className="lg-form">
          <div className="lg-title">账户</div>
          <div className="lg-desc">账号信息与安全设置</div>

          <dl className="ac-info">
            <div className="ac-info-row">
              <dt>邮箱</dt>
              <dd>{user.email}</dd>
            </div>
            <div className="ac-info-row">
              <dt>注册时间</dt>
              <dd>{new Date(user.created_at).toLocaleString()}</dd>
            </div>
          </dl>

          <form onSubmit={handleSave}>
            <div className="lg-field">
              <label className="lg-label">新密码（留空则不修改）</label>
              <input
                className="lg-input"
                type="password"
                value={newPassword}
                onChange={(e) => setNewPassword(e.target.value)}
                placeholder="••••••••"
                minLength={8}
                maxLength={64}
                autoComplete="new-password"
              />
            </div>

            <div className="lg-field">
              <label className="lg-label">语言偏好</label>
              <select
                className="lg-input"
                value={lang}
                onChange={(e) => setLang(e.target.value)}
              >
                <option value="zh">中文</option>
                <option value="en">English</option>
              </select>
            </div>

            {notice && <p className="ac-notice">✓ {notice}</p>}
            {error && (
              <div className="lg-error">
                <span className="lg-error-text">! {error}</span>
              </div>
            )}

            <button className="lg-submit" type="submit" disabled={loading}>
              {loading ? '处理中…' : '保存 →'}
            </button>
          </form>

          <div className="ac-actions">
            <button type="button" className="ac-link" onClick={handleLogout}>
              退出登录
            </button>
            {confirmDelete ? (
              <span className="ac-delete-confirm">
                确认注销？不可恢复。
                <button
                  type="button"
                  className="ac-link ac-danger"
                  onClick={handleDelete}
                  disabled={loading}
                >
                  确认
                </button>
                <button
                  type="button"
                  className="ac-link"
                  onClick={() => setConfirmDelete(false)}
                >
                  取消
                </button>
              </span>
            ) : (
              <button
                type="button"
                className="ac-link ac-danger"
                onClick={() => setConfirmDelete(true)}
              >
                注销账号
              </button>
            )}
          </div>

          <div className="lg-foot">
            <button type="button" className="ac-link" onClick={() => navigate('/')}>
              ← 返回助手
            </button>
            <span className="lg-ver">v0.1</span>
          </div>
        </div>
      </div>
    </div>
  )
}

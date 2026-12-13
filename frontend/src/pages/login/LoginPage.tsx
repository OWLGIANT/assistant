/** 登录/注册页:SPARK 风格分栏布局——左侧品牌区(光晕+口号+数据),右侧表单;移动端纵向堆叠 */
import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { ApiError } from '@/services/http'
import { login, register } from '@/services/auth'
import { useAuthStore } from '@/store/authStore'

type Mode = 'login' | 'register'

export function LoginPage() {
  const [mode, setMode] = useState<Mode>('login')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)
  const setUser = useAuthStore((s) => s.setUser)
  const navigate = useNavigate()

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setError('')

    if (mode === 'register' && password !== confirm) {
      setError('两次输入的密码不一致')
      return
    }

    setLoading(true)
    try {
      if (mode === 'register') {
        const user = await register({ email, password, lang: 'zh' })
        setUser(user)
      } else {
        const { user } = await login({ email, password })
        setUser(user)
      }
      navigate('/')
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '网络异常，请稍后重试')
    } finally {
      setLoading(false)
    }
  }

  function switchMode(next: Mode) {
    setMode(next)
    setError('')
    setConfirm('')
  }

  return (
    <div className="lg-main">
      {/* 左侧品牌区 */}
      <div className="lg-brand">
        <div className="lg-halo lg-halo-a" />
        <div className="lg-halo lg-halo-b" />
        <div className="lg-brand-top">
          <span className="lg-mark">◆</span>
          <span className="lg-name">ASSISTANT</span>
          <span className="lg-name lg-gold">.</span>
        </div>
        <div className="lg-hero">
          <div className="lg-chip">
            <span className="lg-chip-dot" />
            <span className="lg-chip-text">TERMINAL ONLINE</span>
          </div>
          <div className="lg-h1">AI-Powered</div>
          <div className="lg-h1 lg-h1-gold">Personal Assistant</div>
          <div className="lg-sub">
            连接你的专属 AI Agent：对话、分析、任务执行与定时调度，24/7
            随时在线。
          </div>
        </div>
        <div className="lg-stats">
          <div className="lg-stat">
            <div className="lg-stat-v">7</div>
            <div className="lg-stat-l">Agent Tools</div>
          </div>
          <div className="lg-stat">
            <div className="lg-stat-v">24/7</div>
            <div className="lg-stat-l">Always On</div>
          </div>
          <div className="lg-stat">
            <div className="lg-stat-v">1:1</div>
            <div className="lg-stat-l">Private</div>
          </div>
        </div>
      </div>

      {/* 右侧表单区 */}
      <div className="lg-form-wrap">
        <form className="lg-form" onSubmit={handleSubmit}>
          <div className="lg-title">{mode === 'login' ? '登录' : '创建账户'}</div>
          <div className="lg-desc">使用邮箱继续</div>

          <div className="lg-field">
            <label className="lg-label">邮箱</label>
            <input
              className="lg-input"
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="you@example.com"
              required
              autoComplete="email"
            />
          </div>

          <div className="lg-field">
            <label className="lg-label">密码</label>
            <input
              className="lg-input"
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="••••••••"
              required
              minLength={8}
              maxLength={64}
              autoComplete={
                mode === 'login' ? 'current-password' : 'new-password'
              }
            />
          </div>

          {mode === 'register' && (
            <div className="lg-field">
              <label className="lg-label">确认密码</label>
              <input
                className="lg-input"
                type="password"
                value={confirm}
                onChange={(e) => setConfirm(e.target.value)}
                placeholder="••••••••"
                required
                minLength={8}
                maxLength={64}
                autoComplete="new-password"
              />
            </div>
          )}

          {error && (
            <div className="lg-error">
              <span className="lg-error-text">! {error}</span>
            </div>
          )}

          <button className="lg-submit" type="submit" disabled={loading}>
            {loading
              ? '处理中…'
              : mode === 'login'
                ? '登录 →'
                : '创建账户 →'}
          </button>

          <div className="lg-reg">
            <span className="lg-reg-text">
              {mode === 'login' ? '还没有账号？' : '已有账号？'}
            </span>
            <button
              type="button"
              className="lg-reg-link"
              onClick={() => switchMode(mode === 'login' ? 'register' : 'login')}
            >
              {mode === 'login' ? '创建账户' : '去登录'}
            </button>
          </div>

          <div className="lg-foot">
            <span className="lg-ver">v0.1</span>
          </div>
        </form>
      </div>
    </div>
  )
}

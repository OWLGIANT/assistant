/** 登录/注册页:SPARK 风格分栏布局——左侧品牌区(光晕+口号+数据),右侧表单;移动端纵向堆叠 */
import { useEffect, useState } from 'react'
import { Navigate, useNavigate } from 'react-router-dom'
import { ApiError } from '@/services/http'
import { getUserConfig, login, register, sendEmailCode } from '@/services/auth'
import { useAuthStore } from '@/store/authStore'

type Mode = 'login' | 'register'

/** 429 响应体里带的距下次可发送秒数 */
function retryAfterOf(err: unknown): number {
  if (err instanceof ApiError) {
    const details = err.details as { retry_after?: number } | undefined
    return details?.retry_after ?? 60
  }
  return 60
}

export function LoginPage() {
  const [mode, setMode] = useState<Mode>('login')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [code, setCode] = useState('')
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [loading, setLoading] = useState(false)
  const [sending, setSending] = useState(false)
  const [countdown, setCountdown] = useState(0)
  const [needEmailCode, setNeedEmailCode] = useState(false)
  const setSession = useAuthStore((s) => s.setSession)
  const user = useAuthStore((s) => s.user)
  const token = useAuthStore((s) => s.token)
  const navigate = useNavigate()

  // 已登录的用户直接进入助手，不再显示登录表单
  if (user && token) return <Navigate to="/" replace />

  // 注册是否需要邮箱验证码由后端配置决定，未配置邮件服务时保持旧的直接注册流程
  useEffect(() => {
    getUserConfig()
      .then((cfg) => setNeedEmailCode(cfg.email_verification_enabled))
      .catch(() => setNeedEmailCode(false))
  }, [])

  // 发送按钮倒计时
  useEffect(() => {
    if (countdown <= 0) return
    const timer = setInterval(() => setCountdown((n) => Math.max(0, n - 1)), 1000)
    return () => clearInterval(timer)
  }, [countdown])

  async function handleSendCode() {
    setError('')
    setNotice('')
    if (!email) {
      setError('请先输入邮箱')
      return
    }
    setSending(true)
    try {
      const result = await sendEmailCode(email)
      setNotice(result.message)
      setCountdown(result.retry_after || 60)
    } catch (err) {
      setCountdown(retryAfterOf(err))
      setError(err instanceof ApiError ? err.message : '网络异常，请稍后重试')
    } finally {
      setSending(false)
    }
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setError('')
    setNotice('')

    if (mode === 'register' && password !== confirm) {
      setError('两次输入的密码不一致')
      return
    }
    if (mode === 'register' && needEmailCode && !code) {
      setError('请输入邮箱验证码')
      return
    }

    setLoading(true)
    try {
      if (mode === 'register') {
        await register({
          email,
          password,
          lang: 'zh',
          ...(needEmailCode ? { code } : {}),
        })
      }
      // 注册与登录都走登录接口：只有登录才会签发令牌
      const { user: loggedIn, token: issued } = await login({ email, password })
      setSession(loggedIn, issued)
      navigate('/')
    } catch (err) {
      // 增强错误提示
      let errorMsg = '网络异常，请稍后重试'
      if (err instanceof ApiError) {
        if (err.status === 401) {
          errorMsg = mode === 'login'
            ? '邮箱或密码错误，请检查后重试'
            : '账户已存在或密码错误'
        } else if (err.status === 422) {
          errorMsg = err.message || '请检查输入信息是否正确'
        } else if (err.status === 429) {
          errorMsg = '操作过于频繁，请稍后再试'
        } else if (err.status === 500) {
          errorMsg = '服务器错误，请稍后重试'
        } else if (err.status === 0) {
          errorMsg = '网络连接失败，请检查网络设置'
        } else {
          errorMsg = err.message
        }
      }
      setError(errorMsg)
    } finally {
      setLoading(false)
    }
  }

  function switchMode(next: Mode) {
    setMode(next)
    setError('')
    setNotice('')
    setConfirm('')
    setCode('')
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

          {mode === 'register' && needEmailCode && (
            <div className="lg-field">
              <label className="lg-label">邮箱验证码</label>
              <div className="lg-code-row">
                <input
                  className="lg-input"
                  type="text"
                  inputMode="numeric"
                  value={code}
                  onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))}
                  placeholder="6 位数字"
                  required
                  maxLength={6}
                  autoComplete="one-time-code"
                />
                <button
                  type="button"
                  className="lg-code-btn"
                  onClick={handleSendCode}
                  disabled={sending || countdown > 0}
                >
                  {sending
                    ? '发送中…'
                    : countdown > 0
                      ? `${countdown}s`
                      : '发送验证码'}
                </button>
              </div>
            </div>
          )}

          {error && (
            <div className="lg-error">
              <span className="lg-error-text">! {error}</span>
            </div>
          )}
          {!error && notice && (
            <div className="lg-notice">
              <span className="lg-notice-text">✓ {notice}</span>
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

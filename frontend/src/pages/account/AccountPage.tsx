import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { AccountLayout } from '@/components/AccountLayout'
import { deleteCurrentUser, signOut } from '@/services/auth'
import { savePreferences, useLanguage } from '@/services/preferences'
import { useAuthStore } from '@/store/authStore'

export function AccountPage() {
  const user = useAuthStore((s) => s.user)
  const navigate = useNavigate()
  const t = useLanguage()
  const [currentPassword, setCurrentPassword] = useState('')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [notice, setNotice] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const [deleteEmail, setDeleteEmail] = useState('')
  if (!user) return null
  const joined = Date.parse(user.created_at)

  async function changePassword(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    setNotice('')
    if (password !== confirm) {
      setError(t('两次密码不一致', 'Passwords do not match'))
      return
    }
    setBusy(true)
    try {
      await savePreferences({ password, current_password: currentPassword })
      setCurrentPassword('')
      setPassword('')
      setConfirm('')
      setNotice(t('密码已更新，其他设备已退出登录。', 'Password updated. Other devices have been signed out.'))
    } catch (err) {
      setError(err instanceof Error ? err.message : t('修改密码失败', 'Could not change password'))
    } finally {
      setBusy(false)
    }
  }

  async function removeAccount() {
    if (deleteEmail !== user?.email) return
    setBusy(true)
    try {
      await deleteCurrentUser()
      useAuthStore.getState().clear()
      navigate('/login', { replace: true })
    } catch (err) {
      setError(err instanceof Error ? err.message : t('注销失败', 'Could not delete account'))
      setBusy(false)
    }
  }

  return (
    <AccountLayout title={t('我的账户', 'My account')}>
      <section className="account-section">
        <h2>{t('账户信息', 'Account information')}</h2>
        <div className="account-row"><span>{t('邮箱', 'Email')}</span><strong>{user.email}</strong></div>
        <div className="account-row"><span>{t('用户 ID', 'User ID')}</span><code>{user.id}</code></div>
        <div className="account-row"><span>{t('注册时间', 'Joined')}</span><span>{Number.isFinite(joined) ? new Date(joined).toLocaleString(user.lang === 'en' ? 'en-US' : 'zh-CN') : '—'}</span></div>
      </section>

      <section className="account-section">
        <h2>{t('修改密码', 'Change password')}</h2>
        <p className="account-description">{t('修改成功后会注销其他设备的登录会话。', 'Changing your password signs out your other devices.')}</p>
        <form className="account-form" onSubmit={changePassword}>
          <label>{t('当前密码', 'Current password')}<input type="password" autoComplete="current-password" required value={currentPassword} onChange={(e) => setCurrentPassword(e.target.value)} /></label>
          <label>{t('新密码', 'New password')}<input type="password" autoComplete="new-password" required minLength={8} maxLength={64} value={password} onChange={(e) => setPassword(e.target.value)} /></label>
          <label>{t('确认新密码', 'Confirm new password')}<input type="password" autoComplete="new-password" required minLength={8} maxLength={64} value={confirm} onChange={(e) => setConfirm(e.target.value)} /></label>
          <button className="account-primary" disabled={busy} type="submit">{t('更新密码', 'Update password')}</button>
        </form>
        {notice && <p className="account-success" role="status">{notice}</p>}
      </section>

      <section className="account-section">
        <div className="account-row">
          <div><h2>{t('登录会话', 'Sign-in session')}</h2><p className="account-description">{t('退出当前设备。', 'Sign out of this device.')}</p></div>
          <button className="account-button" disabled={busy} onClick={async () => { setBusy(true); await signOut(); navigate('/login', { replace: true }) }}>{t('退出登录', 'Sign out')}</button>
        </div>
        <div className="account-row">
          <div><h2>{t('注销账户', 'Delete account')}</h2><p className="account-description">{t('永久注销账户，无法恢复登录。', 'Permanently delete your account and revoke access.')}</p></div>
          <button className="account-danger" disabled={busy} onClick={() => setDeleting(!deleting)}>{t('注销账户', 'Delete account')}</button>
        </div>
        {deleting && <div className="account-form">
          <label>{t('请输入当前邮箱以确认注销', 'Enter your email to confirm deletion')}<input value={deleteEmail} onChange={(e) => setDeleteEmail(e.target.value)} placeholder={user.email} /></label>
          <div className="account-actions"><button className="account-button" disabled={busy} onClick={() => setDeleting(false)}>{t('取消', 'Cancel')}</button><button className="account-danger" disabled={busy || deleteEmail !== user.email} onClick={() => void removeAccount()}>{t('确认注销', 'Confirm deletion')}</button></div>
        </div>}
        {error && <p className="account-error" role="alert">{error}</p>}
      </section>
    </AccountLayout>
  )
}

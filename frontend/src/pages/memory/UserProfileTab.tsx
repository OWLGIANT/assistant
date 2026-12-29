/** 用户画像管理标签页 */
import { useEffect, useState } from 'react'
import type { UserProfile } from '@/types/memory'
import { getUserProfile, updateUserProfile } from '@/services/memory'

export function UserProfileTab() {
  const [profile, setProfile] = useState<UserProfile>({
    user_id: '',
    role: '',
    skills: [],
    preferences: [],
    background: '',
  })
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [message, setMessage] = useState<{ type: 'success' | 'error'; text: string } | null>(null)

  const [newSkill, setNewSkill] = useState('')
  const [newPreference, setNewPreference] = useState('')

  useEffect(() => {
    loadProfile()
  }, [])

  const loadProfile = async () => {
    try {
      setLoading(true)
      const data = await getUserProfile()
      setProfile(data)
    } catch (error) {
      console.error('Failed to load profile:', error)
      setMessage({ type: 'error', text: '加载用户画像失败' })
    } finally {
      setLoading(false)
    }
  }

  const handleSave = async () => {
    try {
      setSaving(true)
      await updateUserProfile(profile)
      setMessage({ type: 'success', text: '保存成功' })
      setTimeout(() => setMessage(null), 3000)
    } catch (error) {
      console.error('Failed to save profile:', error)
      setMessage({ type: 'error', text: '保存失败，请重试' })
    } finally {
      setSaving(false)
    }
  }

  const addSkill = () => {
    if (newSkill.trim() && !profile.skills?.includes(newSkill.trim())) {
      setProfile({
        ...profile,
        skills: [...(profile.skills || []), newSkill.trim()],
      })
      setNewSkill('')
    }
  }

  const removeSkill = (skill: string) => {
    setProfile({
      ...profile,
      skills: profile.skills?.filter(s => s !== skill) || [],
    })
  }

  const addPreference = () => {
    if (newPreference.trim() && !profile.preferences?.includes(newPreference.trim())) {
      setProfile({
        ...profile,
        preferences: [...(profile.preferences || []), newPreference.trim()],
      })
      setNewPreference('')
    }
  }

  const removePreference = (pref: string) => {
    setProfile({
      ...profile,
      preferences: profile.preferences?.filter(p => p !== pref) || [],
    })
  }

  if (loading) {
    return (
      <div className="profile-loading">
        <div className="loading-spinner"></div>
        <p>加载中...</p>
      </div>
    )
  }

  return (
    <div className="user-profile-tab">
      {message && (
        <div className={`profile-message ${message.type === 'success' ? 'message-success' : 'message-error'}`}>
          {message.text}
        </div>
      )}

      <div className="profile-section">
        <h3 className="profile-section-title">👤 个人信息</h3>

        <div className="profile-field">
          <label className="profile-label">角色</label>
          <input
            type="text"
            className="profile-input"
            placeholder="例如：软件工程师、产品经理、学生"
            value={profile.role || ''}
            onChange={(e) => setProfile({ ...profile, role: e.target.value })}
          />
          <p className="profile-hint">你的职业或角色，帮助 AI 更好地理解你的背景</p>
        </div>
      </div>

      <div className="profile-section">
        <h3 className="profile-section-title">🎯 技能领域</h3>

        <div className="profile-tags">
          {profile.skills?.map((skill) => (
            <span key={skill} className="profile-tag">
              {skill}
              <button
                type="button"
                className="tag-remove"
                onClick={() => removeSkill(skill)}
                aria-label="删除"
              >
                ×
              </button>
            </span>
          ))}
        </div>

        <div className="profile-add-row">
          <input
            type="text"
            className="profile-input-inline"
            placeholder="添加技能，例如：Go, Python, React"
            value={newSkill}
            onChange={(e) => setNewSkill(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && addSkill()}
          />
          <button
            type="button"
            className="profile-btn-add"
            onClick={addSkill}
          >
            + 添加
          </button>
        </div>
        <p className="profile-hint">你熟悉的编程语言、技术栈或专业领域</p>
      </div>

      <div className="profile-section">
        <h3 className="profile-section-title">⚙️ 偏好设置</h3>

        <div className="profile-list">
          {profile.preferences?.map((pref) => (
            <div key={pref} className="profile-list-item">
              <span className="list-item-bullet">•</span>
              <span className="list-item-text">{pref}</span>
              <button
                type="button"
                className="list-item-remove"
                onClick={() => removePreference(pref)}
                aria-label="删除"
              >
                ×
              </button>
            </div>
          ))}
        </div>

        <div className="profile-add-row">
          <input
            type="text"
            className="profile-input-inline"
            placeholder="添加偏好，例如：喜欢简洁的回答"
            value={newPreference}
            onChange={(e) => setNewPreference(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && addPreference()}
          />
          <button
            type="button"
            className="profile-btn-add"
            onClick={addPreference}
          >
            + 添加
          </button>
        </div>
        <p className="profile-hint">你的沟通偏好、关注重点等</p>
      </div>

      <div className="profile-section">
        <h3 className="profile-section-title">📝 背景描述</h3>

        <textarea
          className="profile-textarea"
          placeholder="简要描述你的背景、经历或其他相关信息..."
          rows={5}
          value={profile.background || ''}
          onChange={(e) => setProfile({ ...profile, background: e.target.value })}
        />
        <p className="profile-hint">详细的背景信息，帮助 AI 提供更个性化的回答</p>
      </div>

      <div className="profile-actions">
        <button
          type="button"
          className="profile-btn-save"
          onClick={handleSave}
          disabled={saving}
        >
          {saving ? '保存中...' : '保存更改'}
        </button>
      </div>
    </div>
  )
}

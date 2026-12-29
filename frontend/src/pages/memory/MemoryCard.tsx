/** 增强的记忆卡片组件 - 显示评分、来源、衰减状态等信息 */
import { useState } from 'react'
import type { MemoryItem } from '@/types/memory'

interface MemoryCardProps {
  memory: MemoryItem
  onEdit: (memory: MemoryItem) => void
  onDelete: (id: number) => void
}

const TYPE_LABELS: Record<string, string> = {
  fact: '事实',
  preference: '偏好',
  rule: '规则',
  project: '项目',
}

const STATUS_LABELS: Record<string, { text: string; className: string }> = {
  active: { text: '生效中', className: 'memory-status-active' },
  tentative: { text: '待确认', className: 'memory-status-tentative' },
  retracted: { text: '已删除', className: 'memory-status-retracted' },
  superseded: { text: '已更新', className: 'memory-status-retracted' },
}

const DECAY_STATUS_LABELS: Record<string, { text: string; className: string }> = {
  active: { text: '活跃', className: 'decay-status-active' },
  decaying: { text: '衰减中', className: 'decay-status-decaying' },
  expired: { text: '已过期', className: 'decay-status-expired' },
}

/** 获取评分对应的颜色类名 */
function getScoreClassName(score: number): string {
  if (score >= 90) return 'score-excellent'
  if (score >= 80) return 'score-good'
  if (score >= 60) return 'score-medium'
  if (score >= 40) return 'score-low'
  return 'score-verylow'
}

/** 格式化时间为相对时间 */
function formatRelativeTime(dateString: string): string {
  const date = new Date(dateString)
  const now = new Date()
  const diffMs = now.getTime() - date.getTime()
  const diffDays = Math.floor(diffMs / (1000 * 60 * 60 * 24))

  if (diffDays === 0) return '今天'
  if (diffDays === 1) return '昨天'
  if (diffDays < 7) return `${diffDays}天前`
  if (diffDays < 30) return `${Math.floor(diffDays / 7)}周前`
  if (diffDays < 365) return `${Math.floor(diffDays / 30)}个月前`
  return `${Math.floor(diffDays / 365)}年前`
}

export function MemoryCard({ memory, onEdit, onDelete }: MemoryCardProps) {
  const [showConfirm, setShowConfirm] = useState(false)

  const statusInfo = STATUS_LABELS[memory.status] || { text: memory.status, className: '' }
  const decayStatusInfo = memory.decay_status
    ? DECAY_STATUS_LABELS[memory.decay_status]
    : null

  const handleDelete = () => {
    if (showConfirm) {
      onDelete(memory.id)
      setShowConfirm(false)
    } else {
      setShowConfirm(true)
      setTimeout(() => setShowConfirm(false), 3000)
    }
  }

  return (
    <div className="memory-card">
      {/* 顶部标签行 */}
      <div className="memory-card-header">
        <div className="memory-card-badges">
          {/* 重要性评分 */}
          {memory.importance_score !== undefined && (
            <span className={`memory-score ${getScoreClassName(memory.importance_score)}`}>
              {memory.importance_score}
            </span>
          )}

          {/* 记忆类型 */}
          <span className="memory-type-badge">
            {TYPE_LABELS[memory.memory_type] || memory.memory_type}
          </span>

          {/* 状态 */}
          <span className={`memory-status-badge ${statusInfo.className}`}>
            {statusInfo.text}
          </span>

          {/* 衰减状态 */}
          {decayStatusInfo && (
            <span className={`memory-decay-badge ${decayStatusInfo.className}`}>
              {decayStatusInfo.text}
            </span>
          )}

          {/* 来源标识 */}
          {memory.source && (
            <span className={`memory-source-badge ${memory.source === 'auto_extracted' ? 'source-auto' : 'source-manual'}`}>
              {memory.source === 'auto_extracted' ? '🤖 自动提取' : '👤 手动添加'}
            </span>
          )}
        </div>
      </div>

      {/* 记忆内容 */}
      <div className="memory-card-content">
        {memory.content}
      </div>

      {/* 底部信息行 */}
      <div className="memory-card-footer">
        <div className="memory-card-meta">
          {/* 最后访问时间 */}
          {memory.last_accessed_at && (
            <span className="memory-meta-item">
              📅 {formatRelativeTime(memory.last_accessed_at)}访问
            </span>
          )}

          {/* 访问次数 */}
          {memory.access_count !== undefined && memory.access_count > 0 && (
            <span className="memory-meta-item">
              · 访问 {memory.access_count} 次
            </span>
          )}

          {/* 创建时间 */}
          <span className="memory-meta-item memory-meta-secondary">
            创建于 {formatRelativeTime(memory.created_at)}
          </span>
        </div>

        {/* 操作按钮 */}
        <div className="memory-card-actions">
          <button
            type="button"
            className="memory-action-btn memory-action-edit"
            onClick={() => onEdit(memory)}
          >
            编辑
          </button>
          <button
            type="button"
            className={`memory-action-btn memory-action-delete ${showConfirm ? 'confirm' : ''}`}
            onClick={handleDelete}
          >
            {showConfirm ? '确认删除?' : '删除'}
          </button>
        </div>
      </div>
    </div>
  )
}

/** 记忆统计仪表板标签页 */
import { useEffect, useState } from 'react'
import type { MemoryStats } from '@/types/memory'
import { getMemoryStats } from '@/services/memory'

export function MemoryStatsTab() {
  const [stats, setStats] = useState<MemoryStats | null>(null)
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    loadStats()
  }, [])

  const loadStats = async () => {
    try {
      setLoading(true)
      const data = await getMemoryStats()
      setStats(data)
    } catch (error) {
      console.error('Failed to load stats:', error)
    } finally {
      setLoading(false)
    }
  }

  if (loading) {
    return (
      <div className="stats-loading">
        <div className="loading-spinner"></div>
        <p>加载中...</p>
      </div>
    )
  }

  if (!stats) {
    return (
      <div className="stats-empty">
        <p>暂无统计数据</p>
      </div>
    )
  }

  const activeRate = stats.total > 0 ? Math.round((stats.active / stats.total) * 100) : 0

  return (
    <div className="memory-stats-tab">
      {/* 概览卡片 */}
      <section className="stats-section">
        <h3 className="stats-section-title">📈 概览</h3>
        <div className="stats-overview">
          <div className="stat-card">
            <div className="stat-value">{stats.total}</div>
            <div className="stat-label">总计</div>
          </div>
          <div className="stat-card">
            <div className="stat-value stat-value-active">{stats.active}</div>
            <div className="stat-label">活跃</div>
          </div>
          <div className="stat-card">
            <div className="stat-value stat-value-new">{stats.this_week}</div>
            <div className="stat-label">本周新增</div>
          </div>
          <div className="stat-card">
            <div className="stat-value stat-value-rate">{activeRate}%</div>
            <div className="stat-label">活跃率</div>
          </div>
        </div>
      </section>

      {/* 类型分布 */}
      <section className="stats-section">
        <h3 className="stats-section-title">📊 类型分布</h3>
        <div className="stats-distribution">
          {Object.entries(stats.by_type).map(([type, count]) => {
            const percentage = stats.total > 0 ? Math.round((count / stats.total) * 100) : 0
            const typeLabel = {
              fact: '事实',
              preference: '偏好',
              rule: '规则',
              project: '项目',
            }[type] || type

            return (
              <div key={type} className="distribution-item">
                <div className="distribution-header">
                  <span className="distribution-label">{typeLabel}</span>
                  <span className="distribution-count">{percentage}% ({count}条)</span>
                </div>
                <div className="distribution-bar">
                  <div
                    className={`distribution-fill distribution-fill-${type}`}
                    style={{ width: `${percentage}%` }}
                  />
                </div>
              </div>
            )
          })}
        </div>
      </section>

      {/* 来源分布 */}
      <section className="stats-section">
        <h3 className="stats-section-title">🔍 来源分布</h3>
        <div className="stats-distribution">
          {Object.entries(stats.by_source).map(([source, count]) => {
            const percentage = stats.total > 0 ? Math.round((count / stats.total) * 100) : 0
            const sourceLabel = {
              user_asserted: '手动添加',
              auto_extracted: '自动提取',
            }[source] || source

            return (
              <div key={source} className="distribution-item">
                <div className="distribution-header">
                  <span className="distribution-label">
                    {source === 'auto_extracted' ? '🤖' : '👤'} {sourceLabel}
                  </span>
                  <span className="distribution-count">{percentage}% ({count}条)</span>
                </div>
                <div className="distribution-bar">
                  <div
                    className={`distribution-fill distribution-fill-source-${source === 'auto_extracted' ? 'auto' : 'manual'}`}
                    style={{ width: `${percentage}%` }}
                  />
                </div>
              </div>
            )
          })}
        </div>
      </section>

      {/* 最近活跃 */}
      <section className="stats-section">
        <h3 className="stats-section-title">📅 最近活跃</h3>
        <div className="stats-activity">
          <div className="activity-item">
            <span className="activity-label">本周</span>
            <span className="activity-value">{stats.this_week} 条</span>
          </div>
          <div className="activity-item">
            <span className="activity-label">本月</span>
            <span className="activity-value">
              {/* 暂时显示为本周的 4 倍作为估算 */}
              {stats.this_week * 4} 条
            </span>
          </div>
          <div className="activity-item">
            <span className="activity-label">总计</span>
            <span className="activity-value">{stats.total} 条</span>
          </div>
        </div>
      </section>

      {/* 健康指标 */}
      <section className="stats-section">
        <h3 className="stats-section-title">💡 健康指标</h3>
        <div className="stats-health">
          <div className="health-item">
            <div className="health-indicator">
              {activeRate >= 80 && <span className="health-status health-good">✓ 良好</span>}
              {activeRate >= 50 && activeRate < 80 && <span className="health-status health-medium">⚠ 中等</span>}
              {activeRate < 50 && <span className="health-status health-poor">✗ 需优化</span>}
            </div>
            <p className="health-desc">
              {activeRate >= 80 && '记忆活跃度很高，系统运行良好'}
              {activeRate >= 50 && activeRate < 80 && '有较多记忆未被使用，建议定期清理'}
              {activeRate < 50 && '大量记忆处于衰减状态，建议清理过期内容'}
            </p>
          </div>
        </div>
      </section>
    </div>
  )
}

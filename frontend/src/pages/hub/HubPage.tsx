/** Agent 能力中心:后端连通状态 + Agents 列表 + 能力宫格导航(对齐 spark-uni agent-hub)
 *
 * Agents 列表目前为空:后端 Agent 管理接口就绪后接入即可。
 */
import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { request } from '@/services/http'

type HealthState = 'pending' | 'ok' | 'bad'

interface HubCell {
  title: string
  desc: string
  icon: string
  path: string | null // null = 后端能力未就绪,点击无跳转
}

const GRID: HubCell[] = [
  { title: '对话', desc: '流式问答', icon: '💬', path: '/' },
  { title: '记忆', desc: '长期记忆管理', icon: '🧠', path: '/memory' },
  { title: '知识库', desc: '资料入库与检索测试', icon: '📖', path: '/knowledge' },
  { title: '工具与 MCP', desc: '细粒度启停与参数', icon: '🎛️', path: '/tools' },
  { title: '模型端点', desc: '自带模型服务接入', icon: '🔌', path: '/models' },
  { title: '评估', desc: '评测运行记录', icon: '🎯', path: null },
  { title: '指标', desc: '用量与调用记录', icon: '📊', path: '/usage' },
  { title: '执行记录', desc: 'LLM 调用与任务执行明细', icon: '🧾', path: '/executions' },
  { title: '追踪', desc: '执行链路', icon: '📈', path: '/trace' },
  { title: '任务', desc: '后台与定时任务', icon: '📋', path: '/tasks' },
]

export function HubPage() {
  const navigate = useNavigate()
  const [health, setHealth] = useState<HealthState>('pending')

  const refresh = useCallback(async () => {
    setHealth('pending')
    try {
      await request('/v1/ping', { method: 'GET', timeoutMs: 5000 })
      setHealth('ok')
    } catch {
      setHealth('bad')
    }
  }, [])

  useEffect(() => {
    void refresh()
  }, [refresh])

  return (
    <div className="hub-root">
      <div className="hub-header">
        <button className="hub-back" onClick={() => navigate('/')}>←</button>
        <span className="hub-title">能力中心</span>
      </div>

      <div className="hub-content">
        {/* 后端连通状态 */}
        <div className={`hub-health hub-health-${health}`}>
          <span className="hub-health-dot" />
          <span className="hub-health-text">
            {health === 'pending' ? '后端检测中…' : health === 'ok' ? '后端已连接' : '后端不可达'}
          </span>
          <button className="hub-health-refresh" onClick={() => void refresh()}>↻</button>
        </div>

        {/* Agents 列表 */}
        <div className="hub-section">Agents</div>
        <div className="hub-empty">暂无 Agent（后端 Agent 管理接口就绪后展示）</div>

        {/* 能力宫格 */}
        <div className="hub-section">能力面</div>
        <div className="hub-grid">
          {GRID.map((cell) => (
            <button
              key={cell.title}
              className={`hub-cell${cell.path ? '' : ' hub-cell-disabled'}`}
              onClick={() => cell.path && navigate(cell.path)}
            >
              <span className="hub-cell-icon">{cell.icon}</span>
              <span className="hub-cell-title">{cell.title}</span>
              <span className="hub-cell-desc">{cell.desc}</span>
            </button>
          ))}
        </div>
      </div>
    </div>
  )
}

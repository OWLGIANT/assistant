/** 执行记录页面 */
import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Card,
  Statistic,
  Row,
  Col,
  Button,
  Table,
  Tag,
  Space,
  Spin,
  Alert,
  Select,
  Modal,
} from 'antd'
import { ArrowLeftOutlined, ReloadOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'

import {
  getExecutions,
  getExecutionStats,
  getExecution,
} from '@/services/execution'
import type {
  ExecutionRecord,
  ExecutionStats,
  ExecutionType,
  ExecutionStatus,
} from '@/types/execution'
import '../usage/usage.css'

const { Option } = Select

// 状态标签颜色映射
const STATUS_COLORS: Record<ExecutionStatus, string> = {
  pending: 'default',
  claimed: 'processing',
  running: 'processing',
  completed: 'success',
  failed: 'error',
  timeout: 'warning',
  cancelled: 'default',
}

// 状态文本映射
const STATUS_TEXT: Record<ExecutionStatus, string> = {
  pending: '等待',
  claimed: '已领取',
  running: '执行中',
  completed: '已完成',
  failed: '失败',
  timeout: '超时',
  cancelled: '已取消',
}

// 类型文本映射
const TYPE_TEXT: Record<ExecutionType, string> = {
  llm_call: 'LLM 调用',
  background_task: '后台任务',
  workflow: '工作流',
  tool_call: '工具调用',
}

function formatTokens(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(2)}M`
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}k`
  return n.toLocaleString()
}

function formatTime(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  const now = new Date()
  const diff = now.getTime() - date.getTime()
  const hours = Math.floor(diff / (1000 * 60 * 60))

  if (hours < 1) return '刚刚'
  if (hours < 24) return `${hours} 小时前`

  return date.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

export function ExecutionPage({ embedded = false }: { embedded?: boolean } = {}) {
  const navigate = useNavigate()

  // 状态管理
  const [executions, setExecutions] = useState<ExecutionRecord[]>([])
  const [stats, setStats] = useState<ExecutionStats | null>(null)
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [limit] = useState(20)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  // 筛选条件
  const [filterType, setFilterType] = useState<ExecutionType | undefined>()
  const [filterStatus, setFilterStatus] = useState<ExecutionStatus | undefined>()

  // 详情弹窗
  const [detailVisible, setDetailVisible] = useState(false)
  const [detailRecord, setDetailRecord] = useState<ExecutionRecord | null>(null)
  const [detailLoading, setDetailLoading] = useState(false)

  // 加载数据
  const loadData = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      const [execResp, statsResp] = await Promise.all([
        getExecutions({
          type: filterType,
          status: filterStatus,
          page,
          limit,
        }),
        getExecutionStats(),
      ])
      setExecutions(execResp.items)
      setTotal(execResp.total)
      setStats(statsResp)
    } catch (err) {
      setError(err instanceof Error ? err.message : '请求失败，请稍后重试')
    } finally {
      setLoading(false)
    }
  }, [filterType, filterStatus, page, limit])

  useEffect(() => {
    void loadData()
  }, [loadData])

  // 查看详情
  const showDetail = async (record: ExecutionRecord) => {
    setDetailLoading(true)
    setDetailVisible(true)
    try {
      const detail = await getExecution(record.execution_id)
      setDetailRecord(detail)
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载详情失败')
      setDetailVisible(false)
    } finally {
      setDetailLoading(false)
    }
  }

  // 表格列定义
  const columns: ColumnsType<ExecutionRecord> = [
    {
      title: '类型',
      dataIndex: 'type',
      key: 'type',
      width: 120,
      render: (type: ExecutionType) => TYPE_TEXT[type] || type,
    },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      width: 100,
      render: (status: ExecutionStatus) => (
        <Tag color={STATUS_COLORS[status]}>{STATUS_TEXT[status]}</Tag>
      ),
    },
    {
      title: '模型/Agent',
      key: 'model_agent',
      width: 150,
      render: (_, record) => record.model || record.agent || '-',
    },
    {
      title: 'Token',
      key: 'tokens',
      width: 100,
      render: (_, record) => {
        const total = record.input_tokens + record.output_tokens +
                     record.cache_read_tokens + record.cache_creation_tokens +
                     record.reasoning_tokens
        return formatTokens(total)
      },
    },
    {
      title: '成本',
      dataIndex: 'actual_cost_usd',
      key: 'cost',
      width: 100,
      render: (cost: number) => cost > 0 ? `$${cost.toFixed(4)}` : '-',
    },
    {
      title: '耗时',
      dataIndex: 'duration_ms',
      key: 'duration',
      width: 100,
      render: (ms?: number) => ms ? `${(ms / 1000).toFixed(2)}s` : '-',
    },
    {
      title: '时间',
      dataIndex: 'created_at',
      key: 'created_at',
      width: 150,
      render: (time: string) => formatTime(time),
    },
    {
      title: '操作',
      key: 'action',
      width: 80,
      render: (_, record) => (
        <Button type="link" size="small" onClick={() => showDetail(record)}>
          详情
        </Button>
      ),
    },
  ]

  return (
    <div className="usage-page">
      {/* 页头 */}
      <div className="usage-header">
        <Space size="middle">
          {!embedded && (
            <Button
              icon={<ArrowLeftOutlined />}
              onClick={() => navigate('/hub')}
              type="text"
            >
              返回
            </Button>
          )}
          {!embedded && <h1 className="usage-header-title">执行记录</h1>}
        </Space>
        <Button
          icon={<ReloadOutlined />}
          onClick={() => void loadData()}
          loading={loading}
        >
          刷新
        </Button>
      </div>

      <div className="usage-content">
        {error && (
          <Alert
            message={error}
            type="error"
            closable
            style={{ marginBottom: 24 }}
          />
        )}

        <Spin spinning={loading}>
          {/* 筛选器 */}
          <Card style={{ marginBottom: 16 }}>
            <Space className="execution-filters" size="middle">
              <span>类型：</span>
              <Select
                style={{ width: 150 }}
                placeholder="全部类型"
                allowClear
                value={filterType}
                onChange={setFilterType}
              >
                <Option value="llm_call">LLM 调用</Option>
                <Option value="background_task">后台任务</Option>
                <Option value="workflow">工作流</Option>
                <Option value="tool_call">工具调用</Option>
              </Select>

              <span>状态：</span>
              <Select
                style={{ width: 120 }}
                placeholder="全部状态"
                allowClear
                value={filterStatus}
                onChange={setFilterStatus}
              >
                <Option value="pending">等待</Option>
                <Option value="running">执行中</Option>
                <Option value="completed">已完成</Option>
                <Option value="failed">失败</Option>
              </Select>
            </Space>
          </Card>

          {/* 统计卡片 */}
          {stats && (
            <Row gutter={16} style={{ marginBottom: 24 }}>
              <Col xs={24} sm={12} lg={6}>
                <Card className="usage-stat-card">
                  <Statistic
                    title="总执行次数"
                    value={stats.total_executions}
                    suffix="次"
                    valueStyle={{ fontSize: 32, fontWeight: 700 }}
                  />
                </Card>
              </Col>
              <Col xs={24} sm={12} lg={6}>
                <Card className="usage-stat-card">
                  <Statistic
                    title="总 Token"
                    value={formatTokens(stats.total_tokens)}
                    valueStyle={{ fontSize: 32, fontWeight: 700 }}
                  />
                </Card>
              </Col>
              <Col xs={24} sm={12} lg={6}>
                <Card className="usage-stat-card">
                  <Statistic
                    title="总成本"
                    value={stats.total_cost}
                    prefix="$"
                    precision={2}
                    valueStyle={{ fontSize: 32, fontWeight: 700 }}
                  />
                </Card>
              </Col>
              <Col xs={24} sm={12} lg={6}>
                <Card className="usage-stat-card">
                  <Statistic
                    title="平均耗时"
                    value={(stats.avg_duration_ms / 1000).toFixed(2)}
                    suffix="秒"
                    valueStyle={{ fontSize: 32, fontWeight: 700 }}
                  />
                </Card>
              </Col>
            </Row>
          )}

          {/* 执行记录表格 */}
          <Card title={`执行记录（共 ${total} 条）`}>
            <Table
              scroll={{ x: 'max-content' }}
              columns={columns}
              dataSource={executions}
              rowKey="id"
              pagination={{
                current: page,
                pageSize: limit,
                total,
                onChange: setPage,
                showSizeChanger: false,
                showTotal: (t) => `共 ${t} 条`,
              }}
              loading={loading}
            />
          </Card>
        </Spin>
      </div>

      {/* 详情弹窗 */}
      <Modal
        title="执行记录详情"
        open={detailVisible}
        onCancel={() => setDetailVisible(false)}
        footer={[
          <Button key="close" onClick={() => setDetailVisible(false)}>
            关闭
          </Button>,
        ]}
        width={800}
      >
        {detailLoading ? (
          <Spin />
        ) : detailRecord ? (
          <div>
            <Row gutter={[16, 16]}>
              <Col span={12}>
                <strong>执行 ID：</strong>
                <div>{detailRecord.execution_id}</div>
              </Col>
              <Col span={12}>
                <strong>类型：</strong>
                <div>{TYPE_TEXT[detailRecord.type]}</div>
              </Col>
              <Col span={12}>
                <strong>状态：</strong>
                <div>
                  <Tag color={STATUS_COLORS[detailRecord.status]}>
                    {STATUS_TEXT[detailRecord.status]}
                  </Tag>
                </div>
              </Col>
              <Col span={12}>
                <strong>进度：</strong>
                <div>{detailRecord.progress}%</div>
              </Col>
              {detailRecord.model && (
                <Col span={12}>
                  <strong>模型：</strong>
                  <div>{detailRecord.model}</div>
                </Col>
              )}
              {detailRecord.agent && (
                <Col span={12}>
                  <strong>Agent：</strong>
                  <div>{detailRecord.agent}</div>
                </Col>
              )}
              <Col span={24}>
                <strong>Token 使用：</strong>
                <div>
                  输入：{formatTokens(detailRecord.input_tokens)} /
                  输出：{formatTokens(detailRecord.output_tokens)} /
                  缓存读：{formatTokens(detailRecord.cache_read_tokens)} /
                  缓存写：{formatTokens(detailRecord.cache_creation_tokens)}
                </div>
              </Col>
              <Col span={12}>
                <strong>估算成本：</strong>
                <div>${detailRecord.estimated_cost_usd.toFixed(6)}</div>
              </Col>
              <Col span={12}>
                <strong>实际成本：</strong>
                <div>${detailRecord.actual_cost_usd.toFixed(6)}</div>
              </Col>
              {detailRecord.duration_ms && (
                <Col span={12}>
                  <strong>执行耗时：</strong>
                  <div>{(detailRecord.duration_ms / 1000).toFixed(2)} 秒</div>
                </Col>
              )}
              <Col span={12}>
                <strong>创建时间：</strong>
                <div>{new Date(detailRecord.created_at).toLocaleString('zh-CN')}</div>
              </Col>
              {detailRecord.error && (
                <Col span={24}>
                  <strong>错误信息：</strong>
                  <div style={{ color: 'red', whiteSpace: 'pre-wrap' }}>
                    {detailRecord.error}
                  </div>
                </Col>
              )}
              {detailRecord.logs && (
                <Col span={24}>
                  <strong>执行日志：</strong>
                  <div style={{
                    background: '#f5f5f5',
                    padding: 12,
                    borderRadius: 4,
                    maxHeight: 300,
                    overflow: 'auto',
                    whiteSpace: 'pre-wrap',
                    fontFamily: 'monospace',
                    fontSize: 12,
                  }}>
                    {detailRecord.logs}
                  </div>
                </Col>
              )}
            </Row>
          </div>
        ) : null}
      </Modal>
    </div>
  )
}

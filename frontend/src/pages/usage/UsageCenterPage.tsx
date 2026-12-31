/** 用量与执行中心：合并原"指标"与"执行记录"两个入口。
 *
 * 概览 Tab：统计卡片 + 用量趋势 + 最近调用记录（原 UsagePage）
 * 明细 Tab：LLM 调用与任务执行的筛选表格 + 详情（原 ExecutionPage）
 * 两份数据同源（execution_records），合并避免功能重复。
 */
import { useNavigate } from 'react-router-dom'
import { Button, Space, Tabs } from 'antd'
import { ArrowLeftOutlined } from '@ant-design/icons'

import { UsagePage } from './UsagePage'
import { ExecutionPage } from '../execution/ExecutionPage'

export function UsageCenterPage({ initialTab = 'overview' }: { initialTab?: 'overview' | 'executions' } = {}) {
  const navigate = useNavigate()
  return (
    <div className="usage-page">
      <div className="usage-header">
        <Space size="middle">
          <Button icon={<ArrowLeftOutlined />} onClick={() => navigate('/hub')} type="text">
            返回
          </Button>
          <h1 className="usage-header-title">用量与执行</h1>
        </Space>
      </div>
      <div className="usage-content">
        <Tabs
          defaultActiveKey={initialTab}
          items={[
            {
              key: 'overview',
              label: '概览',
              children: <UsagePage embedded />,
            },
            {
              key: 'executions',
              label: '执行明细',
              children: <ExecutionPage embedded />,
            },
          ]}
        />
      </div>
    </div>
  )
}

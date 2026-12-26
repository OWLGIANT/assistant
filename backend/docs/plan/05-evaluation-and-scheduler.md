# 评估与调度模块设计方案

## 📋 目录
- [评估模块](#评估模块)
- [调度模块](#调度模块)

---

# 评估模块

## 概述

### 目标
提供 Web UI 界面来运行和管理知识库检索评估，支持：
1. **评测集管理**：上传、编辑评测集
2. **批量测试**：一键运行评估
3. **结果可视化**：图表展示指标
4. **参数对比**：A/B 测试不同配置

### 现有基础

**后端已实现**：
- `pkg/knowledge/retrieve/evaluation.go` - 评估逻辑
- `cmd/eval-knowledge/` - CLI 工具
- 评估指标：Recall、Precision、MRR、NDCG

**缺失**：
- Web UI 界面
- 评测集管理 API
- 评估任务管理

---

## 核心功能

### 1. 评测集管理

**功能**：
- 上传 JSONL 评测集文件
- 在线编辑评测用例
- 查看评测集详情
- 导入示例评测集

---

### 2. 评估任务

**功能**：
- 创建评估任务（选择知识库、评测集、参数）
- 运行评估（异步）
- 查看任务进度
- 查看评估结果

---

### 3. 结果对比

**功能**：
- 多次评估结果对比
- 参数影响分析
- 最佳配置推荐

---

## 数据模型设计

### 1. 评测集表（evaluation_datasets）

```go
type EvaluationDataset struct {
    ID              int64          `gorm:"primaryKey;autoIncrement"`
    UserID          string         `gorm:"type:varchar(64);index;not null"`
    
    // 基本信息
    Name            string         `gorm:"type:varchar(128);not null"`
    Description     string         `gorm:"type:text"`
    
    // 关联知识库
    KnowledgeBaseID int64          `gorm:"index;not null"`
    
    // 文件
    FilePath        string         `gorm:"type:varchar(512)"`  // 存储路径
    FileSize        int64          `gorm:"not null"`
    
    // 统计
    CaseCount       int            `gorm:"not null"`
    
    CreatedAt       time.Time      `gorm:"not null"`
    UpdatedAt       time.Time      `gorm:"not null"`
}
```

---

### 2. 评测用例表（evaluation_cases）

```go
type EvaluationCase struct {
    ID              int64          `gorm:"primaryKey;autoIncrement"`
    DatasetID       int64          `gorm:"index;not null"`
    
    // 查询
    Query           string         `gorm:"type:text;not null"`
    
    // 标注答案
    RelevantChunkKeys    datatypes.JSON `gorm:"type:json"`  // []string
    RelevantDocumentIDs  datatypes.JSON `gorm:"type:json"`  // []int64
    
    // 预期
    ExpectedIntent       string    `gorm:"type:varchar(32)"`
    ExpectedNoAnswer     bool      `gorm:"default:false"`
    
    Notes           string         `gorm:"type:text"`
    
    CreatedAt       time.Time      `gorm:"not null"`
}
```

---

### 3. 评估任务表（evaluation_tasks）

```go
type EvaluationTask struct {
    ID              int64          `gorm:"primaryKey;autoIncrement"`
    UserID          string         `gorm:"type:varchar(64);index;not null"`
    
    // 任务信息
    Name            string         `gorm:"type:varchar(128);not null"`
    Description     string         `gorm:"type:text"`
    
    // 配置
    DatasetID       int64          `gorm:"index;not null"`
    KnowledgeBaseID int64          `gorm:"index;not null"`
    RetrievalParams datatypes.JSON `gorm:"type:json;not null"`  // 检索参数
    
    // 状态
    Status          string         `gorm:"type:varchar(16);not null"` // "pending", "running", "completed", "failed"
    Progress        float64        `gorm:"type:double precision;default:0"`
    
    // 结果
    ResultSummary   datatypes.JSON `gorm:"type:json"`  // 总体指标
    
    // 错误
    ErrorMessage    string         `gorm:"type:text"`
    
    // 时间
    StartedAt       *time.Time
    CompletedAt     *time.Time
    CreatedAt       time.Time      `gorm:"not null"`
}
```

---

### 4. 评估结果表（evaluation_results）

```go
type EvaluationResult struct {
    ID              int64          `gorm:"primaryKey;autoIncrement"`
    TaskID          int64          `gorm:"index;not null"`
    CaseID          int64          `gorm:"index;not null"`
    
    // 查询
    Query           string         `gorm:"type:text;not null"`
    
    // 检索结果
    RetrievedKeys   datatypes.JSON `gorm:"type:json"`  // []string
    
    // 指标
    RecallAt5       float64        `gorm:"type:double precision"`
    RecallAt10      float64        `gorm:"type:double precision"`
    PrecisionAt5    float64        `gorm:"type:double precision"`
    MRRAt10         float64        `gorm:"type:double precision"`
    NDCGAt10        float64        `gorm:"type:double precision"`
    
    // 意图匹配
    PredictedIntent string         `gorm:"type:varchar(32)"`
    IntentCorrect   bool
    
    CreatedAt       time.Time      `gorm:"not null"`
}
```

---

## API 设计

### 1. 评测集管理

```
# 创建评测集
POST /api/v1/evaluation/datasets
Body: {
  "name": "知识库测试集 v1",
  "description": "覆盖所有文档类型",
  "knowledge_base_id": 1
}

# 上传评测文件
POST /api/v1/evaluation/datasets/:id/upload
Body: FormData with file

# 列出评测集
GET /api/v1/evaluation/datasets?kb_id=1

# 获取评测集详情
GET /api/v1/evaluation/datasets/:id

# 获取评测用例列表
GET /api/v1/evaluation/datasets/:id/cases

# 添加评测用例
POST /api/v1/evaluation/datasets/:id/cases
Body: {
  "query": "如何配置知识库？",
  "relevant_chunk_keys": ["doc1:0", "doc1:1"],
  "expected_intent": "how_to"
}
```

---

### 2. 评估任务

```
# 创建评估任务
POST /api/v1/evaluation/tasks
Body: {
  "name": "基线测试",
  "dataset_id": 1,
  "knowledge_base_id": 1,
  "retrieval_params": {
    "top_k": 10,
    "hybrid_alpha": 0.5,
    "rerank": false
  }
}

# 启动评估
POST /api/v1/evaluation/tasks/:id/run

# 获取任务状态
GET /api/v1/evaluation/tasks/:id

# 获取任务结果
GET /api/v1/evaluation/tasks/:id/results

# 对比多个任务
GET /api/v1/evaluation/tasks/compare?ids=1,2,3
```

---

## 前端界面

### 1. 评估主页

**路径**: `frontend/src/pages/evaluation/EvaluationPage.tsx`

```tsx
const EvaluationPage: React.FC = () => {
  const [activeTab, setActiveTab] = useState('datasets');
  
  return (
    <div className="evaluation-page">
      <Tabs activeKey={activeTab} onChange={setActiveTab}>
        <TabPane tab="评测集" key="datasets">
          <DatasetList />
        </TabPane>
        
        <TabPane tab="评估任务" key="tasks">
          <TaskList />
        </TabPane>
        
        <TabPane tab="结果对比" key="comparison">
          <ResultComparison />
        </TabPane>
      </Tabs>
    </div>
  );
};
```

---

### 2. 创建评估任务对话框

```tsx
const CreateTaskModal: React.FC = ({visible, onClose, onSuccess}) => {
  const [form] = Form.useForm();
  
  const handleSubmit = async () => {
    const values = await form.validateFields();
    
    // 1. 创建任务
    const task = await api.post('/api/v1/evaluation/tasks', values);
    
    // 2. 启动评估
    await api.post(`/api/v1/evaluation/tasks/${task.id}/run`);
    
    message.success('评估已启动');
    onSuccess();
  };
  
  return (
    <Modal title="创建评估任务" open={visible} onOk={handleSubmit}>
      <Form form={form} layout="vertical">
        <Form.Item name="name" label="任务名称">
          <Input placeholder="例如：基线测试 v1" />
        </Form.Item>
        
        <Form.Item name="dataset_id" label="评测集">
          <Select>
            {datasets.map(d => (
              <Option key={d.id} value={d.id}>{d.name}</Option>
            ))}
          </Select>
        </Form.Item>
        
        <Form.Item name="knowledge_base_id" label="知识库">
          <Select>
            {knowledgeBases.map(kb => (
              <Option key={kb.id} value={kb.id}>{kb.name}</Option>
            ))}
          </Select>
        </Form.Item>
        
        <Form.Item label="检索参数">
          <Form.Item name={['retrieval_params', 'top_k']} label="Top K">
            <InputNumber min={1} max={50} />
          </Form.Item>
          
          <Form.Item name={['retrieval_params', 'hybrid_alpha']} label="混合权重">
            <Slider min={0} max={1} step={0.1} />
          </Form.Item>
          
          <Form.Item name={['retrieval_params', 'rerank']} valuePropName="checked">
            <Checkbox>启用重排序</Checkbox>
          </Form.Item>
        </Form.Item>
      </Form>
    </Modal>
  );
};
```

---

### 3. 评估结果展示

```tsx
const TaskResultView: React.FC<{taskId: number}> = ({taskId}) => {
  const { data: task } = useQuery(
    ['evaluation-task', taskId],
    () => api.get(`/api/v1/evaluation/tasks/${taskId}`)
  );
  
  const { data: results } = useQuery(
    ['evaluation-results', taskId],
    () => api.get(`/api/v1/evaluation/tasks/${taskId}/results`)
  );
  
  return (
    <div>
      <h2>{task.name}</h2>
      
      {/* 总体指标 */}
      <Card title="总体指标">
        <Statistic title="Recall@10" value={task.result_summary.avg_recall_at_10} />
        <Statistic title="Precision@5" value={task.result_summary.avg_precision_at_5} />
        <Statistic title="MRR@10" value={task.result_summary.avg_mrr_at_10} />
        <Statistic title="NDCG@10" value={task.result_summary.avg_ndcg_at_10} />
      </Card>
      
      {/* 详细结果 */}
      <Table
        dataSource={results}
        columns={[
          { title: '查询', dataIndex: 'query', key: 'query' },
          { title: 'Recall@10', dataIndex: 'recall_at_10', key: 'recall_at_10' },
          { title: 'Precision@5', dataIndex: 'precision_at_5', key: 'precision_at_5' },
          { title: 'MRR@10', dataIndex: 'mrr_at_10', key: 'mrr_at_10' },
        ]}
      />
    </div>
  );
};
```

---

### 4. 结果对比

```tsx
const ResultComparison: React.FC = () => {
  const [selectedTasks, setSelectedTasks] = useState<number[]>([]);
  
  const { data: comparison } = useQuery(
    ['evaluation-comparison', selectedTasks],
    () => api.get('/api/v1/evaluation/tasks/compare', {
      params: { ids: selectedTasks.join(',') }
    }),
    { enabled: selectedTasks.length > 0 }
  );
  
  return (
    <div>
      <Select
        mode="multiple"
        placeholder="选择要对比的任务"
        onChange={setSelectedTasks}
        style={{width: '100%'}}
      >
        {tasks.map(t => (
          <Option key={t.id} value={t.id}>{t.name}</Option>
        ))}
      </Select>
      
      {comparison && (
        <>
          {/* 雷达图 */}
          <RadarChart data={comparison.radar_data} />
          
          {/* 对比表格 */}
          <Table
            dataSource={comparison.tasks}
            columns={[
              { title: '任务', dataIndex: 'name' },
              { title: 'Recall@10', dataIndex: 'recall_at_10' },
              { title: 'Precision@5', dataIndex: 'precision_at_5' },
              { title: 'MRR@10', dataIndex: 'mrr_at_10' },
              { title: 'NDCG@10', dataIndex: 'ndcg_at_10' },
            ]}
          />
        </>
      )}
    </div>
  );
};
```

---

## 实现步骤

### Phase 1: 数据模型（1 天）
- 创建 4 张表的 migration
- Store 层实现

### Phase 2: Service 层（2 天）
- 评测集管理 Service
- 评估任务 Service
- 集成现有 evaluation.go 逻辑

### Phase 3: API 实现（1-2 天）
- Handler 层
- 路由注册
- 文件上传处理

### Phase 4: 异步任务（1 天）
- 后台任务队列
- 进度跟踪
- 结果存储

### Phase 5: 前端实现（2-3 天）
- 评测集管理界面
- 任务创建和监控
- 结果可视化

---

# 调度模块

## 概述

### 目标
实现定时任务调度系统，支持：
1. **Cron 任务**：按 Cron 表达式定时执行
2. **任务类型**：知识库同步、报告生成、数据清理等
3. **任务历史**：查看执行历史和日志
4. **告警通知**：任务失败时通知

### 参考项目
1. **Robfig/cron** - Go Cron 库
   - GitHub: `robfig/cron`
   
2. **Asynq** - 分布式任务队列
   - GitHub: `hibiken/asynq`

---

## 核心功能

### 1. 任务定义

**支持的任务类型**：
- 知识库文档同步
- 检索评估报告
- 数据备份
- 日志清理
- 自定义 HTTP 请求

---

### 2. 调度管理

**功能**：
- 创建定时任务
- 启用/禁用任务
- 手动触发任务
- 查看下次执行时间

---

### 3. 执行历史

**功能**：
- 查看任务执行历史
- 查看执行日志
- 失败重试
- 统计分析

---

## 数据模型设计

### 1. 定时任务表（scheduled_tasks）

```go
type ScheduledTask struct {
    ID              int64          `gorm:"primaryKey;autoIncrement"`
    UserID          string         `gorm:"type:varchar(64);index;not null"`
    
    // 任务信息
    Name            string         `gorm:"type:varchar(128);not null"`
    Description     string         `gorm:"type:text"`
    TaskType        string         `gorm:"type:varchar(32);not null"` // "kb_sync", "eval_report"
    
    // 调度配置
    CronExpression  string         `gorm:"type:varchar(64);not null"`
    Timezone        string         `gorm:"type:varchar(32);default:'UTC'"`
    
    // 任务配置
    Config          datatypes.JSON `gorm:"type:json;not null"`
    
    // 状态
    Enabled         bool           `gorm:"not null;default:true"`
    Status          string         `gorm:"type:varchar(16)"`  // "idle", "running"
    
    // 统计
    RunCount        int            `gorm:"default:0"`
    SuccessCount    int            `gorm:"default:0"`
    FailureCount    int            `gorm:"default:0"`
    
    // 时间
    NextRunAt       *time.Time     `gorm:"index"`
    LastRunAt       *time.Time
    
    CreatedAt       time.Time      `gorm:"not null"`
    UpdatedAt       time.Time      `gorm:"not null"`
}
```

---

### 2. 任务执行历史表（task_executions）

```go
type TaskExecution struct {
    ID              int64          `gorm:"primaryKey;autoIncrement"`
    TaskID          int64          `gorm:"index;not null"`
    
    // 执行信息
    Status          string         `gorm:"type:varchar(16);not null"` // "running", "success", "failed"
    
    // 结果
    Output          string         `gorm:"type:text"`
    ErrorMessage    string         `gorm:"type:text"`
    
    // 性能
    DurationMs      int64
    
    // 触发方式
    TriggerType     string         `gorm:"type:varchar(16)"` // "cron", "manual"
    TriggeredBy     string         `gorm:"type:varchar(64)"`
    
    // 时间
    StartedAt       time.Time      `gorm:"index;not null"`
    CompletedAt     *time.Time
}
```

---

## 实现架构

### 1. Scheduler（基于 robfig/cron）

```go
// pkg/scheduler/scheduler.go

type Scheduler struct {
    cron    *cron.Cron
    store   *store.Store
    logger  *log.Logger
    tasks   map[int64]cron.EntryID
    mu      sync.RWMutex
}

func NewScheduler(store *store.Store) *Scheduler {
    return &Scheduler{
        cron:  cron.New(cron.WithSeconds()),
        store: store,
        tasks: make(map[int64]cron.EntryID),
    }
}

// Start 启动调度器
func (s *Scheduler) Start() error {
    // 加载所有启用的任务
    tasks, err := s.store.ListEnabledScheduledTasks()
    if err != nil {
        return err
    }
    
    for _, task := range tasks {
        if err := s.AddTask(task); err != nil {
            s.logger.Printf("Failed to add task %d: %v", task.ID, err)
        }
    }
    
    s.cron.Start()
    return nil
}

// AddTask 添加任务到调度器
func (s *Scheduler) AddTask(task *models.ScheduledTask) error {
    s.mu.Lock()
    defer s.mu.Unlock()
    
    // 创建任务执行函数
    job := func() {
        s.executeTask(task)
    }
    
    // 添加到 cron
    entryID, err := s.cron.AddFunc(task.CronExpression, job)
    if err != nil {
        return err
    }
    
    s.tasks[task.ID] = entryID
    
    // 更新下次执行时间
    entry := s.cron.Entry(entryID)
    nextRunAt := entry.Next
    _ = s.store.UpdateTaskNextRun(task.ID, nextRunAt)
    
    return nil
}

// executeTask 执行任务
func (s *Scheduler) executeTask(task *models.ScheduledTask) {
    execution := &models.TaskExecution{
        TaskID:      task.ID,
        Status:      "running",
        TriggerType: "cron",
        StartedAt:   time.Now(),
    }
    
    // 创建执行记录
    _ = s.store.CreateTaskExecution(execution)
    
    // 更新任务状态
    _ = s.store.UpdateTaskStatus(task.ID, "running")
    
    // 执行任务
    startTime := time.Now()
    output, err := s.runTask(task)
    duration := time.Since(startTime)
    
    // 更新执行结果
    now := time.Now()
    execution.CompletedAt = &now
    execution.DurationMs = duration.Milliseconds()
    
    if err != nil {
        execution.Status = "failed"
        execution.ErrorMessage = err.Error()
        
        _ = s.store.IncrementTaskFailureCount(task.ID)
    } else {
        execution.Status = "success"
        execution.Output = output
        
        _ = s.store.IncrementTaskSuccessCount(task.ID)
    }
    
    _ = s.store.UpdateTaskExecution(execution)
    
    // 更新任务状态
    _ = s.store.UpdateTaskStatus(task.ID, "idle")
    _ = s.store.UpdateTaskLastRun(task.ID, startTime)
}

// runTask 根据任务类型执行
func (s *Scheduler) runTask(task *models.ScheduledTask) (string, error) {
    switch task.TaskType {
    case "kb_sync":
        return s.runKBSyncTask(task)
    case "eval_report":
        return s.runEvalReportTask(task)
    case "data_cleanup":
        return s.runDataCleanupTask(task)
    case "http_request":
        return s.runHTTPRequestTask(task)
    default:
        return "", fmt.Errorf("unknown task type: %s", task.TaskType)
    }
}
```

---

### 2. 任务执行器

```go
// 知识库同步任务
func (s *Scheduler) runKBSyncTask(task *models.ScheduledTask) (string, error) {
    var config struct {
        KnowledgeBaseID int64  `json:"knowledge_base_id"`
        SourceURL       string `json:"source_url"`
    }
    
    if err := json.Unmarshal(task.Config, &config); err != nil {
        return "", err
    }
    
    // 执行同步逻辑
    // ...
    
    return fmt.Sprintf("Synced %d documents", count), nil
}

// HTTP 请求任务
func (s *Scheduler) runHTTPRequestTask(task *models.ScheduledTask) (string, error) {
    var config struct {
        URL     string            `json:"url"`
        Method  string            `json:"method"`
        Headers map[string]string `json:"headers"`
        Body    string            `json:"body"`
    }
    
    if err := json.Unmarshal(task.Config, &config); err != nil {
        return "", err
    }
    
    req, _ := http.NewRequest(config.Method, config.URL, strings.NewReader(config.Body))
    for k, v := range config.Headers {
        req.Header.Set(k, v)
    }
    
    client := &http.Client{Timeout: 30 * time.Second}
    resp, err := client.Do(req)
    if err != nil {
        return "", err
    }
    defer resp.Body.Close()
    
    body, _ := io.ReadAll(resp.Body)
    
    return fmt.Sprintf("Status: %d, Body: %s", resp.StatusCode, string(body)), nil
}
```

---

## API 设计

```
# 创建任务
POST /api/v1/scheduler/tasks
Body: {
  "name": "每日知识库同步",
  "task_type": "kb_sync",
  "cron_expression": "0 0 2 * * *",
  "config": {
    "knowledge_base_id": 1,
    "source_url": "https://..."
  }
}

# 列出任务
GET /api/v1/scheduler/tasks

# 启用/禁用任务
PATCH /api/v1/scheduler/tasks/:id
Body: { "enabled": true }

# 手动触发任务
POST /api/v1/scheduler/tasks/:id/trigger

# 获取执行历史
GET /api/v1/scheduler/tasks/:id/executions

# 获取执行详情
GET /api/v1/scheduler/executions/:id
```

---

## 前端界面

### 路径
`frontend/src/pages/scheduler/SchedulerPage.tsx`

### 核心组件

```tsx
const SchedulerPage: React.FC = () => {
  const { data: tasks } = useQuery(
    ['scheduled-tasks'],
    () => api.get('/api/v1/scheduler/tasks')
  );
  
  return (
    <div>
      <Button onClick={() => setCreateModalVisible(true)}>
        创建定时任务
      </Button>
      
      <Table
        dataSource={tasks}
        columns={[
          { title: '名称', dataIndex: 'name' },
          { title: 'Cron 表达式', dataIndex: 'cron_expression' },
          { title: '下次执行', dataIndex: 'next_run_at' },
          { title: '状态', dataIndex: 'status' },
          {
            title: '操作',
            render: (_, record) => (
              <Space>
                <Switch
                  checked={record.enabled}
                  onChange={(checked) => toggleTask(record.id, checked)}
                />
                <Button onClick={() => triggerTask(record.id)}>
                  立即执行
                </Button>
                <Button onClick={() => viewHistory(record.id)}>
                  执行历史
                </Button>
              </Space>
            ),
          },
        ]}
      />
    </div>
  );
};
```

---

## 实现步骤

### Phase 1: 核心调度器（2 天）
- 集成 robfig/cron
- 实现 Scheduler
- 任务执行器

### Phase 2: 数据模型（1 天）
- 创建 2 张表
- Store 层实现

### Phase 3: API 实现（1-2 天）
- Handler 层
- 路由注册

### Phase 4: 前端实现（2 天）
- 任务管理界面
- Cron 表达式编辑器
- 执行历史查看

---

## 总结

### 评估模块
- **Web UI 化**现有 CLI 评估工具
- 支持评测集管理和结果对比
- 预计 7-10 天完成

### 调度模块
- 基于 robfig/cron 的定时任务系统
- 支持多种任务类型
- 预计 6-8 天完成

两个模块独立开发，互不依赖，可并行实施。

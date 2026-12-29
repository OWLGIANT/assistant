# 知识库测评模块 - 后端实施文档

> 完整的后端API设计、数据库表设计和实施步骤
> 创建时间：2026-12-27

---

## 📋 目录

1. [数据库表设计](#数据库表设计)
2. [API接口设计](#api接口设计)
3. [代码结构](#代码结构)
4. [实施步骤](#实施步骤)
5. [测试验证](#测试验证)

---

## 1. 数据库表设计

### 1.1 evaluation_datasets（测评集）

```sql
CREATE TABLE evaluation_datasets (
    id BIGSERIAL PRIMARY KEY,
    user_id VARCHAR(255) NOT NULL,
    knowledge_base_id BIGINT REFERENCES knowledge_bases(id) ON DELETE SET NULL,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    file_name VARCHAR(500) NOT NULL,
    file_path VARCHAR(1000) NOT NULL,  -- 存储路径（如：uploads/eval/xxx.jsonl）
    case_count INT NOT NULL DEFAULT 0,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- 索引
CREATE INDEX idx_eval_datasets_user ON evaluation_datasets(user_id);
CREATE INDEX idx_eval_datasets_kb ON evaluation_datasets(knowledge_base_id);
CREATE INDEX idx_eval_datasets_created ON evaluation_datasets(created_at DESC);
```

**字段说明**：
- `knowledge_base_id`: 可选，指定该测评集关联的知识库（null表示通用测评集）
- `file_path`: JSONL文件的存储路径，用于后续读取和下载
- `case_count`: 测试样本数量，上传时解析JSONL得出

---

### 1.2 evaluation_runs（测评任务）

```sql
CREATE TABLE evaluation_runs (
    id BIGSERIAL PRIMARY KEY,
    user_id VARCHAR(255) NOT NULL,
    dataset_id BIGINT NOT NULL REFERENCES evaluation_datasets(id) ON DELETE CASCADE,
    knowledge_base_id BIGINT REFERENCES knowledge_bases(id) ON DELETE SET NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',  -- pending/running/completed/failed
    config_snapshot JSONB NOT NULL,  -- 保存RAG配置快照
    progress INT NOT NULL DEFAULT 0,  -- 0-100
    current_case INT NOT NULL DEFAULT 0,
    total_cases INT NOT NULL DEFAULT 0,
    started_at TIMESTAMP,
    completed_at TIMESTAMP,
    error_message TEXT,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    
    CONSTRAINT check_status CHECK (status IN ('pending', 'running', 'completed', 'failed')),
    CONSTRAINT check_progress CHECK (progress >= 0 AND progress <= 100)
);

-- 索引
CREATE INDEX idx_eval_runs_user ON evaluation_runs(user_id);
CREATE INDEX idx_eval_runs_dataset ON evaluation_runs(dataset_id);
CREATE INDEX idx_eval_runs_kb ON evaluation_runs(knowledge_base_id);
CREATE INDEX idx_eval_runs_status ON evaluation_runs(status);
CREATE INDEX idx_eval_runs_created ON evaluation_runs(created_at DESC);
```

**字段说明**：
- `config_snapshot`: JSON格式，保存测评时的RAG配置（top_k、rerank等），用于后续对比
- `progress`/`current_case`/`total_cases`: 实时进度，供前端轮询显示
- `knowledge_base_id`: 被测评的知识库ID

---

### 1.3 evaluation_reports（测评报告）

```sql
CREATE TABLE evaluation_reports (
    id BIGSERIAL PRIMARY KEY,
    run_id BIGINT NOT NULL UNIQUE REFERENCES evaluation_runs(id) ON DELETE CASCADE,
    
    -- 统计数据
    cases INT NOT NULL DEFAULT 0,
    successful_cases INT NOT NULL DEFAULT 0,
    chunk_labeled_cases INT NOT NULL DEFAULT 0,
    document_labeled_cases INT NOT NULL DEFAULT 0,
    no_answer_cases INT NOT NULL DEFAULT 0,
    
    -- 核心指标
    avg_recall_at_5 NUMERIC(10, 4),
    avg_recall_at_10 NUMERIC(10, 4),
    avg_recall_at_30 NUMERIC(10, 4),
    avg_precision_at_5 NUMERIC(10, 4),
    avg_mrr_at_10 NUMERIC(10, 4),
    avg_ndcg_at_10 NUMERIC(10, 4),
    document_hit_rate NUMERIC(10, 4),
    avg_document_recall_at_10 NUMERIC(10, 4),
    avg_document_mrr_at_10 NUMERIC(10, 4),
    no_answer_accuracy NUMERIC(10, 4),
    intent_accuracy NUMERIC(10, 4),
    
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- 索引
CREATE INDEX idx_eval_reports_run ON evaluation_reports(run_id);
```

**说明**：报告与run一对一，单独表存储方便查询和统计。

---

### 1.4 evaluation_results（详细结果）

```sql
CREATE TABLE evaluation_results (
    id BIGSERIAL PRIMARY KEY,
    report_id BIGINT NOT NULL REFERENCES evaluation_reports(id) ON DELETE CASCADE,
    
    -- 查询信息
    query TEXT NOT NULL,
    intent VARCHAR(100),
    
    -- 检索结果
    retrieved_keys TEXT[],  -- ["12:3", "12:4", ...]
    retrieved_doc_ids INT[],
    
    -- 指标
    recall_at_5 NUMERIC(10, 4),
    recall_at_10 NUMERIC(10, 4),
    recall_at_30 NUMERIC(10, 4),
    precision_at_5 NUMERIC(10, 4),
    mrr_at_10 NUMERIC(10, 4),
    ndcg_at_10 NUMERIC(10, 4),
    
    -- 文档级指标
    document_hit BOOLEAN DEFAULT FALSE,
    document_recall_at_10 NUMERIC(10, 4),
    document_mrr_at_10 NUMERIC(10, 4),
    
    -- 特殊情况
    expected_no_answer BOOLEAN DEFAULT FALSE,
    no_answer_correct BOOLEAN DEFAULT FALSE,
    expected_intent_hit BOOLEAN DEFAULT FALSE,
    
    -- 错误
    error TEXT,
    
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- 索引
CREATE INDEX idx_eval_results_report ON evaluation_results(report_id);
CREATE INDEX idx_eval_results_recall ON evaluation_results(recall_at_10);
```

**说明**：每条查询的详细结果，支持失败case下钻和分析。

---

## 2. API接口设计

### 2.1 测评集管理

#### POST /v1/evaluation/datasets
**上传测评集**

Request:
```
Content-Type: multipart/form-data

file: File (JSONL)
name: string
description: string (optional)
knowledge_base_id: int (optional)
user_id: string
```

Response:
```json
{
  "dataset": {
    "id": 1,
    "user_id": "local",
    "knowledge_base_id": 5,
    "name": "核心功能测评集",
    "description": "包含20个高频问题",
    "file_name": "test.jsonl",
    "file_path": "uploads/eval/abc123.jsonl",
    "case_count": 20,
    "created_at": "2026-12-27T10:00:00Z",
    "updated_at": "2026-12-27T10:00:00Z"
  },
  "warnings": [
    "第5行：缺少expected字段，已跳过"
  ]
}
```

**处理逻辑**：
1. 保存文件到 `uploads/eval/{uuid}.jsonl`
2. 解析JSONL，统计case_count
3. 验证格式，收集warnings
4. 创建数据库记录
5. 返回dataset对象和warnings

---

#### GET /v1/evaluation/datasets
**列出测评集**

Query:
- `user_id`: string (required)
- `knowledge_base_id`: int (optional)

Response:
```json
{
  "items": [
    {
      "id": 1,
      "name": "核心功能测评集",
      "description": "...",
      "case_count": 20,
      "created_at": "2026-12-27T10:00:00Z",
      ...
    }
  ],
  "total": 1
}
```

---

#### DELETE /v1/evaluation/datasets/{id}
**删除测评集**

Query:
- `user_id`: string (required)

Response: 204 No Content

**处理逻辑**：
1. 检查权限（user_id匹配）
2. 删除文件
3. 删除数据库记录（CASCADE删除相关runs）

---

#### GET /v1/evaluation/datasets/{id}/download
**下载测评集JSONL文件**

Query:
- `user_id`: string (required)

Response: File (application/x-ndjson)

---

### 2.2 测评任务管理

#### POST /v1/evaluation/runs
**创建测评任务**

Request:
```json
{
  "user_id": "local",
  "dataset_id": 1,
  "knowledge_base_id": 5,
  "config_override": {
    "top_k": 10
  }
}
```

Response:
```json
{
  "run": {
    "id": 1,
    "user_id": "local",
    "dataset_id": 1,
    "knowledge_base_id": 5,
    "status": "pending",
    "config_snapshot": {
      "top_k": 10,
      "min_similarity": 0.6,
      "rerank_enabled": true,
      ...
    },
    "progress": 0,
    "current_case": 0,
    "total_cases": 20,
    "created_at": "2026-12-27T11:00:00Z",
    ...
  }
}
```

**处理逻辑**：
1. 读取当前RAG配置
2. 应用config_override（如果有）
3. 创建run记录（status='pending'）
4. 异步启动测评任务
5. 立即返回run对象

---

#### GET /v1/evaluation/runs
**列出测评任务**

Query:
- `user_id`: string (required)
- `dataset_id`: int (optional)
- `knowledge_base_id`: int (optional)
- `status`: string (optional) - pending/running/completed/failed
- `limit`: int (default=20)
- `offset`: int (default=0)

Response:
```json
{
  "items": [
    {
      "id": 1,
      "status": "completed",
      "progress": 100,
      "report": {
        "avg_recall_at_10": 0.823,
        "avg_ndcg_at_10": 0.756,
        ...
      },
      ...
    }
  ],
  "total": 10
}
```

**说明**：completed状态的run会JOIN evaluation_reports表，包含核心指标。

---

#### GET /v1/evaluation/runs/{id}
**获取测评任务详情**

Query:
- `user_id`: string (required)

Response:
```json
{
  "run": {
    "id": 1,
    "status": "completed",
    "report": {
      "cases": 20,
      "successful_cases": 20,
      "avg_recall_at_10": 0.823,
      "avg_ndcg_at_10": 0.756,
      "document_hit_rate": 0.892,
      "results": [
        {
          "query": "X100 Pro电池能用几天",
          "recall_at_10": 0.8,
          "ndcg_at_10": 0.75,
          "retrieved_keys": ["12:3", "12:4"],
          ...
        }
      ]
    },
    ...
  }
}
```

**说明**：包含完整的report和results数组（从evaluation_results表JOIN）。

---

#### POST /v1/evaluation/runs/{id}/cancel
**取消测评任务**

Request:
```json
{
  "user_id": "local"
}
```

Response: 200 OK

**处理逻辑**：
1. 检查status是否为pending/running
2. 设置cancellation标志
3. 后台任务检测到标志后停止
4. 更新status为'failed'，error_message为'已取消'

---

#### DELETE /v1/evaluation/runs/{id}
**删除测评任务**

Query:
- `user_id`: string (required)

Response: 204 No Content

---

## 3. 代码结构

```
backend/
├── internal/
│   ├── handlers/
│   │   └── evaluation.go           # API handlers
│   ├── services/
│   │   └── evaluation_service.go   # 业务逻辑
│   └── store/
│       └── evaluation_store.go     # 数据库操作
├── pkg/knowledge/retrieve/
│   └── evaluation.go               # 已存在：测评引擎
└── migrations/
    └── 20261227_create_evaluation_tables.sql
```

### 3.1 Handler层（handlers/evaluation.go）

```go
package handlers

type EvaluationHandler struct {
    evalService *services.EvaluationService
}

func NewEvaluationHandler(evalService *services.EvaluationService) *EvaluationHandler {
    return &EvaluationHandler{evalService: evalService}
}

// POST /v1/evaluation/datasets
func (h *EvaluationHandler) UploadDataset(c *gin.Context) {
    // 1. 解析multipart/form-data
    // 2. 调用evalService.UploadDataset
    // 3. 返回JSON响应
}

// GET /v1/evaluation/datasets
func (h *EvaluationHandler) ListDatasets(c *gin.Context)

// DELETE /v1/evaluation/datasets/:id
func (h *EvaluationHandler) DeleteDataset(c *gin.Context)

// GET /v1/evaluation/datasets/:id/download
func (h *EvaluationHandler) DownloadDataset(c *gin.Context)

// POST /v1/evaluation/runs
func (h *EvaluationHandler) CreateRun(c *gin.Context)

// GET /v1/evaluation/runs
func (h *EvaluationHandler) ListRuns(c *gin.Context)

// GET /v1/evaluation/runs/:id
func (h *EvaluationHandler) GetRun(c *gin.Context)

// POST /v1/evaluation/runs/:id/cancel
func (h *EvaluationHandler) CancelRun(c *gin.Context)

// DELETE /v1/evaluation/runs/:id
func (h *EvaluationHandler) DeleteRun(c *gin.Context)
```

---

### 3.2 Service层（services/evaluation_service.go）

```go
package services

type EvaluationService struct {
    store           *store.Store
    knowledgeService *KnowledgeService
}

func NewEvaluationService(store *store.Store, knowledgeService *KnowledgeService) *EvaluationService {
    return &EvaluationService{
        store:           store,
        knowledgeService: knowledgeService,
    }
}

// 上传测评集
func (s *EvaluationService) UploadDataset(ctx context.Context, req *UploadDatasetRequest) (*UploadDatasetResponse, error) {
    // 1. 保存文件到 uploads/eval/
    // 2. 解析JSONL，验证格式
    // 3. 统计case_count
    // 4. 调用store.CreateDataset
    // 5. 返回dataset和warnings
}

// 创建测评任务（异步）
func (s *EvaluationService) CreateRun(ctx context.Context, req *CreateRunRequest) (*CreateRunResponse, error) {
    // 1. 获取当前RAG配置
    // 2. 应用config_override
    // 3. 创建run记录（status='pending'）
    // 4. 启动goroutine执行测评
    // 5. 立即返回run对象
}

// 执行测评（后台goroutine）
func (s *EvaluationService) executeRun(ctx context.Context, runID int64) {
    // 1. 更新status='running'
    // 2. 读取dataset JSONL
    // 3. 调用evaluation.RunEvaluation（已有引擎）
    // 4. 实时更新progress
    // 5. 保存report和results
    // 6. 更新status='completed'
    // 7. 错误时更新status='failed'
}
```

---

### 3.3 Store层（store/evaluation_store.go）

```go
package store

type EvaluationStore struct {
    db *sqlx.DB
}

// Dataset CRUD
func (s *EvaluationStore) CreateDataset(ctx context.Context, dataset *EvaluationDataset) error
func (s *EvaluationStore) ListDatasets(ctx context.Context, filter DatasetFilter) ([]*EvaluationDataset, error)
func (s *EvaluationStore) GetDataset(ctx context.Context, id int64) (*EvaluationDataset, error)
func (s *EvaluationStore) DeleteDataset(ctx context.Context, id int64) error

// Run CRUD
func (s *EvaluationStore) CreateRun(ctx context.Context, run *EvaluationRun) error
func (s *EvaluationStore) ListRuns(ctx context.Context, filter RunFilter) ([]*EvaluationRun, error)
func (s *EvaluationStore) GetRun(ctx context.Context, id int64) (*EvaluationRun, error)
func (s *EvaluationStore) UpdateRunStatus(ctx context.Context, id int64, status string, progress int) error
func (s *EvaluationStore) DeleteRun(ctx context.Context, id int64) error

// Report
func (s *EvaluationStore) SaveReport(ctx context.Context, report *EvaluationReport) error
func (s *EvaluationStore) GetReportByRunID(ctx context.Context, runID int64) (*EvaluationReport, error)

// Results
func (s *EvaluationStore) SaveResults(ctx context.Context, results []*EvaluationResult) error
func (s *EvaluationStore) GetResultsByReportID(ctx context.Context, reportID int64) ([]*EvaluationResult, error)
```

---

## 4. 实施步骤

### Phase 1：数据库（1天）

1. **创建migration文件**
   ```bash
   cd backend/migrations
   vim 20261227_create_evaluation_tables.sql
   ```

2. **执行migration**
   ```bash
   make migrate-up
   # 或
   go run cmd/migrate/main.go up
   ```

3. **验证表结构**
   ```sql
   \d evaluation_datasets
   \d evaluation_runs
   \d evaluation_reports
   \d evaluation_results
   ```

---

### Phase 2：Store层（1天）

1. **创建store文件**
   ```bash
   touch internal/store/evaluation_store.go
   ```

2. **实现CRUD方法**
   - 参考现有的knowledge_store.go风格
   - 使用sqlx
   - 错误处理统一

3. **单元测试**
   ```bash
   go test ./internal/store -run TestEvaluation
   ```

---

### Phase 3：Service层（2天）

1. **创建service文件**
   ```bash
   touch internal/services/evaluation_service.go
   ```

2. **实现核心方法**
   - UploadDataset：文件保存、JSONL解析、验证
   - CreateRun：配置快照、异步执行
   - executeRun：调用evaluation.go引擎、进度更新、结果保存

3. **异步执行设计**
   ```go
   func (s *EvaluationService) CreateRun(ctx context.Context, req *CreateRunRequest) (*CreateRunResponse, error) {
       // ... 创建run记录 ...
       
       // 异步执行
       go func() {
           bgCtx := context.Background()
           s.executeRun(bgCtx, run.ID)
       }()
       
       return &CreateRunResponse{Run: run}, nil
   }
   ```

4. **集成evaluation.go引擎**
   ```go
   func (s *EvaluationService) executeRun(ctx context.Context, runID int64) {
       // 1. 读取dataset cases
       cases, _ := retrieve.LoadEvaluationCasesFromFile(datasetPath)
       
       // 2. 创建SearchFunc
       searchFunc := func(ctx context.Context, query string, limit int) ([]retrieve.SearchResult, error) {
           return s.knowledgeService.Search(ctx, query, kbID, limit)
       }
       
       // 3. 执行测评
       report, _ := retrieve.RunEvaluation(ctx, cases, searchFunc, retrieve.EvaluationOptions{
           TopK: config.TopK,
           OnProgress: func(current, total int) {
               s.store.UpdateRunStatus(ctx, runID, "running", current*100/total)
           },
       })
       
       // 4. 保存结果
       s.store.SaveReport(ctx, report)
       s.store.SaveResults(ctx, report.Results)
       s.store.UpdateRunStatus(ctx, runID, "completed", 100)
   }
   ```

---

### Phase 4：Handler层（1天）

1. **创建handler文件**
   ```bash
   touch internal/handlers/evaluation.go
   ```

2. **实现API endpoints**
   - 参考knowledge.go的handler风格
   - 参数验证
   - 权限检查（user_id）

3. **注册路由**
   ```go
   // internal/router/router.go
   func Setup(cfg *config.Settings, db *store.Store) *gin.Engine {
       // ...
       
       evalHandler := handlers.NewEvaluationHandler(evalService)
       
       eval := v1.Group("/evaluation")
       {
           // Datasets
           eval.POST("/datasets", evalHandler.UploadDataset)
           eval.GET("/datasets", evalHandler.ListDatasets)
           eval.DELETE("/datasets/:id", evalHandler.DeleteDataset)
           eval.GET("/datasets/:id/download", evalHandler.DownloadDataset)
           
           // Runs
           eval.POST("/runs", evalHandler.CreateRun)
           eval.GET("/runs", evalHandler.ListRuns)
           eval.GET("/runs/:id", evalHandler.GetRun)
           eval.POST("/runs/:id/cancel", evalHandler.CancelRun)
           eval.DELETE("/runs/:id", evalHandler.DeleteRun)
       }
       
       return router
   }
   ```

---

### Phase 5：前端集成（1天）

1. **在KnowledgePage中引入EvaluationSection**
   ```tsx
   // frontend/src/pages/knowledge/KnowledgePage.tsx
   import { EvaluationSection } from './EvaluationSection'
   import '@/styles/evaluation.css'
   
   export function KnowledgePage() {
       // ... 现有代码 ...
       
       return (
           <div className="kb-container">
               {/* ... 现有sections ... */}
               
               {/* 测评模块 - 添加到底部 */}
               {selectedKnowledgeBaseId && (
                   <EvaluationSection
                       userId={userId}
                       knowledgeBaseId={selectedKnowledgeBaseId}
                       knowledgeBaseName={selectedKnowledgeBaseName}
                   />
               )}
           </div>
       )
   }
   ```

2. **验证样式**
   - 检查CSS变量是否定义
   - 确保响应式布局正常

---

## 5. 测试验证

### 5.1 单元测试

```bash
# Store层
go test ./internal/store -run TestEvaluation -v

# Service层
go test ./internal/services -run TestEvaluation -v

# Handler层（需要启动测试服务器）
go test ./internal/handlers -run TestEvaluation -v
```

---

### 5.2 集成测试

1. **上传测评集**
   ```bash
   curl -X POST http://localhost:8000/v1/evaluation/datasets \
     -F "file=@docs/knowledge_eval.jsonl" \
     -F "name=测试集" \
     -F "user_id=local"
   ```

2. **创建测评任务**
   ```bash
   curl -X POST http://localhost:8000/v1/evaluation/runs \
     -H "Content-Type: application/json" \
     -d '{
       "user_id": "local",
       "dataset_id": 1,
       "knowledge_base_id": 5
     }'
   ```

3. **查看进度**
   ```bash
   curl http://localhost:8000/v1/evaluation/runs?user_id=local
   ```

4. **查看报告**
   ```bash
   curl http://localhost:8000/v1/evaluation/runs/1?user_id=local
   ```

---

### 5.3 前端测试

1. **启动前端**
   ```bash
   cd frontend
   npm run dev
   ```

2. **访问知识库页面**
   ```
   http://localhost:5173/knowledge
   ```

3. **测试流程**
   - ✅ 上传测评集JSONL
   - ✅ 创建测评任务
   - ✅ 查看实时进度
   - ✅ 查看测评报告
   - ✅ 对比历史结果
   - ✅ 失败case下钻

---

## 6. 性能优化

### 6.1 异步执行

- 测评任务在后台goroutine执行
- 不阻塞API响应
- 支持并发多个任务

### 6.2 进度上报

- 每处理10条case更新一次progress
- 避免频繁写数据库

```go
func (s *EvaluationService) executeRun(ctx context.Context, runID int64) {
    lastUpdate := 0
    onProgress := func(current, total int) {
        progress := current * 100 / total
        if progress - lastUpdate >= 10 {  // 每10%更新一次
            s.store.UpdateRunStatus(ctx, runID, "running", progress)
            lastUpdate = progress
        }
    }
    
    // ...
}
```

### 6.3 批量插入

- evaluation_results使用批量插入
- 每100条一批

```go
func (s *EvaluationStore) SaveResults(ctx context.Context, results []*EvaluationResult) error {
    batchSize := 100
    for i := 0; i < len(results); i += batchSize {
        end := i + batchSize
        if end > len(results) {
            end = len(results)
        }
        batch := results[i:end]
        // 批量INSERT
    }
}
```

---

## 7. 错误处理

### 7.1 常见错误

1. **文件格式错误**
   - 返回400，说明具体哪一行有问题
   - warnings列出所有格式问题

2. **知识库不存在**
   - 返回404

3. **并发冲突**
   - 同一dataset同时有多个running任务
   - 限制：每个dataset最多1个running任务

4. **测评执行失败**
   - 捕获所有异常
   - 更新status='failed'
   - 记录error_message

### 7.2 重试机制

- 网络超时：重试3次
- 数据库死锁：重试3次
- 其他错误：不重试，直接失败

---

## 8. 监控与日志

### 8.1 关键日志

```go
logger.Info("开始执行测评任务",
    zap.Int64("run_id", runID),
    zap.Int("total_cases", totalCases),
)

logger.Info("测评任务完成",
    zap.Int64("run_id", runID),
    zap.Float64("recall@10", report.AvgRecallAt10),
    zap.Duration("duration", duration),
)

logger.Error("测评任务失败",
    zap.Int64("run_id", runID),
    zap.Error(err),
)
```

### 8.2 指标监控

- 测评任务数量（by status）
- 平均执行时间
- 失败率
- Recall@10/nDCG@10的分布

---

## 9. 安全考虑

### 9.1 权限检查

- 所有API都需要user_id
- 只能访问自己创建的dataset和run

```go
func (h *EvaluationHandler) GetRun(c *gin.Context) {
    runID := c.Param("id")
    userID := c.Query("user_id")
    
    run, err := h.evalService.GetRun(ctx, runID)
    if err != nil {
        // ...
    }
    
    // 权限检查
    if run.UserID != userID {
        c.JSON(403, gin.H{"error": "无权访问此任务"})
        return
    }
    
    // ...
}
```

### 9.2 文件大小限制

- JSONL文件最大10MB
- 单个测评集最多1000条case

```go
func (h *EvaluationHandler) UploadDataset(c *gin.Context) {
    c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 10<<20)  // 10MB
    // ...
}
```

### 9.3 路径遍历防护

- 文件存储使用UUID命名
- 下载时验证文件路径

```go
func (s *EvaluationService) UploadDataset(...) {
    // 安全的文件名
    uuid := uuid.New().String()
    filePath := filepath.Join("uploads/eval", uuid + ".jsonl")
    // ...
}
```

---

## 10. 总结

### 实施时间估算

| 阶段 | 任务 | 时间 |
|------|------|------|
| Phase 1 | 数据库表设计和migration | 1天 |
| Phase 2 | Store层实现 | 1天 |
| Phase 3 | Service层实现 | 2天 |
| Phase 4 | Handler层和路由 | 1天 |
| Phase 5 | 前端集成 | 1天 |
| **总计** | | **6天** |

### 关键依赖

- ✅ evaluation.go引擎已存在
- ✅ 前端组件已准备好
- ✅ 数据库表设计已完成
- ✅ API接口设计已完成

### 验收标准

- [x] 数据库表创建成功
- [ ] 所有API endpoint实现并测试通过
- [ ] 前端可以完整走通测评流程
- [ ] 实时进度显示正常
- [ ] 报告指标准确
- [ ] 对比功能正常
- [ ] 失败case下钻正常

---

**文档版本**: v1.0  
**创建时间**: 2026-12-27  
**维护者**: OWLGIANT


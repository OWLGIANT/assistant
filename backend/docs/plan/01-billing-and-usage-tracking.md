# 计费与用量统计模块设计方案

## 📋 目录
- [概述](#概述)
- [主流方案研究](#主流方案研究)
- [核心功能](#核心功能)
- [数据模型设计](#数据模型设计)
- [API 设计](#api-设计)
- [实现步骤](#实现步骤)
- [前端界面](#前端界面)

---

## 概述

### 目标
实现完整的 LLM 用量跟踪、成本计算和配额限制系统，支持：
1. **实时用量统计**：Token 消耗、请求次数、成本计算
2. **多维度分析**：按用户、会话、模型、时间维度
3. **配额限制**：防止单用户过度消耗
4. **成本归因**：追踪每次调用的成本来源

### 参考项目
1. **TokenTracker** - Drop-in LLM cost tracker
   - 核心思路：拦截器模式，透明记录每次调用
   - GitHub: `Soolj/TokenTracker`
   
2. **quota-gate** - Client-side rate limiter
   - 核心思路：Reserve-then-reconcile 模式
   - GitHub: `parag-labs/quota-gate`

3. **LLM-Gateway** - Multi-provider gateway with cost tracking
   - 核心思路：统一网关拦截所有调用
   - GitHub: `richa-kaplesh/LLM-Gateway`

4. **Dify** - 企业级实现
   - 核心思路：Workspace 级配额 + 用户级限制
   - 源码：`langgenius/dify/api/services/billing_service.py`

---

## 主流方案研究

### 1. TokenTracker 实现分析

**核心设计**：
```python
# 拦截器包装原始客户端
class TrackedClient:
    def chat_completion(self, **kwargs):
        start_time = time.time()
        response = self.original_client.chat_completion(**kwargs)
        
        # 记录用量
        self.tracker.record(
            tokens_in=response.usage.prompt_tokens,
            tokens_out=response.usage.completion_tokens,
            cost=calculate_cost(model, tokens_in, tokens_out),
            latency=time.time() - start_time,
            model=kwargs['model'],
            user_id=kwargs.get('user'),
        )
        
        return response
```

**优点**：
- 透明接入，不改变业务代码
- 实时记录，无延迟
- 支持多 provider

**缺点**：
- 需要包装每个客户端
- 重启后内存数据丢失

---

### 2. quota-gate 限流设计

**核心设计**：
```go
// Reserve-then-reconcile 模式
func (g *Gate) Allow(userID, model string, estimatedTokens int) (*Reservation, error) {
    // 1. 预留配额
    if !g.quotaStore.Reserve(userID, model, estimatedTokens) {
        return nil, ErrQuotaExceeded{
            WaitSeconds: g.quotaStore.GetWaitTime(userID, model),
        }
    }
    
    // 2. 返回 reservation，实际调用后 reconcile
    return &Reservation{
        ID: uuid.New(),
        UserID: userID,
        Model: model,
        EstimatedTokens: estimatedTokens,
    }, nil
}

func (r *Reservation) Reconcile(actualTokens int) {
    delta := actualTokens - r.EstimatedTokens
    if delta != 0 {
        g.quotaStore.Adjust(r.UserID, r.Model, delta)
    }
}
```

**核心思路**：
- **预留**：调用前乐观预留额度
- **调解**：调用后根据实际用量调整
- **滑动窗口**：RPM/TPM 多窗口限制

---

### 3. Dify 企业级实现

**多层配额设计**：
```python
# 1. Workspace 级配额
class WorkspaceQuota:
    monthly_budget_usd: float = 100.0
    daily_request_limit: int = 10000
    
# 2. User 级配额
class UserQuota:
    daily_request_limit: int = 1000
    hourly_token_limit: int = 100000
    
# 3. Model 级价格表
MODEL_PRICING = {
    "gpt-4": {"input": 0.03, "output": 0.06},
    "gpt-3.5-turbo": {"input": 0.0005, "output": 0.0015},
}
```

**配额检查流程**：
```python
def check_quota(user_id, model, estimated_tokens):
    # 1. 检查 Workspace 月预算
    if workspace_usage.monthly_cost >= workspace.monthly_budget:
        raise QuotaExceeded("workspace_budget")
    
    # 2. 检查用户日限制
    if user_usage.daily_requests >= user_quota.daily_request_limit:
        raise QuotaExceeded("user_daily_requests")
    
    # 3. 检查用户时令牌限制
    if user_usage.hourly_tokens + estimated_tokens > user_quota.hourly_token_limit:
        raise QuotaExceeded("user_hourly_tokens")
    
    return True
```

---

## 核心功能

### 1. 实时用量记录

**记录内容**：
- Token 消耗（input/output）
- 请求次数
- 成本（USD）
- 延迟（ms）
- 模型标识
- 用户标识
- 会话标识
- 时间戳

**记录时机**：
- LLM 调用返回后立即记录
- 流式响应需累积后记录
- 失败请求也要记录（成本为 0）

---

### 2. 多维度统计

**维度组合**：
```
用户维度：
  - 总用量
  - 按模型分组
  - 按日期分组
  - 按会话分组

模型维度：
  - 总调用次数
  - 平均延迟
  - 总成本
  - 按用户排名

时间维度：
  - 按小时聚合
  - 按天聚合
  - 按月聚合
```

---

### 3. 配额限制

**限制类型**：

| 限制维度 | 窗口类型 | 默认值 | 说明 |
|---------|---------|--------|------|
| 用户日请求数 | 固定窗口 | 1000 | 防止滥用 |
| 用户小时 Token | 滑动窗口 | 100k | 防止突发 |
| 用户月成本 | 累积 | $10 | 防止超支 |
| 单次请求 Token | 即时 | 4k | 防止超长输入 |

**限制策略**：
```go
type QuotaPolicy struct {
    // 请求数限制
    DailyRequests   int `json:"daily_requests"`
    HourlyRequests  int `json:"hourly_requests"`
    
    // Token 限制
    HourlyTokens    int `json:"hourly_tokens"`
    DailyTokens     int `json:"daily_tokens"`
    
    // 成本限制
    MonthlyBudgetUSD float64 `json:"monthly_budget_usd"`
    
    // 单次请求限制
    MaxTokensPerRequest int `json:"max_tokens_per_request"`
}
```

---

### 4. 成本计算

**价格表设计**：
```go
type ModelPricing struct {
    ModelID      string  `json:"model_id"`       // "gpt-4o"
    Provider     string  `json:"provider"`       // "openai"
    InputPrice   float64 `json:"input_price"`    // per 1M tokens
    OutputPrice  float64 `json:"output_price"`   // per 1M tokens
    Currency     string  `json:"currency"`       // "USD"
    EffectiveAt  time.Time `json:"effective_at"` // 价格生效时间
}
```

**成本计算公式**：
```go
func CalculateCost(model string, tokensIn, tokensOut int) float64 {
    pricing := GetModelPricing(model)
    
    costIn := float64(tokensIn) / 1_000_000.0 * pricing.InputPrice
    costOut := float64(tokensOut) / 1_000_000.0 * pricing.OutputPrice
    
    return costIn + costOut
}
```

---

## 数据模型设计

### 1. 用量记录表（usage_records）

```go
type UsageRecord struct {
    ID            int64     `gorm:"primaryKey;autoIncrement"`
    UserID        string    `gorm:"type:varchar(64);index;not null"`
    SessionID     string    `gorm:"type:varchar(36);index"`
    MessageID     *int64    `gorm:"index"`
    
    // 模型信息
    Provider      string    `gorm:"type:varchar(32);not null"`  // "openai", "anthropic"
    Model         string    `gorm:"type:varchar(64);not null"`  // "gpt-4o"
    
    // 用量
    TokensIn      int       `gorm:"not null"`
    TokensOut     int       `gorm:"not null"`
    TokensTotal   int       `gorm:"not null"`
    
    // 成本
    CostUSD       float64   `gorm:"type:double precision;not null"`
    
    // 性能
    LatencyMs     int       `gorm:"not null"`
    
    // 状态
    Status        string    `gorm:"type:varchar(16);not null"` // "success", "error"
    ErrorMessage  string    `gorm:"type:text"`
    
    // 来源
    Source        string    `gorm:"type:varchar(32)"` // "chat", "knowledge_test", "tool"
    
    CreatedAt     time.Time `gorm:"index;not null"`
}
```

**索引设计**：
```sql
-- 按用户查询
CREATE INDEX idx_usage_user_created ON usage_records(user_id, created_at DESC);

-- 按会话查询
CREATE INDEX idx_usage_session ON usage_records(session_id, created_at DESC);

-- 按模型统计
CREATE INDEX idx_usage_model_created ON usage_records(model, created_at DESC);

-- 按日期聚合
CREATE INDEX idx_usage_date ON usage_records(DATE(created_at), user_id);
```

---

### 2. 用户配额表（user_quotas）

```go
type UserQuota struct {
    UserID                string    `gorm:"type:varchar(64);primaryKey"`
    
    // 请求数限制
    DailyRequestLimit     int       `gorm:"not null;default:1000"`
    HourlyRequestLimit    int       `gorm:"not null;default:100"`
    
    // Token 限制
    HourlyTokenLimit      int       `gorm:"not null;default:100000"`
    DailyTokenLimit       int       `gorm:"not null;default:1000000"`
    
    // 成本限制
    MonthlyBudgetUSD      float64   `gorm:"type:double precision;not null;default:10.0"`
    
    // 单次请求限制
    MaxTokensPerRequest   int       `gorm:"not null;default:4000"`
    
    // 是否使用自己的 API Key
    UseOwnKeys            bool      `gorm:"not null;default:false"`
    
    CreatedAt             time.Time `gorm:"not null"`
    UpdatedAt             time.Time `gorm:"not null"`
}
```

---

### 3. 配额使用缓存表（quota_usage_cache）

**用途**：快速查询当前用量，避免每次聚合 usage_records

```go
type QuotaUsageCache struct {
    UserID        string    `gorm:"type:varchar(64);not null"`
    WindowType    string    `gorm:"type:varchar(16);not null"` // "hourly", "daily", "monthly"
    WindowStart   time.Time `gorm:"not null"`
    
    Requests      int       `gorm:"not null;default:0"`
    Tokens        int       `gorm:"not null;default:0"`
    CostUSD       float64   `gorm:"type:double precision;not null;default:0"`
    
    UpdatedAt     time.Time `gorm:"not null"`
}

// 复合主键
func (QuotaUsageCache) TableName() string { return "quota_usage_cache" }
```

**主键**：`(user_id, window_type, window_start)`

---

### 4. 模型价格表（model_pricing）

```go
type ModelPricing struct {
    ID              int64     `gorm:"primaryKey;autoIncrement"`
    Provider        string    `gorm:"type:varchar(32);not null"`
    Model           string    `gorm:"type:varchar(64);not null"`
    
    InputPricePer1M  float64  `gorm:"type:double precision;not null"`  // 每百万 token
    OutputPricePer1M float64  `gorm:"type:double precision;not null"`
    
    Currency        string    `gorm:"type:varchar(8);not null;default:'USD'"`
    EffectiveAt     time.Time `gorm:"not null"`
    ExpiresAt       *time.Time
    
    CreatedAt       time.Time `gorm:"not null"`
}
```

**唯一约束**：`(provider, model, effective_at)`

---

## API 设计

### 1. 记录用量（内部调用）

```go
// RecordUsage 记录一次 LLM 调用的用量
func (s *BillingService) RecordUsage(ctx context.Context, req RecordUsageRequest) error

type RecordUsageRequest struct {
    UserID      string
    SessionID   string
    MessageID   *int64
    
    Provider    string
    Model       string
    
    TokensIn    int
    TokensOut   int
    
    LatencyMs   int
    Status      string
    ErrorMsg    string
    Source      string
}
```

---

### 2. 检查配额（调用前）

```go
// CheckQuota 检查用户是否有足够配额
func (s *BillingService) CheckQuota(ctx context.Context, req CheckQuotaRequest) (*QuotaCheckResult, error)

type CheckQuotaRequest struct {
    UserID           string
    Model            string
    EstimatedTokens  int
}

type QuotaCheckResult struct {
    Allowed          bool
    DeniedReason     string  // "daily_requests", "hourly_tokens", "monthly_budget"
    RetryAfterSeconds int
    CurrentUsage     QuotaUsage
    Limits           QuotaPolicy
}

type QuotaUsage struct {
    HourlyRequests   int
    DailyRequests    int
    HourlyTokens     int
    DailyTokens      int
    MonthlyCostUSD   float64
}
```

---

### 3. 获取用量统计（API）

**按用户查询**：
```
GET /api/v1/billing/usage

Query:
  - user_id: string (required)
  - start_date: string (ISO 8601, optional, default: 30 days ago)
  - end_date: string (ISO 8601, optional, default: now)
  - group_by: string (optional, "day"|"model"|"session")

Response:
{
  "user_id": "user_123",
  "period": {
    "start": "2025-01-01T00:00:00Z",
    "end": "2025-01-31T23:59:59Z"
  },
  "summary": {
    "total_requests": 1500,
    "total_tokens": 500000,
    "total_cost_usd": 2.35
  },
  "breakdown": [
    {
      "date": "2025-01-15",
      "requests": 50,
      "tokens": 15000,
      "cost_usd": 0.08
    }
  ]
}
```

---

**按模型统计**：
```
GET /api/v1/billing/models

Response:
{
  "models": [
    {
      "provider": "openai",
      "model": "gpt-4o",
      "total_requests": 500,
      "total_tokens": 200000,
      "total_cost_usd": 1.20,
      "avg_latency_ms": 850
    }
  ]
}
```

---

### 4. 管理配额（API）

**获取配额**：
```
GET /api/v1/billing/quota

Response:
{
  "user_id": "user_123",
  "limits": {
    "daily_requests": 1000,
    "hourly_tokens": 100000,
    "monthly_budget_usd": 10.0
  },
  "current_usage": {
    "today_requests": 50,
    "this_hour_tokens": 5000,
    "this_month_cost_usd": 2.35
  },
  "remaining": {
    "today_requests": 950,
    "this_hour_tokens": 95000,
    "this_month_budget_usd": 7.65
  }
}
```

---

**更新配额（管理员）**：
```
PATCH /api/v1/admin/users/:user_id/quota

Body:
{
  "daily_request_limit": 2000,
  "monthly_budget_usd": 50.0
}
```

---

## 实现步骤

### Phase 1: 核心记录（1-2 天）

1. **数据模型**
   - 创建 4 张表的 migration
   - 实现 GORM 模型

2. **价格表初始化**
   - 内置主流模型价格
   - 提供更新脚本

3. **基础记录**
   - 实现 `RecordUsage` 方法
   - 在 `chat_service.go` 中集成调用
   - 计算成本并存储

---

### Phase 2: 配额检查（2-3 天）

1. **配额缓存实现**
   - Redis 缓存当前窗口用量
   - 定时同步到 PostgreSQL

2. **检查逻辑**
   - 实现 `CheckQuota` 方法
   - 多级限制检查
   - 返回详细拒绝原因

3. **集成到调用流程**
   - `chat_service.go` 调用前检查
   - 检索测试调用前检查
   - Tool 调用前检查

---

### Phase 3: 统计查询（2-3 天）

1. **聚合查询**
   - 按日期聚合
   - 按模型聚合
   - 按会话聚合

2. **API 实现**
   - Handler: `billing.go`
   - Service: `billing_service.go`
   - Store: `usage_stats.go`

3. **缓存优化**
   - 聚合结果缓存
   - 避免重复计算

---

### Phase 4: 前端界面（3-4 天）

见下节。

---

## 前端界面

### 1. 用量仪表盘页面

**路径**: `frontend/src/pages/billing/BillingPage.tsx`

**布局**：
```
┌─────────────────────────────────────────┐
│ 用量与成本                               │
├─────────────────────────────────────────┤
│ 📊 概览卡片                             │
│ ┌──────┐ ┌──────┐ ┌──────┐ ┌──────┐   │
│ │今日  │ │本月  │ │剩余  │ │总成本│   │
│ │请求  │ │Token │ │额度  │ │      │   │
│ └──────┘ └──────┘ └──────┘ └──────┘   │
├─────────────────────────────────────────┤
│ 📈 趋势图                               │
│ [折线图：过去 30 天的用量趋势]           │
├─────────────────────────────────────────┤
│ 🔍 明细表                               │
│ 时间 | 模型 | Tokens | 成本 | 会话     │
│ ──────────────────────────────────────│
│ 14:30 | gpt-4o | 1.2k | $0.02 | [链接] │
└─────────────────────────────────────────┘
```

---

### 2. 核心组件

**UsageSummaryCards.tsx**:
```tsx
interface UsageSummary {
  todayRequests: number;
  monthlyTokens: number;
  monthlyCost: number;
  remainingBudget: number;
  dailyLimit: number;
  monthlyLimit: number;
}

const UsageSummaryCards: React.FC<{data: UsageSummary}> = ({data}) => {
  return (
    <div className="grid grid-cols-4 gap-4">
      <Card>
        <CardTitle>今日请求</CardTitle>
        <CardValue>{data.todayRequests}</CardValue>
        <CardProgress value={data.todayRequests} max={data.dailyLimit} />
      </Card>
      
      <Card>
        <CardTitle>本月 Token</CardTitle>
        <CardValue>{formatNumber(data.monthlyTokens)}</CardValue>
      </Card>
      
      <Card>
        <CardTitle>剩余额度</CardTitle>
        <CardValue>${data.remainingBudget.toFixed(2)}</CardValue>
        <CardSubtext>/ ${data.monthlyLimit.toFixed(2)}</CardSubtext>
      </Card>
      
      <Card>
        <CardTitle>总成本</CardTitle>
        <CardValue>${data.monthlyCost.toFixed(4)}</CardValue>
      </Card>
    </div>
  );
};
```

---

**UsageTrendChart.tsx**:
```tsx
import { LineChart, Line, XAxis, YAxis, CartesianGrid, Tooltip, Legend } from 'recharts';

interface UsageTrendChartProps {
  data: Array<{
    date: string;
    requests: number;
    tokens: number;
    cost: number;
  }>;
}

const UsageTrendChart: React.FC<UsageTrendChartProps> = ({data}) => {
  return (
    <LineChart width={800} height={300} data={data}>
      <CartesianGrid strokeDasharray="3 3" />
      <XAxis dataKey="date" />
      <YAxis yAxisId="left" />
      <YAxis yAxisId="right" orientation="right" />
      <Tooltip />
      <Legend />
      <Line yAxisId="left" type="monotone" dataKey="requests" stroke="#8884d8" name="请求数" />
      <Line yAxisId="right" type="monotone" dataKey="cost" stroke="#82ca9d" name="成本 ($)" />
    </LineChart>
  );
};
```

---

**UsageDetailTable.tsx**:
```tsx
interface UsageRecord {
  id: number;
  timestamp: string;
  model: string;
  tokens: number;
  cost: number;
  sessionId: string;
  status: string;
}

const UsageDetailTable: React.FC<{records: UsageRecord[]}> = ({records}) => {
  return (
    <table className="usage-table">
      <thead>
        <tr>
          <th>时间</th>
          <th>模型</th>
          <th>Tokens</th>
          <th>成本</th>
          <th>会话</th>
          <th>状态</th>
        </tr>
      </thead>
      <tbody>
        {records.map(record => (
          <tr key={record.id}>
            <td>{formatTimestamp(record.timestamp)}</td>
            <td>{record.model}</td>
            <td>{formatNumber(record.tokens)}</td>
            <td>${record.cost.toFixed(4)}</td>
            <td>
              <Link to={`/chat/${record.sessionId}`}>
                {record.sessionId.slice(0, 8)}
              </Link>
            </td>
            <td>
              <StatusBadge status={record.status} />
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
};
```

---

### 3. 配额告警 UI

**当用户接近配额限制时显示警告**：

```tsx
const QuotaWarningBanner: React.FC<{usage: QuotaUsage, limits: QuotaPolicy}> = ({usage, limits}) => {
  const requestPercentage = (usage.dailyRequests / limits.dailyRequests) * 100;
  const budgetPercentage = (usage.monthlyCostUSD / limits.monthlyBudgetUSD) * 100;
  
  if (requestPercentage > 90 || budgetPercentage > 90) {
    return (
      <Alert type="warning">
        <AlertIcon />
        <AlertTitle>配额即将耗尽</AlertTitle>
        <AlertDescription>
          {requestPercentage > 90 && `今日请求已使用 ${requestPercentage.toFixed(0)}%`}
          {budgetPercentage > 90 && `本月预算已使用 ${budgetPercentage.toFixed(0)}%`}
        </AlertDescription>
        <AlertAction onClick={() => navigate('/settings/quota')}>
          调整配额
        </AlertAction>
      </Alert>
    );
  }
  
  return null;
};
```

---

## 技术细节

### 1. Redis 缓存设计

**Key 设计**：
```
quota:{user_id}:hourly:{timestamp_hour}  -> {requests, tokens, cost}
quota:{user_id}:daily:{date}             -> {requests, tokens, cost}
quota:{user_id}:monthly:{year_month}     -> {requests, tokens, cost}
```

**TTL 设置**：
- 小时窗口：2 小时
- 日窗口：48 小时
- 月窗口：33 天

**原子操作**：
```go
func (s *BillingService) IncrementQuotaUsage(ctx context.Context, userID string, tokens int, cost float64) error {
    pipe := s.redis.Pipeline()
    
    now := time.Now()
    hourKey := fmt.Sprintf("quota:%s:hourly:%s", userID, now.Format("2006010215"))
    dayKey := fmt.Sprintf("quota:%s:daily:%s", userID, now.Format("20060102"))
    monthKey := fmt.Sprintf("quota:%s:monthly:%s", userID, now.Format("200601"))
    
    pipe.HIncrBy(ctx, hourKey, "requests", 1)
    pipe.HIncrBy(ctx, hourKey, "tokens", int64(tokens))
    pipe.HIncrByFloat(ctx, hourKey, "cost", cost)
    pipe.Expire(ctx, hourKey, 2*time.Hour)
    
    pipe.HIncrBy(ctx, dayKey, "requests", 1)
    pipe.HIncrBy(ctx, dayKey, "tokens", int64(tokens))
    pipe.HIncrByFloat(ctx, dayKey, "cost", cost)
    pipe.Expire(ctx, dayKey, 48*time.Hour)
    
    pipe.HIncrBy(ctx, monthKey, "requests", 1)
    pipe.HIncrBy(ctx, monthKey, "tokens", int64(tokens))
    pipe.HIncrByFloat(ctx, monthKey, "cost", cost)
    pipe.Expire(ctx, monthKey, 33*24*time.Hour)
    
    _, err := pipe.Exec(ctx)
    return err
}
```

---

### 2. 配额检查优化

**检查顺序**（快速失败）：
```go
func (s *BillingService) CheckQuota(ctx context.Context, req CheckQuotaRequest) (*QuotaCheckResult, error) {
    // 1. 先检查单次请求限制（最快）
    if req.EstimatedTokens > s.getMaxTokensPerRequest(req.UserID) {
        return &QuotaCheckResult{
            Allowed: false,
            DeniedReason: "max_tokens_per_request",
        }, nil
    }
    
    // 2. 检查小时限制（Redis 缓存）
    hourlyUsage, err := s.getHourlyUsage(ctx, req.UserID)
    if err != nil {
        return nil, err
    }
    
    if hourlyUsage.Requests >= s.getHourlyRequestLimit(req.UserID) {
        return &QuotaCheckResult{
            Allowed: false,
            DeniedReason: "hourly_requests",
            RetryAfterSeconds: s.getSecondsUntilNextHour(),
        }, nil
    }
    
    if hourlyUsage.Tokens + req.EstimatedTokens > s.getHourlyTokenLimit(req.UserID) {
        return &QuotaCheckResult{
            Allowed: false,
            DeniedReason: "hourly_tokens",
            RetryAfterSeconds: s.getSecondsUntilNextHour(),
        }, nil
    }
    
    // 3. 检查日限制（Redis 缓存）
    dailyUsage, err := s.getDailyUsage(ctx, req.UserID)
    if err != nil {
        return nil, err
    }
    
    if dailyUsage.Requests >= s.getDailyRequestLimit(req.UserID) {
        return &QuotaCheckResult{
            Allowed: false,
            DeniedReason: "daily_requests",
        }, nil
    }
    
    // 4. 检查月预算（Redis 缓存 + 估算）
    monthlyUsage, err := s.getMonthlyUsage(ctx, req.UserID)
    if err != nil {
        return nil, err
    }
    
    estimatedCost := s.estimateCost(req.Model, req.EstimatedTokens)
    if monthlyUsage.CostUSD + estimatedCost > s.getMonthlyBudget(req.UserID) {
        return &QuotaCheckResult{
            Allowed: false,
            DeniedReason: "monthly_budget",
        }, nil
    }
    
    // 全部通过
    return &QuotaCheckResult{
        Allowed: true,
        CurrentUsage: QuotaUsage{
            HourlyRequests: hourlyUsage.Requests,
            HourlyTokens: hourlyUsage.Tokens,
            DailyRequests: dailyUsage.Requests,
            MonthlyCostUSD: monthlyUsage.CostUSD,
        },
    }, nil
}
```

---

### 3. 成本估算

**输入 token 估算**：
```go
func EstimateInputTokens(messages []Message) int {
    // 简单估算：每个字符约 0.25 个 token（英文）
    // 中文约 1 个字符 = 1 个 token
    totalChars := 0
    for _, msg := range messages {
        totalChars += len(msg.Content)
    }
    
    // 保守估算：乘以 1.2 的安全系数
    return int(float64(totalChars) * 1.2)
}
```

**输出 token 估算**：
```go
func EstimateOutputTokens(maxTokens int) int {
    // 使用用户指定的 max_tokens，或默认 1000
    if maxTokens > 0 {
        return maxTokens
    }
    return 1000
}
```

---

## 测试计划

### 1. 单元测试

```go
// billing_service_test.go

func TestRecordUsage(t *testing.T) {
    tests := []struct {
        name string
        req  RecordUsageRequest
        want error
    }{
        {
            name: "正常记录",
            req: RecordUsageRequest{
                UserID: "user_123",
                Model: "gpt-4o",
                TokensIn: 100,
                TokensOut: 200,
            },
            want: nil,
        },
    }
    
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            err := service.RecordUsage(ctx, tt.req)
            if err != tt.want {
                t.Errorf("got %v, want %v", err, tt.want)
            }
        })
    }
}

func TestCheckQuota(t *testing.T) {
    // 测试各种配额限制场景
}

func TestCalculateCost(t *testing.T) {
    tests := []struct {
        model      string
        tokensIn   int
        tokensOut  int
        wantCost   float64
    }{
        {"gpt-4o", 1000, 1000, 0.015}, // $5/$15 per 1M
    }
    
    for _, tt := range tests {
        got := CalculateCost(tt.model, tt.tokensIn, tt.tokensOut)
        if math.Abs(got - tt.wantCost) > 0.0001 {
            t.Errorf("got %.4f, want %.4f", got, tt.wantCost)
        }
    }
}
```

---

### 2. 集成测试

```go
func TestQuotaEnforcement(t *testing.T) {
    // 1. 创建测试用户，设置低配额
    user := createTestUser(t, &UserQuota{
        DailyRequestLimit: 10,
        MonthlyBudgetUSD: 0.1,
    })
    
    // 2. 执行 10 次请求，应该全部成功
    for i := 0; i < 10; i++ {
        result, err := service.CheckQuota(ctx, CheckQuotaRequest{
            UserID: user.ID,
            Model: "gpt-4o",
            EstimatedTokens: 100,
        })
        require.NoError(t, err)
        require.True(t, result.Allowed)
    }
    
    // 3. 第 11 次请求应该被拒绝
    result, err := service.CheckQuota(ctx, CheckQuotaRequest{
        UserID: user.ID,
        Model: "gpt-4o",
        EstimatedTokens: 100,
    })
    require.NoError(t, err)
    require.False(t, result.Allowed)
    require.Equal(t, "daily_requests", result.DeniedReason)
}
```

---

## 配置项

**config.yaml**:
```yaml
billing:
  # 默认配额
  default_quota:
    daily_requests: 1000
    hourly_requests: 100
    hourly_tokens: 100000
    daily_tokens: 1000000
    monthly_budget_usd: 10.0
    max_tokens_per_request: 4000
  
  # 价格表更新
  pricing_update_cron: "0 0 * * *"  # 每天凌晨更新
  
  # 缓存配置
  redis:
    usage_cache_prefix: "quota:"
    hourly_ttl: 7200     # 2 小时
    daily_ttl: 172800    # 48 小时
    monthly_ttl: 2851200 # 33 天
  
  # 告警阈值
  alerts:
    warn_at_percentage: 80  # 使用 80% 时发出警告
    block_at_percentage: 95 # 使用 95% 时阻止
```

---

## 迁移路径

### 现有系统集成

**Step 1**: 创建数据表
```bash
make migrate-up
```

**Step 2**: 初始化价格表
```bash
go run cmd/init-pricing/main.go
```

**Step 3**: 修改 `chat_service.go`
```go
// 在 StreamChatCompletion 方法中

// 1. 调用前检查配额
quotaResult, err := s.billingService.CheckQuota(ctx, billing.CheckQuotaRequest{
    UserID: req.UserID,
    Model: req.Model,
    EstimatedTokens: estimateTokens(req.Messages),
})
if err != nil {
    return err
}
if !quotaResult.Allowed {
    return fmt.Errorf("配额不足: %s", quotaResult.DeniedReason)
}

// 2. 执行 LLM 调用
response, err := s.llmClient.StreamCompletion(ctx, req)

// 3. 调用后记录用量
defer func() {
    _ = s.billingService.RecordUsage(ctx, billing.RecordUsageRequest{
        UserID: req.UserID,
        SessionID: req.SessionID,
        Model: req.Model,
        TokensIn: response.Usage.PromptTokens,
        TokensOut: response.Usage.CompletionTokens,
        LatencyMs: int(time.Since(startTime).Milliseconds()),
        Status: "success",
    })
}()
```

---

## 总结

### 核心设计要点

1. **透明记录**：在 LLM 调用层拦截，对业务透明
2. **多级缓存**：Redis 热数据 + PostgreSQL 持久化
3. **快速检查**：配额检查优化到 10ms 内
4. **精确计费**：基于实际用量，而非估算
5. **用户友好**：清晰的配额展示和告警

### 预期性能

- 配额检查延迟：< 10ms
- 用量记录延迟：< 5ms（异步）
- 统计查询：< 100ms（带缓存）
- 存储开销：约 100 字节/次调用

### 后续优化

1. **实时推送**：WebSocket 推送用量更新
2. **预测告警**：基于历史趋势预测配额耗尽时间
3. **成本优化建议**：推荐更便宜的模型
4. **批量分析**：导出详细报表

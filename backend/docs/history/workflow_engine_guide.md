# Workflow 引擎详解

## 🤔 什么是 Workflow 引擎？

### 简单理解

**Workflow（工作流）引擎** = 一个帮你**自动化执行多步骤任务**的工具

就像工厂的流水线：
```
原材料 → 切割 → 打磨 → 组装 → 质检 → 包装 → 出厂
```

每一步都是自动进行的，前一步完成后自动触发下一步。

---

## 📖 核心概念

### 1. 什么是 Workflow（工作流）？

就是一系列**按顺序执行的步骤**，可以包含：
- **顺序执行**：步骤 A → 步骤 B → 步骤 C
- **并行执行**：步骤 A 和 步骤 B 同时进行
- **条件分支**：如果 X，则执行 A；否则执行 B
- **循环重试**：失败了自动重试 3 次

### 示例：发送邮件工作流

```
1. 获取用户列表
2. 对每个用户：
   a. 生成个性化内容
   b. 发送邮件
   c. 记录日志
3. 生成统计报告
```

---

## 🛠️ 主流 Workflow 引擎对比

### 1. **n8n**（最易上手，开源）

**特点**：
- ✅ 可视化拖拽界面（像搭积木）
- ✅ 自带 300+ 集成（Gmail、Slack、HTTP、数据库...）
- ✅ 开源免费
- ✅ 适合非程序员

**界面**：
```
┌─────────┐    ┌─────────┐    ┌─────────┐
│ Trigger │───→│ Process │───→│  Send   │
│  定时   │    │  数据   │    │  邮件   │
└─────────┘    └─────────┘    └─────────┘
```

**示例场景**：
- 每天早上 9 点从数据库读取数据，生成报表，发送到 Slack
- GitHub 有新 Issue → 自动分配给团队成员 → 发送通知
- 用户注册 → 发送欢迎邮件 → 添加到 CRM

**如何使用**：
```bash
# 1. 安装（Docker）
docker run -p 5678:5678 n8nio/n8n

# 2. 打开浏览器访问 http://localhost:5678
# 3. 拖拽节点创建工作流
# 4. 点击执行
```

**官网**：https://n8n.io/

---

### 2. **Temporal**（企业级，强大）

**特点**：
- ✅ 编写代码定义工作流（Go/Python/Java）
- ✅ 自动重试、失败恢复
- ✅ 长时间运行任务（几天/几周）
- ✅ 分布式、高可用

**代码示例**（Go）：
```go
// 定义工作流
func EmailWorkflow(ctx workflow.Context, users []User) error {
    // 步骤 1：生成内容
    var content string
    err := workflow.ExecuteActivity(ctx, GenerateContent).Get(ctx, &content)
    
    // 步骤 2：并行发送邮件
    var futures []workflow.Future
    for _, user := range users {
        future := workflow.ExecuteActivity(ctx, SendEmail, user, content)
        futures = append(futures, future)
    }
    
    // 等待所有完成
    for _, f := range futures {
        f.Get(ctx, nil)
    }
    
    return nil
}
```

**适用场景**：
- 量化交易回测（需要几小时/几天）
- 订单处理（下单 → 支付 → 发货 → 确认收货）
- 数据管道（ETL：提取 → 转换 → 加载）

**官网**：https://temporal.io/

---

### 3. **Airflow**（数据工程专用）

**特点**：
- ✅ Python 编写 DAG（有向无环图）
- ✅ 适合数据处理任务
- ✅ 丰富的调度功能（定时、依赖）
- ✅ 大公司广泛使用（Airbnb、Netflix）

**代码示例**（Python）：
```python
from airflow import DAG
from airflow.operators.python import PythonOperator
from datetime import datetime

# 定义任务
def extract():
    print("提取数据...")

def transform():
    print("转换数据...")

def load():
    print("加载数据...")

# 定义工作流
with DAG('etl_pipeline', start_date=datetime(2024, 1, 1), schedule='@daily') as dag:
    t1 = PythonOperator(task_id='extract', python_callable=extract)
    t2 = PythonOperator(task_id='transform', python_callable=transform)
    t3 = PythonOperator(task_id='load', python_callable=load)
    
    # 定义依赖关系
    t1 >> t2 >> t3  # extract → transform → load
```

**适用场景**：
- 数据 ETL（从多个数据源提取、转换、加载）
- 机器学习训练管道
- 定时任务调度

**官网**：https://airflow.apache.org/

---

### 4. **Zapier**（SaaS，无需编码）

**特点**：
- ✅ 完全在线，无需部署
- ✅ 拖拽式创建（比 n8n 更简单）
- ✅ 适合非技术人员
- ❌ 付费（免费版限制多）

**示例场景**：
- Gmail 收到邮件 → 自动保存附件到 Google Drive
- Slack 有新消息 → 自动记录到 Notion
- Twitter 发推文 → 自动转发到 LinkedIn

**官网**：https://zapier.com/

---

## 🎯 如何选择？

| 需求 | 推荐工具 | 理由 |
|------|---------|------|
| **非程序员，简单自动化** | n8n / Zapier | 可视化，易上手 |
| **企业级，长期任务** | Temporal | 可靠性高，自动重试 |
| **数据处理，定时任务** | Airflow | 专为数据管道设计 |
| **代码量化策略** | Temporal / 自研 | 灵活性高 |

---

## 🏗️ Workflow 引擎的核心功能

### 1. **调度（Scheduling）**

```
定时触发：
  - 每天 9:00 执行
  - 每小时执行
  - Cron 表达式：0 9 * * *

事件触发：
  - 新用户注册时
  - 收到 Webhook 时
  - 文件上传时
```

---

### 2. **并行执行（Parallel Execution）**

```
任务 A
  ├─ 子任务 1（并行）
  ├─ 子任务 2（并行）
  └─ 子任务 3（并行）
任务 B（等待 A 全部完成）
```

**示例**：量化策略回测
```
1. 加载历史数据
2. 并行回测：
   - 策略 A 回测
   - 策略 B 回测
   - 策略 C 回测
3. 汇总结果
```

---

### 3. **错误处理（Error Handling）**

```
执行任务
  ├─ 成功 → 下一步
  └─ 失败 → 重试 3 次
           └─ 仍失败 → 发送告警
```

---

### 4. **状态持久化（State Persistence）**

```
工作流运行中：
  - 步骤 1：完成 ✅
  - 步骤 2：运行中 🔄
  - 步骤 3：等待中 ⏳

如果服务器重启：
  - 从步骤 2 继续，不会从头开始
```

---

## 💡 你的项目可以怎么用？

### 场景 1：量化策略回测

**不用 Workflow 引擎**：
```go
// 用户提交回测 → 阻塞等待 10 分钟 → 返回结果
func Backtest(params) {
    result := runBacktest(params)  // 阻塞 10 分钟
    return result
}
```

**用 Workflow 引擎**：
```go
// 用户提交回测 → 立即返回任务 ID → 后台执行
func SubmitBacktest(params) string {
    taskID := workflow.Start(BacktestWorkflow, params)
    return taskID  // 立即返回，不阻塞
}

// 工作流定义
func BacktestWorkflow(ctx, params) {
    // 步骤 1：加载数据
    data := LoadData(params.symbol, params.startDate, params.endDate)
    
    // 步骤 2：运行回测
    result := RunStrategy(data, params.strategy)
    
    // 步骤 3：保存结果
    SaveResult(params.taskID, result)
    
    // 步骤 4：发送通知
    NotifyUser(params.userID, result)
}
```

**好处**：
- ✅ 不阻塞用户（立即返回）
- ✅ 失败自动重试
- ✅ 可以查看进度
- ✅ 服务器重启不会丢失任务

---

### 场景 2：数据分析报告生成

```
1. 从数据库提取数据（5分钟）
2. 并行处理：
   - 生成趋势图表
   - 计算统计指标
   - 生成文字总结
3. 合并为 PDF
4. 发送邮件
```

**工作流定义**：
```go
func ReportWorkflow(ctx, userID) {
    // 1. 提取数据
    var data []Record
    workflow.ExecuteActivity(ctx, ExtractData, userID).Get(ctx, &data)
    
    // 2. 并行生成
    chartFuture := workflow.ExecuteActivity(ctx, GenerateChart, data)
    statsFuture := workflow.ExecuteActivity(ctx, CalcStats, data)
    summaryFuture := workflow.ExecuteActivity(ctx, GenerateSummary, data)
    
    var chart, stats, summary interface{}
    chartFuture.Get(ctx, &chart)
    statsFuture.Get(ctx, &stats)
    summaryFuture.Get(ctx, &summary)
    
    // 3. 合并
    var pdf []byte
    workflow.ExecuteActivity(ctx, GeneratePDF, chart, stats, summary).Get(ctx, &pdf)
    
    // 4. 发送
    workflow.ExecuteActivity(ctx, SendEmail, userID, pdf)
}
```

---

## 🚀 快速上手 n8n（最简单）

### 1. 安装

```bash
docker run -d \
  --name n8n \
  -p 5678:5678 \
  -v ~/.n8n:/home/node/.n8n \
  n8nio/n8n
```

### 2. 打开浏览器

```
http://localhost:5678
```

### 3. 创建第一个工作流

**示例：每天发送天气预报**

```
步骤 1：Schedule Trigger（定时触发）
  - 每天 8:00

步骤 2：HTTP Request（调用天气 API）
  - URL: https://api.weather.com/...
  - Method: GET

步骤 3：Function（处理数据）
  - 提取温度、天气描述

步骤 4：Email（发送邮件）
  - To: your@email.com
  - Subject: 今日天气
  - Body: 温度 {{$node["HTTP Request"].json["temp"]}}°C
```

### 4. 点击「Execute Workflow」

---

## 📚 学习资源

### n8n
- 官方文档：https://docs.n8n.io/
- YouTube 教程：搜索 "n8n tutorial"
- 中文教程：https://www.bilibili.com/（搜索 n8n）

### Temporal
- 官方文档：https://docs.temporal.io/
- Go SDK：https://github.com/temporalio/sdk-go
- 示例项目：https://github.com/temporalio/samples-go

### Airflow
- 官方文档：https://airflow.apache.org/docs/
- 中文教程：https://airflow.apachecn.org/

---

## 🎯 总结

### Workflow 引擎是什么？
一个自动化执行多步骤任务的工具，像工厂流水线一样自动运行。

### 适用场景
- ✅ 多步骤任务（3 步以上）
- ✅ 长时间运行（几分钟到几天）
- ✅ 需要重试机制
- ✅ 并行执行
- ✅ 定时任务

### 推荐选择
- **简单自动化**：n8n（拖拽界面）
- **企业级应用**：Temporal（代码定义）
- **数据处理**：Airflow（数据工程）

### 对你的项目
如果需要：
- 量化策略回测（长时间任务）
- 沙箱代码执行（需要重试）
- 数据分析报告（多步骤）

**推荐**：Temporal（Go SDK）或者自研简单的任务队列（PostgreSQL + Worker）

---

需要我帮你：
1. 设计一个适合你项目的 workflow 方案？
2. 或者用 n8n 创建一个示例工作流？

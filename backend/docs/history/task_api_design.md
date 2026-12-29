# 后台任务 API 接口设计

## 基础路径
```
/api/v1/tasks
```

---

## 接口列表

### 1. 创建任务
**POST** `/api/v1/tasks`

**请求体**:
```json
{
  "type": "sandbox_run",
  "name": "测试 Python 脚本",
  "input": {
    // 根据任务类型不同，input 字段不同
  },
  "priority": 5,
  "max_retries": 3
}
```

**响应**:
```json
{
  "id": "uuid",
  "type": "sandbox_run",
  "status": "pending",
  "created_at": "2024-12-26T12:00:00Z"
}
```

---

### 2. 查询任务详情
**GET** `/api/v1/tasks/:id`

**响应**:
```json
{
  "id": "uuid",
  "user_id": "uuid",
  "type": "sandbox_run",
  "name": "测试 Python 脚本",
  "status": "completed",
  "input": {...},
  "output": {...},
  "progress": 100,
  "progress_message": "执行完成",
  "logs": "...",
  "duration_ms": 5000,
  "created_at": "2024-12-26T12:00:00Z",
  "started_at": "2024-12-26T12:00:05Z",
  "completed_at": "2024-12-26T12:00:10Z"
}
```

---

### 3. 查询任务列表
**GET** `/api/v1/tasks`

**查询参数**:
- `status` - 任务状态（pending, running, completed, failed）
- `type` - 任务类型
- `limit` - 每页数量（默认 20）
- `offset` - 偏移量
- `order_by` - 排序字段（created_at, started_at）
- `order` - 排序方向（asc, desc）

**响应**:
```json
{
  "total": 100,
  "items": [
    {
      "id": "uuid",
      "type": "sandbox_run",
      "name": "任务1",
      "status": "completed",
      "progress": 100,
      "created_at": "2024-12-26T12:00:00Z",
      "duration_ms": 5000
    }
  ]
}
```

---

### 4. 取消任务
**POST** `/api/v1/tasks/:id/cancel`

**响应**:
```json
{
  "id": "uuid",
  "status": "cancelled"
}
```

---

### 5. 重试任务
**POST** `/api/v1/tasks/:id/retry`

**响应**:
```json
{
  "id": "uuid",
  "status": "pending",
  "retry_count": 1
}
```

---

### 6. 删除任务
**DELETE** `/api/v1/tasks/:id`

**响应**:
```json
{
  "message": "任务已删除"
}
```

---

### 7. 获取任务类型列表
**GET** `/api/v1/tasks/types`

**响应**:
```json
{
  "categories": {
    "代码执行": [
      {
        "type": "sandbox_run",
        "name": "沙箱代码执行",
        "description": "在隔离的 Docker 容器中执行代码",
        "icon": "🐳",
        "estimated_time": "秒-分钟",
        "implemented": true
      }
    ],
    "量化交易": [...],
    "数据处理": [...]
  }
}
```

---

### 8. 获取任务统计
**GET** `/api/v1/tasks/stats`

**响应**:
```json
{
  "total": 1000,
  "pending": 10,
  "running": 5,
  "completed": 950,
  "failed": 30,
  "timeout": 5,
  "by_type": {
    "sandbox_run": 500,
    "k3s_run": 300,
    "data_analysis": 200
  }
}
```

---

## 各任务类型的 Input 格式

### sandbox_run / k3s_run
```json
{
  "command": "python script.py",
  "work_dir": {
    "script.py": "print('hello')"
  },
  "memory_gb": 1,
  "cpu_cores": 1,
  "timeout_minutes": 10
}
```

### data_analysis
```json
{
  "data_source": "table_name",
  "filters": {...},
  "analysis_type": "statistics",
  "output_format": "pdf"
}
```

### data_import
```json
{
  "file_url": "https://...",
  "table_name": "users",
  "mapping": {...}
}
```

### document_process
```json
{
  "file_urls": ["https://..."],
  "knowledge_base_id": "uuid",
  "chunk_size": 500
}
```

---

## 错误响应

**格式**:
```json
{
  "error": "任务不存在",
  "code": "TASK_NOT_FOUND"
}
```

**错误码**:
- `TASK_NOT_FOUND` - 任务不存在
- `TASK_NOT_PENDING` - 任务状态不是 pending，无法取消
- `INVALID_TASK_TYPE` - 无效的任务类型
- `TASK_TYPE_NOT_IMPLEMENTED` - 任务类型未实现
- `INVALID_INPUT` - 输入参数无效
- `PERMISSION_DENIED` - 权限不足

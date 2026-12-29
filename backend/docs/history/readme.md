# 操作记录归档

本目录存放项目开发过程中生成的各类操作记录、设计方案和完成报告。

**总文档数：31个**  
**最后更新：2026-12-27**

---

## 📚 文档索引（按功能模块分类）

### 1. 核心系统

#### 任务系统
- [task_api_design.md](./task_api_design.md) - 任务 API 设计方案
- [task_system_report.md](./task_system_report.md) - 任务系统实现报告
- [background_tasks_research.md](./background_tasks_research.md) - 后台任务研究
- [worker_architecture.md](./worker_architecture.md) - Worker 架构设计
- [background_usage_memory_complete.md](./background_usage_memory_complete.md) - 后台任务/用量记录/记忆管理可用化完成报告（Cron 解析、原子领取、执行记录写入链路、画像持久化）

#### 工作流引擎
- [workflow_engine_guide.md](./workflow_engine_guide.md) - 工作流引擎使用指南

#### 执行记录系统
- [execution_records_design.md](./execution_records_design.md) - 执行记录设计方案
- [execution_records_acceptance.md](./execution_records_acceptance.md) - 执行记录验收报告

---

### 2. 知识库与检索

#### 知识库评估
- [knowledge_eval_frontend_backend_complete.md](./knowledge_eval_frontend_backend_complete.md) - 前后端完成报告
- [knowledge_eval_optimization_report.md](./knowledge_eval_optimization_report.md) - 优化报告
- [readme-eval.md](./readme-eval.md) - 评估系统说明文档
- [evaluation_backend_implementation.md](./evaluation_backend_implementation.md) - 评估后端实现
- [implementation_summary.md](./implementation_summary.md) - 实现总结

#### 元数据过滤
- [metadata_filtering.md](./metadata_filtering.md) - 元数据过滤设计
- [metadata_filtering_complete.md](./metadata_filtering_complete.md) - 元数据过滤完成报告
- [metadata_filtering_summary.md](./metadata_filtering_summary.md) - 元数据过滤总结

#### 查询增强
- [query_enhancement.md](./query_enhancement.md) - 查询增强功能设计
- [summary_recall_design.md](./summary_recall_design.md) - 总结回顾设计

---

### 3. 记忆系统

- [memory_system_completion_report.md](./memory_system_completion_report.md) - 记忆系统完成报告
  - 后端：5个核心模块（工作记忆、重要性评分、自动压缩、衰减机制、主动推送）
  - 前端：3个新组件（记忆卡片、用户画像、统计仪表板）
  - 总计：~4,627 行新代码
- [memory_page_optimization.md](./memory_page_optimization.md) - 前端页面优化方案

---

### 4. Prompt 管理

- [prompt_refactor_complete.md](./prompt_refactor_complete.md) - Prompt 重构完成报告
- [prompt_migration_todo.md](./prompt_migration_todo.md) - Prompt 迁移待办事项

---

### 5. 前端与 UI

- [frontend_design.md](./frontend_design.md) - 前端设计方案
- [memory_page_optimization.md](./memory_page_optimization.md) - 记忆页面优化（见记忆系统）

---

### 6. API 与接口

- [swagger.md](./swagger.md) - Swagger API 文档
- [swagger_summary.md](./swagger_summary.md) - Swagger 总结

---

### 7. 集成与部署

- [k3s_integration.md](./k3s_integration.md) - K3S 集成方案
- [deployment.md](./deployment.md) - 部署文档

---

### 8. Bug 修复与维护

- [bugfix_summary.md](./bugfix_summary.md) - Bug 修复总结
- [websearch_bug_analysis.md](./websearch_bug_analysis.md) - 网页搜索 Bug 分析

---

### 9. 研究与设计

- [agent_product_design_research.md](./agent_product_design_research.md) - Agent 产品设计研究

---

### 10. 使用指南

- [how_to_use_claude_efficiently.md](./how_to_use_claude_efficiently.md) - Claude 高效使用指南

---

## 📊 统计概览

### 按模块统计
- 核心系统（任务/工作流/执行记录）: 7个文档
- 知识库与检索: 10个文档
- 记忆系统: 2个文档
- Prompt 管理: 2个文档
- 前端与 UI: 1个文档
- API 与接口: 2个文档
- 集成与部署: 2个文档
- Bug 修复与维护: 2个文档
- 研究与设计: 1个文档
- 使用指南: 1个文档

**总计: 31个文档**

### 按时间统计
- 2024-12-27: 15个文档
- 2024-12-26: 3个文档
- 2024-12-25: 8个文档
- 2024-12-23: 2个文档

---

## 📝 文档命名规范

### 命名格式
```
{功能模块}_{文档类型}.md
```

**所有文件名使用小写字母和下划线分隔**

### 文档类型
- `design` - 设计方案
- `implementation` - 实现报告
- `complete` - 完成报告
- `report` - 综合报告
- `summary` - 总结
- `todo` - 待办事项
- `guide` - 使用指南
- `research` - 研究报告
- `analysis` - 分析报告

### 示例
- `memory_system_completion_report.md` - 记忆系统完成报告
- `task_api_design.md` - 任务 API 设计方案
- `swagger_summary.md` - Swagger 总结

---

## 🗂️ 目录结构

```
backend/docs/
├── history/                           # 历史操作记录（本目录）
│   ├── readme.md                      # 本索引文件
│   ├── 核心系统/                       # 任务、工作流、执行记录
│   ├── 知识库与检索/                    # 评估、元数据、查询
│   ├── 记忆系统/                       # 记忆管理相关
│   ├── Prompt管理/                    # Prompt 相关
│   ├── 前端与UI/                      # 前端设计
│   ├── API与接口/                     # API 文档
│   ├── 集成与部署/                     # 部署相关
│   ├── 研究与设计/                     # 研究报告
│   └── 使用指南/                      # 使用文档
│
├── api/                              # API 文档（如需要）
├── architecture/                     # 架构设计文档（如需要）
└── deployment/                       # 部署文档（如需要）
```

---

## 📌 快速查找

### 最近更新（2024-12-27）
1. 记忆系统全栈优化
2. 知识库评估系统
3. 任务系统设计
4. 工作流引擎
5. 执行记录系统

### 重要文档推荐
- 🌟 [memory_system_completion_report.md](./memory_system_completion_report.md) - 记忆系统完整实现
- 🌟 [workflow_engine_guide.md](./workflow_engine_guide.md) - 工作流引擎指南
- 🌟 [knowledge_eval_frontend_backend_complete.md](./knowledge_eval_frontend_backend_complete.md) - 知识库评估完整实现

---

## ⚙️ 归档规则

**所有 Claude 自动生成的操作记录、完成报告、优化方案等文档，只要不是用户明确要求输出到特定位置的，都直接创建在本目录。**

### 文件命名规则
- ✅ 使用小写字母
- ✅ 使用下划线分隔单词
- ✅ 使用 `.md` 扩展名
- ❌ 不使用大写字母
- ❌ 不使用短横线（除非是特殊情况，如 readme-eval.md）

### 不要放置的位置
- ❌ 项目根目录
- ❌ backend 根目录
- ❌ frontend/docs
- ❌ 其他任何临时位置

### 唯一例外
- ✅ 用户明确指定路径时，才输出到指定位置

---

**维护者**: Claude AI Assistant  
**最后更新**: 2024-12-27

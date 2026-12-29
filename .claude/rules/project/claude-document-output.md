---
skill: claude-document-output
description: Claude 自动生成文档的输出规范
applies_to: ["*.md"]
priority: high
---

# Claude 文档输出规范

## 📝 核心规则

**所有 Claude 自动生成的操作记录、完成报告、优化方案等文档，只要不是用户明确要求输出到特定位置的，都直接创建在：**

```
/Users/akd/Documents/GitHub/python/assistant/backend/docs/history/
```

## ❌ 禁止放置的位置

- 项目根目录 `/Users/akd/Documents/GitHub/python/assistant/`
- backend 根目录 `/Users/akd/Documents/GitHub/python/assistant/backend/`
- frontend/docs 目录 `/Users/akd/Documents/GitHub/python/assistant/frontend/docs/`
- 其他任何临时位置

## ✅ 唯一例外

**只有在用户明确指定输出路径时，才输出到指定位置。**

例如：
- 用户说："把文档放到 `/path/to/specific/location`"
- 用户说："创建 `docs/api/xxx.md`"

## 📋 文档命名规范

### 命名格式

```
{功能模块}_{文档类型}.md
```

### 命名规则

✅ **必须遵守：**
- 使用小写字母
- 使用下划线 `_` 分隔单词
- 使用 `.md` 扩展名
- 文件名要清晰描述内容

❌ **禁止使用：**
- 大写字母（除非是缩写词如 `readme-eval.md`）
- 驼峰命名（CamelCase）
- 短横线 `-`（除非特殊情况）
- 空格

### 文档类型后缀

- `_design.md` - 设计方案
- `_implementation.md` - 实现报告
- `_complete.md` - 完成报告
- `_report.md` - 综合报告
- `_summary.md` - 总结
- `_todo.md` - 待办事项
- `_guide.md` - 使用指南
- `_research.md` - 研究报告
- `_analysis.md` - 分析报告

### 命名示例

✅ **正确示例：**
```
memory_system_completion_report.md
task_api_design.md
knowledge_eval_optimization_report.md
websearch_bug_analysis.md
prompt_refactor_complete.md
```

❌ **错误示例：**
```
MEMORY_SYSTEM_REPORT.md          # 大写
MemorySystemReport.md            # 驼峰
memory-system-report.md          # 短横线
Memory System Report.md          # 空格
report.md                        # 不清晰
```

## 📂 目录结构

```
backend/docs/
└── history/                    # 所有历史操作记录
    ├── readme.md              # 索引文件（必须维护）
    └── *.md                   # 各类报告文档
```

## 🔄 文档创建流程

1. **确定文档类型**：是完成报告、设计方案还是分析报告？
2. **命名文档**：按照命名规范生成文件名
3. **直接创建**：在 `backend/docs/history/` 目录创建文档
4. **更新索引**：在 `readme.md` 中添加新文档的链接和说明

## 📋 索引文件维护

每次创建新文档后，必须更新 `backend/docs/history/readme.md`：

1. **添加文档链接**：在相应的功能模块分类下添加
2. **更新统计数据**：更新总文档数
3. **保持分类清晰**：按功能模块组织

### 索引文件格式

```markdown
### X. 功能模块名称

- [document_name.md](./document_name.md) - 文档简要说明
```

## 🏷️ 文档分类

### 当前分类体系

1. **核心系统** - 任务系统、工作流引擎、执行记录
2. **知识库与检索** - 知识库评估、元数据过滤、查询增强
3. **记忆系统** - 记忆管理相关功能
4. **Prompt 管理** - Prompt 重构和迁移
5. **前端与 UI** - 前端设计和优化
6. **API 与接口** - API 文档和接口设计
7. **集成与部署** - 部署方案和集成
8. **Bug 修复与维护** - Bug 分析和修复总结
9. **研究与设计** - 研究报告和设计方案
10. **使用指南** - 使用文档和指南

### 分类原则

- 按功能领域分类，不按时间
- 相关文档归入同一类别
- 每个类别不超过15个文档（超过则考虑拆分）

## ✍️ 文档内容结构

### 标准模板

```markdown
# 文档标题

## 📅 完成时间
YYYY-MM-DD

## 🎯 目标/背景
简要说明为什么要做这个工作

## ✅ 已完成工作
详细列出完成的内容

## ⚠️ 已知问题（如果有）
列出待改进的问题

## 📊 统计数据（如果适用）
代码行数、模块数量等

## 🚀 后续工作（如果适用）
下一步计划

## 📚 相关文档（如果适用）
相关文档的链接
```

## 🚫 注意事项

### 不要创建的文档

以下情况不要创建文档：
- 简单的代码修改（几行代码）
- 临时测试和调试
- 用户没有要求的中间过程记录

### 应该创建文档的情况

以下情况应该创建文档：
- 完成了一个完整的功能模块
- 进行了重要的系统重构
- 完成了复杂的 Bug 修复
- 进行了架构设计或研究
- 完成了前后端的集成工作

## 📝 实例说明

### 场景 1：完成记忆系统优化

```bash
# ✅ 正确做法
创建文件: backend/docs/history/memory_system_completion_report.md
更新索引: backend/docs/history/readme.md

# ❌ 错误做法
创建文件: /Users/akd/Documents/GitHub/python/assistant/MEMORY_REPORT.md
```

### 场景 2：用户明确指定位置

```bash
用户："把分析报告放到 docs/analysis/bug_report.md"

# ✅ 正确做法
创建文件: docs/analysis/bug_report.md
（遵循用户指定的路径）

# ❌ 错误做法
创建文件: backend/docs/history/bug_report.md
（忽略用户指定的路径）
```

### 场景 3：前端优化方案

```bash
# ✅ 正确做法
创建文件: backend/docs/history/memory_page_optimization.md
更新索引: backend/docs/history/readme.md

# ❌ 错误做法
创建文件: frontend/docs/MEMORY_PAGE_OPTIMIZATION.md
```

## 🔍 检查清单

创建文档前的检查：

- [ ] 确认文档类型和内容值得记录
- [ ] 文件名使用小写字母和下划线
- [ ] 文件名清晰描述内容
- [ ] 直接在 `backend/docs/history/` 创建
- [ ] 创建后更新 `readme.md` 索引
- [ ] 索引中的分类正确
- [ ] 统计数据已更新

## 📚 相关规范

- 参考：`backend/docs/history/readme.md` - 完整的文档索引
- 遵循：项目的其他代码规范（go-style-core.md 等）

---

**最后更新**: 2024-12-27  
**维护者**: Claude AI Assistant

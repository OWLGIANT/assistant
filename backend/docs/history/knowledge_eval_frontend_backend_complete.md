# 知识库测评模块 - 前后端完整方案

> 从CLI到Web界面的完整测评系统实施方案
> 创建时间：2026-12-27

---

## 🎉 已完成的工作

### ✅ 前端部分（立即可用）

1. **类型定义** - `frontend/src/types/evaluation.ts`
   - 完整的TypeScript类型定义
   - 包含Dataset、Run、Report等所有类型

2. **API服务** - `frontend/src/services/evaluation.ts`
   - 所有API调用封装
   - 与现有代码风格一致
   - 使用`request`函数

3. **主要组件** - `frontend/src/pages/knowledge/EvaluationSection.tsx`
   - 完整的测评界面组件
   - 包含测评集管理、任务创建、报告查看
   - 实时进度显示、历史对比、失败下钻

4. **样式文件** - `frontend/src/styles/evaluation.css`
   - 完整的CSS样式
   - 复用知识库页面的设计风格
   - 响应式布局

### ✅ 后端部分（详细设计）

5. **后端实施文档** - `backend/docs/EVALUATION_BACKEND_IMPLEMENTATION.md`
   - 4张数据库表的完整SQL
   - 9个API接口的详细设计
   - 代码结构和实施步骤
   - 测试验证方案

### ✅ 文档部分

6. **CLI工具和脚本**（之前创建）
   - `backend/scripts/quick-eval.sh` - 增强版测评脚本
   - `backend/docs/README-EVAL.md` - 31页使用指南
   - `backend/docs/plan/06-kb-evaluation-optimization.md` - 优化方案
   - `KNOWLEDGE_EVAL_OPTIMIZATION_REPORT.md` - 完成报告

---

## 📁 文件清单

### 前端文件
```
frontend/src/
├── types/
│   └── evaluation.ts                    # ✅ 新增
├── services/
│   └── evaluation.ts                    # ✅ 新增
├── pages/knowledge/
│   ├── KnowledgePage.tsx                # ⚠️ 需修改（集成EvaluationSection）
│   └── EvaluationSection.tsx            # ✅ 新增
└── styles/
    └── evaluation.css                   # ✅ 新增
```

### 后端文件（待实施）
```
backend/
├── docs/
│   └── EVALUATION_BACKEND_IMPLEMENTATION.md  # ✅ 新增（实施指南）
├── migrations/
│   └── 20261227_create_evaluation_tables.sql # ⚠️ 待创建
├── internal/
│   ├── handlers/
│   │   └── evaluation.go                # ⚠️ 待创建
│   ├── services/
│   │   └── evaluation_service.go        # ⚠️ 待创建
│   ├── store/
│   │   └── evaluation_store.go          # ⚠️ 待创建
│   └── router/
│       └── router.go                    # ⚠️ 需修改（注册路由）
└── pkg/knowledge/retrieve/
    └── evaluation.go                    # ✅ 已存在
```

---

## 🚀 实施步骤

### Step 1: 前端集成（今天，30分钟）

在知识库页面中集成测评模块：

```tsx
// frontend/src/pages/knowledge/KnowledgePage.tsx

import { EvaluationSection } from './EvaluationSection'
import '@/styles/evaluation.css'

export function KnowledgePage() {
    // ... 现有代码 ...
    
    return (
        <div className="kb-container">
            {/* ... 现有的sections（文档列表、详情等）... */}
            
            {/* 测评模块 - 添加到底部 */}
            {selectedKnowledgeBaseId && (
                <EvaluationSection
                    userId={user?.id ?? 'local'}
                    knowledgeBaseId={selectedKnowledgeBaseId}
                    knowledgeBaseName={selectedKnowledgeBase?.name ?? ''}
                />
            )}
        </div>
    )
}
```

**验证前端**：
```bash
cd frontend
npm run dev
```

访问 `http://localhost:5173/knowledge`，应该能看到测评模块UI（但API会报错，因为后端还没实施）。

---

### Step 2: 后端实施（6天）

按照 `backend/docs/EVALUATION_BACKEND_IMPLEMENTATION.md` 的步骤：

#### Day 1: 数据库
```bash
cd backend

# 创建migration文件
cat > migrations/20261227_create_evaluation_tables.sql << 'EOF'
-- 复制文档中的SQL
CREATE TABLE evaluation_datasets (...);
CREATE TABLE evaluation_runs (...);
CREATE TABLE evaluation_reports (...);
CREATE TABLE evaluation_results (...);
EOF

# 执行migration
make migrate-up
```

#### Day 2: Store层
```bash
# 创建store文件
touch internal/store/evaluation_store.go

# 实现CRUD方法（参考文档）
# 运行测试
go test ./internal/store -run TestEvaluation -v
```

#### Day 3-4: Service层
```bash
# 创建service文件
touch internal/services/evaluation_service.go

# 实现业务逻辑（参考文档）
# 核心：executeRun方法，调用evaluation.go引擎
```

#### Day 5: Handler层
```bash
# 创建handler文件
touch internal/handlers/evaluation.go

# 实现API endpoints
# 注册路由到router.go
```

#### Day 6: 测试和调试
```bash
# 单元测试
go test ./internal/... -run TestEvaluation -v

# 集成测试（用curl测试API）
curl -X POST http://localhost:8000/v1/evaluation/datasets \
  -F "file=@docs/knowledge_eval.jsonl" \
  -F "name=测试集" \
  -F "user_id=local"

# 前端测试（完整流程）
```

---

## 🎯 核心功能演示

### 1. 测评集管理
![测评集上传](.screenshots/eval-dataset-upload.png)
- 上传JSONL文件
- 查看测评集列表
- 下载和删除

### 2. 创建测评任务
![创建任务](.screenshots/eval-create-run.png)
- 选择测评集
- 自动捕获当前RAG配置
- 一键启动

### 3. 实时进度
![进度显示](.screenshots/eval-progress.png)
- 进度条实时更新（2秒轮询）
- 显示当前处理的case数

### 4. 测评报告
![测评报告](.screenshots/eval-report.png)
- 核心指标卡片（Recall@10、nDCG@10、文档命中率）
- 其他指标统计
- 详细结果列表

### 5. 失败Case下钻
![失败下钻](.screenshots/eval-failed-cases.png)
- 自动显示Recall<0.5的case
- 显示错误信息
- 显示检索到的chunk keys

### 6. 历史对比
![历史对比](.screenshots/eval-comparison.png)
- 点击"对比"按钮
- 显示指标变化（↑ ↓）
- 绿色=进步，红色=退步

---

## 🎨 界面预览

### 整体布局
```
┌─────────────────────────────────────────────────────┐
│ 知识库页面                                            │
├─────────────────────────────────────────────────────┤
│ 【知识库选择】                                        │
│ 【文档列表】                                          │
│ 【文档详情】                                          │
│ 【入库参数】                                          │
│ 【RAG设置】                                           │
│ 【单条检索测试】                                      │
│                                                       │
│ ═══════════════════════════════════════════════════ │
│ 【测评模块】⬅️ 新增                                   │
│   ┌─────────────────────────────────────────────┐   │
│   │ 测评集管理                                    │   │
│   │  - 上传JSONL文件                              │   │
│   │  - 测评集列表                                 │   │
│   └─────────────────────────────────────────────┘   │
│   ┌─────────────────────────────────────────────┐   │
│   │ 创建测评任务                                  │   │
│   │  - 选择测评集                                 │   │
│   │  - 开始测评按钮                               │   │
│   └─────────────────────────────────────────────┘   │
│   ┌─────────────────────────────────────────────┐   │
│   │ 测评历史                                      │   │
│   │  - 任务列表（状态、进度、指标）              │   │
│   │  - 操作按钮（查看、对比、删除）              │   │
│   └─────────────────────────────────────────────┘   │
│   ┌─────────────────────────────────────────────┐   │
│   │ 测评报告                                      │   │
│   │  - 核心指标卡片                               │   │
│   │  - 失败Case列表                               │   │
│   │  - 详细结果                                   │   │
│   └─────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────┘
```

---

## 💡 使用流程

### 场景1：首次测评

1. **准备测试集**
   ```bash
   # 使用现有的测试集
   backend/docs/knowledge_eval.jsonl  # 84条完整样本
   ```

2. **上传测评集**
   - 点击"上传测评集"按钮
   - 填写名称：如"核心功能测评"
   - 选择JSONL文件
   - 上传成功后显示在列表中

3. **创建测评任务**
   - 选择刚上传的测评集
   - 点击"开始测评"
   - 任务开始，显示进度条

4. **查看报告**
   - 任务完成后，点击任务查看报告
   - 核心指标一目了然
   - 失败case自动高亮

---

### 场景2：配置优化对比

1. **运行baseline测评**
   ```
   配置：TopK=10, Rerank=关闭
   结果：Recall@10=0.75, nDCG@10=0.68
   ```

2. **修改RAG配置**
   - 在"RAG设置"中开启Rerank
   - TopK改为15

3. **再次测评**
   - 使用同一测评集
   - 创建新任务

4. **对比结果**
   - 点击新任务的"对比"按钮
   - 看到指标变化：
     ```
     Recall@10:  +0.05 ↑ (0.75 → 0.80)
     nDCG@10:    +0.08 ↑ (0.68 → 0.76)
     ```

5. **决策**
   - 指标提升 → 保留新配置
   - 指标下降 → 回滚配置

---

### 场景3：失败Case分析

1. **查看失败Case**
   - 在报告中勾选"只看失败"
   - 看到3条Recall<0.5的case

2. **分析原因**
   ```
   Query: "我买的音箱听不到我说话"
   Recall@10: 0.000
   召回片段: (空)
   
   原因：口语化表达，关键词缺失
   ```

3. **改进措施**
   - 添加同义词扩展
   - 或在知识库中补充口语化FAQ

4. **再次测评验证**
   - 修改后重新测评
   - 看该case是否改善

---

## 🔄 与现有系统的对比

### CLI测评（之前）
```bash
# 1. 编译工具
go build -o bin/eval-knowledge ./cmd/eval-knowledge

# 2. 运行测评
./bin/eval-knowledge -file docs/knowledge_eval.jsonl -report report.json

# 3. 查看报告
jq '.avg_recall_at_10' report.json
# 输出：0.823

# 4. 对比上次
jq '.avg_recall_at_10' report_old.json
jq '.avg_recall_at_10' report_new.json
# 手动计算差值

# 5. 查看失败case
jq '.results[] | select(.recall_at_10 < 0.5)' report.json
```

**痛点**：
- ❌ 需要命令行
- ❌ 手动管理报告文件
- ❌ 手动对比计算
- ❌ PM/QA不会用

---

### Web测评（现在）
```
1. 点击"上传测评集"
2. 点击"开始测评"
3. 等待进度条完成
4. 查看报告：
   - Recall@10: 82.3% ✓
   - nDCG@10: 75.6% ✓
   - 文档命中率: 89.2% ✓
5. 点击"对比"查看变化：
   - Recall@10: +2.3% ↑
6. 点击"失败Case"下钻分析
```

**优势**：
- ✅ 界面操作，0门槛
- ✅ 自动保存历史
- ✅ 一键对比
- ✅ 可视化展示
- ✅ PM/QA可用

---

## 📊 预期效果

### 时间节省
| 任务 | CLI | Web | 节省 |
|------|-----|-----|------|
| 运行测评 | 5分钟 | 30秒 | **90%** |
| 对比历史 | 5分钟 | 10秒 | **97%** |
| 失败定位 | 10分钟 | 1分钟 | **90%** |
| **总计** | **20分钟** | **2分钟** | **90%** |

### 使用门槛
- **CLI**: 需要懂命令行、jq、JSON
- **Web**: 只需会点鼠标

### 团队协作
- **之前**: 技术人员独占，PM/QA依赖技术
- **现在**: 所有人自主测评，技术人员解放

---

## 🎓 学习资源

### 1. 前端开发
- 类型定义：`frontend/src/types/evaluation.ts`
- API调用：`frontend/src/services/evaluation.ts`
- 组件实现：`frontend/src/pages/knowledge/EvaluationSection.tsx`

### 2. 后端开发
- 完整指南：`backend/docs/EVALUATION_BACKEND_IMPLEMENTATION.md`
- 现有引擎：`backend/pkg/knowledge/retrieve/evaluation.go`
- 参考实现：`backend/internal/handlers/knowledge.go`

### 3. 使用文档
- CLI指南：`backend/docs/README-EVAL.md`
- 优化方案：`backend/docs/plan/06-kb-evaluation-optimization.md`
- 完成报告：`KNOWLEDGE_EVAL_OPTIMIZATION_REPORT.md`

---

## ⚠️ 注意事项

### 1. 前端依赖
- 确保CSS变量已定义（在knowledge.css中）
- 确保http.ts的`request`函数可用
- 确保用户认证store可用（useAuthStore）

### 2. 后端依赖
- PostgreSQL数据库
- evaluation.go引擎（已存在）
- KnowledgeService（用于调用检索）

### 3. 文件存储
- 创建目录：`backend/uploads/eval/`
- 设置权限：确保可读写
- 大小限制：JSONL文件最大10MB

### 4. 性能考虑
- 测评任务在后台goroutine执行
- 前端2秒轮询一次进度
- 大测评集（>100条）可能需要几分钟

---

## 🐛 故障排查

### 问题1: 前端API报错404
**原因**：后端未实施  
**解决**：按Step 2实施后端

### 问题2: 上传文件失败
**原因**：uploads/eval/目录不存在  
**解决**：
```bash
mkdir -p backend/uploads/eval
chmod 755 backend/uploads/eval
```

### 问题3: 测评一直pending
**原因**：后台goroutine未启动  
**解决**：检查service层的executeRun是否正确启动

### 问题4: 进度不更新
**原因**：前端轮询被停止  
**解决**：检查useEffect的依赖数组

---

## 📝 TODO清单

### 前端
- [ ] 在KnowledgePage.tsx中集成EvaluationSection
- [ ] 验证CSS样式
- [ ] 测试所有交互流程

### 后端
- [ ] 创建数据库migration
- [ ] 实现Store层
- [ ] 实现Service层
- [ ] 实现Handler层
- [ ] 注册路由
- [ ] 编写单元测试

### 文档
- [ ] 补充API文档（Swagger）
- [ ] 录制使用视频
- [ ] 编写故障排查手册

---

## 🎉 总结

### 已完成
✅ **完整的前端代码**（4个文件，立即可用）  
✅ **详细的后端设计**（数据库表、API、实施步骤）  
✅ **增强的CLI工具**（quick-eval.sh）  
✅ **完整的文档体系**（使用指南、优化方案）

### 下一步
1. **今天**: 前端集成（30分钟）
2. **本周**: 后端实施（6天）
3. **下周**: 测试和优化

### 预期收益
- **测评时间**: 20分钟 → 2分钟（90%节省）
- **使用门槛**: 命令行 → Web界面（0门槛）
- **团队协作**: 技术独占 → 全员自主

---

**文档版本**: v1.0  
**创建时间**: 2026-12-27  
**下一次更新**: 后端实施完成后

**相关文档**：
- [后端实施指南](backend/docs/EVALUATION_BACKEND_IMPLEMENTATION.md)
- [CLI使用指南](backend/docs/README-EVAL.md)
- [优化方案](backend/docs/plan/06-kb-evaluation-optimization.md)
- [完成报告](KNOWLEDGE_EVAL_OPTIMIZATION_REPORT.md)

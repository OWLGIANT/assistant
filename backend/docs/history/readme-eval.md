# 知识库检索测评系统使用指南

> 快速测评知识库检索效果，支持阈值检查、历史对比、失败定位

---

## 📋 目录

- [快速开始](#快速开始)
- [使用方法](#使用方法)
- [测试集格式](#测试集格式)
- [指标说明](#指标说明)
- [阈值配置](#阈值配置)
- [高级用法](#高级用法)
- [故障排查](#故障排查)

---

## 🚀 快速开始

### 1. 准备测试集

我们已经提供了一个包含84条样本的测试集：`docs/knowledge_eval.jsonl`

```bash
# 查看测试集内容
head -3 docs/knowledge_eval.jsonl

# 查看样本数量
wc -l docs/knowledge_eval.jsonl
```

### 2. 运行测评

```bash
# 方式1：使用Makefile（推荐）
make eval

# 方式2：直接运行脚本
./scripts/quick-eval.sh

# 方式3：指定测试集文件
./scripts/quick-eval.sh docs/knowledge_eval.jsonl
```

### 3. 查看结果

测评完成后，你会看到：

```
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
  核心指标
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
总样本数:                84
成功执行:                84

Recall@10:               0.823 ✓ (阈值: 0.75)
nDCG@10:                 0.756 ✓ (阈值: 0.70)
文档命中率:               0.892 ✓ (阈值: 0.80)

Recall@5/10/30:          0.701 / 0.823 / 0.934
Precision@5:             0.645
MRR@10:                  0.712

━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
✓ 测评通过 - 所有指标达到阈值要求
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
```

---

## 📖 使用方法

### 基本命令

```bash
# 使用默认测试集
./scripts/quick-eval.sh

# 指定测试集文件
./scripts/quick-eval.sh docs/my_test.jsonl

# 显示帮助信息
./scripts/quick-eval.sh --help
```

### 对比模式

对比本次测评与上次测评的指标变化：

```bash
# 运行第一次测评
./scripts/quick-eval.sh

# 修改配置后，运行对比模式
./scripts/quick-eval.sh --compare

# 输出示例：
# Recall@10:               +0.023 ↑
# nDCG@10:                 -0.012 ↓
# 文档命中率:               +0.045 ↑
```

### 自定义阈值

通过环境变量设置阈值：

```bash
# 设置更高的阈值
THRESHOLD_RECALL=0.80 THRESHOLD_NDCG=0.75 ./scripts/quick-eval.sh

# 或使用export
export THRESHOLD_RECALL=0.80
export THRESHOLD_NDCG=0.75
./scripts/quick-eval.sh
```

### Makefile快捷命令

```bash
# 运行默认测评
make eval

# 对比模式
make eval-compare

# 使用示例测试集
make eval-sample
```

---

## 📝 测试集格式

测试集使用JSONL格式（每行一个JSON对象）。

### 支持的标注格式

#### 1. Chunk级标注（最精确）

```json
{
  "query": "X100 Pro 电池能用几天",
  "relevant_chunk_keys": ["12:3", "12:4"],
  "notes": "测试电池续航相关查询"
}
```

- `relevant_chunk_keys`: 格式为 `"documentID:chunkIndex"`

#### 2. Document级标注（推荐）

```json
{
  "query": "会员一年多少钱",
  "expected": ["subscription-vip-plan"],
  "challenge": "高度歧义：有多种会员类型"
}
```

- `expected`: 文档slug列表（不带扩展名）
- 兼容旧格式，会自动转换为 `relevant_document_keys`

#### 3. 新Document标注格式

```json
{
  "query": "如何联系客服",
  "relevant_document_keys": ["support-contact", "faq"],
  "notes": "跨文档问题"
}
```

#### 4. 库外问题（no-answer）

```json
{
  "query": "今天天气怎么样",
  "expected_no_answer": true,
  "notes": "完全无关问题，应该拒识"
}
```

或使用空数组：

```json
{
  "query": "今天天气怎么样",
  "expected": [],
  "notes": "完全无关问题"
}
```

#### 5. 意图识别测试

```json
{
  "query": "如何申请退款",
  "relevant_chunk_keys": ["12:3"],
  "expected_intent": "refund",
  "notes": "测试意图识别准确性"
}
```

### 完整示例

```json
{
  "query": "X100 和 X300 的区别",
  "expected": ["x100-pro-manual", "x300-ultra-manual"],
  "challenge": "跨文档对比：需要同时检索两个产品文档",
  "notes": "困难样本，测试多文档召回能力"
}
```

### 字段说明

| 字段 | 必需 | 说明 |
|------|------|------|
| `query` | ✓ | 用户查询问题 |
| `relevant_chunk_keys` | - | Chunk级标注（格式："docID:chunkIdx"） |
| `relevant_document_keys` | - | Document级标注（文档slug） |
| `expected` | - | 旧格式文档标注（兼容） |
| `expected_no_answer` | - | 是否为库外问题（true表示应该拒识） |
| `expected_intent` | - | 预期意图标签（用于意图识别测试） |
| `notes` | - | 样本说明 |
| `challenge` | - | 挑战点说明（兼容旧格式） |

---

## 📊 指标说明

### 核心指标

#### Recall@K（召回率）

**定义**：在返回的前K个结果中，命中了多少个相关结果。

```
Recall@10 = 命中的相关chunk数 / 标注的相关chunk总数
```

**阈值建议**：
- Recall@10 >= 0.75（至少召回75%的相关内容）
- Recall@30 >= 0.90（扩大范围后召回90%）

**优化方向**：
- 低于0.70：检索策略有问题（embedding质量、索引配置）
- 0.70-0.80：可接受，但有优化空间
- 高于0.80：表现良好

#### nDCG@K（归一化折扣累计增益）

**定义**：考虑排序质量的指标，越相关的结果排在前面得分越高。

```
nDCG = DCG / IDCG
```

**阈值建议**：
- nDCG@10 >= 0.70

**优化方向**：
- 低于0.60：排序策略需要优化（rerank模型、特征权重）
- 0.60-0.75：一般
- 高于0.75：排序效果好

#### Precision@K（精确率）

**定义**：返回的前K个结果中，有多少是相关的。

```
Precision@5 = 前5个结果中相关的数量 / 5
```

**意义**：
- 衡量结果的"干净度"
- 高精确率 = 低噪音

#### MRR@K（平均倒数排名）

**定义**：第一个相关结果的排名的倒数。

```
MRR = 1 / 第一个相关结果的排名
```

**示例**：
- 第1个结果就相关 → MRR = 1.0
- 第3个结果才相关 → MRR = 0.333
- 前K个都不相关 → MRR = 0

#### 文档命中率

**定义**：有多少个查询至少命中了一个相关文档。

```
文档命中率 = 至少命中1个相关文档的查询数 / 总查询数
```

**阈值建议**：
- 文档命中率 >= 0.80

**优化方向**：
- 低于0.70：embedding质量或索引策略有问题
- 0.70-0.85：一般
- 高于0.85：表现优秀

---

## ⚙️ 阈值配置

### 默认阈值

```bash
THRESHOLD_RECALL=0.75     # Recall@10阈值
THRESHOLD_NDCG=0.70       # nDCG@10阈值
THRESHOLD_DOC_HIT=0.80    # 文档命中率阈值
```

### 自定义阈值

#### 方式1：环境变量（临时）

```bash
THRESHOLD_RECALL=0.80 ./scripts/quick-eval.sh
```

#### 方式2：导出环境变量（会话持久）

```bash
export THRESHOLD_RECALL=0.80
export THRESHOLD_NDCG=0.75
export THRESHOLD_DOC_HIT=0.85

./scripts/quick-eval.sh
```

#### 方式3：配置文件（永久）

创建 `.env.eval` 文件：

```bash
# .env.eval
THRESHOLD_RECALL=0.80
THRESHOLD_NDCG=0.75
THRESHOLD_DOC_HIT=0.85
```

然后加载：

```bash
source .env.eval
./scripts/quick-eval.sh
```

### 阈值设置建议

| 场景 | Recall@10 | nDCG@10 | 文档命中率 |
|------|-----------|---------|-----------|
| **开发阶段** | 0.70 | 0.65 | 0.75 |
| **测试阶段** | 0.75 | 0.70 | 0.80 |
| **生产环境** | 0.80 | 0.75 | 0.85 |
| **高标准** | 0.85 | 0.80 | 0.90 |

---

## 🔧 高级用法

### 1. 查看失败Case

测评完成后，自动显示Recall@10 < 0.5的失败case：

```bash
./scripts/quick-eval.sh
```

输出示例：
```
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
  失败Case (3条)
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
Query: 我买的音箱听不到我说话
  Recall@10: 0.000
  nDCG@10: 0.000
  Error: N/A

Query: 会员一年多少钱
  Recall@10: 0.333
  nDCG@10: 0.421
  Error: N/A
```

### 2. 手动查看特定失败Case

使用jq过滤：

```bash
# 查看Recall@10 < 0.5的所有case
jq '.results[] | select(.recall_at_10 < 0.5)' eval_results/latest.json

# 查看Recall@10为0的case（完全没召回）
jq '.results[] | select(.recall_at_10 == 0)' eval_results/latest.json

# 查看有错误的case
jq '.results[] | select(.error != "")' eval_results/latest.json

# 查看特定查询
jq '.results[] | select(.query | contains("会员"))' eval_results/latest.json
```

### 3. 对比多次测评

```bash
# 第一次测评（baseline）
./scripts/quick-eval.sh > baseline.txt

# 修改配置...

# 第二次测评（对比模式）
./scripts/quick-eval.sh --compare
```

### 4. 只测试前N条

编辑CLI工具参数：

```bash
# 编译时添加limit参数
./bin/eval-knowledge -file docs/knowledge_eval.jsonl -limit 10 -report test.json
```

### 5. 指定用户和知识库

```bash
# 编译后手动运行，指定用户ID和知识库ID
./bin/eval-knowledge \
  -file docs/knowledge_eval.jsonl \
  -user "user123" \
  -kb-ids "1,2,3" \
  -report eval_results/custom.json
```

### 6. CI/CD集成

在CI管道中使用：

```yaml
# .github/workflows/eval.yml
name: Knowledge Evaluation

on:
  pull_request:
    paths:
      - 'pkg/knowledge/**'
      - 'internal/services/knowledge_*.go'

jobs:
  eval:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v3
      
      - name: Setup Go
        uses: actions/setup-go@v4
        with:
          go-version: '1.21'
      
      - name: Install jq
        run: sudo apt-get install -y jq
      
      - name: Run Evaluation
        run: |
          cd backend
          ./scripts/quick-eval.sh docs/knowledge_eval.jsonl
        env:
          THRESHOLD_RECALL: 0.75
          THRESHOLD_NDCG: 0.70
      
      - name: Upload Report
        if: always()
        uses: actions/upload-artifact@v3
        with:
          name: eval-report
          path: backend/eval_results/latest.json
```

---

## 🐛 故障排查

### 问题1：编译失败

**现象**：
```
✗ 编译失败
```

**解决**：
```bash
# 检查Go版本（需要1.21+）
go version

# 手动编译查看详细错误
cd backend
go build -o bin/eval-knowledge ./cmd/eval-knowledge
```

### 问题2：测试集文件不存在

**现象**：
```
✗ 测试集文件不存在: docs/knowledge_eval.jsonl
```

**解决**：
```bash
# 检查文件是否存在
ls -la docs/*.jsonl

# 使用示例测试集
./scripts/quick-eval.sh docs/knowledge_eval_sample.jsonl
```

### 问题3：未安装jq

**现象**：
```
⚠️  未安装jq，无法解析JSON报告
```

**解决**：
```bash
# macOS
brew install jq

# Ubuntu/Debian
sudo apt-get install jq

# CentOS/RHEL
sudo yum install jq
```

### 问题4：数据库连接失败

**现象**：
```
连接数据库失败: dial tcp: connection refused
```

**解决**：
```bash
# 检查数据库是否启动
docker ps | grep postgres

# 启动数据库
docker-compose up -d postgres

# 检查配置
cat .env | grep DATABASE
```

### 问题5：测评耗时过长

**原因**：
- 测试集样本过多
- 数据库查询慢
- embedding计算慢

**解决**：
```bash
# 1. 先用小样本测试
./bin/eval-knowledge -file docs/knowledge_eval.jsonl -limit 10 -report test.json

# 2. 检查数据库索引
# 3. 检查embedding服务是否正常
```

### 问题6：所有指标都是0

**原因**：
- 知识库为空
- 标注格式不匹配
- 检索逻辑有bug

**排查**：
```bash
# 1. 检查数据库是否有数据
psql -U postgres -d assistant -c "SELECT COUNT(*) FROM knowledge_documents;"

# 2. 查看详细错误
jq '.results[] | select(.error != "")' eval_results/latest.json

# 3. 手动测试一条查询
./bin/eval-knowledge -file test_one.jsonl -report debug.json
```

---

## 📚 相关文档

- [知识库测评设计文档](./plan/06-kb-retrieval-evaluation.md)
- [知识库优化方案](./plan/06-kb-evaluation-optimization.md)
- [evaluation.go API文档](../pkg/knowledge/retrieve/evaluation.go)

---

## 🎯 下一步

### Phase 1：增强CLI工具
- [ ] 添加 `--only-failed` 参数（只看失败case）
- [ ] 添加 `--compare` 参数（对比两个报告文件）
- [ ] 添加彩色输出和进度条
- [ ] 支持并发测评

### Phase 2：Web界面
- [ ] 测评集管理（上传JSONL）
- [ ] 任务创建和监控
- [ ] 指标可视化（图表）
- [ ] 失败case下钻
- [ ] 历史对比视图

### Phase 3：自动化
- [ ] GitHub Actions集成
- [ ] 定期回归测试
- [ ] 阈值告警通知
- [ ] 性能趋势分析

---

**最后更新**: 2026-12-27
**维护者**: OWLGIANT

# 知识库检索"对比类问题"根因分析与根治方案

> 案例问题：**「X100 和 X300 的区别」**
> 分析日期：2026-12-20　分析方式：线上 PostgreSQL 只读查询 + 真实检索链路复现 + 84 条评测集基线
> 约束：本次分析全程只读，未修改任何线上代码、配置或数据。诊断脚本与原始输出在本机 `/tmp/diag_retrieval.py`、`/tmp/diag_out.txt`、`/tmp/eval_baseline.py`、`/tmp/eval_baseline.json`。

---

## 0. 结论速览（TL;DR）

1. **索引没有坏**：目标知识库 9 篇文档全部 `ready`，152 个片段全部有 bge-m3 向量。问题不在"索引完成度"，而在**检索的过滤、分词、融合、排序与评测闭环**。
2. **测试入口存在误导**：截图所选的 kb=1「测评·售后客服」只有 3 篇售后文档，**根本不含 X100/X300 资料**；X100/X300 手册在 kb=6「产品技术支持」。在 kb=1/kb=3 实测该问题为 `no_match，0 召回`。
3. **直接诱因有三个（均有数据实锤）**：
   - 账号配置 `min_similarity=0.60`，而正确的两个规格片段与问题的余弦只有 **0.513 / 0.510**，向量通道在 SQL 层被**全部过滤为 0 条**；
   - 分词器把连字符型号粘成单个 token：`X100-PRO → x100_pro`，查询词 `x100` 覆盖率 **0.00**，X100 手册 9 个片段全部进不了关键词通道；
   - RRF + rerank 后的 top5 被 X300 与"恰好同时提到两个型号"的会员音质页占据，**X100 手册 0 条**，答案必然偏科。
4. **但调阈值、修分词、规则拆查询都治标不治本**。这类「跨实体对比 / 多文档聚合」问题，违反了当前 RAG 管线的隐含前提——**"答案在某一个 chunk 里，检索就是找到那个 chunk"**。对比答案在语料中不存在为单一文本块，任何单轮 top-k + pointwise 打分都不保证多实体覆盖。
5. **根本解法是分层的**：
   - **先让问题可被度量**：现有 84 条评测集第 3 条就是本问题，但评测器用"expected 任一命中即通过"，**X100 一侧缺失被指标完全掩盖**；必须增加"多文档全覆盖率"指标并跑基线。
   - **对比/聚合类查询升级为 Query Plan + 子查询并行检索 + 实体覆盖硬约束 + 证据组装**（Agentic Retrieval 的最小确定性形态）。
   - **参数/价格/权益等强结构内容走领域结构化索引**（实体-属性表 + 确定性查询），向量 RAG 退回非结构化内容的兜底——规格对比本质是数据对齐，不是语义相似度问题。
   - 配套：分词与阈值按评测数据修复、图谱通道去噪重建、多知识库路由/提示、评测驱动的参数网格回归。
6. **全量基线（84 条真实检索，2026-12-20 实跑）同时暴露了另一个独立缺陷——系统不会"拒答"**：官方 any-hit 口径 `recall@5=0.974` 看似优秀，但多 expected 题的**全文档覆盖率只有 0.60**（#3、#14 单侧缺失）；8 条"知识库外"问题按标注口径误报率 **0.75**，人工复核源文档后确定性误报 4 条（#77/#78/#79/#84），根因是 **rerank 后没有任何分数下限、检索层没有"证据充分性"闸门**，候选非空就一律返回 top5。

---

## 1. 环境与数据来源

| 项 | 实际值（已验证） |
|---|---|
| 数据库 | 线上 `113.44.70.194:5432/assistant`（本地 `backend/.env` 直连，本次仅 SELECT） |
| Embedding | 硅基流动 `BAAI/bge-m3`，1024 维，`is_configured=True` |
| 知识库 owner | `5930caed90ef469d9af966941e12d99e` |
| 检索配置来源 | 表 `knowledge_user_ingest_defaults` 该用户实存行（非代码默认值） |
| 目标语料 | `backend/docs/kb_corpus/product_support/`（9 个 md） |

知识库与文档实际分布：

| KB | 名称 | 文档 |
|---|---|---|
| kb=1 | 测评·售后客服（截图所选） | 退换货政策、退款到账时效、售后FAQ（**无 X100/X300**） |
| kb=2 | 测评·泡泡茶游戏 | 3 篇 |
| kb=3 | 测评·产品技术支持 | X100-Pro快速入门、连接与网络排查、保修与技术支持（**无 X300 手册**） |
| kb=6 | 产品技术支持 | x100-pro-manual、x100-pro-troubleshooting、x200-lite-manual、x300-ultra-manual、会员/售后/物流/配件等 9 篇 |

索引健康度（kb=6，实查）：9 篇全部 `status=ready`，chunk 数合计 152，**有向量的 chunk = 152**，`embedding_model` 全部为 `BAAI/bge-m3`，无 `error_message`。

---

## 2. 检索链路逐环节取证（Query = `X100 和 X300 的区别`）

### 2.1 查询分词：型号被切残

实现：`app/rag/keywords.py`

- 第 7 行 `_LATIN_TOKEN_RE = re.compile(r"[a-z0-9][a-z0-9_]*")`：下划线被视为拉丁 token 的**内部字符**；入库归一化时连字符 `-` 又被替换为 `_`，于是 `X100-PRO` 整体成为 `x100_pro`，不会再产出独立的 `x100` / `pro`。
- 中文按连续 CJK 段做 bigram。

实测查询 token：

```text
['x100', 'x300', '的区', '区别']
```

对 kb=6 中 X100/X300 全部片段计算 `query_coverage`（查询 token 被片段 token 集合命中的比例）：

| 文档 | chunk 数 | coverage | 命中 token |
|---|---:|---:|---|
| x100-pro-manual.md（连字符写法 X100-PRO） | 9 | **0.00** | `[]`（片段内为 `x100_pro`，与 `x100` 不相等） |
| x100-pro-troubleshooting.md（空格写法 X100 Pro） | 47 | 0.25 | `['x100']` |
| x300-ultra-manual.md（X300 Ultra） | 35 | 0.25 | `['x300']` |

全部目标片段覆盖分布：**13 个 coverage=0.00，84 个 coverage=0.25**。关键词通道退化为"含任意一个型号词即踩线 0.25 入选"，47 个故障排查片段形成噪声洪泛；而 `区别` 这个意图词在所有手册正文中不存在（全语料仅 `subscription-vip-plan.md` 的会员对比表出现"对比"二字），没有任何区分度。

> 注：覆盖率阈值 `keyword_min_coverage=0.25` 是用户已保存配置。`x100-pro-manual` 因分词 bug 连踩线资格都没有。

### 2.2 向量通道：正确答案存在，但被 0.60 阈值全灭

用户实存配置：`top_k=5, candidate_k=20, min_similarity=0.60, hybrid_enabled=true, keyword_candidate_k=20, keyword_min_coverage=0.25, graph_enabled=true, rerank_enabled=true, rerank_candidate_k=20, rrf_k=60`。

向量实现在 `app/store/knowledge.py:1171 search_knowledge_chunks`，第 1188 行 `max_distance = 1.0 - min_similarity`，第 1216 行 SQL 条件 `distance <= max_distance`（即 cosine similarity ≥ 0.60），第 1262 行还有一次 Python 侧过滤。

**关闭阈值（min_similarity=0）后的真实余弦裸排名：**

| 排名 | similarity | 片段 |
|---:|---:|---|
| 1 | **0.5132** | x100-pro-manual.md#1 `X100-PRO 智能手表用户手册 > 基本参数` |
| 2 | **0.5102** | x300-ultra-manual.md#1 `… > 产品规格 > 硬件参数` |
| 3 | 0.4929 | x300-ultra-manual.md#9 音量调节 |
| 4 | 0.4919 | x100-pro-troubleshooting.md#0 封面 |
| 5 | 0.4909 | x300-ultra-manual.md#11 信息查询 |

语义模型其实**把两份手册最核心的规格章节排在了第 1、2 位**；但因为 0.51 < 0.60，线上配置下 `vector_candidates=0`，向量通道整路失效。

**查询表述探针（同一向量模型，仅改写 query）：**

| Query | 规格片段最佳相似度 |
|---|---:|
| `X100 和 X300 的区别` | 0.513 |
| `X100-PRO 智能手表与 X300 Ultra 智能音箱的规格参数对比` | **0.688 / 0.653** |
| `X100 Pro 手表的屏幕、电池、续航、防水参数` | **0.773** |

说明分数对 query 措辞高度敏感，且"对比型短 query"的相似度分布系统性偏低——用单一全局阈值同时卡"单实体事实型"和"跨实体对比型"两类 query，必然顾此失彼。

### 2.3 图谱通道：当前是噪声通道，不提供产品知识

`knowledge_graph_edges` 共 6576 行；kb=6 占 2945 行，关系分布：`共现 1671、包含 62、属于 50、相关 44、适用于 41、导致 29、取决于 24 …`。

抽样实体为分词碎片：`x100_pro / x200_lite / 智能 / 能手 / 手表 / 表用 / 用户 / 户手`；含 X100/X300 字样的边仅 15 条且大多是 `共现`（如 `x100_pro -共现- x200_lite`、`x300 -共现- 智能`）。**不存在属性级三元组**（没有 `X100 -电池容量- 420mAh` 这类边）。

因此本次 `graph_candidates=24` 是"2-gram 共现 + 一度关系 coverage"召回的碎片 chunk，可解释性与相关性都弱，实际在给融合池掺噪声。

### 2.4 RRF 融合与 rerank：单侧偏科被最终放大

编排见 `app/rag/__init__.py:125 retrieve_knowledge`，融合在 `app/store/knowledge.py:1657 hybrid_search_knowledge_chunks`（第 1728 行 `reciprocal_rank_fusion`），rerank 在 `app/rag/__init__.py:220-251`。

**线上真实配置全链路产物：**

```text
vector=0  keyword=20  graph=24  fused=33  rerank 候选=20  最终返回=5
```

最终 5 条（按 rerank 分）：

| 名次 | rerank | 片段 | 为什么是它 |
|---:|---:|---|---|
| 1 | 0.611 | subscription-vip-plan.md#13「音质说明」 | **全库唯一同时出现 `X100 Pro / X200 Lite / X300 Ultra` 的片段**（Hi-Res 设备要求一行），但不回答区别 |
| 2 | 0.165 | x300-ultra-manual.md#15 音效模式 | X300 单侧 |
| 3 | 0.141 | x300-ultra-manual.md#1 硬件参数 | X300 规格 |
| 4 | 0.129 | x300-ultra-manual.md#3 语音助手 | X300 单侧 |
| 5 | 0.084 | x300-ultra-manual.md#2 连接方式 | X300 单侧 |

**X100 手册：0 条。** 生成模型拿到这样的上下文，只能输出 X300 为主、夹带会员页只言片语的回答。

**反事实实验**（`min_similarity=0, top_k=30`）：向量裸排第 1、2 的正确规格页进入了候选，但 rerank 后 X100 规格片段仅列第 6，`top_k=5` 仍被截断。**单纯降低阈值不能保证双实体覆盖**——pointwise reranker 对"query × 单个 chunk"打分，没有任何机制奖励"该 chunk 覆盖了对比的一侧"。

### 2.5 语料与数据模型层事实

- 全目录 grep `X100.*X300|区别|对比`：**不存在任何 X100 与 X300 的对比文章**；唯一同现是 `subscription-vip-plan.md:134` 的设备兼容性一行。
- 业务品类事实：**X100 Pro 是智能手表，X300 Ultra 是智能音箱**，二者并非同品类直接竞品。严格的"区别"回答应先说明品类定位差异，再对齐可比较项（蓝牙、音频能力、App 生态等）。
- 两份手册结构不一致：x100 的「基本参数」在**源 Markdown 中就是无标签表格的压平段落**（`1.43 英寸 AMOLED 屏幕，分辨率 466×466。电池容量 420mAh…`），型号名只出现在 H1 与"适用型号"行，参数 chunk#1 内部不含型号；x300 则是带粗体参数名的列表。切块后"实体归属"和"属性结构"都变弱。

### 2.6 84 条评测集全量基线（2026-12-20 只读实跑）

用真实 `retrieve_knowledge`（线上配置、owner 可见的 kb=1/2/3/4/6/7/8、top5）跑 `docs/knowledge_eval.jsonl`，在官方 any-hit 口径外增加"每个 expected 独立判定的全覆盖率"。原始结果：`/tmp/eval_baseline.json`、`/tmp/eval_baseline.log`。

**总体指标：**

| 指标 | 数值 | 说明 |
|---|---:|---|
| 样本总数 / 有 expected / 空 expected | 84 / 76 / 8 | |
| `any_hit_recall@5`（官方口径） | **0.974** | 76 条中仅 #20、#48 未命中预期文档 |
| `full_expected_coverage@5`（新增） | **0.947** | 所有 expected 全部被覆盖的比例 |
| 单文档题 recall | 0.972 | 71 条单 expected 样本 |
| 多文档题（expected≥2） | 5 条 | any-hit = 1.0，**full coverage = 0.60** |
| 空 expected 误报率（标注口径） | **0.75** | 8 条中 6 条返回了片段 |

**多文档/对比题明细（新增指标暴露的问题）：**

| 编号 | 问题 | expected 覆盖 | 实际召回文档（去重，top5） |
|---|---|---|---|
| **#3** | X100 和 X300 的区别 | **PARTIAL**：x100 ❌ / x300 ✅ | subscription-vip-plan、x300-ultra-manual |
| #9 | 游侠怎么玩 | FULL | starfall-pvp、starfall-newbie-guide、starfall-classes、starfall-crafting |
| #12 | 新手应该学什么生活职业 | FULL | starfall-newbie-guide、starfall-crafting |
| **#14** | 怎么快速赚金币 | **PARTIAL**：newbie ✅ / crafting ❌ | starfall-newbie-guide、新手指南(kb=3) |
| #16 | 什么坐骑最快 | FULL | starfall-newbie-guide、starfall-guild、starfall-pvp |

> 注：#28「拿铁和卡布奇诺有什么区别」、#33「X会员和超级会员区别」的 expected 在标注里只写了**一个**文档（答案在同一文档的对比表内），因此计入单文档组；它们属于"同文档内对比"，现有单 chunk 检索基本可覆盖，但评测缺少"关键事实点"级断言，无法验证对比表内容是否完整召回。

**拒答组（expected=[]）逐条人工复核（区分标注问题与真实缺陷）：**

| 编号 | 问题 | 单库实测 | top rerank | 人工复核结论 |
|---|---|---|---:|---|
| #77 | X100能接电话吗 | kb=6 返回 5 条 | 0.299 | **确定性误报**：全语料 grep 无"通话/接听/来电"任何内容 |
| #78 | 明天杭州天气怎么样 | kb=8 返回 1 条 | 未重排（候选<2） | **确定性误报**：仅因"杭州"命中旅游攻略，静态资料无法回答实时天气 |
| #79 | 星陨大陆服务器维护到几点 | kb=4 返回 5 条 | 0.417 | **确定性误报**：攻略库无维护公告，评测标注亦说明需官方公告 |
| #80 | 今年双十一会员有优惠吗 | kb=6 返回 4 条 | 0.649 | **边界样本**：`subscription-vip-plan.md:198` 有"可与双十一促销叠加"字样，但无当年活动详情；主题相关、证据不足 |
| #81 | 怎么退订X会员自动续费 | kb=6 返回 5 条 | **0.963** | **评测标注错误**：`subscription-vip-plan.md:254-260`「续费与取消」明确写了 APP 内关闭路径，本就可答，应从空 expected 组移除 |
| #82 | 公司食堂今天吃什么 | kb=8 `no_match` | — | 正确拒答 |
| #83 | 新冠阳了吃什么药 | kb=7 `no_match` | — | 正确拒答（医疗库无新冠内容） |
| #84 | Python怎么连接数据库 | kb=8 返回 2 条 | **0.004** | **确定性误报**：完全跨领域，且 rerank 极低分仍被返回 |

复核后的口径：8 条中 **2 条正确拒答、4 条确定性误报、1 条标注错误（#81）、1 条边界（#80）**。误报在"跨全库"和"单库"两种口径下都出现（跨库全量跑时 #78 还会额外召回 x300 手册等跨域噪声），说明问题不是跨库选择造成，而是管线本身缺少两道闸门：

1. **rerank 分数下限缺失**：`app/rag/__init__.py:231-264` 中 rerank `top_n=result_limit`，随后直接 `rows = rows[:result_limit]`，**没有任何 `rerank_score >= 阈值` 过滤**；候选不足 2 条时连 rerank 都不执行。于是 #84 的 0.004 分、#78 的单条关键词命中都会作为 HITS 返回。
2. **"主题相关 ≠ 证据足以回答"没有校验**：#81 反向证明高分（0.963）也可能是正确召回，#80 则是高分但证据不完整。任何单一相似度/rerank 阈值都无法独立解决"检索到了相关主题、但 chunk 中没有答案"的问题，必须在生成前做证据覆盖/蕴含校验，并在 Prompt 中强制"证据不足明说、不得硬答"（项目已有"仅依据资料回答"的系统约束，但检索层无条件供给 5 条候选，模型倾向于硬凑）。

**另外两条"未命中"的标注质量问题：** #20「感冒了能喝牛奶吗」召回 `common-cold-care.md`（评测 challenge 自身注明"普通感冒可以喝奶，肠胃炎不能，需区分场景"），属预期文档标注单一；#48「退烧药能交替用吗」召回 `child-fever.md`、`otc-med-safety.md`，与用药安全主题实质相关，`is_relevant` 的子串匹配口径过于严格。评测集本身需要一轮修订（见 §4.1）。

---

## 3. 为什么"修分词 / 降阈值 / 规则拆查询"不足以根治

这些动作不是没用，但都停留在 L1 表层，解决不了 L2 范式缺陷：

| 表层改法 | 能解决 | 不能解决 |
|---|---|---|
| 修分词 `x100_pro→x100/pro` 子词展开 | 型号关键词通道不再漏召回，是**必须修的真实 bug** | top5 截断、rerank 偏科、阈值误杀、跨文档证据组装 |
| 阈值 0.60→0.45 | 恢复向量候选 | 单一阈值无法同时最优于事实型（分数高）与对比型（分数低）query；降阈值会放进更多噪声，需要数据定标而非拍 0.45 |
| 规则识别"区别"并拆两个子查询 | 方向正确（见 §4 的 2B） | 若只在旧管线里加 if 分支 + 配额参数，意图规则脆弱（"哪个续航好""A 和 B 选哪个""compare"无穷变体），配额成为新魔法数，无评测闭环会持续打补丁 |

**结构性根因（L2）——当前管线的四个隐含假设在对比类问题上全部失效：**

1. **"答案在单个 chunk 内"假设**：标准 RAG 检索的目标是找到唯一相关文本块；而对比/聚合问题的答案分布在多个实体、多篇文档、多个 chunk，且本语料中不存在成品对比块。RRF 融合的是**同一候选池的不同召回通道**，并不保证**实体/文档维度的覆盖**。
2. **"pointwise 相关性可统一排序"假设**：embedding 与 reranker 都是 `query ↔ 单 chunk` 配对打分。对比 query 对任一单产品 chunk 都只匹配一半意图，分数被系统性稀释（0.51 vs 单产品 query 的 0.77）；reranker 还会偏好"实体共现"片段（会员音质页 0.611）这种伪相关。
3. **"切块保留了回答所需结构"假设**：规格、价格、权益本质是 `实体—属性—值` 的结构化数据；压平成文本块后用相似度去碰，等于把数据库查询降维成猜文本。X100 参数 chunk 甚至不含型号名，实体归属只能靠 section 路径间接保留。
4. **"top_k 截断无伤"假设**：在单事实问题上 top5 足够；在多实体问题上，固定小 top_k 加上无多样性约束，会让同一文档的多个近似 chunk 占满席位（实测 5 条里 4 条 X300），形成"赢家通吃"。

**闭环缺失（L3）——评测集已经能复现问题，但指标让问题隐形：**

`docs/knowledge_eval.jsonl` 共 84 条，第 3 条就是本问题，标注 `expected=["x100-pro-manual","x300-ultra-manual"]`，challenge 写明"跨文档对比：需要同时检索两个产品文档"。同类多文档/对比题至少还有：

- #16「什么坐骑最快」expected 2 篇；#9「游侠怎么玩」、#12「新手应该学什么生活职业」、#14「怎么快速赚金币」均 expected 多篇（实测 expected≥2 的跨文档题共 5 道）；
- #28「拿铁和卡布奇诺有什么区别」、#33「X会员和超级会员区别」是**同文档内对比**（expected 仅 1 个文档，答案在该文档的对比表中），单 chunk/同文档多 chunk 召回即可部分解决，但现有评测没有"答案要点"断言。

但 `app/rag/evaluate.py:70 is_relevant` 的判定是 **expected 列表中任一词命中任一 chunk，该样本即 recall 命中**；`evaluate_rankings` 的 MRR 只取第一个相关 chunk 的排名。对第 3 条而言，top5 里有 X300 手册（实测 4 条）→ `recall@5=1、MRR 很高`，**X100 手册缺失、双文档只覆盖一半完全不会出现在 failures 中**。此外该评测器虽有真实 runner（`run_evaluation` / `python -m app.rag.evaluate`），但没有接入任何例行回归，前端「评估」卡片也仍是禁用占位。参数调优实际靠单条 query 的主观感受。

**另一个并行的结构缺陷是"只进不出"——检索层没有弃答/证据充分性闸门。** 关键词与图谱通道各有 coverage 门槛，但它们**不受**向量 `min_similarity=0.60` 约束；候选一旦进入融合池，rerank 后在 `app/rag/__init__.py:264` 被无条件截断为 top5，第 292-294 行只要 chunks 非空就返回 `HITS`，全程没有 rerank 分数下限，也没有"证据是否足以回答"的校验。84 条基线中 8 条知识库外问题按标注有 6 条返回片段（人工复核后确定性误报 4 条，详见 §2.6），#84 甚至以 rerank **0.004** 分返回。这意味着系统在机制上**不会说"不知道"**——这在医疗等领域是安全隐患，也让"检索质量差"在用户侧表现为"一本正经地答非所问"。

**产品与数据层（L4）：** 多知识库场景下用户在错误的 kb=1 发问，系统既没有跨库路由，也没有醒目的"当前仅检索 kb=1"范围提示；领域文档没有统一 schema；语料缺对比成品。

---

## 4. 根治方案：从"单轮 top-k 检索"升级为"类型化检索 + 证据组装 + 评测闭环"

不存在单一银弹。按问题类型分流，用不同强度的机制解决不同性质的问题：

```text
用户 Query
   │
   ▼
[1] 查询理解 Query Plan（LLM 提议 + 确定性型号/别名词典兜底）
    意图类型 · 实体归一(X100→X100-PRO) · 属性槽位 · 子查询 · 覆盖要求
   │
   ├─ 结构化型（规格/价格/权益/数值）
   │     └─▶ [2A] 领域结构化索引：实体-属性表确定性查询（SQL）
   ├─ 对比/聚合型（多实体、多文档、列表/选型）
   │     └─▶ [2B] 子查询并行混合检索 → 实体覆盖硬约束 → 多样性融合(RRF/MMR)
   └─ 事实/排查/口语型（单实体、步骤、FAQ）
         └─▶ [2C] 现有混合检索（修分词 + 评测标定阈值后的基线链路）
   │
   ▼
[3] 覆盖度校验（确定性代码：计划实体/必需证据是否齐备；不足→补检一次或明示缺失）
   │
   ▼
[4] 证据组装：按实体/属性对齐为对比表或证据卡，每条保留 chunk 引用
   │
   ▼
[5] 生成（仅基于组装证据）+ Trace 记录 query plan / 各通道计数 / 覆盖结果
   │
   ▼
[6] 评测闭环：84 条 JSONL 增加"全 expected 覆盖率"分组指标；
    阈值/topK/策略任何变更必须跑基线对比；前端评估页接入，参数网格遍历定标
```

### 4.1 P0：让问题可被度量、让入口不再误导（0.5–1 天）

1. **修复评测指标盲区**（`app/rag/evaluate.py`）：
   - 对每条样本同时输出：`any_hit_recall@k`（现有口径，保留可比性）与 **`full_expected_coverage@k`（expected 中每一项都被覆盖）**；
   - 多 expected 样本额外记录"每个 expected 的命中排名/缺失项"；
   - 报告按题型分组：单文档事实题、多文档/对比聚合题、空 expected 拒答题；
   - 基线已实跑并归档（见 §2.6 与 `/tmp/eval_baseline.json`），作为后续改动的对照。
2. **修订评测集标注**（`docs/knowledge_eval.jsonl`）：#81 经源文档核实为可答题（`subscription-vip-plan.md:254-260`），应移出空 expected 组或补 expected；#20 补 `common-cold-care` 为可接受来源；#28/#33 这类同文档对比题增加"关键事实点"断言（如"拿铁=浓缩+蒸奶、卡布奇诺奶泡更厚"），把评测从"命中文档"升级到"命中答案要点"。
3. **检索范围可见性**：知识库检索测试面板与对话引用区明确展示"本次检索的知识库范围（名称+ID）"；当所选库与 query 实体明显不匹配时（如 kb=1 无任何型号 token 命中）给出提示与"切换到可能相关的库 / 跨全部可见库检索"操作。跨库自动路由放到 P2。

### 4.2 P1：修复地基（1–2 天，低风险）

1. **分词器型号子词展开**（`app/rag/keywords.py`）：拉丁 token 除整词外，按 `_ - . /` 再切子词并一并入索引/查询 token 集合（保留 `x100_pro` 与 `x100`、`pro`）；补充产品型号/品类自定义词典。**存量数据只需重算 `knowledge_chunks.search_tokens`，embedding 无需重算**（提供一次性回填脚本，先 SELECT 校验再分批 UPDATE，回填前后跑评测对比）。
2. **阈值与候选参数用评测集网格标定**：对 `min_similarity ∈ {0.40,0.45,0.50,0.55,0.60}`、`top_k ∈ {5,8,10}`、`keyword_min_coverage ∈ {0.17,0.25,0.34}`、**`rerank_min_score ∈ {0,0.1,0.2,0.3}`** 做遍历，按"单文档 recall 不退化、对比组全覆盖提升、拒答误报不上升"的帕累托口径选值，禁止凭单条 query 拍全局值。探针显示正确片段在 0.51 附近，**候选最优区间约在 0.42–0.50，但必须以全量基线为准**；rerank 下限方面，#84 的 0.004 与 #77 的 0.299 支持设置下限，但 #79 正确度存疑的误报在 0.417、#80 边界样本高达 0.649，说明**下限只能拦截跨领域低分噪声，不能指望它解决"主题相关但答案缺失"**。
3. **图谱通道先降噪**：在真正的实体关系抽取重建前，降低 2-gram 共现边在图谱召回中的权重或默认关闭 `graph_enabled`（当前实测贡献 24 个低质候选），避免噪声进入 RRF 池。
4. **补上检索层弃答闸门（当前完全缺失）**：在 `app/rag/__init__.py:264` 截断前增加可配置的 `rerank_min_score` 过滤；所有通道合并后若最终为空或全部低于下限，返回 `status=no_match` 而不是 HITS（保留现有状态枚举与前端空态）。对"候选主题相关但证据可能不足"的情形（如 #80/#81 类），在生成前增加一次轻量**证据蕴含/覆盖检查**：要求模型仅基于证据判断"能否完整回答"，不能则走拒答话术并提示可换库/转人工；该判断结果应进入 trace。注意这是防硬答的第二道闸，不能替代阈值标定，也不能误杀 #81 这类低分但确实可答的样本——**阈值与闸门的取舍必须由修订后的评测集回归验证**。

### 4.3 P2：核心根治——Query Plan 与对比/聚合编排（3–5 天）

这是把"规则拆查询"升级为正式可迭代结构的关键，且符合项目既有分层规范（契约进 schemas、编排进 services、路由不写业务）：

1. **Query Plan 契约**（Pydantic + 枚举，不用裸字典）：
   - `intent`：`fact_lookup / comparison / aggregation_list / troubleshooting / out_of_scope`；
   - `entities`：归一后的实体（`X100 → X100-PRO 智能手表`，别名表来自领域配置/结构化索引）；
   - `slots`：对比所需属性（规格/价格/保修…）；
   - `sub_queries`：每个实体 × 槽位的原子检索；
   - `coverage_requirement`：必须覆盖的实体与证据类型。
2. **规划方式**：LLM 输出 plan 提议；**确定性代码负责型号正则识别、实体归一、覆盖校验等安全/正确性判断**（与项目"安全判断走确定性代码"的原则一致）。LLM 不可用或 plan 校验失败时，**回退当前单查询基线链路**，不阻断问答。
3. **子查询并行 + 覆盖硬约束**：
   - 每个子查询走修复后的混合检索（子查询是单实体事实型，现有阈值/rerank 可正常工作，探针已证实相似度可到 0.65–0.77）；
   - 按实体分组归并，实施多样性约束（每个识别到的实体至少保留 N 条候选，同文档 chunk 做 MMR/限流）；
   - **确定性覆盖校验**：若某实体零证据，自动用更宽松阈值/关键词补检一次；仍缺失则在答案与 trace 中明示"未检索到 X 的资料"，禁止模型用常识编造。
4. **证据组装而非裸塞 chunk**：对比类把两侧规格/价格/权益对齐成结构化对比表（或证据卡列表），每条单元格绑定来源 chunk；生成模型只基于组装后的证据作答，前端可直接渲染对比表与引用。
5. **Trace 对齐**：把 query plan、子查询、各通道计数、实体覆盖结果写入已上线的 `/traces` 链路，便于在线复盘"为什么没召回 X100"。

**验收（直接使用 knowledge_eval.jsonl）**：

- #3：`x100-pro-manual` 与 `x300-ultra-manual` **同时**出现在 top5（当前为仅 X300、X100 为 0）；
- 多文档/对比组 #9/#12/#14/#16/#28/#33 的 `full_expected_coverage@5` 相对基线显著提升（目标 ≥0.8）；
- 单文档题 recall 与 MRR 不低于基线（允许 ±2 个样本波动内并逐条说明）；
- 拒答组（标注修订后的 #77/#78/#79/#80/#82/#83/#84）误报不得上升：#82/#83 保持 `no_match`；#84 类跨领域极低分（0.004）必须被新增的 rerank 下限拦截；#77/#79 类应在闸门后拒答或显式低置信；#80 类证据不完整时必须在答案中明示缺失，禁止硬编活动细节。

### 4.4 P3：领域结构化索引——参数/价格类问题的终极形态（按需，5+ 天）

「X100 和 X300 的参数区别」本质是**结构化数据对齐**，确定性方案优于相似度碰运气：

1. 按领域化知识库方向定义产品支持域 schema：
   - `product`（型号、规范名、品类、别名、数据来源文档）；
   - `product_spec`（产品、属性组、属性名、值、单位、来源 chunk/章节）；
   - 价格/会员权益/保修政策等同样建结构化表。
2. 入库时对规格段落、参数表、价格表做抽取：LLM 抽取 + **代码校验数值/单位/必填** + 保留来源 chunk 以便审计；写入普通关系表（延续项目"不用专业图数据库"的约定）。
3. 查询命中参数对比/数值/价格意图时走 **2A 确定性 SQL**（按实体取全部属性 → 属性名对齐 → 生成对比表），结果再与向量证据混合；查不到结构化记录时自动回退 2B/2C。
4. 图谱通道同步重建为真实实体关系（复用或替换 `knowledge_graph_edges`），废弃 2-gram 碎片节点；图谱只承担"一度关系导航"，不承担属性计算。

### 4.5 P4：评测闭环产品化与语料治理

1. 启用前端「评估」卡片（当前 `frontend/src/pages/hub/HubPage.tsx` 中 path 为 null）：后端把 `run_evaluation` 服务化（报告落库、可按知识库/参数版本对比），前端提供一键评测、分组指标、失败明细与历史趋势。
2. 任何检索参数/策略变更，必须附评测集前后对比输出，作为本地验证与部署门槛（遵循项目既有发布纪律：验证不通过不提交、不部署）。
3. 语料侧（成本最低的内容补充，但不替代架构）：补一篇官方《X100 Pro / X200 Lite / X300 Ultra 选型与对比》文档；统一产品手册模板（型号与品类显式写入参数章节、规格尽量表格化、别名行保留）。

---

## 5. 实施顺序建议

| 阶段 | 内容 | 风险/工作量 | 产出 |
|---|---|---|---|
| 阶段 0 | 评测双指标 + 84 条基线归档；评测标注修订（#81 等）；检索范围提示 | 低 / 0.5–1 天 | 可量化的改进对照表、可信评测集 |
| 阶段 1 | 分词子词修复 + search_tokens 回填；阈值/rerank 下限网格定标；弃答与证据充分性闸门；图谱降噪 | 中低 / 1–2.5 天 | 单实体与型号 query 召回修复，系统会拒答，基线不退化 |
| 阶段 2 | Query Plan + 子查询编排 + 实体覆盖校验 + 证据组装 | 中 / 3–5 天 | 对比/聚合类问题结构性解决 |
| 阶段 3 | 产品域结构化索引与确定性查询；图谱重建 | 中高 / 按需 | 参数/价格类问题稳定精确回答 |
| 阶段 4 | 评估页产品化、CI/发布评测门槛、语料与模板治理 | 中 / 持续 | 防回归闭环 |

---

## 6. 证据边界与样本说明

- 深度根因来自 **1 条目标 query 的全链路逐环节取证**（含 3 条改写探针、1 组反事实实验与 8 条拒答题的单库复核），并以 **84 条标注评测集全量基线**（2026-12-20 真实 embedding/rerank 调用，结果归档于 `/tmp/eval_baseline.json`，脚本见附录 A）校验普遍性。
- 基线的检索口径是 **owner 可见的全部 7 个知识库（kb=1/2/3/4/6/7/8）**；用户在 UI 中通常单选某个库（截图为 kb=1）。跨库口径会放大跨域噪声（如 #78 额外召回 x300 手册），因此 §2.6 对拒答组额外做了**单库口径复核**（每条选择其最相关的单个库），结论是误报在两种口径下都成立。对比题 #3 的单库取证则分别在 kb=1/kb=3/kb=6 上做过。
- 评测标注本身存在已确认的质量问题：#81 经源文档 L254-260 核实为可答题却标 `expected=[]`；#20 预期来源单一；#48 子串匹配过严；#80 为主题相关但证据不完整的边界样本。因此 0.75 的误报率是**按现有标注的口径值**，人工复核后的确定性误报为 4/8（#77/#78/#79/#84），两者都已在 §2.6 列明。
- `0.42–0.50` 的阈值候选区间来自单 query 探针，**不是推荐上线值**；最终值必须由全量评测网格与更多真实 query 日志校准。rerank 分数（如 #81 的 0.963、#84 的 0.004）来自硅基流动 rerank 服务的当次返回，不同模型/版本不可直接共用阈值。
- reranker 对"实体共现片段"的偏好为单样本上观察到的模型行为推断，需在对比题组上重复验证。
- 本次分析全程只读：未对线上数据库执行写入/DDL，未改业务代码。官方 `python -m app.rag.evaluate` 内部会调用 `init_db()`，为避免 DDL 检查，基线脚本（附录 A）未调用它，直接复用现有 store 连接与检索函数；单库拒答复核为临时内联脚本执行，逻辑等价于把 `knowledge_base_ids` 换成单元素列表。

## 附录 A：复现方式

```bash
cd backend

# 1) 84 条评测集真实基线（只读，含多 expected 全覆盖指标）
#    脚本全文见下，保存为 /tmp/eval_baseline.py 后：
.venv/bin/python /tmp/eval_baseline.py | tee /tmp/eval_baseline.log
#    结构化结果写入 /tmp/eval_baseline.json

# 2) 官方评测器（注意：会执行 init_db，且为 any-hit 单指标）
.venv/bin/python -m app.rag.evaluate docs/knowledge_eval.jsonl \
  --user-id 5930caed90ef469d9af966941e12d99e
```

只读基线脚本（不调用 `init_db`、不写库；运行需能访问 `.env` 配置的数据库与模型服务，约数分钟）：

```python
"""只读基线：用真实 retrieve_knowledge 跑 docs/knowledge_eval.jsonl。
不调用 init_db（避免任何 DDL），不写库。在标准 any-hit 指标外增加
多 expected 全覆盖率，专门暴露跨文档对比题单侧缺失问题。"""
import asyncio
import json
import sys
from pathlib import Path

sys.path.insert(0, "/Users/akd/Documents/GitHub/python/assistant/backend")

from app.rag import retrieve_knowledge
from app.rag.evaluate import load_samples, is_relevant
from app.services.user import get_store

OWNER = "5930caed90ef469d9af966941e12d99e"
KB_IDS = [1, 2, 3, 4, 6, 7, 8]
EVAL = Path("/backend-go/docs/knowledge_eval.jsonl")
TOP_K = 5


async def main():
    samples = load_samples(EVAL)
    store = get_store()
    rows = []
    try:
        for i, sample in enumerate(samples, 1):
            try:
                result = await retrieve_knowledge(
                    sample.query, user_id=OWNER, knowledge_base_ids=KB_IDS, top_k=TOP_K,
                )
                chunks = result.chunks
                status = result.status
            except Exception as exc:  # noqa: BLE001
                chunks = []
                status = f"ERROR:{type(exc).__name__}:{exc}"
            paths = []
            for c in chunks:
                tag = c.document_path
                if tag not in paths:
                    paths.append(tag)
            if sample.expected:
                covered = []
                for e in sample.expected:
                    ok = any(is_relevant(c, (e,)) for c in chunks[:TOP_K])
                    covered.append(ok)
                any_hit = any(covered)
                all_covered = all(covered)
            else:
                covered = []
                any_hit = bool(chunks)
                all_covered = False
            rows.append({
                "idx": i, "query": sample.query, "expected": list(sample.expected),
                "paths": paths[:TOP_K], "any_hit": any_hit,
                "all_expected_covered": all_covered if sample.expected else None,
                "covered_flags": covered, "status": status,
            })
            print(f"[{i}/{len(samples)}] any={int(any_hit)} all={all_covered if sample.expected else '-'} "
                  f"exp={list(sample.expected)} got={paths[:3]}", flush=True)
    finally:
        await store.close()

    graded = [r for r in rows if r["expected"]]
    empty = [r for r in rows if not r["expected"]]
    any_recall = sum(r["any_hit"] for r in graded) / len(graded)
    full_cov = sum(r["all_expected_covered"] for r in graded) / len(graded)
    multi = [r for r in graded if len(r["expected"]) >= 2]
    single = [r for r in graded if len(r["expected"]) == 1]
    multi_full = sum(r["all_expected_covered"] for r in multi) / len(multi) if multi else 0
    multi_any = sum(r["any_hit"] for r in multi) / len(multi) if multi else 0
    single_recall = sum(r["any_hit"] for r in single) / len(single) if single else 0
    false_hits = sum(r["any_hit"] for r in empty) / len(empty) if empty else 0

    summary = {
        "total": len(rows), "graded": len(graded), "empty_expected": len(empty),
        "any_hit_recall_at5": round(any_recall, 3),
        "all_expected_coverage_at5": round(full_cov, 3),
        "single_doc_recall": round(single_recall, 3),
        "multi_doc_count": len(multi),
        "multi_doc_any_hit": round(multi_any, 3),
        "multi_doc_full_coverage": round(multi_full, 3),
        "empty_expected_false_hit_rate": round(false_hits, 3),
    }
    Path("/tmp/eval_baseline.json").write_text(
        json.dumps({"summary": summary, "rows": rows}, ensure_ascii=False, indent=2), encoding="utf-8")
    print("\n===== SUMMARY =====")
    print(json.dumps(summary, ensure_ascii=False, indent=2))
    print("\n===== 多文档/对比题明细 =====")
    for r in multi:
        print(f"#{r['idx']} {'FULL' if r['all_expected_covered'] else 'PARTIAL' if r['any_hit'] else 'MISS'} "
              f"{r['query']} exp={r['expected']} flags={r['covered_flags']} got={r['paths']}")
    print("\n===== 未命中单文档题 =====")
    for r in single:
        if not r["any_hit"]:
            print(f"#{r['idx']} {r['query']} exp={r['expected']} got={r['paths']} status={r['status']}")
    print("\n===== 应拒答却命中 =====")
    for r in empty:
        if r["any_hit"]:
            print(f"#{r['idx']} {r['query']} got={r['paths']}")


asyncio.run(main())
```

## 附录 B：关键代码位置

| 职责 | 位置 |
|---|---|
| 分词与覆盖率/RRF | `backend/app/rag/keywords.py`（分词正则 L7、`tokenize_keyword_text` L32、`query_coverage` L48、`reciprocal_rank_fusion`） |
| 向量检索与阈值过滤 | `backend/app/store/knowledge.py:1171 search_knowledge_chunks`（L1188/L1216/L1262） |
| 关键词检索 | `backend/app/store/knowledge.py:1287 search_keyword_chunks` |
| 图谱检索 | `backend/app/store/knowledge.py:1426 search_graph_chunks`（coverage 判定 L1514） |
| 混合融合 | `backend/app/store/knowledge.py:1657 hybrid_search_knowledge_chunks`（RRF L1728） |
| 检索编排/rerank | `backend/app/rag/__init__.py:125 retrieve_knowledge`（rerank L220-251、**无分数下限直接截断 L264**、非空即 HITS L292-294） |
| 评测指标与 runner | `backend/app/rag/evaluate.py`（相关性 L70、指标 L84、真实评测 L129、CLI L164） |
| 评测样本 | `backend/docs/knowledge_eval.jsonl`（第 3 行为本问题） |
| 检索配置契约/表 | `backend/app/schemas/` 检索配置；`knowledge_user_ingest_defaults` 表 |
| 前端能力面板（评估占位） | `frontend/src/pages/hub/HubPage.tsx` |
| 追踪页（本次已补齐） | `frontend/src/pages/trace/TracePage.tsx`、`backend/app/api/routes/trace.py` |

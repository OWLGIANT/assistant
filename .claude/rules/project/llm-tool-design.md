# LLM 工具描述与 Prompt 设计规范（backend）

适用范围：所有注入给大模型的工具 Schema（`pkg/tool/`）、system prompt 片段与工具结果包装。
依据：本地仓库比对（autogpt `classic/forge/components/web/search.py`、TradingAgents `agents/tools.py`、langchain / langchain-tavily / smolagents / llama-index / tavily-mcp 各包源码），以及 OpenAI / Anthropic function-calling 公开指南的通行结论。

## 核心思想

工具描述是写给**模型**看的接口文档，不是写给用户看的产品文案。它要回答三个问题：
1. 这个工具**做什么**（动作，不掺评价）
2. **什么时候**该调用（触发条件）
3. 拿到结果后**模型该做什么**（判断权与兜底路径）

## 通用规则

### 1. 职责单向：工具管执行，模型管判断

- 工具描述只声明"做什么、返回什么"，**不预设结论、不代办模型的判断**
- 结果是否切题、是否足够回答用户，永远是模型的责任，描述里要明确把判断权交给模型
- ❌ "搜索结果就是最新的实时信息，必须直接基于结果回答"——工具替模型做了"结果可信"的保证
- ✅ "有结果返回即搜索成功，结果是否切题由你判断"

### 2. 调用成功 ≠ 万事大吉，失败 ≠ 没有能力

工具调用成功后，模型若回答"我无法获取实时数据，建议你自己查"，属于**对已成功调用的否认**，是最高优先级的禁止项。描述中要：

- ✅ 明确禁止：成功后不得声称"无法获取"、不得建议用户自行查询
- ✅ 给出降级路径：结果不相关 → 换关键词重搜；结果为空/未命中 → 如实说"本次检索未找到"，而不是"我没有联网能力"
- ❌ 混淆"结果不相关"与"没有能力"两种失败

### 3. 声明能力边界用肯定句，并列出触发条件

- 用"本工具能联网获取 X"的肯定句，让模型知道自己**拥有**这个能力
- 列出触发场景：新闻、天气、股价、近期事件、模型训练截止之后的事实；约定"此类问题必须先调用，不得凭记忆作答"
- 与 system prompt 中的当前日期注入配合（模型无内建时钟，无法判断"今天"）

### 4. 结构固定：能力 → 触发 → 规则 → 兜底 → 返回格式

推荐五段式，总长 2–6 句：

```
①能力：通用网页搜索工具，可获取…（是什么）
②触发：凡涉及…必须先调用，不得凭记忆回答（何时用）
③规则：有结果返回即搜索成功，是否切题由你判断；注明来源（拿结果做什么）
④兜底：不足则换词重搜 / 如实说明局限，绝不能否认搜索已发生（失败怎么办）
⑤格式：返回网页标题、链接、摘要与发布时间（拿到的是什么）
```

### 5. 参数描述与正文同等重要

- 每个参数写"怎么填才有效"（如 query 带地点/时间词、max_results 范围与默认值）
- 有取值范围的枚举/数值必须写出可选值与默认值（对齐 `.claude/rules/go-swagger-quick.md` 的枚举要求）
- ❌ `{"type": "string"}` 无 description 的裸参数

### 6. 工具结果的结构要可引用

- 结果 payload 中携带 `searched_at`、`query`、来源 URL、发布时间等元数据（现有 `bochaSearchHandler` 已符合），让模型的"注明来源"有据可依
- 同 query 重复调用去重（runner 的 SearchCache 已符合），避免模型把重复调用当作"结果在变化"

### 7. 与 system prompt 分工

- system prompt 管"你是谁、今天几号、总体行为准则"
- 工具描述管"这个工具怎么用、拿到结果怎么办"
- 同一条规则不要两处重复写又措辞不一致；跨工具的通用行为（如"不得否认工具调用"）放 system prompt，工具特有约束放工具描述

### 8. 改描述 = 改线上行为，必须走完整验证

工具描述是对模型的 prompt，每处修改都可能改变线上回答方式：

- [ ] `go build ./...` 与相关包 `go test` 通过
- [ ] 部署后用真实场景回归（如天气类提问），确认模型引用了工具结果
- [ ] 描述改动记录在 commit message 中，说明针对的失败模式

## 参考写法对照

| 来源 | 写法特征 |
|---|---|
| LangChain TavilySearch | "A search engine optimized for… Useful for when you need to answer questions about current events. Input should be a search query."——能力 + 触发 + 输入，三句式 |
| LangChain DuckDuckGo | "A wrapper around Duck Duck Go Search. Useful for when you need to answer questions about current events."——同为三句式 |
| smolagents WebSearchTool | "Performs a web search… returns a string of the top search results formatted as markdown with titles, links, and descriptions."——动作 + 返回格式 |
| Tavily MCP 官方 | "Search the web for current information on any topic. Use for news, facts, or data beyond your knowledge cutoff. Returns snippets and source URLs."——动作 + 触发（knowledge cutoff）+ 返回 |
| AutoGPT forge | docstring 只写做什么与返回什么，行为准则放在系统级的 directive 中 |

## 验证清单

新增或修改工具描述时，自查：

- [ ] 描述回答了"做什么 / 何时用 / 拿结果怎么办 / 返回什么"四问
- [ ] 没有"工具替模型下结论"的句子
- [ ] 成功后的禁止项与失败降级路径都写了
- [ ] 每个参数有 description，枚举列全取值
- [ ] 与 system prompt 无重复矛盾的规则
- [ ] 真实场景回归通过，模型引用了工具结果

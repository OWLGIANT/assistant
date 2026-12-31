# Assistant 开发技能

在仓库根目录打开 Claude Code。按任务使用单个技能或组合必要步骤。涉及生产环境和压力测试的两项仅接受手动调用，调用本身不扩大操作授权。

| 命令 | 何时用 | 主要产出 |
|---|---|---|
| [/feature-development](feature-development/SKILL.md) | 新功能、跨层变更 | 实现与回归证据 |
| [/code-review](code-review/SKILL.md) | 审查工作区或分支 | 有触发条件的风险清单 |
| [/api-contract-validation](api-contract-validation/SKILL.md) | 接口对接、SSE 或上传异常 | 请求到消费端的差异 |
| [/frontend-qa](frontend-qa/SKILL.md) | 页面布局与交互验收 | 三档截图、量测与人工结论 |
| [/rag-evaluation](rag-evaluation/SKILL.md) | 召回、重排、多跳与评测集 | 对照结果和失败题 |
| [/database-reference](database-reference/SKILL.md) | 查询、迁移、索引设计 | 兼容性和查询计划 |
| [/performance-testing](performance-testing/SKILL.md) | 手动，隔离环境基准 | 对照数据与资源开销 |
| [/production-testing](production-testing/SKILL.md) | 手动，授权发布验收 | 只读冒烟结果 |

## 维护与验证

规则位于 [rules](../rules/README.md)。全局说明保持简短，按文件触发的约束放在带 paths 的规则中。技能使用目录加 SKILL.md，长材料放 references，避免将同一手册复制到各入口。

在仓库根执行。先确保 frontend 已安装依赖，校验器使用 Node 20、js-yaml 和 picomatch，浏览器自检另需 Playwright Chromium。

~~~sh
node .claude/skills/validate.mjs
node .claude/skills/frontend-qa/run.mjs --self-test
bash .claude/skills/rag-evaluation/check.sh
~~~

校验器检查 YAML、示例路径、入口、手动限制和链接。实际加载可在项目的 Claude Code 会话中检查 /skills 与 /context。浏览器自检仅使用内存页面。知识库回归会在回环地址启动模拟服务。

## 设计依据

- [Claude Code 规则](https://code.claude.com/docs/en/memory) 与 [技能说明](https://code.claude.com/docs/en/skills) 决定加载范围、目录和手动调用配置。
- [Anthropic Skills](https://github.com/anthropics/skills/tree/main/skills/skill-creator) 提供渐进加载与可复现脚本的组织方式。
- [Claude Code 官方审查插件](https://github.com/anthropics/claude-code/tree/main/plugins/code-review) 提供按证据过滤误报的实践。本项目保留本地审查结果，不自动发布。

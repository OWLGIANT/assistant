# Workflows

此目录记录仓库的 agent 协作流程，并存放自定义工作流脚本。

## 主代理 + 本地 Claude 执行代理

适用于需要在本地仓库实施代码或文档改动的任务：主代理负责理解目标、设计方案、拆分任务和验收；本地 Claude Code 负责按任务说明执行。主代理保留最终判断，不能只凭 Claude 的自述认定任务完成。

### 工作步骤

1. **规划**：主代理检查仓库状态、相关代码和项目规则，明确目标、范围、约束、验收条件及需要运行的验证命令。
2. **交接**：主代理给 Claude 一份边界清晰的执行单，列出可改文件/区域、禁止事项、验收点和汇报格式。一次只交付一个连贯任务，减少来回沟通和重复上下文。
3. **执行**：Claude 先检查相关文件和规则，再完成改动；遇到超出范围、需求歧义、破坏性操作或需要外部授权的步骤时，先停下并报告。
4. **检查**：主代理独立查看 `git diff`、关键实现和验证输出，确认改动满足需求并符合仓库规则。必要时提出具体修正项让 Claude 继续处理。
5. **验收**：主代理记录改动摘要、验证结果、未解决问题和风险。只有检查通过后才向用户报告完成；不自动提交。

### Claude 执行单模板

```text
目标：<要实现的结果>
背景：<必要的项目上下文>
范围：<允许修改的文件或区域>
约束：遵循仓库规则；不要改动范围外内容；不要提交；不要执行部署或其他外部/破坏性操作。
验收：<明确可检查的行为或条件>
验证：<要运行的命令；如未运行，说明原因>
汇报：总结改动文件、关键决策、验证命令及结果、未完成项。不要仅报告“已完成”。
```

### 本地调用与凭据

主代理从仓库根目录使用下列启动器调用 Claude Code。它保留当前工作目录，在子目录工作时使用启动器的绝对路径。

```bash
# 首次配置或轮换密钥时，在本机终端按提示输入 cc-vibe 令牌
.claude/workflows/claude.sh --setup
# 仅检查命令、凭据可读性和代理连通性
.claude/workflows/claude.sh --check
# 实际验证模型访问，会发出一次请求
.claude/workflows/claude.sh -p '只回复 OK'
# 执行已限定范围的任务
.claude/workflows/claude.sh --permission-mode acceptEdits -p '执行单内容'
```

启动器使用 https://cc-vibe.com、claude-sonnet-4-5、960000 毫秒超时和本机 7897 代理。启动器自动读取脚本同目录的 `.claude-token`，无需手动导出环境变量。日常任务直接运行启动器，换密钥时使用 `--setup`。

遇到登录提示时先运行 `--check`，检查令牌文件和代理连通性，再用最小请求核实鉴权。仅在明确授权时追加 `--dangerously-skip-permissions`。

### 验收清单

- `git diff` 只包含任务范围内的变更，没有凭据或无关文件。
- 关键实现与需求和仓库规则一致，错误处理合理。
- 按项目要求运行了相关验证；失败或未运行的项目及原因已明确记录。
- Claude 的总结与实际 diff、命令输出相符。
- 未经明确要求，没有提交、部署或执行外部不可逆操作。

## Spark 目录整理

1. 主代理在仓库根目录记录 `git status --short`，检查 `backend/spark/AGENTS.md`、Makefile、Dockerfile 和 `.github/workflows/spark.yml` 的路径约定。
2. 按互不重叠的文件范围分配文档迁移、架构说明和构建调整。迁移时搜索旧路径、相对链接和 Go 嵌入资源，保留已有工作区改动。
3. 主代理核对迁移前后文件清单和 `git diff --check`，检查新增文件是否被忽略。在 `backend/spark` 运行 `go test ./...`，构建路径变更时再运行 `make build-local`，核实根目录部署产物未被覆盖。

## 自定义 Workflow 脚本

如果使用 Claude Workflow 工具编写自动化工作流脚本，每个脚本必须：

1. 以 `export const meta = { name, description, phases }` 开头
2. 使用 `agent()`, `parallel()`, `pipeline()` 等 API
3. 保存为 `.js` 文件

### 调用方式

```bash
# 通过 Workflow 工具调用
Workflow({ name: "workflow-name" })

# 或通过脚本路径
Workflow({ scriptPath: ".claude/workflows/example.js" })
```

### 参考

加载 `workflow-authoring` skill 获取完整的编写指南。

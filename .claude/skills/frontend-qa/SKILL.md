---
name: frontend-qa
description: "验收 React 页面布局、移动适配、交互状态与浏览器异常。适合页面改动后验收或复现 UI 问题。"
---

# 前端验收

1. 从 frontend/src/app/router.tsx 确认目标页面。先查看 [验收标准](references/checklist.md)。测试默认本地、只读，使用获准的测试数据。需要写入、发信或付费时遵循授权范围。
2. 在 frontend/ 运行 npm test 和 npm run build。真实浏览器额外检查加载、空、错误、重试、长文本、键盘和焦点。模拟故障与真实错误分开记录。
3. 有 Playwright 和 Chromium 时，在仓库根运行 `node .claude/skills/frontend-qa/run.mjs /login`。默认目标为 http://127.0.0.1:5173，可用 QA_BASE_URL 指定已授权的本地服务。受保护页面需已有的 QA_EMAIL、QA_PASSWORD 环境变量，脚本仅在内存中复用登录态。不得将凭据写入命令或报告。
4. 脚本检查 1440、768、375 三档。检查截图与量测结果，甄别刻意错位、内部滚动和模拟错误。结果存在 frontend/qa-artifacts/ 的独立目录，可能含私有画面，不提交、不外发。
5. 无浏览器时报告未检查的页面。按页面、视口、操作、预期、实测、证据及修复建议汇报。仅验收时不改页面。

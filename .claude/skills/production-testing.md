---
skill: production-testing
description: 发版上线后的完整测试流程，包括功能测试、前后端联调、冒烟测试
priority: critical
trigger:
  - "生产环境测试"
  - "发版测试"
  - "上线验证"
  - "production testing"
---

# 生产环境测试 (Production Testing)

## 🎯 目标

确保新版本在生产环境正常运行：
- 核心功能可用
- 前后端正常交互
- 用户可以正常使用
- 性能稳定

---

## ✅ 发版测试检查清单

### Phase 1: 部署验证（5分钟内）

#### 1.1 服务健康检查
```bash
# 检查后端服务状态
curl https://your-domain.com/api/health
# 期望: {"status": "ok"}

# 检查前端访问
curl -I https://your-domain.com
# 期望: HTTP/1.1 200 OK

# 检查 API 版本
curl https://your-domain.com/api/version
# 期望: {"version": "v1.2.3"}
```

**检查项：**
- [ ] 健康检查端点返回正常
- [ ] 前端页面可访问（无 500/404）
- [ ] API 版本号正确
- [ ] SSL 证书有效

#### 1.2 数据库连接
```bash
# 通过 API 验证数据库连接
curl https://your-domain.com/api/v1/health/db
# 期望: {"database": "connected"}
```

**检查项：**
- [ ] 数据库连接正常
- [ ] Redis 连接正常（如果使用）
- [ ] 向量数据库连接正常（如果使用）

#### 1.3 日志检查
```bash
# 查看最近的错误日志
kubectl logs -f deployment/assistant-backend --tail=50 | grep ERROR

# 或通过 SSH 查看
ssh user@server "tail -f /var/log/assistant/app.log | grep ERROR"
```

**检查项：**
- [ ] 无启动错误
- [ ] 无数据库连接错误
- [ ] 无依赖服务错误

---

### Phase 2: 冒烟测试（10分钟内）

> 冒烟测试（Smoke Test）：快速验证核心功能是否可用

#### 2.1 用户认证流程
**测试账号：**
```
测试账号: test-user@example.com
测试密码: [在 1Password/环境变量中管理]
```

**测试步骤：**
1. 打开前端：https://your-domain.com
2. 点击"注册"（如果是新环境）
   - [ ] 注册表单正常显示
   - [ ] 注册成功（或提示用户已存在）
3. 点击"登录"
   - [ ] 输入测试账号密码
   - [ ] 登录成功，跳转到首页
   - [ ] 用户信息显示正确
4. 退出登录
   - [ ] 点击"退出"
   - [ ] 成功退出，返回登录页

**API 测试（备选）：**
```bash
# 1. 注册
curl -X POST https://your-domain.com/api/v1/user/register \
  -H "Content-Type: application/json" \
  -d '{"email":"test@example.com","password":"test123"}'

# 2. 登录
TOKEN=$(curl -s -X POST https://your-domain.com/api/v1/user/login \
  -H "Content-Type: application/json" \
  -d '{"email":"test@example.com","password":"test123"}' \
  | jq -r '.token')

echo "Token: $TOKEN"

# 3. 验证 Token
curl -H "Authorization: Bearer $TOKEN" \
  https://your-domain.com/api/v1/user/profile
```

#### 2.2 核心业务流程

**对于 Assistant 项目：**

**测试 1: 对话功能**
1. 登录后进入首页
2. 创建新会话
   - [ ] 点击"新建会话"
   - [ ] 会话创建成功
3. 发送消息
   - [ ] 输入框可用
   - [ ] 发送消息
   - [ ] AI 正常回复
   - [ ] 消息显示正确
4. 查看历史会话
   - [ ] 会话列表显示
   - [ ] 点击历史会话可正常打开

**测试 2: 长期记忆功能**
1. 进入"长期记忆"页面
2. 添加记忆
   - [ ] 输入记忆内容
   - [ ] 选择类型（事实/偏好/规则）
   - [ ] 保存成功
3. 查看记忆列表
   - [ ] 记忆显示在列表中
4. 编辑记忆
   - [ ] 点击编辑
   - [ ] 修改内容
   - [ ] 保存成功
5. 删除记忆
   - [ ] 点击删除
   - [ ] 确认删除
   - [ ] 记忆消失

**测试 3: 知识库功能**
1. 进入"知识库"页面
2. 上传文档
   - [ ] 选择文件
   - [ ] 上传成功
   - [ ] 文档出现在列表中
3. 搜索知识
   - [ ] 输入搜索词
   - [ ] 搜索结果正确
4. 查看文档详情
   - [ ] 点击文档
   - [ ] 内容正常显示

**API 测试脚本：**
```bash
# backend/scripts/smoke-test.sh
#!/bin/bash

BASE_URL="https://your-domain.com/api/v1"

echo "=== 冒烟测试开始 ==="

# 1. 健康检查
echo "1. 健康检查..."
curl -f $BASE_URL/health || { echo "❌ 健康检查失败"; exit 1; }
echo "✅"

# 2. 登录
echo "2. 用户登录..."
TOKEN=$(curl -s -X POST $BASE_URL/user/login \
  -H "Content-Type: application/json" \
  -d '{"email":"test@example.com","password":"test123"}' \
  | jq -r '.token')

if [ -z "$TOKEN" ]; then
  echo "❌ 登录失败"
  exit 1
fi
echo "✅ Token: ${TOKEN:0:20}..."

# 3. 创建会话
echo "3. 创建会话..."
SESSION_ID=$(curl -s -X POST $BASE_URL/chat/sessions \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"title":"测试会话"}' \
  | jq -r '.id')
echo "✅ Session ID: $SESSION_ID"

# 4. 发送消息
echo "4. 发送消息..."
curl -s -X POST $BASE_URL/chat/sessions/$SESSION_ID/messages \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"content":"你好"}' \
  | jq '.reply' || { echo "❌ 发送消息失败"; exit 1; }
echo "✅"

# 5. 添加记忆
echo "5. 添加记忆..."
MEMORY_ID=$(curl -s -X POST $BASE_URL/memories \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"content":"测试记忆","memory_type":"fact"}' \
  | jq -r '.id')
echo "✅ Memory ID: $MEMORY_ID"

# 6. 查询记忆
echo "6. 查询记忆..."
curl -s $BASE_URL/memories?limit=5 \
  -H "Authorization: Bearer $TOKEN" \
  | jq '.total' || { echo "❌ 查询记忆失败"; exit 1; }
echo "✅"

echo ""
echo "=== ✅ 冒烟测试通过 ==="
```

---

### Phase 3: 完整功能测试（30分钟内）

#### 3.1 功能测试矩阵

| 功能模块 | 测试场景 | 预期结果 | 状态 |
|---------|---------|---------|------|
| **用户管理** | | | |
| - 注册 | 新用户注册 | 注册成功 | [ ] |
| - 登录 | 正确密码登录 | 登录成功 | [ ] |
| - 登录 | 错误密码登录 | 提示密码错误 | [ ] |
| - 退出 | 点击退出 | 成功退出 | [ ] |
| **对话管理** | | | |
| - 创建会话 | 新建会话 | 创建成功 | [ ] |
| - 发送消息 | 发送普通消息 | AI 正常回复 | [ ] |
| - 发送消息 | 发送长消息 | AI 正常回复 | [ ] |
| - 历史记录 | 查看历史 | 正确显示 | [ ] |
| - 删除会话 | 删除会话 | 删除成功 | [ ] |
| **长期记忆** | | | |
| - 添加记忆 | 添加新记忆 | 保存成功 | [ ] |
| - 查看记忆 | 查看列表 | 正确显示 | [ ] |
| - 编辑记忆 | 修改内容 | 更新成功 | [ ] |
| - 删除记忆 | 删除记忆 | 删除成功 | [ ] |
| **知识库** | | | |
| - 上传文档 | 上传 PDF | 上传成功 | [ ] |
| - 搜索知识 | 搜索相关内容 | 返回结果 | [ ] |
| - 查看文档 | 查看详情 | 正确显示 | [ ] |

#### 3.2 边界条件测试

**测试场景：**
1. **空输入**
   - [ ] 发送空消息：应该提示不能为空
   - [ ] 创建空记忆：应该提示必填

2. **超长输入**
   - [ ] 发送10000字消息：应该正常处理或提示超长
   - [ ] 添加超长记忆：应该正常保存或提示限制

3. **特殊字符**
   - [ ] 包含 HTML 标签：应该正确转义
   - [ ] 包含 SQL 语句：应该正确处理（无注入）

4. **并发操作**
   - [ ] 快速连续点击：不应该重复提交
   - [ ] 同时打开多个标签页：应该正常工作

#### 3.3 错误场景测试

1. **网络错误**
   - [ ] 断网后操作：显示友好错误提示
   - [ ] 恢复网络：可以继续操作

2. **认证错误**
   - [ ] Token 过期：自动跳转登录
   - [ ] 无权限操作：提示权限不足

3. **服务器错误**
   - [ ] API 500 错误：显示友好错误提示
   - [ ] API 超时：显示超时提示

---

### Phase 4: 前后端联调验证

#### 4.1 Network 请求检查

**使用浏览器开发者工具：**
1. 打开 Chrome DevTools (F12)
2. 切换到 Network 标签
3. 执行操作，观察请求

**检查项：**
- [ ] 所有 API 请求返回 200/201（成功）
- [ ] 无 400/404/500 错误
- [ ] 请求参数正确
- [ ] 响应格式正确
- [ ] 响应时间合理（< 2秒）

#### 4.2 Console 错误检查

**检查项：**
- [ ] 无 JavaScript 错误
- [ ] 无类型错误
- [ ] 无警告（Warning）
- [ ] 无资源加载失败（404）

#### 4.3 数据一致性

**检查场景：**
1. **创建操作**
   - [ ] 前端创建成功后，刷新页面仍然存在
   - [ ] 后端数据库中有对应记录

2. **更新操作**
   - [ ] 前端更新后立即生效
   - [ ] 刷新页面后仍然是新值

3. **删除操作**
   - [ ] 前端删除后立即消失
   - [ ] 刷新页面后确实不存在

---

### Phase 5: 性能基准测试

#### 5.1 页面加载速度

**使用 Chrome Lighthouse：**
1. 打开 Chrome DevTools
2. 切换到 Lighthouse 标签
3. 点击"Generate report"

**检查指标：**
- [ ] Performance >= 80
- [ ] Accessibility >= 90
- [ ] Best Practices >= 90
- [ ] SEO >= 80

**或使用命令行：**
```bash
npm install -g lighthouse

lighthouse https://your-domain.com \
  --output html \
  --output-path ./lighthouse-report.html
```

#### 5.2 API 响应时间

**测试关键 API：**
```bash
# 使用 curl 测量响应时间
curl -w "@curl-format.txt" -o /dev/null -s \
  https://your-domain.com/api/v1/memories

# curl-format.txt 内容：
#   time_total: %{time_total}s
#   time_connect: %{time_connect}s
#   time_starttransfer: %{time_starttransfer}s
```

**基准要求：**
- [ ] 健康检查 < 100ms
- [ ] 列表查询 < 500ms
- [ ] 详情查询 < 300ms
- [ ] 创建操作 < 1s
- [ ] AI 回复 < 5s

---

## 📋 测试执行流程

### 准备阶段
```bash
# 1. 确认部署版本
kubectl get deployment assistant-backend -o jsonpath='{.spec.template.spec.containers[0].image}'

# 2. 准备测试账号
# 确保测试账号密码在 1Password 或环境变量中

# 3. 准备测试数据
# 如需要测试数据，提前准备
```

### 执行阶段
```bash
# 1. 自动化冒烟测试
bash backend/scripts/smoke-test.sh

# 2. 手动功能测试
# 按照功能测试矩阵逐项测试

# 3. 性能测试
lighthouse https://your-domain.com
```

### 记录阶段
```markdown
## 测试报告

**版本**: v1.2.3
**测试时间**: 2024-12-27 14:30
**测试人**: [your-name]

### 测试结果
- ✅ 冒烟测试：通过
- ✅ 功能测试：通过 (28/28)
- ⚠️ 性能测试：通过 (Lighthouse: 85)

### 发现的问题
1. [轻微] 长期记忆页面加载较慢 (2.1s)
2. [已修复] 退出登录后偶尔仍显示用户名

### 建议
- 优化长期记忆页面查询
- 添加更多日志监控
```

---

## 🚨 失败处理

### 冒烟测试失败
**立即回滚！**
```bash
# 回滚到上一版本
kubectl rollout undo deployment/assistant-backend

# 验证回滚成功
bash backend/scripts/smoke-test.sh
```

### 功能测试失败
**根据严重程度决定：**
- **严重 bug**（核心功能不可用）→ 回滚
- **一般 bug**（非核心功能）→ 记录问题，下版本修复
- **体验问题**（性能、UI）→ 记录，计划优化

---

## 📊 测试报告模板

```markdown
# 生产环境测试报告

**项目**: Assistant
**版本**: v1.2.3  
**测试日期**: 2024-12-27  
**测试人**: [your-name]  
**环境**: Production (https://your-domain.com)

---

## 1. 冒烟测试

| 测试项 | 状态 | 备注 |
|-------|------|------|
| 健康检查 | ✅ | 响应正常 |
| 数据库连接 | ✅ | 连接正常 |
| 用户登录 | ✅ | 功能正常 |
| 创建会话 | ✅ | 功能正常 |
| 发送消息 | ✅ | AI 回复正常 |

**结论**: ✅ 通过

---

## 2. 功能测试

**测试用例总数**: 28  
**通过**: 27  
**失败**: 1  

**失败用例**:
1. [记忆-004] 删除记忆后刷新，记忆仍显示
   - **严重程度**: 中
   - **影响范围**: 长期记忆功能
   - **临时方案**: 二次刷新可消失
   - **修复计划**: v1.2.4

---

## 3. 性能测试

| 指标 | 目标 | 实际 | 状态 |
|------|------|------|------|
| Lighthouse Performance | >= 80 | 85 | ✅ |
| API 响应时间 | < 500ms | 420ms | ✅ |
| 页面加载时间 | < 3s | 2.8s | ✅ |

---

## 4. 总结

**测试结论**: ⚠️ 有轻微问题，可以上线

**发现问题**: 1 个中等 bug  
**修复计划**: 下一版本修复  
**上线建议**: 可以上线，监控长期记忆功能

**签字**: [your-name]  
**日期**: 2024-12-27
```

---

## 🛠️ 相关工具

- **Postman**: API 测试
- **Lighthouse**: 性能测试
- **Sentry**: 错误监控
- **Grafana**: 性能监控
- **curl**: 命令行 API 测试

---

## 📚 参考资源

- [Smoke Testing Best Practices](https://www.guru99.com/smoke-testing.html)
- [Production Testing Guide](https://martinfowler.com/articles/practical-test-pyramid.html)
- [Google Lighthouse](https://developers.google.com/web/tools/lighthouse)

---

**最后更新**: 2024-12-27

---
skill: performance-testing
description: 对系统进行性能和压力测试，确保能承受预期负载
priority: high
trigger:
  - "压力测试"
  - "性能测试"
  - "负载测试"
  - "performance test"
  - "stress test"
---

# 性能和压力测试 (Performance & Stress Testing)

## 🎯 目标

验证系统在不同负载下的表现：
- 正常负载下的响应时间
- 高并发下的稳定性
- 系统资源使用情况
- 性能瓶颈识别

---

## 📊 测试类型

### 1. 性能测试 (Performance Testing)
**目的**: 验证系统在预期负载下的性能指标
- 响应时间
- 吞吐量
- 资源使用率

### 2. 负载测试 (Load Testing)
**目的**: 验证系统在不同负载下的表现
- 10 用户
- 50 用户
- 100 用户

### 3. 压力测试 (Stress Testing)
**目的**: 找到系统的极限
- 逐步增加负载直到系统崩溃
- 识别瓶颈

### 4. 持久性测试 (Endurance Testing)
**目的**: 验证长时间运行的稳定性
- 持续运行 2-24 小时
- 检查内存泄漏

---

## ✅ 测试检查清单

### 阶段 1: 准备工作

#### 1.1 确定测试场景

**对于 Assistant 项目，关键场景：**

| 场景 | API 端点 | 预期 QPS | 响应时间 |
|------|---------|---------|---------|
| 用户登录 | POST /api/v1/user/login | 10 | < 500ms |
| 创建会话 | POST /api/v1/chat/sessions | 50 | < 300ms |
| 发送消息 | POST /api/v1/chat/sessions/:id/messages | 100 | < 2s |
| 查询记忆 | GET /api/v1/memories | 20 | < 500ms |
| 添加记忆 | POST /api/v1/memories | 10 | < 300ms |
| 知识库搜索 | GET /api/v1/knowledge/search | 30 | < 1s |

#### 1.2 准备测试环境

**环境配置：**
- [ ] 测试环境与生产环境配置一致
- [ ] 测试数据库有足够的测试数据
- [ ] 测试账号准备充足（100+ 账号）
- [ ] 监控工具已安装（Prometheus, Grafana）

**测试数据准备：**
```bash
# 创建测试用户
bash backend/scripts/create-test-users.sh 100

# 准备测试数据
bash backend/scripts/seed-test-data.sh
```

#### 1.3 安装测试工具

**推荐工具：**

**1. Apache Bench (ab)**
```bash
# macOS
brew install httpd

# Ubuntu
sudo apt-get install apache2-utils
```

**2. wrk**
```bash
# macOS
brew install wrk

# Ubuntu
sudo apt-get install wrk
```

**3. k6**
```bash
# macOS
brew install k6

# Ubuntu
snap install k6
```

**4. Vegeta**
```bash
go install github.com/tsenart/vegeta@latest
```

---

### 阶段 2: 基准性能测试

#### 2.1 单一 API 测试

**使用 Apache Bench:**
```bash
# 测试登录 API
# 100 个请求，10 个并发
ab -n 100 -c 10 \
  -p login.json \
  -T "application/json" \
  https://your-domain.com/api/v1/user/login

# login.json 内容:
# {"email":"test@example.com","password":"test123"}
```

**使用 wrk:**
```bash
# 测试查询记忆 API
# 10 秒，10 个并发连接，2 个线程
wrk -t2 -c10 -d10s \
  -H "Authorization: Bearer YOUR_TOKEN" \
  https://your-domain.com/api/v1/memories
```

**使用 curl + 计时:**
```bash
# 单次请求响应时间
for i in {1..10}; do
  curl -w "Time: %{time_total}s\n" -o /dev/null -s \
    -H "Authorization: Bearer YOUR_TOKEN" \
    https://your-domain.com/api/v1/memories
done
```

#### 2.2 分析结果

**关键指标：**
- **响应时间 (Response Time)**
  - 平均响应时间
  - 50th 百分位 (P50)
  - 95th 百分位 (P95)
  - 99th 百分位 (P99)

- **吞吐量 (Throughput)**
  - 每秒请求数 (RPS/QPS)
  - 每秒事务数 (TPS)

- **错误率 (Error Rate)**
  - HTTP 错误（4xx, 5xx）
  - 超时

**示例输出分析：**
```
Requests per second:    123.45 [#/sec]
Time per request:       8.100 [ms] (mean)
Time per request:       0.810 [ms] (mean, across all concurrent requests)

Percentage of requests served within a certain time (ms)
  50%      5
  66%      7
  75%      8
  80%      9
  90%     12
  95%     15
  98%     20
  99%     25
 100%     50 (longest request)
```

**判断标准：**
- ✅ P95 < 目标响应时间的 2 倍
- ✅ P99 < 目标响应时间的 3 倍
- ✅ 错误率 < 1%

---

### 阶段 3: 负载测试

#### 3.1 渐进式负载测试

**使用 k6 编写测试脚本：**

```javascript
// backend/tests/performance/load-test.js
import http from 'k6/http';
import { check, sleep } from 'k6';

export const options = {
  stages: [
    { duration: '2m', target: 10 },   // 2分钟内增加到10个用户
    { duration: '5m', target: 10 },   // 保持10个用户5分钟
    { duration: '2m', target: 50 },   // 2分钟内增加到50个用户
    { duration: '5m', target: 50 },   // 保持50个用户5分钟
    { duration: '2m', target: 100 },  // 2分钟内增加到100个用户
    { duration: '5m', target: 100 },  // 保持100个用户5分钟
    { duration: '2m', target: 0 },    // 2分钟内降到0
  ],
  thresholds: {
    http_req_duration: ['p(95)<500'], // 95%的请求应在500ms内完成
    http_req_failed: ['rate<0.01'],   // 错误率应低于1%
  },
};

const BASE_URL = 'https://your-domain.com/api/v1';

export default function () {
  // 1. 登录
  const loginRes = http.post(`${BASE_URL}/user/login`, JSON.stringify({
    email: 'test@example.com',
    password: 'test123',
  }), {
    headers: { 'Content-Type': 'application/json' },
  });

  check(loginRes, {
    'login status is 200': (r) => r.status === 200,
    'login has token': (r) => r.json('token') !== undefined,
  });

  const token = loginRes.json('token');
  const headers = {
    'Authorization': `Bearer ${token}`,
    'Content-Type': 'application/json',
  };

  sleep(1);

  // 2. 查询记忆列表
  const listRes = http.get(`${BASE_URL}/memories`, { headers });
  check(listRes, {
    'list status is 200': (r) => r.status === 200,
  });

  sleep(2);

  // 3. 创建会话
  const sessionRes = http.post(`${BASE_URL}/chat/sessions`, JSON.stringify({
    title: 'Test Session',
  }), { headers });

  check(sessionRes, {
    'session status is 201': (r) => r.status === 201,
  });

  sleep(1);
}
```

**运行测试：**
```bash
k6 run backend/tests/performance/load-test.js
```

**结果分析：**
```
     ✓ login status is 200
     ✓ login has token
     ✓ list status is 200
     ✓ session status is 201

     checks.........................: 100.00% ✓ 12000  ✗ 0
     data_received..................: 48 MB   160 kB/s
     data_sent......................: 12 MB   40 kB/s
     http_req_duration..............: avg=234ms p(95)=456ms
     http_req_failed................: 0.00%   ✓ 0      ✗ 12000
     http_reqs......................: 12000   40/s
     iteration_duration.............: avg=5.2s
     iterations.....................: 3000    10/s
```

#### 3.2 并发场景测试

**使用 Vegeta 进行并发攻击：**

```bash
# 创建目标文件 targets.txt
cat > targets.txt <<EOF
GET https://your-domain.com/api/v1/memories
Authorization: Bearer YOUR_TOKEN

POST https://your-domain.com/api/v1/memories
Authorization: Bearer YOUR_TOKEN
Content-Type: application/json
@body.json
EOF

# body.json
echo '{"content":"test","memory_type":"fact"}' > body.json

# 执行攻击测试
# 持续10秒，每秒100个请求
echo "GET https://your-domain.com/api/v1/health" | \
  vegeta attack -duration=10s -rate=100 | \
  vegeta report

# 或生成图表
echo "GET https://your-domain.com/api/v1/health" | \
  vegeta attack -duration=10s -rate=100 | \
  vegeta report -type=plot > plot.html
```

---

### 阶段 4: 压力测试

#### 4.1 极限负载测试

**目的**: 找到系统崩溃点

**使用 k6 spike测试：**

```javascript
// backend/tests/performance/stress-test.js
export const options = {
  stages: [
    { duration: '2m', target: 100 },   // 快速升至100用户
    { duration: '1m', target: 200 },   // 冲击到200用户
    { duration: '1m', target: 500 },   // 冲击到500用户
    { duration: '1m', target: 1000 },  // 冲击到1000用户
    { duration: '5m', target: 0 },     // 恢复
  ],
};

// ... 相同的测试脚本
```

**观察指标：**
- CPU 使用率
- 内存使用率
- 数据库连接数
- 响应时间变化
- 错误率

**崩溃信号：**
- ❌ HTTP 500 错误急剧增加
- ❌ 响应时间超过10秒
- ❌ CPU 持续100%
- ❌ 内存耗尽（OOM）
- ❌ 数据库连接池耗尽

#### 4.2 资源监控

**实时监控命令：**

```bash
# 监控后端服务 CPU/内存
kubectl top pod -l app=assistant-backend

# 或通过 SSH
ssh user@server "top -b -n 1 | grep assistant"

# 监控数据库
kubectl top pod -l app=postgresql

# 查看数据库连接数
psql -c "SELECT count(*) FROM pg_stat_activity;"
```

**使用 Prometheus 查询：**
```promql
# API 请求延迟
histogram_quantile(0.95, 
  rate(http_request_duration_seconds_bucket[5m])
)

# 错误率
rate(http_requests_total{status=~"5.."}[5m])
/ rate(http_requests_total[5m])

# CPU 使用率
rate(process_cpu_seconds_total[5m])

# 内存使用
process_resident_memory_bytes
```

---

### 阶段 5: 持久性测试

#### 5.1 长时间运行测试

**目的**: 检查内存泄漏、连接泄漏

**使用 k6 持久测试：**
```javascript
export const options = {
  stages: [
    { duration: '5m', target: 50 },    // 升到50用户
    { duration: '2h', target: 50 },    // 保持2小时
    { duration: '5m', target: 0 },     // 降下来
  ],
};
```

**监控重点：**
- **内存使用趋势**：应该稳定，不应持续增长
- **数据库连接**：应该稳定在连接池大小
- **goroutine 数量**：应该稳定，不应持续增长

**检查内存泄漏：**
```bash
# 获取 pprof 堆快照
curl http://localhost:6060/debug/pprof/heap > heap-before.pprof

# 运行1小时后再获取
curl http://localhost:6060/debug/pprof/heap > heap-after.pprof

# 对比差异
go tool pprof -base heap-before.pprof heap-after.pprof
```

---

## 📋 测试执行流程

### 1. 准备阶段（1天前）
```bash
# 安装测试工具
brew install wrk k6

# 准备测试环境
bash backend/scripts/setup-test-env.sh

# 创建测试数据
bash backend/scripts/seed-test-data.sh

# 验证监控工具
open http://grafana.your-domain.com
```

### 2. 执行阶段

**Day 1 上午：基准测试**
```bash
# 单一 API 测试
bash backend/tests/performance/run-baseline.sh
```

**Day 1 下午：负载测试**
```bash
# 渐进式负载
k6 run backend/tests/performance/load-test.js
```

**Day 2 上午：压力测试**
```bash
# 极限测试
k6 run backend/tests/performance/stress-test.js
```

**Day 2 下午：持久性测试**
```bash
# 2小时持久测试（后台运行）
nohup k6 run backend/tests/performance/endurance-test.js > endurance.log 2>&1 &
```

### 3. 分析阶段

**生成报告：**
```bash
# 汇总结果
bash backend/tests/performance/generate-report.sh
```

---

## 📊 性能基准

### 当前系统配置
- **后端**: 2 核 4GB (华为云 + 腾讯云)
- **数据库**: PostgreSQL 共享资源
- **Redis**: 共享资源

### 预期性能指标

| API 类型 | 目标 QPS | P95 响应时间 | P99 响应时间 |
|---------|---------|-------------|-------------|
| 健康检查 | 1000 | < 50ms | < 100ms |
| 用户登录 | 50 | < 300ms | < 500ms |
| 查询列表 | 100 | < 300ms | < 500ms |
| 创建资源 | 50 | < 500ms | < 1s |
| AI 对话 | 10 | < 3s | < 5s |
| 知识搜索 | 30 | < 1s | < 2s |

### 资源使用限制

| 资源 | 警戒线 | 上限 |
|------|--------|------|
| CPU | 70% | 90% |
| 内存 | 80% | 95% |
| 数据库连接 | 80% | 100% |
| 磁盘 I/O | 70% | 90% |

---

## 🚨 问题诊断

### 响应时间慢

**可能原因：**
1. 数据库查询慢
   - 检查慢查询日志
   - 添加索引

2. N+1 查询问题
   - 使用 JOIN 或预加载

3. 无缓存
   - 添加 Redis 缓存

4. 网络延迟
   - 检查网络带宽

**诊断命令：**
```bash
# 查看数据库慢查询
tail -f /var/log/postgresql/slow-queries.log

# 分析 SQL
EXPLAIN ANALYZE SELECT * FROM memories WHERE user_id = '...';

# 查看 Redis 命中率
redis-cli INFO stats | grep keyspace
```

### 高并发下崩溃

**可能原因：**
1. 数据库连接池耗尽
   - 增加连接池大小
   - 优化查询

2. 内存不足
   - 增加服务器内存
   - 优化内存使用

3. goroutine 泄漏
   - 检查未关闭的 channel
   - 检查 Context 使用

**诊断命令：**
```bash
# 查看 goroutine 数量
curl http://localhost:6060/debug/pprof/goroutine?debug=1

# 查看内存分配
go tool pprof http://localhost:6060/debug/pprof/heap

# 查看 CPU profile
go tool pprof http://localhost:6060/debug/pprof/profile?seconds=30
```

---

## 📝 测试报告模板

```markdown
# 性能测试报告

**项目**: Assistant  
**版本**: v1.2.3  
**测试日期**: 2024-12-27  
**测试人**: [your-name]

---

## 1. 测试环境

- **服务器**: 2核4GB (华为云Master + 腾讯云Worker)
- **数据库**: PostgreSQL 12
- **并发工具**: k6 v0.47
- **测试数据**: 1000 用户, 10000 记忆

---

## 2. 基准性能测试

| API | 并发数 | QPS | P50 | P95 | P99 | 错误率 |
|-----|--------|-----|-----|-----|-----|--------|
| 健康检查 | 10 | 245 | 15ms | 25ms | 35ms | 0% |
| 用户登录 | 10 | 42 | 180ms | 320ms | 450ms | 0% |
| 查询记忆 | 10 | 68 | 95ms | 210ms | 380ms | 0% |
| 创建记忆 | 10 | 55 | 110ms | 250ms | 420ms | 0% |

**结论**: ✅ 所有 API 满足性能指标

---

## 3. 负载测试

**测试场景**: 10 → 50 → 100 用户，持续20分钟

| 阶段 | 用户数 | 平均响应时间 | P95 | 错误率 | CPU | 内存 |
|------|--------|-------------|-----|--------|-----|------|
| 低负载 | 10 | 185ms | 350ms | 0% | 25% | 45% |
| 中负载 | 50 | 320ms | 680ms | 0.1% | 60% | 68% |
| 高负载 | 100 | 580ms | 1.2s | 2.3% | 85% | 82% |

**结论**: ⚠️ 100用户时开始出现瓶颈

---

## 4. 压力测试

**最大承载**: 150 并发用户  
**崩溃点**: 180 并发用户 (数据库连接池耗尽)

**瓶颈分析**:
1. 数据库连接池限制（max_connections=100）
2. 华为云 Master 内存不足（1.7GB）
3. 某些 API 存在 N+1 查询

---

## 5. 优化建议

### 紧急优化（本周）
1. 增加数据库连接池: 100 → 200
2. 修复 N+1 查询：memories 列表查询
3. 添加 Redis 缓存：用户信息

### 计划优化（下月）
1. 升级华为云 Master: 1.7GB → 4GB
2. 添加 CDN：静态资源
3. 数据库读写分离

---

## 6. 结论

**当前性能**: 可支持 50-80 并发用户  
**优化后预期**: 可支持 150-200 并发用户  
**长期目标**: 500+ 并发用户

**签字**: [your-name]  
**日期**: 2024-12-27
```

---

## 🛠️ 推荐工具

### 负载测试
- **k6**: 现代化负载测试工具（推荐）
- **wrk**: 轻量级 HTTP 基准测试
- **Apache Bench (ab)**: 简单易用
- **Vegeta**: Go 编写的 HTTP 负载工具

### 监控
- **Prometheus**: 指标收集
- **Grafana**: 可视化
- **pprof**: Go 性能分析

### 分析
- **go tool pprof**: CPU/内存分析
- **pgBadger**: PostgreSQL 日志分析

---

## 📚 参考资源

- [k6 Documentation](https://k6.io/docs/)
- [Performance Testing Guide](https://www.guru99.com/performance-testing.html)
- [Go Performance Tips](https://github.com/dgryski/go-perfbook)
- [Database Performance Tuning](https://use-the-index-luke.com/)

---

**最后更新**: 2024-12-27

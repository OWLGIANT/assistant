# Go 内存优化规范

依据：[Uber Go Style Guide - Performance](https://github.com/uber-go/guide/blob/master/style.md)、[Go 官方 GC Guide](https://go.dev/doc/gc-guide)、[geektutu 高性能 Go 编程](https://github.com/geektutu/high-performance-go)。

## 核心思想

Go 内存占用大的根源是**堆上的临时对象太多**：分配频繁导致 GC 压力上升；只进不出的引用就是泄漏。优化优先级：

> 能复用就复用（sync.Pool）→ 能预分配就预分配（make cap）→ 能流式就流式（不整体读入）→ 无泄漏（goroutine / 连接 / 缓存有界）

⚠️ 只对**高频路径**做优化。先用 pprof 看热点、`go build -gcflags='-m'` 看逃逸再动手；为 1% 收益牺牲可读性不值得。

---

## 一、减少堆分配（GC 压力的根源）

### 1. slice 预分配容量

```go
// ❌ 每次扩容都重新分配 + 拷贝
var results []Chunk
for _, q := range queries {
    results = append(results, q.Chunk)
}

// ✅ 已知大小时直接 make 出容量
results := make([]Chunk, 0, len(queries))
```

### 2. map 预分配容量

```go
m := make(map[string]int, len(items))
```

### 3. 循环拼接字符串用 strings.Builder

```go
// ❌ 字符串不可变，循环 + 每轮都新建字符串，O(n²)
s := ""
for _, p := range parts {
    s += p
}

// ✅
var b strings.Builder
for _, p := range parts {
    b.WriteString(p)
}
s := b.String()
```

### 4. 热点路径的数字/字符串转换不用 fmt

- `strconv.Itoa(n)` 代替 `fmt.Sprintf("%d", n)`（反射开销、分配多）
- 简单拼接优先 `a + "/" + b`，而非 `fmt.Sprintf("%s/%s", a, b)`

### 5. sync.Pool 复用高频临时对象

```go
var bufPool = sync.Pool{
    New: func() any { return new(bytes.Buffer) },
}

// 使用方
buf := bufPool.Get().(*bytes.Buffer)
defer func() {
    buf.Reset() // ← 必须 Reset，防止把大对象长期留在池里
    bufPool.Put(buf)
}()
```

- 适用：**每请求创建**的 `bytes.Buffer`、`[]byte` 缓冲、编解码器等高频临时对象
- 约束：入池对象必须能 Reset 回零值状态，**不能携带跨请求状态**（如引用请求数据的指针）

---

## 二、数据结构层面

### 6. struct 字段按大小降序排列（内存对齐）

Go 按 8 字节对齐，字段顺序不当产生填充浪费：

```go
// ❌ 24 字节（bool 后有 7 字节填充）
type Bad struct {
    Flag  bool
    Count int64
    Small bool
}

// ✅ 16 字节：大字段在前，小字段聚尾
type Good struct {
    Count int64
    Flag  bool
    Small bool
}
```

- 用 `unsafe.Sizeof` 验证；字段多的结构体收益明显

### 7. slice 元素用值类型而非指针

```go
// ❌ []*T 是 n 次独立堆分配 + n 个 8 字节指针
chunks := make([]*Chunk, 0, n)

// ✅ []T 一次连续分配，局部性更好
chunks := make([]Chunk, 0, n)
```

- 例外：需要 nil 区分「空值语义」、或需要原地共享修改时才用 `*T`

### 8. 不要让局部小对象逃逸到堆

- 小结构体不修改就值传递，不必指针传递
- 闭包/goroutine 捕获局部大对象会拉长其生命周期，需注意
- 排查：`go build -gcflags='-m' ./...`

---

## 三、流式处理，避免「整体读入」

### 9. 大响应体/大文件用流式，不用 `io.ReadAll`

```go
// ❌ 整个 body 进内存
data, _ := io.ReadAll(resp.Body)

// ✅ 逐行/逐块处理
reader := bufio.NewReader(resp.Body)
for {
    line, err := reader.ReadString('\n')
    if err != nil {
        break
    }
    // 逐块解析、逐块写出...
}
```

- 流式 API（如 SSE）、大文件、日志文件一律流式逐块处理

### 10. JSON 输出直写 writer，不 marshal 后再写

```go
// ❌ 先序列化成大 []byte 再写
data, _ := json.Marshal(v)
w.Write(data)

// ✅ 流式编码
json.NewEncoder(w).Encode(v)
```

### 11. HTTP 客户端：全局复用 + 必须关 body

```go
resp, err := client.Do(req)
if err != nil { ... }
defer resp.Body.Close()          // 哪怕不读 body 也要关
io.Copy(io.Discard, resp.Body)   // 复用连接须读完后再关
```

- `http.Client` / SDK 客户端在程序装配阶段建一个，全局复用（默认 Transport 自带连接池）
- 每请求 new 一个 client 是错误写法

---

## 四、防泄漏（内存只涨不降的原因）

### 12. goroutine 退出路径（见并发规范）

```go
// ✅ 监听 ctx / 同步信号
go func() {
    select {
    case <-ctx.Done():
        return
    case v := <-ch:
        ...
    }
}()
```

### 13. 循环里的 defer

```go
// ❌ N 次循环 = N 个资源持有到函数结束才释放
for _, f := range files {
    fp, _ := os.Open(f)
    defer fp.Close()
}

// ✅ 立即执行型 defer 包一层，或包装成 process(f) 函数
for _, f := range files {
    func() {
        fp, _ := os.Open(f)
        defer fp.Close()
        ...
    }()
}
```

### 14. 循环里的 time.After

```go
// ❌ 每轮循环新建 timer
for {
    select {
    case <-time.After(30 * time.Second):
    }
}

// ✅
ticker := time.NewTicker(30 * time.Second)
defer ticker.Stop()
for {
    select {
    case <-ticker.C:
    }
}
```

### 15. 大 slice / string 截取的隐性持有

```go
// ❌ tiny 与 huge 共享底层数组，百万条都在内存
tiny := huge[:3]

// ✅ 拷贝一份
tiny := append([]T(nil), huge[:3]...)
```

- 长生命周期容器里存大对象的**截取片段**时，都按此规则

### 16. 清空大 map / slice 的正确姿势

```go
m = nil                    // 整表不要了，让 GC 回收
m = make(map[K]V, n)       // 还要用：重建，不要逐个 delete（delete 不缩桶）

s = nil                    // 整个释放
s = s[:0]                  // 只清长度复用底层；元素是指针时要先逐个置 nil
```

- 元素是指针的**长生命周期** slice/map，槽位不用了要置 `nil`

### 17. 全局缓存必须有上限 + 过期

- 常驻内存的 map 型缓存必须做 LRU/TTL 淘汰
- 「只加不删的 map」按泄漏对待

---

## 五、运行时与部署

### 18. 容器化必须设 `GOMEMLIMIT`（Go 1.19+）

```yaml
# 容器/编排部署的环境变量
GOMEMLIMIT: 400MiB   # 软上限；接近时 GC 激进回收，避免容器 OOMKill
GOGC: 50             # 可选：用 CPU 换更低峰值内存
```

- 数值与容器 memory limit 匹配（建议 limit 的 ~70%–90%）
- 默认行为（GOGC=100）让堆翻倍增长才触发 GC，容器里容易被 cgroup kill

### 19. pprof 定位，不靠猜

```go
import _ "net/http/pprof"
// go tool pprof http://host:port/debug/pprof/heap                # inuse：什么在常驻
// go tool pprof -alloc_objects http://host:port/debug/pprof/heap # 累计分配：谁在制造 GC 压力
```

排查顺序：先 `heap`（inuse）找常驻大对象，再 `-alloc_objects` 找高频分配点。

---

## ⚠️ 与其他规范的交叉约束

- `sync.Pool` 的对象 `defer Reset` 回池，**不带状态跨请求**（见本文 §5）
- goroutine 退出路径是并发规范硬约定，本文仅从内存视角重申（见 `go-concurrency.md`）
- 清空容器、关闭资源不吞错误，close 失败需记录的不允许 `_ =` 静默（见 `go-error-handling.md`）
- 性能优化必须先有 benchmark/pprof 证据，清晰优先，不为 1% 收益牺牲可读性（见 `go-style-core.md`）

## 验证清单

改完热点路径后自查：

- [ ] 循环 `append` 的 slice 已预分配 cap；map 已预分配
- [ ] 字符串循环拼接已改 `strings.Builder`
- [ ] 大响应已流式解析，无裸 `io.ReadAll`
- [ ] `resp.Body` 已 `Close`；client 全局复用
- [ ] goroutine 有退出路径；循环内无 `defer` / `time.After`
- [ ] 全局缓存有 LRU/TTL 上限
- [ ] 容器部署已设置 `GOMEMLIMIT`
- [ ] 有 pprof/benchmark 数据支撑本次优化

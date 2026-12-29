package langgraph

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
)

// Snapshot 图执行的快照——"检查点"里存的最小单元。
//
//   - Node:  下一个待执行的节点名。恢复执行时会从这个节点重新开始
//   - State: 该节点执行前的全局 State
//
// Node == End 表示该线程的流程已经正常结束。
//
// 等价于 Python LangGraph 里 checkpointer 存的
// (thread_id, checkpoint) 二元组的核心内容。
type Snapshot struct {
	Node  string `json:"node"`  // 下一个待执行节点
	State State  `json:"state"` // 当时的全局状态
}

// Checkpointer 检查点存储器接口，等价于 LangGraph 的 Checkpointer。
//
// 为什么做成接口：LangGraph 有 MemorySaver / SqliteSaver / PostgresSaver，
// 这里同理——内置了一个线程安全的内存实现（MemoryCheckpointer），
// 生产环境可以实现一个基于 Postgres/Redis 的版本（项目已有 GORM + PG），
// 接口层不用改。
type Checkpointer interface {
	// Save 保存/覆盖某个线程的快照。
	// 每个线程同一时刻只有一份快照（覆盖语义），足够支撑
	// "暂停 → 人工介入 → 恢复" 的场景。
	Save(ctx context.Context, threadID string, snap *Snapshot) error

	// Load 读取某个线程的快照。线程不存在时返回 (nil, nil)。
	Load(ctx context.Context, threadID string) (*Snapshot, error)
}

// MemoryCheckpointer 基于内存 map 的检查点实现，
// 等价于 LangGraph 的 MemorySaver(InMemorySaver)。
//
// 适用场景：单进程、进程生命周期内的人工介入（审批等）、测试。
// 不适用：多副本部署（各副本内存不共享）、进程重启后恢复——
// 这些场景需要持久化实现（Postgres/Redis）。
type MemoryCheckpointer struct {
	mu sync.RWMutex
	m  map[string]*Snapshot
}

// NewMemoryCheckpointer 创建内存检查点存储器。
func NewMemoryCheckpointer() *MemoryCheckpointer {
	return &MemoryCheckpointer{m: make(map[string]*Snapshot)}
}

// Save 实现 Checkpointer 接口（深拷贝后存储，防止外部修改穿透）。
func (m *MemoryCheckpointer) Save(_ context.Context, threadID string, snap *Snapshot) error {
	if threadID == "" || snap == nil {
		return fmt.Errorf("langgraph: 检查点保存参数不能为空")
	}
	// 拷贝一份再存，避免后续 State 被修改影响快照
	cp := &Snapshot{Node: snap.Node, State: snap.State.Clone()}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.m[threadID] = cp
	return nil
}

// Load 实现 Checkpointer 接口。
func (m *MemoryCheckpointer) Load(_ context.Context, threadID string) (*Snapshot, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	snap, ok := m.m[threadID]
	if !ok {
		return nil, nil // 线程不存在不是错误，由调用方决定如何处理
	}
	return &Snapshot{Node: snap.Node, State: snap.State.Clone()}, nil
}

// threadIDKey 是 ctx 存线程 ID 的私有 key 类型。
// "线程"（thread）是 LangGraph 的术语：一次完整的多轮会话/一次流程
// 执行对应一个线程，其所有检查点都挂在这个 ID 下。
type threadIDKey struct{}

// WithThreadID 把线程 ID 放进 ctx。
//
// 编译时用 WithCheckpointer 附加了 Checkpointer 的话，
// Invoke/Stream 会从 ctx 里取线程 ID 决定是否真的存取检查点：
//
//		ctx = langgraph.WithThreadID(ctx, "order-12345")
//		runnable.Invoke(ctx, state)
//
//	  - 附加了 Checkpointer 且有线程 ID → 每步自动存快照
//	  - 没有线程 ID → 跳过检查点（普通执行，零开销）
func WithThreadID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, threadIDKey{}, id)
}

// threadIDFromContext 读取线程 ID，内部使用。
func threadIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(threadIDKey{}).(string)
	return id
}

// Resume 从检查点恢复执行。
//
// 使用流程（human-in-the-loop 的完整闭环）：
//
//	// 1. 编译时附加检查点
//	runnable, _ := g.Compile(langgraph.WithCheckpointer(langgraph.NewMemoryCheckpointer()))
//
//	// 2. 第一次执行：节点抛出 Interrupt，流程暂停
//	ctx := langgraph.WithThreadID(context.Background(), "thread-1")
//	_, err := runnable.Invoke(ctx, state)
//	var ie *langgraph.InterruptError
//	if !errors.As(err, &ie) {
//	    return // 正常结束，无需恢复
//	}
//	// ie.Value 是节点传出的"待审批信息"
//
//	// 3. 人工处理后：取快照，把结果写进 State，并 Save 存回
//	snap, _ := checkpointer.Load(ctx, "thread-1")
//	snap.State["approved"] = true
//	checkpointer.Save(ctx, "thread-1", snap) // 必须存回！
//
//	// 4. 恢复执行：从快照记录的节点重新跑，直到结束或再次中断
//	result, err := runnable.Resume(ctx, "thread-1")
//
// 恢复语义（与 LangGraph 一致）：中断发生时快照记录的是
// "该节点执行前"的状态，所以恢复时会从该节点重新执行一遍——
// 这保证了节点能拿到人工写入的新数据。
// 若线程已正常结束（Node == End），直接返回状态，不再执行。
func (r *Runnable) Resume(ctx context.Context, threadID string) (State, error) {
	if r.cp == nil {
		return nil, fmt.Errorf("langgraph: 调用 Resume 前必须在 Compile 时用 WithCheckpointer 附加检查点")
	}
	snap, err := r.cp.Load(ctx, threadID)
	if err != nil {
		return nil, fmt.Errorf("langgraph: 读取检查点失败: %w", err)
	}
	if snap == nil {
		return nil, fmt.Errorf("langgraph: 线程 %q 没有可恢复的检查点", threadID)
	}
	// 已结束的线程直接返回最终状态
	if snap.Node == End {
		return snap.State, nil
	}
	return r.RunFrom(ctx, snap.Node, snap.State)
}

// SnapshotToJSON 把快照序列化为 JSON。
//
// 用途：想把快照存到 Postgres/Redis 时，实现 Checkpointer 接口的
// Save 里可以调这个函数做序列化。
//
// 注意 JSON 的固有限制：数字统一变成 float64（GetInt 已做兼容）、
// chan/func 等类型无法序列化——State 里应只放可 JSON 化的数据
// （字符串、数字、切片、map、嵌套结构）。
func SnapshotToJSON(snap *Snapshot) ([]byte, error) {
	return json.Marshal(snap)
}

// SnapshotFromJSON 从 JSON 反序列化快照。
// 与 SnapshotToJSON 配对使用。
func SnapshotFromJSON(data []byte) (*Snapshot, error) {
	var snap Snapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, fmt.Errorf("langgraph: 快照反序列化失败: %w", err)
	}
	return &snap, nil
}

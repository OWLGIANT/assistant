// Package langgraph 提供一个迷你版的 "LangGraph"——用纯 Go 实现类似
// Python LangGraph / LangChain 的 Agent 编排能力。
//
// # 核心概念与 Python 的对应关系
//
//	Python LangGraph            →  本包
//	------------------------------------------
//	State (TypedDict)           →  State (map[string]any)          见 state.go
//	node（节点函数）             →  NodeFunc                        见 graph.go
//	add_edge（固定边）           →  Graph.AddEdge
//	add_conditional_edges       →  Graph.AddBranch（条件边/路由）
//	reducer（如 add_messages）   →  Graph.AddReducer + AppendReducer
//	recursion_limit             →  Graph.SetMaxSteps
//	checkpointer                →  Checkpointer（可选，见 checkpoint.go）
//	interrupt / human-in-loop   →  Interrupt 错误 + Runnable.Resume
//	astream（流式）             →  Runnable.Stream（见 stream.go）
//
// # 执行模型
//
// 整张图就是一个状态机循环：
//
//	入口节点 → 执行节点(返回 patch) → 合并进 State → 条件边/固定边决定下一节点
//	   ↑                                                        │
//	   └────────────────── 循环（如 ReAct：LLM ⇄ 工具）───────────┘
//	                                                            ↓ 到 End 结束
//
// # 典型用法（ReAct Agent）
//
//	g := langgraph.New()
//	g.SetEntry("agent")
//	g.AddNode("agent", agentNode)  // 调 LLM，返回增量更新
//	g.AddNode("tools", toolNode)   // 执行工具
//	g.AddEdge(langgraph.Entry, "agent")
//	g.AddBranch("agent", func(s langgraph.State) string {
//	    if len(s["toolCalls"].([]any)) > 0 {
//	        return "tools" // 需要工具 → 跳到工具节点
//	    }
//	    return langgraph.End // 没有工具调用 → 结束
//	})
//	g.AddEdge("tools", "agent") // 工具结果回到 agent，形成循环
//
//	runnable, err := g.Compile()
//	result, err := runnable.Invoke(ctx, langgraph.State{"input": "..."})
//
// 本包刻意保持零外部依赖、只依赖标准库，方便随时替换成
// CloudWeGo Eino 等完整框架而不影响业务层调用方式。
package langgraph

import (
	"context"
	"errors"
	"fmt"
)

// 特殊节点名。
const (
	// Entry 表示图的入口。可以用 Graph.SetEntry 设置入口，
	// 或直接 AddEdge(Entry, "firstNode")——两种写法等价。
	Entry = "__start__"

	// End 表示图的终点。条件边函数返回 End 即表示流程结束。
	// 它不是真实节点，不会出现在 Graph.AddNode 里。
	End = "__end__"
)

// NodeFunc 节点函数——图的最小执行单元。
//
// 约定（与 LangGraph 一致）：
//   - 入参 s：当前的全局 State（只读视角，不要原地修改它）
//   - 返回值：增量更新（patch）。只返回"这个节点改变了哪些 key"，
//     框架会按 reducer 规则把 patch 合并进全局 State。
//     返回 nil 表示节点不修改任何状态（比如纯日志节点）。
//   - 错误：返回错误会终止整张图的执行；
//     特殊地，返回 Interrupt 错误表示"暂停等待人工介入"。
type NodeFunc func(ctx context.Context, s State) (State, error)

// BranchFunc 条件边路由函数——决定某个节点执行完之后去哪里。
//
//   - 入参 s：该节点执行完、patch 已合并后的最新 State
//     （路由决策可以依赖节点刚写入的数据，比如 toolCalls）
//   - 返回值：下一个节点名；返回 End 表示结束；返回 "" 会被当作错误。
type BranchFunc func(s State) string

// Graph 图的构建器。收集节点/边/条件边/reducer 等静态定义，
// 调用 Compile 后生成可重复执行的 Runnable。
//
// Graph 本身不可执行——这个分离和 LangGraph 的
// "StateGraph 构建图 → compile() 得到可执行图" 是一样的，
// 好处是：定义可以复用，编译期做一次合法性校验。
type Graph struct {
	nodes    map[string]NodeFunc   // 节点名 → 节点函数
	edges    map[string]string     // 固定边：from → to
	branches map[string]BranchFunc // 条件边：from → 路由函数
	reducers map[string]Reducer    // State key 的合并策略
	entry    string                // 入口节点名
	maxSteps int                   // 最大执行步数，防无限循环
}

// New 创建一个空图。默认最大步数为 25（LangGraph 的 recursion_limit
// 默认值也是 25），可用 SetMaxSteps 调整。
func New() *Graph {
	return &Graph{
		nodes:    make(map[string]NodeFunc),
		edges:    make(map[string]string),
		branches: make(map[string]BranchFunc),
		reducers: make(map[string]Reducer),
		maxSteps: 25,
	}
}

// AddNode 注册一个节点。
//
//   - name: 节点唯一名，边和条件边都会引用这个名字
//   - fn:   节点函数（见 NodeFunc）
//
// 返回 g 自身以支持链式调用。
func (g *Graph) AddNode(name string, fn NodeFunc) *Graph {
	g.nodes[name] = fn
	return g
}

// AddEdge 注册固定边：from 执行完后总是去 to。
//
//   - to 可以是 End（表示执行完直接结束）
//   - from 可以是 Entry（表示入口；等价于 SetEntry(to)）
//
// 若同一个节点同时注册了固定边和条件边，条件边优先
// （和 LangGraph 的 conditional_edges 语义一致）。
func (g *Graph) AddEdge(from, to string) *Graph {
	if from == Entry {
		// AddEdge(Entry, "x") 是设置入口的语法糖
		g.entry = to
	}
	g.edges[from] = to
	return g
}

// AddBranch 注册条件边：from 执行完后，由路由函数决定下一个节点。
//
// 典型场景（ReAct）：
//
//	g.AddBranch("agent", func(s langgraph.State) string {
//	    if len(s["toolCalls"].([]any)) > 0 {
//	        return "tools"
//	    }
//	    return langgraph.End
//	})
//
// 路由函数返回的目标节点名不做静态校验（它是运行时决定的），
// 指向不存在的节点会在运行时报错。
func (g *Graph) AddBranch(from string, fn BranchFunc) *Graph {
	g.branches[from] = fn
	return g
}

// AddReducer 为某个 State key 注册合并策略（见 Reducer）。
//
// 最常见的是消息累积：
//
//	g.AddReducer("messages", langgraph.AppendReducer)
func (g *Graph) AddReducer(key string, r Reducer) *Graph {
	g.reducers[key] = r
	return g
}

// SetEntry 显式设置入口节点。
func (g *Graph) SetEntry(name string) *Graph {
	g.entry = name
	return g
}

// SetMaxSteps 设置最大执行步数。
//
// 为什么需要它：ReAct 这类带环的图，如果 LLM 一直要求调用工具，
// 循环永远不会退出。达到步数上限后 Invoke 会返回错误
// （LangGraph 的 GraphRecursionError 也是同样的处理）。
func (g *Graph) SetMaxSteps(n int) *Graph {
	g.maxSteps = n
	return g
}

// CompileOption 编译选项，用于给 Runnable 注入可选能力。
type CompileOption func(*Runnable)

// WithCheckpointer 为图附加检查点存储器。
//
// 附加后，每次执行节点前会把 {当前节点, 当前 State} 快照写入
// Checkpointer；这样即使中途 Interrupt（人工介入）或进程崩溃，
// 也能通过 Runnable.Resume 从最近的快照恢复继续执行。
func WithCheckpointer(cp Checkpointer) CompileOption {
	return func(r *Runnable) { r.cp = cp }
}

// Runnable 编译后的可执行图。它不可再修改，可以并发地被
// 多个 goroutine 同时 Invoke/Stream（所有字段在 Compile 后只读）。
type Runnable struct {
	nodes    map[string]NodeFunc
	edges    map[string]string
	branches map[string]BranchFunc
	reducers map[string]Reducer
	entry    string
	maxSteps int
	cp       Checkpointer // 可为 nil
}

// Compile 校验图的合法性并生成 Runnable。
//
// 静态校验项：
//   - 已设置入口，且入口节点真实存在
//   - 所有固定边的两端都指向存在的节点（或 Entry/End）
//   - 所有条件边的 from 是存在的节点
//
// 注意：条件边的"返回值"是运行时才决定的，无法静态校验，
// 指向不存在的节点会在执行时报错。
func (g *Graph) Compile(opts ...CompileOption) (*Runnable, error) {
	if g.entry == "" {
		return nil, errors.New("langgraph: 未设置入口节点，请调用 SetEntry 或 AddEdge(Entry, ...)")
	}
	if _, ok := g.nodes[g.entry]; !ok {
		return nil, fmt.Errorf("langgraph: 入口节点 %q 不存在", g.entry)
	}
	for from, to := range g.edges {
		if from != Entry {
			if _, ok := g.nodes[from]; !ok {
				return nil, fmt.Errorf("langgraph: 边的起点 %q 不是已注册节点", from)
			}
		}
		if to != End {
			if _, ok := g.nodes[to]; !ok {
				return nil, fmt.Errorf("langgraph: 边 %q→%q 的终点不是已注册节点", from, to)
			}
		}
	}
	for from := range g.branches {
		if _, ok := g.nodes[from]; !ok {
			return nil, fmt.Errorf("langgraph: 条件边的起点 %q 不是已注册节点", from)
		}
	}
	if g.maxSteps <= 0 {
		return nil, errors.New("langgraph: maxSteps 必须大于 0")
	}

	r := &Runnable{
		nodes:    make(map[string]NodeFunc, len(g.nodes)),
		edges:    make(map[string]string, len(g.edges)),
		branches: make(map[string]BranchFunc, len(g.branches)),
		reducers: make(map[string]Reducer, len(g.reducers)),
		entry:    g.entry,
		maxSteps: g.maxSteps,
	}
	for k, v := range g.nodes {
		r.nodes[k] = v
	}
	for k, v := range g.edges {
		r.edges[k] = v
	}
	for k, v := range g.branches {
		r.branches[k] = v
	}
	for k, v := range g.reducers {
		r.reducers[k] = v
	}
	for _, opt := range opts {
		opt(r)
	}
	return r, nil
}

// Invoke 从入口开始同步执行整张图，阻塞直到走到 End 或出错。
//
//   - s: 初始 State
//   - 返回：流程结束时合并后的完整 State；中断/出错时返回当时的 State
//
// 如果编译时附加了 Checkpointer 且 ctx 中带有线程 ID
// （见 WithThreadID），执行过程会自动保存快照，供 Resume 恢复。
func (r *Runnable) Invoke(ctx context.Context, s State) (State, error) {
	return r.execute(ctx, "", s, nil)
}

// RunFrom 从指定节点开始执行。
//
// 正常业务不需要调用它——它是 Resume（检查点恢复）的底层原语：
// 从某个中间节点继续跑完剩余流程。
//   - node: 起始节点名（不能是 Entry 或 End）
//   - s:    该节点执行前的 State
func (r *Runnable) RunFrom(ctx context.Context, node string, s State) (State, error) {
	if node == Entry || node == End {
		return s, fmt.Errorf("langgraph: RunFrom 的起点不能是特殊节点 %q", node)
	}
	if _, ok := r.nodes[node]; !ok {
		return s, fmt.Errorf("langgraph: 节点 %q 不存在", node)
	}
	return r.execute(ctx, node, s, nil)
}

// InterruptError 由节点函数返回，表示"流程在此暂停"，
// 等价于 LangGraph 的 interrupt()。
//
// 典型场景——人工审批（human-in-the-loop）：
//
//	approveNode := func(ctx context.Context, s langgraph.State) (langgraph.State, error) {
//	    if !s.GetBool("approved") {
//	        // 第一次执行：抛出中断，把"待审批信息"带给调用方
//	        return nil, langgraph.Interrupt("请审批该操作")
//	    }
//	    // 恢复后第二次执行：approved 已被人工写入 state
//	    return langgraph.State{"log": "已审批"}, nil
//	}
//
// 调用方捕获到 *InterruptError 后，可以把审批结果写进检查点里的
// State，再用 Runnable.Resume 继续执行。
// Value 会随错误一起抛给调用方，用来传递"为什么中断"的信息。
type InterruptError struct {
	Value any
}

func (e *InterruptError) Error() string {
	return fmt.Sprintf("langgraph: 流程中断: %v", e.Value)
}

// Interrupt 构造一个中断错误（等价于 Python 的 interrupt(value)）。
func Interrupt(value any) *InterruptError {
	return &InterruptError{Value: value}
}

// next 计算"当前节点执行完后下一个去哪"。
//
// 优先级：条件边 > 固定边。返回 "" 表示既没有条件边也没有出边，
// 上层会报错（除了 End 之外每个节点都必须有去路）。
func (r *Runnable) next(cur string, s State) string {
	if b, ok := r.branches[cur]; ok {
		return b(s)
	}
	return r.edges[cur]
}

// execute 执行引擎本体，Invoke/Stream/Resume 共用同一条主循环。
//
//   - startNode: 起始节点；传 "" 表示从入口开始
//   - emit:      事件回调（Stream 时传，Invoke 时为 nil）。
//     所有节点生命周期事件、自定义事件都从这里发出
//
// 主循环每一步做 5 件事：
//  1. 检查 ctx 取消 / 步数上限（防无限循环）
//  2. 找到节点函数，执行前保存检查点快照（若启用）
//  3. 执行节点，拿到 patch
//  4. 把 patch 按 reducer 规则合并进全局 State
//  5. 用条件边/固定边算出下一个节点，回到 1
//
// 中断语义：节点返回 Interrupt 时，若它同时返回了 patch，
// patch 仍会被合并（等价于 LangGraph "interrupt 之前写入的值会提交"），
// 然后整个流程带着已合并的 State 停下来。
func (r *Runnable) execute(ctx context.Context, startNode string, s State, emit func(Event)) (State, error) {
	cur := startNode
	if cur == "" {
		cur = r.entry
	}

	for step := 0; step < r.maxSteps; step++ {
		// 0. 响应取消：调用方 ctx 被 cancel 时尽快退出
		if err := ctx.Err(); err != nil {
			return s, err
		}

		// 1. 取节点函数
		node, ok := r.nodes[cur]
		if !ok {
			return s, fmt.Errorf("langgraph: 节点 %q 不存在（检查条件边的返回值）", cur)
		}

		// 2. 执行前保存检查点：
		//    记录的是"即将执行 cur 时的 State"，因此恢复时会
		//    从 cur 重新执行一遍——这正是人工补充信息后
		//    节点能拿到新数据的机制。
		if r.cp != nil {
			if tid := threadIDFromContext(ctx); tid != "" {
				if err := r.cp.Save(ctx, tid, &Snapshot{Node: cur, State: s.Clone()}); err != nil {
					return s, fmt.Errorf("langgraph: 保存检查点失败: %w", err)
				}
			}
		}

		emitEvent(Event{Type: EventNodeStart, Node: cur}, emit)

		// 3. 执行节点；把事件写入器放进 ctx，
		//    节点内部可用 WriterFromContext(ctx) 发自定义事件（如 token 流）
		patch, err := node(withWriter(ctx, cur, emit), s)

		// 4. 处理错误：Interrupt 是"正常暂停"，其余错误终止流程
		if err != nil {
			var ie *InterruptError
			if errors.As(err, &ie) {
				// 中断前节点已返回的部分 patch 依然合并提交
				if patch != nil {
					s = merge(s, patch, r.reducers)
				}
				// 用"合并后"的状态重新保存检查点（覆盖执行前的旧快照）。
				// Node 仍记录为 cur：恢复时会重新执行该节点，
				// 而此时 State 里已带上中断前写入的数据——
				// 这与 LangGraph "interrupt 前的写入会被提交" 的语义一致。
				if r.cp != nil {
					if tid := threadIDFromContext(ctx); tid != "" {
						_ = r.cp.Save(ctx, tid, &Snapshot{Node: cur, State: s.Clone()})
					}
				}
				emitEvent(Event{Type: EventInterrupt, Node: cur, State: s.Clone(), Data: ie.Value}, emit)
				return s, err
			}
			emitEvent(Event{Type: EventError, Node: cur, Data: err}, emit)
			return s, fmt.Errorf("langgraph: 节点 %q 执行失败: %w", cur, err)
		}

		// 5. 合并 patch → 得到新的全局 State
		if patch != nil {
			s = merge(s, patch, r.reducers)
		}

		emitEvent(Event{Type: EventNodeEnd, Node: cur, State: s.Clone()}, emit)

		// 6. 决定下一跳
		next := r.next(cur, s)
		if next == End {
			// 正常结束：记录最终快照（Node=End 表示该线程已完成），
			// 之后对同一线程调 Resume 会直接返回，不会重复执行。
			if r.cp != nil {
				if tid := threadIDFromContext(ctx); tid != "" {
					_ = r.cp.Save(ctx, tid, &Snapshot{Node: End, State: s.Clone()})
				}
			}
			return s, nil
		}
		if next == "" {
			return s, fmt.Errorf("langgraph: 节点 %q 没有出边或条件边，流程无法继续", cur)
		}
		cur = next
	}

	return s, fmt.Errorf("langgraph: 执行超过最大步数 %d，图可能存在无限循环（SetMaxSteps 调大或检查条件边）", r.maxSteps)
}

// emitEvent 安全地发出事件；Invoke 场景 emit 为 nil，直接跳过。
func emitEvent(ev Event, emit func(Event)) {
	if emit != nil {
		emit(ev)
	}
}

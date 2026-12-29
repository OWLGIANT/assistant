package langgraph

import "context"

// EventType 事件类型，用于 Stream 流式输出。
type EventType string

const (
	// EventNodeStart 某个节点即将开始执行。
	EventNodeStart EventType = "node_start"

	// EventNodeEnd 某个节点执行完毕，Event.State 是合并 patch 后的全局 State。
	// 前端/调用方可以在每个节点结束后拿到"最新状态"做渲染。
	EventNodeEnd EventType = "node_end"

	// EventInterrupt 流程因 Interrupt 暂停。Event.Data 是 Interrupt 携带的值。
	EventInterrupt EventType = "interrupt"

	// EventError 流程因错误终止。Event.Data 是 error。
	EventError EventType = "error"

	// EventCustom 节点内部通过 Writer 发出的自定义事件。
	// 典型用途：LLM 的增量 token（流式回答）、工具执行的进度等。
	EventCustom EventType = "custom"
)

// Event 流式输出的单条事件。
//
// 与 Python LangGraph 的 astream_events 对应：
//   - EventNodeStart / EventNodeEnd ≈ on_chain_start / on_chain_end
//   - EventCustom                   ≈ on_chat_model_stream（自定义扩展）
type Event struct {
	Type  EventType // 事件类型
	Node  string    // 产生事件的节点名（Custom 事件由框架自动填好）
	State State     // 仅 NodeEnd / Interrupt 时携带：当时的全局 State 快照
	Data  any       // 事件负载：Custom 是节点写入的内容；Error 是 error
}

// Writer 节点向流式通道写入自定义事件的句柄。
//
// 用法（在节点函数内部）：
//
//	func chatNode(ctx context.Context, s langgraph.State) (langgraph.State, error) {
//	    w := langgraph.WriterFromContext(ctx)
//	    for _, token := range llmStream() {
//	        w.Write(token) // Invoke 模式下 w 为 nil，Write 是空操作，不会 panic
//	    }
//	    return langgraph.State{"answer": fullText}, nil
//	}
//
// 这样同一段节点代码在 Invoke（不需要流）和 Stream（需要流）
// 两种模式下都能直接复用。
type Writer struct {
	node string      // 所属节点名，发出事件时自动填进 Event.Node
	emit func(Event) // 底层事件回调；Invoke 模式下为 nil
}

// Write 发送一条自定义事件（Event.Type = EventCustom，Data = data）。
// 接收者为 nil（Invoke 模式或未从 ctx 取到 Writer）时是安全的空操作。
func (w *Writer) Write(data any) {
	if w == nil || w.emit == nil {
		return
	}
	w.emit(Event{Type: EventCustom, Node: w.node, Data: data})
}

// WriterFromContext 从节点函数的 ctx 中取出 Writer。
//
// 注意：只有节点函数拿到的 ctx 里才有 Writer（execute 内部注入），
// 在 Invoke 的调用方 ctx 上取会得到 nil——这是刻意的设计，
// 防止图外的代码伪造节点事件。
func WriterFromContext(ctx context.Context) *Writer {
	w, _ := ctx.Value(writerKey{}).(*Writer)
	return w
}

// writerKey 是 ctx 存 Writer 的私有 key 类型。
// 用独立的空 struct 而不是字符串，避免与其他包的 ctx key 冲突。
type writerKey struct{}

// withWriter 在执行节点前把 Writer 注入 ctx。
// 闭包里补上 Node 字段，节点内部就不用关心这些元信息。
func withWriter(ctx context.Context, node string, emit func(Event)) context.Context {
	return context.WithValue(ctx, writerKey{}, &Writer{
		node: node,
		emit: emit,
	})
}

// Stream 流式执行整张图，返回一个事件通道。
//
// 与 Invoke 的区别：Invoke 是"跑完一次性给结果"，
// Stream 会把过程中的每个事件（节点开始/结束、自定义 token、中断、错误）
// 实时推到返回的 channel 里，通道关闭即流程结束。
//
// 使用模式：
//
//	events, err := runnable.Stream(ctx, langgraph.State{"input": "..."})
//	for ev := range events {
//	    switch ev.Type {
//	    case langgraph.EventCustom:
//	        fmt.Print(ev.Data) // 实时打印 LLM token
//	    case langgraph.EventNodeEnd:
//	        // ev.State 是当前全局状态，可用于渲染中间结果
//	    case langgraph.EventInterrupt:
//	        // 流程暂停，ev.Data 是 Interrupt 携带的值
//	    case langgraph.EventError:
//	        log.Printf("出错: %v", ev.Data)
//	    }
//	}
//
// 实现说明：主循环在独立 goroutine 里跑，通过缓冲为 16 的
// channel 推事件；消费方必须持续读取（for range），否则生产端会阻塞。
// 错误不会以 Go error 的形式返回（channel 模式拿不到第二个返回值），
// 统一封装成 EventError / EventInterrupt 事件。
func (r *Runnable) Stream(ctx context.Context, s State) (<-chan Event, error) {
	ch := make(chan Event, 16)

	go func() {
		defer close(ch)
		// execute 的 emit 回调直接往 channel 写。
		// 消费方通过 for range 消费；若消费方提前退出且不再读取，
		// 这里会阻塞——因此调用方应读完通道或取消 ctx
		// （execute 每步开头会检查 ctx.Err()）。
		_, _ = r.execute(ctx, "", s, func(ev Event) {
			ch <- ev
		})
	}()

	return ch, nil
}

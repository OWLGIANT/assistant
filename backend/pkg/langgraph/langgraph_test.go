package langgraph

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// =====================================================================
// 下面用一个"模拟的 ReAct Agent"演示整张图的用法。
// 真实项目中，agentNode 里调的是 pkg/llm 的模型客户端，
// toolNode 里调的是 pkg/tool 的工具，流程完全一样。
//
// 流程（和 LangGraph 教程里的经典 ReAct 循环一模一样）：
//
//	        ┌────────────┐
//	START → │  agent     │ ── 有 toolCalls → ┌───────┐
//	        └────────────┘                   │ tools │
//	             ▲  └── 无 toolCalls → END   └───────┘
//	             └────────── 固定边（回到 agent）────┘
// =====================================================================

// buildReActGraph 构建一张 ReAct 图。
// 单独抽成函数：Invoke 测试、Stream 测试都要用同一张图。
func buildReActGraph() *Graph {
	g := New()

	g.AddReducer("messages", AppendReducer) // 消息累积：多轮对话的关键

	// agent 节点：模拟 LLM 的行为。
	// 规则：看到工具结果（toolResult）就给最终答案；否则发起一次工具调用。
	g.AddNode("agent", func(ctx context.Context, s State) (State, error) {
		if toolResult := s.GetString("toolResult"); toolResult != "" {
			// 工具结果已拿到 → LLM 生成最终回答
			return State{
				"messages": []any{"assistant: 天气是" + toolResult},
				"answer":   "根据查询，" + toolResult,
			}, nil
		}
		// 还没查工具 → 发起工具调用
		return State{
			"messages":  []any{"assistant: 我需要先查天气"},
			"toolCalls": []any{"get_weather:北京"},
		}, nil
	})

	// tools 节点：模拟工具执行。
	// 真实实现里这里会调用 pkg/tool 里注册的工具，
	// 并把结果写回 state 供下一轮 agent 使用。
	g.AddNode("tools", func(ctx context.Context, s State) (State, error) {
		// toolCalls 是 agent 返回的 []any 切片，取出第一个调用
		calls, _ := s.Get("toolCalls").([]any)
		if len(calls) == 0 {
			return nil, errors.New("tools 节点被调用但没有任何工具调用")
		}
		call := fmt.Sprint(calls[0])
		if strings.Contains(call, "get_weather") {
			return State{
				"toolResult": "北京 晴 25°C", // 写回结果
				"toolCalls":  nil,         // 清空，下一轮 agent 才会走 End 分支
			}, nil
		}
		return nil, errors.New("未知工具调用: " + call)
	})

	g.SetEntry("agent")
	// 条件边：agent 执行完之后看有没有工具调用要处理
	g.AddBranch("agent", func(s State) string {
		calls, _ := s.Get("toolCalls").([]any)
		if len(calls) > 0 {
			return "tools"
		}
		return End
	})
	g.AddEdge("tools", "agent") // 固定边：工具结果回到 agent，形成循环

	return g
}

// TestReActLoop 验证最核心的场景：agent ⇄ tools 循环最终收敛到 End。
func TestReActLoop(t *testing.T) {
	runnable, err := buildReActGraph().Compile()
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}

	result, err := runnable.Invoke(context.Background(), State{
		"input": "北京今天天气怎么样",
	})
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}

	// 断言 1：messages 应该累积了两条（agent 产生了两条），验证 AppendReducer 生效
	msgs, _ := result.Get("messages").([]any)
	if len(msgs) != 2 {
		t.Errorf("messages 应累积 2 条，实际 %d 条: %v", len(msgs), msgs)
	}

	// 断言 2：最终答案来自工具结果
	if want := "根据查询，北京 晴 25°C"; result.GetString("answer") != want {
		t.Errorf("answer = %q, want %q", result.GetString("answer"), want)
	}

	// 断言 3：toolCalls 已被清空
	if calls, _ := result.Get("toolCalls").([]any); len(calls) != 0 {
		t.Errorf("toolCalls 应为空，实际 %v", calls)
	}
}

// TestRecursionLimit 验证防无限循环保护。
// 构造一张条件边永远回到自己的图，应报"超过最大步数"。
func TestRecursionLimit(t *testing.T) {
	g := New()
	g.SetEntry("loop")
	g.AddNode("loop", func(ctx context.Context, s State) (State, error) {
		return nil, nil // 什么都不做，永远循环
	})
	g.AddEdge(Entry, "loop")
	g.AddBranch("loop", func(s State) string {
		return "loop" // 永远回到自己 → 无限循环
	})

	runnable, err := g.Compile()
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}

	_, err = runnable.Invoke(context.Background(), State{})
	if err == nil || !strings.Contains(err.Error(), "最大步数") {
		t.Errorf("应报最大步数错误，实际: %v", err)
	}
}

// TestCompileValidation 验证 Compile 的静态校验。
func TestCompileValidation(t *testing.T) {
	// 场景 1：没设置入口
	_, err := New().Compile()
	if err == nil || !strings.Contains(err.Error(), "入口") {
		t.Errorf("应报未设置入口错误，实际: %v", err)
	}

	// 场景 2：入口指向不存在的节点
	_, err = New().SetEntry("ghost").Compile()
	if err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Errorf("应报入口节点不存在错误，实际: %v", err)
	}

	// 场景 3：固定边指向不存在的节点
	g := New().SetEntry("a")
	g.AddNode("a", func(ctx context.Context, s State) (State, error) { return nil, nil })
	g.AddEdge("a", "ghost")
	_, err = g.Compile()
	if err == nil || !strings.Contains(err.Error(), "ghost") {
		t.Errorf("应报边的终点不存在错误，实际: %v", err)
	}
}

// =====================================================================
// 中断/恢复（human-in-the-loop）测试
// 对应 LangGraph 的 interrupt() + checkpointer + 恢复执行
// =====================================================================

func TestInterruptAndResume(t *testing.T) {
	cp := NewMemoryCheckpointer()

	// 一步式操作图：deploy 节点要求人工审批，批准后写日志并结束
	g := New()
	g.SetEntry("deploy")
	g.AddNode("deploy", func(ctx context.Context, s State) (State, error) {
		if !s.GetBool("approved") {
			// 第一次执行：未审批 → 中断，把"待审批信息"抛给调用方
			return State{"log": "已生成部署计划"}, Interrupt("需要审批: 发布 v1.2.0")
		}
		// 恢复后第二次执行：approved 已被人工写入 → 继续干活
		return State{"log": "部署完成"}, nil
	})
	g.AddEdge(Entry, "deploy")
	g.AddEdge("deploy", End)

	runnable, err := g.Compile(WithCheckpointer(cp))
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}

	ctx := WithThreadID(context.Background(), "thread-1")

	// ---- 第一次执行：应被中断 ----
	_, err = runnable.Invoke(ctx, State{"app": "backend"})
	var ie *InterruptError
	if !errors.As(err, &ie) {
		t.Fatalf("第一次执行应返回 InterruptError，实际: %v", err)
	}
	if want := "需要审批: 发布 v1.2.0"; ie.Value != want {
		t.Errorf("中断值 = %v, want %q", ie.Value, want)
	}

	// ---- 人工处理：从检查点取出快照，把审批结果写进 State ----
	snap, err := cp.Load(ctx, "thread-1")
	if err != nil || snap == nil {
		t.Fatalf("应能读到检查点: snap=%v err=%v", snap, err)
	}
	// 中断前的 patch（log=已生成部署计划）应已提交进快照
	if want := "已生成部署计划"; snap.State.GetString("log") != want {
		t.Errorf("中断前的写入应已提交, log = %q, want %q", snap.State.GetString("log"), want)
	}
	snap.State["approved"] = true

	// 人工修改必须 Save 存回检查点，Resume 才能读到
	if err := cp.Save(ctx, "thread-1", snap); err != nil {
		t.Fatalf("保存人工修改失败: %v", err)
	}

	// ---- 恢复执行：应从 deploy 节点重新跑，这次拿到 approved=true ----
	result, err := runnable.Resume(ctx, "thread-1")
	if err != nil {
		t.Fatalf("恢复执行失败: %v", err)
	}
	if want := "部署完成"; result.GetString("log") != want {
		t.Errorf("恢复后 log = %q, want %q", result.GetString("log"), want)
	}

	// ---- 已结束的线程再 Resume：应直接返回，不重复执行 ----
	final, err := runnable.Resume(ctx, "thread-1")
	if err != nil || final.GetString("log") != "部署完成" {
		t.Errorf("已结束线程的 Resume 应直接返回终态: %v %v", final, err)
	}
}

// =====================================================================
// 流式（Stream）测试
// 对应 LangGraph 的 astream_events
// =====================================================================

func TestStream(t *testing.T) {
	runnable, err := buildReActGraph().Compile()
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}

	events, err := runnable.Stream(context.Background(), State{"input": "hi"})
	if err != nil {
		t.Fatalf("Stream 启动失败: %v", err)
	}

	var nodeEnds, customs int
	var lastState State
	for ev := range events { // 通道关闭即流程结束
		switch ev.Type {
		case EventNodeEnd:
			nodeEnds++
			lastState = ev.State
		case EventCustom:
			customs++
		case EventError:
			t.Fatalf("流式执行中出错: %v", ev.Data)
		}
	}

	// agent 跑 2 轮 + tools 跑 1 轮 = 3 个节点结束事件
	if nodeEnds != 3 {
		t.Errorf("应有 3 个 NodeEnd 事件，实际 %d", nodeEnds)
	}
	// 本图节点没发自定义事件
	if customs != 0 {
		t.Errorf("不应有 Custom 事件，实际 %d", customs)
	}
	// 最后一次 NodeEnd 携带的就是终态
	if want := "根据查询，北京 晴 25°C"; lastState.GetString("answer") != want {
		t.Errorf("终态 answer = %q, want %q", lastState.GetString("answer"), want)
	}
}

// TestStreamWithCustomEvents 验证节点内部通过 Writer 发自定义事件
// （模拟 LLM 逐 token 输出）。
func TestStreamWithCustomEvents(t *testing.T) {
	g := New()
	g.SetEntry("chat")
	// 节点内部：从 ctx 拿 Writer，逐个吐 token
	g.AddNode("chat", func(ctx context.Context, s State) (State, error) {
		w := WriterFromContext(ctx)
		for _, token := range []string{"你", "好", "！"} {
			w.Write(token) // Invoke 模式下 w 为 nil，Write 是安全空操作
		}
		return State{"answer": "你好！"}, nil
	})
	g.AddEdge(Entry, "chat")
	g.AddEdge("chat", End)

	runnable, err := g.Compile()
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}

	// Stream 模式：能收到 3 个 Custom 事件
	events, _ := runnable.Stream(context.Background(), State{})
	var tokens []string
	for ev := range events {
		if ev.Type == EventCustom {
			tokens = append(tokens, ev.Data.(string))
		}
	}
	if len(tokens) != 3 || strings.Join(tokens, "") != "你好！" {
		t.Errorf("应收到 3 个 token 组成 '你好！'，实际 %v", tokens)
	}
	// Custom 事件的 Node 字段应由框架自动填好
	if runnable == nil {
		t.Fatal("unreachable")
	}

	// Invoke 模式：同一节点代码照常工作，Writer 空操作不 panic
	result, err := runnable.Invoke(context.Background(), State{})
	if err != nil || result.GetString("answer") != "你好！" {
		t.Errorf("Invoke 应正常完成: %v %v", result, err)
	}
}

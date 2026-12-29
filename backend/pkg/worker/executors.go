package worker

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/tool"
)

// CodeTaskExecutor 统一代码任务执行器：
// 按任务的 Runtime 字段路由到 Docker 沙箱或 K8s Job，执行大模型生成的代码。
type CodeTaskExecutor struct {
	store *store.Store
}

// NewCodeTaskExecutor 创建代码任务执行器
func NewCodeTaskExecutor(store *store.Store) *CodeTaskExecutor {
	return &CodeTaskExecutor{store: store}
}

// Execute 执行代码任务
func (e *CodeTaskExecutor) Execute(ctx context.Context, task *models.BackgroundTask) error {
	// 更新进度：准备执行
	e.store.UpdateTaskProgress(task.ID, 10, "准备执行环境...")

	opts := tool.CodeRunOptions{
		TaskID:         task.ID,
		Code:           task.Code,
		Image:          task.Image,
		MemoryGB:       task.MemoryGB,
		CPU:            task.CPU,
		TimeoutMinutes: task.TimeoutMinutes,
	}
	if opts.MemoryGB <= 0 {
		opts.MemoryGB = 1
	}
	if opts.CPU <= 0 {
		opts.CPU = 1
	}
	if opts.TimeoutMinutes <= 0 {
		opts.TimeoutMinutes = 30
	}

	// 更新进度：执行中
	e.store.UpdateTaskProgress(task.ID, 50, fmt.Sprintf("在 %s 环境中执行...", task.Runtime))

	// 按运行时路由
	var result map[string]interface{}
	switch task.Runtime {
	case models.RuntimeK3s:
		r := tool.RunUserCodeInK3s(ctx, opts)
		result = k3sResultToMap(r)
	default:
		r := tool.RunUserCodeInDocker(ctx, opts)
		result = sandboxResultToMap(r)
	}

	// 追加日志
	if stdout, ok := result["stdout_tail"].(string); ok && stdout != "" {
		e.store.AppendTaskLogs(task.ID, fmt.Sprintf("[STDOUT]\n%s", stdout))
	}
	if stderr, ok := result["stderr_tail"].(string); ok && stderr != "" {
		e.store.AppendTaskLogs(task.ID, fmt.Sprintf("[STDERR]\n%s", stderr))
	}
	if detail, ok := result["detail"].(string); ok && detail != "" {
		e.store.AppendTaskLogs(task.ID, fmt.Sprintf("[DETAIL]\n%s", detail))
	}

	// 保存输出结果
	task.Output = result
	e.store.UpdateTask(task.ID, map[string]interface{}{"output": result})

	// 判断是否成功
	status, _ := result["status"].(string)
	exitCode := 0
	if ec, ok := result["exit_code"].(float64); ok {
		exitCode = int(ec)
	}

	switch {
	case status == "completed" && exitCode == 0:
		e.store.UpdateTaskProgress(task.ID, 100, "执行完成")
		return nil
	case status == "timed_out":
		return fmt.Errorf("执行超时（限时 %d 分钟）", opts.TimeoutMinutes)
	case status == "docker_unavailable" || status == "k3s_unavailable" || status == "disabled":
		return fmt.Errorf("执行环境不可用: %s", result["detail"])
	default:
		return fmt.Errorf("代码执行失败: exit_code=%d, 详情见日志", exitCode)
	}
}

// sandboxResultToMap 把沙箱执行结果转为任务输出。
func sandboxResultToMap(r tool.SandboxRunStatus) map[string]interface{} {
	b, _ := json.Marshal(r)
	var m map[string]interface{}
	_ = json.Unmarshal(b, &m)
	return m
}

// k3sResultToMap 把 K3s 执行结果转为任务输出。
func k3sResultToMap(r tool.K3sRunStatus) map[string]interface{} {
	b, _ := json.Marshal(r)
	var m map[string]interface{}
	_ = json.Unmarshal(b, &m)
	return m
}

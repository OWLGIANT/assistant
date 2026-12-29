// Package tool 代码任务执行入口：把大模型生成的 Python 代码
// 写入任务专属目录，然后在隔离环境（Docker 沙箱或 K8s Job）中执行。
package tool

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// CodeRunOptions 一次代码任务的执行参数。
type CodeRunOptions struct {
	TaskID         string // 任务 ID，用作代码目录名
	Code           string // Python 源码
	Entrypoint     string // 相对入口文件名，默认 main.py
	Image          string // 覆盖默认镜像，为空用全局默认
	MemoryGB       float64
	CPU            float64
	TimeoutMinutes int
	PreflightOnly  bool
	// K3s 运行时通过 ConfigMap 投递脚本，不依赖 API 服务本机目录挂载到集群节点。
	Script string
}

// CodeWorkDir 返回任务代码目录：项目根/sandbox_runs/<taskID>。
func CodeWorkDir(taskID string) (string, error) {
	if taskID == "" || taskID == "." || taskID == ".." || strings.ContainsAny(taskID, `/\\`) {
		return "", fmt.Errorf("无效的任务目录 ID")
	}
	root, err := filepath.Abs(projectRootForSandbox())
	if err != nil {
		return "", fmt.Errorf("解析项目目录失败: %w", err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("解析项目目录失败: %w", err)
	}
	base := filepath.Join(root, "sandbox_runs")
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", fmt.Errorf("创建沙箱目录失败: %w", err)
	}
	base, err = filepath.EvalSymlinks(base)
	if err != nil {
		return "", fmt.Errorf("解析沙箱目录失败: %w", err)
	}
	rel, err := filepath.Rel(root, base)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("沙箱目录必须位于项目目录内")
	}
	dir := filepath.Join(base, taskID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("创建任务代码目录失败: %w", err)
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return "", fmt.Errorf("解析任务代码目录失败: %w", err)
	}
	rel, err = filepath.Rel(base, dir)
	if err != nil || rel != taskID {
		return "", fmt.Errorf("任务代码目录不能指向沙箱目录之外或其他任务")
	}
	return dir, nil
}

// PrepareCodeDir 把代码写入任务目录，返回目录路径。
// 入口固定为 main.py（与模板引导 Prompt 约定一致）。
func PrepareCodeDir(taskID, code string) (string, error) {
	dir, err := CodeWorkDir(taskID)
	if err != nil {
		return "", err
	}
	entry := filepath.Join(dir, "main.py")
	if err := os.WriteFile(entry, []byte(code), 0o644); err != nil {
		return "", fmt.Errorf("写入任务代码失败: %w", err)
	}
	return dir, nil
}

// RunUserCodeInDocker 在 Docker 沙箱中执行大模型生成的代码。
func RunUserCodeInDocker(ctx context.Context, opts CodeRunOptions) SandboxRunStatus {
	dir, err := PrepareCodeDir(opts.TaskID, opts.Code)
	if err != nil {
		return SandboxRunStatus{Status: "failed", Detail: err.Error()}
	}

	entry := opts.Entrypoint
	if entry == "" {
		entry = "main.py"
	}

	command := []string{"python", entry}
	if opts.PreflightOnly {
		command = []string{"python", "-c", "import ast; ast.parse(open('" + entry + "', encoding='utf-8').read())"}
	}
	a := &runArguments{
		WorkDir:        dir,
		Command:        command,
		Image:          opts.Image,
		MemoryGB:       opts.MemoryGB,
		CPU:            opts.CPU,
		TimeoutMinutes: opts.TimeoutMinutes,
	}
	result := runInSandbox(ctx, a)
	remember(result)
	return result
}

// RunUserCodeInK3s 在 K8s Job 中执行大模型生成的代码。
func RunUserCodeInK3s(ctx context.Context, opts CodeRunOptions) K3sRunStatus {
	entry := opts.Entrypoint
	if entry == "" {
		entry = "main.py"
	}
	command := []string{"python", entry}
	if opts.PreflightOnly {
		command = []string{"python", "-c", "import ast; ast.parse(open('" + entry + "', encoding='utf-8').read())"}
	}

	a := &k3sRunArguments{
		Command:        command,
		Script:         opts.Code,
		Image:          opts.Image,
		MemoryGB:       opts.MemoryGB,
		CPU:            opts.CPU,
		TimeoutMinutes: opts.TimeoutMinutes,
	}
	result := runInK3s(ctx, a)
	rememberK3s(result)
	return result
}

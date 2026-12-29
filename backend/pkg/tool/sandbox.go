// Package tool 沙箱工具：在资源受限的一次性 Docker 容器里运行任务代码。
// 安全策略全部为操作员固定项；模型只能传业务参数，限额硬上限确定性校验。
// 对齐 Python app/tool/sandbox.py。
package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// 操作员固定策略（模型不可见、不可修改；环境变量仅限操作员在 .env 配置）。
var (
	sandboxImage        = envDefault("SANDBOX_DOCKER_IMAGE", "python:3.13-slim")
	containerWorkMount  = "/work"
	maxMemoryGB         = envFloat("SANDBOX_MAX_MEMORY_GB", 4)
	maxCPUCores         = envFloat("SANDBOX_MAX_CPU_CORES", 2)
	maxTimeoutMinutes   = int(envFloat("SANDBOX_MAX_TIMEOUT_MINUTES", 120))
	defaultMemoryGB     = 1.0
	defaultCPUCores     = 1.0
	defaultTimeoutMin   = 30
	pidsLimit           = "64"
	tmpfsSpec           = "/tmp:rw,noexec,nosuid,size=64m"
	maxOutputBytes      = 128 * 1024
	maxOutputTailChars  = 8000
	maxCommandItems     = 12
	maxCommandItemChars = 256
	historyLimit        = 20
)

func envDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envFloat(key string, def float64) float64 {
	if v := os.Getenv(key); v != "" {
		var f float64
		if _, err := fmt.Sscanf(v, "%g", &f); err == nil {
			return f
		}
	}
	return def
}

// SandboxRunStatus 一次沙箱任务的执行结果。
type SandboxRunStatus struct {
	RunID           string `json:"run_id"`
	Status          string `json:"status"`
	ExitCode        *int   `json:"exit_code"`
	TimedOut        bool   `json:"timed_out"`
	OutputTruncated bool   `json:"output_truncated"`
	DurationMs      *int   `json:"duration_ms"`
	Image           string `json:"image"`
	WorkDir         string `json:"work_dir"`
	StdoutTail      string `json:"stdout_tail"`
	StderrTail      string `json:"stderr_tail"`
	Detail          string `json:"detail"`
}

// SandboxEnvStatus Docker 环境与镜像就绪状态。
type SandboxEnvStatus struct {
	DockerAvailable bool   `json:"docker_available"`
	ImagePresent    bool   `json:"image_present"`
	Image           string `json:"image"`
	Detail          string `json:"detail"`
}

type runArguments struct {
	WorkDir        string
	Command        []string
	Image          string // 覆盖默认沙箱镜像（模板指定），为空则用全局默认
	MemoryGB       float64
	CPU            float64
	TimeoutMinutes int
}

var floatArgRe = regexp.MustCompile(`^[0-9.]+$`)

func (a *runArguments) validatePolicy(projectRoot string) string {
	if len(a.Command) == 0 || len(a.Command) > maxCommandItems {
		return fmt.Sprintf("command 需要 1-%d 个元素", maxCommandItems)
	}
	for _, item := range a.Command {
		if len([]rune(item)) > maxCommandItemChars {
			return fmt.Sprintf("command 单个元素不得超过 %d 字符", maxCommandItemChars)
		}
	}
	if a.MemoryGB > maxMemoryGB {
		return fmt.Sprintf("memory_gb=%g 超过硬上限 %g", a.MemoryGB, maxMemoryGB)
	}
	if a.CPU > maxCPUCores {
		return fmt.Sprintf("cpu=%g 超过硬上限 %g", a.CPU, maxCPUCores)
	}
	if a.TimeoutMinutes > maxTimeoutMinutes {
		return fmt.Sprintf("timeout_minutes=%d 超过硬上限 %d", a.TimeoutMinutes, maxTimeoutMinutes)
	}
	work, err := filepath.Abs(a.WorkDir)
	if err != nil {
		return fmt.Sprintf("work_dir 不存在或不是目录: %s", a.WorkDir)
	}
	if st, err := os.Stat(work); err != nil || !st.IsDir() {
		return fmt.Sprintf("work_dir 不存在或不是目录: %s", a.WorkDir)
	}
	work, err = filepath.EvalSymlinks(work)
	if err != nil {
		return fmt.Sprintf("work_dir 无法解析: %s", a.WorkDir)
	}
	root, err := filepath.Abs(projectRoot)
	if err != nil {
		return fmt.Sprintf("project root 无法解析: %s", projectRoot)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return fmt.Sprintf("project root 无法解析: %s", projectRoot)
	}
	rel, err := filepath.Rel(root, work)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Sprintf("work_dir 必须位于项目目录内: %s", root)
	}
	a.WorkDir = work
	return ""
}

var (
	runHistoryMu sync.Mutex
	runHistory   []SandboxRunStatus
)

func remember(result SandboxRunStatus) {
	runHistoryMu.Lock()
	defer runHistoryMu.Unlock()
	runHistory = append([]SandboxRunStatus{result}, runHistory...)
	if len(runHistory) > historyLimit {
		runHistory = runHistory[:historyLimit]
	}

	// 更新对比统计（如果 compare.go 已加载）
	updateDockerStats(result)
}

// parseRunArguments 从工具参数构造并校验入参。
func parseRunArguments(args map[string]interface{}, projectRoot string) (*runArguments, string) {
	a := &runArguments{
		MemoryGB:       defaultMemoryGB,
		CPU:            defaultCPUCores,
		TimeoutMinutes: defaultTimeoutMin,
	}
	if v, ok := args["work_dir"].(string); ok {
		a.WorkDir = v
	}
	if items, ok := args["command"].([]interface{}); ok {
		for _, item := range items {
			if s, ok := item.(string); ok {
				a.Command = append(a.Command, s)
			}
		}
	}
	if v, ok := args["memory_gb"].(float64); ok && v >= 0.25 {
		a.MemoryGB = v
	}
	if v, ok := args["cpu"].(float64); ok && v >= 0.25 {
		a.CPU = v
	}
	if v, ok := args["timeout_minutes"].(float64); ok && v >= 1 {
		a.TimeoutMinutes = int(v)
	}
	if reason := a.validatePolicy(projectRoot); reason != "" {
		return nil, reason
	}
	return a, ""
}

func buildDockerCommand(a *runArguments) []string {
	memGB := a.MemoryGB
	if memGB > maxMemoryGB {
		memGB = maxMemoryGB
	}
	cpu := a.CPU
	if cpu > maxCPUCores {
		cpu = maxCPUCores
	}
	image := a.Image
	if image == "" {
		image = sandboxImage
	}
	name := fmt.Sprintf("assistant-sandbox-%d", time.Now().UnixNano()%1e10)
	return []string{
		"docker", "run",
		"--rm",
		"--pull", "never",
		"--name", name,
		"--network", "none",
		"--memory", fmt.Sprintf("%gg", memGB),
		"--memory-swap", fmt.Sprintf("%gg", memGB),
		"--cpus", fmt.Sprintf("%g", cpu),
		"--pids-limit", pidsLimit,
		"--read-only",
		"--tmpfs", tmpfsSpec,
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges",
		"-v", fmt.Sprintf("%s:%s:rw", a.WorkDir, containerWorkMount),
		"-w", containerWorkMount,
		image,
	}
}

func dockerAvailable() (bool, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", "version", "--format", "{{.Server.Version}}").CombinedOutput()
	if err != nil {
		if strings.Contains(err.Error(), "executable file not found") {
			return false, "docker 命令不存在,请安装 Docker Desktop 或启动 docker 服务"
		}
		return false, fmt.Sprintf("docker 服务不可用: %s", truncateGo(string(out), 500))
	}
	return true, ""
}

func imagePresent() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "docker", "image", "inspect", sandboxImage).Run() == nil
}

// imageNamed 检查指定镜像是否已拉取。
func imageNamed(image string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "docker", "image", "inspect", image).Run() == nil
}

// DockerSandboxReady 检查 Docker 服务和指定镜像是否可用。
func DockerSandboxReady(image string) bool {
	available, _ := dockerAvailable()
	if !available {
		return false
	}
	if image == "" {
		image = sandboxImage
	}
	return imageNamed(image)
}

func removeContainer(name string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, "docker", "rm", "-f", name).Run()
}

func truncateGo(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}

func runInSandbox(ctx context.Context, a *runArguments) SandboxRunStatus {
	targetImage := a.Image
	if targetImage == "" {
		targetImage = sandboxImage
	}
	runID := fmt.Sprintf("sbx-%s-%06d", time.Now().UTC().Format("20060102150405"), time.Now().UnixNano()%1e6)
	result := SandboxRunStatus{RunID: runID, Status: "failed", WorkDir: a.WorkDir, Image: targetImage}

	if reason := a.validatePolicy(projectRootForSandbox()); reason != "" {
		result.Detail = "参数被安全策略拒绝: " + reason
		return result
	}
	available, detail := dockerAvailable()
	if !available {
		result.Status = "docker_unavailable"
		result.Detail = detail
		return result
	}
	if !imageNamed(targetImage) {
		result.Status = "docker_unavailable"
		result.Detail = fmt.Sprintf("镜像不存在,请先由操作员执行: docker pull %s", targetImage)
		return result
	}

	command := buildDockerCommand(a)
	containerName := command[6]
	started := time.Now()
	timedOut := false
	var exitCode *int

	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	stdout, _ := cmd.StdoutPipe()
	stderr, _ := cmd.StderrPipe()
	if err := cmd.Start(); err != nil {
		result.Status = "docker_unavailable"
		result.Detail = "docker 命令执行失败: " + err.Error()
		return result
	}

	seconds := time.Duration(a.TimeoutMinutes) * time.Minute
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	stdoutCh := make(chan string, 1)
	stderrCh := make(chan string, 1)
	go func() { text, cut := readCapped(stdout); stdoutCh <- tailChars(text, maxOutputTailChars); _ = cut }()
	go func() { text, cut := readCapped(stderr); stderrCh <- tailChars(text, maxOutputTailChars); _ = cut }()

	stdoutTail := ""
	stderrTail := ""
	truncated := false
	var stdoutCut, stderrCut bool

	timer := time.NewTimer(seconds)
	defer timer.Stop()

	collectDone := make(chan struct{})
	go func() {
		stdoutTail = <-stdoutCh
		stderrTail = <-stderrCh
		close(collectDone)
	}()

	select {
	case err := <-done:
		<-collectDone
		code := 0
		if err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok {
				code = exitErr.ExitCode()
			} else {
				code = -1
			}
		}
		exitCode = &code
	case <-timer.C:
		timedOut = true
		removeContainer(containerName)
	}
	_ = stdoutCut
	_ = stderrCut
	_ = truncated

	duration := int(time.Since(started).Milliseconds())
	result.DurationMs = &duration
	result.TimedOut = timedOut
	result.ExitCode = exitCode
	result.StdoutTail = stdoutTail
	result.StderrTail = stderrTail
	if timedOut {
		result.Status = "timed_out"
		result.Detail = fmt.Sprintf("超过 %d 分钟限制,容器已被强制删除", a.TimeoutMinutes)
	} else if exitCode != nil && *exitCode == 0 {
		result.Status = "completed"
	} else {
		result.Status = "failed"
	}
	return result
}

func readCapped(r interface{ Read([]byte) (int, error) }) (string, bool) {
	var chunks []byte
	size := 0
	truncated := false
	tmp := make([]byte, 8192)
	for {
		n, err := r.Read(tmp)
		size += n
		if size <= maxOutputBytes {
			chunks = append(chunks, tmp[:n]...)
		} else {
			truncated = true
		}
		if err != nil {
			break
		}
	}
	return string(chunks), truncated
}

func tailChars(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[len(runes)-n:])
}

var projectRootOnce string

func projectRootForSandbox() string {
	if projectRootOnce == "" {
		wd, _ := os.Getwd()
		projectRootOnce = filepath.Dir(filepath.Dir(wd))
	}
	return projectRootOnce
}

// SetProjectRoot 供 main 设置允许挂载的项目根目录。
func SetProjectRoot(root string) { projectRootOnce = root }

// SandboxRunDefinition sandbox_run 工具定义。
var SandboxRunDefinition = &ToolDefinition{
	Spec: ToolSpec{
		Name: "sandbox_run",
		Description: "在资源受限的一次性 Docker 容器里运行任务代码(回测、批量计算、数据处理等)。" +
			"容器断网,内存/CPU/进程数/时长均有硬上限,不会影响主服务。只可运行本项目" +
			"目录内的代码;镜像与安全策略固定,无法指定 docker 参数。调用前可先用 " +
			"sandbox_status 确认环境就绪。",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"work_dir":        map[string]interface{}{"type": "string", "description": "任务代码所在目录的绝对路径,必须位于本项目目录内"},
				"command":         map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}, "description": "容器内执行的命令及参数(argv 列表,不经 shell 解析)"},
				"memory_gb":       map[string]interface{}{"type": "number", "description": "申请的内存上限(GB),默认 1,硬上限由服务端控制"},
				"cpu":             map[string]interface{}{"type": "number", "description": "申请的 CPU 核数上限,默认 1,硬上限由服务端控制"},
				"timeout_minutes": map[string]interface{}{"type": "integer", "description": "运行时长上限(分钟),默认 30,超时容器被强制删除"},
			},
			"required": []string{"work_dir", "command"},
		},
	},
	Handler: func(ctx context.Context, args map[string]interface{}) string {
		a, reason := parseRunArguments(args, projectRootForSandbox())
		if a == nil {
			b, _ := json.Marshal(map[string]string{"status": "failed", "detail": "参数被安全策略拒绝: " + reason})
			return string(b)
		}
		result := runInSandbox(ctx, a)
		remember(result)
		b, _ := json.Marshal(result)
		return string(b)
	},
	Title:   "沙箱任务",
	Summary: "在断网且内存/CPU/时长受限的一次性容器里运行任务代码",
	Source:  SourceLocal,
	Service: ServiceSandbox,
}

// SandboxStatusDefinition sandbox_status 工具定义。
var SandboxStatusDefinition = &ToolDefinition{
	Spec: ToolSpec{
		Name:        "sandbox_status",
		Description: "查询沙箱环境是否就绪:docker 是否可用、任务镜像是否已拉取。运行任务前建议先调用确认,镜像缺失时提示用户由操作员拉取。",
		Parameters:  map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
	},
	Handler: func(_ context.Context, _ map[string]interface{}) string {
		available, detail := dockerAvailable()
		imageOK := available && imagePresent()
		b, _ := json.Marshal(SandboxEnvStatus{DockerAvailable: available, ImagePresent: imageOK, Image: sandboxImage, Detail: detail})
		return string(b)
	},
	Title:   "沙箱状态",
	Summary: "检查 docker 与沙箱镜像是否就绪",
	Source:  SourceLocal,
	Service: ServiceSandbox,
}

// SandboxHistoryDefinition sandbox_history 工具定义。
var SandboxHistoryDefinition = &ToolDefinition{
	Spec: ToolSpec{
		Name:        "sandbox_history",
		Description: "查看最近若干次沙箱任务的结果摘要(状态、退出码、耗时、是否截断)。",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"limit": map[string]interface{}{"type": "integer", "description": "返回条数,默认 5,最大 20"},
			},
		},
	},
	Handler: func(_ context.Context, args map[string]interface{}) string {
		limit := 5
		if v, ok := args["limit"].(float64); ok {
			limit = int(v)
		}
		if limit < 1 {
			limit = 1
		}
		if limit > historyLimit {
			limit = historyLimit
		}
		runHistoryMu.Lock()
		defer runHistoryMu.Unlock()
		n := limit
		if n > len(runHistory) {
			n = len(runHistory)
		}
		items := runHistory[:n]
		b, _ := json.Marshal(map[string]interface{}{"total": len(runHistory), "runs": items})
		return string(b)
	},
	Title:   "沙箱历史",
	Summary: "查看最近沙箱任务结果摘要",
	Source:  SourceLocal,
	Service: ServiceSandbox,
}

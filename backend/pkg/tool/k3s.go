// Package tool K3s 工具：通过 Kubernetes Job 在 K3s 集群中运行任务。
// 与 sandbox.go 并行提供，支持更复杂的编排能力和生产级部署。
package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/util/homedir"
)

// K3s 配置（操作员通过环境变量控制）
var (
	k3sEnabled          = envDefault("K3S_ENABLED", "false") == "true"
	k3sNamespace        = envDefault("K3S_NAMESPACE", "default")
	k3sJobImage         = envDefault("K3S_JOB_IMAGE", "python:3.13-slim")
	k3sMaxMemoryGB      = envFloat("K3S_MAX_MEMORY_GB", 4)
	k3sMaxCPUCores      = envFloat("K3S_MAX_CPU_CORES", 2)
	k3sMaxTimeoutMin    = int(envFloat("K3S_MAX_TIMEOUT_MINUTES", 120))
	k3sJobTTLSeconds    = int32(envFloat("K3S_JOB_TTL_SECONDS", 3600))
	k3sBackoffLimit     = int32(envFloat("K3S_BACKOFF_LIMIT", 1))
	k3sHistoryLimit     = 20
)

var (
	k3sClientOnce sync.Once
	k3sClient     *kubernetes.Clientset
	k3sClientErr  error
)

var (
	k3sHistoryMu sync.Mutex
	k3sHistory   []K3sRunStatus
)

// K3sRunStatus K3s Job 执行结果
type K3sRunStatus struct {
	RunID           string  `json:"run_id"`
	JobName         string  `json:"job_name"`
	Namespace       string  `json:"namespace"`
	Status          string  `json:"status"`          // pending, running, completed, failed, timeout
	ExitCode        *int    `json:"exit_code"`
	TimedOut        bool    `json:"timed_out"`
	DurationMs      *int    `json:"duration_ms"`
	Image           string  `json:"image"`
	Command         string  `json:"command"`
	PodName         string  `json:"pod_name,omitempty"`
	CreatedAt       string  `json:"created_at"`
	CompletedAt     string  `json:"completed_at,omitempty"`
	Detail          string  `json:"detail"`
}

// K3sEnvStatus K3s 环境状态
type K3sEnvStatus struct {
	Available   bool   `json:"available"`
	Enabled     bool   `json:"enabled"`
	Namespace   string `json:"namespace"`
	Image       string `json:"image"`
	ServerURL   string `json:"server_url,omitempty"`
	Detail      string `json:"detail"`
}

type k3sRunArguments struct {
	WorkDir        string
	Command        []string
	MemoryGB       float64
	CPU            float64
	TimeoutMinutes int
}

func (a *k3sRunArguments) validate() string {
	if len(a.Command) == 0 || len(a.Command) > maxCommandItems {
		return fmt.Sprintf("command 需要 1-%d 个元素", maxCommandItems)
	}
	for _, item := range a.Command {
		if len([]rune(item)) > maxCommandItemChars {
			return fmt.Sprintf("command 单个元素不得超过 %d 字符", maxCommandItemChars)
		}
	}
	if a.MemoryGB > k3sMaxMemoryGB {
		return fmt.Sprintf("memory_gb=%g 超过硬上限 %g", a.MemoryGB, k3sMaxMemoryGB)
	}
	if a.CPU > k3sMaxCPUCores {
		return fmt.Sprintf("cpu=%g 超过硬上限 %g", a.CPU, k3sMaxCPUCores)
	}
	if a.TimeoutMinutes > k3sMaxTimeoutMin {
		return fmt.Sprintf("timeout_minutes=%d 超过硬上限 %d", a.TimeoutMinutes, k3sMaxTimeoutMin)
	}
	work, err := filepath.Abs(a.WorkDir)
	if err != nil {
		return fmt.Sprintf("work_dir 不存在或不是目录: %s", a.WorkDir)
	}
	if st, err := os.Stat(work); err != nil || !st.IsDir() {
		return fmt.Sprintf("work_dir 不存在或不是目录: %s", a.WorkDir)
	}
	root, _ := filepath.Abs(projectRootForSandbox())
	rel, err := filepath.Rel(root, work)
	if err != nil || strings.HasPrefix(rel, "..") {
		return fmt.Sprintf("work_dir 必须位于项目目录内: %s", root)
	}
	a.WorkDir = work
	return ""
}

// getK3sClient 获取 K3s 客户端（延迟初始化）
func getK3sClient() (*kubernetes.Clientset, error) {
	k3sClientOnce.Do(func() {
		var config *rest.Config
		var err error

		// 1. 尝试集群内配置（如果程序运行在 K3s Pod 内）
		config, err = rest.InClusterConfig()
		if err != nil {
			// 2. 尝试 kubeconfig 文件
			var kubeconfig string
			if home := homedir.HomeDir(); home != "" {
				kubeconfig = filepath.Join(home, ".kube", "config")
			}
			if kc := os.Getenv("KUBECONFIG"); kc != "" {
				kubeconfig = kc
			}
			config, err = clientcmd.BuildConfigFromFlags("", kubeconfig)
		}

		if err != nil {
			k3sClientErr = fmt.Errorf("无法创建 K3s 客户端: %w", err)
			return
		}

		k3sClient, k3sClientErr = kubernetes.NewForConfig(config)
	})
	return k3sClient, k3sClientErr
}

// k3sAvailable 检查 K3s 是否可用
func k3sAvailable() (bool, string, string) {
	if !k3sEnabled {
		return false, "", "K3S_ENABLED=false，请在 .env 中启用"
	}

	client, err := getK3sClient()
	if err != nil {
		return false, "", err.Error()
	}

	// 测试连接并获取服务器版本
	version, err := client.Discovery().ServerVersion()
	if err != nil {
		return false, "", fmt.Sprintf("无法连接 K3s API Server: %v", err)
	}

	serverURL := client.CoreV1().RESTClient().Get().URL().Host
	return true, serverURL, fmt.Sprintf("K3s %s 就绪", version.GitVersion)
}

// runInK3s 在 K3s 中创建 Job 并等待完成
func runInK3s(ctx context.Context, a *k3sRunArguments) K3sRunStatus {
	runID := fmt.Sprintf("k3s-%s-%06d", time.Now().UTC().Format("20060102150405"), time.Now().UnixNano()%1e6)
	jobName := fmt.Sprintf("job-%s", strings.ToLower(runID))

	result := K3sRunStatus{
		RunID:     runID,
		JobName:   jobName,
		Namespace: k3sNamespace,
		Status:    "failed",
		Image:     k3sJobImage,
		Command:   strings.Join(a.Command, " "),
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}

	if reason := a.validate(); reason != "" {
		result.Detail = "参数被安全策略拒绝: " + reason
		return result
	}

	client, err := getK3sClient()
	if err != nil {
		result.Status = "k3s_unavailable"
		result.Detail = err.Error()
		return result
	}

	// 构建 Job 规格
	job := buildK3sJob(jobName, a)

	started := time.Now()

	// 创建 Job
	jobsClient := client.BatchV1().Jobs(k3sNamespace)
	createdJob, err := jobsClient.Create(ctx, job, metav1.CreateOptions{})
	if err != nil {
		result.Detail = fmt.Sprintf("创建 Job 失败: %v", err)
		return result
	}

	result.Status = "pending"

	// 等待 Job 完成（带超时）
	timeout := time.Duration(a.TimeoutMinutes) * time.Minute
	watchCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-watchCtx.Done():
			// 超时，删除 Job
			result.TimedOut = true
			result.Status = "timed_out"
			result.Detail = fmt.Sprintf("超过 %d 分钟限制", a.TimeoutMinutes)
			_ = deleteK3sJob(client, jobName)
			duration := int(time.Since(started).Milliseconds())
			result.DurationMs = &duration
			return result

		case <-ticker.C:
			// 轮询 Job 状态
			currentJob, err := jobsClient.Get(context.Background(), createdJob.Name, metav1.GetOptions{})
			if err != nil {
				result.Detail = fmt.Sprintf("获取 Job 状态失败: %v", err)
				return result
			}

			// 检查 Job 状态
			if currentJob.Status.Succeeded > 0 {
				result.Status = "completed"
				exitCode := 0
				result.ExitCode = &exitCode
				result.CompletedAt = time.Now().UTC().Format(time.RFC3339)
				duration := int(time.Since(started).Milliseconds())
				result.DurationMs = &duration

				// 获取 Pod 日志
				if podName := getJobPodName(client, jobName); podName != "" {
					result.PodName = podName
					result.Detail = "任务成功完成"
				}
				return result
			}

			if currentJob.Status.Failed > 0 {
				result.Status = "failed"
				exitCode := 1
				result.ExitCode = &exitCode
				result.CompletedAt = time.Now().UTC().Format(time.RFC3339)
				duration := int(time.Since(started).Milliseconds())
				result.DurationMs = &duration

				// 获取失败原因
				if podName := getJobPodName(client, jobName); podName != "" {
					result.PodName = podName
					result.Detail = getJobFailureReason(client, jobName, podName)
				} else {
					result.Detail = "任务失败"
				}
				return result
			}

			// 仍在运行
			if currentJob.Status.Active > 0 {
				result.Status = "running"
			}
		}
	}
}

// buildK3sJob 构建 K3s Job 规格
func buildK3sJob(name string, a *k3sRunArguments) *batchv1.Job {
	memLimit := fmt.Sprintf("%dGi", int(a.MemoryGB))
	cpuLimit := fmt.Sprintf("%dm", int(a.CPU*1000))

	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: k3sNamespace,
			Labels: map[string]string{
				"app":     "assistant-k3s-runner",
				"managed": "true",
			},
		},
		Spec: batchv1.JobSpec{
			TTLSecondsAfterFinished: &k3sJobTTLSeconds,
			BackoffLimit:            &k3sBackoffLimit,
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever,
					Containers: []corev1.Container{
						{
							Name:    "task",
							Image:   k3sJobImage,
							Command: a.Command,
							WorkingDir: "/work",
							Resources: corev1.ResourceRequirements{
								Limits: corev1.ResourceList{
									corev1.ResourceMemory: mustParseQuantity(memLimit),
									corev1.ResourceCPU:    mustParseQuantity(cpuLimit),
								},
								Requests: corev1.ResourceList{
									corev1.ResourceMemory: mustParseQuantity(memLimit),
									corev1.ResourceCPU:    mustParseQuantity(cpuLimit),
								},
							},
							SecurityContext: &corev1.SecurityContext{
								AllowPrivilegeEscalation: boolPtr(false),
								ReadOnlyRootFilesystem:   boolPtr(true),
								RunAsNonRoot:             boolPtr(true),
								RunAsUser:                int64Ptr(1000),
								Capabilities: &corev1.Capabilities{
									Drop: []corev1.Capability{"ALL"},
								},
							},
							VolumeMounts: []corev1.VolumeMount{
								{Name: "work", MountPath: "/work"},
								{Name: "tmp", MountPath: "/tmp"},
							},
						},
					},
					Volumes: []corev1.Volume{
						{
							Name: "work",
							VolumeSource: corev1.VolumeSource{
								HostPath: &corev1.HostPathVolumeSource{
									Path: a.WorkDir,
								},
							},
						},
						{
							Name: "tmp",
							VolumeSource: corev1.VolumeSource{
								EmptyDir: &corev1.EmptyDirVolumeSource{
									SizeLimit: mustParseQuantityPtr("64Mi"),
								},
							},
						},
					},
				},
			},
		},
	}
}

// getJobPodName 获取 Job 对应的 Pod 名称
func getJobPodName(client *kubernetes.Clientset, jobName string) string {
	jobCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pods, err := client.CoreV1().Pods(k3sNamespace).List(jobCtx, metav1.ListOptions{
		LabelSelector: fmt.Sprintf("job-name=%s", jobName),
	})
	if err != nil || len(pods.Items) == 0 {
		return ""
	}
	return pods.Items[0].Name
}

// getJobFailureReason 获取 Job 失败原因
func getJobFailureReason(client *kubernetes.Clientset, jobName, podName string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pod, err := client.CoreV1().Pods(k3sNamespace).Get(ctx, podName, metav1.GetOptions{})
	if err != nil {
		return "任务失败（无法获取详情）"
	}

	// 检查容器状态
	for _, cs := range pod.Status.ContainerStatuses {
		if cs.State.Terminated != nil {
			return fmt.Sprintf("退出码 %d: %s", cs.State.Terminated.ExitCode, cs.State.Terminated.Reason)
		}
		if cs.State.Waiting != nil {
			return fmt.Sprintf("等待中: %s", cs.State.Waiting.Reason)
		}
	}

	return "任务失败"
}

// deleteK3sJob 删除 Job
func deleteK3sJob(client *kubernetes.Clientset, jobName string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	policy := metav1.DeletePropagationBackground
	return client.BatchV1().Jobs(k3sNamespace).Delete(ctx, jobName, metav1.DeleteOptions{
		PropagationPolicy: &policy,
	})
}

func rememberK3s(result K3sRunStatus) {
	k3sHistoryMu.Lock()
	defer k3sHistoryMu.Unlock()
	k3sHistory = append([]K3sRunStatus{result}, k3sHistory...)
	if len(k3sHistory) > k3sHistoryLimit {
		k3sHistory = k3sHistory[:k3sHistoryLimit]
	}
}

// parseK3sRunArguments 从工具参数构造 K3s 运行参数
func parseK3sRunArguments(args map[string]interface{}) (*k3sRunArguments, string) {
	a := &k3sRunArguments{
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

	if reason := a.validate(); reason != "" {
		return nil, reason
	}
	return a, ""
}

// K3sRunDefinition k3s_run 工具定义
var K3sRunDefinition = &ToolDefinition{
	Spec: ToolSpec{
		Name: "k3s_run",
		Description: "通过 K3s 集群运行任务（Kubernetes Job）。支持更复杂的编排、自动重试、" +
			"日志收集等生产级特性。需要操作员先启用 K3s 并配置 kubeconfig。" +
			"与 sandbox_run 相比，适合需要持久化、监控、多容器协同的场景。",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"work_dir":        map[string]interface{}{"type": "string", "description": "任务代码所在目录的绝对路径,必须位于本项目目录内"},
				"command":         map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}, "description": "容器内执行的命令及参数"},
				"memory_gb":       map[string]interface{}{"type": "number", "description": "申请的内存上限(GB),默认 1"},
				"cpu":             map[string]interface{}{"type": "number", "description": "申请的 CPU 核数上限,默认 1"},
				"timeout_minutes": map[string]interface{}{"type": "integer", "description": "运行时长上限(分钟),默认 30"},
			},
			"required": []string{"work_dir", "command"},
		},
	},
	Handler: func(ctx context.Context, args map[string]interface{}) string {
		if !k3sEnabled {
			b, _ := json.Marshal(map[string]string{
				"status": "disabled",
				"detail": "K3S_ENABLED=false，请在 .env 中启用",
			})
			return string(b)
		}

		a, reason := parseK3sRunArguments(args)
		if a == nil {
			b, _ := json.Marshal(map[string]string{
				"status": "failed",
				"detail": "参数被安全策略拒绝: " + reason,
			})
			return string(b)
		}

		result := runInK3s(ctx, a)
		rememberK3s(result)
		b, _ := json.Marshal(result)
		return string(b)
	},
	Title:   "K3s 任务",
	Summary: "通过 K3s 集群运行任务（生产级编排）",
	Source:  SourceLocal,
	Service: ServiceSandbox,
}

// K3sStatusDefinition k3s_status 工具定义
var K3sStatusDefinition = &ToolDefinition{
	Spec: ToolSpec{
		Name:        "k3s_status",
		Description: "查询 K3s 集群状态：是否启用、是否可连接、服务器版本等。",
		Parameters:  map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
	},
	Handler: func(_ context.Context, _ map[string]interface{}) string {
		available, serverURL, detail := k3sAvailable()
		status := K3sEnvStatus{
			Available: available,
			Enabled:   k3sEnabled,
			Namespace: k3sNamespace,
			Image:     k3sJobImage,
			ServerURL: serverURL,
			Detail:    detail,
		}
		b, _ := json.Marshal(status)
		return string(b)
	},
	Title:   "K3s 状态",
	Summary: "检查 K3s 集群是否就绪",
	Source:  SourceLocal,
	Service: ServiceSandbox,
}

// K3sHistoryDefinition k3s_history 工具定义
var K3sHistoryDefinition = &ToolDefinition{
	Spec: ToolSpec{
		Name:        "k3s_history",
		Description: "查看最近若干次 K3s Job 的执行结果摘要。",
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
		if limit > k3sHistoryLimit {
			limit = k3sHistoryLimit
		}

		k3sHistoryMu.Lock()
		defer k3sHistoryMu.Unlock()

		n := limit
		if n > len(k3sHistory) {
			n = len(k3sHistory)
		}
		items := k3sHistory[:n]
		b, _ := json.Marshal(map[string]interface{}{
			"total": len(k3sHistory),
			"runs":  items,
		})
		return string(b)
	},
	Title:   "K3s 历史",
	Summary: "查看最近 K3s Job 执行记录",
	Source:  SourceLocal,
	Service: ServiceSandbox,
}

// 辅助函数
func boolPtr(b bool) *bool                   { return &b }
func int32Ptr(i int32) *int32                { return &i }
func int64Ptr(i int64) *int64                { return &i }

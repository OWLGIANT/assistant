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
	k3sEnabled       = envDefault("K3S_ENABLED", "false") == "true"
	k3sNamespace     = envDefault("K3S_NAMESPACE", "default")
	k3sJobImage      = envDefault("K3S_JOB_IMAGE", "python:3.13-slim")
	k3sMaxMemoryGB   = envFloat("K3S_MAX_MEMORY_GB", 4)
	k3sMaxCPUCores   = envFloat("K3S_MAX_CPU_CORES", 2)
	k3sMaxTimeoutMin = int(envFloat("K3S_MAX_TIMEOUT_MINUTES", 120))
	k3sJobTTLSeconds = int32(envFloat("K3S_JOB_TTL_SECONDS", 3600))
	k3sBackoffLimit  = int32(envFloat("K3S_BACKOFF_LIMIT", 1))
	k3sHistoryLimit  = 20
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
	RunID       string `json:"run_id"`
	JobName     string `json:"job_name"`
	Namespace   string `json:"namespace"`
	Status      string `json:"status"` // pending, running, completed, failed, timeout
	ExitCode    *int   `json:"exit_code"`
	TimedOut    bool   `json:"timed_out"`
	DurationMs  *int   `json:"duration_ms"`
	Image       string `json:"image"`
	Command     string `json:"command"`
	PodName     string `json:"pod_name,omitempty"`
	CreatedAt   string `json:"created_at"`
	CompletedAt string `json:"completed_at,omitempty"`
	Detail      string `json:"detail"`
	StdoutTail  string `json:"stdout_tail,omitempty"`
	StderrTail  string `json:"stderr_tail,omitempty"`
}

// K3sEnvStatus K3s 环境状态
type K3sEnvStatus struct {
	Available bool   `json:"available"`
	Enabled   bool   `json:"enabled"`
	Namespace string `json:"namespace"`
	Image     string `json:"image"`
	ServerURL string `json:"server_url,omitempty"`
	Detail    string `json:"detail"`
}

type k3sRunArguments struct {
	Command        []string
	Script         string
	Image          string // 覆盖默认 K8s 任务镜像（模板指定），为空则用全局默认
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
	if a.Script == "" {
		return "k3s_run 必须提供 script 内容"
	}
	if len(a.Script) > 900*1024 {
		return "script 超过 ConfigMap 允许的 900 KiB"
	}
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

// K3sRuntimeAvailable 检查 K3s 执行环境是否可用。
func K3sRuntimeAvailable() bool {
	available, _, _ := k3sAvailable()
	return available
}

// runInK3s 在 K3s 中创建 Job 并等待完成
func runInK3s(ctx context.Context, a *k3sRunArguments) K3sRunStatus {
	runID := fmt.Sprintf("k3s-%s-%06d", time.Now().UTC().Format("20060102150405"), time.Now().UnixNano()%1e6)
	jobName := fmt.Sprintf("job-%s", strings.ToLower(runID))

	image := a.Image
	if image == "" {
		image = k3sJobImage
	}
	result := K3sRunStatus{
		RunID:     runID,
		JobName:   jobName,
		Namespace: k3sNamespace,
		Status:    "failed",
		Image:     image,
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

	configMapName := ""
	if a.Script != "" {
		configMapName = "script-" + strings.TrimPrefix(runID, "k3s-")
		entrypoint := filepath.Base(a.Command[len(a.Command)-1])
		cm := &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: configMapName, Namespace: k3sNamespace},
			Data:       map[string]string{entrypoint: a.Script},
		}
		if _, err := client.CoreV1().ConfigMaps(k3sNamespace).Create(ctx, cm, metav1.CreateOptions{}); err != nil {
			result.Detail = fmt.Sprintf("创建代码 ConfigMap 失败: %v", err)
			return result
		}
	}

	// 构建 Job 规格（镜像可被任务级覆盖）
	jobImage := k3sJobImage
	if a.Image != "" {
		jobImage = a.Image
	}
	job := buildK3sJob(jobName, a, jobImage, configMapName)
	policyName := jobName + "-deny-egress"
	policy := buildK3sJobDenyEgressPolicy(policyName, strings.TrimPrefix(jobName, "job-"))
	if _, err := client.NetworkingV1().NetworkPolicies(k3sNamespace).Create(ctx, policy, metav1.CreateOptions{}); err != nil {
		if configMapName != "" {
			_ = client.CoreV1().ConfigMaps(k3sNamespace).Delete(context.Background(), configMapName, metav1.DeleteOptions{})
		}
		result.Detail = fmt.Sprintf("创建任务网络隔离策略失败，未启动用户代码: %v", err)
		return result
	}
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		_ = client.NetworkingV1().NetworkPolicies(k3sNamespace).Delete(cleanupCtx, policyName, metav1.DeleteOptions{})
	}()

	started := time.Now()

	// 创建 Job
	jobsClient := client.BatchV1().Jobs(k3sNamespace)
	createdJob, err := jobsClient.Create(ctx, job, metav1.CreateOptions{})
	if err != nil {
		if configMapName != "" {
			_ = client.CoreV1().ConfigMaps(k3sNamespace).Delete(context.Background(), configMapName, metav1.DeleteOptions{})
		}
		result.Detail = fmt.Sprintf("创建 Job 失败: %v", err)
		return result
	}
	if configMapName != "" {
		defer func() {
			cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cleanupCancel()
			_ = client.CoreV1().ConfigMaps(k3sNamespace).Delete(cleanupCtx, configMapName, metav1.DeleteOptions{})
		}()
	}
	if configMapName != "" {
		cm, getErr := client.CoreV1().ConfigMaps(k3sNamespace).Get(ctx, configMapName, metav1.GetOptions{})
		if getErr != nil {
			result.Detail = fmt.Sprintf("读取代码 ConfigMap 失败: %v", getErr)
		} else {
			cm.OwnerReferences = []metav1.OwnerReference{{
				APIVersion: "batch/v1", Kind: "Job", Name: createdJob.Name, UID: createdJob.UID,
				BlockOwnerDeletion: boolPtr(false),
			}}
			if _, updateErr := client.CoreV1().ConfigMaps(k3sNamespace).Update(ctx, cm, metav1.UpdateOptions{}); updateErr != nil {
				result.Detail = fmt.Sprintf("关联代码 ConfigMap 失败: %v", updateErr)
			}
		}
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
				_ = deleteK3sJob(client, jobName)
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
					result.StdoutTail = getJobLogs(client, podName)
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
					result.StdoutTail = getJobLogs(client, podName)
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
func buildK3sJob(name string, a *k3sRunArguments, image, configMapName string) *batchv1.Job {
	resources := resourceListFromLimits(a.MemoryGB, a.CPU)
	workVolume := corev1.Volume{Name: "work"}
	if configMapName != "" {
		workVolume.VolumeSource.ConfigMap = &corev1.ConfigMapVolumeSource{
			LocalObjectReference: corev1.LocalObjectReference{Name: configMapName},
			DefaultMode:          int32Ptr(0o444),
		}
	} else {
		workVolume.VolumeSource.EmptyDir = &corev1.EmptyDirVolumeSource{}
	}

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
			ActiveDeadlineSeconds:   int64Ptr(int64(a.TimeoutMinutes * 60)),
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					RestartPolicy:                corev1.RestartPolicyNever,
					AutomountServiceAccountToken: boolPtr(false),
					SecurityContext: &corev1.PodSecurityContext{
						SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
					},
					Containers: []corev1.Container{
						{
							Name:       "task",
							Image:      image,
							Command:    a.Command,
							WorkingDir: "/work",
							Resources: corev1.ResourceRequirements{
								Limits:   resources,
								Requests: resources,
							},
							SecurityContext: &corev1.SecurityContext{
								AllowPrivilegeEscalation: boolPtr(false),
								ReadOnlyRootFilesystem:   boolPtr(true),
								RunAsNonRoot:             boolPtr(true),
								RunAsUser:                int64Ptr(1000),
								Capabilities: &corev1.Capabilities{
									Drop: []corev1.Capability{"ALL"},
								},
								SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
							},
							VolumeMounts: []corev1.VolumeMount{
								{Name: "work", MountPath: "/work"},
								{Name: "tmp", MountPath: "/tmp"},
							},
						},
					},
					Volumes: []corev1.Volume{
						workVolume,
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
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{
					"app": "assistant-k3s-runner", "managed": "true", "run-id": strings.TrimPrefix(name, "job-"),
				}},
			},
		},
	}
}

// getJobLogs 读取 Job 容器的合并日志，限制返回尾部大小。
func getJobLogs(client *kubernetes.Clientset, podName string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	limit := int64(maxOutputBytes)
	data, err := client.CoreV1().Pods(k3sNamespace).GetLogs(podName, &corev1.PodLogOptions{Container: "task", TailLines: int64Ptr(200)}).DoRaw(ctx)
	if err != nil {
		return "读取 Job 日志失败: " + err.Error()
	}
	if int64(len(data)) > limit {
		data = data[len(data)-int(limit):]
	}
	return string(data)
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

	if v, ok := args["script"].(string); ok {
		a.Script = v
	}
	if items, ok := args["command"].([]interface{}); ok {
		for _, item := range items {
			if s, ok := item.(string); ok {
				a.Command = append(a.Command, s)
			}
		}
	}
	if len(a.Command) == 0 {
		a.Command = []string{"python", "main.py"}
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
		Description: "通过 K3s Job 在隔离容器中运行一次性 Python 脚本。脚本通过 ConfigMap 交付，任务容器无网络且不挂载宿主机路径。" +
			"持续在线服务请使用任务管理流程，由平台创建受限 Deployment。",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"script":          map[string]interface{}{"type": "string", "description": "Python 源代码，最多 900 KiB"},
				"command":         map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}, "description": "容器内 argv，默认 python main.py"},
				"memory_gb":       map[string]interface{}{"type": "number", "description": "申请的内存上限(GB),默认 1"},
				"cpu":             map[string]interface{}{"type": "number", "description": "申请的 CPU 核数上限,默认 1"},
				"timeout_minutes": map[string]interface{}{"type": "integer", "description": "运行时长上限(分钟),默认 30"},
			},
			"required": []string{"script"},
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
func boolPtr(b bool) *bool    { return &b }
func int32Ptr(i int32) *int32 { return &i }
func int64Ptr(i int64) *int64 { return &i }

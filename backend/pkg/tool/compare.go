package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
)

// CompareStats 双引擎对比统计
type CompareStats struct {
	Docker DockerStats `json:"docker"`
	K3s    K3sStats    `json:"k3s"`
}

type DockerStats struct {
	TotalRuns       int     `json:"total_runs"`
	SuccessCount    int     `json:"success_count"`
	FailureCount    int     `json:"failure_count"`
	TimeoutCount    int     `json:"timeout_count"`
	SuccessRate     float64 `json:"success_rate"`
	AvgDurationMs   int     `json:"avg_duration_ms"`
	LastRunStatus   string  `json:"last_run_status,omitempty"`
}

type K3sStats struct {
	TotalRuns       int     `json:"total_runs"`
	SuccessCount    int     `json:"success_count"`
	FailureCount    int     `json:"failure_count"`
	TimeoutCount    int     `json:"timeout_count"`
	SuccessRate     float64 `json:"success_rate"`
	AvgDurationMs   int     `json:"avg_duration_ms"`
	LastRunStatus   string  `json:"last_run_status,omitempty"`
}

var (
	compareStatsMu sync.RWMutex
	dockerStats    = &DockerStats{}
	k3sStats       = &K3sStats{}
)

// updateDockerStats 更新 Docker 统计
func updateDockerStats(result SandboxRunStatus) {
	compareStatsMu.Lock()
	defer compareStatsMu.Unlock()

	dockerStats.TotalRuns++
	dockerStats.LastRunStatus = result.Status

	switch result.Status {
	case "completed":
		dockerStats.SuccessCount++
	case "failed":
		dockerStats.FailureCount++
	case "timed_out":
		dockerStats.TimeoutCount++
	}

	if dockerStats.TotalRuns > 0 {
		dockerStats.SuccessRate = float64(dockerStats.SuccessCount) / float64(dockerStats.TotalRuns)
	}

	// 计算平均耗时
	if result.DurationMs != nil {
		total := dockerStats.AvgDurationMs * (dockerStats.TotalRuns - 1)
		dockerStats.AvgDurationMs = (total + *result.DurationMs) / dockerStats.TotalRuns
	}
}

// updateK3sStats 更新 K3s 统计
func updateK3sStats(result K3sRunStatus) {
	compareStatsMu.Lock()
	defer compareStatsMu.Unlock()

	k3sStats.TotalRuns++
	k3sStats.LastRunStatus = result.Status

	switch result.Status {
	case "completed":
		k3sStats.SuccessCount++
	case "failed":
		k3sStats.FailureCount++
	case "timed_out":
		k3sStats.TimeoutCount++
	}

	if k3sStats.TotalRuns > 0 {
		k3sStats.SuccessRate = float64(k3sStats.SuccessCount) / float64(k3sStats.TotalRuns)
	}

	// 计算平均耗时
	if result.DurationMs != nil {
		total := k3sStats.AvgDurationMs * (k3sStats.TotalRuns - 1)
		k3sStats.AvgDurationMs = (total + *result.DurationMs) / k3sStats.TotalRuns
	}
}

// getCompareStats 获取对比统计
func getCompareStats() CompareStats {
	compareStatsMu.RLock()
	defer compareStatsMu.RUnlock()

	return CompareStats{
		Docker: *dockerStats,
		K3s:    *k3sStats,
	}
}

// CompareRunDefinition compare_run 工具：同时用两种引擎运行任务并对比
var CompareRunDefinition = &ToolDefinition{
	Spec: ToolSpec{
		Name: "compare_run",
		Description: "同时使用 Docker sandbox 和 K3s 两种引擎运行相同任务，对比稳定性和性能。" +
			"返回两者的执行结果和耗时对比。用于评估迁移到 K3s 的收益。",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"work_dir":        map[string]interface{}{"type": "string", "description": "任务代码所在目录的绝对路径"},
				"command":         map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}, "description": "容器内执行的命令及参数"},
				"memory_gb":       map[string]interface{}{"type": "number", "description": "申请的内存上限(GB),默认 1"},
				"cpu":             map[string]interface{}{"type": "number", "description": "申请的 CPU 核数上限,默认 1"},
				"timeout_minutes": map[string]interface{}{"type": "integer", "description": "运行时长上限(分钟),默认 30"},
			},
			"required": []string{"work_dir", "command"},
		},
	},
	Handler: func(ctx context.Context, args map[string]interface{}) string {
		type CompareResult struct {
			DockerResult SandboxRunStatus `json:"docker_result"`
			K3sResult    K3sRunStatus     `json:"k3s_result"`
			Winner       string           `json:"winner"`
			Comparison   string           `json:"comparison"`
		}

		result := CompareResult{
			Winner: "unknown",
		}

		// 解析参数
		dockerArgs, reason := parseRunArguments(args, projectRootForSandbox())
		if dockerArgs == nil {
			b, _ := json.Marshal(map[string]string{
				"status": "failed",
				"detail": "Docker 参数校验失败: " + reason,
			})
			return string(b)
		}

		k3sArgs, reason := parseK3sRunArguments(args)
		if k3sArgs == nil {
			b, _ := json.Marshal(map[string]string{
				"status": "failed",
				"detail": "K3s 参数校验失败: " + reason,
			})
			return string(b)
		}

		// 并行运行
		var wg sync.WaitGroup
		wg.Add(2)

		// Docker 任务
		go func() {
			defer wg.Done()
			result.DockerResult = runInSandbox(ctx, dockerArgs)
			remember(result.DockerResult)
			updateDockerStats(result.DockerResult)
		}()

		// K3s 任务
		go func() {
			defer wg.Done()
			if k3sEnabled {
				result.K3sResult = runInK3s(ctx, k3sArgs)
				rememberK3s(result.K3sResult)
				updateK3sStats(result.K3sResult)
			} else {
				result.K3sResult = K3sRunStatus{
					RunID:  "k3s-disabled",
					Status: "disabled",
					Detail: "K3S_ENABLED=false",
				}
			}
		}()

		wg.Wait()

		// 对比结果
		result.Comparison = compareResults(result.DockerResult, result.K3sResult)
		result.Winner = determineWinner(result.DockerResult, result.K3sResult)

		b, _ := json.Marshal(result)
		return string(b)
	},
	Title:   "对比运行",
	Summary: "同时用 Docker 和 K3s 运行任务并对比",
	Source:  SourceLocal,
	Service: ServiceSandbox,
}

// CompareStatsDefinition compare_stats 工具：查看双引擎统计对比
var CompareStatsDefinition = &ToolDefinition{
	Spec: ToolSpec{
		Name:        "compare_stats",
		Description: "查看 Docker sandbox 和 K3s 的历史运行统计对比（成功率、平均耗时等）。",
		Parameters:  map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
	},
	Handler: func(_ context.Context, _ map[string]interface{}) string {
		stats := getCompareStats()
		b, _ := json.Marshal(stats)
		return string(b)
	},
	Title:   "对比统计",
	Summary: "查看双引擎历史统计对比",
	Source:  SourceLocal,
	Service: ServiceSandbox,
}

// compareResults 对比两次运行的结果
func compareResults(docker SandboxRunStatus, k3s K3sRunStatus) string {
	var lines []string

	// 状态对比
	lines = append(lines, fmt.Sprintf("状态: Docker=%s, K3s=%s", docker.Status, k3s.Status))

	// 耗时对比
	if docker.DurationMs != nil && k3s.DurationMs != nil {
		diff := *k3s.DurationMs - *docker.DurationMs
		percentage := float64(diff) / float64(*docker.DurationMs) * 100
		lines = append(lines, fmt.Sprintf("耗时: Docker=%dms, K3s=%dms (差异 %+.1f%%)",
			*docker.DurationMs, *k3s.DurationMs, percentage))
	}

	// 退出码对比
	if docker.ExitCode != nil && k3s.ExitCode != nil {
		if *docker.ExitCode == *k3s.ExitCode {
			lines = append(lines, fmt.Sprintf("退出码: 一致 (%d)", *docker.ExitCode))
		} else {
			lines = append(lines, fmt.Sprintf("退出码: 不一致 (Docker=%d, K3s=%d)",
				*docker.ExitCode, *k3s.ExitCode))
		}
	}

	return fmt.Sprintf("%s", lines)
}

// determineWinner 判断哪个引擎表现更好
func determineWinner(docker SandboxRunStatus, k3s K3sRunStatus) string {
	// 都成功时比耗时
	if docker.Status == "completed" && k3s.Status == "completed" {
		if docker.DurationMs != nil && k3s.DurationMs != nil {
			if *docker.DurationMs < *k3s.DurationMs {
				return "docker (更快)"
			} else if *k3s.DurationMs < *docker.DurationMs {
				return "k3s (更快)"
			}
			return "平手 (耗时相同)"
		}
	}

	// 一个成功一个失败
	if docker.Status == "completed" && k3s.Status != "completed" {
		return "docker (K3s 失败)"
	}
	if k3s.Status == "completed" && docker.Status != "completed" {
		return "k3s (Docker 失败)"
	}

	// 都失败
	return "都失败"
}

// resetCompareStats 重置统计（测试用）
func resetCompareStats() {
	compareStatsMu.Lock()
	defer compareStatsMu.Unlock()
	dockerStats = &DockerStats{}
	k3sStats = &K3sStats{}
}

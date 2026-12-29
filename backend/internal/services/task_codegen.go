// task_codegen.go 大模型代码生成：根据模板引导 Prompt 和用户需求生成/修复 Python 任务代码。
package services

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/llm"
)

// codeGenClient 代码生成使用的 LLM 客户端接口（便于测试替换）。
type codeGenClient interface {
	Invoke(ctx context.Context, req llm.Request) (*llm.Response, error)
}

// TaskCodeGenerator 大模型任务代码生成器。
type TaskCodeGenerator struct {
	cfg   *config.Settings
	store *store.Store
}

// NewTaskCodeGenerator 创建代码生成器。
func NewTaskCodeGenerator(cfg *config.Settings, st *store.Store) *TaskCodeGenerator {
	return &TaskCodeGenerator{cfg: cfg, store: st}
}

// clientForUser 优先使用用户配置的模型端点，否则退回服务端默认端点。
func (g *TaskCodeGenerator) clientForUser(userID string, keyID int64) (codeGenClient, error) {
	if keyID > 0 {
		row, err := g.store.GetUserLLMKey(keyID, userID)
		if err == nil && row != nil {
			apiKey, decErr := DecryptLLMKey(g.cfg.AppSecret, row.ID, row.APIKeyCipher)
			if decErr != nil {
				return nil, fmt.Errorf("解密模型端点失败")
			}
			return llm.NewOpenAIClient(llm.Config{
				Provider: "openai_compatible",
				Model:    row.Model,
				APIKey:   apiKey,
				BaseURL:  row.BaseURL,
				Timeout:  time.Duration(g.cfg.LLMTimeout * float64(time.Second)),
			}), nil
		}
	}

	// 服务端默认端点
	if g.cfg.LLMAPIKey == "" || g.cfg.LLMBaseURL == "" {
		return nil, fmt.Errorf("未配置模型端点：请先在「模型」页添加端点，或由操作员配置 LLM_API_KEY/LLM_BASE_URL")
	}
	return llm.NewOpenAIClient(llm.Config{
		Provider: "openai_compatible",
		Model:    g.cfg.LLMModel,
		APIKey:   g.cfg.LLMAPIKey,
		BaseURL:  g.cfg.LLMBaseURL,
		Timeout:  time.Duration(g.cfg.LLMTimeout * float64(time.Second)),
	}), nil
}

// buildMessages 构造生成/修复代码的消息序列。
func buildMessages(template *models.TaskTemplate, requirement string, mode models.TaskMode, previousCode, failureLogs string) []llm.Message {
	guidance := template.Guidance
	if mode == models.TaskModeService {
		guidance = strings.ReplaceAll(guidance, "在断网的 Docker 容器中运行。注意：", "")
		guidance = strings.ReplaceAll(guidance, "容器无网络，", "")
		guidance = strings.ReplaceAll(guidance, "容器无网络。", "")
		guidance = strings.ReplaceAll(guidance, "不要访问网络；", "")
	}
	system := guidance +
		"\n通用要求：代码自包含、确定性、不要交互输入；输出尽量 print 关键结果；" +
		"不要读写 /work 之外的路径。"
	switch mode {
	case models.TaskModeRecurring:
		system += "循环计划由平台调度；Python 代码只执行一轮任务并退出，不要自己实现常驻循环或 sleep。"
	case models.TaskModeService:
		system += "这是持续在线服务，进程应持续运行并处理用户要求的重复工作；妥善处理中断信号和可恢复错误。只有需求明确需要行情/外部 API 时才访问对应网络服务，不要把密钥写进代码。预检只做静态编译，不会启动该进程。"
	default:
		system += "这是一次性任务，完成后应正常退出。不要访问网络。"
	}

	messages := []llm.Message{{Role: llm.RoleSystem, Content: system}}

	if previousCode != "" && failureLogs != "" {
		messages = append(messages,
			llm.Message{Role: llm.RoleUser, Content: "需求：" + requirement},
			llm.Message{Role: llm.RoleAssistant, Content: "```\n" + previousCode + "\n```"},
			llm.Message{Role: llm.RoleUser, Content: "以上代码执行失败，执行日志如下：\n" + failureLogs +
				"\n请修复代码中的问题，重新输出完整代码。只输出代码，用 ```python 包裹。"},
		)
	} else {
		messages = append(messages,
			llm.Message{Role: llm.RoleUser, Content: "任务需求：" + requirement + "\n请生成完整的 Python 代码。"},
		)
	}
	return messages
}

var codeFenceRe = regexp.MustCompile("(?s)```(?:python|py)?\\s*\n(.*?)```")

// extractCode 从模型回复中提取 Python 代码；无围栏时整段视为代码。
func extractCode(content string) string {
	if m := codeFenceRe.FindStringSubmatch(content); m != nil {
		return strings.TrimSpace(m[1])
	}
	return strings.TrimSpace(content)
}

// GenerateCode 调用大模型生成任务代码。
func (g *TaskCodeGenerator) GenerateCode(ctx context.Context, userID string, keyID int64,
	template *models.TaskTemplate, requirement string, mode models.TaskMode, previousCode, failureLogs string) (string, error) {

	client, err := g.clientForUser(userID, keyID)
	if err != nil {
		return "", err
	}

	resp, err := client.Invoke(ctx, llm.Request{
		Messages:    buildMessages(template, requirement, mode, previousCode, failureLogs),
		Temperature: 0.2,
	})
	if err != nil {
		return "", fmt.Errorf("调用大模型失败: %w", err)
	}
	code := extractCode(resp.Content)
	if code == "" {
		return "", fmt.Errorf("大模型未返回有效代码")
	}
	return code, nil
}

// GenerateTaskMode 识别任务生命周期，并为循环任务生成五字段 Cron 表达式。
// 返回的表达式由调用方校验。
func (g *TaskCodeGenerator) GenerateTaskMode(ctx context.Context, userID string, keyID int64, requirement string) (models.TaskMode, string, error) {
	client, err := g.clientForUser(userID, keyID)
	if err != nil {
		return "", "", err
	}
	resp, err := client.Invoke(ctx, llm.Request{
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "判断 Python 任务的生命周期，并严格只返回 JSON：{\"mode\":\"one_shot\",\"schedule\":\"\"}。mode 只能是 one_shot、recurring、service 其中之一。one_shot 表示执行一次后退出；recurring 表示按明确的时间计划反复启动、每次执行后退出，并将计划转换为标准五字段 Cron（分 时 日 月 周），按服务端本地时区解释；service 表示进程持续在线、例如行情监听/推送服务，schedule 必须为空。用户明确要求循环但计划不明确时 mode=recurring 且 schedule 为空。不要把一次性任务误判为循环。不要输出解释或 Markdown。"},
			{Role: llm.RoleUser, Content: requirement},
		},
		Temperature: 0,
	})
	if err != nil {
		return "", "", fmt.Errorf("识别任务运行方式失败: %w", err)
	}
	content := strings.TrimSpace(resp.Content)
	if strings.HasPrefix(content, "```") {
		if newline := strings.IndexByte(content, '\n'); newline >= 0 {
			content = content[newline+1:]
		}
		if fence := strings.LastIndex(content, "```"); fence >= 0 {
			content = content[:fence]
		}
	}
	var result struct {
		Mode     *string `json:"mode"`
		Schedule *string `json:"schedule"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(content)), &result); err != nil {
		return "", "", fmt.Errorf("Agent 返回的运行方式格式无效: %w", err)
	}
	if result.Mode == nil || result.Schedule == nil {
		return "", "", fmt.Errorf("Agent 返回的运行方式缺少必要字段")
	}
	mode := models.TaskMode(strings.TrimSpace(*result.Mode))
	if mode != models.TaskModeOneShot && mode != models.TaskModeRecurring && mode != models.TaskModeService {
		return "", "", fmt.Errorf("Agent 返回了不支持的运行方式: %s", mode)
	}
	return mode, strings.TrimSpace(*result.Schedule), nil
}

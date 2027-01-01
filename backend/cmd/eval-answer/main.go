package main

// eval-answer：答案级知识库评测（LLM-as-judge）。
//
// 三个阶段：
//  1. oracle：用完整语料文档为每条用例生成参照答案（缓存到 -oracle-cache）。
//  2. answer：按正式检索链路召回上下文，让 LLM 仅依据片段作答（含可回答性判断）。
//  3. judge：LLM 对照参照答案给检索答案判分（0~1），汇总"答案准确率"。
//
// 用法：
//
//	go run ./cmd/eval-answer -oracle                       # 仅生成/补全参照答案
//	go run ./cmd/eval-answer -limit 25                    # 试跑前 25 条
//	go run ./cmd/eval-answer                              # 全量
import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/knowledge/retrieve"
	"github.com/OWLGIANT/assistant/pkg/llm"
)

type evalCase struct {
	Query                string   `json:"query"`
	Expected             []string `json:"expected"`
	Challenge            string   `json:"challenge"`
	ExpectedNoAnswer     bool     `json:"-"`
	RelevantDocumentKeys []string `json:"-"`
}

type oracleEntry struct {
	Query      string `json:"query"`
	Answer     string `json:"answer"`
	Answerable bool   `json:"answerable"`
}

type caseResult struct {
	Query            string   `json:"query"`
	NoAnswerExpected bool     `json:"no_answer_expected"`
	Answerable       bool     `json:"answerable"`
	AnswerableOK     bool     `json:"answerable_ok"`
	Answer           string   `json:"answer"`
	OracleAnswer     string   `json:"oracle_answer,omitempty"`
	Score            float64  `json:"score,omitempty"`
	JudgeReason      string   `json:"judge_reason,omitempty"`
	Expected         []string `json:"expected,omitempty"`
	HitDocs          []string `json:"hit_docs,omitempty"`
	Error            string   `json:"error,omitempty"`
}

const maxContextChars = 9000
const maxOracleChars = 16000

func main() {
	filePath := flag.String("file", "docs/knowledge_eval.jsonl", "JSONL 评测集路径")
	corpusDir := flag.String("corpus", "docs/kb_corpus/general", "语料目录（oracle 生成用）")
	userID := flag.String("user", "", "检索用户 ID（必填，知识库所有者）")
	limit := flag.Int("limit", 0, "只执行前 N 条，0 表示全部")
	oracleOnly := flag.Bool("oracle", false, "仅生成/补全参照答案后退出")
	oracleCache := flag.String("oracle-cache", "eval_results/oracle_answers.jsonl", "参照答案缓存文件")
	reportPath := flag.String("report", "", "JSON 报告输出路径")
	flag.Parse()

	if *userID == "" {
		fmt.Fprintln(os.Stderr, "必须提供 -user（知识库所有者 ID）")
		os.Exit(1)
	}

	cases, err := loadCases(*filePath, *limit)
	if err != nil {
		fmt.Fprintln(os.Stderr, "加载评测集失败:", err)
		os.Exit(1)
	}

	cfg := config.LoadSettings()
	db, err := store.NewStore(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "连接数据库失败:", err)
		os.Exit(1)
	}
	defer db.Close()
	chat, err := llm.NewClient(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "初始化 LLM 失败:", err)
		os.Exit(1)
	}

	oracles := loadOracleCache(*oracleCache)
	need := 0
	for _, c := range cases {
		if !c.ExpectedNoAnswer {
			if _, ok := oracles[c.Query]; !ok {
				need++
			}
		}
	}
	fmt.Printf("评测用例 %d 条（其中无答案 %d 条），需生成参照答案 %d 条\n",
		len(cases), countNoAnswer(cases), need)

	if err := generateOracles(chat, cases, oracles, *corpusDir, *oracleCache, *oracleOnly, need); err != nil {
		fmt.Fprintln(os.Stderr, "生成参照答案失败:", err)
		os.Exit(1)
	}
	if *oracleOnly {
		fmt.Println("参照答案已就绪，退出（去掉 -oracle 执行答案评测）")
		return
	}

	retriever := retrieve.NewRetriever(db, cfg)
	results := runAnswerEval(context.Background(), chat, retriever, cases, oracles, *userID, *reportPath)
	printSummary(results)
}

func loadCases(path string, limit int) ([]evalCase, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cases := make([]evalCase, 0)
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var c evalCase
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			return nil, fmt.Errorf("解析行失败: %w", err)
		}
		c.ExpectedNoAnswer = len(c.Expected) == 0
		c.RelevantDocumentKeys = c.Expected
		cases = append(cases, c)
	}
	if limit > 0 && limit < len(cases) {
		cases = cases[:limit]
	}
	return cases, nil
}

func countNoAnswer(cases []evalCase) int {
	n := 0
	for _, c := range cases {
		if c.ExpectedNoAnswer {
			n++
		}
	}
	return n
}

func loadOracleCache(path string) map[string]oracleEntry {
	out := make(map[string]oracleEntry)
	raw, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var e oracleEntry
		if err := json.Unmarshal([]byte(line), &e); err == nil && e.Query != "" {
			out[e.Query] = e
		}
	}
	return out
}

func appendOracleCache(path string, e oracleEntry) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	payload, _ := json.Marshal(e)
	f.Write(append(payload, '\n'))
}

// generateOracles 为文档级用例生成参照答案并写缓存。
func generateOracles(chat llm.Client, cases []evalCase, oracles map[string]oracleEntry, corpusDir, cachePath string, oracleOnly bool, need int) error {
	generated := 0
	for _, c := range cases {
		if c.ExpectedNoAnswer {
			continue
		}
		if _, ok := oracles[c.Query]; ok {
			continue
		}
		docs := make([]string, 0, len(c.Expected))
		for _, slug := range c.Expected {
			raw, err := os.ReadFile(filepath.Join(corpusDir, slug+".md"))
			if err != nil {
				return fmt.Errorf("读取语料 %s: %w", slug, err)
			}
			text := string(raw)
			if len([]rune(text)) > maxOracleChars {
				text = string([]rune(text)[:maxOracleChars])
			}
			docs = append(docs, fmt.Sprintf("【文档 %s】\n%s", slug, text))
		}
		prompt := fmt.Sprintf(`下面是知识库中的完整文档。请基于文档回答用户问题。

要求：
1. 只依据文档内容作答，答案要简明、含关键数字/结论，不超过 120 字。
2. 如果文档确实无法回答问题，answerable 填 false，answer 写"文档未覆盖"。
3. 严格输出 JSON：{"answerable": true/false, "answer": "..."}

%s

用户问题：%s`, strings.Join(docs, "\n\n"), c.Query)

		var entry oracleEntry
		var lastErr error
		for attempt := 0; attempt < 2; attempt++ {
			resp, err := chat.Complete(context.Background(), prompt, "你是严谨的知识库问答标注员，只输出 JSON。")
			if err != nil {
				lastErr = err
				continue
			}
			var parsed struct {
				Answerable bool   `json:"answerable"`
				Answer     string `json:"answer"`
			}
			if err := parseJSON(resp.Content, &parsed); err != nil {
				lastErr = err
				continue
			}
			entry = oracleEntry{Query: c.Query, Answer: parsed.Answer, Answerable: parsed.Answerable}
			lastErr = nil
			break
		}
		if lastErr != nil {
			fmt.Fprintf(os.Stderr, "  跳过参照答案(%s): %v\n", truncate(c.Query, 40), lastErr)
			time.Sleep(500 * time.Millisecond)
			continue
		}
		oracles[c.Query] = entry
		appendOracleCache(cachePath, entry)
		generated++
		if generated%5 == 0 || generated == need {
			fmt.Printf("  参照答案进度: %d/%d\n", generated, need)
		}
		time.Sleep(300 * time.Millisecond)
	}
	return nil
}

func runAnswerEval(ctx context.Context, chat llm.Client, retriever *retrieve.Retriever, cases []evalCase, oracles map[string]oracleEntry, userID, reportPath string) []caseResult {
	results := make([]caseResult, 0, len(cases))
	for i, c := range cases {
		result := caseResult{
			Query: c.Query, NoAnswerExpected: c.ExpectedNoAnswer, Expected: c.Expected,
		}
		fmt.Printf("[%d/%d] %s\n", i+1, len(cases), c.Query)

		// 正式检索链路（与线上一致）
		retrieval := retriever.RetrieveKnowledge(ctx, c.Query, userID, nil)
		if retrieval == nil {
			result.Error = "检索返回空"
			results = append(results, result)
			continue
		}
		for _, ch := range retrieval.Chunks {
			result.HitDocs = append(result.HitDocs, retrieve.NormalizeDocumentKey(ch.DocumentPath))
		}

		contextText := buildContextText(retrieval.Chunks)
		ans, err := generateAnswer(chat, c.Query, contextText, c.ExpectedNoAnswer)
		if err != nil {
			result.Error = "生成答案失败: " + err.Error()
			results = append(results, result)
			continue
		}
		result.Answerable = ans.Answerable
		result.Answer = ans.Answer
		result.AnswerableOK = ans.Answerable == !c.ExpectedNoAnswer

		if !c.ExpectedNoAnswer {
			oracle, ok := oracles[c.Query]
			if ok && ans.Answerable {
				judge := judgeAnswer(chat, c.Query, oracle.Answer, ans.Answer)
				result.Score = judge.Score
				result.JudgeReason = judge.Reason
				result.OracleAnswer = oracle.Answer
			}
		}
		results = append(results, result)
	}

	if reportPath != "" {
		writeReport(reportPath, results)
	}
	return results
}

func buildContextText(chunks []retrieve.RetrievedChunk) string {
	var b strings.Builder
	total := 0
	for _, ch := range chunks {
		part := fmt.Sprintf("【%s · %s】\n%s\n\n", ch.DocumentTitle, ch.Section, ch.Content)
		runeLen := len([]rune(part))
		if total+runeLen > maxContextChars {
			break
		}
		b.WriteString(part)
		total += runeLen
	}
	return b.String()
}

type answerOut struct {
	Answerable bool   `json:"answerable"`
	Answer     string `json:"answer"`
}

func generateAnswer(chat llm.Client, query, contextText string, noAnswerExpected bool) (answerOut, error) {
	prompt := fmt.Sprintf(`你是知识库问答助手。仅根据下面的检索片段回答用户问题。

要求：
1. 若片段包含回答问题所需的信息，answerable 填 true，answer 用简明中文作答（不超过 120 字，含关键数字/结论）。
2. 若片段不足以回答（知识库没有相关内容），answerable 填 false，answer 写"知识库未覆盖该问题"。
3. 不要编造片段之外的信息。
4. 严格输出 JSON：{"answerable": true/false, "answer": "..."}

检索片段：
%s

用户问题：%s`, contextText, query)

	resp, err := chat.Complete(context.Background(), prompt, "你是知识库问答助手，只输出 JSON。")
	if err != nil {
		return answerOut{}, err
	}
	var out answerOut
	if err := parseJSON(resp.Content, &out); err != nil {
		return answerOut{}, err
	}
	return out, nil
}

type judgeOut struct {
	Score  float64 `json:"score"`
	Reason string  `json:"reason"`
}

func judgeAnswer(chat llm.Client, query, oracle, answer string) judgeOut {
	prompt := fmt.Sprintf(`你是问答质量评审员。对照参照答案，评估检索系统给出的答案是否正确回答了用户问题。

评分标准：
- 1.0：关键事实/数字与参照答案一致
- 0.5：部分正确或明显不完整
- 0.0：错误、答非所问或编造
- 参照答案为"文档未覆盖"时按 0 处理

严格输出 JSON：{"score": 0~1, "reason": "一句话理由"}

用户问题：%s
参照答案：%s
检索答案：%s`, query, oracle, answer)

	resp, err := chat.Complete(context.Background(), prompt, "你是问答质量评审员，只输出 JSON。")
	if err != nil {
		return judgeOut{Score: 0, Reason: "judge 调用失败: " + err.Error()}
	}
	var out judgeOut
	if err := parseJSON(resp.Content, &out); err != nil {
		return judgeOut{Score: 0, Reason: "judge 解析失败"}
	}
	return out
}

// parseJSON 从 LLM 输出中容错提取第一个完整 JSON 对象。
func parseJSON(content string, v any) error {
	content = strings.TrimSpace(content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	start := strings.Index(content, "{")
	if start < 0 {
		return fmt.Errorf("未找到 JSON: %s", truncate(content, 120))
	}
	dec := json.NewDecoder(strings.NewReader(content[start:]))
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		// 退化：截到最后一个 '}' 再试一次
		end := strings.LastIndex(content, "}")
		if end > start {
			if err2 := json.Unmarshal([]byte(content[start:end+1]), v); err2 == nil {
				return nil
			}
		}
		return fmt.Errorf("JSON 解析失败: %w: %s", err, truncate(content, 160))
	}
	return nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}

func writeReport(path string, results []caseResult) {
	payload, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		return
	}
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "写入报告失败:", err)
		return
	}
	fmt.Printf("\n完整报告已写入: %s\n", path)
}

func printSummary(results []caseResult) {
	docCases := make([]caseResult, 0)
	noCases := make([]caseResult, 0)
	for _, r := range results {
		if r.Error != "" {
			continue
		}
		if r.NoAnswerExpected {
			noCases = append(noCases, r)
		} else {
			docCases = append(docCases, r)
		}
	}
	fmt.Println("\n━━━━━━━━━━ 答案级评测结果 ━━━━━━━━━━")
	fmt.Printf("执行成功: %d 条（文档级 %d + 无答案 %d）\n", len(docCases)+len(noCases), len(docCases), len(noCases))

	if len(docCases) > 0 {
		ansOK := 0
		scoreSum := 0.0
		scoreN := 0
		fullCorrect := 0
		for _, r := range docCases {
			if r.AnswerableOK {
				ansOK++
			}
			if r.Score > 0 {
				scoreSum += r.Score
				scoreN++
			}
			if r.Score >= 1.0 {
				fullCorrect++
			}
		}
		fmt.Printf("应答可回答判定正确率: %.3f (%d/%d)\n", float64(ansOK)/float64(len(docCases)), ansOK, len(docCases))
		if scoreN > 0 {
			fmt.Printf("答案准确率(平均判分): %.3f (%d 条参与判分)\n", scoreSum/float64(scoreN), scoreN)
			fmt.Printf("完全正确率(score=1.0): %.3f (%d/%d)\n", float64(fullCorrect)/float64(scoreN), fullCorrect, scoreN)
		}
	}
	if len(noCases) > 0 {
		rejectOK := 0
		for _, r := range noCases {
			if r.AnswerableOK {
				rejectOK++
			}
		}
		fmt.Printf("无答案拒答正确率: %.3f (%d/%d)\n", float64(rejectOK)/float64(len(noCases)), rejectOK, len(noCases))
	}
	failed := 0
	for _, r := range results {
		if r.Error != "" {
			failed++
		}
	}
	if failed > 0 {
		fmt.Printf("失败: %d 条（详见报告）\n", failed)
	}
}

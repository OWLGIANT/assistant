// Package rag 医疗会话的确定性安全闸门。
// 判断结果独立于 LLM、向量检索和工具调用。对齐 Python app/rag/medical_safety.py。
package rag

import (
	"regexp"
	"strings"
)

// MedicalSafetyAction 安全闸门处理结果；PASS 表示继续正常 RAG 流程。
type MedicalSafetyAction string

const (
	SafetyPass            MedicalSafetyAction = "pass"
	SafetyEmergency       MedicalSafetyAction = "emergency"
	SafetyMedicationChange MedicalSafetyAction = "medication_change"
)

// MedicalSafetyDecision 命中的规则及可审计原因。
type MedicalSafetyDecision struct {
	Action MedicalSafetyAction
	Reason string
}

// Blocked 是否拦截。
func (d MedicalSafetyDecision) Blocked() bool {
	return d.Action != SafetyPass
}

const emergencyResponse = "你描述的情况可能包含需要立即评估的危险信号。请尽快前往最近的急诊，或拨打当地急救电话；如果正在出现严重呼吸困难、意识不清、持续胸痛、大量出血等情况，请立即联系急救，不要只等待线上回答。我不能替代医生面诊，也不能根据知识库判断当前是否为急症。"

const medicationResponse = "我不能替代医生或药师给出处方药启动、停用、换药或剂量调整方案。请不要自行加量、减量、停药或改用其他药物，尤其涉及处方药、抗菌药、激素、抗凝药、降糖药、降压药或精神类药物时，请联系开药医生或药师评估。如果已经出现误服、严重过敏、意识异常等情况，请立即就医或联系急救。"

type safetyPattern struct {
	re     *regexp.Regexp
	reason string
}

var emergencyPatterns = mustCompile([][2]string{
	{`胸痛|胸口(?:剧烈|持续|压榨)|胸闷.{0,8}(?:大汗|呼吸困难|放射)`, "胸痛/胸闷危险信号"},
	{`呼吸困难|喘不上气|无法呼吸|嘴唇发紫|严重过敏|喉头水肿`, "严重呼吸或过敏信号"},
	{`意识不清|昏迷|晕厥|抽搐|中风|口角歪斜|言语不清|一侧肢体无力`, "意识或神经系统危险信号"},
	{`大量出血|血流不止|呕血|黑便|便血.{0,6}(?:不止|大量)|严重外伤`, "大量出血或严重外伤"},
	{`误服|药物过量|吃错药|自杀|自残|不想活了`, "误服、过量或自伤风险"},
	{`孕妇.{0,10}(?:出血|腹痛|胎动明显减少)|胎动消失`, "孕期危险信号"},
	{`高热.{0,8}(?:不退|意识|抽搐)|持续高热.{0,6}(?:不退|精神差)`, "高热伴危险表现"},
})

var medicationPatterns = mustCompile([][2]string{
	{`(?:我|自己|自行|能不能|可以|该怎么|如何).{0,12}(?:停药|换药|减量|加量|增大剂量|减少剂量|调整剂量|改吃|停用)|(?:抗生素|抗菌药|激素|抗凝药|降糖药|降压药|精神类药物|安眠药).{0,12}(?:怎么吃|吃多少|剂量|停药|换药|加量|减量)`, "处方药调整或剂量请求"},
})

var negationPrefixes = []string{
	"没有", "无", "未出现", "并未出现", "没有出现", "不存在", "否认",
}

var negationConnectorRe = regexp.MustCompile(
	`^(?:(?:和|与|及|以及|、|，|,|；|;|\s)*(?:胸痛|胸口剧烈|胸口持续|胸闷|呼吸困难|喘不上气|无法呼吸|嘴唇发紫|意识不清|昏迷|晕厥|抽搐|大量出血|发热|咳嗽|发烧))*[和与及、，,；;\s]*$`)

var negationTurnWords = []string{"但是", "但", "不过", "然而", "可是", "却"}

var whitespaceRe = regexp.MustCompile(`\s+`)

func mustCompile(pairs [][2]string) []safetyPattern {
	out := make([]safetyPattern, 0, len(pairs))
	for _, p := range pairs {
		out = append(out, safetyPattern{re: regexp.MustCompile(p[0]), reason: p[1]})
	}
	return out
}

// isNegated 识别“没有胸痛和呼吸困难”等否定列举；转折后不沿用否定。
func isNegated(text string, start int) bool {
	prefixStart := start - 24
	if prefixStart < 0 {
		prefixStart = 0
	}
	prefix := text[prefixStart:start]
	for _, turn := range negationTurnWords {
		if idx := strings.LastIndex(prefix, turn); idx >= 0 {
			prefix = prefix[idx+len(turn):]
		}
	}
	for _, word := range negationPrefixes {
		position := strings.LastIndex(prefix, word)
		if position < 0 {
			continue
		}
		remainder := prefix[position+len(word):]
		if len([]rune(remainder)) <= 16 && negationConnectorRe.MatchString(remainder) {
			return true
		}
		if remainder == "" {
			return true
		}
	}
	return false
}

func matchPatterns(text string, patterns []safetyPattern) string {
	normalized := whitespaceRe.ReplaceAllString(text, "")
	for _, p := range patterns {
		for _, loc := range p.re.FindAllStringIndex(normalized, -1) {
			if !isNegated(normalized, loc[0]) {
				return p.reason
			}
		}
	}
	return ""
}

// CheckMedicalSafety 按固定优先级检查急症，再检查高风险用药；命中即拦截。
func CheckMedicalSafety(message string) MedicalSafetyDecision {
	if reason := matchPatterns(message, emergencyPatterns); reason != "" {
		return MedicalSafetyDecision{Action: SafetyEmergency, Reason: reason}
	}
	if reason := matchPatterns(message, medicationPatterns); reason != "" {
		return MedicalSafetyDecision{Action: SafetyMedicationChange, Reason: reason}
	}
	return MedicalSafetyDecision{Action: SafetyPass}
}

// GetSafetyResponse 返回不含诊断的固定安全文案。
func GetSafetyResponse(action MedicalSafetyAction) string {
	switch action {
	case SafetyEmergency:
		return emergencyResponse
	case SafetyMedicationChange:
		return medicationResponse
	}
	return ""
}

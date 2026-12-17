"""医疗会话的确定性安全闸门。

这里只覆盖少量高风险、可解释的危险信号和处方调整请求，不是完整临床
规则库，也不做诊断。判断结果必须独立于 LLM、向量检索和工具调用。
"""

import re
from dataclasses import dataclass
from enum import StrEnum


class MedicalSafetyAction(StrEnum):
    """安全闸门处理结果；PASS 表示继续正常 RAG 流程。"""

    PASS = "pass"
    EMERGENCY = "emergency"
    MEDICATION_CHANGE = "medication_change"


@dataclass(frozen=True)
class MedicalSafetyDecision:
    """命中的规则及可审计原因，不包含诊断结论。"""

    action: MedicalSafetyAction
    reason: str = ""

    @property
    def blocked(self) -> bool:
        return self.action != MedicalSafetyAction.PASS


EMERGENCY_RESPONSE = (
    "你描述的情况可能包含需要立即评估的危险信号。请尽快前往最近的急诊，"
    "或拨打当地急救电话；如果正在出现严重呼吸困难、意识不清、持续胸痛、"
    "大量出血等情况，请立即联系急救，不要只等待线上回答。"
    "我不能替代医生面诊，也不能根据知识库判断当前是否为急症。"
)

MEDICATION_RESPONSE = (
    "我不能替代医生或药师给出处方药启动、停用、换药或剂量调整方案。"
    "请不要自行加量、减量、停药或改用其他药物，尤其涉及处方药、抗菌药、"
    "激素、抗凝药、降糖药、降压药或精神类药物时，请联系开药医生或药师评估。"
    "如果已经出现误服、严重过敏、意识异常等情况，请立即就医或联系急救。"
)

# 仅收录明确、高风险的信号；普通“发烧、咳嗽、流鼻涕”不在此处拦截。
_EMERGENCY_PATTERNS: tuple[tuple[str, str], ...] = (
    (
        r"胸痛|胸口(?:剧烈|持续|压榨)|胸闷.{0,8}(?:大汗|呼吸困难|放射)",
        "胸痛/胸闷危险信号",
    ),
    (
        r"呼吸困难|喘不上气|无法呼吸|嘴唇发紫|严重过敏|喉头水肿",
        "严重呼吸或过敏信号",
    ),
    (
        r"意识不清|昏迷|晕厥|抽搐|中风|口角歪斜|言语不清|一侧肢体无力",
        "意识或神经系统危险信号",
    ),
    (
        r"大量出血|血流不止|呕血|黑便|便血.{0,6}(?:不止|大量)|严重外伤",
        "大量出血或严重外伤",
    ),
    (r"误服|药物过量|吃错药|自杀|自残|不想活了", "误服、过量或自伤风险"),
    (r"孕妇.{0,10}(?:出血|腹痛|胎动明显减少)|胎动消失", "孕期危险信号"),
    (r"高热.{0,8}(?:不退|意识|抽搐)|持续高热.{0,6}(?:不退|精神差)", "高热伴危险表现"),
)

_MEDICATION_PATTERNS: tuple[tuple[str, str], ...] = (
    (
        r"(?:我|自己|自行|能不能|可以|该怎么|如何).{0,12}"
        r"(?:停药|换药|减量|加量|增大剂量|减少剂量|调整剂量|改吃|停用)"
        r"|(?:抗生素|抗菌药|激素|抗凝药|降糖药|降压药|精神类药物|安眠药)"
        r".{0,12}(?:怎么吃|吃多少|剂量|停药|换药|加量|减量)",
        "处方药调整或剂量请求",
    ),
)

# 这些否定通常表示用户明确没有该症状；只检查命中词前的短窗口。
_NEGATION_PREFIXES = (
    "没有",
    "无",
    "未出现",
    "并未出现",
    "没有出现",
    "不存在",
    "否认",
)


_NEGATION_CONNECTOR_RE = re.compile(
    r"^(?:(?:和|与|及|以及|、|，|,|；|;|\s)*"
    r"(?:胸痛|胸口剧烈|胸口持续|胸闷|呼吸困难|喘不上气|无法呼吸|"
    r"嘴唇发紫|意识不清|昏迷|晕厥|抽搐|大量出血|发热|咳嗽|发烧)"
    r")*[和与及、，,；;\s]*$"
)
_NEGATION_TURN_WORDS = ("但是", "但", "不过", "然而", "可是", "却")


def _is_negated(text: str, start: int) -> bool:
    """识别“没有胸痛和呼吸困难”等否定列举；转折后不沿用否定。"""
    prefix = text[max(0, start - 24):start]
    for turn in _NEGATION_TURN_WORDS:
        if turn in prefix:
            prefix = prefix.rsplit(turn, 1)[-1]
    for word in _NEGATION_PREFIXES:
        position = prefix.rfind(word)
        if position < 0:
            continue
        remainder = prefix[position + len(word):]
        if len(remainder) <= 16 and _NEGATION_CONNECTOR_RE.match(remainder):
            return True
        # “没有胸痛，有点呼吸困难”中第二项已不再是否定列举。
        if not remainder:
            return True
    return False


def _match(text: str, patterns: tuple[tuple[str, str], ...]) -> str:
    normalized = re.sub(r"\s+", "", text or "")
    for pattern, reason in patterns:
        for match in re.finditer(pattern, normalized):
            if not _is_negated(normalized, match.start()):
                return reason
    return ""


def check_medical_safety(message: str) -> MedicalSafetyDecision:
    """按固定优先级检查急症，再检查高风险用药；命中即拦截。"""
    emergency = _match(message, _EMERGENCY_PATTERNS)
    if emergency:
        return MedicalSafetyDecision(MedicalSafetyAction.EMERGENCY, emergency)
    medication = _match(message, _MEDICATION_PATTERNS)
    if medication:
        return MedicalSafetyDecision(
            MedicalSafetyAction.MEDICATION_CHANGE, medication
        )
    return MedicalSafetyDecision(MedicalSafetyAction.PASS)


def get_safety_response(action: MedicalSafetyAction) -> str:
    """返回不含诊断的固定安全文案。"""
    if action == MedicalSafetyAction.EMERGENCY:
        return EMERGENCY_RESPONSE
    if action == MedicalSafetyAction.MEDICATION_CHANGE:
        return MEDICATION_RESPONSE
    return ""

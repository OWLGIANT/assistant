"""知识库领域包：集中定义领域枚举、回答约束和图谱抽取 Schema。

领域包只提供策略，不执行检索或安全判断；医疗高风险规则在独立安全模块中
由确定性代码执行，避免把安全边界交给提示词或大模型。
"""

from dataclasses import dataclass
from enum import StrEnum


class KnowledgeDomain(StrEnum):
    """知识库主领域；一个库只选择一个领域，混合资料应拆库。"""

    GENERAL = "general"
    PRODUCT_SUPPORT = "product_support"
    MEDICAL_HEALTH = "medical_health"
    GAME_GUIDE = "game_guide"


@dataclass(frozen=True)
class DomainProfile:
    """一个领域的回答、未命中、来源和图谱抽取约束。"""

    label: str
    answer_rules: str
    no_match_rules: str
    scope_rules: str
    entity_types: tuple[str, ...]
    relation_types: tuple[str, ...]
    extraction_rules: str = ""


_PROFILES: dict[KnowledgeDomain, DomainProfile] = {
    KnowledgeDomain.GENERAL: DomainProfile(
        label="通用资料",
        answer_rules=(
            "只依据已提供的资料整理答案，区分资料明确内容与合理的概括；"
            "不得编造资料中没有的数字、结论、承诺或事实。"
        ),
        no_match_rules=(
            "资料不足时明确说明未在知识库找到可靠依据，请用户补充更具体的信息；"
            "与资料无关的通用编程、计算和闲聊可正常回答。"
        ),
        scope_rules="资料存在适用范围、时间或版本差异时必须说明，不得拼接成单一结论。",
        entity_types=("人物", "组织", "产品", "规则", "概念", "事件", "地点", "时间"),
        relation_types=("相关", "包含", "属于", "适用于", "导致", "取决于", "发生于"),
    ),
    KnowledgeDomain.PRODUCT_SUPPORT: DomainProfile(
        label="产品售后",
        answer_rules=(
            "只能依据资料回答产品、价格、规则、售后和操作问题，不得编造承诺、数字或政策；"
            "涉及订单、账户和具体故障时，提示用户提供必要的型号、订单号或现象。"
        ),
        no_match_rules=(
            "未命中时不得猜测售后政策或承诺，先请用户补充产品型号、订单号或具体问题；"
            "仍无法确认时建议转人工。与业务资料无关的通用问题可正常回答。"
        ),
        scope_rules="不同型号、批次、活动时间和地区的规则可能不同，必须明确适用范围。",
        entity_types=(
            "产品", "型号", "备件", "费用", "售后规则", "操作步骤", "期限", "地区"
        ),
        relation_types=(
            "适用于", "包含", "取决于", "由承担", "需要条件", "导致", "操作是", "期限为"
        ),
    ),
    KnowledgeDomain.MEDICAL_HEALTH: DomainProfile(
        label="医疗健康",
        answer_rules=(
            "只能把资料用于健康科普、资料解释和就医风险提示，不得根据单一症状确诊，"
            "不得输出处方药剂量、停药、换药或替代治疗方案；不得承诺疗效。"
            "涉及急症、孕妇、儿童、老年人、肝肾功能异常或用药相互作用时，"
            "明确建议尽快联系医生、药师或线下医疗机构。"
        ),
        no_match_rules=(
            "未找到可靠医学资料时，不得给出诊断、病因判断或用药建议；"
            "应说明资料不足，并建议向医生、药师或正规医疗机构核实。"
            "与医疗资料无关的通用问题可正常回答。"
        ),
        scope_rules=(
            "必须区分资料来源、审核方、审核日期和适用人群；不同资料结论不一致时，"
            "不得合并成确定诊断或统一用药建议，应说明差异并建议专业评估。"
        ),
        entity_types=(
            "症状", "疾病", "药品", "检查", "治疗方式", "禁忌人群",
            "注意事项", "就医信号",
        ),
        relation_types=(
            "可能相关", "适用于", "禁忌", "慎用", "相互作用", "需要就医",
            "不建议自行使用", "适用于人群", "来源为",
        ),
        extraction_rules=(
            "不得把“可能相关”写成确诊或因果关系；不得抽取资料没有的剂量和疗效。"
            "高风险关系必须能在原文中直接找到明确依据。"
        ),
    ),
    KnowledgeDomain.GAME_GUIDE: DomainProfile(
        label="游戏攻略",
        answer_rules=(
            "依据资料解释角色、装备、关卡、任务、玩法和 Build，区分机制事实、"
            "版本调整与玩家经验；不得把旧版本数值当成当前版本结论。"
            "资料存在多种玩法时说明前提、优缺点和适用场景，不编造掉落率或强度排名。"
        ),
        no_match_rules=(
            "未命中时不得猜测当前版本机制、掉落率或任务条件；"
            "请用户补充游戏名称、版本、平台、角色或任务名称。"
            "与游戏资料无关的通用问题可正常回答。"
        ),
        scope_rules=(
            "必须优先说明游戏、版本、平台和更新日期；不同版本或平台的结论冲突时，"
            "分别列出，不得混合旧版本与当前版本机制。"
        ),
        entity_types=(
            "游戏", "版本", "平台", "角色", "装备", "关卡", "任务", "怪物",
            "技能", "奖励", "前置条件", "玩法流派",
        ),
        relation_types=(
            "掉落", "合成", "克制", "前置任务", "解锁条件", "适用于版本", "调整于版本",
            "属于", "推荐搭配", "奖励为",
        ),
        extraction_rules=(
            "版本号、平台、数值和任务条件必须逐字保留；不得把玩家经验写成官方机制，"
            "不得推测未提及的掉落来源或前置条件。"
        ),
    ),
}


def normalize_domain(value: str | KnowledgeDomain | None) -> KnowledgeDomain:
    """未知、空或历史值统一回退通用领域，避免旧数据导致请求失败。"""
    try:
        return KnowledgeDomain(value)
    except (ValueError, TypeError):
        return KnowledgeDomain.GENERAL


def get_domain_profile(value: str | KnowledgeDomain | None) -> DomainProfile:
    """读取领域包；未知值使用通用策略。"""
    return _PROFILES[normalize_domain(value)]


def domain_extraction_schema(value: str | KnowledgeDomain | None) -> str:
    """生成图谱抽取提示中的允许类型和额外约束。"""
    profile = get_domain_profile(value)
    return (
        f"允许的实体类型：{'、'.join(profile.entity_types)}。\n"
        f"允许的关系类型：{'、'.join(profile.relation_types)}。\n"
        f"{profile.extraction_rules}"
    )

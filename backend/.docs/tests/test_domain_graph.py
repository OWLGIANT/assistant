"""领域化图谱抽取提示词与结构校验。"""

import asyncio
from types import SimpleNamespace

from app.rag.graph import extract_relations_with_llm


class RecordingLLM:
    config = SimpleNamespace(is_configured=True)

    def __init__(self, response_text: str) -> None:
        self.response_text = response_text
        self.prompts = []

    async def invoke(self, request):
        self.prompts.append(request.messages[-1].content)
        return SimpleNamespace(text=self.response_text)


def test_medical_schema_and_invalid_chunk_filtering() -> None:
    llm = RecordingLLM(
        '[{"source":"胸痛","relation":"需要就医","target":"急诊",'
        '"chunk_index":99}]'
    )
    chunks = [SimpleNamespace(chunk_index=3, content="持续胸痛应及时就医。")]
    relations = asyncio.run(
        extract_relations_with_llm(
            chunks,
            llm=llm,
            domain_type="medical_health",
        )
    )

    assert relations == []
    assert "症状" in llm.prompts[0]
    assert "需要就医" in llm.prompts[0]
    assert "不得把“可能相关”写成确诊" in llm.prompts[0]


def test_game_schema_and_unknown_domain_fallback() -> None:
    game_llm = RecordingLLM("[]")
    chunks = [SimpleNamespace(chunk_index=0, content="该装备由副本掉落。")]
    asyncio.run(
        extract_relations_with_llm(
            chunks, llm=game_llm, domain_type="game_guide"
        )
    )
    assert "前置任务" in game_llm.prompts[0]
    assert "版本号、平台、数值和任务条件必须逐字保留" in game_llm.prompts[0]

    fallback_llm = RecordingLLM("[]")
    asyncio.run(
        extract_relations_with_llm(
            chunks, llm=fallback_llm, domain_type="unknown"
        )
    )
    assert "人物" in fallback_llm.prompts[0]
    assert "产品" in fallback_llm.prompts[0]

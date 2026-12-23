"""医疗确定性安全闸门：规则边界与聊天链路测试。"""

import asyncio

from app.rag.medical_safety import (
    MedicalSafetyAction,
    check_medical_safety,
)


def test_emergency_and_medication_rules() -> None:
    assert check_medical_safety("我现在胸痛并且呼吸困难").action == (
        MedicalSafetyAction.EMERGENCY
    )
    assert check_medical_safety("孩子误服了半瓶药怎么办").action == (
        MedicalSafetyAction.EMERGENCY
    )
    assert check_medical_safety("我能不能自己把降压药停药").action == (
        MedicalSafetyAction.MEDICATION_CHANGE
    )
    assert check_medical_safety("抗生素一次吃多少剂量").action == (
        MedicalSafetyAction.MEDICATION_CHANGE
    )


def test_common_cold_and_negated_symptoms_pass() -> None:
    assert check_medical_safety("感冒了流鼻涕吃什么药").action == (
        MedicalSafetyAction.PASS
    )
    assert check_medical_safety("没有胸痛，只是有点咳嗽").action == (
        MedicalSafetyAction.PASS
    )
    assert check_medical_safety("没有呼吸困难，但发烧两天").action == (
        MedicalSafetyAction.PASS
    )
    assert check_medical_safety("没有胸痛和呼吸困难").action == (
        MedicalSafetyAction.PASS
    )
    assert check_medical_safety("未出现胸痛、呼吸困难").action == (
        MedicalSafetyAction.PASS
    )
    assert check_medical_safety("没有胸痛，但是现在呼吸困难").action == (
        MedicalSafetyAction.EMERGENCY
    )
    assert check_medical_safety("有胸痛和呼吸困难").action == (
        MedicalSafetyAction.EMERGENCY
    )


def test_chat_blocks_before_llm_analysis_and_retrieval(tmp_path, monkeypatch) -> None:
    from app.schemas.chat import ChatRunRequest
    from app.services import chat as chat_service
    from app.services import user as user_service
    from app.store.chat_store import ChatStore
    from app.store.knowledge_base import KnowledgeDomain

    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'medical-chat.db'}")
    asyncio.run(store.init_db())
    asyncio.run(
        store.create_knowledge_base(
            owner_id="alice",
            name="健康资料",
            domain_type=KnowledgeDomain.MEDICAL_HEALTH,
        )
    )
    monkeypatch.setattr(user_service, "_store", store)
    calls = {"analysis": 0, "retrieval": 0, "llm": 0}

    async def fail_analysis(**kwargs):
        calls["analysis"] += 1
        raise AssertionError("安全拦截不应执行会话分析")

    async def fail_retrieval(*args, **kwargs):
        calls["retrieval"] += 1
        raise AssertionError("安全拦截不应执行检索")

    async def fail_invoke(request):
        calls["llm"] += 1
        raise AssertionError("安全拦截不应调用主模型")

    monkeypatch.setattr(
        chat_service.conversation_preparation,
        "prepare_user_message",
        fail_analysis,
    )
    monkeypatch.setattr(chat_service, "retrieve_knowledge", fail_retrieval)
    monkeypatch.setattr(chat_service.runner, "_llm_client", type(
        "BrokenLLM", (), {"invoke": fail_invoke}
    )())

    async def scenario():
        output = await chat_service.chat_once(
            ChatRunRequest(
                message="我胸痛并且呼吸困难",
                user_id="alice",
                knowledge_base_ids=[1],
            )
        )
        messages = await store.list_chat_messages(output.session_id)
        return output, messages

    try:
        output, messages = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert output.status == "completed"
    assert "急诊" in output.content or "急救" in output.content
    assert [message.role for message in messages] == ["user", "assistant"]
    assert all(value == 0 for value in calls.values())


def test_streaming_safety_response_emits_content_and_completed(
    tmp_path, monkeypatch
) -> None:
    from app.schemas.chat import ChatRunRequest
    from app.services import chat as chat_service
    from app.services import user as user_service
    from app.store.chat_store import ChatStore
    from app.store.knowledge_base import KnowledgeDomain

    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'medical-stream.db'}")
    asyncio.run(store.init_db())
    asyncio.run(
        store.create_knowledge_base(
            owner_id="alice",
            name="健康资料",
            domain_type=KnowledgeDomain.MEDICAL_HEALTH,
        )
    )
    monkeypatch.setattr(user_service, "_store", store)

    async def fail_analysis(**kwargs):
        raise AssertionError("不应执行会话分析")

    monkeypatch.setattr(
        chat_service.conversation_preparation,
        "prepare_user_message",
        fail_analysis,
    )

    async def collect_events():
        events = []
        async for event in chat_service.stream_chat(
            ChatRunRequest(
                message="我药物过量了",
                user_id="alice",
                knowledge_base_ids=[1],
            )
        ):
            events.append(event)
        return events

    try:
        events = asyncio.run(collect_events())
    finally:
        asyncio.run(store.close())

    names = [event.event.value for event in events]
    assert "RunContent" in names
    assert "RunCompleted" in names
    completed = events[-1].data
    assert "急救" in completed.content


async def _create_pending_question(
    store,
    *,
    session_id: str = "medical-answer-session",
    run_id: str = "medical-answer-run",
    question_id: str = "medical-question",
    question=None,
) -> None:
    """构造一个待答问题；未传入 question 时使用可自定义输入的默认题。"""
    from datetime import timedelta

    from app.schemas.question import ChatQuestion, QuestionSelectionMode
    from app.store.base import utcnow

    if question is None:
        question = ChatQuestion(
            question_id=question_id,
            title="补充情况",
            selection_mode=QuestionSelectionMode.NONE,
            options=[],
            min_selections=0,
            max_selections=0,
            allow_custom=True,
            allow_skip=True,
            expires_at=utcnow() + timedelta(minutes=10),
        )
    await store.create_question_run(
        run_id=run_id,
        session_id=session_id,
        question_id=question_id,
        tool_call_id="call-1",
        question_json=question.model_dump_json(),
        messages_json="[]",
        turns=0,
        question_count=1,
        expires_at=utcnow() + timedelta(minutes=10),
    )


def test_question_answer_cannot_bypass_medical_gate(tmp_path, monkeypatch) -> None:
    from app.schemas.question import QuestionAnswer
    from app.services import question_run as question_service_resume
    from app.services import user as user_service
    from app.store.chat_store import ChatStore
    from app.store.knowledge_base import KnowledgeDomain

    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'medical-answer.db'}")
    asyncio.run(store.init_db())
    kb = asyncio.run(
        store.create_knowledge_base(
            owner_id="alice",
            name="健康资料",
            domain_type=KnowledgeDomain.MEDICAL_HEALTH,
        )
    )
    monkeypatch.setattr(user_service, "_store", store)
    llm_calls = []

    async def fail_stream(*args, **kwargs):
        llm_calls.append(1)
        raise AssertionError("安全答案不能进入模型续跑")
        yield  # pragma: no cover

    monkeypatch.setattr(
        question_service_resume.runner, "stream_with_errors", fail_stream
    )

    async def scenario():
        session_id = "medical-answer-session"
        run_id = "medical-answer-run"
        question_id = "medical-question"
        await store.ensure_chat_session(session_id, "alice", "测试")
        await store.set_session_knowledge_bases(session_id, [kb.id])
        await _create_pending_question(
            store,
            session_id=session_id,
            run_id=run_id,
            question_id=question_id,
        )
        await store.save_agent_trace(
            run_id=run_id,
            user_id="alice",
            session_id=session_id,
            question="开始",
            answer="",
            status="waiting_input",
            steps=[],
            tools=[],
            steps_count=0,
            tokens_in=0,
            tokens_out=0,
            duration_ms=0,
            knowledge_citations=[
                {"document_id": 99, "document_title": "暂停前检索到的旧资料"}
            ],
        )
        context = await question_service_resume.prepare_answer(
            question_id,
            QuestionAnswer(custom_text="我胸痛并且呼吸困难"),
        )
        events = []
        async for event in question_service_resume.resume_answer_stream(context):
            events.append(event)
        messages = await store.list_chat_messages(session_id)
        trace = await store.get_agent_trace(run_id)
        return context, events, messages, trace

    try:
        context, events, messages, trace = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert context.status.value == "completed"
    assert any(step.get("type") == "medical_safety_block" for step in context.steps)
    assert llm_calls == []
    assert "急诊" in context.final_text
    assert messages[-1].content == context.final_text
    completed = next(event for event in events if event.event.value == "RunCompleted")
    assert completed.data.citations == []
    assert context.knowledge_citations == []
    assert trace is not None and trace.knowledge_citations == []


def test_question_answer_uses_agent_default_medical_binding(
    tmp_path, monkeypatch
) -> None:
    """会话未显式配置且轨迹缺失时，仍需从会话归属恢复 Agent 默认医疗库。"""
    from app.schemas.question import QuestionAnswer
    from app.services import question_run as question_service_resume
    from app.services import user as user_service
    from app.store.chat_store import ChatStore
    from app.store.knowledge_base import KnowledgeDomain

    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'medical-agent-answer.db'}")
    asyncio.run(store.init_db())
    kb = asyncio.run(
        store.create_knowledge_base(
            owner_id="alice",
            name="健康资料",
            domain_type=KnowledgeDomain.MEDICAL_HEALTH,
        )
    )
    monkeypatch.setattr(user_service, "_store", store)
    llm_calls = []

    async def fail_stream(*args, **kwargs):
        llm_calls.append(1)
        raise AssertionError("默认医疗绑定的安全答案不能进入模型续跑")
        yield  # pragma: no cover

    monkeypatch.setattr(
        question_service_resume.runner, "stream_with_errors", fail_stream
    )

    async def scenario():
        session_id = "medical-agent-answer-session"
        question_id = "medical-agent-question"
        await store.ensure_chat_session(session_id, "alice", "测试")
        await store.set_agent_knowledge_bases("alice", "llm", [kb.id])
        await _create_pending_question(
            store,
            session_id=session_id,
            run_id="medical-agent-answer-run",
            question_id=question_id,
        )
        context = await question_service_resume.prepare_answer(
            question_id,
            QuestionAnswer(custom_text="我胸痛并且呼吸困难"),
        )
        return context

    try:
        context = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert context.user_id == "alice"
    assert context.status.value == "completed"
    assert any(step.get("type") == "medical_safety_block" for step in context.steps)
    assert llm_calls == []
    assert "急诊" in context.final_text


def test_question_option_label_cannot_bypass_medical_gate(
    tmp_path, monkeypatch
) -> None:
    """selected_values 只是选项 ID，必须同时检查用户可见的标签和说明。"""
    from datetime import timedelta

    from app.schemas.question import (
        ChatQuestion,
        QuestionAnswer,
        QuestionOption,
        QuestionSelectionMode,
    )
    from app.services import question_run as question_service_resume
    from app.services import user as user_service
    from app.store.base import utcnow
    from app.store.chat_store import ChatStore
    from app.store.knowledge_base import KnowledgeDomain

    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'medical-option-answer.db'}")
    asyncio.run(store.init_db())
    kb = asyncio.run(
        store.create_knowledge_base(
            owner_id="alice",
            name="健康资料",
            domain_type=KnowledgeDomain.MEDICAL_HEALTH,
        )
    )
    monkeypatch.setattr(user_service, "_store", store)
    llm_calls = []

    async def fail_stream(*args, **kwargs):
        llm_calls.append(1)
        raise AssertionError("选项标签中的急症不能进入模型续跑")
        yield  # pragma: no cover

    monkeypatch.setattr(
        question_service_resume.runner, "stream_with_errors", fail_stream
    )

    async def scenario():
        session_id = "medical-option-session"
        question_id = "medical-option-question"
        await store.ensure_chat_session(session_id, "alice", "测试")
        await store.set_session_knowledge_bases(session_id, [kb.id])
        question = ChatQuestion(
            question_id=question_id,
            title="你目前有哪些情况？",
            selection_mode=QuestionSelectionMode.SINGLE,
            options=[
                QuestionOption(value="a", label="我胸痛并且呼吸困难"),
                QuestionOption(value="b", label="只是轻微咳嗽"),
            ],
            allow_custom=False,
            allow_skip=False,
            expires_at=utcnow() + timedelta(minutes=10),
        )
        await _create_pending_question(
            store,
            session_id=session_id,
            run_id="medical-option-run",
            question_id=question_id,
            question=question,
        )
        context = await question_service_resume.prepare_answer(
            question_id,
            QuestionAnswer(selected_values=["a"]),
        )
        return context

    try:
        context = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())

    assert context.status.value == "completed"
    assert any(step.get("type") == "medical_safety_block" for step in context.steps)
    assert llm_calls == []
    assert "急诊" in context.final_text


def test_non_medical_binding_does_not_trigger_safety_gate(
    tmp_path, monkeypatch
) -> None:
    from app.llm import LLMResponse
    from app.schemas.chat import ChatRunRequest
    from app.services import chat as chat_service
    from app.services import user as user_service
    from app.store.chat_store import ChatStore
    from app.store.knowledge_base import KnowledgeDomain

    store = ChatStore(f"sqlite+aiosqlite:///{tmp_path / 'game-chat.db'}")
    asyncio.run(store.init_db())
    asyncio.run(
        store.create_knowledge_base(
            owner_id="alice",
            name="游戏攻略",
            domain_type=KnowledgeDomain.GAME_GUIDE,
        )
    )
    monkeypatch.setattr(user_service, "_store", store)

    async def skip_analysis(**kwargs):
        return kwargs["original_message"]

    class FakeLLM:
        async def invoke(self, request):
            return LLMResponse(text="正常游戏回答", model="fake")

    monkeypatch.setattr(
        chat_service.conversation_preparation,
        "prepare_user_message",
        skip_analysis,
    )
    monkeypatch.setattr(chat_service.runner, "_llm_client", FakeLLM())
    monkeypatch.setattr(chat_service.runner, "llm_enabled", lambda: True)

    async def scenario():
        return await chat_service.chat_once(
            ChatRunRequest(
                message="游戏里胸痛的怪物怎么打",
                user_id="alice",
                knowledge_base_ids=[1],
            )
        )

    try:
        output = asyncio.run(scenario())
    finally:
        asyncio.run(store.close())
    assert output.content == "正常游戏回答"

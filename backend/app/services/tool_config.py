"""工具与 MCP 配置业务：清单生成、三级开关解析和运行时策略。"""

import json
from dataclasses import dataclass, field
from datetime import datetime

from app.core.config import get_settings
from app.core.logging import get_logger
from app.llm import LLMToolSpec
from app.schemas.tool import (
    ToolCategoryItem,
    ToolConfigResponse,
    ToolConfigScope,
    ToolConfigUpdateRequest,
    ToolItem,
    ToolServiceItem,
)
from app.store.tool_config import ToolConfigChangeRecord
from app.tool import ToolServiceId, ToolSource, all_tools
from app.tool.base import ToolDefinition

logger = get_logger(__name__)


@dataclass(frozen=True)
class CategoryMeta:
    """工具来源分类的管理台展示信息。"""

    name:        str  # 分类名称
    description: str  # 分类用途说明


@dataclass(frozen=True)
class ServiceMeta:
    """本地能力组或远程 MCP 服务的展示信息。"""

    name:        str         # 服务名称
    source:      ToolSource  # 本地或 MCP
    description: str         # 服务用途说明


# 默认开启，实际是否可调用仍取决于密钥与父级开关。
CATEGORY_META: dict[str, CategoryMeta] = {
    ToolSource.LOCAL.value: CategoryMeta(
        name="内置工具",
        description="运行在后端进程内的对话与交互能力",
    ),
    ToolSource.MCP.value: CategoryMeta(
        name="MCP 服务",
        description="通过 Model Context Protocol 连接的外部工具服务",
    ),
}

# 后续新增 MCP server 时在此补充名称与说明。
SERVICE_META: dict[str, ServiceMeta] = {
    ToolServiceId.INTERACTION.value: ServiceMeta(
        name="对话交互",
        source=ToolSource.LOCAL,
        description="结构化提问、用户确认与信息补充",
    ),
    ToolServiceId.BOCHA_SEARCH.value: ServiceMeta(
        name="博查搜索",
        source=ToolSource.MCP,
        description="国内可直连的网页实时搜索 MCP 服务",
    ),
    ToolServiceId.SANDBOX.value: ServiceMeta(
        name="沙箱任务",
        source=ToolSource.LOCAL,
        description="断网且内存/CPU/时长受限的一次性容器任务执行",
    ),
}

_DEFAULT_ENABLED = True
_DISABLED_MESSAGE = "该工具已被停用或当前不可用，请基于已有信息继续回答，不要重复调用。"


def _setting_ready(setting_name: str) -> bool:
    """检查工具依赖的运行配置是否已填写；布尔配置也按真值处理。"""
    if not setting_name:
        return True
    return bool(getattr(get_settings(), setting_name, ""))


def unavailable_reason(definition: ToolDefinition) -> str:
    """返回管理台展示的运行条件缺失原因；可用时为空串。"""
    setting = definition.required_setting
    if not setting or _setting_ready(setting):
        return ""
    if setting == "bocha_api_key":
        return "BOCHA_API_KEY 未配置，请在后端环境变量中填写后重启服务"
    return f"运行配置 {setting} 尚未就绪"


@dataclass
class ToolPolicy:
    """一次聊天运行开始时的工具开关快照。

    overrides 的键为 (scope, target)，值为用户保存的开关。
    load_succeeded=False 时拒绝全部工具，避免数据库异常时绕过用户停用选择。
    """

    overrides:      dict[tuple[str, str], bool] = field(default_factory=dict)
    load_succeeded: bool = True

    def _enabled(self, scope: ToolConfigScope, target: str) -> bool:
        if not self.load_succeeded:
            return False
        return self.overrides.get((scope.value, target), _DEFAULT_ENABLED)

    def is_user_enabled(self, definition: ToolDefinition) -> bool:
        """只判断三级用户选择；执行拦截不依赖密钥探测结果。"""
        return (
            self._enabled(ToolConfigScope.CATEGORY, definition.source.value)
            and self._enabled(ToolConfigScope.SERVICE, definition.service.value)
            and self._enabled(ToolConfigScope.TOOL, definition.spec.name)
        )

    def allows_name(self, name: str) -> bool:
        """按工具名判断用户策略是否允许执行；未知工具交给注册表拒绝。"""
        definition = next(
            (item for item in all_tools() if item.spec.name == name), None
        )
        return definition is not None and self.is_user_enabled(definition)

    def is_enabled(self, definition: ToolDefinition) -> bool:
        """综合三级选择及运行依赖，决定是否向模型声明该工具。"""
        return self.is_user_enabled(definition) and not unavailable_reason(definition)

    def enabled_specs(self) -> list[LLMToolSpec]:
        """返回本轮允许注入模型的工具 Schema。"""
        return [item.spec for item in all_tools() if self.is_enabled(item)]

    def rejection(self, name: str) -> str:
        """生成确定性的停用结果；不暴露内部配置或密钥信息。"""
        definition = next(
            (item for item in all_tools() if item.spec.name == name), None
        )
        message = f"未知工具: {name}" if definition is None else _DISABLED_MESSAGE
        return json.dumps({"error": message}, ensure_ascii=False)


def _overrides(rows) -> dict[tuple[str, str], bool]:
    return {(row.scope, row.target): row.enabled for row in rows}


def _policy_from_rows(rows) -> ToolPolicy:
    return ToolPolicy(overrides=_overrides(rows), load_succeeded=True)


async def load_policy(user_id: str) -> ToolPolicy:
    """聊天开始前加载用户策略；读取失败时安全停用全部工具。"""
    from app.services.user import get_store

    if not user_id:
        return ToolPolicy()
    try:
        rows = await get_store().list_tool_configs(user_id)
        return _policy_from_rows(rows)
    except Exception:
        logger.info(
            "工具配置加载失败，本轮停用全部工具 user_id=%s",
            user_id,
            exc_info=True,
        )
        return ToolPolicy(load_succeeded=False)


def _validate_changes(changes) -> list[ToolConfigChangeRecord]:
    """拒绝未知层级或目标，防止前端写入永远不会生效的配置。"""
    category_targets = set(CATEGORY_META)
    service_targets = set(SERVICE_META)
    tool_targets = {item.spec.name for item in all_tools()}
    valid_targets = {
        ToolConfigScope.CATEGORY: category_targets,
        ToolConfigScope.SERVICE: service_targets,
        ToolConfigScope.TOOL: tool_targets,
    }

    validated = []
    for change in changes:
        targets = valid_targets[change.scope]
        if change.target not in targets:
            raise ValueError(f"未知的配置目标: {change.scope.value}/{change.target}")
        validated.append(
            {
                "scope": change.scope.value,
                "target": change.target,
                "enabled": change.enabled,
            }
        )
    return validated


def build_response(user_id: str, rows) -> ToolConfigResponse:
    """根据注册表、用户覆盖项和运行环境生成完整管理台快照。"""
    policy = _policy_from_rows(rows)
    definitions = all_tools()
    tool_items: list[ToolItem] = []

    for definition in definitions:
        category_enabled = policy._enabled(
            ToolConfigScope.CATEGORY, definition.source.value
        )
        service_enabled = policy._enabled(
            ToolConfigScope.SERVICE, definition.service.value
        )
        tool_enabled = policy._enabled(
            ToolConfigScope.TOOL, definition.spec.name
        )
        reason = unavailable_reason(definition)
        tool_items.append(
            ToolItem(
                name=definition.spec.name,
                title=definition.title or definition.spec.name,
                description=definition.summary or definition.spec.description,
                source=definition.source.value,
                service=definition.service.value,
                enabled=tool_enabled,
                category_enabled=category_enabled,
                service_enabled=service_enabled,
                available=not reason,
                effective_enabled=(
                    category_enabled
                    and service_enabled
                    and tool_enabled
                    and not reason
                ),
                unavailable_reason=reason,
                input_schema=definition.spec.parameters,
            )
        )

    service_items = []
    for service_id, meta in SERVICE_META.items():
        related = [item for item in tool_items if item.service == service_id]
        if not related:
            continue
        service_reasons = [
            item.unavailable_reason for item in related if item.unavailable_reason
        ]
        service_items.append(
            ToolServiceItem(
                id=service_id,
                name=meta.name,
                description=meta.description,
                source=meta.source.value,
                enabled=policy._enabled(ToolConfigScope.SERVICE, service_id),
                available=any(item.available for item in related),
                unavailable_reason="" if any(item.available for item in related)
                else (service_reasons[0] if service_reasons else "服务暂无可用工具"),
                tool_count=len(related),
                active_count=sum(item.effective_enabled for item in related),
            )
        )

    category_items = []
    for source, meta in CATEGORY_META.items():
        related = [item for item in tool_items if item.source == source]
        if not related:
            continue
        category_items.append(
            ToolCategoryItem(
                source=source,
                name=meta.name,
                description=meta.description,
                enabled=policy._enabled(ToolConfigScope.CATEGORY, source),
                service_count=len({item.service for item in related}),
                tool_count=len(related),
                active_count=sum(item.effective_enabled for item in related),
            )
        )

    updated_at: datetime | None = max(
        (row.updated_at for row in rows), default=None
    )
    return ToolConfigResponse(
        user_id=user_id,
        categories=category_items,
        services=service_items,
        tools=tool_items,
        updated_at=updated_at,
    )


async def get_config(user_id: str) -> ToolConfigResponse:
    """读取配置；未保存过的目标全部返回默认开启。"""
    from app.services.user import get_store

    if not user_id:
        return build_response(user_id, [])
    rows = await get_store().list_tool_configs(user_id)
    return build_response(user_id, rows)


async def update_config(
    user_id: str, request: ToolConfigUpdateRequest
) -> ToolConfigResponse:
    """局部合并保存一项或多项开关，并返回最新完整快照。"""
    from fastapi import HTTPException

    from app.services.user import get_store

    if not user_id:
        raise HTTPException(status_code=422, detail="保存工具配置需要用户身份")
    try:
        changes = _validate_changes(request.changes)
    except ValueError as exc:
        raise HTTPException(status_code=422, detail=str(exc)) from exc
    rows = await get_store().upsert_tool_configs(user_id, changes)
    return build_response(user_id, rows)


async def reset_config(user_id: str) -> ToolConfigResponse:
    """删除用户覆盖项，恢复全部默认开关。"""
    from fastapi import HTTPException

    from app.services.user import get_store

    if not user_id:
        raise HTTPException(status_code=422, detail="重置工具配置需要用户身份")
    store = get_store()
    await store.delete_tool_configs(user_id)
    return build_response(user_id, [])

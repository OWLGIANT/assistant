"""ChatStore 门面:组装各表 Store 混入 + 建库/关库——调用方只 import 它。"""

from sqlalchemy.ext.asyncio import (  # 外部(SQLAlchemy 异步扩展):引擎与会话工厂
    async_sessionmaker,
    create_async_engine,
)

from .base import Base  # 内部:模型基类(建表时按它统一注册)
from .question_run import QuestionRunStoreMixin  # 内部:待答问题运行态
from .session import SessionStoreMixin  # 内部:会话与聊天消息
from .trace import TraceStoreMixin  # 内部:Agent 运行轨迹
from .usage import UsageStoreMixin  # 内部:Token 用量台账
from .user import UserStoreMixin  # 内部:用户表 SQL 操作


class ChatStore(
    UserStoreMixin,
    QuestionRunStoreMixin,
    SessionStoreMixin,
    TraceStoreMixin,
    UsageStoreMixin,
):
    """存储门面:各表 Store 混入共用同一个异步会话工厂。

    等价于 Go 把多个文件的 SQL 方法组装到同一个 Store struct 上。
    """

    def __init__(self, database_url: str) -> None:
        # 引擎:持有一个连接池;会话工厂:每次操作开一个短会话
        engine = create_async_engine(database_url, echo=False)
        self._session = async_sessionmaker(engine, expire_on_commit=False)
        self._engine = engine

    async def init_db(self) -> None:
        """建库:按已注册的模型创建所有表(已存在则跳过,开发态用)。"""
        # import ORM 模型是为了确保它们注册进 Base.metadata
        from .question_run import QuestionRun  # noqa: F401
        from .session import ChatMessage, ChatSession  # noqa: F401
        from .trace import AgentTrace  # noqa: F401
        from .usage import UsageRow  # noqa: F401
        from .user import User  # noqa: F401

        async with self._engine.begin() as conn:
            await conn.run_sync(Base.metadata.create_all)

    async def close(self) -> None:
        """关库:释放连接池(应用退出时调用)。"""
        await self._engine.dispose()

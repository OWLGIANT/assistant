"""ChatStore 门面:组装各表 Store 混入 + 建库/关库——调用方只 import 它。"""

from sqlalchemy import inspect, text
from sqlalchemy.ext.asyncio import (  # 外部(SQLAlchemy 异步扩展):引擎与会话工厂
    async_sessionmaker,
    create_async_engine,
)

from app.core.config import get_settings
from app.core.logging import get_logger

from .base import Base  # 内部:模型基类(建表时按它统一注册)
from .conversation import ConversationStoreMixin  # 内部:会话语义状态
from .knowledge import KnowledgeStoreMixin  # 内部:共享知识库文档与片段
from .knowledge_audit import KnowledgeAuditStoreMixin
from .question_run import QuestionRunStoreMixin  # 内部:待答问题运行态
from .session import SessionStoreMixin  # 内部:会话与聊天消息
from .trace import TraceStoreMixin  # 内部:Agent 运行轨迹
from .usage import UsageStoreMixin  # 内部:Token 用量台账
from .user import UserStoreMixin  # 内部:用户表 SQL 操作
from .user_memory import UserMemoryStoreMixin  # 内部:用户级长期记忆

logger = get_logger(__name__)


class ChatStore(
    UserStoreMixin,
    ConversationStoreMixin,
    QuestionRunStoreMixin,
    SessionStoreMixin,
    TraceStoreMixin,
    UsageStoreMixin,
    UserMemoryStoreMixin,
    KnowledgeStoreMixin,
    KnowledgeAuditStoreMixin,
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
        from .conversation import MessageAnalysis, SessionMemory  # noqa: F401
        from .knowledge import (  # noqa: F401
            KnowledgeChunk,
            KnowledgeDocument,
            KnowledgeIngestDefaults,
        )
        from .knowledge_audit import KnowledgeAuditLog  # noqa: F401
        from .question_run import QuestionRun  # noqa: F401
        from .session import ChatMessage, ChatSession  # noqa: F401
        from .trace import AgentTrace  # noqa: F401
        from .usage import UsageRow  # noqa: F401
        from .user import User  # noqa: F401
        from .user_memory import UserMemory  # noqa: F401

        async with self._engine.begin() as conn:
            if self._engine.dialect.name == "postgresql":
                # 只扩展数据库能力，不修改安全组、角色或其他数据库对象。
                await conn.exec_driver_sql("CREATE EXTENSION IF NOT EXISTS vector")
            await conn.run_sync(Base.metadata.create_all)
            await conn.run_sync(self._ensure_knowledge_columns)
            if self._engine.dialect.name == "postgresql":
                for table in ("user_memories", "knowledge_chunks"):
                    await self._sync_vector_dimensions(conn, table)

    def _ensure_knowledge_columns(self, conn) -> None:
        """为早期知识库表幂等补齐管理字段；不改动已有文档正文和向量。"""
        inspector = inspect(conn)
        columns = {
            column["name"]
            for column in inspector.get_columns("knowledge_documents")
        } if inspector.has_table("knowledge_documents") else set()
        additions = {
            "source_format": "VARCHAR(16) NOT NULL DEFAULT 'md'",
            "status": "VARCHAR(20) NOT NULL DEFAULT 'ready'",
            "raw_text": "TEXT NOT NULL DEFAULT ''",
            "cleaned_text": "TEXT NOT NULL DEFAULT ''",
            "error_message": "TEXT NOT NULL DEFAULT ''",
            "indexed_at": "TIMESTAMP WITH TIME ZONE",
        }
        for name, definition in additions.items():
            if name not in columns:
                conn.execute(
                    text(
                        f"ALTER TABLE knowledge_documents "
                        f"ADD COLUMN {name} {definition}"
                    )
                )
                logger.info("知识库文档表已补列 column=%s", name)

        chunk_columns = {
            column["name"]
            for column in inspector.get_columns("knowledge_chunks")
        } if inspector.has_table("knowledge_chunks") else set()
        if "search_tokens" not in chunk_columns:
            conn.execute(
                text(
                    "ALTER TABLE knowledge_chunks "
                    "ADD COLUMN search_tokens TEXT NOT NULL DEFAULT ''"
                )
            )
            logger.info("知识库片段表已补列 column=search_tokens")

        message_columns = {
            column["name"]
            for column in inspector.get_columns("chat_messages")
        } if inspector.has_table("chat_messages") else set()
        if "citations" not in message_columns:
            conn.execute(
                text(
                    "ALTER TABLE chat_messages ADD COLUMN citations JSON "
                    "NOT NULL DEFAULT '[]'"
                )
            )
            logger.info("聊天消息表已补列 column=citations")

        trace_columns = {
            column["name"]
            for column in inspector.get_columns("agent_traces")
        } if inspector.has_table("agent_traces") else set()
        if "knowledge_citations" not in trace_columns:
            conn.execute(
                text(
                    "ALTER TABLE agent_traces ADD COLUMN knowledge_citations JSON "
                    "NOT NULL DEFAULT '[]'"
                )
            )
            logger.info("运行轨迹表已补列 column=knowledge_citations")

        knowledge_columns = {
            "chunk_size": "INTEGER NOT NULL DEFAULT 0",
            "chunk_overlap": "INTEGER NOT NULL DEFAULT -1",
            "min_chunk_chars": "INTEGER NOT NULL DEFAULT -1",
            "heading_level": "INTEGER NOT NULL DEFAULT 6",
            "faq_mode": "BOOLEAN NOT NULL DEFAULT FALSE",
            "contextual_enrichment": "BOOLEAN NOT NULL DEFAULT FALSE",
            "source_content": "BYTEA" if conn.dialect.name == "postgresql" else "BLOB",
        }
        document_columns = {
            column["name"]
            for column in inspector.get_columns("knowledge_documents")
        } if inspector.has_table("knowledge_documents") else set()
        for name, definition in knowledge_columns.items():
            if name not in document_columns:
                conn.execute(
                    text(
                        f"ALTER TABLE knowledge_documents "
                        f"ADD COLUMN {name} {definition}"
                    )
                )
                logger.info("知识库切分参数已补列 column=%s", name)

        if conn.dialect.name == "postgresql":
            conn.execute(
                text(
                    "CREATE INDEX IF NOT EXISTS ix_knowledge_chunks_search_tokens "
                    "ON knowledge_chunks USING GIN "
                    "(to_tsvector('simple', search_tokens))"
                )
            )

    async def _sync_vector_dimensions(self, conn, table: str) -> None:
        """仅当指定表没有向量时跟随配置调整维度；已有向量不做破坏性转换。"""
        expected = get_settings().embedding_dimensions
        actual = await conn.scalar(
            text(
                f"""
                SELECT format_type(a.atttypid, a.atttypmod)
                FROM pg_attribute a
                WHERE a.attrelid = 'public.{table}'::regclass
                  AND a.attname = 'embedding'
                """
            )
        )
        if actual == f"vector({expected})":
            return
        with_vectors = await conn.scalar(
            text(f"SELECT count(*) FROM public.{table} WHERE embedding IS NOT NULL")
        )
        if with_vectors:
            logger.info(
                "向量维度不一致，保留数据 table=%s actual=%s expected=%s rows=%s",
                table,
                actual,
                expected,
                with_vectors,
            )
            return
        await conn.execute(
            text(
                f"ALTER TABLE public.{table} "
                f"ALTER COLUMN embedding TYPE vector({expected})"
            )
        )
        logger.info(
            "空向量列已调整维度 table=%s %s -> vector(%s)",
            table,
            actual,
            expected,
        )

    async def close(self) -> None:
        """关库:释放连接池(应用退出时调用)。"""
        await self._engine.dispose()

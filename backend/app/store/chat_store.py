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
from .knowledge import KnowledgeStoreMixin  # 内部:知识库文档与片段
from .knowledge_audit import KnowledgeAuditStoreMixin
from .knowledge_base import KnowledgeBaseStoreMixin
from .question_run import QuestionRunStoreMixin  # 内部:待答问题运行态
from .session import SessionStoreMixin  # 内部:会话与聊天消息
from .tool_config import ToolConfigStoreMixin  # 内部:用户工具开关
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
    KnowledgeBaseStoreMixin,
    KnowledgeStoreMixin,
    KnowledgeAuditStoreMixin,
    ToolConfigStoreMixin,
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
            KnowledgeGraphEdge,
            KnowledgeIngestDefaults,
            KnowledgeUserIngestDefaults,
        )
        from .knowledge_audit import KnowledgeAuditLog  # noqa: F401
        from .knowledge_base import (  # noqa: F401
            AgentKnowledgeBase,
            ChatSessionKnowledgeBase,
            KnowledgeBase,
        )
        from .question_run import QuestionRun  # noqa: F401
        from .session import ChatMessage, ChatSession  # noqa: F401
        from .tool_config import UserToolConfig  # noqa: F401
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
        if not inspector.has_table("knowledge_bases"):
            return
        base_columns = {
            column["name"]
            for column in inspector.get_columns("knowledge_bases")
        }
        if "domain_type" not in base_columns:
            conn.execute(
                text(
                    "ALTER TABLE knowledge_bases ADD COLUMN domain_type "
                    "VARCHAR(32) NOT NULL DEFAULT 'general'"
                )
            )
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

        ingest_columns = {
            column["name"]
            for column in inspector.get_columns("knowledge_user_ingest_defaults")
        } if inspector.has_table("knowledge_user_ingest_defaults") else set()
        rag_additions = {
            "knowledge_enabled": "BOOLEAN",
            "top_k": "INTEGER",
            "candidate_k": "INTEGER",
            "hybrid_enabled": "BOOLEAN",
            "keyword_candidate_k": "INTEGER",
            "keyword_min_coverage": "FLOAT",
            "graph_enabled": "BOOLEAN",
            "graph_candidate_k": "INTEGER",
            "graph_min_coverage": "FLOAT",
            "graph_llm_enabled": "BOOLEAN",
            "graph_batch_chars": "INTEGER",
            "rrf_k": "INTEGER",
            "rerank_enabled": "BOOLEAN",
            "rerank_candidate_k": "INTEGER",
            "rerank_base_url": "VARCHAR(512)",
            "rerank_model": "VARCHAR(128)",
            "rerank_timeout": "FLOAT",
            "min_similarity": "FLOAT",
            "max_upload_mb": "INTEGER",
        }
        for name, definition in rag_additions.items():
            if name not in ingest_columns:
                conn.execute(
                    text(
                        "ALTER TABLE knowledge_user_ingest_defaults "
                        f"ADD COLUMN {name} {definition}"
                    )
                )

        audit_columns = {
            column["name"]
            for column in inspector.get_columns("knowledge_audit_logs")
        } if inspector.has_table("knowledge_audit_logs") else set()
        if "knowledge_base_id" not in audit_columns:
            conn.execute(
                text(
                    "ALTER TABLE knowledge_audit_logs ADD COLUMN "
                    "knowledge_base_id BIGINT NOT NULL DEFAULT 0"
                )
            )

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
            "knowledge_base_id": "BIGINT",
            "chunk_size": "INTEGER NOT NULL DEFAULT 0",
            "chunk_overlap": "INTEGER NOT NULL DEFAULT -1",
            "min_chunk_chars": "INTEGER NOT NULL DEFAULT -1",
            "heading_level": "INTEGER NOT NULL DEFAULT 6",
            "faq_mode": "BOOLEAN NOT NULL DEFAULT FALSE",
            "contextual_enrichment": "BOOLEAN NOT NULL DEFAULT FALSE",
            "source_content": "BYTEA" if conn.dialect.name == "postgresql" else "BLOB",
            "game_version": "VARCHAR(128) NOT NULL DEFAULT ''",
            "game_platform": "VARCHAR(128) NOT NULL DEFAULT ''",
            "published_at": "VARCHAR(10)",
            "medical_source": "VARCHAR(512) NOT NULL DEFAULT ''",
            "medical_reviewer": "VARCHAR(256) NOT NULL DEFAULT ''",
            "medical_reviewed_at": "VARCHAR(10)",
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
                logger.info("知识库字段已补列 column=%s", name)

        session_columns = {
            column["name"]
            for column in inspector.get_columns("chat_sessions")
        } if inspector.has_table("chat_sessions") else set()
        if "knowledge_bases_configured" not in session_columns:
            conn.execute(
                text(
                    "ALTER TABLE chat_sessions ADD COLUMN "
                    "knowledge_bases_configured BOOLEAN NOT NULL DEFAULT FALSE"
                )
            )

        self._migrate_legacy_knowledge_base(conn)

        if conn.dialect.name == "postgresql":
            conn.execute(
                text(
                    "CREATE INDEX IF NOT EXISTS ix_knowledge_chunks_search_tokens "
                    "ON knowledge_chunks USING GIN "
                    "(to_tsvector('simple', search_tokens))"
                )
            )

    def _migrate_legacy_knowledge_base(self, conn) -> None:
        """把无归属的旧文档迁入管理员公开库；没有用户时保留到首次启动后处理。"""
        from app.core.config import get_settings

        pending = conn.execute(
            text(
                "SELECT count(*) FROM knowledge_documents "
                "WHERE knowledge_base_id IS NULL"
            )
        ).scalar_one()
        if not pending:
            self._migrate_document_path_unique(conn)
            return

        settings = get_settings()
        owner_id = settings.knowledge_legacy_owner_user_id.strip()
        if not owner_id:
            row = conn.execute(
                text("SELECT id FROM \"user\" ORDER BY created_at ASC LIMIT 1")
            ).first()
            owner_id = str(row[0]) if row is not None else "legacy"

        existing = conn.execute(
            text("SELECT id FROM knowledge_bases ORDER BY id ASC LIMIT 1")
        ).first()
        if existing is not None:
            kb_id = existing[0]
        else:
            if conn.dialect.name == "postgresql":
                row = conn.execute(
                    text(
                        "INSERT INTO knowledge_bases "
                        "(owner_id, name, description, visibility, enabled, "
                        "created_at, updated_at) "
                        "VALUES (:owner, '默认知识库', '旧版共享资料迁移', "
                        "'public', TRUE, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) "
                        "RETURNING id"
                    ),
                    {"owner": owner_id},
                ).first()
                kb_id = row[0]
            else:
                cursor = conn.execute(
                    text(
                        "INSERT INTO knowledge_bases "
                        "(owner_id, name, description, visibility, enabled, "
                        "created_at, updated_at) "
                        "VALUES (:owner, '默认知识库', '旧版共享资料迁移', "
                        "'public', 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)"
                    ),
                    {"owner": owner_id},
                )
                kb_id = cursor.lastrowid
            logger.info("旧资料已迁移到公开默认知识库 id=%s", kb_id)

        conn.execute(
            text(
                "UPDATE knowledge_documents SET knowledge_base_id = :kb_id "
                "WHERE knowledge_base_id IS NULL"
            ),
            {"kb_id": kb_id},
        )
        self._migrate_document_path_unique(conn)

    def _migrate_document_path_unique(self, conn) -> None:
        """把旧的 path 全局唯一改为 (knowledge_base_id, path) 组合唯一。"""
        inspector = inspect(conn)
        uniques = inspector.get_unique_constraints("knowledge_documents")
        old_single = [
            item for item in uniques
            if item.get("column_names") == ["path"] and item.get("name")
        ]
        old_unique_indexes = []
        if conn.dialect.name == "sqlite":
            # 旧 ORM 的 unique=True 可能生成命名唯一索引，也可能是匿名约束。
            unique_indexes = conn.exec_driver_sql(
                "PRAGMA index_list('knowledge_documents')"
            ).fetchall()
            path_indexes = []
            for row in unique_indexes:
                if row[2] != 1:
                    continue
                columns = [
                    info[2]
                    for info in conn.exec_driver_sql(
                        f"PRAGMA index_info('{row[1]}')"
                    ).fetchall()
                ]
                if columns == ["path"]:
                    path_indexes.append(str(row[1]))
            old_unique_indexes = [
                name for name in path_indexes
                if not name.startswith("sqlite_autoindex_")
            ]
            has_anonymous_path_unique = any(
                name.startswith("sqlite_autoindex_") for name in path_indexes
            )
            if (
                not old_single
                and not has_anonymous_path_unique
                and not old_unique_indexes
            ):
                return
            # SQLite DROP TABLE 会触发 ON DELETE CASCADE；事务内无法关闭
            # foreign_keys，因此先备份片段，重建文档表后按原 ID 原样恢复。
            has_chunks = inspector.has_table("knowledge_chunks")
            if has_chunks:
                conn.execute(
                    text(
                        "CREATE TABLE knowledge_chunks_migration_backup AS "
                        "SELECT * FROM knowledge_chunks"
                    )
                )
                conn.execute(text("DELETE FROM knowledge_chunks"))
            conn.execute(
                text(
                    "CREATE TABLE knowledge_documents_new ("
                    "id INTEGER PRIMARY KEY, knowledge_base_id BIGINT NOT NULL, "
                    "path VARCHAR(512) NOT NULL, title VARCHAR(512), "
                    "source_format VARCHAR(16), status VARCHAR(20), "
                    "content_hash VARCHAR(64), source_content BLOB, "
                    "embedding_model VARCHAR(128), revision INTEGER, "
                    "chunk_count INTEGER, raw_text TEXT, cleaned_text TEXT, "
                    "error_message TEXT, indexed_at TIMESTAMP, "
                    "chunk_size INTEGER, chunk_overlap INTEGER, "
                    "min_chunk_chars INTEGER, heading_level INTEGER, "
                    "faq_mode BOOLEAN, contextual_enrichment BOOLEAN, "
                    "game_version VARCHAR(128) NOT NULL DEFAULT '', "
                    "game_platform VARCHAR(128) NOT NULL DEFAULT '', "
                    "published_at VARCHAR(10), "
                    "medical_source VARCHAR(512) NOT NULL DEFAULT '', "
                    "medical_reviewer VARCHAR(256) NOT NULL DEFAULT '', "
                    "medical_reviewed_at VARCHAR(10), "
                    "created_at DATETIME, updated_at DATETIME, "
                    "CONSTRAINT uq_knowledge_document_path "
                    "UNIQUE (knowledge_base_id, path))"
                )
            )
            conn.execute(
                text(
                    "INSERT INTO knowledge_documents_new SELECT "
                    "id, knowledge_base_id, path, title, source_format, status, "
                    "content_hash, source_content, embedding_model, revision, "
                    "chunk_count, raw_text, cleaned_text, error_message, indexed_at, "
                    "chunk_size, chunk_overlap, min_chunk_chars, heading_level, "
                    "faq_mode, contextual_enrichment, "
                    "game_version, game_platform, published_at, "
                    "medical_source, medical_reviewer, medical_reviewed_at, "
                    "created_at, updated_at "
                    "FROM knowledge_documents"
                )
            )
            conn.execute(text("DROP TABLE knowledge_documents"))
            conn.execute(
                text(
                    "ALTER TABLE knowledge_documents_new "
                    "RENAME TO knowledge_documents"
                )
            )
            if has_chunks:
                conn.execute(
                    text(
                        "INSERT INTO knowledge_chunks "
                        "SELECT * FROM knowledge_chunks_migration_backup"
                    )
                )
                conn.execute(text("DROP TABLE knowledge_chunks_migration_backup"))
            conn.execute(
                text(
                    "CREATE INDEX IF NOT EXISTS ix_knowledge_documents_path "
                    "ON knowledge_documents (path)"
                )
            )
            conn.execute(
                text(
                    "CREATE INDEX IF NOT EXISTS ix_knowledge_documents_status "
                    "ON knowledge_documents (status)"
                )
            )
            conn.execute(
                text(
                    "CREATE INDEX IF NOT EXISTS "
                    "ix_knowledge_documents_knowledge_base_id "
                    "ON knowledge_documents (knowledge_base_id)"
                )
            )
            logger.info("SQLite 文档路径唯一约束已迁移为知识库内唯一")
            return

        if conn.dialect.name == "postgresql":
            indexes = inspector.get_indexes("knowledge_documents")
            old_unique_indexes = [
                item["name"]
                for item in indexes
                if item.get("unique") and item.get("column_names") == ["path"]
            ]
        if not old_single and not old_unique_indexes:
            return
        for constraint in old_single:
            conn.execute(
                text(
                    f"ALTER TABLE knowledge_documents "
                    f"DROP CONSTRAINT {constraint['name']}"
                )
            )
        for index_name in old_unique_indexes:
            conn.execute(
                text(f"DROP INDEX IF EXISTS {index_name}")
            )
        conn.execute(
            text(
                "CREATE INDEX IF NOT EXISTS ix_knowledge_documents_path "
                "ON knowledge_documents (path)"
            )
        )
        conn.execute(
            text(
                "ALTER TABLE knowledge_documents ADD CONSTRAINT "
                "uq_knowledge_document_path UNIQUE (knowledge_base_id, path)"
            )
        )
        logger.info("PostgreSQL 文档路径唯一约束已迁移为知识库内唯一")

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

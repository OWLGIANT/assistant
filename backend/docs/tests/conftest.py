"""测试全局隔离：必须在导入 app 前覆盖本地 .env 中的外部数据库配置。"""

import atexit
import os
import tempfile
from collections.abc import Iterator

import pytest
from fastapi.testclient import TestClient

_TEST_DIR = tempfile.mkdtemp(prefix="assistant-backend-tests-")
os.environ["DATABASE_URL"] = f"sqlite+aiosqlite:///{_TEST_DIR}/shared.db"
# 单元测试默认不访问外部 LLM/rerank；真实链路另行显式验收。
os.environ["KNOWLEDGE_GRAPH_LLM_ENABLED"] = "false"
os.environ["KNOWLEDGE_RERANK_ENABLED"] = "false"

from app.core.config import get_settings  # noqa: E402

get_settings.cache_clear()

from app.main import app  # noqa: E402


@atexit.register
def _cleanup_test_database() -> None:
    """清理健康检查等未单独覆盖 Store 的测试临时目录。"""
    import shutil

    shutil.rmtree(_TEST_DIR, ignore_errors=True)


@pytest.fixture
def client() -> Iterator[TestClient]:
    with TestClient(app) as test_client:
        yield test_client

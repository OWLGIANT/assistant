"""全局日志 + 轻量链路追踪。

设计:
- setup_logging():统一配置根日志格式(幂等,只生效一次),所有模块用 get_logger(__name__)。
- request_id:每个 HTTP 请求由 RequestIDMiddleware 生成(或透传上游 X-Request-ID),
  存入 ContextVar;RequestIDFilter 把它注入每一条日志记录,无需在业务代码里手动传。
- 响应头回写 X-Request-ID,前端/网关可凭此 ID 检索该请求的全部日志。
- 后续接 Agent 运行时,可用同一套思路把 run_id/session_id 绑定进 ContextVar。

日志格式:时间 | 级别 | request_id | 模块 | 消息
"""

import logging  # 标准库:日志框架
import uuid  # 标准库:生成 request_id
from contextvars import ContextVar  # 标准库:请求上下文(协程安全,异步并发不串号)

# 当前请求的 request_id(请求结束复位,避免协程间泄漏)
request_id_var: ContextVar[str] = ContextVar("request_id", default="-")

_configured = False


class RequestIDFilter(logging.Filter):
    """日志过滤器:把 ContextVar 里的 request_id 注入每条 LogRecord。"""

    def filter(self, record: logging.LogRecord) -> bool:
        record.request_id = request_id_var.get()
        return True


def setup_logging(level: str = "INFO") -> None:
    """初始化全局日志(幂等):统一格式 + request_id 字段。

    参数:level 日志级别字符串(INFO/DEBUG/WARNING...),非法值回退 INFO。
    """
    global _configured
    if _configured:
        return

    handler = logging.StreamHandler()
    handler.setFormatter(
        logging.Formatter(
            "%(asctime)s | %(levelname)s | %(request_id)s | %(name)s | %(message)s"
        )
    )
    handler.addFilter(RequestIDFilter())

    root = logging.getLogger()
    root.setLevel(getattr(logging, level.upper(), logging.INFO))
    root.addHandler(handler)

    # 第三方客户端自带的请求行降级到 WARNING,避免刷屏(耗时看请求中间件日志)
    # ddgs:DuckDuckGo 搜索依赖,每次搜索会向多个引擎发请求并逐行打 INFO
    for name in ("httpx", "httpx2", "httpcore", "ddgs"):
        logging.getLogger(name).setLevel(logging.WARNING)
    logging.getLogger("primp").disabled = True

    _configured = True


def get_logger(name: str = "app") -> logging.Logger:
    """获取统一 logger。惯例传 __name__,便于按模块定位日志来源。"""
    return logging.getLogger(name)


def new_request_id() -> str:
    """生成请求追踪 ID(req_ + 16 位 hex)。"""
    return f"req_{uuid.uuid4().hex[:16]}"

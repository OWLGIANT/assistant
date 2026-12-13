"""HTTP 链路追踪中间件:为每个请求绑定 request_id 并记录访问日志。

行为:
- 优先透传上游请求头 X-Request-ID(网关/前端已有追踪 ID 时不重新生成),否则新生成。
- request_id 写入 ContextVar,该请求内所有日志自动携带(见 core/logging.py)。
- 响应头回写 X-Request-ID。
- 请求结束打一条访问日志:方法 路径 状态码 耗时(ms)。
"""

import time  # 标准库:计算请求耗时

from starlette.middleware.base import BaseHTTPMiddleware  # 外部(FastAPI 底层):中间件基类
from starlette.requests import Request  # 外部:请求对象
from starlette.responses import Response  # 外部:响应对象

from app.core.logging import get_logger, new_request_id, request_id_var  # 内部:日志与上下文

logger = get_logger(__name__)

_REQUEST_ID_HEADER = "X-Request-ID"


class RequestIDMiddleware(BaseHTTPMiddleware):
    """为每个 HTTP 请求注入 request_id + 访问日志。"""

    async def dispatch(self, request: Request, call_next) -> Response:
        # 1. 取上游 ID 或新生成,并绑定到当前协程上下文
        rid = request.headers.get(_REQUEST_ID_HEADER) or new_request_id()
        token = request_id_var.set(rid)
        started = time.perf_counter()

        try:
            # 2. 执行后续路由;异常时打 error 后抛出(交由 FastAPI 默认异常处理)
            try:
                response = await call_next(request)
            except Exception:
                elapsed_ms = (time.perf_counter() - started) * 1000
                logger.exception(
                    "%s %s 500 %.1fms (未捕获异常)",
                    request.method,
                    request.url.path,
                    elapsed_ms,
                )
                raise

            # 3. 正常结束:回写响应头 + 访问日志(此时 ContextVar 仍绑定 rid)
            elapsed_ms = (time.perf_counter() - started) * 1000
            response.headers[_REQUEST_ID_HEADER] = rid
            logger.info(
                "%s %s %s %.1fms",
                request.method,
                request.url.path,
                response.status_code,
                elapsed_ms,
            )
            return response
        finally:
            # 上下文必须复位,否则复用协程时可能串到下一个请求
            request_id_var.reset(token)

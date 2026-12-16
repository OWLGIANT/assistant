from fastapi import APIRouter, Request

from app.schemas.common import HealthResponse

router = APIRouter()


def _health_response(request: Request) -> HealthResponse:
    """构造轻量健康状态，不检查数据库或外部服务。"""
    return HealthResponse(
        status="ok",
        environment=request.app.state.settings.app_env,
    )


@router.get("/health", response_model=HealthResponse, summary="Health check")
async def health(request: Request) -> HealthResponse:
    return _health_response(request)


@router.api_route(
    "/api/status",
    methods=["GET", "HEAD"],
    response_model=HealthResponse,
    summary="Container and scanner status check",
)
async def api_status(request: Request) -> HealthResponse:
    """兼容公网探测常用的 /api/status，避免无意义的 404 日志。"""
    return _health_response(request)

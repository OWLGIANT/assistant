from fastapi import APIRouter, Request

from app.schemas.common import HealthResponse

router = APIRouter()


@router.get("/health", response_model=HealthResponse, summary="Health check")
async def health(request: Request) -> HealthResponse:
    return HealthResponse(
        status="ok",
        environment=request.app.state.settings.app_env,
    )

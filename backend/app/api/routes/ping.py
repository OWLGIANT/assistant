from fastapi import APIRouter

from app.schemas.common import MessageResponse

router = APIRouter()


@router.get("", response_model=MessageResponse, summary="API connectivity test")
async def ping() -> MessageResponse:
    return MessageResponse(message="pong")

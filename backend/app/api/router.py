from fastapi import APIRouter

from app.api.routes import chat, knowledge, ping, tool, user

api_router = APIRouter()
api_router.include_router(ping.router, prefix="/ping", tags=["ping"])
api_router.include_router(chat.router, prefix="/chat", tags=["chat"])
api_router.include_router(user.router, prefix="/user", tags=["user"])
api_router.include_router(
    knowledge.router, prefix="/knowledge", tags=["knowledge"]
)
api_router.include_router(tool.router, prefix="/tools", tags=["tools"])
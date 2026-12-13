"""用户路由:定义 HTTP 接口,只做参数接收与 service 调用,不写业务逻辑。"""

from fastapi import APIRouter  # 外部(FastAPI):路由器

from app.schemas.user import (  # 内部:请求/响应结构体
    LoginRequest,
    LoginResponse,
    MessageResponse,
    RegisterRequest,
    UpdateUserRequest,
    UserResponse,
)
from app.services import user as user_service  # 内部:用户业务逻辑

router = APIRouter()


@router.post("/register", response_model=UserResponse, summary="邮箱注册")
async def register(req: RegisterRequest) -> UserResponse:
    """注册新用户:邮箱查重、密码加密落库。"""
    user = await user_service.register_user(req)
    return UserResponse.model_validate(user)


@router.post("/login", response_model=LoginResponse, summary="邮箱登录")
async def login(req: LoginRequest) -> LoginResponse:
    """登录:校验邮箱与密码,成功返回用户信息。"""
    user = await user_service.login_user(req)
    return LoginResponse(user=UserResponse.model_validate(user))


@router.get("/{user_id}", response_model=UserResponse, summary="查询用户")
async def get_user(user_id: str) -> UserResponse:
    """按用户 ID 查询用户信息。"""
    user = await user_service.get_user(user_id)
    return UserResponse.model_validate(user)


@router.patch("/{user_id}", response_model=UserResponse, summary="更新用户")
async def update_user(user_id: str, req: UpdateUserRequest) -> UserResponse:
    """更新用户(改密码/改语言偏好),只更新传入的字段。"""
    user = await user_service.update_user(user_id, req)
    return UserResponse.model_validate(user)


@router.delete("/{user_id}", response_model=MessageResponse, summary="注销用户")
async def delete_user(user_id: str) -> MessageResponse:
    """注销(删除)用户。"""
    await user_service.delete_user(user_id)
    return MessageResponse(message="用户已注销")

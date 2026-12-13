"""用户业务：注册、登录、资料更新与注销；数据库操作统一走 store。"""

import hashlib
import hmac
import secrets

from fastapi import HTTPException, status

from app.core.config import get_settings
from app.schemas.user import LoginRequest, RegisterRequest, UpdateUserRequest
from app.store.chat_store import ChatStore
from app.store.user import User

_PBKDF2_ROUNDS = 200_000
_store = ChatStore(get_settings().database_url)


def get_store() -> ChatStore:
    return _store


def hash_password(plain: str) -> str:
    salt = secrets.token_hex(16)
    digest = hashlib.pbkdf2_hmac(
        "sha256", plain.encode(), salt.encode(), _PBKDF2_ROUNDS
    )
    return f"pbkdf2_sha256${_PBKDF2_ROUNDS}${salt}${digest.hex()}"


def verify_password(plain: str, stored: str) -> bool:
    try:
        algo, rounds, salt, digest_hex = stored.split("$")
    except ValueError:
        return False
    if algo != "pbkdf2_sha256":
        return False
    calc = hashlib.pbkdf2_hmac("sha256", plain.encode(), salt.encode(), int(rounds))
    return hmac.compare_digest(calc.hex(), digest_hex)


async def _get_or_404(user_id: str) -> User:
    user = await _store.get_user_by_id(user_id)
    if user is None:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail="用户不存在")
    return user


async def register_user(req: RegisterRequest) -> User:
    if await _store.email_exists(req.email):
        raise HTTPException(status_code=status.HTTP_409_CONFLICT, detail="邮箱已被注册")
    try:
        return await _store.create_user(
            email=req.email,
            password_hash=hash_password(req.password),
            lang=req.lang,
        )
    except Exception as exc:
        # 兜底并发注册撞唯一约束：查重通过但插入时冲突。
        raise HTTPException(
            status_code=status.HTTP_409_CONFLICT, detail="邮箱已被注册"
        ) from exc


async def login_user(req: LoginRequest) -> User:
    user = await _store.get_user_by_email(req.email)
    if user is None or not verify_password(req.password, user.password):
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED, detail="邮箱或密码错误"
        )
    return user


async def get_user(user_id: str) -> User:
    return await _get_or_404(user_id)


async def update_user(user_id: str, req: UpdateUserRequest) -> User:
    await _get_or_404(user_id)
    return await _store.update_user(
        user_id,
        password_hash=hash_password(req.password) if req.password else None,
        lang=req.lang,
    )


async def delete_user(user_id: str) -> None:
    if not await _store.delete_user(user_id):
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail="用户不存在")

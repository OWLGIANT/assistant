"""用户模块请求/响应结构体(pydantic 模型,自动做类型校验与序列化)。"""

from datetime import datetime  # 标准库:时间字段类型

from pydantic import BaseModel, EmailStr, Field  # 外部(pydantic):模型基类、邮箱校验、字段约束


# ---------- 请求结构体 ----------

class RegisterRequest(BaseModel):
    """注册请求:邮箱 + 密码(明文,仅在传输层出现,落库前先哈希)。"""

    email: EmailStr                                   # Email  邮箱(格式校验,唯一凭证)
    password: str = Field(min_length=8, max_length=64)  # Password 密码(8~64 位)
    lang: str = "zh"                                  # Lang   语言偏好(可选,默认中文)


class LoginRequest(BaseModel):
    """登录请求:邮箱 + 密码。"""

    email: EmailStr
    password: str = Field(min_length=1, max_length=64)


class UpdateUserRequest(BaseModel):
    """更新用户请求:只更新传入的字段(都不传则报 422 之外的业务错误)。"""

    password: str | None = Field(default=None, min_length=8, max_length=64)  # 新密码(改密时传)
    lang: str | None = None                                                  # 新语言偏好


# ---------- 响应结构体 ----------

class UserResponse(BaseModel):
    """用户信息响应:绝不含密码字段。"""

    id: str
    email: str
    lang: str
    created_at: datetime
    updated_at: datetime

    model_config = {"from_attributes": True}  # 允许从 ORM 对象直接构造


class LoginResponse(BaseModel):
    """登录响应:用户信息(当前无 JWT,先返回用户数据;后续加鉴权再扩展 token 字段)。"""

    user: UserResponse


class MessageResponse(BaseModel):
    """操作结果响应:仅提示信息。"""

    message: str

from typing import Literal

from pydantic import BaseModel


class HealthResponse(BaseModel):
    status: Literal["ok"] = "ok"
    environment: str


class MessageResponse(BaseModel):
    message: str

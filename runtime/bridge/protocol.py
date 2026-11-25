"""Typed contracts for the Go control-plane bridge."""

from dataclasses import dataclass
from datetime import datetime
from typing import TypedDict


class InvocationPayload(TypedDict):
    call_id: str
    agent_id: str
    task_id: str
    tool_name: str
    operation: str


class AuthorizationPayload(TypedDict):
    token: str
    expires_at: str


@dataclass(frozen=True, slots=True)
class ToolAuthorization:
    """A short-lived authorization for exactly one tool operation."""

    token: str
    expires_at: datetime

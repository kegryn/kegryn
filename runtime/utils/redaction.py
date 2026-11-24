"""Redaction helpers for preventing secrets from entering diagnostics."""

import re
from collections.abc import Mapping
from typing import Any

_REDACTED = "[REDACTED]"

_SENSITIVE_KEY = re.compile(
    r"(?:^|[_-])(?:authorization|auth|api[_-]?key|access[_-]?token|"
    r"refresh[_-]?token|token|secret|password|passwd|credential|private[_-]?key)(?:$|[_-])",
    re.IGNORECASE,
)
_BEARER_VALUE = re.compile(
    r"(?i)\b(Bearer|Basic)\s+[^\s,;]+"
)
_KEY_VALUE = re.compile(
    r"(?i)\b(authorization|api[_-]?key|access[_-]?token|refresh[_-]?token|"
    r"token|secret|password|passwd|credential)\s*([=:])\s*"
    r'("[^"]*"|\'[^\']*\'|[^\s,;&]+)'
)


def redact_secret(value: Any) -> str:
    """Replace a secret value with a fixed marker."""
    return _REDACTED if value is not None else "None"


def redact_mapping(data: Mapping[str, Any]) -> dict[str, Any]:
    """Return a recursively redacted copy of a mapping."""
    redacted: dict[str, Any] = {}
    for key, value in data.items():
        if _SENSITIVE_KEY.search(str(key)):
            redacted[str(key)] = redact_secret(value)
        elif isinstance(value, Mapping):
            redacted[str(key)] = redact_mapping(value)
        elif isinstance(value, list):
            redacted[str(key)] = [
                redact_mapping(item) if isinstance(item, Mapping) else item
                for item in value
            ]
        elif isinstance(value, tuple):
            redacted[str(key)] = tuple(
                redact_mapping(item) if isinstance(item, Mapping) else item
                for item in value
            )
        else:
            redacted[str(key)] = value
    return redacted


def redact_text(text: str) -> str:
    """Redact common credential forms in free-form diagnostic text."""
    text = _BEARER_VALUE.sub(lambda match: f"{match.group(1)} {_REDACTED}", text)
    return _KEY_VALUE.sub(
        lambda match: f"{match.group(1)}{match.group(2)}{_REDACTED}",
        text,
    )

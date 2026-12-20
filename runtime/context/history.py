"""Bounded, turn-aligned model history."""

import json
from dataclasses import asdict

from .conversation import ModelMessage

type History = list[tuple[int, tuple[ModelMessage, ...]]]


def remember(history: History, turn: tuple[ModelMessage, ...]) -> None:
    """Retain a contiguous suffix of complete turns, including tool exchanges."""
    size = len(json.dumps([asdict(message) for message in turn], ensure_ascii=False).encode())
    history.append((size, turn))
    while len(history) > 8 or sum(length for length, _ in history) > 32_768:
        history.pop(0)


def prior_messages(history: History, user: ModelMessage) -> list[ModelMessage]:
    """Reserve room for the new prompt, dropping oldest turns as units.

    Estimate three UTF-8 bytes per token including serialized message overhead.
    Provider instructions and generation limits are managed by the adapter.
    """
    remaining = 8192 - (len(user.content.encode()) + 2) // 3 - 8
    first = len(history)
    for size, _ in reversed(history):
        remaining -= (size + 2) // 3
        if remaining < 0:
            break
        first -= 1
    return [message for _, turn in history[first:] for message in turn]

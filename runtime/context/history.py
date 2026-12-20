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

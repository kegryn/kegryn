"""Sentence-aware text chunking for incremental speech synthesis."""

from __future__ import annotations


def extract_text_chunks(
    text: str,
    *,
    final: bool,
    max_chunk_chars: int,
) -> tuple[tuple[str, ...], str]:
    """Split text at sentence boundaries and bound chunks without losing text."""
    chunks: list[str] = []
    remaining = text

    while remaining:
        boundary = next(
            (
                index + 1
                for index, character in enumerate(remaining)
                if character in ".!?;:"
                and (index + 1 == len(remaining) or remaining[index + 1].isspace())
            ),
            None,
        )
        if boundary is not None:
            chunk = remaining[:boundary].strip()
            remaining = remaining[boundary:].lstrip()
            if chunk:
                chunks.append(chunk)
            continue

        if len(remaining) > max_chunk_chars:
            split_at = remaining.rfind(" ", 0, max_chunk_chars + 1)
            if split_at <= 0:
                split_at = max_chunk_chars
            chunk = remaining[:split_at].strip()
            remaining = remaining[split_at:].lstrip()
            if chunk:
                chunks.append(chunk)
            continue

        break

    if final and remaining.strip():
        chunks.append(remaining.strip())
        remaining = ""

    return tuple(chunks), remaining

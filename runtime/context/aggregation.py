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
            split_at = remaining.rfind(" ", 0, max_chunk_chars)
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


class Transcript:
    """Keep only confirmed text. Interim guesses never enter the prompt."""

    def __init__(self) -> None:
        self.text = ""
        self.observed = False

    def update(self, text: str, *, final: bool) -> None:
        segment = text.strip()
        if not segment:
            return
        self.observed = True
        if not final:
            return
        if len(segment) > 32768:
            raise ValueError("transcript exceeds limit")
        if segment == self.text or self.text.endswith(" " + segment):
            return
        if not self.text or segment.startswith(self.text + " "):
            self.text = segment
        else:
            self.text += " " + segment
        if len(self.text) > 32768:
            raise ValueError("transcript exceeds limit")


class SpeechProgress:
    """Map complete synthesis chunks to cumulative PCM sample boundaries."""

    def __init__(self) -> None:
        self.samples = 0
        self.rate = 0
        self.chunks: list[tuple[int, str]] = []
        self.active = False

    def reset(self) -> None:
        self.samples = self.rate = 0
        self.chunks.clear()
        self.active = False

    def record(self, size: int, channels: int, rate: int) -> None:
        self.rate = rate
        self.samples += size // (2 * channels)

    def spoken(self, sent_samples: int | None) -> str:
        return " ".join(
            text
            for end, text in self.chunks
            if sent_samples is None or end * 8000 <= sent_samples * self.rate
        )

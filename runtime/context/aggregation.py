from __future__ import annotations


def _boundary(text: str, limit: int, first: bool, final: bool) -> int | None:
    """Prefer a short opening clause without splitting titles or decimal deltas."""
    for i, char in enumerate(text[:limit]):
        end = i + 1
        if char in "。！？":
            return end
        if end < len(text) and not text[end].isspace():
            continue
        if char == ".":
            prefix = text[:i].lower().rsplit(maxsplit=1)
            if prefix and prefix[-1] in {"dr", "mr", "mrs", "ms", "prof", "e.g", "i.e"}:
                continue
            if i and text[i - 1].isdigit() and end == len(text) and not final:
                continue
        if char in ".!?;:" or (char == "," and first and i >= 32):
            return end
    return None


def extract_text_chunks(
    text: str,
    *,
    final: bool,
    max_chunk_chars: int,
    first: bool = False,
) -> tuple[tuple[str, ...], str]:
    """Split text at sentence boundaries and bound chunks without losing text."""
    chunks: list[str] = []
    remaining = text

    while remaining:
        limit = min(max_chunk_chars, 80) if first and not chunks else max_chunk_chars
        boundary = _boundary(remaining, limit, first and not chunks, final)
        if boundary is not None:
            chunk = remaining[:boundary].strip()
            remaining = remaining[boundary:].lstrip()
            if chunk:
                chunks.append(chunk)
            continue

        if len(remaining) > limit:
            split_at = remaining.rfind(" ", 0, limit)
            if split_at <= 0:
                split_at = limit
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
    """Track word and fallback chunk boundaries on the response PCM clock."""

    def __init__(self) -> None:
        self.samples = 0
        self.rate = 0
        self.chunks: list[tuple[int, str]] = []
        self.active = False
        self.offset = 0

    def reset(self) -> None:
        self.samples = self.rate = 0
        self.chunks.clear()
        self.active = False
        self.offset = 0

    def align(self, text: str, before: int, marks: tuple[tuple[int, int], ...]) -> None:
        for offset, end in marks:
            if self.offset < offset <= len(text):
                self.chunks.append((before + end, text[self.offset : offset].strip()))
                self.offset = offset

    def finish_chunk(self, text: str, first_mark: int) -> None:
        # Timing outside the actual audio must not suppress later chunks.
        if len(self.chunks) > first_mark and self.chunks[-1][0] > self.samples:
            del self.chunks[first_mark:]
            self.offset = 0
        tail = text[self.offset :].strip()
        if tail:
            self.chunks.append((self.samples, tail))
        self.offset = 0

    def record(self, size: int, channels: int, rate: int) -> None:
        self.rate = rate
        self.samples += size // (2 * channels)

    def spoken(self, sent_samples: int | None) -> str:
        parts = []
        for end, text in self.chunks:
            if sent_samples is not None and end * 8000 > sent_samples * self.rate:
                break
            parts.append(text)
        return " ".join(parts)

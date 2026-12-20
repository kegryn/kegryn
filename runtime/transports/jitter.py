from __future__ import annotations

from typing import TYPE_CHECKING

if TYPE_CHECKING:
    from .rtp import RTPPacket


class JitterBuffer:
    """Reorder within a bounded sequence window; return None for a missing packet."""

    def __init__(self, depth: int = 3, window: int = 64) -> None:
        if not 1 <= depth < window < 32768:
            raise ValueError("invalid jitter window")
        self.depth = depth
        self.window = window
        self.expected: int | None = None
        self.packets: dict[int, RTPPacket] = {}
        self.started = False
        self._empty_ticks = 0
        self._missing = 0

    def push(self, packet: RTPPacket) -> bool:
        if self.expected is None:
            self.expected = packet.sequence
        distance = (packet.sequence - self.expected) & 65535
        # With no packets queued, the sender may have suppressed silence.
        # Account for lost packets already concealed without advancing past
        # a sender that paused its sequence counter.
        if distance >= 32768:
            return False
        if not self.packets and self._empty_ticks:
            covered = min(distance, self._empty_ticks) if self.started else distance
            self.expected = (self.expected + covered) & 65535
            distance -= covered
            self._empty_ticks = 0
        if distance >= self.window:
            self.packets.clear()
            self.expected = packet.sequence
            self.started = False
            self._missing = self._empty_ticks = 0
        if packet.sequence in self.packets:
            return False
        self.packets[packet.sequence] = packet
        return True

    def pop(self) -> RTPPacket | None:
        if self.expected is None:
            return None
        if not self.started:
            if len(self.packets) < self.depth:
                if self.packets:
                    self._empty_ticks += 1
                    if self._empty_ticks >= min(self.window, 32):
                        # Retire the entire incomplete burst, including wraparound.
                        last = max((seq - self.expected) & 65535 for seq in self.packets)
                        self.expected = (self.expected + last + 1) & 65535
                        self.packets.clear()
                return None
            self._empty_ticks = 0
            self.started = True
        packet = self.packets.pop(self.expected, None)
        if packet is not None:
            self._missing = 0
        else:
            self._missing += 1
            # 32 PCMU frames give the 512 ms VAD silence threshold time to
            # elapse. Then rebuffer instead of streaming silence indefinitely.
            if not self.packets:
                self._empty_ticks = min(self._empty_ticks + 1, self.window)
                if self._missing > 32:
                    self.started = False
                return None
        self.expected = (self.expected + 1) & 65535
        return packet

"""Bounded RTP packet parsing and fixed-depth sequence reordering."""

from dataclasses import dataclass
from struct import pack, unpack_from


@dataclass(frozen=True, slots=True)
class RTPPacket:
    sequence: int
    timestamp: int
    ssrc: int
    payload_type: int
    payload: bytes

    @classmethod
    def parse(cls, data: bytes) -> "RTPPacket":
        if len(data) < 12 or len(data) > 2048 or data[0] >> 6 != 2:
            raise ValueError("invalid RTP packet")
        offset = 12 + 4 * (data[0] & 15)
        if offset > len(data):
            raise ValueError("invalid CSRC list")
        if data[0] & 16:
            if offset + 4 > len(data):
                raise ValueError("invalid RTP extension")
            offset += 4 + 4 * unpack_from("!H", data, offset + 2)[0]
        end = len(data)
        if data[0] & 32:
            padding = data[-1]
            if not padding:
                raise ValueError("invalid padding")
            end -= padding
        if offset >= end:
            raise ValueError("empty RTP payload")
        seq, timestamp, ssrc = unpack_from("!HII", data, 2)
        return cls(seq, timestamp, ssrc, data[1] & 127, data[offset:end])

    def encode(self) -> bytes:
        return (
            pack("!BBHII", 128, self.payload_type, self.sequence, self.timestamp, self.ssrc)
            + self.payload
        )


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

    def push(self, packet: RTPPacket) -> bool:
        if self.expected is None:
            self.expected = packet.sequence
        distance = (packet.sequence - self.expected) & 65535
        if self.window <= distance < 32768:
            self.packets.clear()
            self.expected = packet.sequence
            self.started = False
            distance = 0
        if distance >= self.window:
            return False
        self.packets.setdefault(packet.sequence, packet)
        return True

    def pop(self) -> RTPPacket | None:
        if self.expected is None:
            return None
        if not self.started:
            if len(self.packets) < self.depth:
                return None
            self.started = True
        packet = self.packets.pop(self.expected, None)
        self.expected = (self.expected + 1) & 65535
        return packet

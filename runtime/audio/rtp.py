"""Bounded RTP packet parsing and fixed-depth sequence reordering."""

from __future__ import annotations

import asyncio
import secrets
import socket
from dataclasses import dataclass
from struct import pack, unpack_from

import numpy as np
import soxr

from ..pipeline.contracts import AudioFrame
from .codecs import decode_g711, encode_pcmu
from .streaming import AudioInput


@dataclass(frozen=True, slots=True)
class RTPPacket:
    sequence: int
    timestamp: int
    ssrc: int
    payload_type: int
    payload: bytes

    @classmethod
    def parse(cls, data: bytes) -> RTPPacket:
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


class MediaLeg(asyncio.DatagramProtocol):
    def __init__(self, session_id: str, source: AudioInput) -> None:
        self.session_id = session_id
        self.source = source
        self.buffer = JitterBuffer()
        self.remote_ssrc: int | None = None
        self.ssrc = secrets.randbits(32)
        self.seq = secrets.randbits(16)
        self.timestamp = secrets.randbits(32)
        self.outgoing: asyncio.Queue[bytes] = asyncio.Queue(50)
        self.transport: asyncio.DatagramTransport
        self.task: asyncio.Task[None]
        self.last_packet = 0.0

    async def open(self, relay: str, port: int) -> int:
        loop = asyncio.get_running_loop()
        self.transport, _ = await loop.create_datagram_endpoint(
            lambda: self, remote_addr=(relay, port), family=socket.AF_INET
        )
        self.last_packet = loop.time()
        self.local_host = str(self.transport.get_extra_info("sockname")[0])
        self.task = asyncio.create_task(self._play())
        return int(self.transport.get_extra_info("sockname")[1])

    def datagram_received(self, data: bytes, addr: tuple[str, int]) -> None:
        try:
            packet = RTPPacket.parse(data)
        except ValueError:
            return
        if packet.payload_type != 0 or len(packet.payload) != 160:
            return
        if self.remote_ssrc is None:
            self.remote_ssrc = packet.ssrc
        if self.remote_ssrc == packet.ssrc and self.buffer.push(packet):
            self.last_packet = asyncio.get_running_loop().time()

    async def _play(self) -> None:
        loop = asyncio.get_running_loop()
        deadline = loop.time()
        while True:
            deadline = max(deadline + 0.020, loop.time())
            await asyncio.sleep(deadline - loop.time())
            packet = self.buffer.pop()
            if self.buffer.started:
                pcm = decode_g711(packet.payload, 0) if packet else bytes(320)
                self.source.try_submit(self.session_id, pcm)
            if not self.outgoing.empty():
                payload = self.outgoing.get_nowait()
                self.outgoing.task_done()
                self.transport.sendto(
                    RTPPacket(self.seq, self.timestamp, self.ssrc, 0, payload).encode()
                )
                self.seq = (self.seq + 1) & 65535
            self.timestamp = (self.timestamp + 160) & 0xFFFFFFFF

    async def output(self, frame: AudioFrame) -> None:
        if frame.session_id != self.session_id or frame.channels != 1:
            raise ValueError("unexpected audio frame")
        samples = np.frombuffer(frame.data, dtype="<i2")
        if frame.sample_rate != 8000:
            samples = soxr.resample(samples, frame.sample_rate, 8000)
        payload = encode_pcmu(samples.tobytes())
        for start in range(0, len(payload), 160):
            await self.outgoing.put(payload[start : start + 160].ljust(160, b"\xff"))

    async def flush(self, session_id: str) -> None:
        if session_id == self.session_id:
            while not self.outgoing.empty():
                self.outgoing.get_nowait()
                self.outgoing.task_done()

    async def close(self) -> None:
        self.transport.close()
        self.task.cancel()
        await asyncio.gather(self.task, return_exceptions=True)

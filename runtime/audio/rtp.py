"""Bounded RTP packet parsing and fixed-depth sequence reordering."""

from __future__ import annotations

import asyncio
import secrets
import socket
from dataclasses import dataclass
from struct import pack, unpack_from

import numpy as np

from ..execution import supervise
from ..pipeline.contracts import AudioFrame
from ..telemetry.metrics import MetricRegistry
from .codecs import (
    PACKET_MS,
    PACKET_SAMPLES,
    TELEPHONY_RATE,
    AudioFormat,
    decode_g711,
    decode_pcm,
    encode_pcmu,
    encode_pcmu_samples,
)
from .ingress import AudioInput
from .resampling import StreamingResampler

_SILENCE = bytes(PACKET_SAMPLES * 2)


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


class MediaLeg(asyncio.DatagramProtocol):
    def __init__(
        self, session_id: str, source: AudioInput, metrics: MetricRegistry | None = None
    ) -> None:
        self.session_id = session_id
        self.source = source
        self.buffer = JitterBuffer()
        registry = metrics or MetricRegistry()
        self._metrics = registry
        self._received = {
            outcome: registry.counter("runtime_rtp_received_total", {"outcome": outcome})
            for outcome in (
                "accepted",
                "malformed",
                "unsupported",
                "unexpected_source",
                "late",
                "duplicate",
            )
        }
        self._sent = registry.counter("runtime_rtp_sent_total")
        self._gaps = registry.counter("runtime_rtp_playout_gaps_total")
        self.remote_ssrc: int | None = None
        self.ssrc = secrets.randbits(32)
        self.seq = secrets.randbits(16)
        self.timestamp = secrets.randbits(32)
        self.outgoing: asyncio.Queue[bytes] = asyncio.Queue(50)
        self.transport: asyncio.DatagramTransport
        self.task: asyncio.Task[None]
        self.last_packet = 0.0
        self._lease_until = 0.0

        self._resampler: StreamingResampler | None = None
        self._pending = b""
        self._writer: asyncio.Task[object] | None = None

    def confirm_lease(self, deadline: float) -> None:
        """Allow playout only after the control plane confirms activation."""
        self._lease_until = deadline

    async def open(self, relay: str, port: int) -> int:
        loop = asyncio.get_running_loop()
        self.transport, _ = await loop.create_datagram_endpoint(
            lambda: self, remote_addr=(relay, port), family=socket.AF_INET
        )
        self.last_packet = loop.time()
        self.local_host = str(self.transport.get_extra_info("sockname")[0])
        self.task = supervise(self._play(), "rtp-playout", self._metrics)
        return int(self.transport.get_extra_info("sockname")[1])

    def datagram_received(self, data: bytes, addr: tuple[str, int]) -> None:
        if asyncio.get_running_loop().time() >= self._lease_until:
            return
        try:
            packet = RTPPacket.parse(data)
        except ValueError:
            self._received["malformed"].increment()
            return
        if packet.payload_type != 0 or len(packet.payload) != PACKET_SAMPLES:
            self._received["unsupported"].increment()
            return
        if self.remote_ssrc is None:
            self.remote_ssrc = packet.ssrc
        if self.remote_ssrc != packet.ssrc:
            self._received["unexpected_source"].increment()
            return
        if packet.sequence in self.buffer.packets:
            self._received["duplicate"].increment()
        elif self.buffer.push(packet):
            self._received["accepted"].increment()
            self.last_packet = asyncio.get_running_loop().time()
        else:
            self._received["late"].increment()

    async def _play(self) -> None:
        loop = asyncio.get_running_loop()
        deadline = loop.time()
        while True:
            deadline = max(deadline + PACKET_MS / 1000, loop.time())
            await asyncio.sleep(deadline - loop.time())
            if loop.time() >= self._lease_until:
                continue
            packet = self.buffer.pop()
            if self.buffer.started:
                if packet is None:
                    self._gaps.increment()
                pcm = decode_g711(packet.payload, 0) if packet else _SILENCE
                if not self.source.try_submit(
                    self.session_id, pcm, playing=not self.outgoing.empty()
                ):
                    # The ingress consumer has exited. Wake the lease monitor.
                    return
            if not self.outgoing.empty():
                payload = self.outgoing.get_nowait()
                self.outgoing.task_done()
                self.transport.sendto(
                    RTPPacket(self.seq, self.timestamp, self.ssrc, 0, payload).encode()
                )
                self._sent.increment()
                self.seq = (self.seq + 1) & 65535
            self.timestamp = (self.timestamp + PACKET_SAMPLES) & 0xFFFFFFFF

    async def output(self, frame: AudioFrame) -> None:
        if frame.session_id != self.session_id or frame.channels != 1:
            raise ValueError("unexpected audio frame")
        if len(frame.data) % 2:
            raise ValueError("incomplete PCM16 sample")
        if not frame.data:
            return
        if self._resampler is None:
            self._resampler = StreamingResampler(frame.sample_rate, TELEPHONY_RATE, quality="LQ")
        elif self._resampler.input_rate != frame.sample_rate:
            raise ValueError("sample rate changed during a response")
        await self._write(self._resampler, frame.data, final=False)

    async def finish(self, session_id: str) -> None:
        """Drain the response filter and pad only the last partial packet."""
        if session_id == self.session_id and self._resampler is not None:
            await self._write(self._resampler, b"", final=True)

    @staticmethod
    def _convert(stream: StreamingResampler, data: bytes, final: bool) -> bytes:
        samples = (
            decode_pcm(data, AudioFormat(stream.input_rate))
            if data
            else np.empty(0, dtype=np.float32)
        )
        converted = stream.process(samples, final=final)
        return encode_pcmu_samples(converted)

    async def _write(self, stream: StreamingResampler, data: bytes, *, final: bool) -> None:
        if self._writer is not None:
            raise RuntimeError("concurrent writes on one media leg")
        self._writer = asyncio.current_task()
        try:
            if stream.input_rate == TELEPHONY_RATE:
                converted = encode_pcmu(data)
            else:
                converted = await self.source.output_pool.run(self._convert, stream, data, final)
            payload = self._pending + converted
            if final:
                payload += b"\xff" * (-len(payload) % PACKET_SAMPLES)
            complete = len(payload) - len(payload) % PACKET_SAMPLES
            self._pending = payload[complete:]
            for start in range(0, complete, PACKET_SAMPLES):
                await self.outgoing.put(payload[start : start + PACKET_SAMPLES])
            if final:
                self._resampler = None
        except BaseException:
            # Discard the filter even if its native thread is still unwinding.
            self._resampler = None
            self._pending = b""
            raise
        finally:
            self._writer = None

    async def flush(self, session_id: str) -> None:
        if session_id == self.session_id:
            self._resampler = None
            self._pending = b""
            if self._writer is not None:
                self._writer.cancel()
                await asyncio.gather(self._writer, return_exceptions=True)
            while not self.outgoing.empty():
                self.outgoing.get_nowait()
                self.outgoing.task_done()

    async def close(self) -> None:
        self.confirm_lease(0)
        self.transport.close()
        self.task.cancel()
        try:
            await self.flush(self.session_id)
        finally:
            await asyncio.gather(self.task, return_exceptions=True)
            self.buffer.packets.clear()

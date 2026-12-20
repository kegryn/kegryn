from __future__ import annotations

import asyncio
import secrets
import socket
from dataclasses import dataclass
from struct import pack, unpack_from

from ..audio.codecs import (
    PACKET_MS,
    PACKET_SAMPLES,
    decode_g711,
)
from ..execution.tasks import supervise
from ..telemetry.metrics import MetricRegistry
from .input import AudioInput
from .jitter import JitterBuffer
from .output import AudioPlayback
from .recording import Recording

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


class MediaLeg(asyncio.DatagramProtocol):
    def __init__(
        self, session_id: str, source: AudioInput, metrics: MetricRegistry | None = None
    ) -> None:
        self.session_id = session_id
        self.source = source
        self.buffer = JitterBuffer()
        self.recording: Recording | None = None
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
        self._underruns = registry.counter("runtime_playback_underruns_total")
        self._starved = registry.counter("runtime_playback_underrun_seconds_total")
        self._starving = False
        self._sent = registry.counter("runtime_rtp_sent_total")
        self._gaps = registry.counter("runtime_rtp_playout_gaps_total")
        self._empty = registry.counter("runtime_rtp_empty_ticks_total")
        self._holes = registry.counter("runtime_rtp_sequence_gaps_total")
        self._silence = registry.counter("runtime_rtp_silence_frames_total")
        self._paused = registry.counter("runtime_rtp_pause_samples_total")
        self._previous: RTPPacket | None = None
        self.remote_ssrc: int | None = None
        self.ssrc = secrets.randbits(32)
        self.seq = secrets.randbits(16)
        self.timestamp = secrets.randbits(32)
        self.playback = AudioPlayback(session_id, source)
        self.transport: asyncio.DatagramTransport
        self.task: asyncio.Task[None]
        self.last_packet = 0.0
        self._lease_until = 0.0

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

    def _decode(self, packet: RTPPacket | None) -> bytes:
        if packet is None:
            self._gaps.increment()
            if self.buffer.packets:
                self._holes.increment()
            else:
                self._empty.increment()
            return _SILENCE

        previous = self._previous
        self._previous = packet
        if previous and (packet.sequence - previous.sequence) & 65535 == 1:
            # DTX keeps consecutive sequence numbers while the RTP clock advances.
            elapsed = (packet.timestamp - previous.timestamp) & 0xFFFFFFFF
            if PACKET_SAMPLES < elapsed < 2**31:
                self._paused.increment(elapsed - PACKET_SAMPLES)
        pcm = decode_g711(packet.payload, 0)
        if pcm == _SILENCE:
            self._silence.increment()
        return pcm

    def _observe_playback(self) -> None:
        starving = self.playback.underrun
        if starving:
            if not self._starving:
                self._underruns.increment()
            self._starved.increment(PACKET_MS / 1000)
        self._starving = starving

    async def _play(self) -> None:
        loop = asyncio.get_running_loop()
        deadline = loop.time()
        while True:
            deadline = max(deadline + PACKET_MS / 1000, loop.time())
            await asyncio.sleep(deadline - loop.time())
            if loop.time() >= self._lease_until:
                continue
            pcm = _SILENCE
            payload = None
            packet = self.buffer.pop()
            if self.buffer.started:
                pcm = self._decode(packet)
                if not self.source.try_submit(
                    self.session_id, pcm, playing=not self.playback.outgoing.empty()
                ):
                    # The ingress consumer has exited. Wake the lease monitor.
                    return
            self._observe_playback()
            if not self.playback.outgoing.empty():
                payload = self.playback.outgoing.get_nowait()
                self.playback.outgoing.task_done()
                self.transport.sendto(
                    RTPPacket(self.seq, self.timestamp, self.ssrc, 0, payload).encode()
                )
                self.playback.sent_samples += PACKET_SAMPLES
                self.playback.playing = self.playback.pending
                self.source.note_playback(
                    self.session_id, loop.time(), audible=bool(payload.strip(b"\xff\x7f"))
                )
                self._sent.increment()
                self.seq = (self.seq + 1) & 65535
            if self.recording is not None:
                self.recording.capture(pcm, payload)
            self.timestamp = (self.timestamp + PACKET_SAMPLES) & 0xFFFFFFFF

    async def close(self) -> None:
        self.confirm_lease(0)
        self.transport.close()
        self.task.cancel()
        try:
            await self.playback.flush(self.session_id)
        finally:
            await asyncio.gather(self.task, return_exceptions=True)
            self.buffer.packets.clear()
            if self.recording is not None:
                await self.recording.close()

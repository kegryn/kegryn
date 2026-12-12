"""One connected UDP socket per call. RTPengine supplies 20 ms PCMU packets."""

import asyncio
import secrets
import socket

import numpy as np
import soxr

from ..frames.audio import AudioFrame
from .input import AudioInput
from .rtp import JitterBuffer, RTPPacket
from .rtp_codec import decode_g711, encode_pcmu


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
                if self.source.queue_depth < 32:
                    await self.source.submit(self.session_id, pcm)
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

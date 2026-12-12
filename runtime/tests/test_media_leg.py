"""Exercise real UDP sockets through the canonical worker and voice pipeline."""

import asyncio
import socket

from runtime.agents.agent import Agent
from runtime.agents.config import AgentConfig
from runtime.audio.input import AudioInput
from runtime.audio.leg import MediaLeg
from runtime.audio.rtp import RTPPacket
from runtime.audio.rtp_codec import decode_g711
from runtime.audio.streaming import AudioChunkResult
from runtime.audio.vad import VADResult
from runtime.frames.audio import AudioFrame
from runtime.pipeline.voice import build_voice_pipeline
from runtime.processors.contracts import TranscriptEvent
from runtime.runtime import Runtime
from runtime.worker.pool import WorkerPool
from runtime.worker.worker import Worker


class Detector:
    async def process(self, sid, data):
        speech = any(data)
        return AudioChunkResult(
            pcm=data,
            sample_rate=16000,
            channels=1,
            vad=(VADResult(float(speech), speech),) * (1 if speech else 16),
        )

    async def close(self):
        pass

    async def remove_session(self, sid):
        pass


class Providers:
    async def stream_transcribe(self, audio, **kwargs):
        chunks = [chunk async for chunk in audio]
        assert chunks[0] == decode_g711(bytes(160), 0)
        yield TranscriptEvent(text="hello", is_final=True, speech_final=True)

    async def generate(self, prompt, **kwargs):
        assert prompt == "hello"
        return "hi"

    async def synthesize(self, text, *, session_id, sequence):
        assert text == "hi"
        return AudioFrame(
            session_id=session_id,
            sequence=sequence,
            data=b"\x00\x40" * 480,
            sample_rate=24000,
            channels=1,
        )


def test_udp_roundtrip():
    async def scenario():
        loop = asyncio.get_running_loop()
        relay = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
        relay.setblocking(False)
        relay.bind(("127.0.0.1", 0))
        source = AudioInput(Detector())
        runtime = Runtime(WorkerPool((Worker("test"),)))
        runtime.attach_audio_input(source)
        leg = MediaLeg("call", source)
        port = await leg.open("127.0.0.1", relay.getsockname()[1])
        provider = Providers()
        try:
            async with runtime:
                await runtime.load_agent(
                    Agent(AgentConfig("version", "test")),
                    build_voice_pipeline(provider, provider, provider, leg.output),
                )
                await runtime.create_session("call", "version")
                for seq in (0, 2, 1):
                    packet = RTPPacket(seq, 160 * seq, 42, 0, bytes([255 if seq else 0]) * 160)
                    await loop.sock_sendto(relay, packet.encode(), ("127.0.0.1", port))
                data, addr = await asyncio.wait_for(loop.sock_recvfrom(relay, 2048), 2)
                assert addr[1] == port
                answer = RTPPacket.parse(data)
                assert answer.payload_type == 0 and len(answer.payload) == 160
                assert answer.payload != b"\xff" * 160
        finally:
            await leg.close()
            relay.close()

    asyncio.run(scenario())

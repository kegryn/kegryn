"""Exercise real UDP sockets through the canonical ingress and voice pipeline."""

import asyncio
import socket
from unittest.mock import Mock

from runtime.agents.model import Agent, AgentConfig
from runtime.audio.codecs import decode_g711
from runtime.audio.streaming import AudioChunkResult
from runtime.audio.vad import VADResult
from runtime.frames.audio import AudioFrame
from runtime.pipeline.pipeline import build_voice_pipeline
from runtime.providers.events import TranscriptEvent
from runtime.runtime import Runtime
from runtime.transports.input import AudioInput
from runtime.transports.rtp import MediaLeg, RTPPacket


class Detector:
    async def process(self, sid, data):
        speech = any(data)
        return AudioChunkResult(
            pcm=data.ljust(1024 * (3 if speech else 10), bytes(1)),
            sample_rate=16000,
            channels=1,
            vad=(VADResult(float(speech), speech),) * (3 if speech else 10),
        )

    async def close(self):
        pass

    async def flush(self, session_id: str) -> AudioChunkResult | None:
        return None

    async def remove_session(self, sid):
        pass


class Providers:
    async def stream_transcribe(self, audio, **kwargs):
        chunks = [chunk async for chunk in audio]
        assert chunks[0] == decode_g711(bytes(160), 0).ljust(3072, bytes(1))
        yield TranscriptEvent(text="hello", is_final=True)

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
        runtime = Runtime()
        runtime.attach_audio_input(source)
        leg = MediaLeg("call", source)
        port = await leg.open("127.0.0.1", relay.getsockname()[1])
        provider = Providers()
        try:
            async with runtime:
                await runtime.create_session(
                    "call",
                    "agent",
                    composed=(
                        Agent(AgentConfig("agent", "test")),
                        build_voice_pipeline(provider, provider, provider, leg.playback.output),
                    ),
                )
                await runtime.set_audio_output("call", leg.playback)
                leg.datagram_received(
                    RTPPacket(0, 0, 99, 0, bytes(160)).encode(), relay.getsockname()
                )
                assert leg.remote_ssrc is None
                leg.confirm_lease(loop.time() + 25)
                for seq in (0, 2, 1):
                    packet = RTPPacket(seq, 160 * seq, 42, 0, bytes([255 if seq else 0]) * 160)
                    await loop.sock_sendto(relay, packet.encode(), ("127.0.0.1", port))
                data, addr = await asyncio.wait_for(loop.sock_recvfrom(relay, 2048), 2)
                assert addr[1] == port
                answer = RTPPacket.parse(data)
                assert answer.payload_type == 0 and len(answer.payload) == 160
                assert answer.payload != b"\xff" * 160
                speech = runtime.metrics.histogram(
                    "runtime_speech_to_first_audio_seconds"
                ).snapshot()
                endpoint = runtime.metrics.histogram(
                    "runtime_endpoint_to_first_audio_seconds"
                ).snapshot()
                assert speech.count == endpoint.count == 1
                assert abs(speech.total - endpoint.total - 0.320) < 0.001
                assert runtime.metrics.counter("runtime_turn_interruptions_total").value == 0
        finally:
            await leg.close()
            relay.close()

    asyncio.run(scenario())


def test_packetization_is_independent_of_provider_chunk_size() -> None:
    import numpy as np

    async def render(size: int) -> bytes:
        source = AudioInput(Detector())
        leg = MediaLeg("call", source)
        audio = (np.sin(np.arange(2400) * 0.1) * 15000).astype("<i2")
        for offset in range(0, len(audio), size):
            await leg.playback.output(
                AudioFrame("call", offset, audio[offset : offset + size].tobytes(), 24000, 1)
            )
        await leg.playback.finish("call")
        await leg.playback.finish("call")
        await source.close()
        assert leg.playback.outgoing.qsize() == 5
        return b"".join(leg.playback.outgoing.get_nowait() for _ in range(5))

    async def scenario() -> None:
        whole, small, irregular, openai = await asyncio.gather(
            *(render(size) for size in (2400, 240, 137, 2048))
        )
        assert whole == small == irregular == openai

    asyncio.run(scenario())


def test_final_padding_and_barge_in_reset() -> None:
    from runtime.audio.codecs import encode_pcmu

    async def scenario() -> None:
        source = AudioInput(Detector())
        leg = MediaLeg("call", source)
        pcm = b"\x00\x40"
        await leg.playback.output(AudioFrame("call", 0, pcm * 640, 24000, 1))
        await leg.playback.flush("call")
        await leg.playback.finish("call")
        assert leg.playback.outgoing.empty()
        await leg.playback.output(AudioFrame("call", 1, pcm * 97, 8000, 1))
        assert leg.playback.outgoing.empty()
        await leg.playback.output(AudioFrame("call", 2, pcm * 80, 8000, 1))
        assert leg.playback.outgoing.get_nowait() == encode_pcmu(pcm * 160)
        assert leg.playback.outgoing.empty()
        await leg.playback.finish("call")
        assert leg.playback.outgoing.get_nowait() == encode_pcmu(pcm * 17) + b"\xff" * 143
        await leg.playback.output(AudioFrame("call", 3, pcm * 161, 8000, 1))
        await leg.playback.flush("call")
        await leg.playback.finish("call")
        assert leg.playback.outgoing.empty()

        await source.close()

    asyncio.run(scenario())


def test_barge_in_releases_backpressured_playback() -> None:
    async def scenario() -> None:
        leg = MediaLeg("call", Mock(spec=AudioInput))
        blocked = asyncio.Event()

        class SignallingQueue(asyncio.Queue[bytes]):
            async def put(self, item: bytes) -> None:
                if self.full():
                    blocked.set()
                await super().put(item)

        leg.playback.outgoing = SignallingQueue(1)
        frame = AudioFrame("call", 0, bytes(640), 8000, 1)
        writing = asyncio.create_task(leg.playback.output(frame))
        async with asyncio.timeout(1):
            await blocked.wait()
            await leg.playback.flush("call")
        assert writing.cancelled()
        assert leg.playback.outgoing.empty()

    asyncio.run(scenario())


def test_agent_edits_apply_only_to_new_calls():
    from unittest.mock import AsyncMock

    async def scenario():
        first, second = Mock(), Mock()
        for pipeline in (first, second):
            pipeline.close = AsyncMock()
            pipeline.on_session_end = AsyncMock()
        async with Runtime() as runtime:
            old = await runtime.create_session(
                "first",
                "support",
                composed=(Agent(AgentConfig("support", "Support", "old")), first),
            )
            new = await runtime.create_session(
                "second",
                "support",
                composed=(Agent(AgentConfig("support", "Support", "new")), second),
            )
            assert old.context.metadata["agent_instructions"] == "old"
            assert new.context.metadata["agent_instructions"] == "new"
            await runtime.close_session("first")
            first.close.assert_awaited_once()
            second.close.assert_not_awaited()
        second.close.assert_awaited_once()

    asyncio.run(scenario())


def test_closing_one_pipeline_keeps_worker_control_connected():
    from unittest.mock import AsyncMock

    async def scenario():
        control = AsyncMock()
        provider = Providers()
        pipeline = build_voice_pipeline(
            provider, provider, provider, AsyncMock(), tool_authorizer=control, tool_gateway=control
        )
        await pipeline.close()
        control.close.assert_not_awaited()

    asyncio.run(scenario())


def test_media_close_joins_blocked_writer_and_playout():
    async def scenario():
        leg = MediaLeg("call", Mock(spec=AudioInput))
        leg.transport = Mock()
        leg.task = asyncio.create_task(leg._play())
        leg.playback.outgoing = asyncio.Queue(1)
        leg.playback.outgoing.put_nowait(bytes(160))
        leg.buffer.push(RTPPacket(1, 160, 42, 0, bytes(160)))
        writer = asyncio.create_task(
            leg.playback.output(AudioFrame("call", 0, bytes(320), 8000, 1))
        )
        await asyncio.sleep(0)
        assert not writer.done()
        await leg.close()
        assert leg.task.done() and writer.cancelled()
        assert not leg.buffer.packets
        await leg.playback.outgoing.join()
        leg.transport.close.assert_called_once()

    asyncio.run(asyncio.wait_for(scenario(), 1))


def test_udp_resumes_after_silence_without_endless_synthetic_audio():
    async def scenario():
        loop = asyncio.get_running_loop()
        frames = asyncio.Queue()
        source = Mock(spec=AudioInput)

        def submit(sid, pcm, *, playing):
            frames.put_nowait(pcm)
            return True

        source.try_submit.side_effect = submit
        leg = MediaLeg("call", source)
        with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as relay:
            relay.bind(("127.0.0.1", 0))
            port = await leg.open("127.0.0.1", relay.getsockname()[1])
            leg.confirm_lease(loop.time() + 10)
            try:

                def send(first):
                    for seq in range(first, first + 3):
                        packet = RTPPacket(seq, seq * 160, 42, 0, bytes(160))
                        relay.sendto(packet.encode(), ("127.0.0.1", port))

                send(0)
                for _ in range(3):
                    assert any(await frames.get())
                for _ in range(32):
                    assert await frames.get() == bytes(320)
                await asyncio.sleep(0.12)
                assert frames.empty()
                send(3)
                for _ in range(3):
                    assert any(await frames.get())
                source.try_submit.side_effect = None
                source.try_submit.return_value = False
                send(6)
                await asyncio.wait_for(leg.task, 1)
            finally:
                await leg.close()

    asyncio.run(asyncio.wait_for(scenario(), 4))


def test_playout_distinguishes_holes_silence_and_timestamp_pause():
    from runtime.telemetry.metrics import MetricRegistry

    metrics = MetricRegistry()
    leg = MediaLeg("call", Mock(spec=AudioInput), metrics)
    silence = bytes([255]) * 160
    leg._decode(RTPPacket(65535, 0xFFFFFF60, 42, 0, silence))
    leg._decode(None)
    leg._decode(RTPPacket(0, 320, 42, 0, silence))
    leg.buffer.push(RTPPacket(2, 640, 42, 0, silence))
    leg._decode(None)
    for key, count in (
        ("silence_frames", 2),
        ("pause_samples", 320),
        ("empty_ticks", 1),
        ("sequence_gaps", 1),
        ("playout_gaps", 2),
    ):
        assert metrics.counter(f"runtime_rtp_{key}_total").value == count

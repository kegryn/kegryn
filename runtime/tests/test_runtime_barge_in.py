"""Runtime-level barge-in tests across session cancellation and audio output."""

import asyncio
from collections.abc import AsyncIterator

from runtime.agents.model import Agent, AgentConfig
from runtime.frames.audio import AudioFrame
from runtime.frames.base import Frame
from runtime.frames.control import ControlFrame
from runtime.frames.text import TextFrame
from runtime.pipeline.context import PipelineContext
from runtime.pipeline.pipeline import Pipeline
from runtime.pipeline.processor import Processor
from runtime.processors.output import AudioOutputProcessor
from runtime.processors.tts import TTSProcessor
from runtime.runtime import Runtime


class BlockingSynthesizer:
    """Synthesis fake that remains active until barge-in cancels it."""

    def __init__(self) -> None:
        self.started = asyncio.Event()
        self.cancelled = asyncio.Event()

    async def stream_synthesize(
        self,
        text: str,
        *,
        session_id: str,
        sequence: int,
    ) -> AsyncIterator[AudioFrame]:
        self.started.set()
        try:
            await asyncio.Event().wait()
            yield AudioFrame(
                session_id=session_id,
                sequence=sequence,
                data=b"audio",
                sample_rate=24000,
                channels=1,
            )
        finally:
            self.cancelled.set()

    async def synthesize(
        self,
        text: str,
        *,
        session_id: str,
        sequence: int,
    ) -> AudioFrame:
        raise AssertionError("streaming synthesis is required")


def test_runtime_barge_in_cancels_tts_and_flushes_sink() -> None:
    async def scenario() -> None:
        synthesizer = BlockingSynthesizer()
        flushed: list[str] = []

        async def output(frame: AudioFrame) -> None:
            return None

        async def flush(session_id: str) -> None:
            flushed.append(session_id)

        runtime = Runtime()
        agent = Agent(AgentConfig(agent_id="agent-barge", name="Barge"))
        pipeline = Pipeline(
            (
                TTSProcessor(synthesizer),  # type: ignore[arg-type]
                AudioOutputProcessor(output),
            )
        )
        await runtime.register_agent(agent, pipeline)
        await runtime.start()
        session = await runtime.create_session("call-barge", agent.agent_id)
        await runtime.set_audio_output(session.session_id, output, flush=flush)

        response = asyncio.create_task(
            runtime.process(
                session.session_id,
                TextFrame(
                    session_id=session.session_id,
                    sequence=0,
                    text="This response should be interrupted.",
                    is_final=True,
                    role="assistant",
                ),
            )
        )
        await asyncio.wait_for(synthesizer.started.wait(), timeout=1.0)

        await asyncio.wait_for(
            runtime.interrupt_session(session.session_id),
            timeout=1.0,
        )
        result = await asyncio.gather(response, return_exceptions=True)

        assert isinstance(result[0], asyncio.CancelledError)
        assert synthesizer.cancelled.is_set()
        assert flushed == ["call-barge"]
        assert session.last_sequence == 1

        await runtime.close()

    asyncio.run(scenario())


class FrameRecorder(Processor):
    """Record frames to verify ingress speech-start dispatch order."""

    def __init__(self) -> None:
        self.frames: list[Frame] = []

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        self.frames.append(frame)
        return (frame,)


def test_runtime_audio_ingress_speech_start_dispatches_interrupt_before_audio() -> None:
    async def scenario() -> None:
        from runtime.audio.codecs import AudioFormat, SampleFormat
        from runtime.audio.streaming import AudioChunkResult
        from runtime.audio.vad import VADResult
        from runtime.transports.input import AudioInput

        class AudioSource:
            source_format = AudioFormat(16000, 1, SampleFormat.PCM_S16LE)

            async def process(self, session_id: str, data: bytes) -> AudioChunkResult:
                return AudioChunkResult(b"s" * 5120, 16000, 1, (VADResult(0.99, True),) * 5)

            async def flush(self, session_id: str) -> AudioChunkResult | None:
                return None

            async def remove_session(self, session_id: str) -> None:
                return None

            async def close(self) -> None:
                return None

        audio_input = AudioInput(AudioSource())  # type: ignore[arg-type]
        recorder = FrameRecorder()
        runtime = Runtime()
        runtime.attach_audio_input(audio_input)
        agent = Agent(AgentConfig(agent_id="agent-speech", name="Speech"))
        await runtime.register_agent(agent, Pipeline((recorder,)))
        await runtime.start()
        await runtime.create_session("call-speech", agent.agent_id)

        await audio_input.submit(
            "call-speech",
            b"speech pcm",
        )
        await asyncio.wait_for(audio_input.join(), timeout=1.0)

        assert len(recorder.frames) == 2
        assert isinstance(recorder.frames[0], ControlFrame)
        assert recorder.frames[0].sequence == 0
        assert isinstance(recorder.frames[1], AudioFrame)
        assert recorder.frames[1].sequence == 1

        await runtime.close()

    asyncio.run(scenario())


def test_vad_detection_interrupts_active_generation_and_flushes_output() -> None:
    async def scenario() -> None:
        from runtime.audio.codecs import AudioFormat, SampleFormat
        from runtime.audio.streaming import AudioChunkResult
        from runtime.audio.vad import VADResult
        from runtime.transports.input import AudioInput

        class VADSource:
            source_format = AudioFormat(16000, 1, SampleFormat.PCM_S16LE)

            async def process(self, session_id: str, data: bytes) -> AudioChunkResult:
                return AudioChunkResult(
                    pcm=b"s" * 5120,
                    sample_rate=16000,
                    channels=1,
                    vad=(VADResult(0.99, True),) * 5,
                )

            async def flush(self, session_id: str) -> AudioChunkResult | None:
                return None

            async def remove_session(self, session_id: str) -> None:
                return None

            async def close(self) -> None:
                return None

        synthesizer = BlockingSynthesizer()
        flushed: list[str] = []

        async def output(frame: AudioFrame) -> None:
            return None

        async def flush(session_id: str) -> None:
            flushed.append(session_id)

        audio_input = AudioInput(VADSource())  # type: ignore[arg-type]
        runtime = Runtime()
        runtime.attach_audio_input(audio_input)
        agent = Agent(AgentConfig(agent_id="agent-vad-barge", name="VAD Barge"))
        pipeline = Pipeline(
            (
                TTSProcessor(synthesizer),  # type: ignore[arg-type]
                AudioOutputProcessor(output),
            )
        )
        await runtime.register_agent(agent, pipeline)
        await runtime.start()
        session = await runtime.create_session("call-vad-barge", agent.agent_id)
        await runtime.set_audio_output(session.session_id, output, flush=flush)

        response = asyncio.create_task(
            runtime.process(
                session.session_id,
                TextFrame(
                    session_id=session.session_id,
                    sequence=0,
                    text="Interrupt this active response.",
                    is_final=True,
                    role="assistant",
                ),
            )
        )
        await asyncio.wait_for(synthesizer.started.wait(), timeout=1.0)
        await audio_input.submit(session.session_id, b"speech pcm")
        await asyncio.wait_for(audio_input.join(), timeout=1.0)
        result = await asyncio.gather(response, return_exceptions=True)

        assert isinstance(result[0], asyncio.CancelledError)
        assert synthesizer.cancelled.is_set()
        assert flushed == [session.session_id]
        assert runtime.metrics.counter("runtime_turn_interruptions_total").value == 1
        assert runtime.metrics.histogram("runtime_interruption_seconds").snapshot().count == 1
        lane = {"lane": "interrupt"}
        assert runtime.metrics.gauge("runtime_pipeline_waiters", lane).value == 0
        assert (
            runtime.metrics.histogram("runtime_pipeline_queue_wait_seconds", lane).snapshot().count
            == 1
        )
        await runtime.close()

    asyncio.run(scenario())

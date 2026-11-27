"""Tests for runtime-owned audio normalization and VAD turn detection."""

import asyncio

from runtime.agents.agent import Agent
from runtime.agents.config import AgentConfig
from runtime.audio.formats import AudioFormat, SampleFormat
from runtime.audio.input import AudioInput
from runtime.audio.streaming import AudioChunkResult
from runtime.audio.vad import VADResult
from runtime.frames.audio import AudioFrame
from runtime.frames.base import Frame
from runtime.frames.control import ControlFrame
from runtime.pipeline.context import PipelineContext
from runtime.pipeline.pipeline import Pipeline
from runtime.processors.base import Processor
from runtime.runtime import Runtime
from runtime.worker.pool import WorkerPool
from runtime.worker.worker import Worker


class FakeAudioProcessor:
    source_format = AudioFormat(48000, 2, SampleFormat.PCM_S16LE)

    def __init__(self, detections: tuple[VADResult, ...]) -> None:
        self.detections = detections

    async def process(self, session_id: str, data: bytes) -> AudioChunkResult:
        assert data == b"raw-pcm"
        return AudioChunkResult(
            pcm=b"normalized-pcm",
            sample_rate=16000,
            channels=1,
            vad=self.detections,
        )

    async def remove_session(self, session_id: str) -> None:
        return None

    async def close(self) -> None:
        return None


class FrameRecorder(Processor):
    def __init__(self) -> None:
        self.frames: list[Frame] = []

    async def process(
        self,
        frame: Frame,
        context: PipelineContext,
    ) -> tuple[Frame, ...]:
        self.frames.append(frame)
        return (frame,)


def test_runtime_normalizes_audio_and_dispatches_vad_turn_start() -> None:
    async def scenario() -> None:
        processor = FakeAudioProcessor((VADResult(0.95, True),))
        audio_input = AudioInput(processor)  # type: ignore[arg-type]
        recorder = FrameRecorder()
        runtime = Runtime(WorkerPool((Worker("worker-audio-vad"),)))
        runtime.attach_audio_input(audio_input)
        agent = Agent(AgentConfig(agent_id="agent-audio-vad", name="Audio VAD"))
        await runtime.register_agent(agent, Pipeline((recorder,)))
        await runtime.start()
        session = await runtime.create_session("call-audio-vad", agent.agent_id)

        await audio_input.submit(session.session_id, b"raw-pcm")
        await asyncio.wait_for(audio_input.join(), timeout=1.0)

        assert len(recorder.frames) == 2
        control, audio = recorder.frames
        assert isinstance(control, ControlFrame)
        assert control.action == "user_turn_started"
        assert control.sequence == 0
        assert isinstance(audio, AudioFrame)
        assert audio.sequence == 1
        assert audio.data == b"normalized-pcm"
        assert audio.sample_rate == 16000
        assert audio.channels == 1
        assert runtime.metrics.counter("runtime_audio_ingress_chunks_total").value == 1
        assert runtime.metrics.counter("runtime_vad_windows_total").value == 1
        assert runtime.metrics.counter("runtime_vad_speech_windows_total").value == 1
        assert runtime.metrics.counter("runtime_turn_interruptions_total").value == 1

        await runtime.close()

    asyncio.run(scenario())

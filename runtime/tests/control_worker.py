"""Loopback worker for TestVoiceControl. All provider traffic stays local."""

import os
import sys
from pathlib import Path

import tldextract
import uvloop
from runtime.agents.agent import Agent
from runtime.agents.config import AgentConfig
from runtime.audio.formats import AudioFormat
from runtime.audio.input import AudioInput
from runtime.audio.streaming import StreamingAudioProcessor
from runtime.audio.vad import SileroVAD
from runtime.bridge.client import ControlPlaneClient
from runtime.pipeline.voice import build_voice_pipeline
from runtime.privacy.analyzer import PresidioAnalyzer
from runtime.privacy.anonymizer import PresidioAnonymizer
from runtime.privacy.config import PrivacyConfig
from runtime.privacy.processor import PIIAnonymizationProcessor
from runtime.processors.contracts import TextDelta, ToolCallEvent, ToolDefinition, TranscriptEvent
from runtime.runtime import Runtime
from runtime.service import RuntimeService, create_server, server_credentials
from runtime.tests.test_media_leg import Detector, Providers
from runtime.worker.pool import WorkerPool
from runtime.worker.worker import Worker


class Fixture(Providers):
    async def stream_transcribe(self, audio, **kwargs):
        chunks = [chunk async for chunk in audio]
        assert any(any(chunk) for chunk in chunks)
        yield TranscriptEvent(
            text="Call status for test@example.com", is_final=True, speech_final=True
        )

    async def stream_generate(self, prompt, *, messages, tools, **kwargs):
        assert "test@example.com" not in prompt
        if messages[-1].role == "tool":
            assert '"state":"active"' in messages[-1].content
            yield TextDelta("hi")
        else:
            yield ToolCallEvent(call_id="fixture", name=tools[0].name, arguments={})
        yield TextDelta("", is_final=True)


class Composer:
    def __init__(self, control):
        self.control = control
        cfg = PrivacyConfig()
        self.privacy = PIIAnonymizationProcessor(PresidioAnalyzer(cfg), PresidioAnonymizer(cfg))

    async def compose(self, org, version, config):
        assert config.allow_call_status and config.instructions == "fixture"
        provider = Fixture()

        async def unbound(frame):
            raise AssertionError("missing output")

        tool = ToolDefinition("call_status", "Current call", "read", {"type": "object"})
        return Agent(AgentConfig(version, version, tools=(tool,))), build_voice_pipeline(
            provider,
            provider,
            provider,
            unbound,
            privacy_processor=self.privacy,
            tool_authorizer=self.control,
            tool_gateway=self.control,
        )


async def main():
    # Use the packaged suffix snapshot so Presidio never downloads data in tests.
    tldextract.extract = tldextract.TLDExtract(suffix_list_urls=(), cache_dir=None)
    root = Path(sys.argv[1])
    identity = str(root / "control-client.pem")
    source = AudioInput(
        StreamingAudioProcessor(
            SileroVAD(os.environ["SILERO_VAD_MODEL"]), source_format=AudioFormat(8000)
        )
        if os.getenv("VOICE_TEST_PCMU")
        else Detector()
    )
    runtime = Runtime(WorkerPool((Worker("test"),)))
    runtime.attach_audio_input(source)
    credentials = server_credentials(
        root / "python-ca.crt", root / "server.pem", root / "server.pem"
    )
    async with (
        runtime,
        ControlPlaneClient(
            sys.argv[2],
            client_certificate=identity,
            client_key=identity,
            server_ca=str(root / "python-ca.crt"),
        ) as control,
    ):
        service = RuntimeService(runtime, Composer(control), source, "127.0.0.1", control)
        server, port = await create_server("127.0.0.1:0", credentials, servicer=service)
        await server.start()
        print(port, flush=True)
        await server.wait_for_termination()


if __name__ == "__main__":
    uvloop.run(main())

"""Exercise Python session churn with synthetic text and no provider traffic."""

import asyncio
import os
import time
from collections.abc import AsyncIterator

from runtime.agents.model import Agent, AgentConfig
from runtime.frames.text import TextFrame
from runtime.pipeline.pipeline import Pipeline
from runtime.processors.llm import LLMGenerationProcessor
from runtime.providers.events import TextDelta
from runtime.runtime import Runtime
from runtime.telemetry.export import export


class SyntheticModel:
    async def stream_generate(self, prompt: str, **kwargs: object) -> AsyncIterator[TextDelta]:
        yield TextDelta("synthetic answer", is_final=True)


async def run() -> None:
    duration = int(os.getenv("SOAK_SECONDS", "86400"))
    if duration <= 0:
        raise ValueError("SOAK_SECONDS must be positive")
    baseline = asyncio.all_tasks()
    async with Runtime() as runtime, export(runtime.metrics):
        deadline = time.monotonic() + duration
        completed = 0
        while time.monotonic() < deadline:
            sid = str(completed)
            pipeline = Pipeline((LLMGenerationProcessor(SyntheticModel()),))
            agent = Agent(AgentConfig("test", "Synthetic"))
            session = await runtime.create_session(sid, "test", composed=(agent, pipeline))
            for sequence in range(10):
                await session.process(TextFrame(sid, sequence, "synthetic input", True))
            await runtime.close_session(sid)
            completed += 1
            await asyncio.sleep(0.05)
    await asyncio.sleep(0)
    remaining = len(asyncio.all_tasks() - baseline)
    print(f"completed {completed} sessions in {duration}s, {remaining} tasks after close")
    if remaining:
        raise SystemExit(1)


if __name__ == "__main__":
    asyncio.run(run())

"""Regression tests for runtime admission and shutdown coordination."""

import asyncio

from runtime.agents.agent import Agent
from runtime.agents.config import AgentConfig
from runtime.frames.base import Frame
from runtime.frames.text import TextFrame
from runtime.pipeline.context import PipelineContext
from runtime.pipeline.pipeline import Pipeline
from runtime.processors.base import Processor
from runtime.runtime import Runtime
from runtime.worker.pool import WorkerPool
from runtime.worker.worker import Worker


class CloseRecorder(Processor):
    def __init__(self) -> None:
        self.closed = False

    async def process(
        self, frame: Frame, context: PipelineContext
    ) -> tuple[Frame, ...]:
        return (frame,)

    async def close(self) -> None:
        self.closed = True


def test_shutdown_waits_for_admitted_process_before_pipeline_close() -> None:
    async def scenario() -> None:
        processor = CloseRecorder()
        runtime = Runtime(WorkerPool((Worker("worker-admission"),)))
        agent = Agent(AgentConfig(agent_id="agent-admission", name="Assistant"))
        pipeline = Pipeline((processor,))
        await runtime.register_agent(agent, pipeline)
        await runtime.start()
        session = await runtime.create_session("call-admission", agent.agent_id)
        admitted = asyncio.Event()
        release = asyncio.Event()
        original_process = session.process

        async def delayed_process(frame: Frame) -> tuple[Frame, ...]:
            admitted.set()
            await release.wait()
            return await original_process(frame)

        setattr(session, "process", delayed_process)
        processing = asyncio.create_task(
            runtime.process(
                session.session_id,
                TextFrame(
                    session_id=session.session_id,
                    sequence=0,
                    text="hello",
                    is_final=True,
                    role="user",
                ),
            )
        )
        await admitted.wait()
        closing = asyncio.create_task(runtime.close())
        await asyncio.sleep(0)
        assert not processor.closed
        release.set()
        result = await asyncio.gather(processing, return_exceptions=True)
        await closing
        assert isinstance(result[0], RuntimeError)
        assert processor.closed
        assert not runtime._inflight_processes

    asyncio.run(scenario())
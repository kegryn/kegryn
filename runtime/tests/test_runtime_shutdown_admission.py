

def test_runtime_shutdown_waits_for_admitted_process_before_pipeline_close() -> None:
    async def scenario() -> None:
        processor = BlockingProcessor()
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

        session.process = delayed_process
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
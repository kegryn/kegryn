import asyncio

from runtime.processors.speech.session import TTSSessionState


def test_tracks_text_and_sequence_state_per_session() -> None:
    state = TTSSessionState()

    state.set_text_buffer("session-a", "partial")
    state.set_audio_sequence("session-a", 8)

    assert state.text_buffer("session-a") == "partial"
    assert state.audio_sequence("session-a", 1) == 8
    assert state.text_buffer("session-b") == ""
    assert state.audio_sequence("session-b", 3) == 3


def test_clear_turn_preserves_active_task() -> None:
    async def scenario() -> None:
        state = TTSSessionState()
        task = asyncio.create_task(asyncio.sleep(0))
        state.set_text_buffer("session-a", "partial")
        state.set_audio_sequence("session-a", 4)
        state.set_active_task("session-a", task)

        state.clear_turn("session-a")

        assert state.text_buffer("session-a") == ""
        assert state.audio_sequence("session-a", 2) == 2
        assert state.active_task("session-a") is task

        await task

    asyncio.run(scenario())


def test_clear_active_task_only_removes_matching_task() -> None:
    async def scenario() -> None:
        state = TTSSessionState()
        first = asyncio.create_task(asyncio.sleep(0))
        second = asyncio.create_task(asyncio.sleep(0))
        state.set_active_task("session-a", second)

        state.clear_active_task("session-a", first)

        assert state.active_task("session-a") is second

        state.clear_active_task("session-a", second)
        assert state.active_task("session-a") is None
        await asyncio.gather(first, second)

    asyncio.run(scenario())


def test_clear_all_removes_session_state() -> None:
    async def scenario() -> None:
        state = TTSSessionState()
        task = asyncio.create_task(asyncio.sleep(0))
        state.set_text_buffer("session-a", "partial")
        state.set_audio_sequence("session-a", 4)
        state.set_active_task("session-a", task)

        state.clear_all()

        assert state.active_session_ids() == ()
        assert state.text_buffer("session-a") == ""
        assert state.audio_sequence("session-a", 2) == 2
        await task

    asyncio.run(scenario())

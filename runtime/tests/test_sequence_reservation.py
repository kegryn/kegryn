"""Atomic frame sequence allocator tests."""

import asyncio

from runtime.session.sequencing import FrameSequence


def test_frame_sequence_reserves_unique_values_for_simultaneous_producers() -> None:
    async def scenario() -> None:
        sequence = FrameSequence()
        reservations = await asyncio.gather(*(sequence.reserve() for _ in range(100)))

        assert sorted(reservations) == list(range(100))
        assert sequence.last_reserved == 99

    asyncio.run(scenario())


def test_frame_sequence_continues_from_existing_session_sequence() -> None:
    async def scenario() -> None:
        sequence = FrameSequence(initial=41)

        assert await sequence.reserve() == 42
        assert await sequence.reserve() == 43

    asyncio.run(scenario())

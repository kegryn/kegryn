"""Bounded capture of the two directions of a leased RTPengine PCMU leg."""

import asyncio
import os
import struct
import wave
from contextlib import ExitStack
from pathlib import Path
from uuid import UUID

import numpy as np

from ..audio.codecs import PACKET_SAMPLES, decode_g711
from ..telemetry.metrics import MetricRegistry

STAGING = Path("/var/lib/kegryn/recordings")


class Recording:
    def __init__(self, session_id: str, metrics: MetricRegistry, root: Path = STAGING):
        self._path = root / f"{UUID(session_id)}.wav"
        self._partial = self._path.with_suffix(".part")
        self._failures = metrics.counter("runtime_recording_failures_total")
        self._queue: asyncio.Queue[bytes | None] = asyncio.Queue(maxsize=100)
        self._task: asyncio.Task[None] | None = None
        self._failed = False

    def capture(self, incoming: bytes, outgoing: bytes | None) -> None:
        if self._failed:
            return
        if self._task is None:
            self._task = asyncio.create_task(self._write(), name="recording")
        if self._queue.full():
            # Never stall a live call or publish a recording with missing audio.
            self._failed = True
            self._failures.increment()
            return
        stereo = np.zeros((PACKET_SAMPLES, 2), dtype="<i2")
        stereo[:, 0] = np.frombuffer(incoming, dtype="<i2")
        if outgoing is not None:
            stereo[:, 1] = np.frombuffer(decode_g711(outgoing, 0), dtype="<i2")
        self._queue.put_nowait(stereo.tobytes())

    def _open(self, stack: ExitStack) -> wave.Wave_write:
        flags = os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW
        file = stack.enter_context(os.fdopen(os.open(self._partial, flags, 0o600), "wb"))
        stack.callback(os.fsync, file.fileno())
        stack.callback(file.flush)
        audio = stack.enter_context(wave.open(file, "wb"))
        audio.setparams((2, 2, 8000, 0, "NONE", "not compressed"))
        return audio

    def _publish(self) -> None:
        # A second producer cannot overwrite a finalized capture.
        os.link(self._partial, self._path)
        self._partial.unlink()
        directory = os.open(self._path.parent, os.O_DIRECTORY)
        try:
            os.fsync(directory)
        finally:
            os.close(directory)

    async def _write(self) -> None:
        stack = ExitStack()
        batch = bytearray()
        try:
            try:
                audio = await asyncio.to_thread(self._open, stack)
                while not self._failed:
                    frame = await self._queue.get()
                    if frame is not None:
                        batch.extend(frame)
                        if len(batch) < 16000:
                            continue
                    if batch:
                        await asyncio.to_thread(audio.writeframesraw, bytes(batch))
                        batch.clear()
                    if frame is None:
                        break
            finally:
                await asyncio.to_thread(stack.close)
            if not self._failed:
                await asyncio.to_thread(self._publish)
        except (OSError, wave.Error, struct.error):
            if not self._failed:
                self._failed = True
                self._failures.increment()

    async def close(self) -> None:
        if self._task is None:
            return
        if not self._failed and not self._task.done():
            await self._queue.put(None)
        await asyncio.shield(self._task)

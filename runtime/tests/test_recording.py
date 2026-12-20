"""Exercise the leased RTPengine leg using synthetic PCMU packets."""

import asyncio
import json
import re
import socket
import wave
from pathlib import Path
from unittest.mock import Mock
from uuid import uuid4

import numpy as np
from runtime.telemetry.metrics import MetricRegistry
from runtime.transports.recording import Recording
from runtime.transports.rtp import MediaLeg, RTPPacket


def negotiate(command, session, port, control):
    request = {
        "command": command,
        "call-id": session,
        "from-tag": "caller",
        "sdp": "v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=test\r\nc=IN IP4 127.0.0.1\r\nt=0 0\r\n"
        f"m=audio {port} RTP/AVP 0\r\na=rtpmap:0 PCMU/8000\r\n",
        "flags": ["trust address"],
    }
    if command != "offer":
        request["to-tag"] = "agent"
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sock:
        sock.settimeout(2)
        sock.connect(("127.0.0.1", control))
        sock.send(str(uuid4()).encode() + b" " + json.dumps(request).encode())
        response = json.loads(sock.recv(8192).split(b" ", 1)[1])
    assert response["result"] == "ok", response
    if command != "delete":
        return int(re.search(r"m=audio (\d+)", response["sdp"])[1])


async def capture(root: Path, session: str, control: int = 0):
    metrics = MetricRegistry()
    loop = asyncio.get_running_loop()
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as relay:
        relay.bind(("127.0.0.1", 0))
        relay.setblocking(False)
        leg = MediaLeg(session, Mock(), metrics)
        leg.recording = Recording(session, metrics, root)
        host, remote = relay.getsockname()
        if control:
            remote = negotiate("offer", session, remote, control)
        port = await leg.open(host, remote)
        if control:
            port = negotiate("answer", session, port, control)
        try:
            await asyncio.sleep(0.04)
            assert not await asyncio.to_thread(lambda: list(root.iterdir()))
            leg.confirm_lease(loop.time() + 5)
            for i in range(10):
                packet = RTPPacket(i, i * 160, 42, 0, bytes([16]) * 160)
                relay.sendto(packet.encode(), ("127.0.0.1", port))
                leg.playback.outgoing.put_nowait(bytes([144]) * 160)
                await asyncio.sleep(0.02)
            await asyncio.wait_for(leg.playback.outgoing.join(), 2)
            reply = await asyncio.wait_for(loop.sock_recv(relay, 2048), 2)
            assert RTPPacket.parse(reply).payload == bytes([144]) * 160
            assert not await asyncio.to_thread(lambda: list(root.glob("*.wav")))
        finally:
            await leg.close()
            if control:
                negotiate("delete", session, port, control)

    path = root / f"{session}.wav"
    assert path.stat().st_mode & 0o777 == 0o600
    assert not await asyncio.to_thread(lambda: list(root.glob("*.part")))
    with wave.open(str(path)) as audio:
        assert (audio.getnchannels(), audio.getframerate(), audio.getsampwidth()) == (2, 8000, 2)
        samples = np.frombuffer(audio.readframes(audio.getnframes()), dtype="<i2").reshape(-1, 2)
        assert np.any((samples[:, 0] < 0) & (samples[:, 1] > 0))


def test_leased_duplex_recording(tmp_path):
    asyncio.run(capture(tmp_path, str(uuid4())))


def test_queue_pressure_does_not_publish_a_partial_recording(tmp_path):
    async def run():
        metrics = MetricRegistry()
        writer = Recording(str(uuid4()), metrics, tmp_path)
        for _ in range(110):
            writer.capture(bytes(320), None)
        await writer.close()
        assert metrics.counter("runtime_recording_failures_total").value == 1
        assert not list(tmp_path.glob("*.wav"))

    asyncio.run(run())


def test_replayed_recording_never_replaces_published_audio(tmp_path):
    session = str(uuid4())
    path = tmp_path / f"{session}.wav"
    path.write_bytes(b"first")
    metrics = MetricRegistry()

    async def run():
        writer = Recording(session, metrics, tmp_path)
        writer.capture(bytes(320), None)
        await writer.close()

    asyncio.run(run())
    assert path.read_bytes() == b"first"
    assert metrics.counter("runtime_recording_failures_total").value == 1

from runtime.audio.codecs import decode_g711, encode_pcmu
from runtime.transports.jitter import JitterBuffer
from runtime.transports.rtp import RTPPacket


def test_packet_roundtrip_and_wraparound():
    buffer = JitterBuffer(depth=2)
    first = RTPPacket(65535, 0, 1, 0, b"\xff" * 160)
    second = RTPPacket(0, 160, 1, 0, b"\xff" * 160)
    assert RTPPacket.parse(first.encode()) == first
    assert buffer.push(first)
    assert buffer.push(second)
    assert buffer.pop() == first
    assert buffer.pop() == second
    assert not buffer.push(first)


def test_pcmu_silence():
    assert decode_g711(b"\xff" * 160, 0) == bytes(320)
    assert encode_pcmu(bytes(320)) == b"\xff" * 160


def test_startup_loss_resynchronizes():
    buffer = JitterBuffer()
    for sequence in (0, 65, 66, 67):
        assert buffer.push(RTPPacket(sequence, 0, 1, 0, bytes(160)))
    assert buffer.pop().sequence == 65


def test_suppressed_silence_rebuffers_without_replaying_old_packets():
    for resume in (3, 53, 200):
        buffer = JitterBuffer()

        def packet(seq):
            return RTPPacket(seq, seq * 160, 1, 0, bytes(160))

        for seq in range(3):
            assert buffer.push(packet(seq))
        for seq in range(3):
            assert buffer.pop() == packet(seq)
        for _ in range(50):
            assert buffer.pop() is None
        assert not buffer.started
        assert not buffer.push(packet(2))
        played = []
        for seq in range(resume, resume + 100):
            assert buffer.push(packet(seq))
            if current := buffer.pop():
                played.append(current.sequence)
        assert played == list(range(resume, resume + 98))


def test_loss_concealed_once_and_duplicate_rejected():
    buffer = JitterBuffer(depth=2)

    def push(seq):
        return buffer.push(RTPPacket(seq, 0, 1, 0, bytes(160)))

    assert push(65534) and push(0)
    assert not push(0)
    assert buffer.pop().sequence == 65534
    assert buffer.pop() is None
    assert not push(65535)
    assert buffer.pop().sequence == 0
    assert buffer.pop() is None
    assert push(2)
    assert buffer.pop().sequence == 2


def test_incomplete_startup_burst_expires():
    buffer = JitterBuffer()
    for seq in (65535, 0):
        assert buffer.push(RTPPacket(seq, 0, 1, 0, bytes(160)))
    for _ in range(50):
        assert buffer.pop() is None
    assert not buffer.push(RTPPacket(0, 0, 1, 0, bytes(160)))
    for seq in range(1, 4):
        assert buffer.push(RTPPacket(seq, 0, 1, 0, bytes(160)))
    assert buffer.pop().sequence == 1


def test_g711_tables_match_original_codec_for_every_input() -> None:
    import hashlib

    import numpy as np

    codes = bytes(range(256))
    pcm = np.arange(-32768, 32768, dtype="<i2").tobytes()
    for output, expected in [
        (decode_g711(codes, 0), "3dab54339e520bb2c924826e3b72a917a2b612e9fd12fc867500f1d983a75827"),
        (decode_g711(codes, 8), "e04788d110e58ff8c70c93b8480190d973e3b67876b6119abbaec766cc75c174"),
        (encode_pcmu(pcm), "5ee7cf5f273f842d2234121e4cb0c98d6b20a99ac29026f94e05b36955b195be"),
    ]:
        assert hashlib.sha256(output).hexdigest() == expected

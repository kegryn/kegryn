from runtime.audio.rtp import JitterBuffer, RTPPacket
from runtime.audio.rtp_codec import decode_g711, encode_pcmu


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

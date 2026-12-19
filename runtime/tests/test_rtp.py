from runtime.audio.codecs import decode_g711, encode_pcmu
from runtime.audio.rtp import JitterBuffer, RTPPacket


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

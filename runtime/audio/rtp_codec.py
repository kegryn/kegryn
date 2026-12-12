"""G.711 PCM conversion without the removed audioop module."""

import struct


def decode_g711(payload: bytes, payload_type: int) -> bytes:
    samples = []
    for value in payload:
        if payload_type == 0:
            u = (~value) & 255
            magnitude = (((u & 15) << 3) + 132) << ((u >> 4) & 7)
            sample = 132 - magnitude if u & 128 else magnitude - 132
        elif payload_type == 8:
            a = value ^ 85
            segment = (a >> 4) & 7
            magnitude = (a & 15) << 4
            magnitude += 8 if segment == 0 else 264
            if segment > 1:
                magnitude <<= segment - 1
            sample = magnitude if a & 128 else -magnitude
        else:
            raise ValueError("unsupported RTP codec")
        samples.append(sample)
    return struct.pack("<" + "h" * len(samples), *samples)


def encode_pcmu(pcm: bytes) -> bytes:
    result = bytearray()
    for (sample,) in struct.iter_unpack("<h", pcm):
        sign = 128 if sample < 0 else 0
        magnitude = min(abs(sample), 32635) + 132
        exponent = max(0, magnitude.bit_length() - 8)
        mantissa = (magnitude >> (exponent + 3)) & 15
        result.append((~(sign | (exponent << 4) | mantissa)) & 255)
    return bytes(result)

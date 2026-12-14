#!/usr/bin/env bash
set -euo pipefail
scenario=$(realpath "$(dirname "$0")/pcmu.xml")
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp "$scenario" "$tmp/pcmu.xml"
cd "$tmp"
# G.711 mu-law samples for a 1 kHz tone at 8 kHz, two seconds.
python3 - <<'PY'
import struct
from pathlib import Path

pcm = bytes([255, 159, 152, 159, 255, 31, 24, 31]) * 2000
header = struct.pack("<4sI8sIHHIIHH4sI", b"RIFF", 36+len(pcm), b"WAVEfmt ",
                     16, 7, 1, 8000, 8000, 1, 8, b"data", len(pcm))
Path("tone.wav").write_bytes(header + pcm)
PY
sipp "${TARGET:-127.0.0.1:5090}" -sf pcmu.xml -s "${NUMBER:-+12025550101}" \
    -i "${LOCAL_IP:-127.0.0.1}" -mi "${LOCAL_IP:-127.0.0.1}" -p 5092 -mp 32000 \
    -m "${CALLS:-10}" -l "${CONCURRENT:-5}" -r "${CPS:-2}" -nostdin -timeout 300s -timeout_error

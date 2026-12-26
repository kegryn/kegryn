"""Exercise OpenSIPS B2B call setup and query both legs through MI."""

import argparse
import json
from pathlib import Path
import socket
import subprocess
import tempfile
import time
from urllib.error import URLError
from urllib.request import Request, urlopen
from uuid import uuid4


PROXY = ("127.0.0.1", 15060)
CALLER = ("127.0.0.1", 15061)
AGENT = ("127.0.0.1", 15062)


def send(peer, address, start_line, headers, body=""):
    lines = [start_line, *(f"{name}: {value}" for name, value in headers)]
    lines += [f"Content-Length: {len(body.encode())}", "", body]
    peer.sendto("\r\n".join(lines).encode(), address)


def receive(peer, prefix):
    deadline = time.monotonic() + 5
    while time.monotonic() < deadline:
        peer.settimeout(deadline - time.monotonic())
        packet, address = peer.recvfrom(65535)
        first, *headers = packet.decode().partition("\r\n\r\n")[0].split("\r\n")
        if first.startswith(prefix):
            return {
                name.lower(): value.strip()
                for name, value in (line.split(":", 1) for line in headers)
            }, address
    raise AssertionError(f"Timed out waiting for {prefix}")


def mi(method):
    request = Request(
        "http://127.0.0.1:18888/mi",
        data=json.dumps({"jsonrpc": "2.0", "method": method, "id": 1}).encode(),
        headers={"Content-Type": "application/json"},
    )
    with urlopen(request, timeout=1) as response:
        return json.load(response)["result"]


def wait_for_mi(process):
    deadline = time.monotonic() + 10
    while time.monotonic() < deadline and process.poll() is None:
        try:
            mi("b2b_logic:list")
            return
        except URLError:
            time.sleep(0.1)
    raise RuntimeError("OpenSIPS MI did not start")


def sdp(port):
    return (
        "v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=ownership proof\r\n"
        f"c=IN IP4 127.0.0.1\r\nt=0 0\r\nm=audio {port} RTP/AVP 0\r\n"
    )


def prove_ownership(caller, agent):
    origin_id = f"{uuid4()}@localhost"
    target = "sip:agent@127.0.0.1:15060"
    caller_from = "<sip:caller@127.0.0.1:15061>;tag=caller"
    headers = [
        ("Via", f"SIP/2.0/UDP 127.0.0.1:15061;branch=z9hG4bK{uuid4().hex}"),
        ("From", caller_from),
        ("To", f"<{target}>"),
        ("Call-ID", origin_id),
        ("CSeq", "1 INVITE"),
        ("Contact", "<sip:caller@127.0.0.1:15061>"),
        ("Max-Forwards", "70"),
        ("Content-Type", "application/sdp"),
    ]
    send(caller, PROXY, f"INVITE {target} SIP/2.0", headers, sdp(16000))
    invite, sender = receive(agent, "INVITE ")
    destination_id = invite["call-id"]
    assert origin_id != destination_id, "OpenSIPS reused the caller's dialog Call-ID"

    reply_headers = [(name, invite[name]) for name in ("via", "from", "call-id", "cseq")]
    reply_headers += [
        ("To", invite["to"] + ";tag=agent"),
        ("Contact", "<sip:agent@127.0.0.1:15062>"),
        ("Content-Type", "application/sdp"),
    ]
    send(agent, sender, "SIP/2.0 200 OK", reply_headers, sdp(16002))

    answer, _ = receive(caller, "SIP/2.0 200 ")
    assert answer["call-id"] == origin_id, "Caller received the destination dialog ID"
    dialog_uri = answer["contact"].split("<", 1)[1].split(">", 1)[0]
    send(caller, PROXY, f"ACK {dialog_uri} SIP/2.0", [
        ("Via", f"SIP/2.0/UDP 127.0.0.1:15061;branch=z9hG4bK{uuid4().hex}"),
        ("From", caller_from),
        ("To", answer["to"]),
        ("Call-ID", origin_id),
        ("CSeq", "1 ACK"),
        ("Max-Forwards", "70"),
    ])
    tuples = mi("b2b_logic:list")["Tuples"]
    assert len(tuples) == 1, tuples
    pair = tuples[0]
    assert pair["key"] and len(pair["SERVERS"]) == len(pair["CLIENTS"]) == 1, pair
    owned_ids = {
        leg["callid"]
        for leg in mi("b2b_entities:list")
        if leg["logic_key"] == pair["key"]
    }
    assert owned_ids == {origin_id, destination_id}, owned_ids
    print("OpenSIPS owns both SIP dialogs and reports them under one B2B session key.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--opensips", default="opensips")
    parser.add_argument("--module-path", type=Path)
    args = parser.parse_args()
    source = Path(__file__).with_name("b2b-ownership.cfg").read_text()
    if args.module_path:
        source = f"mpath={json.dumps(str(args.module_path))}\n" + source
    with tempfile.TemporaryDirectory() as work, socket.socket(
        socket.AF_INET, socket.SOCK_DGRAM
    ) as caller, socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as agent:
        caller.bind(CALLER)
        agent.bind(AGENT)
        config = Path(work) / "opensips.cfg"
        config.write_text(source)
        process = subprocess.Popen([args.opensips, "-F", "-f", str(config)])
        try:
            wait_for_mi(process)
            prove_ownership(caller, agent)
        finally:
            process.terminate()
            try:
                process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait()


if __name__ == "__main__":
    main()

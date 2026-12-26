"""Exercise OpenSIPS B2B call setup and query both legs through MI."""

import argparse
import json
import re
from pathlib import Path
import socket
import subprocess
import tempfile
from threading import Thread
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
            }, address, packet.partition(b"\r\n\r\n")[2]
    raise AssertionError(f"Timed out waiting for {prefix}")


def mi(method, params=None):
    payload = {"jsonrpc": "2.0", "method": method, "id": 1}
    if params is not None:
        payload["params"] = params
    request = Request(
        "http://127.0.0.1:18888/mi",
        data=json.dumps(payload).encode(),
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


def sdp(port, host="127.0.0.1"):
    return (
        "v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=ownership proof\r\n"
        f"c=IN IP4 {host}\r\nt=0 0\r\nm=audio {port} RTP/AVP 0\r\n"
    )


def serve_rtpengine(relay, requests):
    """Respond to OpenSIPS NG messages with deterministic relay SDP."""
    while True:
        try:
            packet, address = relay.recvfrom(65535)
        except OSError:
            return
        cookie, body = packet.split(b" ", 1)
        request = re.search(rb"7:command([0-9]+):([a-z]+)", body)
        command = request[2][:int(request[1])]
        if command == b"ping":
            reply = b"d6:result4:ponge"
        elif command in (b"offer", b"answer"):
            requests.append((command, body))
            host, port = ("172.30.9.10", 31000) if command == b"offer" else ("127.0.0.1", 21000)
            media = sdp(port, host).encode()
            reply = b"d6:result2:ok3:sdp" + str(len(media)).encode() + b":" + media + b"e"
        else:
            requests.append((command, body))
            reply = b"d6:result2:oke"
        relay.sendto(cookie + b" " + reply, address)


def start_call(caller, agent):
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
    invite, sender, offer = receive(agent, "INVITE ")
    assert b"c=IN IP4 172.30.9.10" in offer and b"m=audio 31000 RTP/AVP 0" in offer, offer
    destination_id = invite["call-id"]
    assert origin_id != destination_id, "OpenSIPS reused the caller's dialog Call-ID"

    return origin_id, destination_id, caller_from, invite, sender


def agent_reply(agent, invite, sender, status, body=""):
    reply_headers = [(name, invite[name]) for name in ("via", "from", "call-id", "cseq")]
    reply_headers += [
        ("To", invite["to"] + ";tag=agent"),
        ("Contact", "<sip:agent@127.0.0.1:15062>"),
    ]
    if body:
        reply_headers.append(("Content-Type", "application/sdp"))
    send(agent, sender, f"SIP/2.0 {status}", reply_headers, body)


def wait_for_delete(media_requests, start):
    deadline = time.monotonic() + 5
    while not any(command == b"delete" for command, _ in media_requests[start:]):
        if time.monotonic() >= deadline:
            raise AssertionError("RTPengine did not receive a delete")
        time.sleep(0.05)


def prove_rejection(caller, agent, media_requests):
    start = len(media_requests)
    origin_id, _, _, invite, sender = start_call(caller, agent)
    agent_reply(agent, invite, sender, "486 Busy Here")
    response, _, _ = receive(caller, "SIP/2.0 486 ")
    assert response["call-id"] == origin_id
    wait_for_delete(media_requests, start)
    print("Agent rejection reached the caller and released the relay session.")


def prove_ownership(caller, agent, media_requests):
    start = len(media_requests)
    origin_id, destination_id, caller_from, invite, sender = start_call(caller, agent)
    agent_reply(agent, invite, sender, "200 OK", sdp(16002))

    answer, _, answer_sdp = receive(caller, "SIP/2.0 200 ")
    assert b"m=audio 21000 RTP/AVP 0" in answer_sdp, answer_sdp
    assert answer["call-id"] == origin_id, "Caller received the destination dialog ID"
    dialog_uri = answer["contact"].split("<", 1)[1].split(">", 1)[0]
    send(caller, PROXY, f"ACK {dialog_uri} SIP/2.0", [
        ("Via", f"SIP/2.0/UDP 127.0.0.1:15061;branch=z9hG4bK{uuid4().hex}"),
        ("From", caller_from),
        ("To", answer["to"]),
        ("Call-ID", origin_id),
        ("CSeq", "1 ACK"),
        ("Route", answer["record-route"]),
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
    offers = [body for command, body in media_requests if command == b"offer"]
    assert offers and b"8:external8:internal" in offers[0], offers
    mi("b2b_logic:terminate_call", {"key": pair["key"]})
    for peer in (caller, agent):
        bye, sender, _ = receive(peer, "BYE ")
        send(peer, sender, "SIP/2.0 200 OK", [
            (name, bye[name]) for name in ("via", "from", "to", "call-id", "cseq")
        ])
    wait_for_delete(media_requests, start)
    print("B2B setup, relay SDP on both legs, MI hangup and relay cleanup passed.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--opensips", default="opensips")
    parser.add_argument("--module-path", type=Path)
    args = parser.parse_args()
    source = Path(__file__).with_name("b2b-ownership.cfg").read_text()
    edge = Path(__file__).resolve().parent.parent.joinpath("opensips.cfg").read_text()
    b2b_route = re.search(r"^route\[INBOUND_B2BUA\] \{.*?^\}", edge, re.MULTILINE | re.DOTALL)[0]
    source += "\n" + b2b_route.replace("$sp == 5069", "$sp == 15060").replace(
        "$rp == 5070", "$rp == 15062"
    ) + "\n"
    if args.module_path:
        source = f"mpath={json.dumps(str(args.module_path))}\n" + source
    with tempfile.TemporaryDirectory() as work, socket.socket(
        socket.AF_INET, socket.SOCK_DGRAM
    ) as caller, socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as agent, socket.socket(
        socket.AF_INET, socket.SOCK_DGRAM
    ) as relay:
        caller.bind(CALLER)
        agent.bind(AGENT)
        relay.bind(("127.0.0.1", 12222))
        media_requests = []
        Thread(target=serve_rtpengine, args=(relay, media_requests), daemon=True).start()
        config = Path(work) / "opensips.cfg"
        config.write_text(source)
        process = subprocess.Popen([args.opensips, "-F", "-f", str(config)])
        try:
            wait_for_mi(process)
            prove_ownership(caller, agent, media_requests)
            prove_rejection(caller, agent, media_requests)
        finally:
            process.terminate()
            try:
                process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait()


if __name__ == "__main__":
    main()

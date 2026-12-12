"""Check whether the runtime can answer an authenticated status RPC."""

import os
from pathlib import Path

import grpc
from kegryn.runtime import runtime_pb2, runtime_pb2_grpc

from .tls import read_certificate_files


def main() -> None:
    ca = Path(os.environ["RUNTIME_TLS_CA_FILE"]).read_bytes()
    cert, key = read_certificate_files(
        Path(os.environ["RUNTIME_PROBE_CERT_FILE"]),
        Path(os.environ["RUNTIME_PROBE_KEY_FILE"]),
    )
    credentials = grpc.ssl_channel_credentials(
        root_certificates=ca,
        certificate_chain=cert,
        private_key=key,
    )
    with grpc.secure_channel(
        os.environ["RUNTIME_PROBE_ADDRESS"],
        credentials,
        options=(("grpc.enable_http_proxy", 0),),
    ) as channel:
        stub = runtime_pb2_grpc.RuntimeServiceStub(channel)
        stub.GetRuntimeStatus(runtime_pb2.GetRuntimeStatusRequest(), timeout=2)


if __name__ == "__main__":
    main()

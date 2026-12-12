"""Check whether the runtime can answer an authenticated status RPC."""

import os
from pathlib import Path

import grpc
from kegryn.runtime import runtime_pb2, runtime_pb2_grpc

from .tls import TLS_DIR, ca_certificate_path, read_certificate_files


def main() -> None:
    ca = ca_certificate_path().read_bytes()
    cert_file = Path(os.environ.get("RUNTIME_PROBE_CERT_FILE", TLS_DIR / "probe.pem"))
    key_file = Path(os.environ.get("RUNTIME_PROBE_KEY_FILE", cert_file))
    cert, key = read_certificate_files(cert_file, key_file)
    credentials = grpc.ssl_channel_credentials(
        root_certificates=ca,
        certificate_chain=cert,
        private_key=key,
    )
    with grpc.secure_channel(
        os.environ.get("RUNTIME_PROBE_ADDRESS", "runtime:8090"),
        credentials,
        options=(("grpc.enable_http_proxy", 0),),
    ) as channel:
        stub = runtime_pb2_grpc.RuntimeServiceStub(channel)
        stub.GetRuntimeStatus(runtime_pb2.GetRuntimeStatusRequest(), timeout=2)


if __name__ == "__main__":
    main()

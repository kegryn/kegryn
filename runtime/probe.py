"""Check whether the runtime can answer an authenticated status RPC."""

import grpc
from kegryn.runtime import runtime_pb2, runtime_pb2_grpc

from .service import RUNTIME_ADDRESS, TLS_DIR


def main() -> None:
    ca = (TLS_DIR / "ca.crt").read_bytes()
    identity = (TLS_DIR / "probe.pem").read_bytes()
    credentials = grpc.ssl_channel_credentials(
        root_certificates=ca,
        certificate_chain=identity,
        private_key=identity,
    )
    with grpc.secure_channel(
        RUNTIME_ADDRESS,
        credentials,
        options=(("grpc.enable_http_proxy", 0),),
    ) as channel:
        stub = runtime_pb2_grpc.RuntimeServiceStub(channel)
        stub.GetRuntimeStatus(runtime_pb2.GetRuntimeStatusRequest(), timeout=2)


if __name__ == "__main__":
    main()

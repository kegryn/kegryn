"""File-backed mTLS credentials for the runtime listener and health probe."""

import logging
import os
from pathlib import Path
from threading import Lock

import grpc

LOGGER = logging.getLogger(__name__)
TLS_DIR = Path("/run/kegryn/runtime-tls")


def ca_certificate_path() -> Path:
    return Path(os.environ.get("RUNTIME_TLS_CA_FILE", TLS_DIR / "ca.crt"))


def read_certificate_files(cert_file: Path, key_file: Path) -> tuple[bytes, bytes]:
    cert = cert_file.read_bytes()
    return cert, cert if key_file == cert_file else key_file.read_bytes()


def server_credentials() -> grpc.ServerCredentials:
    ca_file = ca_certificate_path()
    cert_file = Path(os.environ.get("RUNTIME_TLS_CERT_FILE", TLS_DIR / "server.pem"))
    key_file = Path(os.environ.get("RUNTIME_TLS_KEY_FILE", cert_file))

    def read_material() -> tuple[bytes, bytes, bytes]:
        cert, key = read_certificate_files(cert_file, key_file)
        return ca_file.read_bytes(), cert, key

    current = read_material()
    lock = Lock()

    def fetch_configuration() -> grpc.ServerCertificateConfiguration | None:
        nonlocal current
        with lock:
            try:
                material = read_material()
            except OSError:
                LOGGER.exception("Failed to read renewed runtime TLS credentials")
                return None
            if material == current:
                return None
            ca, cert, key = material
            updated = grpc.ssl_server_certificate_configuration([(key, cert)], ca)
            current = material
            return updated

    ca, cert, key = current
    return grpc.dynamic_ssl_server_credentials(
        grpc.ssl_server_certificate_configuration([(key, cert)], ca),
        fetch_configuration,
        require_client_authentication=True,
    )

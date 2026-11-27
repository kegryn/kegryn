"""Small, dependency-free network address validation helpers."""

import ipaddress
import re
from ipaddress import IPv4Address, IPv6Address

from runtime.utils.errors import NetworkAddressError

IPAddress = IPv4Address | IPv6Address

_DNS_LABEL = re.compile(r"^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$")


def validate_port(port: int) -> int:
    """Validate and return a TCP/UDP port number."""
    if isinstance(port, bool) or not isinstance(port, int) or not 1 <= port <= 65535:
        raise NetworkAddressError("port must be an integer between 1 and 65535")
    return port


def parse_ip_address(value: str) -> IPAddress:
    """Parse an IPv4 or IPv6 address."""
    try:
        return ipaddress.ip_address(value)
    except ValueError as exc:
        raise NetworkAddressError(f"invalid IP address: {value!r}") from exc


def normalize_host(host: str) -> str:
    """Validate a DNS name or IP literal and return its normalized form."""
    if not host or host != host.strip() or any(char.isspace() for char in host):
        raise NetworkAddressError("host must be a non-empty value without whitespace")

    candidate = host[1:-1] if host.startswith("[") and host.endswith("]") else host
    try:
        return str(ipaddress.ip_address(candidate))
    except ValueError:
        pass

    if ":" in candidate or candidate.startswith("[") or candidate.endswith("]"):
        raise NetworkAddressError(f"invalid host: {host!r}")

    try:
        ascii_host = candidate.rstrip(".").encode("idna").decode("ascii").lower()
    except UnicodeError as exc:
        raise NetworkAddressError(f"invalid host: {host!r}") from exc

    if len(ascii_host) > 253 or not ascii_host:
        raise NetworkAddressError(f"invalid host: {host!r}")

    if any(not _DNS_LABEL.fullmatch(label) for label in ascii_host.split(".")):
        raise NetworkAddressError(f"invalid host: {host!r}")

    return ascii_host


def format_host_port(host: str, port: int) -> str:
    """Format a validated host and port, bracketing IPv6 literals."""
    normalized_host = normalize_host(host)
    validated_port = validate_port(port)
    if ":" in normalized_host:
        return f"[{normalized_host}]:{validated_port}"
    return f"{normalized_host}:{validated_port}"

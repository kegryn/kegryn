"""Shared exceptions for the agent runtime."""


class AgentRuntimeError(Exception):
    """Base exception for runtime failures."""


class ConfigurationError(AgentRuntimeError):
    """Raised when runtime configuration is invalid."""


class ProtocolError(AgentRuntimeError):
    """Raised when a runtime protocol message is invalid or unsupported."""


class RuntimeConnectionError(AgentRuntimeError):
    """Raised when communication with a runtime dependency fails."""


class OperationTimeoutError(AgentRuntimeError):
    """Raised when a runtime operation exceeds its deadline."""


class NetworkAddressError(AgentRuntimeError, ValueError):
    """Raised when a host, port, or IP address is invalid."""

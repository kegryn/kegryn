"""Configuration for a voice-agent runtime instance."""

from __future__ import annotations

from collections.abc import Awaitable, Callable
from contextlib import AsyncExitStack
from dataclasses import dataclass, field
from enum import Enum
from typing import TYPE_CHECKING

from .pipeline.contracts import (
    AudioOutput,
    ToolDefinition,
)
from .pipeline.voice import Pipeline, build_voice_pipeline
from .privacy.processor import PIIAnonymizationProcessor
from .registry import DEFAULT_PROVIDERS, ProviderRegistry

if TYPE_CHECKING:
    from kegryn.runtime import runtime_pb2

    from .bridge.client import ControlPlaneClient


@dataclass(frozen=True, slots=True)
class AgentConfig:
    """Immutable agent identity, instructions, and permitted tool declarations.

    Provider credentials and tool authorization are deliberately excluded.
    """

    agent_id: str
    name: str
    instructions: str = ""
    tools: tuple[ToolDefinition, ...] = ()

    def __post_init__(self) -> None:
        if not self.agent_id.strip():
            raise ValueError("agent_id must not be empty")
        if not self.name.strip():
            raise ValueError("name must not be empty")
        names = [tool.name for tool in self.tools]
        if len(names) != len(set(names)):
            raise ValueError("agent tool names must be unique")


class AgentState(Enum):
    """States supported by an agent instance."""

    CREATED = "created"
    RUNNING = "running"
    STOPPED = "stopped"
    FAILED = "failed"


class AgentLifecycle:
    """Enforces valid agent lifecycle transitions."""

    def __init__(self) -> None:
        self._state = AgentState.CREATED
        self._failure: str | None = None

    @property
    def state(self) -> AgentState:
        """Return the current lifecycle state."""
        return self._state

    @property
    def failure(self) -> str | None:
        """Return the recorded failure message, if any."""
        return self._failure

    def start(self) -> None:
        """Move a newly created agent into the running state."""
        if self._state is not AgentState.CREATED:
            raise RuntimeError(f"cannot start an agent in state {self._state.value}")
        self._state = AgentState.RUNNING

    def stop(self) -> None:
        """Stop a running, failed, or not-yet-started agent."""
        if self._state not in (AgentState.CREATED, AgentState.RUNNING, AgentState.FAILED):
            raise RuntimeError(f"cannot stop an agent in state {self._state.value}")
        self._state = AgentState.STOPPED

    def fail(self, error: str) -> None:
        """Mark an agent as failed and retain a safe diagnostic message."""
        if self._state in (AgentState.STOPPED, AgentState.FAILED):
            raise RuntimeError(f"cannot fail an agent in state {self._state.value}")
        if not error.strip():
            raise ValueError("failure message must not be empty")
        self._failure = error
        self._state = AgentState.FAILED


@dataclass(slots=True)
class Agent:
    """A configured agent instance with an explicit lifecycle.

    An agent describes the reusable runtime identity/configuration. Individual
    calls remain isolated in session objects.
    """

    config: AgentConfig
    _lifecycle: AgentLifecycle = field(default_factory=AgentLifecycle, init=False, repr=False)

    @property
    def agent_id(self) -> str:
        """Return the configured agent identifier."""
        return self.config.agent_id

    @property
    def state(self) -> AgentState:
        """Return the current lifecycle state."""
        return self._lifecycle.state

    @property
    def failure(self) -> str | None:
        """Return the failure message when the agent has failed."""
        return self._lifecycle.failure

    def start(self) -> None:
        """Mark the agent ready to accept runtime sessions."""
        self._lifecycle.start()

    def stop(self) -> None:
        """Stop the agent from accepting new runtime sessions."""
        self._lifecycle.stop()

    def fail(self, error: str) -> None:
        """Record an unrecoverable agent runtime failure."""
        self._lifecycle.fail(error)


# The resolver must enforce organization ownership and provider purpose.
CredentialResolver = Callable[[str, str, str], Awaitable[str]]


class AgentComposer:
    def __init__(
        self,
        resolver: CredentialResolver,
        output: AudioOutput,
        privacy: PIIAnonymizationProcessor,
        control: ControlPlaneClient | None = None,
        *,
        providers: ProviderRegistry = DEFAULT_PROVIDERS,
    ) -> None:
        self.providers = providers
        self._resolver = resolver
        self._output = output
        self._privacy = privacy
        self._control = control

    async def compose(
        self,
        organization_id: str,
        agent_id: str,
        config: runtime_pb2.AgentConfiguration,
    ) -> tuple[Agent, Pipeline]:
        enabled = config.allow_call_status or bool(config.external_actions)
        control = self._control if enabled else None
        if enabled and control is None:
            raise RuntimeError("tool gateway unavailable")
        tools = (
            (
                ToolDefinition(
                    "call_status",
                    "Read current call state",
                    "read",
                    {"type": "object", "properties": {}, "additionalProperties": False},
                ),
            )
            if config.allow_call_status
            else ()
        ) + tuple(
            ToolDefinition(
                item.name,
                item.description,
                "invoke",
                {"type": "object", "properties": {}, "additionalProperties": False},
            )
            for item in config.external_actions
        )
        refs = (config.stt, config.llm, config.tts)
        try:
            stt = self.providers[config.stt.provider].stt
            llm = self.providers[config.llm.provider].llm
            tts = self.providers[config.tts.provider].tts
        except KeyError:
            raise ValueError("unsupported streaming provider") from None
        if stt is None or llm is None or tts is None:
            raise ValueError("unsupported streaming provider combination")
        if not all(ref.model for ref in refs):
            raise ValueError("model and credential reference required")
        keys = [
            ref.credential
            if not ref.credential_ref
            else await self._resolver(organization_id, ref.provider, ref.credential_ref)
            for ref in refs
        ]
        if not all(keys):
            raise ValueError("provider credential unavailable")
        stt_key, llm_key, tts_key = keys
        async with AsyncExitStack() as cleanup:

            def track(provider: object) -> None:
                close = getattr(provider, "close", None)
                if close is not None:
                    cleanup.push_async_callback(close)

            recognizer = stt(stt_key, config.stt.model)
            track(recognizer)
            model = llm(llm_key, config.llm.model, config.instructions)
            track(model)
            synthesizer = tts(tts_key, config.tts.model)
            track(synthesizer)
            pipeline = build_voice_pipeline(
                recognizer,
                model,
                synthesizer,
                self._output,
                privacy_processor=self._privacy,
                tool_authorizer=control,
                tool_gateway=control,
            )
            agent = Agent(AgentConfig(agent_id, agent_id, config.instructions, tools))
            cleanup.pop_all()
            return agent, pipeline

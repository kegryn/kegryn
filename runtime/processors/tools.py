"""Fail-closed tool authorization and gateway execution stage."""

from __future__ import annotations

import asyncio
import hashlib
import json
from collections.abc import Mapping
from datetime import UTC, datetime
from time import monotonic
from typing import Protocol

from ..frames.base import Frame
from ..frames.tools import ToolCallFrame, ToolReadBatch, ToolResultFrame
from ..pipeline.context import PipelineContext
from ..pipeline.processor import Processor
from ..privacy.processor import PrivacyProcessor
from ..providers.contracts import ToolAuthorization


class ToolAuthorizer(Protocol):
    """Control-plane client contract used for per-invocation authorization."""

    async def authorize_tool(
        self,
        *,
        organization_id: str,
        call_id: str,
        agent_id: str,
        task_id: str,
        tool_name: str,
        operation: str,
        session_id: str,
        session_generation: int,
        arguments: Mapping[str, object],
    ) -> ToolAuthorization:
        """Request a short-lived authorization for one operation."""


class ToolGateway(Protocol):
    """Remote execution boundary that validates and consumes the token."""

    async def execute(
        self,
        *,
        authorization: ToolAuthorization,
        session_id: str,
        call_id: str,
        agent_id: str,
        task_id: str,
        tool_name: str,
        operation: str,
        arguments: Mapping[str, object],
    ) -> Mapping[str, object]:
        """Execute one operation after validating its single-use token."""


class KnowledgeSearcher(Protocol):
    async def search_knowledge(
        self, *, session_id: str, generation: int, query: str
    ) -> Mapping[str, object]: ...


MAX_PARALLEL_READS = 4
MAX_SESSION_KEYS = 4096
AUTHORIZATION_SECONDS = 2.0
EXECUTION_SECONDS = 5.0


class InterruptedTool(asyncio.CancelledError):
    """A dispatched operation settled while its response was cancelled."""

    def __init__(self, result: ToolResultFrame) -> None:
        super().__init__()
        self.result = result


class ToolInvocationProcessor(Processor):
    """Authorize each invocation through clients owned by the worker."""

    def __init__(
        self,
        authorizer: ToolAuthorizer,
        gateway: ToolGateway,
        *,
        privacy: PrivacyProcessor | None = None,
        knowledge_searcher: KnowledgeSearcher | None = None,
    ) -> None:
        self._authorizer = authorizer
        self._gateway = gateway
        self._privacy = privacy
        self._knowledge_searcher = knowledge_searcher

    async def process(self, frame: Frame, context: PipelineContext) -> tuple[Frame, ...]:
        if isinstance(frame, ToolReadBatch):
            if not 1 <= len(frame.calls) <= MAX_PARALLEL_READS or any(
                call.operation != "read"
                or call.session_id != context.session_id
                or call.sequence != frame.sequence
                for call in frame.calls
            ):
                raise ValueError("invalid parallel tool batch")
            async with asyncio.TaskGroup() as group:
                tasks = [group.create_task(self._invoke(call, context)) for call in frame.calls]
            return tuple(task.result() for task in tasks)
        if isinstance(frame, ToolCallFrame):
            return (await self._invoke(frame, context),)
        return (frame,)

    async def _invoke(self, frame: ToolCallFrame, context: PipelineContext) -> ToolResultFrame:
        # Reserve before yielding. Never evict an earlier execution to admit a replay.
        keys = {("task", frame.task_id)}
        effect = None
        if frame.operation != "read":
            payload = json.dumps(
                [frame.tool_name, frame.operation, dict(frame.arguments)],
                sort_keys=True,
                allow_nan=False,
            )
            digest = hashlib.sha256(payload.encode()).hexdigest()
            effect = ("effect", digest)
            keys.add((f"turn:{frame.sequence}", digest))
            if frame.provider_call_id:
                keys.add(("write", frame.provider_call_id))
        if keys & context.tool_keys or (effect is not None and effect in context.tool_keys):
            raise RuntimeError("duplicate tool execution")
        if len(context.tool_keys) + len(keys) + 1 > MAX_SESSION_KEYS:
            raise RuntimeError("session tool limit exceeded")
        context.tool_keys.update(keys)

        if frame.tool_name == "search_knowledge" and frame.operation == "read":
            return await self._search_knowledge(frame, context)

        started_at = monotonic()
        try:
            async with asyncio.timeout(AUTHORIZATION_SECONDS):
                authorization = await self._authorizer.authorize_tool(
                    organization_id=str(context.metadata.get("organization_id", "")),
                    session_id=context.session_id,
                    session_generation=int(str(context.metadata.get("session_generation", 0))),
                    arguments=frame.arguments,
                    call_id=str(context.metadata.get("call_id", context.session_id)),
                    agent_id=context.agent_id,
                    task_id=frame.task_id,
                    tool_name=frame.tool_name,
                    operation=frame.operation,
                )
        finally:
            if context.metrics is not None:
                context.metrics.histogram("runtime_tool_authorization_seconds").observe(
                    monotonic() - started_at
                )
        now = datetime.now(UTC)
        if not authorization.token or authorization.expires_at <= now:
            raise RuntimeError("control plane returned an invalid or expired authorization")

        task = asyncio.current_task()
        if task and task.cancelling():
            raise asyncio.CancelledError
        deadline = asyncio.get_running_loop().time() + min(
            EXECUTION_SECONDS, (authorization.expires_at - now).total_seconds()
        )
        if effect is None:
            return await self._execute(frame, context, authorization, deadline)

        # After dispatch, cancellation cannot prove a remote write was undone.
        # Keep its fence on timeout or error, even if the model invents a new ID.
        context.tool_keys.add(effect)
        pending = asyncio.create_task(self._execute(frame, context, authorization, deadline))
        interrupted = False
        while not pending.done():
            try:
                await asyncio.wait((pending,))
            except asyncio.CancelledError:
                interrupted = True
        try:
            result = pending.result()
        except Exception:
            if interrupted:
                raise asyncio.CancelledError from None
            raise
        if interrupted:
            # The caller may repeat the same request before learning it succeeded.
            raise InterruptedTool(result)
        context.tool_keys.remove(effect)
        return result

    async def _search_knowledge(
        self, frame: ToolCallFrame, context: PipelineContext
    ) -> ToolResultFrame:
        result: Mapping[str, object] = {"status": "unavailable", "excerpts": []}
        if self._knowledge_searcher is not None and frame.session_id == context.session_id:
            query = frame.arguments.get("query")
            if isinstance(query, str) and 0 < len(query.strip()) <= 1000:
                result = await self._knowledge_searcher.search_knowledge(
                    session_id=context.session_id,
                    generation=int(str(context.metadata.get("session_generation", 0))),
                    query=query,
                )
                if self._privacy:
                    result = await self._privacy.payload(result)
        return ToolResultFrame(
            frame.session_id,
            frame.sequence,
            frame.task_id,
            frame.tool_name,
            result,
            frame.provider_call_id,
        )

    async def _execute(
        self,
        frame: ToolCallFrame,
        context: PipelineContext,
        authorization: ToolAuthorization,
        deadline: float,
    ) -> ToolResultFrame:
        started_at = monotonic()
        outcome = "success"
        try:
            if asyncio.get_running_loop().time() >= deadline:
                raise TimeoutError("tool execution deadline elapsed")
            async with asyncio.timeout_at(deadline):
                result = await self._gateway.execute(
                    authorization=authorization,
                    session_id=context.session_id,
                    call_id=str(context.metadata.get("call_id", context.session_id)),
                    agent_id=context.agent_id,
                    task_id=frame.task_id,
                    tool_name=frame.tool_name,
                    operation=frame.operation,
                    arguments=frame.arguments,
                )
                if self._privacy:
                    result = await self._privacy.payload(result)
        except TimeoutError:
            outcome = "timeout"
            raise
        except asyncio.CancelledError:
            outcome = "cancelled"
            raise
        except Exception:
            outcome = "error"
            raise
        finally:
            if context.metrics is not None:
                context.metrics.counter(
                    "runtime_tool_executions_total", {"outcome": outcome}
                ).increment()
                context.metrics.histogram("runtime_tool_execution_seconds").observe(
                    monotonic() - started_at
                )
        return ToolResultFrame(
            frame.session_id,
            frame.sequence,
            frame.task_id,
            frame.tool_name,
            result,
            frame.provider_call_id,
        )

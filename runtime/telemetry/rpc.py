"""W3C trace propagation for the private runtime control plane."""

import asyncio
from time import monotonic

import grpc
from opentelemetry import trace
from opentelemetry.trace.propagation.tracecontext import TraceContextTextMapPropagator

from .metrics import MetricRegistry
from .tracing import operation

propagator = TraceContextTextMapPropagator()


class RuntimeInterceptor(grpc.aio.ServerInterceptor):
    def __init__(self, metrics: MetricRegistry) -> None:
        self.metrics = metrics

    async def intercept_service(self, continuation, details):
        handler = await continuation(details)
        if (
            not handler
            or not handler.unary_unary
            or not details.method.startswith("/kegryn.runtime.")
        ):
            return handler
        method = details.method.lstrip("/")
        parent = propagator.extract(dict(details.invocation_metadata))

        async def invoke(request, context):
            started = monotonic()
            code = grpc.StatusCode.UNKNOWN
            with operation(method, kind=trace.SpanKind.SERVER, context=parent) as span:
                try:
                    response = await handler.unary_unary(request, context)
                    code = context.code() or grpc.StatusCode.OK
                    return response
                except asyncio.CancelledError:
                    code = grpc.StatusCode.CANCELLED
                    raise
                finally:
                    code = context.code() or code
                    span.set_attribute("rpc.grpc.status_code", code.value[0])
                    if code != grpc.StatusCode.OK:
                        span.set_status(trace.StatusCode.ERROR)
                    self.metrics.histogram(
                        "runtime_grpc_server_duration_seconds",
                        {"method": method, "code": code.name},
                    ).observe(monotonic() - started)

        return handler._replace(unary_unary=invoke)


async def control_call(method, call, request, deadline_seconds):
    with operation(f"kegryn.runtime.ControlPlaneService/{method}", kind=trace.SpanKind.CLIENT):
        headers: dict[str, str] = {}
        propagator.inject(headers)
        return await call(request, timeout=deadline_seconds, metadata=tuple(headers.items()))

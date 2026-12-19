"""Bearer authentication for the private, single-host gRPC bridge."""

import hmac
import re

import grpc


def bearer(token: str) -> str:
    if not re.fullmatch("[0-9a-f]{64}", token):
        raise ValueError("service token must contain 64 lowercase hex characters")
    return f"Bearer {token}"


class ServiceAuthentication(grpc.aio.ServerInterceptor):
    def __init__(self, token: str) -> None:
        self._expected = bearer(token)

    async def intercept_service(self, continuation, details):
        values = [value for key, value in details.invocation_metadata if key == "authorization"]
        if (
            len(values) == 1
            and values[0].isascii()
            and hmac.compare_digest(values[0], self._expected)
        ):
            return await continuation(details)

        async def reject(request, context):
            await context.abort(grpc.StatusCode.UNAUTHENTICATED, "invalid service credential")

        return grpc.unary_unary_rpc_method_handler(reject)


class ControlAuthentication(grpc.aio.UnaryUnaryClientInterceptor):
    def __init__(self, token: str) -> None:
        self._value = bearer(token)

    async def intercept_unary_unary(self, continuation, details, request):
        metadata = grpc.aio.Metadata(*(details.metadata or ()))
        metadata.set_all("authorization", [self._value])
        return await continuation(details._replace(metadata=metadata), request)

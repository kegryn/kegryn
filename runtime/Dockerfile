# syntax=docker/dockerfile:1

FROM python:3.12-slim AS builder

ENV PATH="/server/runtime/.venv/bin:$PATH" \
    UV_LINK_MODE=copy

WORKDIR /server

RUN python -m pip install --no-cache-dir --upgrade pip uv

COPY runtime/pyproject.toml runtime/uv.lock /server/runtime/
RUN uv sync --locked --project /server/runtime --no-dev \
    && uv pip install --python /server/runtime/.venv/bin/python "grpcio-tools>=1.76.0"

COPY proto /server/proto

RUN python -m grpc_tools.protoc \
    -I /server/proto \
    --python_out=/server \
    --grpc_python_out=/server \
    /server/proto/kegryn/runtime/runtime.proto

FROM python:3.12-slim AS runtime

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    PATH="/server/runtime/.venv/bin:$PATH"

WORKDIR /server

RUN groupadd --system --gid 10001 kegryn \
    && useradd --system --uid 10001 --gid kegryn --home-dir /server kegryn

COPY --from=builder /server/runtime/.venv /server/runtime/.venv
COPY --from=builder /server/kegryn /server/kegryn
COPY runtime /server/runtime

USER 10001:10001

EXPOSE 8090

STOPSIGNAL SIGTERM

CMD ["python", "-m", "runtime.service"]

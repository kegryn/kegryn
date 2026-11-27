# Contributing

Thanks for contributing to Kegryn.

## Repository conventions

- Keep changes scoped to the component you are working on.
- The Go server is a separate module in `server/`; run Go commands from that directory.
- The Python runtime is managed with uv from `runtime/`.
- The client applications share the Bun/Turborepo workspace in `clients/`.
- Do not commit credentials, local environment files, generated build output, or provider secrets.
- Preserve the repository's existing formatting and lint rules. Python and Go use a 100-character line length where configured; follow the client Biome configuration for TypeScript.

## Before opening a pull request

Run the checks relevant to your change:

```sh
make setup
make check
```

For deployment or Compose changes, also run:

```sh
cp .env.example .env
docker compose config
```

If a check cannot be run locally, explain why in the pull request. Describe behavioral changes, configuration changes, and any operational impact.

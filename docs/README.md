# Kegryn documentation

Mintlify documentation for Kegryn, maintained in the monorepo at `docs/`.

## Development

From the repository root:

```sh
cd docs
mint dev --port 3001
```

Run `mint validate` and `mint broken-links` before merging.

## Configuration

- `docs.json`: site identity, appearance and navigation.
- `logo/`: light and dark logo variants.
- `favicon.svg`: Passage symbol.
- `AGENTS.md`: documentation contribution guidance.

The intended production domain is https://docs.kegryn.com. Configure the Mintlify GitHub integration to use the `main` branch and `/docs` subdirectory before deployment.

See the [Mintlify documentation](https://mintlify.com/docs) for platform configuration.

## API Reference

Maintain the developer-facing OpenAPI specification directly in `docs/openapi.json`. Review operation schemas and navigation when changing the public API contract.

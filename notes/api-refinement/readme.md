# API refinement

Working design notes for simplifying Kegryn's public API. These notes describe proposed contracts, not implemented behavior.

## Principles

- Minimal required inputs and predictable defaults.
- Separate customer configuration, platform-managed state and internal implementation details.
- Use dedicated endpoints for sensitive operations.
- Keep responses purposeful and consistent; never return credential secrets.
- Verify dependencies before removing fields or changing behavior.
- Align database, server, console and standalone OpenAPI in implementation PRs.

## Resources

- [Carriers, trunks and phone numbers](sip-trunks.md)
- [Storage](storage.md)

# Storage API refinement

## Status

Agreed creation payload. Provider compatibility and internal configuration remain open. Notes only.

## Create storage integration

`POST /v1/storage`

```json
{
  "name": "Production storage",
  "endpoint_url": "https://s3.example.com",
  "bucket": "recordings",
  "access_key_id": "YOUR_ACCESS_KEY",
  "secret_access_key": "YOUR_SECRET_KEY"
}
```

Exactly five accepted properties, all required.

| Field | Purpose |
| --- | --- |
| name | Integration identity |
| endpoint_url | S3-compatible HTTPS endpoint |
| bucket | Customer-owned storage destination |
| access_key_id | Write-only access credential |
| secret_access_key | Write-only secret credential |

## Fields removed from public creation

| Field | Proposed handling |
| --- | --- |
| region | Platform-managed signing region; resolve provider compatibility. |
| object_prefix | Platform-managed object organization. |
| use_path_style | Platform-managed addressing strategy. |
| record_calls | Dedicated recording policy endpoint. |

Do not remove internal region or addressing configuration until compatible behavior is established. S3 signing regions and virtual-hosted versus path-style addressing cannot universally be inferred from an endpoint URL. Audit AWS S3 and other supported S3-compatible providers. Define safe object key organization and preserve access to existing recordings.

## Dedicated operations

Retain the existing resource routes for listing, retrieval, credential rotation, recording policy and connectivity testing, subject to further refinement.

### Rotate credentials

`PUT /v1/storage/{storage_integration_id}/credentials`

```json
{
  "access_key_id": "YOUR_NEW_ACCESS_KEY",
  "secret_access_key": "YOUR_NEW_SECRET_KEY"
}
```

Verify replacement credentials before activation. Preserve existing working credentials if verification fails.

### Recording policy

`PUT /v1/storage/{storage_integration_id}/recording`

```json
{
  "record_calls": true
}
```

Recording is disabled by default in the proposed creation contract. Enable recording only when the integration is eligible and verified.

### Test connectivity

`POST /v1/storage/{storage_integration_id}/test`

Preserve connectivity verification and safe cleanup of temporary test objects. Review whether a separate test operation is necessary if creation and rotation already verify connectivity.

## Response contract

Proposed non-secret response fields: id, name, endpoint_url, bucket, record_calls, created_at, updated_at. Review verification status and credential presence metadata separately. Never return access credentials or internal signing/addressing details.

## Implementation checklist

- [ ] Audit storage models, validation, persistence, runtime upload and playback, console and OpenAPI.
- [ ] Resolve signing region and addressing compatibility before removing public options.
- [ ] Define object key organization and preserve historical recording access.
- [ ] Require exactly the five agreed creation fields and reject unsupported properties.
- [ ] Separate recording policy from creation.
- [ ] Preserve encrypted credential storage and safe rotation.
- [ ] Preserve endpoint validation and network security controls.
- [ ] Align database, server, console, standalone OpenAPI and developer guides.
- [ ] Verify provider compatibility, credential rotation, recording, playback and migration regressions.

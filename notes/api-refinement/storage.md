# Storage API refinement

## Status

Agreed creation payload and complete removal of obsolete configuration fields. The five-field contract and removal of the obsolete settings are implemented in the predeployment schema. Endpoints must support virtual-hosted requests signed with the `us-east-1` region. Broader provider compatibility remains open.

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

## Fields removed completely

Remove region, object_prefix and use_path_style as configurable fields across the public API, console, server models and database persistence. Do not retain hidden per-integration configuration for these fields.

| Field | Decision |
| --- | --- |
| region | Remove persisted configuration; resolve signing region through provider-compatible runtime behavior. |
| object_prefix | Remove persisted configuration; use a consistent platform-defined object key layout. |
| use_path_style | Remove persisted configuration; resolve addressing through provider-compatible runtime behavior. |

Remove record_calls from the creation contract only; retain the dedicated recording policy operation.

Protocol-level signing region and addressing behavior are still necessary for S3 compatibility. Kegryn is predeployment. Edit the original storage migration directly and use the platform object keys for new recordings.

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
- [ ] Resolve signing region and addressing compatibility before removing configuration fields across all layers.
- [ ] Use the platform object key layout.
- [ ] Remove region, object_prefix and use_path_style from persisted configuration, server models, console and public contracts.
- [ ] Require exactly the five agreed creation fields and reject unsupported properties.
- [ ] Separate recording policy from creation.
- [ ] Preserve encrypted credential storage and safe rotation.
- [ ] Preserve endpoint validation and network security controls.
- [ ] Align database, server, console, standalone OpenAPI and developer guides.
- [ ] Verify provider compatibility, credential rotation, recording, playback and fresh schema creation.

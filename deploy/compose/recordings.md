# Recording storage

[Back to setup](README.md)

Create a private S3-compatible bucket for each organization that records calls.
The API and worker need a reachable HTTPS endpoint with a valid certificate.
Grant put, get and delete access under
`[object_prefix/]organizations/{organization_id}/recordings/`.

Use the paths below under `/v1` for Go or `/api/v1` for the Console BFF.
Browser requests need `X-Organization-ID`. Writes require an admin, an owner
or an organization token with `storage:write`.

| Task | Request |
| --- | --- |
| Register and verify a destination | `POST /storage` |
| List destinations | `GET /storage` |
| Inspect a destination | `GET /storage/{id}` |
| Recheck saved credentials | `POST /storage/{id}/test` |
| Rotate both keys | `PUT /storage/{id}/credentials` |

Supply `name`, `endpoint_url`, `bucket`, `access_key_id` and `secret_access_key`
when registering. The signing region defaults to `us-east-1`. Set `region`,
`use_path_style` and `object_prefix` as needed.

A verified replacement retires the previous destination. Keep the old bucket
available for playback, deletion and retries. Rotate both keys using the
original destination ID, even after retirement. Create a new destination
to change the endpoint, bucket or prefix. The bucket owner manages versioning
and retention.

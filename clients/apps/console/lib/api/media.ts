import type { components, operations } from "@kegryn/api";
import { z } from "zod";
import { keys } from "@/lib/query/keys";
import {
  baseUrl,
  contract,
  pagination,
  queries,
  scopedQuery,
  stream,
  success,
} from "./client";
import { ApiError } from "./error";

type Schema = components["schemas"];
const uuid = z.uuid();
const timestamp = z.iso.datetime({ offset: true });
const generation = z.int().positive();
const ice = z.strictObject({
  ice_servers: z
    .array(
      z.strictObject({
        urls: z.array(z.string()).min(1),
        username: z.string(),
        credential: z.string(),
      }),
    )
    .min(1),
  expires_at: timestamp,
}) satisfies z.ZodType<Schema["ICECredentials"]>;

function scope(org: string) {
  const header = { "X-Organization-ID": uuid.parse(org) };
  const common = {
    organization_id: z.literal(org),
    call_id: uuid,
    created_at: timestamp,
    updated_at: timestamp,
  };
  const recording = z.strictObject({
    ...common,
    id: uuid,
    status: z.string(),
    file_size_bytes: z.int().optional(),
    format: z.string().optional(),
    duration_seconds: z.int().optional(),
    started_at: timestamp.optional(),
    completed_at: timestamp.optional(),
  }) satisfies z.ZodType<Schema["RecordingResponse"]>;
  const session = (id: string) =>
    success(
      z.strictObject({
        ...common,
        id: z.literal(id),
        agent_id: uuid,
        runtime_instance_id: uuid.nullable(),
        state: z.string(),
        generation,
        started_at: timestamp.nullable(),
        ended_at: timestamp.nullable(),
      }) satisfies z.ZodType<Schema["RuntimeSession"]>,
    );
  return {
    header,
    recording,
    session,
    params: (id: string) => ({ header, path: { id: uuid.parse(id) } }),
  };
}

export function mediaQueries(sessionId: string, org: string) {
  const prefix = keys.media(sessionId, org);
  const base = baseUrl();
  const { header, params, session, recording } = scope(org);
  return {
    getRuntimeSession: (id: string) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/sessions/{id}", {
          baseUrl: base,
          params: params(id),
        }),
        session(id),
      ),
    listRecordings: (
      query?: operations["listRecordings"]["parameters"]["query"],
    ) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/recordings", {
          baseUrl: base,
          params: { header, query },
        }),
        success(z.array(recording)).extend({ pagination }),
      ),
    getRecording: (id: string) =>
      scopedQuery(
        prefix,
        queries.queryOptions("get", "/v1/recordings/{id}", {
          baseUrl: base,
          params: params(id),
        }),
        success(recording.extend({ id: z.literal(id) })),
      ),
  };
}

export function mediaActions(org: string, refresh: () => Promise<void>) {
  const { header, params, session } = scope(org);
  return {
    async stopRuntimeSession(id: string, body: Schema["StopRuntimeSession"]) {
      const target = params(id);
      const version = generation.parse(body.generation);
      try {
        const result = await contract(
          session(id),
          (api, o) =>
            api.POST("/v1/sessions/{id}/stop", {
              ...o,
              params: target,
              body: { generation: version },
            }),
          undefined,
          200,
        );
        await refresh();
        return result;
      } catch (error) {
        if (error instanceof ApiError && error.status === 409) await refresh();
        throw error;
      }
    },
    async deleteRecording(id: string) {
      const target = params(id);
      const result = await contract(
        success(z.object({ message: z.string() })),
        (api, o) => api.DELETE("/v1/recordings/{id}", { ...o, params: target }),
        undefined,
        200,
      );
      await refresh();
      return result;
    },
    issueICECredentials: (signal?: AbortSignal) =>
      contract(
        success(ice),
        (api, o) =>
          api.POST("/v1/webrtc/ice-credentials", { ...o, params: { header } }),
        signal,
        200,
      ),
    getPlayback: (id: string, signal?: AbortSignal) =>
      contract(
        success(
          z.object({ url: z.literal(`/v1/recordings/${id}/playback/content`) }),
        ),
        (api, o) =>
          api.GET("/v1/recordings/{id}/playback", { ...o, params: params(id) }),
        signal,
        200,
      ),
    streamRecording: (id: string, signal?: AbortSignal) =>
      stream(
        (api, o) =>
          api.GET("/v1/recordings/{id}/playback/content", {
            ...o,
            headers: { Accept: "audio/*, application/octet-stream" },
            params: params(id),
          }),
        signal,
      ),
  };
}

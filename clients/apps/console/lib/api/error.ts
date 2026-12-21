import { z } from "zod";

const failure = z.object({
  error: z.union([
    z.string(),
    z.object({ code: z.string(), message: z.string() }),
  ]),
  flow: z.unknown().optional(),
});

const messages: Record<number, string> = {
  400: "Check your request and try again.",
  401: "Authentication failed.",
  403: "You don't have permission to do that.",
  404: "This resource is unavailable.",
  409: "This information has changed. Refresh and try again.",
  410: "This request has expired.",
  422: "Check the information you entered.",
  429: "Too many requests. Please wait and try again.",
  503: "The service is temporarily unavailable.",
};

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly requestId?: string,
    readonly retryAfterMs?: number,
    readonly flow?: unknown,
  ) {
    super(message);
    this.name = "ApiError";
  }

  readonly receivedAt = Date.now();

  get cooldownMs() {
    return Math.max(0, this.receivedAt + (this.retryAfterMs ?? 0) - Date.now());
  }

  static from(response: Response, body: unknown) {
    const { headers, status } = response;
    const data = failure.safeParse(body).data;
    const error = data?.error;
    const code = typeof error === "string" ? error : error?.code;
    const retry = headers.get("Retry-After");
    const delay =
      retry &&
      (/^\d+$/.test(retry)
        ? Number(retry) * 1000
        : Date.parse(retry) - Date.now());
    const message =
      typeof error === "object" && status < 500
        ? error.message
        : messages[status];
    return new ApiError(
      status,
      code ?? "HTTP_ERROR",
      code === "delivery_failed"
        ? "Email delivery failed. Please try again."
        : (message ?? "The request could not be completed."),
      headers.get("X-Request-ID") ?? undefined,
      typeof delay === "number" && Number.isFinite(delay)
        ? Math.max(0, delay)
        : undefined,
      data?.flow,
    );
  }
}

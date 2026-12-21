export type Query = Record<string, string | number | boolean | undefined>;

export interface RequestOptions {
  signal?: AbortSignal;
  query?: Query;
  organizationId?: string;
  idempotencyKey?: string;
}

export interface PageOptions extends Query {
  limit?: number;
  offset?: number;
  sort?: string;
  order?: "asc" | "desc";
  from?: string;
  to?: string;
}

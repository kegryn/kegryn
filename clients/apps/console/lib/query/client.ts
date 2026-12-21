import { MutationCache, QueryCache, QueryClient } from "@tanstack/react-query";
import { ApiError } from "@/lib/api/error";
import { keys } from "./keys";

export function createQueryClient() {
  function revalidate(error: Error) {
    if (error instanceof ApiError && error.status === 401) {
      void client.invalidateQueries({ queryKey: keys.session });
    }
  }
  const client = new QueryClient({
    queryCache: new QueryCache({ onError: revalidate }),
    mutationCache: new MutationCache({ onError: revalidate }),
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        gcTime: 300_000,
        retry: (count, error) =>
          count === 0 &&
          error instanceof ApiError &&
          !error.retryAfterMs &&
          (error.status === 0 || error.status >= 500),
      },
      mutations: { retry: false },
    },
  });
  return client;
}

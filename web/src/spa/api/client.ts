import createClient from "openapi-fetch";
import { csrfFetch } from "./csrf";
import type { paths } from "./schema";

export const apiClient = createClient<paths>({
  baseUrl: "",
  fetch: csrfFetch as unknown as typeof fetch,
});

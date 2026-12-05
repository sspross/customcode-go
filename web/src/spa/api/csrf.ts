export const CSRF_COOKIE_NAME = "csrftoken";
export const CSRF_HEADER_NAME = "X-CSRFToken";
export const CSRF_FORM_FIELD_NAME = "csrfmiddlewaretoken";

const CSRF_COOKIE_PATTERN = new RegExp(`(?:^|;\\s*)${CSRF_COOKIE_NAME}=([^;]*)`);
const UNSAFE_METHODS = new Set(["POST", "PUT", "PATCH", "DELETE"]);

export function readCsrfCookie(cookieJar: string = document.cookie): string | null {
  const match = cookieJar.match(CSRF_COOKIE_PATTERN);
  return match ? decodeURIComponent(match[1]) : null;
}

class CsrfCookieMissingError extends Error {
  constructor() {
    super(
      `CSRF cookie '${CSRF_COOKIE_NAME}' is missing. The server sets it beside the session; ` +
        "a missing cookie usually means the user is no longer logged in.",
    );
    this.name = "CsrfCookieMissingError";
  }
}

export interface CsrfFetchOptions extends RequestInit {
  cookieJar?: string;
}

function methodOf(input: RequestInfo | URL, init: CsrfFetchOptions): string {
  if (init.method) return init.method.toUpperCase();
  if (typeof Request !== "undefined" && input instanceof Request) {
    return input.method.toUpperCase();
  }
  return "GET";
}

export async function csrfFetch(
  input: RequestInfo | URL,
  init: CsrfFetchOptions = {},
): Promise<Response> {
  const method = methodOf(input, init);
  const { cookieJar, ...rest } = init;

  if (!UNSAFE_METHODS.has(method)) {
    return fetch(input, { ...rest, credentials: "same-origin" });
  }

  const token = readCsrfCookie(cookieJar);
  if (!token) {
    throw new CsrfCookieMissingError();
  }

  if (typeof Request !== "undefined" && input instanceof Request) {
    const headers = new Headers(input.headers);
    headers.set(CSRF_HEADER_NAME, token);
    return fetch(
      new Request(input, {
        headers,
      }),
      { credentials: "same-origin" },
    );
  }

  const headers = new Headers(init.headers);
  headers.set(CSRF_HEADER_NAME, token);
  return fetch(input, {
    ...rest,
    method,
    headers,
    credentials: "same-origin",
  });
}

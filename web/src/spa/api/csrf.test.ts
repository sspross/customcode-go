import { afterEach, describe, expect, it, vi } from "vitest";
import {
  CSRF_COOKIE_NAME,
  CSRF_FORM_FIELD_NAME,
  CSRF_HEADER_NAME,
  csrfFetch,
} from "@/api/csrf";
import serverCsrf from "../../../../internal/account/csrf.go?raw";

function stubFetch() {
  const fetchSpy = vi.fn<typeof fetch>(async () => new Response(null));
  vi.stubGlobal("fetch", fetchSpy);
  return fetchSpy;
}

afterEach(() => vi.unstubAllGlobals());

describe("csrfFetch called the way openapi-fetch calls it: a Request and no init", () => {
  it("reads the method off the Request, so an unsafe one still gets the token", async () => {
    const fetchSpy = stubFetch();

    await csrfFetch(new Request("http://customcode.test/api/x", { method: "DELETE" }), {
      cookieJar: "csrftoken=abc",
    });

    const sent = fetchSpy.mock.calls[0][0] as Request;
    expect(sent.method).toBe("DELETE");
    expect(sent.headers.get("X-CSRFToken")).toBe("abc");
  });

  it("adds the token on a new Request that keeps the caller's own headers", async () => {
    const fetchSpy = stubFetch();
    const original = new Request("http://customcode.test/api/x", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: "{}",
    });

    await csrfFetch(original, { cookieJar: "csrftoken=abc" });

    const sent = fetchSpy.mock.calls[0][0] as Request;
    expect(sent).toBeInstanceOf(Request);
    expect(sent).not.toBe(original);
    expect(sent.headers.get("X-CSRFToken")).toBe("abc");
    expect(sent.headers.get("Content-Type")).toBe("application/json");
    expect(original.headers.get("X-CSRFToken")).toBeNull();
  });

  it("sends a safe Request without asking for the cookie", async () => {
    const fetchSpy = stubFetch();
    const original = new Request("http://customcode.test/api/x");

    await csrfFetch(original, { cookieJar: "" });

    expect(fetchSpy.mock.calls[0][0]).toBe(original);
  });
});

describe("the CSRF contract the SPA shares with the server", () => {
  it.each([
    ["CSRFCookieName", CSRF_COOKIE_NAME],
    ["CSRFHeaderName", CSRF_HEADER_NAME],
    ["CSRFFormFieldName", CSRF_FORM_FIELD_NAME],
  ])("names %s as internal/account/csrf.go does", (goName, spaValue) => {
    const declared = new RegExp(`^\\s*${goName}\\s*=\\s*"([^"]*)"$`, "m").exec(
      serverCsrf,
    );
    expect(declared?.[1]).toBe(spaValue);
  });
});

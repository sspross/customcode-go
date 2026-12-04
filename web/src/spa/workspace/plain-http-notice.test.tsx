// @vitest-environment jsdom
import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { PlainHttpNotice } from "@/workspace/plain-http-notice";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function renderWhereTheBrowserReports(isSecureContext: boolean | undefined) {
  vi.stubGlobal("isSecureContext", isSecureContext);
  render(<PlainHttpNotice />);
}

it("says that copy is unavailable and why on a page that is not a secure context", () => {
  renderWhereTheBrowserReports(false);

  expect(screen.getByTestId("plain-http-notice").textContent).toBe(
    "Copy is unavailable: this page is served over plain http, and browsers allow clipboard access only over https or on localhost.",
  );
});

it("shows nothing on a secure context, which https and http://localhost both are", () => {
  renderWhereTheBrowserReports(true);

  expect(screen.queryByTestId("plain-http-notice")).toBeNull();
});

it("shows nothing where the browser does not report the context", () => {
  renderWhereTheBrowserReports(undefined);

  expect(screen.queryByTestId("plain-http-notice")).toBeNull();
});

it("offers no control that could dismiss it", () => {
  renderWhereTheBrowserReports(false);

  const notice = within(screen.getByTestId("plain-http-notice"));
  expect(notice.queryAllByRole("button")).toEqual([]);
  expect(notice.queryAllByRole("link")).toEqual([]);
});

it("names no network product", () => {
  renderWhereTheBrowserReports(false);

  expect(screen.getByTestId("plain-http-notice").textContent).not.toMatch(
    /tailscale|tailnet|wireguard|netbird|zerotier|headscale/i,
  );
});

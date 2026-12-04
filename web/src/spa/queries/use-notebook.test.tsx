// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { installWebSocket } from "@/hooks/web-socket-fixture";
import {
  type NotebookScope,
  notebookKey,
  useNotebookLivePush,
} from "@/queries/use-notebook";

function mountLivePush() {
  const queryClient = new QueryClient();
  queryClient.setQueryData(notebookKey("global"), []);
  queryClient.setQueryData(notebookKey(7), []);
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  renderHook(() => useNotebookLivePush(), { wrapper });
  return (scope: NotebookScope) =>
    queryClient.getQueryState(notebookKey(scope))?.isInvalidated;
}

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

it("listens on the notebook socket of the page's own host", () => {
  const web = installWebSocket();

  mountLivePush();

  expect(web.sockets.map((socket) => socket.url)).toEqual([
    `ws://${window.location.host}/ws/notebook/`,
  ]);
});

it("marks only the pushed Project's notebook stale", () => {
  const web = installWebSocket();
  const isStale = mountLivePush();

  web.latest().serverSendsText(JSON.stringify({ project_id: 7 }));

  expect(isStale(7)).toBe(true);
  expect(isStale("global")).toBe(false);
});

it("marks the global notebook stale on a push that names no Project", () => {
  const web = installWebSocket();
  const isStale = mountLivePush();

  web.latest().serverSendsText(JSON.stringify({ project_id: null }));

  expect(isStale("global")).toBe(true);
  expect(isStale(7)).toBe(false);
});

it("ignores a push that is not JSON", () => {
  const web = installWebSocket();
  const isStale = mountLivePush();

  web.latest().serverSendsText("not json");

  expect(isStale("global")).toBe(false);
  expect(isStale(7)).toBe(false);
});

it("keeps receiving pushes after the socket dropped and came back", () => {
  const web = installWebSocket();
  const isStale = mountLivePush();

  web.latest().serverDrops();
  vi.advanceTimersByTime(1500);
  web.latest().serverSendsText(JSON.stringify({ project_id: 7 }));

  expect(web.sockets).toHaveLength(2);
  expect(isStale(7)).toBe(true);
});

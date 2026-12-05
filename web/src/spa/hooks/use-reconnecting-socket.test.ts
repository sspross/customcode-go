// @vitest-environment jsdom
import { cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useReconnectingSocket } from "@/hooks/use-reconnecting-socket";
import { installWebSocket } from "@/hooks/web-socket-fixture";

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

it("opens one socket to the url and hands each message's data to the caller", () => {
  const web = installWebSocket();
  const onMessage = vi.fn();

  renderHook(() => useReconnectingSocket("ws://host/ws/feed/", onMessage, 1500));
  web.latest().serverSendsText("hello");

  expect(web.sockets.map((socket) => socket.url)).toEqual(["ws://host/ws/feed/"]);
  expect(onMessage).toHaveBeenCalledExactlyOnceWith("hello");
});

it("calls the handler of the latest render without reopening the socket", () => {
  const web = installWebSocket();
  const first = vi.fn();
  const second = vi.fn();
  const { rerender } = renderHook(
    ({ onMessage }) => useReconnectingSocket("ws://host/ws/feed/", onMessage, 1500),
    { initialProps: { onMessage: first } },
  );

  rerender({ onMessage: second });
  web.latest().serverSendsText("hello");

  expect(web.sockets).toHaveLength(1);
  expect(first).not.toHaveBeenCalled();
  expect(second).toHaveBeenCalledExactlyOnceWith("hello");
});

it("opens a new socket once the delay has passed after the server closed one", () => {
  const web = installWebSocket();
  const onMessage = vi.fn();
  renderHook(() => useReconnectingSocket("ws://host/ws/feed/", onMessage, 1500));

  web.latest().serverDrops();
  vi.advanceTimersByTime(1499);
  expect(web.sockets).toHaveLength(1);
  vi.advanceTimersByTime(1);

  expect(web.sockets).toHaveLength(2);
  web.latest().serverSendsText("again");
  expect(onMessage).toHaveBeenCalledExactlyOnceWith("again");
});

it("closes the socket on unmount and never reconnects", () => {
  const web = installWebSocket();
  const onMessage = vi.fn();
  const { unmount } = renderHook(() =>
    useReconnectingSocket("ws://host/ws/feed/", onMessage, 1500),
  );
  const socket = web.latest();

  unmount();
  socket.serverDrops();
  socket.serverSendsText("late");
  vi.advanceTimersByTime(5000);

  expect(socket.closeCalls).toBe(1);
  expect(web.sockets).toHaveLength(1);
  expect(onMessage).not.toHaveBeenCalled();
});

it("drops a pending reconnect when unmounted during the delay", () => {
  const web = installWebSocket();
  const { unmount } = renderHook(() =>
    useReconnectingSocket("ws://host/ws/feed/", vi.fn(), 1500),
  );

  web.latest().serverDrops();
  unmount();
  vi.advanceTimersByTime(5000);

  expect(web.sockets).toHaveLength(1);
});

// @vitest-environment jsdom
import { cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useKeyedTimeouts } from "@/hooks/use-keyed-timeouts";

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

it("runs a scheduled action once its delay has passed", () => {
  const run = vi.fn();
  const { result } = renderHook(() => useKeyedTimeouts<number>());

  result.current.schedule(7, run, 400);
  vi.advanceTimersByTime(399);
  expect(run).not.toHaveBeenCalled();
  vi.advanceTimersByTime(1);

  expect(run).toHaveBeenCalledOnce();
});

it("replaces the pending action of the same key", () => {
  const first = vi.fn();
  const second = vi.fn();
  const { result } = renderHook(() => useKeyedTimeouts<number>());

  result.current.schedule(7, first, 400);
  result.current.schedule(7, second, 400);
  vi.advanceTimersByTime(400);

  expect(first).not.toHaveBeenCalled();
  expect(second).toHaveBeenCalledOnce();
});

it("cancels one key and leaves the others pending", () => {
  const cancelled = vi.fn();
  const kept = vi.fn();
  const { result } = renderHook(() => useKeyedTimeouts<number>());

  result.current.schedule(7, cancelled, 400);
  result.current.schedule(8, kept, 400);
  result.current.cancel(7);
  vi.advanceTimersByTime(400);

  expect(cancelled).not.toHaveBeenCalled();
  expect(kept).toHaveBeenCalledOnce();
});

it("cancels every pending action at once", () => {
  const run = vi.fn();
  const { result } = renderHook(() => useKeyedTimeouts<number>());

  result.current.schedule(7, run, 400);
  result.current.schedule(8, run, 400);
  result.current.cancelAll();
  vi.advanceTimersByTime(400);

  expect(run).not.toHaveBeenCalled();
});

it("drops every pending action when unmounted", () => {
  const run = vi.fn();
  const { result, unmount } = renderHook(() => useKeyedTimeouts<number>());

  result.current.schedule(7, run, 400);
  unmount();
  vi.advanceTimersByTime(400);

  expect(run).not.toHaveBeenCalled();
});

it("can schedule a key again after its action ran", () => {
  const run = vi.fn();
  const { result } = renderHook(() => useKeyedTimeouts<number>());

  result.current.schedule(7, run, 400);
  vi.advanceTimersByTime(400);
  result.current.schedule(7, run, 400);
  vi.advanceTimersByTime(400);

  expect(run).toHaveBeenCalledTimes(2);
});

it("keeps one identity across renders", () => {
  const { result, rerender } = renderHook(() => useKeyedTimeouts<number>());
  const first = result.current;

  rerender();

  expect(result.current).toBe(first);
});

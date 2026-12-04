// @vitest-environment jsdom
import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useIntervalCount } from "@/hooks/use-interval-count";

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

it("starts at zero and counts one up per interval", () => {
  const { result } = renderHook(() => useIntervalCount(200));
  expect(result.current).toBe(0);

  act(() => vi.advanceTimersByTime(199));
  expect(result.current).toBe(0);

  act(() => vi.advanceTimersByTime(1));
  expect(result.current).toBe(1);

  act(() => vi.advanceTimersByTime(600));
  expect(result.current).toBe(4);
});

it("leaves no timer behind once unmounted", () => {
  const { unmount } = renderHook(() => useIntervalCount(200));

  unmount();

  expect(vi.getTimerCount()).toBe(0);
});

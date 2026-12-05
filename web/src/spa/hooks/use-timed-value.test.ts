// @vitest-environment jsdom
import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useTimedValue } from "@/hooks/use-timed-value";

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

it("holds no value until one is shown", () => {
  const { result } = renderHook(() => useTimedValue<string>(1000));

  expect(result.current[0]).toBeNull();
});

it("holds a shown value for the duration, then drops it", () => {
  const { result } = renderHook(() => useTimedValue<string>(1000));

  act(() => result.current[1]("saved"));
  expect(result.current[0]).toBe("saved");

  act(() => vi.advanceTimersByTime(999));
  expect(result.current[0]).toBe("saved");

  act(() => vi.advanceTimersByTime(1));
  expect(result.current[0]).toBeNull();
});

it("gives a second value the full duration", () => {
  const { result } = renderHook(() => useTimedValue<string>(1000));
  act(() => result.current[1]("first"));
  act(() => vi.advanceTimersByTime(600));

  act(() => result.current[1]("second"));
  act(() => vi.advanceTimersByTime(600));
  expect(result.current[0]).toBe("second");

  act(() => vi.advanceTimersByTime(400));
  expect(result.current[0]).toBeNull();
});

it("keeps the same show function across renders", () => {
  const { result, rerender } = renderHook(() => useTimedValue<string>(1000));
  const show = result.current[1];

  rerender();

  expect(result.current[1]).toBe(show);
});

it("leaves no timer behind once unmounted", () => {
  const { result, unmount } = renderHook(() => useTimedValue<string>(1000));
  act(() => result.current[1]("saved"));

  unmount();

  expect(vi.getTimerCount()).toBe(0);
});

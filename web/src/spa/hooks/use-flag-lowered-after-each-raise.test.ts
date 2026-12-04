// @vitest-environment jsdom
import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useFlagLoweredAfterEachRaise } from "@/hooks/use-flag-lowered-after-each-raise";

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

it("is down until raised, up for the duration, then down again", () => {
  const { result } = renderHook(() => useFlagLoweredAfterEachRaise(1500));
  expect(result.current[0]).toBe(false);

  act(() => result.current[1]());
  expect(result.current[0]).toBe(true);

  act(() => vi.advanceTimersByTime(1499));
  expect(result.current[0]).toBe(true);

  act(() => vi.advanceTimersByTime(1));
  expect(result.current[0]).toBe(false);
});

it("lowers one duration after the first raise, not after a later one", () => {
  const { result } = renderHook(() => useFlagLoweredAfterEachRaise(1500));

  act(() => result.current[1]());
  act(() => vi.advanceTimersByTime(1000));
  act(() => result.current[1]());

  act(() => vi.advanceTimersByTime(499));
  expect(result.current[0]).toBe(true);

  act(() => vi.advanceTimersByTime(1));
  expect(result.current[0]).toBe(false);
});

it("lowers again one duration after every raise", () => {
  const { result } = renderHook(() => useFlagLoweredAfterEachRaise(1500));
  act(() => result.current[1]());
  act(() => vi.advanceTimersByTime(1000));
  act(() => result.current[1]());
  act(() => vi.advanceTimersByTime(1000));
  expect(result.current[0]).toBe(false);

  act(() => result.current[1]());
  expect(result.current[0]).toBe(true);

  act(() => vi.advanceTimersByTime(499));
  expect(result.current[0]).toBe(true);

  act(() => vi.advanceTimersByTime(1));
  expect(result.current[0]).toBe(false);
});

it("leaves no timer behind once unmounted", () => {
  const { result, unmount } = renderHook(() => useFlagLoweredAfterEachRaise(1500));
  act(() => result.current[1]());
  act(() => result.current[1]());

  unmount();

  expect(vi.getTimerCount()).toBe(0);
});

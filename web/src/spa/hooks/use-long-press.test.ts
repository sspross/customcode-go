// @vitest-environment jsdom
import { cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useLongPress } from "@/hooks/use-long-press";

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

it("reads a release before the delay as a press and never fires the long press", () => {
  const onLongPress = vi.fn();
  const { result } = renderHook(() => useLongPress(500, onLongPress));

  result.current.begin();
  vi.advanceTimersByTime(499);
  expect(result.current.release()).toBe("press");
  vi.advanceTimersByTime(1000);

  expect(onLongPress).not.toHaveBeenCalled();
});

it("fires the long press while held and reads the later release as a long press", () => {
  const onLongPress = vi.fn();
  const { result } = renderHook(() => useLongPress(500, onLongPress));

  result.current.begin();
  vi.advanceTimersByTime(500);

  expect(onLongPress).toHaveBeenCalledOnce();
  expect(result.current.release()).toBe("long-press");
});

it("reads a release after an abort as no press at all", () => {
  const onLongPress = vi.fn();
  const { result } = renderHook(() => useLongPress(500, onLongPress));

  result.current.begin();
  result.current.abort();
  vi.advanceTimersByTime(1000);

  expect(onLongPress).not.toHaveBeenCalled();
  expect(result.current.release()).toBe("none");
});

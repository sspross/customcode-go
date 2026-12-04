// @vitest-environment jsdom
import { cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useNextFrame } from "@/hooks/use-next-frame";

let frames: Map<number, FrameRequestCallback>;

function paintFrame(): void {
  const due = [...frames.values()];
  frames.clear();
  for (const callback of due) callback(0);
}

beforeEach(() => {
  frames = new Map();
  let nextHandle = 1;
  vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
    const handle = nextHandle++;
    frames.set(handle, callback);
    return handle;
  });
  vi.stubGlobal("cancelAnimationFrame", (handle: number) => {
    frames.delete(handle);
  });
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("runs the action on the next frame, not before", () => {
  const run = vi.fn();
  const { result } = renderHook(() => useNextFrame());

  result.current(run);
  expect(run).not.toHaveBeenCalled();
  paintFrame();

  expect(run).toHaveBeenCalledOnce();
});

it("runs each action handed over before the frame", () => {
  const first = vi.fn();
  const second = vi.fn();
  const { result } = renderHook(() => useNextFrame());

  result.current(first);
  result.current(second);
  paintFrame();

  expect(first).toHaveBeenCalledOnce();
  expect(second).toHaveBeenCalledOnce();
});

it("drops a pending action when unmounted", () => {
  const run = vi.fn();
  const { result, unmount } = renderHook(() => useNextFrame());

  result.current(run);
  unmount();
  paintFrame();

  expect(run).not.toHaveBeenCalled();
});

it("keeps one identity across renders", () => {
  const { result, rerender } = renderHook(() => useNextFrame());
  const first = result.current;

  rerender();

  expect(result.current).toBe(first);
});

// @vitest-environment jsdom
import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { useStoredChoice } from "@/hooks/use-stored-choice";

const KEY = "customcode.test-choice";

function parseCount(raw: string | null): number {
  const parsed = Number(raw);
  return Number.isInteger(parsed) ? parsed : 0;
}

afterEach(() => {
  cleanup();
  localStorage.clear();
  vi.restoreAllMocks();
});

it("parses what is stored under the key", () => {
  localStorage.setItem(KEY, "4");

  const { result } = renderHook(() => useStoredChoice(KEY, parseCount));

  expect(result.current[0]).toBe(4);
});

it("hands the parser null when nothing is stored", () => {
  const parse = vi.fn(parseCount);

  renderHook(() => useStoredChoice(KEY, parse));

  expect(parse).toHaveBeenCalledWith(null);
});

it("stores a set value and reads it back after a remount", () => {
  const first = renderHook(() => useStoredChoice(KEY, parseCount));

  act(() => first.result.current[1](7));

  expect(first.result.current[0]).toBe(7);
  expect(localStorage.getItem(KEY)).toBe("7");
  first.unmount();
  const second = renderHook(() => useStoredChoice(KEY, parseCount));
  expect(second.result.current[0]).toBe(7);
});

it("applies an updater to the current value", () => {
  localStorage.setItem(KEY, "2");
  const { result } = renderHook(() => useStoredChoice(KEY, parseCount));

  act(() => result.current[1]((count) => count + 1));
  act(() => result.current[1]((count) => count + 1));

  expect(result.current[0]).toBe(4);
  expect(localStorage.getItem(KEY)).toBe("4");
});

it("writes through the serializer", () => {
  const { result } = renderHook(() =>
    useStoredChoice(
      KEY,
      (raw) => raw === "1",
      (open) => (open ? "1" : "0"),
    ),
  );

  act(() => result.current[1](true));

  expect(localStorage.getItem(KEY)).toBe("1");
  expect(result.current[0]).toBe(true);
});

it("keeps the choice in memory when storage refuses it", () => {
  vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
    throw new Error("quota");
  });
  const { result } = renderHook(() => useStoredChoice(KEY, parseCount));

  act(() => result.current[1](3));

  expect(result.current[0]).toBe(3);
});

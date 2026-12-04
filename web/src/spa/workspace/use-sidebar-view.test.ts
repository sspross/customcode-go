// @vitest-environment jsdom
import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { SIDEBAR_VIEW_STORAGE_KEY } from "@/workspace/sidebar-view";
import { useSidebarView } from "@/workspace/use-sidebar-view";

afterEach(() => {
  cleanup();
  localStorage.clear();
});

it("starts in Split with nothing stored", () => {
  const { result } = renderHook(() => useSidebarView());

  expect(result.current.view).toBe("split");
});

it("falls back to Split for an unknown stored value", () => {
  localStorage.setItem(SIDEBAR_VIEW_STORAGE_KEY, "sideways");

  const { result } = renderHook(() => useSidebarView());

  expect(result.current.view).toBe("split");
});

it("stores a change and reads it back after a remount", () => {
  const first = renderHook(() => useSidebarView());

  act(() => first.result.current.setView("by-machine"));

  expect(first.result.current.view).toBe("by-machine");
  expect(localStorage.getItem(SIDEBAR_VIEW_STORAGE_KEY)).toBe("by-machine");
  first.unmount();

  const second = renderHook(() => useSidebarView());
  expect(second.result.current.view).toBe("by-machine");
});

it("starts in Split and still switches when storage throws", () => {
  const getItem = vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
    throw new Error("storage blocked");
  });
  const setItem = vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
    throw new Error("storage blocked");
  });
  try {
    const { result } = renderHook(() => useSidebarView());
    expect(result.current.view).toBe("split");

    act(() => result.current.setView("by-machine"));

    expect(result.current.view).toBe("by-machine");
  } finally {
    getItem.mockRestore();
    setItem.mockRestore();
  }
});

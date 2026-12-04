// @vitest-environment jsdom
import { cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { useWorkspaceShortcuts } from "@/workspace/use-workspace-shortcuts";

afterEach(cleanup);

function press(init: KeyboardEventInit): void {
  window.dispatchEvent(new KeyboardEvent("keydown", { cancelable: true, ...init }));
}

it("splits on cmd+D, in the other direction with shift", () => {
  const split = vi.fn();
  renderHook(() => useWorkspaceShortcuts({ split, openEditor: vi.fn() }));

  press({ metaKey: true, code: "KeyD" });
  press({ metaKey: true, shiftKey: true, code: "KeyD" });

  expect(split.mock.calls).toEqual([["vertical"], ["horizontal"]]);
});

it("opens the editor on cmd+O", () => {
  const openEditor = vi.fn();
  renderHook(() => useWorkspaceShortcuts({ split: vi.fn(), openEditor }));

  press({ metaKey: true, code: "KeyO" });

  expect(openEditor).toHaveBeenCalledOnce();
});

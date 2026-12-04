// @vitest-environment jsdom
import { cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { useShortcuts } from "@/hooks/use-shortcuts";

afterEach(() => {
  cleanup();
  document.body.replaceChildren();
});

function matchSave(event: KeyboardEvent): "save" | null {
  return event.metaKey && event.code === "KeyS" ? "save" : null;
}

function press(target: EventTarget, init: KeyboardEventInit): KeyboardEvent {
  const event = new KeyboardEvent("keydown", {
    bubbles: true,
    cancelable: true,
    ...init,
  });
  target.dispatchEvent(event);
  return event;
}

function mount<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  parent: HTMLElement = document.body,
): HTMLElementTagNameMap[K] {
  const element = document.createElement(tag);
  parent.append(element);
  return element;
}

it("runs the matched action and keeps the key from the page", () => {
  const onAction = vi.fn();
  renderHook(() => useShortcuts(matchSave, onAction));

  const event = press(document.body, { metaKey: true, code: "KeyS" });

  expect(onAction).toHaveBeenCalledExactlyOnceWith("save");
  expect(event.defaultPrevented).toBe(true);
});

it("acts before a listener on the focused element sees the key", () => {
  const onAction = vi.fn();
  const seenByTarget = vi.fn();
  const target = mount("div");
  target.addEventListener("keydown", seenByTarget);
  renderHook(() => useShortcuts(matchSave, onAction));

  press(target, { metaKey: true, code: "KeyS" });

  expect(onAction).toHaveBeenCalledOnce();
  expect(seenByTarget).not.toHaveBeenCalled();
});

it("leaves an unmatched key alone", () => {
  const onAction = vi.fn();
  renderHook(() => useShortcuts(matchSave, onAction));

  const event = press(document.body, { metaKey: true, code: "KeyQ" });

  expect(onAction).not.toHaveBeenCalled();
  expect(event.defaultPrevented).toBe(false);
});

it("leaves a key typed into a form field alone", () => {
  const onAction = vi.fn();
  renderHook(() => useShortcuts(matchSave, onAction));

  const event = press(mount("input"), { metaKey: true, code: "KeyS" });

  expect(onAction).not.toHaveBeenCalled();
  expect(event.defaultPrevented).toBe(false);
});

it("still acts on a key typed into a Terminal pane's textarea", () => {
  const onAction = vi.fn();
  const pane = mount("div");
  pane.dataset.testid = "terminal-pane";
  renderHook(() => useShortcuts(matchSave, onAction));

  press(mount("textarea", pane), { metaKey: true, code: "KeyS" });

  expect(onAction).toHaveBeenCalledExactlyOnceWith("save");
});

it("calls the action of the latest render", () => {
  const first = vi.fn();
  const second = vi.fn();
  const { rerender } = renderHook(({ onAction }) => useShortcuts(matchSave, onAction), {
    initialProps: { onAction: first },
  });

  rerender({ onAction: second });
  press(document.body, { metaKey: true, code: "KeyS" });

  expect(first).not.toHaveBeenCalled();
  expect(second).toHaveBeenCalledOnce();
});

it("stops listening when unmounted", () => {
  const onAction = vi.fn();
  const { unmount } = renderHook(() => useShortcuts(matchSave, onAction));

  unmount();
  press(document.body, { metaKey: true, code: "KeyS" });

  expect(onAction).not.toHaveBeenCalled();
});

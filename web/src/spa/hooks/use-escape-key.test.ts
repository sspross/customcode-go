// @vitest-environment jsdom
import { cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { useEscapeKey } from "@/hooks/use-escape-key";

afterEach(() => {
  cleanup();
  document.body.replaceChildren();
});

function press(target: EventTarget, key: string): KeyboardEvent {
  const event = new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true });
  target.dispatchEvent(event);
  return event;
}

it("runs the handler on Escape and claims the key", () => {
  const onEscape = vi.fn();
  renderHook(() => useEscapeKey(onEscape));

  const event = press(document.body, "Escape");

  expect(onEscape).toHaveBeenCalledOnce();
  expect(event.defaultPrevented).toBe(true);
});

it("leaves every other key alone", () => {
  const onEscape = vi.fn();
  renderHook(() => useEscapeKey(onEscape));

  const event = press(document.body, "Enter");

  expect(onEscape).not.toHaveBeenCalled();
  expect(event.defaultPrevented).toBe(false);
});

it("hears Escape before a listener further down that stops the key", () => {
  const onEscape = vi.fn();
  const field = document.createElement("input");
  document.body.append(field);
  field.addEventListener("keydown", (event) => event.stopPropagation());
  renderHook(() => useEscapeKey(onEscape));

  press(field, "Escape");

  expect(onEscape).toHaveBeenCalledOnce();
});

it("calls the handler of the latest render", () => {
  const first = vi.fn();
  const second = vi.fn();
  const { rerender } = renderHook(({ handler }) => useEscapeKey(handler), {
    initialProps: { handler: first },
  });
  rerender({ handler: second });

  press(document.body, "Escape");

  expect(first).not.toHaveBeenCalled();
  expect(second).toHaveBeenCalledOnce();
});

it("stops listening once unmounted", () => {
  const onEscape = vi.fn();
  const { unmount } = renderHook(() => useEscapeKey(onEscape));
  unmount();

  const event = press(document.body, "Escape");

  expect(onEscape).not.toHaveBeenCalled();
  expect(event.defaultPrevented).toBe(false);
});

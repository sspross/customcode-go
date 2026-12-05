// @vitest-environment jsdom
import { cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { useWindowKeydown } from "@/hooks/use-window-keydown";

afterEach(cleanup);

function press(key: string): KeyboardEvent {
  const event = new KeyboardEvent("keydown", { key, bubbles: true, cancelable: true });
  document.body.dispatchEvent(event);
  return event;
}

it("hands every keydown to the handler", () => {
  const onKeydown = vi.fn();
  renderHook(() => useWindowKeydown(onKeydown));

  const event = press("Escape");

  expect(onKeydown).toHaveBeenCalledExactlyOnceWith(event);
});

it("runs in the capture phase, ahead of a listener on the target", () => {
  const order: string[] = [];
  const onTarget = () => order.push("target");
  document.body.addEventListener("keydown", onTarget);
  renderHook(() => useWindowKeydown(() => order.push("hook"), { capture: true }));

  press("a");
  document.body.removeEventListener("keydown", onTarget);

  expect(order).toEqual(["hook", "target"]);
});

it("runs in the bubble phase unless asked to capture", () => {
  const order: string[] = [];
  const onTarget = () => order.push("target");
  document.body.addEventListener("keydown", onTarget);
  renderHook(() => useWindowKeydown(() => order.push("hook")));

  press("a");
  document.body.removeEventListener("keydown", onTarget);

  expect(order).toEqual(["target", "hook"]);
});

it("calls the handler of the latest render", () => {
  const stale = vi.fn();
  const fresh = vi.fn();
  const { rerender } = renderHook(({ handler }) => useWindowKeydown(handler), {
    initialProps: { handler: stale },
  });

  rerender({ handler: fresh });
  press("a");

  expect(stale).not.toHaveBeenCalled();
  expect(fresh).toHaveBeenCalledOnce();
});

it("stops listening on unmount", () => {
  const onKeydown = vi.fn();
  const { unmount } = renderHook(() => useWindowKeydown(onKeydown, { capture: true }));

  unmount();
  press("a");

  expect(onKeydown).not.toHaveBeenCalled();
});

it("does not listen while disabled, and listens again once enabled", () => {
  const onKeydown = vi.fn();
  const { rerender } = renderHook(
    ({ enabled }) => useWindowKeydown(onKeydown, { enabled }),
    {
      initialProps: { enabled: false },
    },
  );

  press("Escape");
  expect(onKeydown).not.toHaveBeenCalled();
  rerender({ enabled: true });
  press("Escape");

  expect(onKeydown).toHaveBeenCalledOnce();
});

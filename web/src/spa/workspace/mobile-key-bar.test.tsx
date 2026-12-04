// @vitest-environment jsdom

import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, type Mock, vi } from "vitest";
import { isCtrlArmed, setCtrlArmed } from "@/workspace/ctrl-arm";
import { MobileKeyBar } from "@/workspace/mobile-key-bar";
import { registerTerminal, type TerminalHandle } from "@/workspace/terminal-registry";

const TERMINAL_ID = 7;

let handle: TerminalHandle & {
  sendText: Mock<(data: string) => void>;
  paste: Mock<(text: string) => void>;
  focus: Mock<() => void>;
};
let unregister: () => void;
let focused: boolean;

beforeEach(() => {
  focused = true;
  handle = {
    sendText: vi.fn<(data: string) => void>(),
    paste: vi.fn<(text: string) => void>(),
    focus: vi.fn<() => void>(),
    isFocused: () => focused,
  };
  unregister = registerTerminal(TERMINAL_ID, handle);
});

afterEach(() => {
  cleanup();
  unregister();
  setCtrlArmed(false);
  vi.useRealTimers();
});

function renderBar() {
  render(
    <MobileKeyBar
      focusedTerminalId={TERMINAL_ID}
      showToast={() => {}}
      onPasteFiles={() => {}}
    />,
  );
}

function tap(element: HTMLElement) {
  fireEvent.pointerDown(element);
  fireEvent.pointerUp(element);
}

it("offers ^C and ^S only while Ctrl is armed", () => {
  renderBar();
  expect(screen.queryByTestId("mobile-key-ctrl-c")).toBeNull();

  tap(screen.getByTestId("mobile-key-ctrl"));

  expect(screen.getByTestId("mobile-key-ctrl-c")).toBeTruthy();
  expect(screen.getByTestId("mobile-key-ctrl-s")).toBeTruthy();
});

it("sends the control byte of a shortcut and disarms Ctrl", () => {
  renderBar();
  tap(screen.getByTestId("mobile-key-ctrl"));

  tap(screen.getByTestId("mobile-key-ctrl-s"));

  expect(handle.sendText).toHaveBeenCalledWith("\x13");
  expect(isCtrlArmed()).toBe(false);
  expect(screen.queryByTestId("mobile-key-ctrl-c")).toBeNull();
});

it("raises the keyboard on release when focus left the terminal", () => {
  focused = false;
  renderBar();
  const ctrl = screen.getByTestId("mobile-key-ctrl");

  fireEvent.pointerDown(ctrl);
  expect(handle.focus).not.toHaveBeenCalled();
  fireEvent.pointerUp(ctrl);

  expect(handle.focus).toHaveBeenCalledOnce();
});

it("leaves an already-focused terminal alone, so the keyboard does not flicker", () => {
  renderBar();

  tap(screen.getByTestId("mobile-key-ctrl"));

  expect(handle.focus).not.toHaveBeenCalled();
});

it("opens the dictation sheet on a long press of paste and pastes its text with Enter", () => {
  vi.useFakeTimers();
  renderBar();
  const paste = screen.getByTestId("mobile-key-paste");

  fireEvent.pointerDown(paste);
  act(() => {
    vi.advanceTimersByTime(500);
  });
  fireEvent.pointerUp(paste);
  const text = screen.getByTestId("dictation-text");
  expect(document.activeElement).toBe(text);
  fireEvent.change(text, { target: { value: "fix the flaky test" } });
  fireEvent.click(screen.getByTestId("dictation-paste-submit"));

  expect(handle.paste).toHaveBeenCalledWith("fix the flaky test");
  expect(handle.sendText).toHaveBeenCalledWith("\r");
  expect(screen.queryByTestId("dictation-text")).toBeNull();
});

it("moves the dictation panel by dragging its handle", () => {
  vi.useFakeTimers();
  renderBar();
  const paste = screen.getByTestId("mobile-key-paste");
  fireEvent.pointerDown(paste);
  act(() => {
    vi.advanceTimersByTime(500);
  });
  fireEvent.pointerUp(paste);
  const handleBar = screen.getByTestId("dictation-drag-handle");

  fireEvent.pointerDown(handleBar, { pointerId: 1, clientX: 100, clientY: 20 });
  fireEvent.pointerMove(handleBar, { pointerId: 1, clientX: 90, clientY: 220 });
  fireEvent.pointerUp(handleBar, { pointerId: 1 });

  expect(screen.getByTestId("dictation-sheet").style.transform).toBe(
    "translate(-10px, 200px)",
  );
});

it("types /clear and submits with the Enter cap", () => {
  renderBar();

  tap(screen.getByTestId("mobile-key-clear"));
  tap(screen.getByTestId("mobile-key-enter"));

  expect(handle.sendText.mock.calls).toEqual([["/clear"], ["\r"]]);
});
